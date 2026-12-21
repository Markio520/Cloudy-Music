package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

func (a *app) searchScopeLabel(compact bool) string {
	id := a.catalog.filter
	switch id {
	case "":
		if compact {
			return "全部"
		}
		return "全部音源"
	case "local":
		if compact {
			return "仅本地"
		}
		return "本地音乐"
	default:
		if name := a.pl.CustomSources.Load().Name(id); name != "" {
			return name
		}
		return "已选音源"
	}
}

func (a *app) stopCatalogSearch() {
	req := &a.catalog.searching
	if req.cancel != nil {
		req.gen++
		req.cancel()
		req.cancel = nil
	}
}

func (a *app) setSearchScope(id string) {
	if a.catalog.filter == id {
		return
	}
	a.catalog.filter = id
	if a.route.page == pageSearch && strings.TrimSpace(a.route.query) != "" {
		if id == "local" {
			a.stopCatalogSearch()
		} else {
			a.queryCatalog(a.route.query)
		}
	}
}

func (a *app) openSearchScopeMenu(anchor ui.Element) {
	var options []menuAction
	add := func(id, name string) {
		options = append(options, menuAction{
			label:   name,
			checked: a.catalog.filter == id,
			do:      func() { a.setSearchScope(id) },
		})
	}
	add("", "全部音源")
	add("local", "本地音乐")
	cfg := a.sources.runtimeConfig()
	for _, spec := range cfg.Sources {
		if spec.Enabled && cfg.Enabled {
			add(customsource.Describe(spec).ID, spec.Name)
		}
	}
	a.menuBelow(anchor, false, [][]menuAction{options}, nil)
}

func (a *app) searchPlaceholder() string {
	switch a.catalog.filter {
	case "":
		return "搜索歌曲、歌手或专辑"
	case "local":
		return "搜索本地音乐"
	default:
		if name := a.pl.CustomSources.Load().Name(a.catalog.filter); name != "" {
			return "在 " + name + " 中搜索"
		}
		return "搜索已选音源"
	}
}

func (a *app) librarySearchField(c *ui.Context) {
	p := a.pal
	field := ui.Row(c.Key("catalog-search")).Height(34).Padding(0, 8, 0, 7).Gap(4).Radius(17).AlignItems(ui.Center).Margin(0, 0, 14, 0)
	if c.Focused(a.searchBox) {
		field.Background(p.bg).Border(1, p.accent.Alpha(0.6)).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25))
	} else {
		field.Background(p.hover).Border(1, p.hairline)
	}
	field.Children(func() {
		submit := searchButton(c.Key("submit"), p.muted, strings.TrimSpace(a.query) != "")
		box := a.editor(ui.TextInputBase(c.Key("query"), &a.query)).Bind(&a.searchBox).Grow(1).MinWidth(0).FontSize(13).Label("搜索").Placeholder(a.searchPlaceholder())
		if a.query != "" && iconButton(c.Key("clear"), iconX, 13, p.muted, "清除搜索").Size(24, 28).KeepFocus().Clicked() {
			a.query = ""
			a.stopCatalogSearch()
			a.searchBox.Focus(c)
		}
		scopeCol := p.muted
		if a.catalog.filter != "" {
			scopeCol = p.accent
		}
		scopeBtn := iconButton(c.Key("search-scope"), iconFilter, 13, scopeCol, "搜索范围："+a.searchScopeLabel(true)).
			Size(24, 28).Tooltip("搜索范围：" + a.searchScopeLabel(false))
		if scopeBtn.Clicked() {
			a.openSearchScopeMenu(scopeBtn)
		}
		if len(a.settings.SearchHistory) > 0 {
			b := iconButton(c.Key("history"), iconHistory, 14, p.muted, "搜索历史").Size(24, 28).Tooltip("搜索历史")
			if b.Clicked() {
				items := make([]menuAction, 0, len(a.settings.SearchHistory))
				for _, q := range a.settings.SearchHistory {
					query := q
					items = append(items, menuAction{label: query, icon: iconHistory, do: func() {
						a.query = query
						a.search(query)
						if a.catalog.filter == "local" {
							a.stopCatalogSearch()
						}
					}})
				}
				a.menuBelow(field, false, [][]menuAction{items, {{label: "清空搜索历史", icon: iconTrash, danger: true, do: a.clearSearchHistory}}}, nil)
			}
		}
		if box.Submitted() || submit.Clicked() {
			q := strings.TrimSpace(a.query)
			if q == "" {
				a.open(route{page: pageHome})
				return
			}
			a.search(q)
			if a.catalog.filter == "local" {
				a.stopCatalogSearch()
			}
		}
	})
}

