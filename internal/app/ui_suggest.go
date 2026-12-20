package app

import "github.com/egoist/mygo/ui"

// searchButton is the magnifier of the search field, which searches as Enter
// does. Tab passes it by, for Enter is there in the field already; and with
// nothing to search for it is the plain icon of the field.
func searchButton(c *ui.Context, color ui.Color, on bool) ui.Element {
	b := ui.Row(c).Size(24, 28).Shrink(0).Margin(0, -5, 0, 0).Center().Radius(999).
		Role(ui.RoleButton).Label("提交搜索").TextColor(color).KeepFocus()
	bg, pose := ui.Transparent, ui.Pose{}
	if on {
		b.Cursor(ui.CursorPointer)
	}
	if on && b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	if on && b.Pressed() {
		pose.Scale = 0.88
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconSearch).Size(14, 14) })
	return b
}
