package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAboutCopyVersionAndMetadata(t *testing.T) {
	oldVer := mygo.App.Version()
	oldCommit, oldDate, oldChannel := buildCommit, buildDate, buildChannel
	oldCopy := copyText
	t.Cleanup(func() {
		mygo.App.SetVersion(oldVer)
		buildCommit, buildDate, buildChannel = oldCommit, oldDate, oldChannel
		copyText = oldCopy
	})
	mygo.App.SetVersion("1.2.3")
	buildCommit = "abcdef1234567890"
	buildDate = "2026-12-21"
	buildChannel = "候选测试版"
	var copied string
	copyText = func(s string) error { copied = s; return nil }

	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab, a.updates = true, settingsAbout, true
	tt := ui.NewTester(a.view, 960, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	arch := runtime.GOOS + "/" + runtime.GOARCH
	for _, want := range []string{"1.2.3", "abcdef1", "2026-12-21", arch, "复制版本信息"} {
		if !tt.HasText(want) {
			t.Fatalf("about page missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("复制版本信息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"1.2.3", "候选测试版", "abcdef1", "2026-12-21", arch} {
		if !strings.Contains(copied, want) {
			t.Fatalf("copied version text missing %q: %q", want, copied)
		}
	}
	if !tt.HasText("已复制版本信息") {
		t.Fatalf("expected toast text 已复制版本信息 on screen; texts=%v", tt.Texts())
	}

	// Searching by commit hash or platform finds the About block/row.
	a.settingsView.query = "abcdef1"
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Cloudy Music") || !tt.HasText("构建与平台") {
		t.Fatalf("searching commit hash did not find about metadata: %v", tt.Texts())
	}
}

// Save the independent About page in a small window for visual inspection.
func TestAboutFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	old := independent
	independent = true
	defer func() { independent = old }()
	defer mygo.App.SetName(mygo.App.Name())
	defer mygo.App.SetVersion(mygo.App.Version())
	mygo.App.SetName("Cloudy Music")
	mygo.App.SetVersion("1.0.0")
	for _, theme := range []string{"light", "dark"} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.UpdateChecks = true
		a.settingsView.open, a.settingsView.tab, a.updates = true, settingsAbout, true
		tt := ui.NewTester(a.view, 880, 580)
		tt.SetDark(theme == "dark")
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "about-"+theme+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
