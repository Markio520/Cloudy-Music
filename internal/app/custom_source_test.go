package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	t.Cleanup(a.sources.stopTest)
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

// A draft can be checked without publishing it, then saved and removed only after confirmation.
func TestCustomSourceEditor(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	click("+ 添加")
	click("手动添加接口…")
	saveFixFrame(t, tt, "sources-add.png")
	click("保存")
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
	click("保存")
	wait(t, posts, "save")()
	settle(tt)
	if a.sources.open || a.pl.CustomSources.Load() == nil {
		t.Fatal("saving first source did not enable the player")
	}
	cfg, err := readSources(a.sources.path)
	if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0].Endpoint != server.URL+"/resolve" || cfg.Sources[0].Name != "Library" {
		t.Fatalf("saved config=%+v, err=%v", cfg, err)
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
}

// Disabling or reordering a source changes both the saved order and the running player.
func TestCustomSourcePriority(t *testing.T) {
	a, tt, posts := sourceTester(t, testCustomSources, 1180, 780)
	tt.SetDark(true)
	settle(tt)
	s := &a.sources
	s.edit(-1, false)
	s.draft.Name, s.draft.Endpoint = "Second", "https://music.example/resolve"
	a.saveSourceDraft()
	wait(t, posts, "add second")()
	settle(tt)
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
	menu("2. Second", "上移")
	cfg, err := readSources(s.path)
	if err != nil || cfg.Sources[0].Name != "Second" || s.config.Sources[0] != cfg.Sources[0] {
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
	click("+ 添加")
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
