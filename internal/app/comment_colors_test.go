package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/netease"
)

// Plain panes take the chosen accent in both themes.
func TestPlainPanesTakeTheChosenColor(t *testing.T) {
	for _, dark := range []bool{true, false} {
		th := ui.LightTheme()
		if dark {
			th = ui.DarkTheme()
		}
		grey := paletteFor(th).pane
		blue := themeAccent(paletteFor(th), "#3D7BD9").pane
		if blue == grey || int(blue.B)-int(blue.R) < int(grey.B)-int(grey.R)+8 {
			t.Errorf("dark %v: with the blue chosen the pane is %v, from %v", dark, blue, grey)
		}
	}
}

// Following the cover, the buttons take its color, with ink chosen for it,
// and the window and the panes keep the color chosen: they changed with
// every song once, which was taken back (54fd5fa).
func TestFollowingTheCoverLeavesTheSurfaces(t *testing.T) {
	a, tt, _ := coverApp(t)
	url := "http://cover/2.jpg"
	a.pl.Cue([]netease.Track{
		{ID: 1, Name: "一"},
		{ID: 2, Name: "二", Album: netease.Album{PicURL: url}},
	})
	a.pl.Next()
	warm := ui.Hex("#E0A526")
	a.art.add(coverfile.Sized(url, 600)+"#backdrop", &artwork{tint: warm})
	a.settings.Accent, a.settings.AccentCover = "#3D7BD9", true
	tt.SetDark(true)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	chosen := themeAccent(paletteFor(ui.DarkTheme()), "#3D7BD9")
	cover, ok := a.coverAccent()
	if !ok || a.pal.accent != cover || a.pal.onAccent != inkOnAccent(cover) {
		t.Errorf("following the cover: accent %v on %v, want %v on %v", a.pal.accent, a.pal.onAccent, cover, inkOnAccent(cover))
	}
	if a.pal.bg != chosen.bg || a.pal.sidebar != chosen.sidebar || a.pal.pane != chosen.pane {
		t.Errorf("following the cover, the surfaces changed: bg %v sidebar %v pane %v, want %v %v %v",
			a.pal.bg, a.pal.sidebar, a.pal.pane, chosen.bg, chosen.sidebar, chosen.pane)
	}
}
