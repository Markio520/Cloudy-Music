package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/netease"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type packSettings struct {
	entries []sourcepack.Entry
	invalid bool
	dialog  packDialog
}

type packDialog struct {
	mode    string
	address string
	preview sourcepack.Preview
}

func (s *sourceSettings) packStore() sourcepack.Store {
	return sourcepack.Store{Dir: filepath.Dir(s.path)}
}

func overlapsSource(a, b customsource.SourceConfig) bool {
	return strings.EqualFold(strings.TrimSpace(a.Name), strings.TrimSpace(b.Name)) || a.Endpoint == b.Endpoint
}

func (p *packSettings) conflict(src customsource.SourceConfig, except string) bool {
	for _, e := range p.entries {
		if e.ID != except && (overlapsSource(src, e.Source) || e.PreviousSource.Endpoint != "" && overlapsSource(src, e.PreviousSource)) {
			return true
		}
	}
	return false
}

func manualConflict(cfg customsource.Config, src customsource.SourceConfig) bool {
	for _, m := range cfg.Sources {
		if overlapsSource(m, src) {
			return true
		}
	}
	return false
}

// Only this disposable snapshot reaches playback. Never write package contents
// into the portable JSON or activate a paused manual list alongside a package.
func withPacks(cfg customsource.Config, entries []sourcepack.Entry) customsource.Config {
	manual := cfg
	cfg.Sources = cfg.Sources[:len(cfg.Sources):len(cfg.Sources)]
	for _, e := range entries {
		if !e.Enabled || manualConflict(manual, e.Source) {
			continue
		}
		if !cfg.Enabled {
			cfg.Sources = nil
			cfg.Enabled = true
		}
		spec := e.Source
		spec.Enabled = true
		cfg.Sources = append(cfg.Sources, spec)
	}
	return cfg
}

func (s *sourceSettings) runtimeConfig() customsource.Config {
	return withPacks(s.config, s.packs.entries)
}

func (s *sourceSettings) openPack(mode string, p sourcepack.Preview) {
	s.stopTest()
	s.fields = [4]ui.Handle{}
	s.open, s.message, s.failed = true, "", false
	s.packs.dialog = packDialog{mode: mode, preview: p}
}

// Fetch once for review. Confirmation installs precisely these verified bytes.
func (a *app) previewPack(local bool, address, expectedID string) {
	s := &a.sources
	if s.saving {
		return
	}
	s.saving = true
	win, post := a.win, s.post
	go func() {
		var p sourcepack.Preview
		var err error
		cancelled := false
		if local {
			paths, openErr := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入音源包", Filters: []mygo.FileFilter{{Name: "Cloudy Music 音源包", Extensions: []string{"cloudysource"}}}})
			if openErr != nil || len(paths) == 0 {
				cancelled = true
			} else {
				p, err = sourcepack.ReadFile(paths[0])
			}
		} else {
			p, err = sourcepack.Fetch(context.Background(), strings.TrimSpace(address))
		}
		post(func() {
			s.saving = false
			if cancelled || !a.settingsView.open || (!local && expectedID == "" && !s.open) {
				return
			}
			msg := ""
			switch {
			case err != nil:
				msg = "请检查音源包、签名或订阅地址"
			case expectedID != "" && p.ID != expectedID:
				msg = "订阅返回了不同的音源包"
			case manualConflict(s.config, p.Source) || s.packs.conflict(p.Source, p.ID):
				msg = "名称或解析地址已被其他音源使用"
			}
			if msg != "" {
				if s.open {
					s.message, s.failed = msg, true
				} else {
					a.say("sources", msg)
				}
				return
			}
			s.openPack("install", p)
		})
	}()
}

func (a *app) changePack(change func(sourcepack.Store) error, notice string) {
	s := &a.sources
	if s.saving || s.loading || s.invalid || s.packs.invalid {
		return
	}
	s.saving = true
	store, post, cfg := s.packStore(), s.post, s.config
	go func() {
		err := change(store)
		var entries []sourcepack.Entry
		var manager *customsource.Manager
		if err == nil {
			entries, err = store.List()
		}
		if err == nil {
			manager, err = customsource.New(withPacks(cfg, entries), netease.DiagNote)
		}
		post(func() {
			s.saving = false
			if err != nil {
				msg := "操作失败，请检查版本、签名、来源和写入权限"
				if s.open {
					s.message, s.failed = msg, true
				} else {
					a.say("sources", msg)
				}
				return
			}
			s.stopTest()
			s.open = false
			s.packs.entries = entries
			a.pl.CustomSources.Store(manager)
			a.sourcesChanged()
			a.say("sources", notice)
		})
	}()
}
