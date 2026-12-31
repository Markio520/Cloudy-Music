package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// customWindowButtonsWidth is the horizontal space taken by the thin divider
// and the three 32px circular window control buttons on Windows:
// 1+8(divider+margin) + 3*32(buttons) + 4*4(gaps) = 121.
const customWindowButtonsWidth float32 = 121

func (a *app) customWindowButtons(c *ui.Context) bool {
	return runtime.GOOS == "windows" && c.TitleBar().Right == 0 && !a.isNpFull()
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

// windowControlsOverlay mounts the Windows custom window controls in a single
// overlay layer above settings and modal dialogs (and below context menus),
// preventing duplicate MaximizeButton registration during page/Now Playing
// transitions and keeping the controls reachable while dialogs are open.
func (a *app) windowControlsOverlay(c *ui.Context, npOpen bool) {
	if !a.customWindowButtons(c) {
		return
	}
	show := !npOpen || a.npTopShown || a.dialogsUp > 0
	onDark := npOpen || a.npK >= 0.5
	maximized := a.win != nil && a.win.IsMaximized()
	right := float32(10)
	if maximized {
		right = 0
	}
	ui.Overlay(c, func() {
		row := ui.Row(c.Key("win-controls")).Absolute().Top(0).Right(right).Height(topBar(c)).Gap(4).AlignItems(ui.Center)
		if npOpen && a.dialogsUp == 0 {
			reveal(row, show)
		}
		row.Children(func() {
			a.windowButtons(c, onDark, maximized, show)
		})
	})
}

// windowButtons draws the unified circular soft-glow Minimize / Maximize / Close
// buttons on Windows when HideWindowButtons is enabled.
func (a *app) windowButtons(c *ui.Context, onDark, maximized, allowSnap bool) {
	ink := a.pal.muted
	hoverInk := a.pal.text
	divider := a.pal.muted.Alpha(0.24)
	if onDark {
		ink = white.Alpha(0.75)
		hoverInk = white
		divider = white.Alpha(0.22)
	}

	ui.Box(c.Key("win-sep")).Width(1).Height(14).Margin(0, 4).Background(divider)

	minBtn := a.windowCircleButton(c.Key("win-min"), iconWinMin, ink, hoverInk, false, false, "最小化").Tooltip("最小化")
	if minBtn.Clicked() && a.win != nil {
		a.win.Minimize()
	}

	maxIcon, maxLabel := iconWinMax, "最大化"
	if maximized {
		maxIcon, maxLabel = iconWinRestore, "还原"
	}
	maxBtn := a.windowCircleButton(c.Key("win-max"), maxIcon, ink, hoverInk, false, false, maxLabel).Tooltip(maxLabel)
	if allowSnap {
		maxBtn.MaximizeButton()
	}
	if maxBtn.Clicked() && a.win != nil {
		a.win.ToggleMaximize()
	}

	closeBtn := a.windowCircleButton(c.Key("win-close"), iconWinClose, ink, white, true, maximized, "关闭窗口").Tooltip("关闭")
	if closeBtn.Clicked() && a.win != nil {
		a.win.Close()
	}
}

func (a *app) windowCircleButton(c *ui.Context, icon *ui.SVG, ink, hoverInk ui.Color, danger, edgeHit bool, label string) ui.Element {
	b := actionBase(c).FocusRing(false).Label(label)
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
	case b.Hovered():
		fg = hoverInk
		if danger {
			bg = ui.Hex("#D93848")
		} else if lightVeil {
			bg = white.Alpha(0.11)
		} else {
			bg = ui.RGBA(0, 0, 0, 0.06)
		}
	}
	ring := ui.Transparent
	if b.FocusVisible() {
		if lightVeil {
			ring = white.Alpha(0.85)
		} else {
			ring = a.pal.accent
		}
	}
	animBg := animColorCtx(c, b, "bg", bg)
	animFg := animColorCtx(c, b, "fg", fg)
	if edgeHit {
		// In maximized state, extend the close button hit area to the top-right
		// screen corner (Fitts's law) while keeping the circular visual in place.
		b.Width(42).Height(topBar(c)).Padding(0, 10, 0, 0).Center()
		b.Children(func() {
			circle := ui.Box(c.Key("visual")).Size(32, 32).Center().Radius(999).Background(animBg).TextColor(animFg)
			if ring.A > 0 {
				circle.Border(2, ring)
			}
			if contextMotion(c) == motionFull {
				pose := ui.Pose{}
				if b.Pressed() {
					pose.Scale = 0.88
				}
				circle.AnimatePose(pose, ui.Snappy)
			}
			circle.Children(func() { ui.Icon(c, icon).Size(14, 14) })
		})
		return b
	}
	b.Size(32, 32).Center().Radius(999).Background(animBg).TextColor(animFg)
	if ring.A > 0 {
		b.Border(2, ring)
	}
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
