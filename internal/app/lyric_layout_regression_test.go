package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// At minimum width, a wrapped line at 160% can reach the tools' height.
// Keep even the last translation toggle outside the lyrics pane.
func TestLyricToolsClearPane(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricScale = 1.6
	a.npPointer = true
	left := npSideX(mainMinW)
	pane := left + npSideLeast + npGapX(mainMinW)
	tt := ui.NewTester(func(c *ui.Context) {
		a.lyricTools(c, 1, ui.Rect{X: left, Y: 460, W: npSideLeast}, lyricToolsAll)
	}, mainMinW, mainMinH)
	settle(tt)
	for _, name := range []string{"歌词字号减小", "歌词提前 0.1 秒", "原文下方显示音译"} {
		b, ok := tt.Find(name)
		if !ok || b.X < 8 || b.X+b.W > pane-8 {
			t.Errorf("tool %q found=%v bounds=%+v, lyrics start at %.1f", name, ok, b, pane)
		}
	}
}
