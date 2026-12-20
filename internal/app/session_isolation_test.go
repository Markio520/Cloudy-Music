package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHiddenSessionIsolation(t *testing.T) {
	old, args := isolatedProfile, os.Args
	t.Cleanup(func() { isolatedProfile, os.Args = old, args })
	t.Setenv("CLOUDY_MCP_AUDIBLE", "0")
	os.Args = []string{"fixture", "--hidden"}
	a := newTestApp()
	s := &a.settings
	s.GlobalKeys, s.DeskLyrics, s.Exclusive, s.Volume = true, true, true, 0.7
	isolatedProfile = false
	a.applySessionIsolation()
	if !s.GlobalKeys || !s.DeskLyrics || !s.Exclusive || s.Volume != 0.7 {
		t.Fatal("ordinary hidden launch lost desktop preferences")
	}
	isolatedProfile = true
	a.applySessionIsolation()
	a.applyTray()
	if a.tray != nil || s.GlobalKeys || s.DeskLyrics || s.Exclusive || s.Volume != 0 {
		t.Fatal("isolated session acquired desktop integration or audio output settings")
	}
}

func TestIsolatedOutputControl(t *testing.T) {
	if !exclusiveOffered {
		t.Skip("platform does not offer exclusive output")
	}
	old := isolatedProfile
	t.Cleanup(func() { isolatedProfile = old })
	isolatedProfile = true
	a := newTestApp()
	a.settings.Exclusive = false
	for _, theme := range []string{"light", "dark"} {
		tt := ui.NewTester(func(c *ui.Context) {
			if theme == "dark" {
				c.SetTheme(ui.DarkTheme())
			}
			a.pal = paletteFor(c.Theme())
			c.Root().Background(a.pal.bg)
			// The plain settings row normally puts the explanation in a
			// tooltip. Settings search displays it under the label.
			k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false), plain: true, searching: true, query: "独占模式"}
			k.group("音频输出", func() { a.exclusiveRow(k) })
		}, 520, 155)
		settle(tt)
		if !tt.HasText("隔离测试使用共享输出，不独占音频设备") {
			t.Fatal("missing isolation explanation")
		}
		saveFixFrame(t, tt, "isolated-output-"+theme+".png")
		tt.ClickAt(486, 76)
		settle(tt)
		if a.settings.Exclusive {
			t.Fatal("isolated controls enabled exclusive output")
		}
	}
}
