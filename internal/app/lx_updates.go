package app

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/egoist/mygo"
)

// Scripts are not signed subscriptions. A background check may stage bytes
// in memory but must never initialize, install or enable them.
type lxUpdateState struct {
	timer  *time.Timer
	checks map[string]*lxCheck
}

type lxCheck struct {
	installed customsource.SourceConfig
	cancel    context.CancelFunc
	failures  int
	next      time.Time
	pending   *lxImport
	available bool
}

type lxReplacement struct {
	index, revision int
	installed       customsource.SourceConfig
	digest          string
	rollback        bool
}

func (u *lxUpdateState) stop() {
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	for _, c := range u.checks {
		if c.cancel != nil {
			c.cancel()
		}
	}
	u.checks = nil
}

func (a *app) scheduleLX() {
	s := &a.sources
	u := &s.lx
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	checks := make(map[string]*lxCheck)
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && !a.quitting && s.config.Enabled {
		for _, item := range s.config.Sources {
			if item.Type != "lx" || item.ScriptURL == "" || !item.Enabled || !item.ScriptAuto {
				continue
			}
			c := u.checks[item.Endpoint]
			if c == nil || c.installed != item {
				c = &lxCheck{installed: item}
			}
			checks[item.Endpoint] = c
		}
	}
	for key, old := range u.checks {
		if checks[key] != old && old.cancel != nil {
			old.cancel()
		}
	}
	u.checks = checks
	if len(checks) == 0 || s.post == nil {
		return
	}
	post := s.post
	var timer *time.Timer
	timer = time.AfterFunc(time.Minute, func() {
		post(func() {
			if u.timer != timer || a.quitting {
				return
			}
			a.checkLXDue(time.Now(), nil)
			a.scheduleLX()
		})
	})
	u.timer = timer
}

func (a *app) checkLXDue(now time.Time, transport http.RoundTripper) {
	s := &a.sources
	if a.quitting || s.loading || s.invalid || s.saving || s.open || !s.config.Enabled {
		return
	}
	for _, c := range s.lx.checks {
		if c.cancel != nil {
			return
		}
	}
	for index, item := range s.config.Sources {
		c := s.lx.checks[item.Endpoint]
		if c == nil || c.installed != item || !item.Enabled || !item.ScriptAuto || c.available || now.Before(c.next) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		c.cancel = cancel
		post := s.post
		go func() {
			r, err := fetchLXImport(ctx, item.ScriptURL, transport)
			post(func() {
				defer cancel()
				if s.lx.checks[item.Endpoint] != c || a.quitting {
					return
				}
				c.cancel = nil
				if err == nil {
					var candidate *lxImport
					candidate, err = lxChange(item, r, index, s.rev, false)
					c.available = candidate != nil
					// Background requests are serial. Cap staged code across all sources.
					// With no cache space, refetch on review before showing any new digest.
					if candidate != nil {
						bytes := len(candidate.spec.Script)
						for _, other := range s.lx.checks {
							if other.pending != nil {
								bytes += len(other.pending.spec.Script)
							}
						}
						if bytes <= 2<<20 {
							c.pending = candidate
						}
					}
				}
				if err != nil {
					c.next = now.Add(min(24*time.Hour, 15*time.Minute<<min(c.failures, 7)))
					c.failures++
					return
				}
				c.failures = 0
				c.next = now.Add(24 * time.Hour)
			})
		}()
		return
	}
}

func lxChange(old customsource.SourceConfig, in *lxImport, index, revision int, rollback bool) (*lxImport, error) {
	if old.Type != "lx" || in == nil || in.spec.Type != "lx" {
		return nil, errors.New("无法读取脚本")
	}
	if origin := in.spec.Endpoint; origin != "" && origin != old.Endpoint {
		return nil, errors.New("新脚本请求不同的许可地址，请独立导入并重新核对")
	}
	if in.spec.Script == old.Script {
		return nil, nil
	}
	next := old
	next.PreviousScript, next.Script = old.Script, in.spec.Script
	if rollback {
		next.ScriptAuto = false
	}
	if customsource.ValidateSource(next) != nil {
		return nil, errors.New("脚本不符合许可要求")
	}
	r := lxReview(next)
	r.update = &lxReplacement{index: index, revision: revision, installed: old, digest: lxReview(old).digest, rollback: rollback}
	return r, nil
}

