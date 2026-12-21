package app

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/diag"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type packSettings struct {
	entries       []sourcepack.Entry
	invalid       bool
	dialog        packDialog
	timer         *time.Timer
	checks        map[string]*subscriptionCheck
	cancelPreview context.CancelFunc
	previewTab    settingsCategory
	previewQuery  string
}

type packDialog struct {
	technical bool
	lx        *lxImport
	restore   *profilePackReview
	mode      string
	address   string
	preview   sourcepack.Preview
	manual    []customsource.SourceConfig
}

func (s *sourceSettings) packStore() sourcepack.Store {
	return sourcepack.Store{Dir: filepath.Dir(s.path)}
}

func overlapsSource(a, b customsource.SourceConfig) bool {
	return strings.EqualFold(strings.TrimSpace(a.Name), strings.TrimSpace(b.Name)) || a.Endpoint == b.Endpoint
}

func (p *packSettings) conflict(src customsource.SourceConfig, except string) bool {
	for _, e := range p.entries {
		if e.ID == except {
			continue
		}
		for _, children := range [][]sourcepack.Child{e.Sources, e.Alternate} {
			for _, c := range children {
				if overlapsSource(src, c.Source) {
					return true
				}
			}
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

func manualPackConflict(cfg customsource.Config, children []sourcepack.Child) bool {
	for _, c := range children {
		if manualConflict(cfg, c.Source) {
			return true
		}
	}
	return false
}
func (s *sourceSettings) packProblem(p sourcepack.Preview) string {
	if manualPackConflict(s.config, p.Sources) {
		return "与手动音源名称或解析地址冲突"
	}
	for _, c := range p.Sources {
		if s.packs.conflict(c.Source, p.ID) {
			return "与其他音源包名称或解析地址冲突"
		}
	}
	for _, e := range s.packs.entries {
		if e.ID == p.ID {
			if err := e.ValidateUpdate(p); err != nil {
				return err.Error()
			}
		}
	}
	return ""
}

// Only this disposable snapshot reaches playback. Never write package contents
// into the portable JSON or activate a paused manual list alongside a package.
func withPacks(cfg customsource.Config, entries []sourcepack.Entry) customsource.Config {
	manual := cfg
	cfg.Sources = cfg.Sources[:len(cfg.Sources):len(cfg.Sources)]
	for _, e := range entries {
		if !e.Enabled || manualPackConflict(manual, e.Sources) {
			continue
		}
		if !cfg.Enabled {
			cfg.Sources = nil
			cfg.Enabled = true
		}
		for _, c := range e.Sources {
			if c.Source.Enabled {
				cfg.Sources = append(cfg.Sources, c.Source)
			}
		}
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

func friendlySourceError(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	msg := strings.TrimSpace(err.Error())
	if msg != "" && hasChineseRune(msg) {
		return msg
	}
	if mapped := friendlyCloudError(err); mapped != "" && mapped != "请求未完成，请检查服务器地址和网络连接后重试" {
		return mapped
	}
	return fallback
}

// Fetch once for review. Confirmation installs precisely these verified bytes.
func (a *app) previewPack(local bool, address, expectedID string) {
	s := &a.sources
	if s.saving {
		return
	}
	if check := s.packs.checks[expectedID]; check != nil && check.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.packs.cancelPreview = cancel
	a.rememberSourceImport()
	s.importing = true
	s.saving = true
	win, post := a.win, s.post
	go func() {
		var p sourcepack.Preview
		var err error
		cancelled := false
		if local && address != "" {
			p, err = sourcepack.ReadFile(address)
		} else if local {
			paths, openErr := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入音源包", Filters: []mygo.FileFilter{{Name: "Cloudy Music 音源包", Extensions: []string{"cloudysource"}}}})
			if openErr != nil || len(paths) == 0 {
				cancelled = true
			} else {
				p, err = sourcepack.ReadFile(paths[0])
			}
		} else {
			p, err = sourcepack.Fetch(ctx, strings.TrimSpace(address))
		}
		post(func() {
			s.saving = false
			s.packs.cancelPreview = nil
			s.importing = false
			defer cancel()
			if ctx.Err() != nil || cancelled || !a.sourceImportActive() || (!local && expectedID == "" && !s.open) {
				return
			}
			msg := ""
			switch {
			case err != nil:
				msg = friendlySourceError(err, "请检查音源包、签名或订阅地址")
			case expectedID != "" && p.ID != expectedID:
				msg = "订阅返回了不同的音源包"
			default:
				msg = s.packProblem(p)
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
	a.commitPack(change, notice, "")
}
func (a *app) commitPack(change func(sourcepack.Store) error, notice, backgroundID string) {
	s := &a.sources
	if s.saving || s.loading || s.invalid || s.packs.invalid {
		return
	}
	s.saving = true
	store, post, cfg, old := s.packStore(), s.post, s.config, s.runtimeConfig()
	for _, c := range s.packs.checks {
		c.stop()
	}
	go func() {
		err := change(store)
		var entries []sourcepack.Entry
		var manager *customsource.Manager
		if err == nil {
			entries, err = store.List()
		}
		changed := err == nil && !reflect.DeepEqual(old, withPacks(cfg, entries))
		if changed {
			manager, err = customsource.New(withPacks(cfg, entries), diag.Note)
		}
		post(func() {
			s.saving = false
			if err != nil {
				if backgroundID != "" {
					if c := s.packs.checks[backgroundID]; c != nil {
						c.failure(time.Now())
					}
					return
				}
				msg := friendlySourceError(err, "操作失败，请检查版本、签名、来源和写入权限")
				if s.open {
					s.message, s.failed = msg, true
				} else {
					a.say("sources", msg)
				}
				return
			}
			if backgroundID == "" {
				s.open = false
			}
			s.packs.entries = entries
			a.schedulePacks()
			if changed {
				s.stopTest()
				s.status = nil
				a.pl.CustomSources.Store(manager)
				a.sourcesChanged()
			}
			if notice != "" {
				a.say("sources", notice)
			}
		})
	}()
}
