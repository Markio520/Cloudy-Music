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
	kind, title string
	meta        string
	warn        string // what went wrong, under meta, in the accent
	cover       string
	covers      []string // stacked on the right, as a playlist's are
	tracks      []model.Track
	// hint takes the buttons' place while songs are being chosen.
	hint string
	// buttons are the page's own, after 播放 and 随机播放; words says
	// whether they keep theirs.
	buttons func(c *ui.Context, words bool)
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
	if pillButton(c.Key("play"), iconPlay, a.listPlayLabel(shown), a.pal.accent, a.pal.onAccent).Clicked() {
		a.playList(shown, false)
	}
	if len(shown) > 1 && a.wordPill(c.Key("shuffle"), iconShuffle, "随机播放", words).Clicked() {
		a.playList(shown, true)
	}
}

// listHeader draws h as the head of a page of songs.
func (a *app) listHeader(c *ui.Context, h listHead) {
	p := a.pal
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(14, 12, 16, 12).Children(func() {
		if h.cover != "" {
			a.headCover(c, h.cover)
		}
		info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Text(c, h.kind).FontSize(12).FontWeight(600).TextColor(p.accent)
			listTitle(c, h.title)
			ui.Text(c, h.meta).FontSize(13).TextColor(p.muted)
			if h.warn != "" {
				ui.Text(c, h.warn).FontSize(12.5).TextColor(p.accent)
			}
			if h.hint != "" {
				ui.Text(c, h.hint).FontSize(12.5).TextColor(p.muted).Margin(10, 0, 0, 0)
			} else if !a.rowsBatchActive() {
				tight := playlistTight(a.pageWidth(c))
				buttons, _ := a.headRow(c, a.pageWidth(c), tight)
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					shown := a.listShown(h.tracks)
					a.listPlayButtons(c, shown, !tight)
					if h.buttons != nil {
						h.buttons(c, !tight)
					}
					if h.more != nil {
						more := iconButton(c.Key("more"), iconMore, 18, p.muted, "更多")
						if more.Clicked() {
							a.menuBelow(more, false, h.more(), nil)
						}
					}
				})
			}
			if h.below != nil {
				h.below(c)
			}
		})
		if len(h.covers) > 1 {
			a.coverStackURLs(c, h.covers)
		}
	})
}

// listCovers are the first three different covers of tracks, to stack
// beside a head.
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
