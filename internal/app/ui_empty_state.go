package app

import "github.com/egoist/mygo/ui"

// emptyState is the one layout of a page with nothing on it: an icon on a
// glass tile, one line, and what to do about it.
func (a *app) emptyState(c *ui.Context, icon *ui.SVG, title, detail string, buttons func()) {
	p := a.pal
	ui.Column(c.Key("empty-state")).Grow(1).Center().Gap(16).Children(func() {
		fill := a.chip()
		tile := ui.Box(c).Size(88, 88).Radius(26).Center().Background(fill).Border(1, chipEdge(fill)).
			Shadow(0, 10, 28, -10, ui.RGBA(0, 0, 0, 0.22))
		tile.Children(func() { ui.Icon(c, icon).Size(36, 36).TextColor(p.muted) })
		ui.Text(c, title).FontSize(17).FontWeight(700)
		// detail is what went wrong, never a description of the page.
		if detail != "" {
			ui.Text(c, detail).FontSize(13).TextColor(p.muted).MaxWidth(560).TextAlign(ui.Center)
		}
		if buttons != nil {
			ui.Row(c).Wrap().Justify(ui.Center).GapX(10).GapY(8).Margin(4, 0, 0, 0).Children(buttons)
		}
	})
}

// emptyList is a list page with no songs: its title, and the empty state
// with what that page offers.
func (a *app) emptyList(c *ui.Context, r route, title, found string) {
	a.headGone = 0
	a.shownTracks = nil
	p := a.pal
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top+14, pagePad, bottom, pagePad).Children(func() {
		listTitle(c, title)
		switch {
		case r.page == pageSearch:
			a.emptyState(c, iconSearch, found, "", func() {
				if pillButton(c.Key("rescan"), iconReload, "刷新", a.chip(), p.text).Clicked() {
					a.queryCatalog(r.query)
					if a.lib.loaded {
						a.scanLibraryLater()
					}
				}
				if a.catalog.filter != "local" && (a.sources.invalid || a.sources.packs.invalid || (len(a.sources.config.Sources) > 0 && a.pl.CustomSources.Load() == nil)) {
					if b := pillButton(c.Key("manage"), iconHeadset, "管理音源", a.chip(), p.text); b.Clicked() {
						a.manageSources(b)
					}
				}
			})
		case r.page == pageDaily:
			a.emptyState(c, iconSparkles, "还没有可推荐的歌曲", "", func() {
				if pillButton(c.Key("daily-folder"), iconFolder, "添加文件夹", p.accent, p.onAccent).Clicked() {
					a.pickLibraryFolder()
				}
				if b := pillButton(c.Key("daily-sources"), iconHeadset, "管理音源", a.chip(), p.text); b.Clicked() {
					a.manageSources(b)
				}
				if pillButton(c.Key("daily-home"), iconHome, "去音乐库", a.chip(), p.text).Clicked() {
					a.open(route{page: pageHome})
				}
			})
		case r.page == pageRecent:
			a.emptyState(c, iconHistory, "还没有播放记录", "", func() {
				if pillButton(c.Key("recent-home"), iconHome, "去音乐库", p.accent, p.onAccent).Clicked() {
					a.open(route{page: pageHome})
				}
			})
		case r.id == likedCollection:
			a.emptyState(c, iconHeart, "还没有喜欢的歌曲", "", func() {
				if pillButton(c.Key("likes-home"), iconHome, "去音乐库", p.accent, p.onAccent).Clicked() {
					a.open(route{page: pageHome})
				}
				if pillButton(c.Key("likes-fm"), iconRadio, "去私人 FM", a.chip(), p.text).Clicked() {
					a.open(route{page: pageFM})
				}
			})
		default:
			a.emptyState(c, iconNote, "歌单还是空的", "", func() {
				if b := pillButton(c.Key("pick-songs"), iconPlus, "添加歌曲", p.accent, p.onAccent); b.Clicked() {
					a.growFrom("local-playlist", b, 14)
					a.openPlaylistPicker(r.id)
				}
				if b := pillButton(c.Key("edit-list"), iconMore, "管理歌单", a.chip(), p.text); b.Clicked() {
					a.menuBelow(b, false, a.listMenu(r.id), nil)
				}
			})
		}
	})
}
