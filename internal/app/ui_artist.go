package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Artist and album IDs are scoped to their library and have no global link.
func (a *app) artistLinks(c *ui.Context, tr *model.Track, color, hover ui.Color, album ...bool) ui.Element {
	text := tr.ArtistNames()
	if len(album) > 0 && album[0] && tr.Album.Name != "" {
		text += " — " + tr.Album.Name
	}
	return ui.Text(c, text).TextColor(color)
}

func (a *app) empty(c *ui.Context, msg string) {
	ui.Column(c).Padding(40, 0).Gap(12).AlignItems(ui.Center).AlignSelf(ui.Center).Children(func() {
		markView(c, 72, a.pal.muted.Alpha(.5))
		ui.Text(c, msg).FontSize(13).TextColor(a.pal.muted)
	})
}

func distinct(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func (a *app) scrollPage(c *ui.Context, content func()) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		content()
	})
}
