package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

const testCustomSources = `{"version":1,"enabled":true,"sources":[{"name":"Library","type":"http","enabled":true,"endpoint":"http://127.0.0.1:8080/resolve"}]}`

func customSourceApp(t *testing.T, config string) *app {
	t.Helper()
	a := newTestApp()
	dir := t.TempDir()
	if config != "" {
		if err := os.WriteFile(filepath.Join(dir, "custom-sources.json"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.sources.path = filepath.Join(dir, "custom-sources.json")
	cfg, err := readSources(a.sources.path)
	if err != nil {
		cfg = customsource.DefaultConfig()
	}
	a.sources.config = cfg
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.pl.CustomSources.Store(m)
	return a
}

// A grey song previously stopped at the privilege check before the player could try a fallback.
func TestCustomSourceGreySong(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		want         int
	}{
		{"missing", "", 0},
		{"disabled", `{"version":1,"enabled":false}`, 0},
		{"invalid", `{"enabled":true,`, 0},
		{"enabled", testCustomSources, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := customSourceApp(t, tc.config)
			tracks := []model.Track{{ID: 1, Fee: 1}, {ID: 2, Privilege: &model.Privilege{St: -1}}}
			for i := range tracks {
				calls := 0
				a.playGrey(tracks, i, func() { calls++ })
				if calls != tc.want || tracks[i].Playable() {
					t.Fatalf("track %d: %d playback choices, want %d; privilege playable=%v", i, calls, tc.want, tracks[i].Playable())
				}
			}
		})
	}
}

// sourceTester keeps the UI clock and the worker replies under test control.
func sourceTester(t *testing.T, config string, width, height int) (*app, *ui.Tester, chan func()) {
	t.Helper()
	was := independent
	independent = true
	t.Cleanup(func() { independent = was })
	a := customSourceApp(t, config)
	a.restored = true
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(filepath.Dir(a.sources.path), "settings.json")
	a.settingsView.open = true
	posts := make(chan func(), 16)
	a.sources.post = func(fn func()) { posts <- fn }
	t.Cleanup(func() {
		a.sources.stopTest()
		a.sources.stopFullTest()
	})
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		c.Root().Background(a.pal.bg)
		a.settingsPanel(c)
		a.sourceDialog(c)
		a.menuOverlay(c)
	}, width, height)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	return a, tt, posts
}

