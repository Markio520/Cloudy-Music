package app

import (
	"context"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type subscriptionCheck struct {
	cancel   context.CancelFunc
	retry    time.Time
	failures int
	pending  sourcepack.Preview
	version  string
}

func (c *subscriptionCheck) stop() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
}
func (c *subscriptionCheck) failure(now time.Time) {
	c.retry = now.Add(min(24*time.Hour, 15*time.Minute<<min(c.failures, 7)))
	c.failures++
}
func (p *packSettings) stop() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	if p.cancelPreview != nil {
		p.cancelPreview()
	}
	for _, c := range p.checks {
		c.stop()
	}
	p.checks = nil
}

// Recompute against wall time on every wake. A long suspend causes at most
// one request per due subscription, never a burst of missed intervals.
func (a *app) schedulePacks() {
	s := &a.sources
	p := &s.packs
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	checks := map[string]*subscriptionCheck{}
	for _, e := range p.entries {
		if !e.Auto || e.RolledBack {
			continue
		}
		c := p.checks[e.ID]
		if c == nil || c.version != e.Version {
			c = &subscriptionCheck{version: e.Version}
		}
		checks[e.ID] = c
	}
	p.checks = checks
	if len(checks) == 0 || a.quitting {
		return
	}
	post := s.post
	var timer *time.Timer
	timer = time.AfterFunc(time.Minute, func() {
		post(func() {
			if p.timer != timer || a.quitting {
				return
			}
			a.checkDuePacks(time.Now())
			a.schedulePacks()
		})
	})
	p.timer = timer
}

func (a *app) checkDuePacks(now time.Time) {
	s := &a.sources
	if s.saving || s.loading || s.open || s.invalid || s.packs.invalid || a.quitting {
		return
	}
	for _, c := range s.packs.checks {
		if c.cancel != nil {
			return
		}
	}
	for _, e := range s.packs.entries {
		c := s.packs.checks[e.ID]
		if !e.Auto || e.RolledBack || c == nil || c.pending.ID != "" || now.Before(c.retry) || now.Unix()-e.LastSuccess < 86400 {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		c.cancel = cancel
		post := s.post
		go func() {
			p, err := sourcepack.Fetch(ctx, e.Subscription)
			post(func() {
				if ctx.Err() != nil {
					return
				}
				c.stop()
				if s.saving || s.loading || s.open || a.quitting || s.packs.checks[e.ID] != c {
					return
				}
				if err != nil || p.ID != e.ID || s.packProblem(p) != "" {
					c.failure(now)
					return
				}
				if len(p.Changes(e.Preview)) > 0 {
					c.pending = p
					return
				}
				c.failures = 0
				c.retry = time.Time{}
				a.commitPack(func(store sourcepack.Store) error { return store.Update(context.Background(), e, p, false) }, "", e.ID)
			})
		}()
		return
	}
}

func (a *app) confirmPack(p sourcepack.Preview) {
	s := &a.sources
	if msg := s.packProblem(p); msg != "" {
		s.message, s.failed = msg, true
		return
	}
	for _, e := range s.packs.entries {
		if e.ID == p.ID {
			a.changePack(func(store sourcepack.Store) error { return store.Update(context.Background(), e, p, true) }, "音源包已更新")
			return
		}
	}
	a.changePack(func(store sourcepack.Store) error { return store.Install(p, p.Fingerprint) }, "音源包已保存")
}
