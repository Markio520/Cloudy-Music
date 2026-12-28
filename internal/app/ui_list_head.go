package app

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
)

// The pages of the listener's own songs (本地音乐, 下载歌曲, 我的音乐云盘)
// head their lists as a playlist or an album heads its: a cover, what kind
// of list it is, its name, a line of what it holds, and a row of buttons
// that starts with 播放 and 随机播放, has what the page does most, and ends
// in a ⋯ with the rest. A narrow window, or the drawer open beside it,
// leaves the buttons their icons alone, as on a playlist's page.

// listHead is what a page of the listener's own songs says at its head.
type listHead struct {
	title  string
	meta   string
	warn   string // what went wrong, under meta, in the accent
	cover  string
	tracks []model.Track
	// hint takes the buttons' place while songs are being chosen.
	hint string
	// buttons are the page's own, after 播放 and 随机播放; words says
	// whether they keep theirs.
	buttons func(c *ui.Context, words bool)
	// rest is what buttons do as a menu, where a foldHead has no room for them.
	rest func() [][]menuAction
	// more is what the ⋯ at the row's end opens; none, no ⋯.
	more func() [][]menuAction
	// below is under the buttons: a download on its way.
	below func(c *ui.Context)
}

func listTitle(c *ui.Context, title string) {
	ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
}

func (a *app) listPlayButtons(c *ui.Context, shown []model.Track, words bool) {
	if len(shown) == 0 {
		return
	}
	play := pillButton
	if a.pageWidth(c) < 320 || a.foldHead(c) {
		play = pillIcon
	}
	if play(c.Key("play"), iconPlay, a.listPlayLabel(shown), a.pal.accent, a.pal.onAccent).Clicked() {
		a.playList(shown, false)
	}
	if len(shown) > 1 && a.wordPill(c.Key("shuffle"), iconShuffle, "随机播放", words).Clicked() {
		a.playList(shown, true)
	}
}

// shortHead reports whether the page is too low, as a small window at 200%,
// for a full head and a song over the player: the head then closes up, with
// how many songs there are beside its title.
func (a *app) shortHead(c *ui.Context) bool {
	if _, h := c.Size(); h >= 420 {
		return false
	}
	_, open := a.albumOpen()
	return !open
}

// foldHead reports whether a shortHead also makes room for the title of the
// first album or artist: its buttons then stand beside its name.
func (a *app) foldHead(c *ui.Context) bool {
	return a.shortHead(c) && len(a.plView.groups) > 0
}

// foldedButtons are the buttons of a foldHead: all of the page's as icons, or
// where they would leave no name, 播放 and a menu with the rest.
func (a *app) foldedButtons(c *ui.Context, shown []model.Track, buttons func(), rest func() [][]menuAction) {
	ui.Row(c.Key("actions")).Gap(6).Shrink(0).AlignItems(ui.Center).Children(func() {
		if a.pageWidth(c) >= 620 {
			buttons()
			return
		}
		if len(shown) > 0 && pillIcon(c.Key("play"), iconPlay, a.listPlayLabel(shown), a.pal.accent, a.pal.onAccent).Clicked() {
			a.playList(shown, false)
		}
		more := a.wordPill(c.Key("fold"), iconMore, "更多", false)
		if more.Clicked() {
			var groups [][]menuAction
			if len(shown) > 1 {
				groups = append(groups, []menuAction{{label: "随机播放", icon: iconShuffle, do: func() { a.playList(shown, true) }}})
			}
			a.menuBelow(more, false, append(groups, rest()...), nil)
		}
	})
}

// shortPad closes up a shortHead's header: up to the window's strip, with the
// margins of the rows under it.
func (a *app) shortPad(c *ui.Context, header ui.Element) {
	side := float32(12)
	if a.pageWidth(c) < 400 {
		side = 6
	}
	header.Margin(-pageGap-4, 0, 0, 0).Padding(0, side, 3, side).Gap(3)
}