func (a *app) libraryNavigation(c *ui.Context) {
	a.navItem(c, iconHome, "音乐库", route{page: pageHome})
	a.navItem(c, iconSparkles, "每日推荐", route{page: pageDaily})
	a.navItem(c, iconRadio, "私人 FM", route{page: pageFM})
	if a.searched.query != "" {
		a.navItem(c, iconSearch, "搜索结果", a.searched)
	}
	ui.Text(c, "我的音乐").FontSize(12).FontWeight(600).TextColor(a.pal.muted).Margin(16, 10, 4, 10)
	a.navItem(c, iconHeart, "我喜欢的音乐", route{page: pagePlaylist, id: likedCollection})
	a.navItem(c, iconHistory, "最近播放", route{page: pageRecent})
	a.navItem(c, iconLibrary, "本地音乐", route{page: pageLocal})
	a.navItem(c, iconDownload, "已下载", route{page: pageDownloads})
	ui.Row(c.Key("playlists")).AlignItems(ui.Center).Margin(12, 2, 0, 10).Children(func() {
		ui.Text(c, "我的歌单").Grow(1).FontSize(12).FontWeight(600).TextColor(a.pal.muted)
		add := iconButton(c.Key("new-list"), iconPlus, 14, a.pal.muted, "新建歌单").Tooltip("新建歌单")
		if add.Clicked() {
			a.growFrom("local-playlist", add, 14)
			a.menuBelow(add, false, [][]menuAction{{
				{label: "新建歌单…", icon: iconPlus, do: func() { a.createLocalPlaylist() }},
				{label: "导入歌单…", icon: iconDownload, do: func() { a.openPlaylistImport() }},
			}}, nil)
		}
	})
	for _, pl := range a.localPlaylists() {
		a.navItem(c, iconNote, pl.Name, route{page: pagePlaylist, id: pl.ID})
	}
}

func (a *app) manageSources(b ui.Element) {
	a.growFrom("settings", b, 14)
	a.openSettingsAt(settingsAccount)
}

func (a *app) sourceShortcut(c *ui.Context) {
	p := a.pal
	b := actionBase(c.Key("sources")).Label("音源管理").Height(48).Radius(14).PaddingX(10).Gap(10).AlignItems(ui.Center)
	bg := ui.Transparent
	if b.Hovered() {
		bg = p.hover
	}
	b.Background(b.AnimateColor("background", bg, motionHover))
	b.Children(func() {
		ui.Icon(c, iconWave).Size(18, 18).TextColor(p.accent)
		ui.Text(c, "音源管理").FontSize(13).FontWeight(600).Grow(1).SingleLine()
		count := 0
		if cfg := a.sources.runtimeConfig(); cfg.Enabled {
			for _, s := range cfg.Sources {
				if s.Enabled {
					count++
				}
			}
		}
		status := "仅本地"
		if count > 0 {
			status = fmt.Sprintf("%d 个已启用", count)
		}
		ui.Text(c, status).FontSize(11.5).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
	})
	if b.Clicked() {
		a.manageSources(b)
	}
}

