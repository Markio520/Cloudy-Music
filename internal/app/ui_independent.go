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

func (a *app) searchPlaceholder(c *ui.Context) string {
	w, _ := c.Size()
	// Leave room for both the filter and the optional history button.
	room := a.sideWidth(w) - 28 - 15 - 19 - 24 - 8
	if len(a.settings.SearchHistory) > 0 {
		room -= 28
	}
	switch a.catalog.filter {
	case "":
		if room < 130 {
			return "搜索音乐"
		}
		return "搜索歌曲、歌手或专辑"
	case "local":
		if room < 78 {
			return "搜索本地"
		}
		return "搜索本地音乐"
	default:
		if name := a.pl.CustomSources.Load().Name(a.catalog.filter); name != "" && float32(len([]rune(name))+6)*13 <= room {
			return "在 " + name + " 中搜索"
		}
		if room < 78 {
			return "搜索音源"
		}
		return "搜索已选音源"
	}
}

func (a *app) searchHistoryMenu() [][]menuAction {
	items := make([]menuAction, 0, len(a.settings.SearchHistory))
	for _, query := range a.settings.SearchHistory {
		items = append(items, menuAction{
			label: query, icon: iconHistory,
			do: func() {
				a.query = query
				a.search(query)
				if a.catalog.filter == "local" {
					a.stopCatalogSearch()
				}
			},
			alternate: &menuAction{
				label: "删除搜索记录「" + query + "」", icon: iconX,
				do: func() { a.removeSearchHistory(query) },
			},
		})
	}
	return [][]menuAction{items, {{label: "清空搜索历史", icon: iconTrash, danger: true, do: a.clearSearchHistory}}}
}