// shortTitle is the name of a list in a shortHead, on one line with how many
// songs it has, and buttons, if any. The tooltip says more of the list.
func (a *app) shortTitle(c *ui.Context, title, more string, tracks []model.Track, buttons func()) {
	if more != "" {
		more = title + " · " + more
	} else {
		more = title
	}
	ui.Row(c.Key("title")).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(22).FontWeight(700).LineHeight(1.18).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(more)
		if len(tracks) > 0 && !(a.route.page == pagePlaylist && a.ordering(a.route.id)) {
			line, brief := a.listCount(tracks, a.listShown(tracks))
			said := brief
			if buttons == nil && a.pageWidth(c) >= 400 {
				said = line
			}
			ui.Text(c, said).FontSize(12.5).TextColor(a.pal.muted).SingleLine().Shrink(0).Tooltip(line)
		}
		if buttons != nil {
			buttons()
		}
	})
}

// listHeader draws h as the head of a page of songs.
func (a *app) listHeader(c *ui.Context, h listHead) {
	p := a.pal
	short, fold := a.shortHead(c), a.foldHead(c)
	head := ui.Row(c).Gap(24).AlignItems(ui.Center).Padding(14, 12, 16, 12)
	if short {
		a.shortPad(c, head)
		h.cover = "" // its height is the songs'
	}
	head.Children(func() {
		if h.cover != "" {
			a.headCover(c, h.cover, listCoverSize)
		}
		info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
		a.loadedIn(info, 0)
		if short {
			info.Gap(3)
		}
		shown := a.listShown(h.tracks)
		moreButton := func() {
			more := iconButton(c.Key("more"), iconMore, 18, p.muted, "更多")
			if more.Clicked() {
				a.menuBelow(more, false, h.more(), nil)
			}
		}
		var folded func()
		if fold && h.hint == "" && !a.rowsBatchActive() {
			folded = func() {
				a.foldedButtons(c, shown, func() {
					a.listPlayButtons(c, shown, false)
					if h.buttons != nil {
						h.buttons(c, false)
					}
					if h.more != nil {
						moreButton()
					}
				}, func() (groups [][]menuAction) {
					if h.rest != nil {
						groups = h.rest()
					}
					if h.more != nil {
						groups = append(groups, h.more()...)
					}
					return groups
				})
			}
		}
		info.Children(func() {
			if short {
				a.shortTitle(c, h.title, h.meta, h.tracks, folded)
			} else {
				listTitle(c, h.title)
				ui.Text(c, h.meta).FontSize(13).TextColor(p.muted)
			}
			if h.warn != "" {
				ui.Text(c, h.warn).FontSize(12.5).TextColor(p.accent)
			}
			if h.hint != "" {
				ui.Text(c, h.hint).FontSize(12.5).TextColor(p.muted).Margin(10, 0, 0, 0)
			} else if folded == nil && !a.rowsBatchActive() {
				// These headers have at most four actions and one optional
				// thumbnail. A playlist's stacked-cover breakpoint hid labels
				// even on wide windows when there was no thumbnail.
				width := a.pageWidth(c)
				if h.cover != "" {
					width -= listCoverSize + 24
				}
				tight := width < 620
				buttons, _ := a.headRow(c, width, tight)
				if short {
					buttons.Margin(0)
				}
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					a.listPlayButtons(c, shown, !tight)
					if h.buttons != nil {
						h.buttons(c, !tight)
					}
					if h.more != nil {
						moreButton()
					}
				})
			}
			if h.below != nil {
				h.below(c)
			}
		})
	})
}

// listCoverSize is the cover of a list page's head, small enough to leave
// the page to its songs.
const listCoverSize = 132

// listCovers are the first three different covers of tracks.
func listCovers(tracks []model.Track) []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	for i := range tracks {
		url := tracks[i].Album.PicURL
		if url != "" && !seen[url] {
			seen[url] = true
			urls = append(urls, url)
			if len(urls) == 3 {
				break
			}
		}
	}
	return urls
}