// A draft can be checked without publishing it, saved disabled with zero
// post-save requests, or explicitly enabled, and removed only after confirmation.
func TestCustomSourceEditor(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != http.MethodHead || r.URL.Path != "/resolve" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	a, tt, posts := sourceTester(t, "", 880, 580)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("添加")
	click("手动添加接口…")
	if a.sources.draft.Enabled {
		t.Fatal("manual HTTP draft must default to disabled")
	}
	saveFixFrame(t, tt, "sources-add.png")
	click("仅保存")
	if !a.sources.open || !a.sources.failed || a.sources.saving {
		t.Fatal("saved an empty service")
	}
	click("音源名称")
	tt.Type("Library")
	click("解析地址")
	tt.Type(server.URL + "/resolve")
	click("测试连接")
	if a.sources.cancel == nil {
		t.Fatalf("no connection test for %+v", a.sources.draft)
	}
	for a.sources.cancel != nil {
		wait(t, posts, "health check")()
	}
	if a.sources.failed || a.pl.CustomSources.Load() != nil {
		t.Fatalf("checking draft: %q, snapshot=%p", a.sources.message, a.pl.CustomSources.Load())
	}
	hitsBeforeSave := hits.Load()
	click("仅保存")
	wait(t, posts, "save disabled")()
	settle(tt)
	if a.sources.open || a.pl.CustomSources.Load() != nil {
		t.Fatal("saving disabled source must not enable the player")
	}
	if hits.Load() != hitsBeforeSave {
		t.Fatalf("saving disabled source issued %d unexpected requests", hits.Load()-hitsBeforeSave)
	}
	cfg, err := readSources(a.sources.path)
	if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0].Enabled || cfg.Sources[0].Endpoint != server.URL+"/resolve" || cfg.Sources[0].Name != "Library" {
		t.Fatalf("saved config=%+v, err=%v", cfg, err)
	}
	// Explicitly enable the saved source via its switch.
	click("音源开关 1. Library")
	wait(t, posts, "enable source")()
	settle(tt)
	if a.pl.CustomSources.Load() == nil || !a.sources.config.Sources[0].Enabled {
		t.Fatal("explicitly enabling source did not activate the player")
	}
	saveFixFrame(t, tt, "sources-list.png")
	rightClick := func(label string) {
		t.Helper()
		if err := tt.RightClick(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("1. Library · 自定义")
	click("编辑音源…")
	if a.sources.draft.Endpoint != cfg.Sources[0].Endpoint {
		t.Fatal("draft lost the saved address")
	}
	click("取消")
	rightClick("1. Library · 自定义")
	click("编辑音源…")
	click("检测地址")
	tt.Type(server.URL + "/health")
	click("保存")
	wait(t, posts, "save edited source")()
	settle(tt)
	if a.sources.config.Sources[0].HealthEndpoint != server.URL+"/health" {
		t.Fatal("edit was not applied")
	}
	click("检测已启用的音源")
	for a.sources.cancel != nil {
		wait(t, posts, "check all")()
	}
	if len(a.sources.status) != 1 || a.sources.status[0] == "" {
		t.Fatal("no source test result")
	}
	settle(tt)
	saveFixFrame(t, tt, "sources-checked.png")
	rightClick("1. Library · 自定义")
	click("删除音源…")
	saveFixFrame(t, tt, "sources-remove.png")
	if !a.sources.removing || len(a.sources.config.Sources) != 1 {
		t.Fatal("deleted without confirmation")
	}
	click("确认删除")
	wait(t, posts, "delete")()
	if a.pl.CustomSources.Load() != nil || len(a.sources.config.Sources) != 0 {
		t.Fatal("still playing from removed source")
	}
	// Explicit "保存并启用" flow activates the newly added manual source.
	settle(tt)
	click("添加")
	click("手动添加接口…")
	click("音源名称")
	tt.Type("ActiveLib")
	click("解析地址")
	tt.Type(server.URL + "/resolve")
	click("保存并启用")
	wait(t, posts, "save and enable")()
	settle(tt)
	if a.sources.open || a.pl.CustomSources.Load() == nil || len(a.sources.config.Sources) != 1 || !a.sources.config.Sources[0].Enabled || !a.sources.config.Enabled {
		t.Fatalf("save and enable did not activate source: cfg=%+v, mgr=%v", a.sources.config, a.pl.CustomSources.Load())
	}
}

// Disabling or reordering a source changes both the saved order and the running player.
func TestCustomSourcePriority(t *testing.T) {
	a, tt, posts := sourceTester(t, testCustomSources, 1180, 780)
	tt.SetDark(true)
	settle(tt)
	s := &a.sources
	s.edit(-1, false)
	if s.draft.Enabled {
		t.Fatal("new draft should default to disabled")
	}
	s.draft.Name, s.draft.Endpoint = "Second", "https://music.example/resolve"
	a.saveSourceDraft()
	wait(t, posts, "add second disabled")()
	settle(tt)
	if s.config.Sources[1].Enabled {
		t.Fatal("newly saved manual source unexpectedly enabled")
	}
	saveFixFrame(t, tt, "sources-dark.png")
	menu := func(name, action string) {
		t.Helper()
		if err := tt.RightClick(name + " · 自定义"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if err := tt.Click(action); err != nil {
			t.Fatal(err)
		}
		wait(t, posts, action)()
		settle(tt)
	}
	menu("2. Second", "启用")
	menu("2. Second", "上移")
	cfg, err := readSources(s.path)
	if err != nil || cfg.Sources[0].Name != "Second" || !cfg.Sources[0].Enabled || s.config.Sources[0] != cfg.Sources[0] {
		t.Fatalf("priority not saved: %+v, %v", cfg, err)
	}
	menu("1. Second", "停用")
	menu("2. Library", "停用")
	if a.pl.CustomSources.Load() != nil {
		t.Fatal("all services stopped but still resolving")
	}
	menu("1. Second", "启用")
	if a.pl.CustomSources.Load() == nil {
		t.Fatal("enabled service was not published")
	}
}

// A failed write keeps the previous resolver active and the draft available to retry.
func TestCustomSourceWriteFailure(t *testing.T) {
	a, _, posts := sourceTester(t, testCustomSources, 880, 580)
	prev := a.pl.CustomSources.Load()
	s := &a.sources
	s.path = filepath.Join(s.path, "not-a-folder")
	s.edit(0, false)
	s.draft.Name = "Changed"
	a.saveSourceDraft()
	wait(t, posts, "failed write")()
	if !s.failed || !s.open || s.config.Sources[0].Name != "Library" || a.pl.CustomSources.Load() != prev {
		t.Fatal("failed save replaced the active manager or closed the editor")
	}
}

// An imported list cannot switch on an untrusted service or replace existing addresses.
func TestCustomSourceImport(t *testing.T) {
	a, _, posts := sourceTester(t, testCustomSources, 880, 580)
	active := a.sources.config.Sources[0]
	draft := customsource.SourceConfig{Name: "New", Endpoint: "https://music.example/resolve", Type: "http", Enabled: true}
	conflict := draft
	conflict.Name = "library"
	bad := draft
	bad.Endpoint = "file:///invalid"
	a.appendSources([]customsource.SourceConfig{active, conflict, bad, draft, draft})
	wait(t, posts, "append disabled sources")()
	cfg, err := readSources(a.sources.path)
	if err != nil || len(cfg.Sources) != 2 || cfg.Sources[0] != active || cfg.Sources[1].Enabled || cfg.Sources[1].Name != "New" || a.pl.CustomSources.Load().AllowsURL(draft.Endpoint) {
		t.Fatalf("unexpected import: %+v, err=%v", cfg, err)
	}
}

// The online switch updates live playback, and quality and failover choices survive a reload.
func TestCustomSourceSwitches(t *testing.T) {
	a, tt, posts := sourceTester(t, testCustomSources, 1180, 780)
	toggle := func(name string) {
		t.Helper()
		if err := tt.Click(name + "开关"); err != nil {
			t.Fatal(err)
		}
		wait(t, posts, name)()
		settle(tt)
	}
	toggle("无法播放时自动换源")
	toggle("优先 Hi-Res")
	if err := tt.Click("配置与维护"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	toggle("启用单独添加的音源")
	if a.pl.CustomSources.Load() != nil {
		t.Fatal("disabled manager remained active")
	}
	a.reloadSources()
	wait(t, posts, "reload source settings")()
	s := a.sources.config
	if s.Enabled || s.PreferHiRes || !s.DisableFailover {
		t.Fatalf("options lost: %+v", s)
	}
	toggle("启用单独添加的音源")
	if a.pl.CustomSources.Load() == nil {
		t.Fatal("manager not restored")
	}
}

// Startup used to insert online sources even after the listener saved an empty list.
func TestCustomSourceEmptyRestart(t *testing.T) {
	for _, raw := range []string{"", "{}", `{"version":1,"enabled":true,"sources":[]}`} {
		a := customSourceApp(t, raw)
		posts := make(chan func(), 1)
		a.sources.post = func(fn func()) { posts <- fn }
		for i := 0; i < 2; i++ {
			a.reloadSources()
			wait(t, posts, "reload empty source list")()
			if a.sources.invalid || len(a.sources.config.Sources) != 0 || a.pl.CustomSources.Load() != nil {
				t.Fatalf("unexpected sources after reload of %q", raw)
			}
			if err := writeSources(a.sources.path, a.sources.config); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Creating a private library must not enable requests or save credentials with the source.
func TestPrivateLibraryEditor(t *testing.T) {
	a, tt, posts := sourceTester(t, "", 1100, 830)
	t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", "[]")
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("添加")
	click("连接音乐服务器…")
	click("音源名称")
	tt.Type("自建音乐库")
	click("曲库地址")
	tt.Type("https://example.invalid/dav/")
	click("测试连接")
	for a.sources.cancel != nil {
		wait(t, posts, "test library")()
	}
	if !a.sources.failed {
		t.Fatal("no credentials")
	}
	settle(tt)
	saveFixFrame(t, tt, "library-failure.png")
	click("保存")
	wait(t, posts, "save library")()
	cfg, err := readSources(a.sources.path)
	if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0].Type != "webdav" || cfg.Sources[0].Enabled || a.pl.CustomSources.Load() != nil {
		t.Fatal("library published without opt-in")
	}
}

func TestSourcePrimaryAndSecondaryActions(t *testing.T) {
	a, tt, posts := sourceTester(t, testCustomSources, 1100, 810)
	row := "1. Library · 自定义"
	saveFixFrame(t, tt, "v5-sources.png")
	if err := tt.Click("音源开关 1. Library"); err != nil {
		t.Fatal(err)
	}
	wait(t, posts, "switch")()
	settle(tt)
	if a.menu.open || a.sources.config.Sources[0].Enabled {
		t.Fatal("toggle also opened management or failed to disable")
	}
	for _, action := range []struct {
		label string
		click func(string) error
	}{
		{row, tt.RightClick}, {row, tt.Click}, {"更多操作 " + row, tt.Click},
	} {
		tt.Advance(500 * time.Millisecond)
		if err := action.click(action.label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !a.menu.open || !tt.HasText("编辑音源…") || !tt.HasText("删除音源…") {
			t.Fatal("missing menu", action.label, tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		// The native menu uses wall time to guard against a second press.
		a.menu.closedAt = time.Now().Add(-time.Second)
	}
}

// Rendering the sources page must never mutate MinKbps/StrictLossless before unrelated switches save.
func TestCustomSourceNoRenderMutation(t *testing.T) {
	a, tt, posts := sourceTester(t, testCustomSources, 1180, 780)
	if a.sources.config.MinKbps != 0 || a.sources.config.StrictLossless {
		t.Fatalf("expected legacy zero MinKbps fixture, got %+v", a.sources.config)
	}
	if err := tt.Click("优先 Hi-Res开关"); err != nil {
		t.Fatal(err)
	}
	wait(t, posts, "toggle hires")()
	settle(tt)
	saved, err := readSources(a.sources.path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.MinKbps != 0 || saved.StrictLossless {
		t.Fatalf("unrelated switch silently mutated quality settings: MinKbps=%d StrictLossless=%v", saved.MinKbps, saved.StrictLossless)
	}
}

// Long source names must rely on layout shrinking + tooltip rather than hard 25-rune truncation.
func TestCustomSourceLongNameNoHardTruncation(t *testing.T) {
	longName := "这是一个超过二十五个汉字的私人高清无损音乐曲库名称用于验证不截断"
	cfg := `{"version":1,"enabled":true,"sources":[{"name":"` + longName + `","type":"http","enabled":true,"endpoint":"http://127.0.0.1:8080/resolve"}]}`
	_, tt, _ := sourceTester(t, cfg, 1180, 780)
	if !tt.HasText(longName) {
		t.Fatalf("long source name was truncated before layout: %v", tt.Texts())
	}
}

// checkFullSpec falls back from unsupported empty-query browse, tries multiple candidates,
// reports distinct stages, and uses its own cancel state independent of connection checks.
func TestCheckFullSpecStagesAndCancel(t *testing.T) {
	t.Run("unsupported empty browse", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/resolve":
				if r.Method == http.MethodHead {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			case "/search":
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()
		cfg := `{"version":1,"enabled":true,"sources":[{"name":"SearchOnly","type":"http","enabled":true,"endpoint":"` + srv.URL + `/resolve"}]}`
		a, _, posts := sourceTester(t, cfg, 980, 700)
		a.checkFull(0)
		for a.sources.fullCancel != nil {
			wait(t, posts, "full check status")()
		}
		got := a.sources.status[0]
		if !strings.Contains(got, "不支持空关键词浏览") {
			t.Fatalf("got status %q, want empty-browse explanation", got)
		}
	})

	t.Run("fallback query and multi-candidate pass", func(t *testing.T) {
		wav := offlineWAV(44100)
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/resolve":
				if r.Method == http.MethodHead {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				var req struct {
					ID int64 `json:"id"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				if req.ID == 1 {
					// First candidate returns broken audio to verify retry on second candidate.
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]any{"url": srv.URL + "/broken.wav", "codec": "wav"})
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"url": srv.URL + "/ok.wav", "codec": "wav", "durationMs": 1000})
			case "/search":
				var req struct {
					Query string `json:"query"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				if req.Query == "" {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"tracks": []map[string]any{
						{"id": 1, "title": "BadFirst", "artists": []string{"A"}, "durationMs": 1000},
						{"id": 2, "title": "GoodSecond", "artists": []string{"A"}, "durationMs": 1000},
					},
				})
			case "/broken.wav":
				w.Write([]byte("not-a-wav"))
			case "/ok.wav":
				w.Header().Set("Content-Type", "audio/wav")
				w.Write(wav)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		cfg := `{"version":1,"enabled":true,"sources":[{"name":"Multi","type":"http","enabled":true,"endpoint":"` + srv.URL + `/resolve"}]}`
		a, _, posts := sourceTester(t, cfg, 980, 700)
		a.settings.SearchHistory = []string{"测试关键词"}
		a.checkFull(0)
		var seen []string
		for a.sources.fullCancel != nil {
			wait(t, posts, "full check stage")()
			seen = append(seen, a.sources.status[0])
		}
		if a.sources.status[0] != "完整解码通过" {
			t.Fatalf("final status=%q, stages=%v", a.sources.status[0], seen)
		}
		if !strings.Contains(strings.Join(seen, "|"), "搜索成功") || !strings.Contains(strings.Join(seen, "|"), "首帧可解码") {
			t.Fatalf("missing distinct stages: %v", seen)
		}
	})

	t.Run("independent cancel button", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			select {
			case <-r.Context().Done():
			case <-release:
			}
		}))
		defer srv.Close()
		defer close(release)
		cfg := `{"version":1,"enabled":true,"sources":[{"name":"Slow","type":"http","enabled":true,"endpoint":"` + srv.URL + `/resolve","healthEndpoint":"` + srv.URL + `/health"}]}`
		a, tt, posts := sourceTester(t, cfg, 1080, 720)
		a.checkFull(0)
		settle(tt)
		if a.sources.cancel != nil {
			t.Fatal("full decode test collided with connection check cancel")
		}
		if !tt.HasText("取消测试") {
			t.Fatalf("cancel button not shown during full decode: %v", tt.Texts())
		}
		// Connection check can run independently while full-decode is running.
		if err := tt.Click("检测已启用的音源"); err != nil {
			t.Fatal(err)
		}
		for a.sources.cancel != nil {
			wait(t, posts, "connection check")()
		}
		settle(tt)
		if err := tt.Click("取消测试"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if a.sources.fullCancel != nil || a.sources.status[0] != "已取消解码测试" {
			t.Fatalf("cancel failed: fullCancel=%v status=%q", a.sources.fullCancel, a.sources.status[0])
		}
	})
}
