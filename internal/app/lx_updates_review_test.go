//go:build windows && amd64

package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func reviewLXSource() customsource.SourceConfig {
	return customsource.SourceConfig{Type: "lx", Name: "Synthetic", Script: lxFixture, Endpoint: "https://music.example", Enabled: true, ScriptURL: "https://updates.example/source.js", ScriptAuto: true}
}

func TestLXReviewSnapshotIntegrity(t *testing.T) {
	old := reviewLXSource()

	candidate, err := readLXImport(strings.NewReader(lxFixture + "\n// v2"))
	if err != nil {
		t.Fatal(err)
	}
	old.PreviousScript = candidate.spec.Script
	s := sourceSettings{config: customsource.Config{Enabled: true, Sources: []customsource.SourceConfig{old}}}
	forged := lxReview(customsource.SourceConfig{Type: "lx", Script: lxFixture + "\n// unrelated version"})
	if r, e := lxChange(old, forged, 0, s.rev, true); e == nil && s.currentLX(r) {
		t.Fatal("accepted rollback outside the recorded history")
	}
	for _, rollback := range []bool{false, true} {
		r, err := lxChange(old, candidate, 0, s.rev, rollback)
		if err != nil || !s.currentLX(r) {
			t.Fatal("valid snapshot rejected", err)
		}
		for _, m := range []struct {
			name   string
			change func(*customsource.SourceConfig)
		}{
			{"approval", func(c *customsource.SourceConfig) { c.ScriptAuto = !c.ScriptAuto }},
			{"previous", func(c *customsource.SourceConfig) { c.PreviousScript = "unreviewed" }},
			{"name", func(c *customsource.SourceConfig) { c.Name = "changed" }},
			{"body", func(c *customsource.SourceConfig) { c.Script += "\n// changed" }},
			{"permission", func(c *customsource.SourceConfig) { c.Endpoint = "https://new.example" }},
			{"url", func(c *customsource.SourceConfig) { c.ScriptURL = "https://new.example/a.js" }},
			{"enabled", func(c *customsource.SourceConfig) { c.Enabled = !c.Enabled }},
		} {
			altered := *r
			m.change(&altered.spec)
			if s.currentLX(&altered) {
				t.Errorf("accepted mutation %s rollback=%v", m.name, rollback)
			}
		}
	}
}

func TestLXReviewDelayedCheck(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, lxFixture+"\n// v2")
	}))
	defer srv.Close()
	for _, tc := range []string{"disabled", "paused", "global-off", "removed", "replaced", "reload"} {
		t.Run(tc, func(t *testing.T) {
			a := customSourceApp(t, "")
			s := &a.sources
			posts := make(chan func(), 8)
			s.post = func(fn func()) { posts <- fn }
			t.Cleanup(s.lx.stop)
			item := reviewLXSource()
			item.ScriptURL = srv.URL + "/source.js"
			s.config = customsource.DefaultConfig()
			s.config.Sources = []customsource.SourceConfig{item}
			a.scheduleLX()
			old := s.lx.checks[item.Endpoint]
			a.checkLXDue(time.Now(), srv.Client().Transport)
			finish := wait(t, posts, "delayed update response")
			switch tc {
			case "disabled":
				s.config.Sources[0].Enabled = false
			case "paused":
				s.config.Sources[0].ScriptAuto = false
			case "global-off":
				s.config.Enabled = false
			case "removed":
				s.config.Sources = nil
			case "replaced":
				s.config.Sources[0].Script += "\n// v3"
			case "reload":
				s.lx.stop()
			}
			s.rev++
			a.scheduleLX()
			finish()
			if old.pending != nil || old.available {
				t.Fatal("stale response staged")
			}
			if next := s.lx.checks[item.Endpoint]; next != nil {
				if tc != "replaced" && tc != "reload" || next == old || next.available || next.pending != nil {
					t.Fatal("stale check survived")
				}
			} else if s.lx.timer != nil {
				t.Fatal("timer remained after disable")
			}
		})
	}
	if hits.Load() != 6 {
		t.Fatal("wrong number of requests", hits.Load())
	}
}

