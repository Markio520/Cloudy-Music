package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMotionPickStills writes the pane to choose in: CLOUDY_MOTION_PICK is
// where to.
func TestMotionPickStills(t *testing.T) {
	dir := os.Getenv("CLOUDY_MOTION_PICK")
	if dir == "" {
		t.Skip("set CLOUDY_MOTION_PICK to export the pane")
	}
	sweepShaderAlways = true
	defer func() { sweepShaderAlways = false }()
	_, lines := readPreview(t)
	for _, tc := range []struct {
		name  string
		w, h  int
		light bool
	}{{"dark", 880, 580, false}, {"light", 1180, 780, true}, {"200", 440, 290, false}} {
		m := newMotionRig(t, "focus", lines, tc.w, tc.h, func(a *app) {
			a.settings.Appearance = "dark"
			if tc.light {
				a.settings.Appearance = "light"
			}
		})
		m.tt.SetDark(!tc.light)
		m.at(msOf(2800), true)
		m.tt.Move(float32(tc.w)/2, float32(tc.h)/2)
		m.tt.Frame()
		if tc.name == "200" {
			m.tt.SetScale(2)
		}
		m.shot(t, filepath.Join(dir, tc.name+"-page.png"))
		if err := m.tt.Click("歌词动效"); err != nil {
			t.Fatal(err)
		}
		m.tt.Advance(2800 * time.Millisecond)
		m.shot(t, filepath.Join(dir, tc.name+"-pick.png"))
	}
}
