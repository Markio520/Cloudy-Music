package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// customWindowButtonsWidth is the horizontal space taken by the thin divider
// and the three 32px circular window control buttons on Windows.
const customWindowButtonsWidth float32 = 118

func (a *app) customWindowButtons(c *ui.Context) bool {
	return runtime.GOOS == "windows" && c.TitleBar().Right == 0
}

func (a *app) titleBarRight(c *ui.Context) float32 {
	if r := c.TitleBar().Right; r > 0 {
		return r
	}
	if a.customWindowButtons(c) {
		return customWindowButtonsWidth
	}
	return 0
}

// windowButtons draws the unified circular soft-glow Minimize / Maximize / Close
// buttons on Windows when HideWindowButtons is enabled.
func (a *app) windowButtons(c *ui.Context, onDark bool) {
	ink := a.pal.muted
	hoverInk := a.pal.text
	divider := a.pal.muted.Alpha(0.24)
	if onDark {
		ink = white.Alpha(0.75)
		hoverInk = white
		divider = white.Alpha(0.22)
	}

	ui.Box(c.Key("win-sep")).Width(1).Height(14).Margin(0, 4).Radius(1).Background(divider)

	minBtn := windowCircleButton(c.Key("win-min"), iconWinMin, ink, hoverInk, false, "最小化").Tooltip("最小化")
	if minBtn.Clicked() && a.win != nil {
		a.win.Minimize()
	}

	maximized := a.win != nil && a.win.IsMaximized()
	maxIcon, maxLabel := iconWinMax, "最大化"
	if maximized {
		maxIcon, maxLabel = iconWinRestore, "还原"
	}
	maxBtn := windowCircleButton(c.Key("win-max"), maxIcon, ink, hoverInk, false, maxLabel).Tooltip(maxLabel)
	if maxBtn.Clicked() && a.win != nil {
		a.win.ToggleMaximize()
	}

	closeBtn := windowCircleButton(c.Key("win-close"), iconWinClose, ink, white, true, "关闭窗口").Tooltip("关闭")
	if closeBtn.Clicked() && a.win != nil {
		a.win.Close()
	}
}

func windowCircleButton(c *ui.Context, icon *ui.SVG, ink, hoverInk ui.Color, danger bool, label string) ui.Element {
	b := actionBase(c).Size(32, 32).Center().Radius(999).Label(label)
	lightVeil := c.Theme().Dark || luminance(ink) > 0.55
	bg := ui.Transparent
	fg := ink
	switch {
	case b.Pressed():
		fg = hoverInk
		if danger {
			bg = ui.Hex("#C22D3C")
		} else if lightVeil {
			bg = white.Alpha(0.17)
		} else {
			bg = ui.RGBA(0, 0, 0, 0.10)
		}
	case b.Hovered() || b.FocusVisible():
		fg = hoverInk
		if danger {
			bg = ui.Hex("#D93848")
		} else if lightVeil {
			bg = white.Alpha(0.11)
		} else {
			bg = ui.RGBA(0, 0, 0, 0.06)
		}
	}
	b.Background(animColorCtx(c, b, "bg", bg))
	b.TextColor(animColorCtx(c, b, "fg", fg))
	if contextMotion(c) == motionFull {
		pose := ui.Pose{}
		if b.Pressed() {
			pose.Scale = 0.88
		}
		b.AnimatePose(pose, ui.Snappy)
	}
	b.Children(func() { ui.Icon(c, icon).Size(14, 14) })
	return b
}