func (a *app) accountShortcut(c *ui.Context) {
	p := a.pal
	name, sub, subColor, initial, avBg, avFg, border, online := a.sidebarAccountSummary(p)
	b := actionBase(c.Key("my-account-shortcut")).Label("我的账号").Height(48).Radius(14).PaddingX(9).Gap(9).
		AlignItems(ui.Center).Border(1, border)
	bg := p.hover.Alpha(0.55)
	if b.Hovered() {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	b.Children(func() {
		ui.Box(c).Size(30, 30).Radius(999).Center().Shrink(0).Background(avBg).Children(func() {
			if initial != "" {
				ui.Text(c, initial).FontSize(12.5).FontWeight(700).TextColor(avFg).SingleLine()
			} else {
				ui.Icon(c, iconUser).Size(15, 15).TextColor(avFg)
			}
			if online {
				dotCol := a.okInk()
				if len(a.effectiveAccountInfo().PendingApprovals) > 0 {
					dotCol = a.warnInk()
				}
				ui.Box(c).Absolute().Bottom(0).Right(0).Size(8, 8).Radius(999).
					Background(dotCol).Border(1.5, p.bg)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine()
			ui.Text(c, sub).FontSize(11).TextColor(subColor).SingleLine()
		})
		ui.Icon(c, iconForward).Size(13, 13).TextColor(p.faint).Shrink(0)
	})
	if b.Clicked() {
		a.growFrom("settings", b, 14)
		a.privateCloud.myDevicesSubpage = false
		a.openSettingsAt(settingsMyAccount)
	}
}

func (a *app) homeOverviewTile(c *ui.Context, key string, icon *ui.SVG, coverTrack *model.Track, title, sub string, onClick func()) {
	p := a.pal
	tile := actionBase(c.Key(key)).Height(60).MinWidth(168).MaxWidth(236).Grow(1).Padding(8, 12).Gap(10).Radius(14).
		AlignItems(ui.Center).Border(0.5, p.hairline).Label(title)
	bg := p.hover.Alpha(0.75)
	if tile.Hovered() {
		bg = p.hover
	}
	tile.Background(tile.AnimateColor("bg", bg, motionHover))
	a.pressPose(tile, 0.97)
	tile.Children(func() {
		if coverTrack != nil && coverTrack.Album.PicURL != "" {
			a.trackCover(c, coverTrack, 96, 40, 8).Shrink(0)
		} else {
			ui.Box(c).Size(40, 40).Radius(8).Center().Shrink(0).Background(p.accent.Alpha(0.14)).Children(func() {
				ui.Icon(c, icon).Size(18, 18).TextColor(p.accent)
			})
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(600).SingleLine()
			ui.Text(c, sub).FontSize(11.5).TextColor(p.muted).SingleLine()
		})
	})
	if tile.Clicked() {
		onClick()
	}
}

func (a *app) homeOverviewStrip(c *ui.Context, tracks []model.Track) {
	recent := a.localRecent()
	likes := a.localLikes()
	daily := a.localRecommendations()
	if len(recent) == 0 && len(likes) == 0 && len(daily) == 0 && len(tracks) == 0 {
		return
	}
	ui.Row(c.Key("home-overview")).Gap(10).Margin(6, 0, 12, 0).Wrap().Children(func() {
		if len(recent) > 0 {
			sub := recent[0].Name
			if sub == "" {
				sub = fmt.Sprintf("%d 首记录", len(recent))
			}
			a.homeOverviewTile(c, "home-recent", iconHistory, &recent[0], "最近播放", sub, func() {
				a.open(route{page: pageRecent})
			})
		}
		if len(likes) > 0 {
			a.homeOverviewTile(c, "home-likes", iconHeartFill, &likes[0], "我喜欢的音乐", fmt.Sprintf("%d 首收藏", len(likes)), func() {
				a.open(route{page: pagePlaylist, id: likedCollection})
			})
		}
		if len(daily) > 0 {
			a.homeOverviewTile(c, "home-daily", iconSparkles, &daily[0], "每日推荐", fmt.Sprintf("今日 %d 首精选", len(daily)), func() {
				a.open(route{page: pageDaily})
			})
		}
		if len(tracks) > 0 {
			a.homeOverviewTile(c, "home-fm", iconRadio, nil, "私人 FM", "按口味随心连播", func() {
				a.open(route{page: pageFM})
			})
		}
	})
}

func (a *app) independentContent(c *ui.Context) {
	r := a.route
	var tracks []model.Track
	title, empty := "音乐库", ""
	var req *catalogRequest
	switch r.page {
	case pageHome:
		tracks = a.catalogTracks("")
		req = &a.catalog.listing
	case pageSearch:
		title = r.query
		tracks = a.filterCatalogBySource(a.catalogTracks(r.query), a.catalog.filter)
		req = &a.catalog.searching
		empty = "没有找到匹配的歌曲，试试其他歌名、歌手或专辑。"
		if a.catalog.filter == "" && a.pl.CustomSources.Load() == nil {
			switch {
			case a.sources.loading:
				empty = "正在读取音源配置…"
			case a.sources.invalid || a.sources.packs.invalid:
				empty = "音源配置无法读取"
			case len(a.sources.config.Sources) > 0 || len(a.sources.packs.entries) > 0:
				empty = "没有匹配的本地歌曲 · 音源未启用"
			default:
				empty = "没有匹配的本地歌曲"
			}
		}
	case pageDaily:
		title = "每日推荐"
		tracks = a.localRecommendations()
		empty = "曲库里还没有可推荐的歌曲，添加本地文件夹或启用音源后会自动生成今日推荐。"
	case pageFM:
		a.fmPage(c)
		return
	case pageRecent:
		title = "最近播放"
		tracks = a.localRecent()
		empty = "暂无播放记录，播放过的歌曲会自动记录在这里。"
	case pageDownloads:
		a.downloadsPage(c)
		return
	case pagePlaylist:
		if r.id == likedCollection {
			title = "我喜欢的音乐"
			tracks = a.localLikes()
			empty = "暂无喜欢的歌曲，点击歌曲旁的红心即可收藏。"
		} else if pl := a.localPlaylist(r.id); pl != nil {
			title = pl.Name
			tracks = pl.Tracks
			empty = "这个歌单还没有歌曲，可以从曲库直接添加或导入歌单。"
		} else {
			a.centered(c, "歌单不可用", nil)
			return
		}
	case pageLocal:
		a.localPage(c)
		return
	}
	if r.page == pageHome && len(tracks) == 0 {
		a.emptyCatalog(c)
		return
	}
	a.toolRows(c, tracks, true, func(c *ui.Context) {
		p := a.pal
		shown := a.listShown(tracks)
		ui.Column(c.Key("list-title")).Padding(14, 12, 16, 12).Gap(8).Children(func() {
			ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6).MaxLines(2)

			// Status / hint line without duplicating the track count shown in listTools.
			var status string
			switch {
			case req != nil && req.cancel != nil:
				if r.page == pageSearch {
					status = "正在搜索音源…"
				} else {
					status = "正在读取音源…"
				}
			case req != nil && req.failed:
				status = "音源没有响应，请检查连接"
			case r.page == pageSearch && len(tracks) > 0:
				status = "点击歌曲立即插播，播放全部会替换播放队列"
			}
			if status != "" {
				ui.Text(c, status).FontSize(13).TextColor(p.muted)
			}

			if r.page == pageHome && !a.listFiltered() {
				a.homeOverviewStrip(c, tracks)
			}

			ui.Row(c.Key("actions")).Gap(10).Margin(8, 0, 0, 0).AlignItems(ui.Center).Wrap().Children(func() {
				if r.page == pageSearch {
					// Keep scope filter & stop/refresh at a stable leading position so
					// progressive results (0 -> 1+) never shift controls under the pointer.
					if b := a.wordPill(c.Key("filter"), iconFilter, a.searchScopeLabel(false), true); b.Clicked() {
						a.openSearchScopeMenu(b)
					}
					if req != nil && req.cancel != nil {
						if a.wordPill(c.Key("stop-search"), iconX, "停止", true).Clicked() {
							a.stopCatalogSearch()
						}
					} else if a.wordPill(c.Key("rescan"), iconReload, "刷新", true).Clicked() {
						a.queryCatalog(r.query)
						if a.lib.loaded {
							a.scanLibraryLater()
						}
					}
					if len(shown) > 0 {
						if pillButton(c.Key("all"), iconPlay, a.listPlayLabel(shown, "播放全部"), p.accent, p.onAccent).Clicked() {
							a.playList(shown, false)
						}
						if len(shown) > 1 && a.wordPill(c.Key("shuffle"), iconShuffle, "随机播放", true).Clicked() {
							a.playList(shown, true)
						}
					}
					if len(tracks) == 0 || (req != nil && req.failed) || a.pl.CustomSources.Load() == nil {
						if b := a.wordPill(c.Key("manage"), iconHeadset, "管理音源", true); b.Clicked() {
							a.manageSources(b)
						}
					}
					return
				}

				if len(shown) > 0 {
					if pillButton(c.Key("all"), iconPlay, a.listPlayLabel(shown, "播放全部"), p.accent, p.onAccent).Clicked() {
						a.playList(shown, false)
					}
					if len(shown) > 1 && a.wordPill(c.Key("shuffle"), iconShuffle, "随机播放", true).Clicked() {
						a.playList(shown, true)
					}
				}
				switch r.page {
				case pageHome:
					if a.wordPill(c.Key("rescan"), iconReload, "刷新", true).Clicked() {
						a.queryCatalog(r.query)
						if a.lib.loaded {
							a.scanLibraryLater()
						}
					}
				case pageDaily:
					if len(tracks) > 0 {
						if a.wordPill(c.Key("open-fm"), iconRadio, "私人 FM", true).Clicked() {
							a.open(route{page: pageFM})
						}
					} else {
						if pillButton(c.Key("daily-folder"), iconFolder, "添加文件夹", p.accent, p.onAccent).Clicked() {
							a.pickLibraryFolder()
						}
						if b := a.wordPill(c.Key("daily-sources"), iconHeadset, "管理音源", true); b.Clicked() {
							a.manageSources(b)
						}
						if a.wordPill(c.Key("daily-home"), iconHome, "去音乐库", true).Clicked() {
							a.open(route{page: pageHome})
						}
					}
				case pageRecent:
					if len(tracks) == 0 {
						if pillButton(c.Key("recent-home"), iconHome, "去音乐库", p.accent, p.onAccent).Clicked() {
							a.open(route{page: pageHome})
						}
					} else if a.wordPill(c.Key("clear-recent"), iconTrash, "清空记录", true).Clicked() {
						snap := slices.Clone(tracks)
						a.changeLibrary(libraryCommand{kind: "clear_recent", id: recentCollection})
						a.offerUndo("已清空最近播放", func() {
							a.changeLibrary(libraryCommand{kind: "merge_recent", id: recentCollection, tracks: snap})
						})
					}
				case pagePlaylist:
					if r.id == likedCollection {
						if len(tracks) == 0 {
							if pillButton(c.Key("likes-home"), iconHome, "去音乐库", p.accent, p.onAccent).Clicked() {
								a.open(route{page: pageHome})
							}
							if a.wordPill(c.Key("likes-fm"), iconRadio, "去私人 FM", true).Clicked() {
								a.open(route{page: pageFM})
							}
						}
					} else if r.id > 0 {
						if len(tracks) == 0 {
							if b := pillButton(c.Key("pick-songs"), iconPlus, "添加歌曲", p.accent, p.onAccent); b.Clicked() {
								a.growFrom("local-playlist", b, 14)
								a.openPlaylistPicker(r.id)
							}
							if a.wordPill(c.Key("import-list"), iconDownload, "导入歌单…", true).Clicked() {
								a.openPlaylistImport()
							}
						} else if b := a.wordPill(c.Key("pick-songs"), iconPlus, "添加歌曲", true); b.Clicked() {
							a.growFrom("local-playlist", b, 14)
							a.openPlaylistPicker(r.id)
						}
						b := a.wordPill(c.Key("edit-list"), iconMore, "管理歌单", true)
						if b.Clicked() {
							a.menuBelow(b, false, a.listMenu(r.id), nil)
						}
					}
				}
			})

			if len(tracks) == 0 && (req == nil || req.cancel == nil && !req.failed) {
				ui.Text(c, empty).Margin(20, 0, 0, 0).FontSize(13).TextColor(p.muted)
			}
			if r.page == pageHome && len(tracks) > 0 {
				ui.Text(c, "全部曲库").FontSize(16).FontWeight(700).Margin(14, 0, 0, 0)
			}
		})
	})
}

