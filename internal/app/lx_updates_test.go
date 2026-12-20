package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/lxhost"
	"github.com/Markio520/Cloudy-Music/internal/lxworker"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// The packaged app and this test harness enter the same restricted helper.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--cloudy-lx-worker" {
		if !lxhost.WorkerRestricted() || lxworker.Run(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestLXSubscriptionReviewAndRollback(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	var hits atomic.Int32
	var body atomic.Value
	body.Store(lxFixture)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(body.Load().(string)))
	}))
	defer server.Close()
	a, tt, posts := sourceTester(t, "", 880, 610)
	s := &a.sources
	t.Cleanup(s.lx.stop)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	finish := func() {
		t.Helper()
		select {
		case post := <-posts:
			post()
		case <-time.After(12 * time.Second):
			t.Fatal("timeout")
		}
		settle(tt)
	}
	spec := customsource.SourceConfig{Type: "lx", Name: "曲库测试", Script: lxFixture, Endpoint: "https://music.example"}
	r := lxReview(spec)
	r.address = server.URL + "/new.js"
	s.openPack("lx-review", sourcepack.Preview{})
	s.packs.dialog.lx = r
	settle(tt)
	click("订阅更新提醒开关")
	saveFixFrame(t, tt, "lx-subscribe.png")
	click("确认导入")
	finish()
	if len(s.config.Sources) != 1 || !s.config.Sources[0].ScriptAuto || s.config.Sources[0].Enabled || s.lx.timer != nil {
		t.Fatalf("disabled subscriptions must not run: installed=%d subscribe=%t timer=%t saving=%t", len(s.config.Sources), r.subscribe, s.lx.timer != nil, s.saving)
	}
	if err := tt.RightClick("1. 曲库测试 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("启用")
	finish()
	old := s.config.Sources[0]
	if !old.Enabled || s.lx.timer == nil {
		t.Fatal("missing subscription timer")
	}
	now := time.Now()
	c := s.lx.checks[old.Endpoint]
	if c == nil {
		t.Fatal("missing check")
	}
	body.Store(strings.Replace(lxFixture, "music.example", "other.example", 1))
	a.checkLXDue(now, server.Client().Transport)
	finish()
	if hits.Load() != 1 || c.pending != nil || c.failures != 1 || s.config.Sources[0] != old {
		t.Fatal("permission expansion accepted")
	}
	a.checkLXDue(now.Add(time.Minute), server.Client().Transport)
	if c.cancel != nil {
		t.Fatal("backoff lost")
	}
	next := lxFixture + "\n// new version"
	body.Store(next)
	a.checkLXDue(now.Add(time.Hour), server.Client().Transport)
	finish()
	if c.pending == nil || s.config.Sources[0] != old || hits.Load() != 2 {
		t.Fatal("background check must only stage")
	}
	if err := tt.RightClick("1. 曲库测试 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("检查脚本更新…")
	saveFixFrame(t, tt, "lx-update.png")
	click("取消")
	if s.config.Sources[0] != old {
		t.Fatal("cancel changed installed bytes")
	}
	body.Store("different bytes")
	if err := tt.RightClick("1. 曲库测试 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("检查脚本更新…")
	click("确认更新")
	finish()
	if !s.saving {
		t.Fatal("update preflight", s.message)
	}
	finish()
	cfg, e := readSources(s.path)
	if e != nil || cfg.Sources[0].Script != next || cfg.Sources[0].PreviousScript != lxFixture || !cfg.Sources[0].Enabled || hits.Load() != 2 {
		t.Fatal("reviewed snapshot not installed", e)
	}
	if err := tt.RightClick("1. 曲库测试 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("停用")
	finish()
	if s.lx.timer != nil {
		t.Fatal("timer after disable")
	}
	if err := tt.RightClick("1. 曲库测试 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("回退脚本…")
	saveFixFrame(t, tt, "lx-rollback.png")
	click("确认回退")
	finish()
	finish()
	cfg, e = readSources(s.path)
	if e != nil || cfg.Sources[0].Script != lxFixture || cfg.Sources[0].Enabled || cfg.Sources[0].ScriptAuto || cfg.Sources[0].PreviousScript != next {
		t.Fatal("rollback failed")
	}
	if len(s.exportConfig().Sources) != 0 {
		t.Fatal("leaked subscription or old script")
	}
	// A broken replacement never reaches the persistent config.
	bad := lxReview(customsource.SourceConfig{Type: "lx", Script: "throw Error('sensitive')"})
	replacement, e := lxChange(cfg.Sources[0], bad, 0, s.rev, false)
	if e != nil {
		t.Fatal(e)
	}
	s.openPack("lx-update", sourcepack.Preview{})
	s.packs.dialog.lx = replacement
	a.commitLXChange(replacement)
	finish()
	if !s.failed || s.saving || strings.Contains(s.message, "sensitive") {
		t.Fatal("failure state")
	}
	after, err := readSources(s.path)
	if err != nil || after.Sources[0] != cfg.Sources[0] {
		t.Fatal("failed update wrote settings")
	}
}

func TestSubscriptionStaleReply(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(lxFixture + "\n// replacement")) }))
	defer srv.Close()
	a, _, posts := sourceTester(t, "", 880, 610)
	s := &a.sources
	defer s.lx.stop()
	old := customsource.SourceConfig{Type: "lx", Name: "已订阅", Script: lxFixture, Enabled: true, ScriptURL: srv.URL, ScriptAuto: true, Endpoint: "https://music.example"}
	s.config.Enabled = true
	s.config.Sources = []customsource.SourceConfig{old}
	a.scheduleLX()
	a.checkLXDue(time.Now(), srv.Client().Transport)
	var late func()
	select {
	case late = <-posts:
	case <-time.After(10 * time.Second):
		t.Fatal("missing update")
	}
	s.config.Sources[0].ScriptAuto = false
	a.scheduleLX()
	late()
	if len(s.lx.checks) != 0 || s.lx.timer != nil || s.config.Sources[0].Script != old.Script {
		t.Fatal("paused subscription revived")
	}
}

func TestSubscriptionMetadataCannotEnterJSON(t *testing.T) {
	for _, field := range []string{`"scriptURL":"https://example.invalid/s.js"`, `"scriptAuto":true`, `"previousScript":"hidden"`} {
		if _, err := parseImportedSources([]byte(`{"type":"http","name":"demo","endpoint":"https://music.example",` + field + "}")); err == nil {
			t.Error("accepted", field)
		}
	}
}
