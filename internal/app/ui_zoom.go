package app

import (
	"math"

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

// fitZoom keeps the main window as large as its zoom needs, growing it
// within the screen as the zoom, or the screen, changes.
func (a *app) fitZoom() {
	if a.win == nil {
		return
	}
	area := a.mainWorkArea()
	w, h := mainMinSize(a.uiZoom(), area)
	if least := [2]int{w, h}; a.minSize != least {
		a.minSize = least
		a.win.SetMinimumSize(w, h)
	}
	if a.win.IsMaximized() || a.win.IsFullScreen() || a.win.IsMinimized() {
		return
	}
	b := a.win.Bounds()
	if b.Width >= w && b.Height >= h {
		return
	}
	b.Width, b.Height = max(b.Width, w), max(b.Height, h)
	b.X = clampInt(b.X, area.X, area.X+area.Width-b.Width)
	b.Y = clampInt(b.Y, area.Y, area.Y+area.Height-b.Height)
	a.win.SetBounds(b)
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
