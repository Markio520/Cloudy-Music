package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

var sourceFilters = []mygo.FileFilter{{Name: "JSON 音源配置", Extensions: []string{"json"}}}

const sourceImportLimit = 1 << 20

// parseImportedSources accepts a full Config (through the strict config
// parser), a single SourceConfig object, or an array of SourceConfig objects.
// Imported entries are always disabled regardless of what the file claims.
func parseImportedSources(b []byte) ([]customsource.SourceConfig, error) {
	if len(b) > sourceImportLimit {
		return nil, errors.New("source import exceeds 1 MiB")
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
	if len(trimmed) == 0 || !utf8.Valid(trimmed) || bytes.Equal(trimmed, []byte("null")) {
		return nil, errors.New("expected a UTF-8 source object, array or config")
	}
	var specs []customsource.SourceConfig
	switch trimmed[0] {
	case '[':
		if err := decodeStrictSources(trimmed, &specs); err != nil {
			return nil, errors.New("invalid source array JSON or unknown field")
		}
	case '{':
		if cfg, err := customsource.Parse(b); err == nil {
			specs = cfg.Sources
		} else {
			var one customsource.SourceConfig
			if err := decodeStrictSources(trimmed, &one); err != nil {
				return nil, errors.New("invalid source JSON or unknown field")
			}
			specs = []customsource.SourceConfig{one}
		}
	default:
		return nil, errors.New("expected a source object, array or config")
	}
	for i := range specs {
		if isScriptSource(specs[i]) {
			return nil, errors.New("scripts require separate permission review")
		}
		specs[i].Enabled = false
		specs[i].Pack = nil
	}
	return specs, nil
}

func decodeStrictSources(b []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}

func readImportedSources(path string) ([]customsource.SourceConfig, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	b, err := io.ReadAll(io.LimitReader(f, sourceImportLimit+1))
	if err != nil {
		return nil, err
	}
	return parseImportedSources(b)
}

// Only append valid new services, all switched off. A file cannot change
// existing preferences or make the app contact a new host by itself.
func (a *app) appendSources(specs []customsource.SourceConfig) {
	if a.sources.saving || a.sources.open {
		a.say("sources", "请完成当前编辑后再导入")
		return
	}
	cfg := a.sources.copyConfig()
	additions := a.sources.importCandidates(specs)
	if len(additions) > 0 {
		cfg.Sources = append(cfg.Sources, additions...)
		a.saveSourceConfig(cfg, fmt.Sprintf("已导入 %d 个音源，请确认地址后手动启用", len(additions)))
	} else {
		a.say("sources", "没有可添加的音源，请检查名称和地址是否重复或无效")
	}
}

func (s *sourceSettings) importCandidates(specs []customsource.SourceConfig) []customsource.SourceConfig {
	var valid []customsource.SourceConfig
	names, urls := map[string]bool{}, map[string]bool{}
	for _, d := range s.config.Sources {
		names[strings.ToLower(d.Name)], urls[d.Endpoint] = true, true
	}

	for _, d := range specs {
		name := strings.ToLower(d.Name)
		if isScriptSource(d) || s.packs.conflict(d, "") || names[name] || urls[d.Endpoint] || customsource.ValidateSource(d) != nil || len([]rune(d.Name)) > 48 {
			continue
		}
		names[name], urls[d.Endpoint] = true, true
		d.Enabled = false
		valid = append(valid, d)
	}
	return valid
}

func (a *app) importSources() { a.previewJSON("", "") }

// Imports from the chooser, a dropped file and a direct link share one
// review path. Confirmation never reads the file or URL a second time.
func (a *app) previewJSON(path, address string) {
	s := &a.sources
	if s.saving || s.loading || s.invalid {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.packs.cancelPreview = cancel
	s.saving = true
	win, post := a.win, s.post
	remote := s.open && s.packs.dialog.mode == "json-url"
	go func() {
		var specs []customsource.SourceConfig
		var err error
		if remote {
			var data []byte
			data, err = sourcepack.FetchImport(ctx, strings.TrimSpace(address))
			if err == nil {
				specs, err = parseImportedSources(data)
			}
		} else {
			if path == "" {
				var paths []string
				paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入音源", Filters: sourceFilters})
				if err == nil && len(paths) > 0 {
					path = paths[0]
				}
			}
			if path != "" {
				specs, err = readImportedSources(path)
			}
		}
		post(func() {
			s.saving = false
			s.packs.cancelPreview = nil
			defer cancel()
			if ctx.Err() != nil || !a.settingsView.open || remote && !s.open || !remote && path == "" && err == nil {
				return
			}
			valid := s.importCandidates(specs)
			if err != nil || len(valid) == 0 {
				msg := "未找到新的有效音源，请检查 JSON 配置和地址"
				if remote {
					s.message, s.failed = msg, true
				} else {
					a.say("sources", msg)
				}
				return
			}
			s.openPack("json-review", sourcepack.Preview{})
			s.packs.dialog.manual = valid
		})
	}()
}

func isScriptSource(spec customsource.SourceConfig) bool {
	return strings.EqualFold(strings.TrimSpace(spec.Type), "lx") || spec.HasScriptData()
}

func (s *sourceSettings) exportConfig() customsource.Config {
	cfg := s.copyConfig()
	cfg.Sources = slices.DeleteFunc(cfg.Sources, isScriptSource)
	return cfg
}

func (a *app) exportSources() {
	win, cfg, active := a.win, a.sources.exportConfig(), a.sources.path
	if len(cfg.Sources) == 0 {
		a.say("sources", "没有可导出的手动音源，脚本仅保留在本机")
		return
	}
	go func() {
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageQuestion, Title: "导出音源", Message: "导出手动音源配置？",
			Detail:  "脚本不会导出。其余音源的地址和参数可能包含访问密钥，请妥善保管。",
			Buttons: []string{"取消", "选择保存位置"}, DefaultButton: 0, CancelButton: 0,
		})
		if err != nil || answer.Button != 1 {
			return
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: "导出音源", DefaultPath: "custom-sources.json", Filters: sourceFilters, CreateDirectories: true})
		if err == nil && path == "" {
			return
		}
		if err == nil && filepath.Ext(path) == "" {
			path += ".json"
			if _, statErr := os.Lstat(path); !os.IsNotExist(statErr) {
				err = os.ErrExist
			}
		}
		if err == nil && (strings.EqualFold(filepath.Clean(path), filepath.Clean(active)) || strings.EqualFold(filepath.Clean(path), filepath.Join(filepath.Dir(active), "sourcepacks.json")) || !strings.EqualFold(filepath.Ext(path), ".json")) {
			err = os.ErrInvalid
		}
		if err == nil {
			err = writeSources(path, cfg)
		}
		a.post(func() {
			if err != nil {
				a.say("sources", "导出失败，请另选可写的 JSON 文件")
				return
			}
			a.say("sources", "音源配置已导出")
		})
	}()
}
