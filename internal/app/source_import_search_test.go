package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestImportFromSettingsSearch(t *testing.T) {
	if !desktopLX {
		t.Skip("LX requires Windows x64")
	}
	a, tt, posts := sourceTester(t, "", 920, 680)
	a.pl.SetVolume(0)
	v, s := &a.settingsView, &a.sources
	v.tab, v.query = settingsAppearance, "LX"
	settle(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v %v", err, tt.Texts())
		}
		settle(tt)
	}
	click("+ 添加")
	click("导入文件或订阅链接…")
	click("LX 脚本链接")
	click("脚本下载地址")
	tt.Type("http://example.invalid")
	click("预览")
	wait(t, posts, "invalid script link")()
	settle(tt)
	if !s.open || !s.failed || s.message == "" || !tt.HasText(s.message) {
		t.Fatalf("missing inline error: %v", tt.Texts())
	}
	click("取消")
	path := filepath.Join(t.TempDir(), "demo.js")
	if err := os.WriteFile(path, []byte(lxFixture), 0600); err != nil {
		t.Fatal(err)
	}
	a.previewLX(path)
	wait(t, posts, "read script")()
	settle(tt)
	if !tt.HasText("确认导入") || s.packs.dialog.mode != "lx-review" || v.query != "LX" || v.tab != settingsAppearance {
		t.Fatal("search did not preserve preview and navigation")
	}
	click("取消")
	a.previewLX(path)
	late := wait(t, posts, "late script")
	v.query = "歌词"
	settle(tt)
	v.query = "LX"
	late()
	settle(tt)
	if s.open || s.saving || s.importing || len(s.config.Sources) != 0 {
		t.Fatal("late script revived after leaving the search")
	}
}

func TestImportPickerFromSettingsSearch(t *testing.T) {
	a, tt, posts := sourceTester(t, "", 920, 680)
	a.pl.SetVolume(0)
	a.settingsView.tab, a.settingsView.query = settingsPlayback, "导入音源"
	settle(tt)
	if err := tt.Click("+ 添加"); err != nil {
		t.Fatalf("%v %v", err, tt.Texts())
	}
	settle(tt)
	if err := tt.Click("导入文件或订阅链接…"); err != nil {
		t.Fatalf("%v %v", err, tt.Texts())
	}
	settle(tt)
	path := filepath.Join(t.TempDir(), "demo.json")
	if err := os.WriteFile(path, []byte(droppedJSON), 0600); err != nil {
		t.Fatal(err)
	}
	a.finishSourcePicker([]string{path}, nil)
	if !a.sources.importing {
		t.Fatal("selection silently ignored")
	}
	wait(t, posts, "read config")()
	settle(tt)
	if !tt.HasText("确认导入") || a.sources.packs.dialog.mode != "json-review" || len(a.sources.config.Sources) != 0 {
		t.Fatal("missing read-only file preview")
	}
}

func TestSearchExplainsDisabledSources(t *testing.T) {
	a, _, _ := sourceTester(t, `{"version":1,"enabled":false,"sources":[{"name":"Demo","type":"http","enabled":false,"endpoint":"https://example.invalid/music"}]}`, 880, 630)
	a.pl.SetVolume(0)
	a.settingsView.open = false
	a.route = route{page: pageSearch, query: "demo"}
	tt := ui.NewTester(a.view, 880, 630)
	settle(tt)
	if !tt.HasText("没有匹配的本地歌曲 · 音源未启用") {
		t.Fatal(tt.Texts())
	}
	a.sources.invalid = true
	settle(tt)
	if !tt.HasText("音源配置无法读取") {
		t.Fatal(tt.Texts())
	}
	a.catalog.filter = "local"
	settle(tt)
	if !tt.HasText("没有找到匹配的歌曲，试试其他歌名、歌手或专辑。") {
		t.Fatal(tt.Texts())
	}
}

func TestImportLinksFromSettingsSearch(t *testing.T) {
	// The JSON can be reviewed as a manual source, never as a signed pack.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(droppedJSON)) }))
	defer srv.Close()
	for _, tc := range []struct {
		query, field, mode string
		failed             bool
	}{
		{"导入音源", "音源链接", "json-review", false},
		{"订阅音源包", "订阅地址", "subscribe", true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			a, tt, posts := sourceTester(t, "", 920, 680)
			a.pl.SetVolume(0)
			a.settingsView.tab, a.settingsView.query = settingsPlayback, tc.query
			settle(tt)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatalf("%v %v", err, tt.Texts())
				}
				settle(tt)
			}
			click("+ 添加")
			if tc.mode == "json-review" {
				click("导入文件或订阅链接…")
				click("JSON 配置链接")
			} else {
				click("导入文件或订阅链接…")
				click("订阅音源包")
			}
			click(tc.field)
			tt.Type(srv.URL)
			click("预览")
			wait(t, posts, "preview reply")()
			settle(tt)
			s := &a.sources
			if !s.open || s.failed != tc.failed || s.packs.dialog.mode != tc.mode || tc.failed && (s.message == "" || !tt.HasText(s.message)) {
				t.Fatal(tt.Texts())
			}
			click("取消")
			if s.open || s.saving || len(s.config.Sources)+len(s.packs.entries) != 0 || a.pl.CustomSources.Load() != nil {
				t.Fatal("preview changed runtime state")
			}
		})
	}
}