func (a *app) welcomeStepCard(c *ui.Context, key string, icon *ui.SVG, title, desc string, primary bool) ui.Element {
	p := a.pal
	card := actionBase(c.Key(key)).WidthPercent(100).Padding(12, 16).Gap(12).Radius(14).
		AlignItems(ui.Center).Label(title)
	bg := p.hover.Alpha(0.7)
	border := p.hairline
	if primary {
		bg = p.accent.Alpha(0.10)
		border = p.accent.Alpha(0.32)
	}
	if card.Hovered() {
		if primary {
			bg = p.accent.Alpha(0.16)
		} else {
			bg = p.hover
		}
	}
	card.Background(card.AnimateColor("bg", bg, motionHover)).Border(1, border)
	a.pressPose(card, 0.97)
	card.Children(func() {
		badgeBg, badgeFg := p.hover, p.text
		if primary {
			badgeBg, badgeFg = p.accent, p.onAccent
		}
		ui.Box(c).Size(36, 36).Radius(8).Center().Shrink(0).Background(badgeBg).Children(func() {
			ui.Icon(c, icon).Size(17, 17).TextColor(badgeFg)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(600).SingleLine()
			ui.Text(c, desc).FontSize(12).TextColor(p.muted).SingleLine()
		})
		ui.Icon(c, iconForward).Size(15, 15).TextColor(p.faint).Shrink(0)
	})
	return card
}

