package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func saveImportStep(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "import-rc8-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWelcomeSourceChoice(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			a, _, posts := sourceTester(t, "", 880, 630)
			a.settingsView.open = false
			a.settings.Appearance = theme
			a.route = route{page: pageHome}
			tt := ui.NewTester(a.view, 880, 630)
			tt.SetDark(theme == "dark")
			settle(tt)
			if err := tt.Click("导入音源"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !a.settingsView.open || a.settingsView.tab != settingsAccount || !a.sources.open || !tt.HasText("选择本地文件") {
				t.Fatalf("no welcome import chooser %v", tt.Texts())
			}
			saveImportStep(t, tt, theme)
			if err := tt.Click("取消"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.sources.open || a.sources.saving {
				t.Fatal("cancel left import active")
			}
			a.openImportChoice()
			settle(tt)
			path := filepath.Join(t.TempDir(), "合成.JSON")
			if err := os.WriteFile(path, []byte(droppedJSON), 0600); err != nil {
				t.Fatal(err)
			}
			a.finishSourcePicker([]string{path}, nil)
			wait(t, posts, "file preview")()
			settle(tt)
			if !tt.HasText("确认导入") || len(a.sources.config.Sources) != 0 {
				t.Fatal("missing read-only preview")
			}
			if err := tt.Click("确认导入"); err != nil {
				t.Fatal(err)
			}
			wait(t, posts, "save config")()
			settle(tt)
			if !a.sources.listOpen || len(a.sources.config.Sources) != 1 || a.sources.config.Sources[0].Enabled || a.pl.CustomSources.Load() != nil {
				t.Fatal("unexpected imported state")
			}
			a.settingsView.open = false
			settle(tt)
			if !tt.HasText("已有音源，尚未启用") || tt.HasText("欢迎使用 Cloudy Music") {
				t.Fatal(tt.Texts())
			}
			saveImportStep(t, tt, theme+"-disabled")
			if err := tt.Click("查看已导入的音源"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !a.sources.listOpen || a.sources.open || !a.settingsView.open {
				t.Fatal("imported entries not visible")
			}
			saveImportStep(t, tt, theme+"-listed")
			for _, enabled := range []bool{true, false} {
				if err := tt.Click("音源开关 1. Sample"); err != nil {
					t.Fatal(err)
				}
				wait(t, posts, "explicit activation")()
				settle(tt)
				cfg, err := readSources(a.sources.path)
				if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0].Enabled != enabled || (a.pl.CustomSources.Load() != nil) != enabled {
					t.Fatal("switch did not persist intended state")
				}
			}
		})
	}
}

func TestManualPausedGroupStaysPaused(t *testing.T) {
	a, _, posts := sourceTester(t, `{"version":1,"enabled":false,"sources":[{"type":"http","name":"Previously enabled","endpoint":"https://example.org/resolve","enabled":true},{"type":"http","name":"Second","endpoint":"https://another.example.org/resolve","enabled":false}]}`, 880, 630)
	a.setSourceEnabled(1, true)
	wait(t, posts, "paused selection")()
	if a.sources.config.Enabled || !a.sources.config.Sources[1].Enabled || a.pl.CustomSources.Load() != nil {
		t.Fatal("paused group activated")
	}
}

func TestImportChoiceLinkModes(t *testing.T) {
	choices := map[string]string{"JSON 配置链接": "json-url", "订阅音源包": "subscribe"}
	if desktopLX {
		choices["LX 脚本链接"] = "lx-link"
	}
	for label, mode := range choices {
		t.Run(mode, func(t *testing.T) {
			a, tt, _ := sourceTester(t, "", 880, 610)
			a.openImportChoice()
			settle(tt)
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !a.sources.open || a.sources.saving || a.sources.packs.dialog.mode != mode || !tt.HasText("预览") {
				t.Fatalf("wrong link mode %q %v", a.sources.packs.dialog.mode, tt.Texts())
			}
			if err := tt.Click("取消"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.sources.open || a.sources.saving {
				t.Fatal("link dialog not dismissed")
			}
		})
	}
}

func TestImportPickerRejectsUnexpectedInput(t *testing.T) {
	a, _, posts := sourceTester(t, "", 880, 600)
	a.openImportChoice()
	for _, paths := range [][]string{nil, {"unknown.exe"}, {"a.js", "b.json"}} {
		a.finishSourcePicker(paths, nil)
		if !a.sources.open || a.sources.saving || a.sources.packs.dialog.mode != importChoice || len(posts) != 0 {
			t.Fatal("unexpected file dispatched")
		}
	}
	a.settingsView.open = false
	a.finishSourcePicker([]string{"cancelled.json"}, nil)
	if a.sources.saving || len(posts) != 0 {
		t.Fatal("stale result accepted")
	}
}

func TestImportLateResultAndTrimmedDuplicates(t *testing.T) {
	a, tt, posts := sourceTester(t, "", 880, 620)
	path := filepath.Join(t.TempDir(), "import.json")
	if err := os.WriteFile(path, []byte(droppedJSON), 0600); err != nil {
		t.Fatal(err)
	}
	a.previewJSON(path, "")
	late := wait(t, posts, "read file")
	a.settingsView.tab = settingsPlayback
	settle(tt)
	a.settingsView.tab = settingsAccount
	late()
	settle(tt)
	if a.sources.open || a.sources.importing || a.sources.saving || len(a.sources.config.Sources) != 0 {
		t.Fatal("late preview survived navigation")
	}
	items, err := parseImportedSources([]byte(`[{"type":"http","name":" Demo ","endpoint":"https://a.example/resolve"},{"type":"http","name":"demo","endpoint":"https://b.example/resolve"}]`))
	if err != nil {
		t.Fatal(err)
	}
	got := a.sources.importCandidates(items)
	if len(got) != 1 || got[0].Name != "Demo" {
		t.Fatal("duplicate names survived trim")
	}
}