func TestLXReviewStalePreflightCannotDiscardNewUpdate(t *testing.T) {
	a := customSourceApp(t, "")
	s := &a.sources
	a.settingsView.open = true
	posts := make(chan func(), 8)
	s.post = func(fn func()) { posts <- fn }
	t.Cleanup(s.lx.stop)
	old := reviewLXSource()
	s.config = customsource.DefaultConfig()
	s.config.Sources = []customsource.SourceConfig{old}
	a.scheduleLX()
	review, err := lxChange(old, lxReview(customsource.SourceConfig{Type: "lx", Script: lxFixture + "\n// v2"}), 0, s.rev, false)
	if err != nil {
		t.Fatal(err)
	}
	s.openPack("lx-update", sourcepack.Preview{})
	s.packs.dialog.lx = review
	a.commitLXChange(review)
	var finish func()
	select {
	case finish = <-posts:
	case <-time.After(12 * time.Second):
		t.Fatal("worker timeout")
	}
	s.config.Sources[0].Script += "\n// v3"
	s.rev++
	a.scheduleLX()
	current := s.lx.checks[old.Endpoint]
	next, err := lxChange(current.installed, lxReview(customsource.SourceConfig{Type: "lx", Script: lxFixture + "\n// v4"}), 0, s.rev, false)
	if err != nil {
		t.Fatal(err)
	}
	current.available, current.pending = true, next
	finish()
	if s.saving || !s.failed || current.pending != next || !current.available || s.config.Sources[0] != current.installed {
		t.Fatal("late initialization discarded a newer pending update")
	}
}

func TestLXReviewLocalOnlyMetadata(t *testing.T) {
	for _, field := range []string{`"scriptAuto":true`, `"scriptURL":"https://private.example/v1"`, `"previousScript":"local-only"`} {
		decorated := `{"name":"manual","type":"http","endpoint":"https://manual.example/resolve",` + field + `}`
		for _, input := range []string{"[" + decorated + "]", `{"version":1,"sources":[` + decorated + `],"enabled":true}`} {
			if _, err := parseImportedSources([]byte(input)); err == nil {
				t.Fatal("accepted local-only fields")
			}
		}
	}
	s := sourceSettings{config: customsource.Config{Sources: []customsource.SourceConfig{{Type: "http", PreviousScript: "private"}, {Type: "http", ScriptURL: "https://private.example"}, {Type: "http", ScriptAuto: true}, {Type: "http", Name: "allowed"}}}}
	out := s.exportConfig()
	if len(out.Sources) != 1 || out.Sources[0].Name != "allowed" || len(s.config.Sources) != 4 {
		t.Fatal("export leaked local-only fields or mutated settings")
	}
}

func TestLXReviewStagingBudget(t *testing.T) {
	const count = 11
	const scriptBytes = 240 << 10
	body := "// update\n" + strings.Repeat(" ", scriptBytes-len("// update\n"))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
	defer srv.Close()
	a := customSourceApp(t, "")
	s := &a.sources
	posts := make(chan func(), 16)
	s.post = func(fn func()) { posts <- fn }
	t.Cleanup(s.lx.stop)
	s.config = customsource.DefaultConfig()
	for i := 0; i < count; i++ {
		c := reviewLXSource()
		c.Name = fmt.Sprintf("studio %d", i)
		c.Endpoint = fmt.Sprintf("https://studio%d.example", i)
		c.ScriptURL = srv.URL + "/demo.js"
		c.Script = "const v=1;"
		s.config.Sources = append(s.config.Sources, c)
	}
	a.scheduleLX()
	for i := 0; i < count; i++ {
		a.checkLXDue(time.Now(), srv.Client().Transport)
		wait(t, posts, "bounded staging")()
	}
	used, deferred := 0, 0
	for _, c := range s.lx.checks {
		if !c.available || c.failures > 0 {
			t.Fatal("missing staged update notice")
		}
		if c.pending == nil {
			deferred++
			continue
		}
		used += len(c.pending.spec.Script)
	}
	if deferred == 0 || used == 0 || used > 2<<20 {
		t.Fatalf("cached=%d deferred=%d", used, deferred)
	}
}
