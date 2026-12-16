package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
