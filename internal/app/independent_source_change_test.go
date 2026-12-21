package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func publishFixture(t *testing.T, a *app, cfg customsource.Config) {
	t.Helper()
	m, err := customsource.New(withPacks(cfg, a.sources.packs.entries), nil)
	if err != nil {
		t.Fatal(err)
	}
	a.publishSources(cfg, m)
}

func TestRuntimeSourceEdit(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("LX requires Windows x64")
	}
	for _, tc := range []struct {
		name           string
		change         func(*customsource.Config)
		replaceManager bool
		interrupt      bool
	}{
		{"pause checks", func(c *customsource.Config) { c.Sources[0].ScriptAuto = false }, false, false},
		{"rollback history", func(c *customsource.Config) { c.Sources[0].PreviousScript = "// older" }, false, false},
		{"subscription URL", func(c *customsource.Config) { c.Sources[0].ScriptURL = "https://example.org/update" }, false, false},
		{"inactive edit", func(c *customsource.Config) { c.Sources[1].Name = "draft" }, false, false},
		{"log enabled", func(c *customsource.Config) { c.LogEnabled = !c.LogEnabled }, true, false},
		{"disable failover", func(c *customsource.Config) { c.DisableFailover = true }, true, false},
		{"quality policy", func(c *customsource.Config) { c.StrictLossless = true }, true, false},
		{"prefer lossy", func(c *customsource.Config) { c.PreferLossy = true }, true, false},
		{"prefer hires", func(c *customsource.Config) { c.PreferHiRes = !c.PreferHiRes }, true, false},
		{"min kbps", func(c *customsource.Config) { c.MinKbps = 320; c.MinAACKbps = 256; c.RejectUnknown = true }, true, false},
		{"timeout", func(c *customsource.Config) { c.TimeoutMS++; c.TotalTimeoutMS++ }, true, false},
		{"disable", func(c *customsource.Config) { c.Sources[0].Enabled = false }, true, true},
		{"master disable", func(c *customsource.Config) { c.Enabled = false }, true, true},
		{"replace script", func(c *customsource.Config) { c.Sources[0].Script += "\n// v2" }, true, true},
		{"change endpoint", func(c *customsource.Config) { c.Sources[0].Endpoint = "https://other.example" }, true, true},
		{"enable second", func(c *customsource.Config) { c.Sources[1].Enabled = true }, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := customSourceApp(t, "")
			defer a.sources.lx.stop()
			cfg := a.sources.copyConfig()
			cfg.Sources = []customsource.SourceConfig{
				{Type: "lx", Name: "Synthetic", Script: "// synthetic", Endpoint: "https://music.example", ScriptURL: "https://example.org/new", ScriptAuto: true, Enabled: true},
				{Type: "http", Name: "Off", Endpoint: "http://127.0.0.1:30001/resolve"},
			}
			publishFixture(t, a, cfg)
			before, rev := a.pl.CustomSources.Load(), a.sources.rev
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a.offline = independentDownloadState{"fixture": {cancel: cancel}}
			item := model.Track{ID: 12, Name: "old", SourceID: customsource.Describe(cfg.Sources[0]).ID, SourceKey: "12"}
			a.catalog.tracks = []model.Track{item}
			a.fm.queue = []model.Track{item}
			a.fm.lastSrcRev = a.sources.runtimeRev
			next := a.sources.copyConfig()
			tc.change(&next)
			publishFixture(t, a, next)
			if a.sources.rev == rev || a.sources.config.Sources[0] != next.Sources[0] {
				t.Error("editor revision did not advance")
			}
			if (before != a.pl.CustomSources.Load()) != tc.replaceManager {
				t.Errorf("replaced manager=%t, want %t", before != a.pl.CustomSources.Load(), tc.replaceManager)
			}
			if (ctx.Err() != nil) != tc.interrupt {
				t.Errorf("interrupted download=%t, want %t", ctx.Err() != nil, tc.interrupt)
			}
			if (a.fmCurrent() == nil) != tc.interrupt || (len(a.catalog.tracks) == 0) != tc.interrupt {
				t.Error("unexpected FM/catalog retention")
			}
			if !next.Sources[0].ScriptAuto && len(a.sources.lx.checks) > 0 {
				t.Error("subscription still scheduled")
			}
		})
	}
}