func (a *app) emptyCatalog(c *ui.Context) {
	p := a.pal
	top, bottom := a.insets(c)
	title := "添加你的音乐"
	sub := "添加本地无损文件夹或导入音源，建立你的私人音乐库"
	req := a.catalog.listing
	active := a.pl.CustomSources.Load() != nil
	if a.sources.loading || req.cancel != nil {
		title = "正在读取音乐库"
		sub = "请稍候，正在加载已启用的音源内容"
	} else if req.failed {
		title = "暂时无法读取曲库"
		sub = "请检查音源连接，或直接播放本地音乐文件夹"
	} else if active {
		title = "曲库里还没有歌曲"
		sub = "试试搜索想听的歌曲，或添加本地音乐文件夹"
	}
	configured := len(a.sources.config.Sources) > 0 || len(a.sources.packs.entries) > 0
	needsRepair := a.sources.invalid || a.sources.packs.invalid
	welcome := !active && !configured && !needsRepair && !a.settings.SkippedWelcome && !a.sources.loading && req.cancel == nil && !req.failed && len(a.settings.LocalFolders) == 0 && a.privateCloud.device.Token == ""
	sourceLabel := "管理音源"
	if !active && !a.sources.loading && !a.sources.saving {
		switch {
		case needsRepair:
			title = "音源配置暂时无法读取"
			sub = "打开音源管理检查配置文件，或先添加本地音乐文件夹"
		case configured:
			title = "已有音源，尚未启用"
			sub = "前往音源管理启用已导入的音源，或添加本地音乐文件夹"
			sourceLabel = "查看已导入的音源"
		}
	}
	if welcome {
		title = "欢迎使用 Cloudy Music"
		sub = "选择音乐来源，随时开始无损聆听"
		sourceLabel = "导入音源"
	}
	ui.Column(c.Key("library-empty")).Grow(1).Padding(top, 32, bottom, 32).Center().Gap(10).Children(func() {
		iconSize := float32(84)
		if welcome {
			iconSize = 72
		}
		ui.Image(c, a.iconBitmap(a.settings.IconLook, c.Theme().Dark)).Size(iconSize, iconSize).Fit(ui.Cover).Margin(0, 0, 6, 0)
		ui.Text(c, title).FontSize(26).FontWeight(700).LetterSpacing(-0.6)
		if sub != "" {
			ui.Text(c, sub).FontSize(13).TextColor(p.muted).TextAlign(ui.Center).MaxWidth(460)
		}
		if welcome {
			ui.Column(c.Key("welcome-steps")).WidthPercent(100).MaxWidth(460).Gap(8).Margin(10, 0, 4, 0).Children(func() {
				if a.welcomeStepCard(c, "folders", iconFolder, "添加文件夹", "支持 FLAC / WAV 无损音乐，也可直接拖入窗口", true).Clicked() {
					a.pickLibraryFolder()
				}
				if b := a.welcomeStepCard(c, "sources", iconHeadset, sourceLabel, "导入兼容文件、链接或连接音乐服务器", false); b.Clicked() {
					a.manageSources(b)
					// The first import should reveal its switch. Leave an existing
					// user's collapsed list alone when editing settings directly.
					a.sources.listOpen = true
					a.openImportChoice()
				}
				if b := a.welcomeStepCard(c, "connect-cloud", iconCloud, "连接私人云", "同步收藏与歌单", false); b.Clicked() {
					a.growFrom("settings", b, 14)
					if a.privateCloud.mode == 0 && !a.privateCloud.busy {
						a.privateCloud.mode = 1
					}
					a.openSettingsAt(settingsHome)
				}
			})
			skip := actionBase(c.Key("skip-welcome")).Label("跳过").Padding(8, 16, 8, 16).Radius(8)
			skipBg := ui.Transparent
			if skip.Hovered() {
				skipBg = p.hover
			}
			skip.Background(skip.AnimateColor("bg", skipBg, motionHover))
			skip.Children(func() { ui.Text(c, "跳过").FontSize(13).TextColor(p.muted) })
			if skip.Clicked() {
				a.settings.SkippedWelcome = true
				a.changed()
			}
			return
		}

		ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Wrap().Children(func() {
			sourcePrimary := (configured && !active) || needsRepair
			if !sourcePrimary {
				if pillButton(c.Key("folders"), iconFolder, "添加文件夹", p.accent, p.onAccent).Clicked() {
					a.pickLibraryFolder()
				}
				b := pillButton(c.Key("sources"), iconHeadset, sourceLabel, p.hover.Over(p.bg), p.text)
				if b.Clicked() {
					a.manageSources(b)
				}
			} else {
				b := pillButton(c.Key("sources"), iconHeadset, sourceLabel, p.accent, p.onAccent)
				if b.Clicked() {
					a.manageSources(b)
					if configured && !active {
						a.sources.listOpen = true
					}
				}
				if pillButton(c.Key("folders"), iconFolder, "添加文件夹", p.hover.Over(p.bg), p.text).Clicked() {
					a.pickLibraryFolder()
				}
			}
			if active && req.cancel == nil && iconButton(c.Key("refresh"), iconReload, 18, p.muted, "重新加载").Clicked() {
				a.queryCatalog("")
			}
		})
	})
}