func (a *app) removeSearchHistory(query string) {
	next := a.settings
	next.SearchHistory = slices.DeleteFunc(slices.Clone(next.SearchHistory), func(s string) bool { return s == query })
	if err := next.save(); err != nil {
		a.say("search-history", "删除搜索记录失败")
		return
	}
	a.settings.SearchHistory = next.SearchHistory
	if len(next.SearchHistory) > 0 {
		a.menu.groups = a.searchHistoryMenu()
		a.menu.open = true
		if !a.menu.searchable() {
			a.menu.query = ""
		}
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
		box := a.editor(ui.TextInputBase(c.Key("query"), &a.query)).Bind(&a.searchBox).FocusBind(&a.searchFocus, true).Grow(1).MinWidth(0).FontSize(13).Label("搜索").Placeholder(a.searchPlaceholder(c))
		clearSearch := func() {
			a.query = ""
			a.stopCatalogSearch()
			if a.route.page == pageSearch {
				a.open(route{page: pageHome})
				a.plView.query = ""
			}
		}
		// As in the list's filter: Esc clears it, then leaves it.
		box.OnShortcut(0, ui.KeyEscape, func() {
			if a.query != "" {
				clearSearch()
			} else {
				a.searchFocus = false
				a.searchBox.CancelFocus(c)
			}
		})
		if a.query != "" && iconButton(c.Key("clear"), iconX, 13, p.muted, "清除搜索").Size(24, 28).KeepFocus().Clicked() {
			clearSearch()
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
				a.menuBelow(field, false, a.searchHistoryMenu(), nil)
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
		add := iconButton(c.Key("new-list"), iconPlus, 14, a.pal.muted, "新建或导入歌单").Tooltip("新建或导入歌单")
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
	if a.fullBatchBar(c) {
		b.Height(36)
	}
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
		if count > 0 {
			ui.Text(c, fmt.Sprintf("%d 个已启用", count)).FontSize(11.5).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
		}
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
	if !online {
		// Offline it is one more row, in line with 音源管理 above it.
		b.Height(40).Border(0, ui.Transparent).PaddingX(10).Gap(10).Justify(ui.Start)
		bg = ui.Transparent
	}
	if a.fullBatchBar(c) {
		b.Height(36)
	}
	if b.Hovered() {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	b.Children(func() {
		if !online {
			ui.Icon(c, iconUser).Size(18, 18).TextColor(p.muted)
			ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine()
			return
		}
		ui.Box(c).Size(30, 30).Radius(999).Center().Shrink(0).Background(avBg).Children(func() {
			if initial != "" {
				ui.Text(c, initial).FontSize(12.5).FontWeight(700).TextColor(avFg).SingleLine()
			} else {
				ui.Icon(c, iconUser).Size(15, 15).TextColor(avFg)
			}
			dotCol := a.okInk()
			if len(a.effectiveAccountInfo().PendingApprovals) > 0 {
				dotCol = a.warnInk()
			}
			ui.Box(c).Absolute().Bottom(0).Right(0).Size(8, 8).Radius(999).
				Background(dotCol).Border(1.5, p.bg)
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
		title = "全局搜索 · " + r.query
		tracks = a.catalogTracks(r.query)
		// The local scope already excludes remote results at the merge.
		if a.catalog.filter != "local" {
			tracks = a.filterCatalogBySource(tracks, a.catalog.filter)
		}
		req = &a.catalog.searching
		empty = "没有找到匹配的歌曲"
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
	case pageFM:
		a.fmPage(c)
		return
	case pageRecent:
		title = "最近播放"
		tracks = a.localRecent()
	case pageDownloads:
		a.downloadsPage(c)
		return
	case pagePlaylist:
		if r.id == likedCollection {
			title = "我喜欢的音乐"
			tracks = a.localLikes()
		} else if pl := a.localPlaylist(r.id); pl != nil {
			title = pl.Name
			tracks = pl.Tracks
		} else {
			a.centered(c, "歌单不可用", nil)
			return
		}
	case pageLocal:
		a.localPage(c)
		return
	}
	if len(tracks) == 0 && len(a.settings.LocalFolders) > 0 &&
		(r.page == pageHome || r.page == pageSearch && (a.catalog.filter == "local" || a.catalog.filter == "") && req.cancel == nil) &&
		(!a.lib.loaded || a.lib.scanning != 0) {
		a.libraryLoading(c)
		return
	}
	if r.page == pageHome && len(tracks) == 0 {
		if a.lib.err != "" && req.cancel == nil && !a.sources.loading && a.pl.CustomSources.Load() == nil && len(a.settings.LocalFolders) > 0 {
			a.localEmpty(c, "本地音乐暂时不可用", a.localEmptyMessage())
			return
		}
		a.emptyCatalog(c)
		return
	}
	// Nothing to list, and nothing on its way or gone wrong to say so: the
	// last row of a list may still be leaving.
	settled := req == nil || req.cancel == nil && !req.failed
	if len(tracks) == 0 && settled && !(r.page == pageSearch && a.catalog.filter != "") {
		a.emptyList(c, r, title, empty)
		return
	}
	a.toolRows(c, tracks, true, func(c *ui.Context) {
		p := a.pal
		shown := a.listShown(tracks)
		width := a.pageWidth(c)
		header := ui.Column(c.Key("list-title")).Padding(14, 12, 16, 12).Gap(8)
		if width < 400 {
			header.Padding(0, 6, 4, 6).Gap(4)
		}
		short := a.shortHead(c)
		if short {
			a.shortPad(c, header)
		}
		words := width >= 400
		if short {
			words = width >= 620 // on one line
		}
		roomy := !short || words
		buttons := func() {
			if r.page == pageSearch {
				// Playing comes first, as on every page.
				a.listPlayButtons(c, shown, words)
				if req != nil && req.cancel != nil {
					if a.wordPill(c.Key("stop-search"), iconX, "停止", roomy).Clicked() {
						a.stopCatalogSearch()
					}
				} else if a.wordPill(c.Key("rescan"), iconReload, "刷新", roomy).Clicked() {
					a.refreshCatalog(r.query)
				}
				if a.catalog.filter != "local" && !a.listFiltered() && ((req != nil && req.failed) || a.sources.invalid || a.sources.packs.invalid || (len(tracks) == 0 && len(a.sources.config.Sources) > 0 && a.pl.CustomSources.Load() == nil)) {
					if b := a.wordPill(c.Key("manage"), iconHeadset, "管理音源", roomy); b.Clicked() {
						a.manageSources(b)
					}
				}
				return
			}

			a.listPlayButtons(c, shown, words)
			switch r.page {
			case pageHome:
				if a.wordPill(c.Key("rescan"), iconReload, "刷新", roomy).Clicked() {
					a.refreshCatalog(r.query)
				}
			case pageDaily:
				if len(tracks) > 0 && a.wordPill(c.Key("open-fm"), iconRadio, "私人 FM", roomy).Clicked() {
					a.open(route{page: pageFM})
				}
			case pageRecent:
				if len(tracks) == 0 {
					if pillButton(c.Key("recent-home"), iconHome, "去音乐库", p.accent, p.onAccent).Clicked() {
						a.open(route{page: pageHome})
					}
				} else {
					label := fmt.Sprintf("清空全部记录（%d）", len(tracks))
					snap := slices.Clone(tracks)
					ask := func() { a.library.edit.clearRecent = snap }
					if a.listFiltered() {
						b := a.wordPill(c.Key("recent-more"), iconMore, "更多", roomy)
						if b.Clicked() {
							a.menuBelow(b, false, [][]menuAction{{{label: label, icon: iconTrash, danger: true, do: ask}}}, nil)
						}
					} else if a.wordPill(c.Key("clear-recent"), iconTrash, label, roomy).Clicked() {
						ask()
					}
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

					} else if b := a.wordPill(c.Key("pick-songs"), iconPlus, "添加歌曲", words); b.Clicked() {
						a.growFrom("local-playlist", b, 14)
						a.openPlaylistPicker(r.id)
					}
					b := a.wordPill(c.Key("edit-list"), iconMore, "管理歌单", words)
					if b.Clicked() {
						a.menuBelow(b, false, a.listMenu(r.id), nil)
					}
				}
			}
		}
		var folded func()
		if a.foldHead(c) && !a.rowsBatchActive() {
			folded = func() {
				a.foldedButtons(c, shown, buttons, func() [][]menuAction { return a.foldedActions(r, tracks) })
			}
		}
		header.Children(func() {
			if short {
				a.shortTitle(c, title, "", tracks, folded)
			} else if width < 400 {
				ui.Text(c, title).FontSize(22).FontWeight(700).SingleLine().Tooltip(title)
			} else {
				listTitle(c, title)
			}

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
			}
			if status != "" {
				ui.Text(c, status).FontSize(13).TextColor(p.muted)
			}

			if folded != nil || a.rowsBatchActive() {
				return
			}
			actions := ui.Row(c.Key("actions")).Gap(10).Margin(8, 0, 0, 0).AlignItems(ui.Center).Wrap()
			if width < 400 || short {
				actions.Gap(6).Margin(0)
			}
			actions.Children(buttons)

			if len(tracks) == 0 && (req == nil || req.cancel == nil && !req.failed) {
				ui.Text(c, empty).Margin(20, 0, 0, 0).FontSize(13).TextColor(p.muted)
			}
		})
	})
}

// refreshCatalog reads the sources again, and the music folders once known.
func (a *app) refreshCatalog(query string) {
	a.queryCatalog(query)
	if a.lib.loaded {
		a.scanLibraryLater()
	}
}

// foldedActions are the buttons of a list's page but 播放 and 随机播放, as the
// menu of a foldHead.
func (a *app) foldedActions(r route, tracks []model.Track) [][]menuAction {
	switch r.page {
	case pageHome, pageSearch:
		refresh := menuAction{label: "刷新", icon: iconReload, do: func() { a.refreshCatalog(r.query) }}
		if r.page == pageHome {
			return [][]menuAction{{refresh}}
		}
		if a.catalog.searching.cancel != nil {
			refresh = menuAction{label: "停止", icon: iconX, do: a.stopCatalogSearch}
		}
		return [][]menuAction{{refresh, {label: "管理音源", icon: iconHeadset, do: func() { a.openSettingsAt(settingsAccount) }}}}
	case pageDaily:
		return [][]menuAction{{{label: "私人 FM", icon: iconRadio, do: func() { a.open(route{page: pageFM}) }}}}
	case pageRecent:
		snap := slices.Clone(tracks)
		return [][]menuAction{{{label: fmt.Sprintf("清空全部记录（%d）", len(tracks)), icon: iconTrash, danger: true, do: func() { a.library.edit.clearRecent = snap }}}}
	case pagePlaylist:
		if r.id > 0 {
			return append([][]menuAction{{{label: "添加歌曲", icon: iconPlus, do: func() { a.openPlaylistPicker(r.id) }}}}, a.listMenu(r.id)...)
		}
	}
	return nil
}

func (a *app) welcomeStepCard(c *ui.Context, key string, icon *ui.SVG, title string, primary bool) ui.Element {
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
		})
		ui.Icon(c, iconForward).Size(15, 15).TextColor(p.faint).Shrink(0)
	})
	return card
}

