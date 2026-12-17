package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// countBadge is how many wait in what a capsule opens, as a small capsule
// of the accent: the caller places it.
func countBadge(c *ui.Context, n int, bg, ink ui.Color) ui.Element {
	box := ui.Box(c).MinWidth(15).Height(15).PaddingX(4).Shrink(0).Radius(999).Background(bg).Center().PassThrough()
	box.Children(func() {
		ui.Text(c, countText(n)).FontSize(10.5).FontWeight(600).LineHeight(1).TextAlign(ui.Center).
			TextColor(ink).SingleLine().Translate(0, -0.5)
	})
	return box
}

// countBadgeWidth is about how wide countBadge of n is, with its margin, for
// a row that makes room for it; none, 0.
func countBadgeWidth(n int) float32 {
	if n <= 0 {
		return 0
	}
	return 6 + max(15, 8+6.5*float32(len(countText(n))))
}

func countText(n int) string {
	if n >= 100 {
		return "99+"
	}
	return strconv.Itoa(n)
}
