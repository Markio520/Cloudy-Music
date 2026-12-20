package app

import "testing"

type redrawProbe struct {
	visible, minimized bool
	frames             int
}

func (w *redrawProbe) IsVisible() bool   { return w.visible }
func (w *redrawProbe) IsMinimized() bool { return w.minimized }
func (w *redrawProbe) Invalidate()       { w.frames++ }

func TestRedrawSkipsHiddenAndMinimizedWindows(t *testing.T) {
	w := &redrawProbe{}
	invalidateIfShown(w)
	w.visible, w.minimized = true, true
	invalidateIfShown(w)
	if w.frames != 0 {
		t.Fatalf("inactive window invalidated %d times", w.frames)
	}
	w.minimized = false
	invalidateIfShown(w)
	if w.frames != 1 {
		t.Fatalf("restored window got %d invalidations", w.frames)
	}
}

func TestRedrawTargetsOpenTray(t *testing.T) {
	tray := &testTrayPopup{visible: true}
	a := newTestApp()
	a.trayPopup = tray
	a.invalidateWindows(redrawMain)
	a.invalidateWindows(redrawLyrics)
	if tray.invalidations != 0 {
		t.Fatal("unrelated updates redrew the tray")
	}
	a.invalidateWindows(redrawPlayback)
	if tray.invalidations != 1 {
		t.Fatalf("playback change produced %d tray redraws", tray.invalidations)
	}
	a.trayPopup = nil
	a.invalidateWindows(redrawPlayback)
	if tray.invalidations != 1 {
		t.Fatal("closed tray still received updates")
	}
}
