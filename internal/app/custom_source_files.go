package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

var sourceFilters = []mygo.FileFilter{{Name: "JSON 音源配置", Extensions: []string{"json"}}}

// Only append valid new services, all switched off. A file cannot change
// existing preferences or make the app contact a new host by itself.
func (a *app) appendSources(specs []customsource.SourceConfig) {
	if a.sources.saving || a.sources.open {
		a.say("sources", "请完成当前编辑后再导入")
		return
	}
	cfg := a.sources.copyConfig()
	names, urls := map[string]bool{}, map[string]bool{}
	for _, d := range cfg.Sources {
		names[strings.ToLower(d.Name)], urls[d.Endpoint] = true, true
	}
	before := len(cfg.Sources)
	for _, d := range specs {
		name := strings.ToLower(d.Name)
		if a.sources.packs.conflict(d, "") || names[name] || urls[d.Endpoint] || customsource.ValidateSource(d) != nil || len([]rune(d.Name)) > 48 {
			continue
		}
		names[name], urls[d.Endpoint] = true, true
		d.Enabled = false
		cfg.Sources = append(cfg.Sources, d)
	}
	if n := len(cfg.Sources) - before; n > 0 {
		a.saveSourceConfig(cfg, fmt.Sprintf("已导入 %d 个音源，请确认地址后手动启用", n))
	} else {
		a.say("sources", "没有可添加的音源，请检查名称和地址是否重复或无效")
	}
}

func (a *app) importSources() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入音源", Filters: sourceFilters})
		if err == nil && len(paths) == 0 {
			return
		}
		var cfg customsource.Config
		if err == nil {
			cfg, err = readSources(paths[0])
		}
		a.post(func() {
			if err != nil {
				a.say("sources", "无法导入，请选择有效的 JSON 音源配置")
				return
			}
			a.appendSources(cfg.Sources)
		})
	}()
}

func (a *app) exportSources() {
	win, cfg, active := a.win, a.sources.config, a.sources.path
	go func() {
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageQuestion, Title: "导出音源", Message: "导出手动音源配置？",
			Detail:  "JSON 文件将保留所有接口地址和参数，其中可能包含访问密钥。请妥善保管。",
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