func TestRuntimeSourceReload(t *testing.T) {
	for _, broken := range []bool{false, true} {
		name := "removed pack"
		if broken {
			name = "malformed manual file"
		}
		t.Run(name, func(t *testing.T) {
			a := customSourceApp(t, testCustomSources)
			if broken {
				if err := os.WriteFile(a.sources.path, []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				e := sourcepack.Entry{Enabled: true}
				e.Sources = []sourcepack.Child{{Source: customsource.SourceConfig{Name: "Package", Type: "http", Endpoint: "http://127.0.0.1:30002/resolve", Enabled: true}}}
				a.sources.packs.entries = []sourcepack.Entry{e}
				m, err := customsource.New(a.sources.runtimeConfig(), nil)
				if err != nil {
					t.Fatal(err)
				}
				a.pl.CustomSources.Store(m)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a.catalog.listing.cancel = cancel
			posts := make(chan func(), 1)
			a.sources.post = func(fn func()) { posts <- fn }
			a.reloadSources()
			select {
			case fn := <-posts:
				fn()
			case <-time.After(3 * time.Second):
				t.Fatal("reload timed out")
			}
			if ctx.Err() == nil || (a.pl.CustomSources.Load() == nil) != broken || a.sources.invalid != broken {
				t.Error("old source was not retired on reload")
			}
			if broken && len(a.sources.config.Sources) > 0 {
				t.Error("stale manual sources retained")
			}
		})
	}
}

func TestRuntimeSourcePinnedCandidate(t *testing.T) {
	s := model.Track{SourceID: "active", PinnedSource: "disabled"}
	if isPlayableCandidate(&s, map[string]bool{"active": true}, false) {
		t.Fatal("disabled pinned track was recommended")
	}
}

func TestRuntimeSourceFMSearchCanceled(t *testing.T) {
	started, canceled, release := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		select {
		case <-r.Context().Done():
			canceled <- struct{}{}
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)
	a := customSourceApp(t, "")
	cfg := a.sources.copyConfig()
	cfg.Sources = []customsource.SourceConfig{{Enabled: true, Type: "http", Name: "FM fixture", Endpoint: srv.URL + "/resolve"}}
	publishFixture(t, a, cfg)
	a.library.likes.Tracks = []model.Track{{Artists: []model.Artist{{Name: "Fixture"}}}}
	a.fmFetchLikedCatalogIfNeeded()
	defer a.fm.cancelSearch()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("FM search not started")
	}
	gen, manager := a.fm.gen, a.pl.CustomSources.Load()
	cfg.Enabled = false
	publishFixture(t, a, cfg)
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("server still processing disabled FM source")
	}
	if a.fm.searching || a.fm.cancel != nil || a.fm.gen == gen {
		t.Fatal("search not invalidated")
	}
	a.fm.searching = true
	a.finishFMSearch(gen, manager, []model.Track{{ID: 123, Name: "Old"}})
	if !a.fm.searching || len(a.catalog.tracks) > 0 {
		t.Fatal("late callback displaced new search or leaked old data")
	}
}

func TestRuntimeSourceLocalFM(t *testing.T) {
	a := customSourceApp(t, testCustomSources)
	a.fm.queue = []model.Track{{Name: "Local", LocalPath: "fixture.flac"}, {ID: 99, Name: "Remote"}}
	cfg := a.sources.copyConfig()
	cfg.Enabled = false
	publishFixture(t, a, cfg)
	if cur := a.fmCurrent(); cur == nil || cur.LocalPath != "fixture.flac" || len(a.fm.queue) != 1 {
		t.Fatal("local selection lost or stale queue survived")
	}
}

func TestRuntimeSourceOrder(t *testing.T) {
	a := customSourceApp(t, testCustomSources)
	cfg := a.sources.copyConfig()
	cfg.Sources = append(cfg.Sources, customsource.SourceConfig{Enabled: true, Type: "http", Name: "Second", Endpoint: "http://127.0.0.1:30003/resolve"})
	publishFixture(t, a, cfg)
	before := a.sources.runtimeRev
	cfg.Sources[0], cfg.Sources[1] = cfg.Sources[1], cfg.Sources[0]
	publishFixture(t, a, cfg)
	if a.sources.runtimeRev == before {
		t.Fatal("changed priority did not retire prior source order")
	}
}

func TestRuntimeSourceLocalFollow(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		a := customSourceApp(t, testCustomSources)
		a.fm.active = true
		a.fm.playerQueue = []model.Track{{Name: "Local", LocalPath: "fixture.flac"}}
		if mixed {
			a.fm.playerQueue = append(a.fm.playerQueue, model.Track{Name: "Remote", SourceID: "retired"})
		}
		a.fm.queue = a.fm.playerQueue
		cfg := a.sources.copyConfig()
		cfg.Enabled = false
		publishFixture(t, a, cfg)
		if a.fm.active == mixed || (a.fm.playerQueue == nil) != mixed {
			t.Fatalf("unexpected following state after change, mixed=%t", mixed)
		}
	}
}