func (a *app) emptyCatalog(c *ui.Context) {
	p := a.pal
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
		title = "欢迎使用 Cloudy"
		sub = ""
		sourceLabel = "导入音源"
	}
	a.emptyPage(c, func() {
		w, h := c.Size()
		// Keep the five-character cloud label between its badge and chevron.
		side := min(32, max(12, (w-a.sideWidth(w)-204)/2))
		gap, stepsTop := float32(10), float32(10)
		iconSize, titleSize := float32(84), float32(26)
		if welcome {
			iconSize = 72
		}
		if h < 440 {
			iconSize, titleSize, gap, stepsTop = 32, 21, 6, 0
		}
		ui.Column(c.Key("library-empty")).Grow(1).Padding(0, side).Center().Gap(gap).Children(func() {
			ui.Image(c, a.iconBitmap(a.settings.IconLook, c.Theme().Dark)).Size(iconSize, iconSize).Fit(ui.Cover).Margin(0, 0, 6, 0)
			ui.Text(c, title).FontSize(titleSize).FontWeight(700).LetterSpacing(-0.6).TextAlign(ui.Center)
			if sub != "" {
				ui.Text(c, sub).FontSize(13).TextColor(p.muted).TextAlign(ui.Center).MaxWidth(460)
			}
			if welcome {
				ui.Column(c.Key("welcome-steps")).WidthPercent(100).MaxWidth(460).Gap(8).Margin(stepsTop, 0, 4, 0).Children(func() {
					if a.welcomeStepCard(c, "folders", iconFolder, "添加文件夹", true).Clicked() {
						a.pickLibraryFolder()
					}
					if b := a.welcomeStepCard(c, "sources", iconHeadset, sourceLabel, false); b.Clicked() {
						a.manageSources(b)
						// The first import should reveal its switch. Leave an existing
						// user's collapsed list alone when editing settings directly.
						a.sources.listOpen = true
						a.openImportChoice()
					}
					if b := a.welcomeStepCard(c, "connect-cloud", iconCloud, "连接私人云", false); b.Clicked() {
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

			ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Wrap().Justify(ui.Center).Children(func() {
				sourcePrimary := (configured && !active) || needsRepair
				if !sourcePrimary {
					if pillButton(c.Key("folders"), iconFolder, "添加文件夹", p.accent, p.onAccent).Clicked() {
						a.pickLibraryFolder()
					}
					b := pillButton(c.Key("sources"), iconHeadset, sourceLabel, a.chip(), p.text)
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
					if pillButton(c.Key("folders"), iconFolder, "添加文件夹", a.chip(), p.text).Clicked() {
						a.pickLibraryFolder()
					}
				}
				if active && req.cancel == nil && iconButton(c.Key("refresh"), iconReload, 18, p.muted, "重新加载").Clicked() {
					a.queryCatalog("")
				}
			})
		})
	})
}