func (a *app) reviewLXChange(index int, rollback bool) {
	s := &a.sources
	if s.saving || s.loading || s.invalid || s.open || index < 0 || index >= len(s.config.Sources) {
		return
	}
	item, revision := s.config.Sources[index], s.rev
	if item.Type != "lx" {
		return
	}
	open := func(r *lxImport, err error) {
		if err != nil {
			a.say("sources", err.Error())
			return
		}
		if r == nil {
			a.say("sources", "脚本已是最新内容")
			return
		}
		s.openPack("lx-update", sourcepack.Preview{})
		s.packs.dialog.lx = r
	}
	if rollback {
		r, err := readLXImport(strings.NewReader(item.PreviousScript))
		if err != nil {
			open(nil, err)
			return
		}
		open(lxChange(item, r, index, revision, true))
		return
	}
	if c := s.lx.checks[item.Endpoint]; c != nil && c.installed == item {
		if c.cancel != nil {
			a.say("sources", "正在检查脚本更新")
			return
		}
		if c.pending != nil {
			open(lxChange(item, c.pending, index, revision, false))
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.packs.cancelPreview = cancel
	s.saving = true
	win, post := a.win, s.post
	go func() {
		var review *lxImport
		var err error
		if item.ScriptURL != "" {
			review, err = fetchLXImport(ctx, item.ScriptURL, nil)
		} else {
			var paths []string
			paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择同一来源的新脚本", Filters: []mygo.FileFilter{{Name: "JavaScript", Extensions: []string{"js"}}}})
			if err != nil {
				err = errors.New("无法选择脚本文件")
			} else if len(paths) == 1 {
				review, err = localLXImport(paths[0])
			}
		}
		post(func() {
			defer cancel()
			s.packs.cancelPreview = nil
			s.saving = false
			if ctx.Err() == context.Canceled || !a.settingsView.open || s.rev != revision || s.open || a.quitting {
				return
			}
			if err != nil {
				open(nil, err)
				return
			}
			if review != nil {
				if c := s.lx.checks[item.Endpoint]; c != nil && c.installed == item {
					c.available = false
					c.next = time.Now().Add(24 * time.Hour)
					c.failures = 0
				}
				open(lxChange(item, review, index, revision, false))
			}
		})
	}()
}

func (s *sourceSettings) currentLX(r *lxImport) bool {
	if r == nil || r.update == nil {
		return false
	}
	u := r.update
	expected := u.installed
	if u.rollback && r.spec.Script != expected.PreviousScript {
		return false
	}
	expected.PreviousScript, expected.Script = expected.Script, r.spec.Script
	if u.rollback {
		expected.ScriptAuto = false
	}
	return s.rev == u.revision && u.index >= 0 && u.index < len(s.config.Sources) && s.config.Sources[u.index] == u.installed && r.spec == expected && r.digest == lxReview(r.spec).digest

}

func (a *app) commitLXChange(r *lxImport) {
	s := &a.sources
	if s.loading || s.invalid || s.saving || !s.open || s.packs.dialog.lx != r {
		return
	}
	if !s.currentLX(r) {
		s.failed, s.message = true, "脚本已变化，请取消并重新预览"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	s.packs.cancelPreview = cancel
	s.saving = true
	spec, post := r.spec, s.post
	go func() {
		err := customsource.CheckSource(ctx, spec, 8000)
		post(func() {
			defer cancel()
			s.packs.cancelPreview = nil
			s.saving = false
			if !a.settingsView.open || !s.open || s.packs.dialog.lx != r || a.quitting || ctx.Err() == context.Canceled {
				return
			}
			if !s.currentLX(r) || r.spec != spec {
				s.failed, s.message = true, "预览已变化，请取消并重新核对"
				return
			}
			if err != nil {
				if c := s.lx.checks[spec.Endpoint]; c != nil && c.installed == r.update.installed {
					c.pending = nil
					c.available = false
				}
				s.failed, s.message = true, "脚本初始化失败或预览已变化，保留当前版本"
				return
			}
			cfg := s.copyConfig()
			cfg.Sources[r.update.index] = spec
			notice := "脚本已更新，保留原启停状态"
			if r.update.rollback {
				notice = "已回退脚本并暂停自动检查"
			}
			a.saveSourceConfig(cfg, notice)
		})
	}()
}
