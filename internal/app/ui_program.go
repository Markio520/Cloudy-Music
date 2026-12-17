package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// programPane is what the episode playing is about, in Now Playing, in
// place of a song's lyrics.
func (a *app) programPane(c *ui.Context, tr *model.Track) {
	ui.Scroll(c.Key(tr.ProgramID)).Grow(1).Padding(4, 12, 48, 0).Children(func() {
		desc := strings.TrimSpace(tr.Description)
		if desc == "" {
			desc = "这期节目没有简介"
		}
		ui.Text(c, desc).FontSize(15).LineHeight(1.7).TextColor(white.Alpha(0.75))
	})
}
