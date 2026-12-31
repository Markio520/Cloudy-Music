package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The zooms of the window the listener can choose, as a browser's: for
// screens of many pixels where text comes out small, or few where it is
// too large.
const (
	minUIZoom = 0.8
	maxUIZoom = 2
)

// The least window the interface is laid out for, as designed.
const (
	mainMinW = 880
	mainMinH = 580
)

// mainMinSize is the least the main window may be, zoomed by zoom, on a
// screen whose work area is area: as many times larger as the interface,
// as far as the screen goes.
func mainMinSize(zoom float32, area mygo.Rectangle) (w, h int) {
	z := max(1, zoom)
	w = max(mainMinW, min(int(math.Ceil(float64(mainMinW*z))), area.Width))
	h = max(mainMinH, min(int(math.Ceil(float64(mainMinH*z))), area.Height))
	return w, h
}

// mainScreen returns the work area of the screen a window at b is the most
// on, or the first's off them all, and whether it lies across to another: a
// quarter of it or more is there.
func mainScreen(areas []mygo.Rectangle, b mygo.Rectangle) (area mygo.Rectangle, across bool) {
	best, sum := 0, 0
	for _, r := range areas {
		w := min(b.X+b.Width, r.X+r.Width) - max(b.X, r.X)
		h := min(b.Y+b.Height, r.Y+r.Height) - max(b.Y, r.Y)
		if w <= 0 || h <= 0 {
			continue
		}
		sum += w * h
		if w*h > best {
			best, area = w*h, r
		}
	}
	if best == 0 && len(areas) > 0 {
		area = areas[0]
	}
	return area, (sum-best)*4 >= b.Width*b.Height && sum > best
}

// fitMain returns where the main window at b goes for it to be w×h at
// least, and with shrink no larger than area: within area where its size
// changes, and as it is where it does not.
func fitMain(b, area mygo.Rectangle, w, h int, shrink bool) mygo.Rectangle {
	to := b
	if shrink {
		to.Width, to.Height = min(b.Width, area.Width), min(b.Height, area.Height)
	}
	to.Width, to.Height = max(to.Width, w), max(to.Height, h)
	if to != b {
		to.X = clampInt(b.X, area.X, area.X+area.Width-to.Width)
		to.Y = clampInt(b.Y, area.Y, area.Y+area.Height-to.Height)
	}
	return to
}

// movedPause is how long after its last move the main window rests.
const movedPause = 250 * time.Millisecond

// mainMoved fits the main window to the screen it was moved to, once it
// rests there: never while the listener still holds it, so only where that
// can be told.
func (a *app) mainMoved() {
	if a.quitting {
		return
	}
	if _, known := primaryButtonDown(); !known {
		return
	}
	if a.moveRest == nil {
		a.moveRest = time.AfterFunc(movedPause, func() { a.post(a.fitMoved) })
		return
	}
	a.moveRest.Reset(movedPause)
}

func (a *app) stopMoveRest() {
	if a.moveRest != nil {
		a.moveRest.Stop()
		a.moveRest = nil
	}
}

func (a *app) fitMoved() {
	if a.quitting {
		return
	}
	if down, _ := primaryButtonDown(); down {
		a.mainMoved()
		return
	}
	a.fitWindow(true)
}

// fitZoom keeps the main window as large as its zoom needs, growing it
// within the screen as the zoom, or the screen, changes.
func (a *app) fitZoom() { a.fitWindow(false) }

// fitWindow is fitZoom, and with moved takes a window come to another
// screen down to what that one holds.
func (a *app) fitWindow(moved bool) {
	// Minimized it is on no screen: it fits as it is restored.
	if a.win == nil || a.win.IsMinimized() {
		return
	}
	// Where it is, hidden or not.
	b := a.win.Bounds()
	area, across := mainScreen(workAreas(), b)
	if area.Width <= 0 {
		return
	}
	w, h := mainMinSize(a.uiZoom(), area)
	if least := [2]int{w, h}; a.minSize != least {
		a.minSize = least
		a.win.SetMinimumSize(w, h)
	}
	if a.win.IsMaximized() || a.win.IsFullScreen() {
		return
	}
	shrink := moved && !across && a.fitArea != area
	if moved && !across || a.fitArea.Width == 0 {
		a.fitArea = area
	}
	if to := fitMain(b, area, w, h, shrink); to != b {
		a.win.SetBounds(to)
	}
}

// uiZoom is how much larger than as designed the main window shows
// everything.
func (a *app) uiZoom() float32 {
	if z := a.settings.UIZoom; z > 0 {
		return float32(math.Max(minUIZoom, math.Min(z, maxUIZoom)))
	}
	return 1
}

// zoomBy zooms the window by a step of 10%, or back to as designed for 0.
func (a *app) zoomBy(by float64) {
	z := 1.0
	if by != 0 {
		z = math.Round((float64(a.uiZoom())+by)*10) / 10
		z = math.Max(minUIZoom, math.Min(z, maxUIZoom))
	}
	if z == 1 {
		z = 0
	}
	if z == a.settings.UIZoom {
		return
	}
	a.settings.UIZoom = z
	a.changed()
}

// zoom zooms the main window as chosen, and takes Ctrl+= and Ctrl+- (⌘ on
// macOS) to zoom it in and out, and Ctrl+0 back, as browsers do.
func (a *app) zoom(c *ui.Context) {
	c.OnShortcut(ui.Cmd, ui.KeyEqual, func() { a.zoomBy(0.1) })
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyEqual, func() { a.zoomBy(0.1) })
	c.OnShortcut(ui.Cmd, ui.KeyMinus, func() { a.zoomBy(-0.1) })
	c.OnShortcut(ui.Cmd, ui.Key0, func() { a.zoomBy(0) })
	c.SetZoom(a.uiZoom())
}
