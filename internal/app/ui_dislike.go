package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func (a *app) npAddButton(c *ui.Context, tr *model.Track, size float32, color ui.Color) {
	if tr == nil || tr.ProgramID != 0 {
		return
	}
	// Preserve the gap between the playlist button and menu.
	ui.Box(c.Key("add-slot")).Width(10 + size*0.76 + 2.5*max(9, size*0.44)).Shrink(0).Children(func() {
		b := iconButton(c.Key("add-to-playlist"), iconBarAdd, size, color, "添加到歌单").Size(size+16, size+16)
		if b.Clicked() {
			a.addToPlaylistMenu(b, tr)
		}
	})
}
