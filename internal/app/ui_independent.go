package app

import (
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

func (a *app) librarySearchField(c *ui.Context) {
	p := a.pal
	field := ui.Row(c.Key("catalog-search")).Height(34).Padding(0, 12, 0, 7).Gap(7).Radius(17).AlignItems(ui.Center).Margin(0, 0, 10, 0)
	if c.Focused(a.searchBox) {
		field.Background(p.bg).Border(1, p.accent.Alpha(0.6)).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25))
	} else {
		field.Background(p.hover).Border(1, p.hairline)
	}
	field.Children(func() {
		submit := searchButton(c.Key("submit"), p.muted, strings.TrimSpace(a.query) != "")
		box := ui.TextInputBase(c.Key("query"), &a.query).Bind(&a.searchBox).Grow(1).MinWidth(0).FontSize(13).Label("搜索").Placeholder("搜索歌曲、歌手或专辑")
		if a.query != "" && iconButton(c.Key("clear"), iconX, 13, p.muted, "清除搜索").Size(24, 28).KeepFocus().Clicked() {
			a.query = ""
			if a.route.page == pageSearch {
				a.open(route{page: pageHome})
			}
		}
		if box.Submitted() || submit.Clicked() {
			q := strings.TrimSpace(a.query)
			if q == "" {
				a.open(route{page: pageHome})
				return
			}
			a.search(q)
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
	b := ui.ButtonBase(c.Key("sources")).Label("音源管理").Height(48).Radius(14).PaddingX(10).Gap(10).AlignItems(ui.Center).FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() {
		bg = p.hover
	}
	b.Background(b.AnimateColor("background", bg, motionHover))
	b.Children(func() {
		ui.Icon(c, iconHeadset).Size(18, 18).TextColor(p.accent)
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

func (a *app) independentContent(c *ui.Context) {
	r := a.route
	var tracks []model.Track
	title, sub, empty := "音乐库", "我的音乐", ""
	var req *catalogRequest
	switch r.page {
	case pageHome:
		tracks = a.catalogTracks("")
		req = &a.catalog.listing
	case pageSearch:
		title, sub = r.query, "搜索结果"
		tracks = a.catalogTracks(r.query)
		if id := a.catalog.filter; id != "" {
			var filtered []model.Track
			for _, t := range tracks {
				if id == "local" && t.LocalPath != "" {
					filtered = append(filtered, t)
					continue
				}
				for _, v := range t.Candidates {
					if v.SourceID == id {
						t.PinnedSource = id
						filtered = append(filtered, t)
						break
					}
				}
			}
			tracks = filtered
		}
		req = &a.catalog.searching
		empty = "没有找到匹配的歌曲，试试其他歌名、歌手或专辑。"
		if a.catalog.filter == "" && a.pl.CustomSources.Load() == nil {
			switch {
			case a.sources.loading:
				empty = "正在读取音源配置…"
			case a.sources.invalid || a.sources.packs.invalid:
				empty = "音源配置无法读取。请在「管理音源」中检查后重新读取。"
			case len(a.sources.config.Sources) > 0 || len(a.sources.packs.entries) > 0:
				empty = "本地没有匹配的歌曲。请在「管理音源」中启用已导入的音源。"
			default:
				empty = "本地没有匹配的歌曲。可在「管理音源」中导入并启用在线音源。"
			}
		}
	case pageDaily:
		title = "每日推荐"
		if len(a.localLikes()) > 0 {
			sub = "主要根据「我喜欢的音乐」在本机生成"
		} else {
			sub = "暂无收藏 · 本机曲库探索（收藏喜欢的歌曲后会按偏好推荐）"
		}
		tracks = a.localRecommendations()
		empty = "添加本地歌曲或启用音源并收藏几首喜欢的音乐后，这里会生成每日推荐。"
	case pageFM:
		a.fmPage(c)
		return
	case pageRecent:
		title, sub = "最近播放", "本机记录"
		tracks = a.localRecent()
		empty = "听过的歌曲会出现在这里。"
	case pageDownloads:
		title, sub = "已下载", "离线收藏"
		tracks = a.downloadTracks()
		empty = "在歌曲菜单中选择“下载到本机”，就可以离线收听。"
		if a.dl.err != "" {
			empty = a.dl.err
		}
	case pagePlaylist:
		if r.id == likedCollection {
			title, sub = "我喜欢的音乐", "我的音乐"
			tracks = a.localLikes()
			empty = "点击歌曲旁的爱心，就能把它收藏在这里。"
		} else if pl := a.localPlaylist(r.id); pl != nil {
			title, sub = pl.Name, "我的歌单"
			tracks = pl.Tracks
			empty = "在歌曲菜单中选择“添加到歌单”，就能将歌曲放到这里。"
		} else {
			a.centered(c, "歌单不可用", nil)
			return
		}
	case pageLocal:
		a.loadLibrary(false)
		if len(a.lib.tracks) == 0 {
			if busy, _, _ := a.scanningLibrary(); busy {
				a.centered(c, a.libraryScanText(c), nil)
				return
			}
			detail := "选择存放 FLAC 或 WAV 的文件夹，自动读取其中的歌曲和歌词。"
			if a.lib.err != "" {
				detail = a.lib.err
			}
			a.localEmpty(c, "添加本地音乐", detail)
			return
		}
		a.trackRows(c, a.lib.tracks, true, a.localHeader)
		return
	}
	if r.page == pageHome && len(tracks) == 0 {
		a.emptyCatalog(c)
		return
	}
	a.trackRows(c, tracks, true, func(c *ui.Context) {
		p := a.pal
		ui.Column(c.Key("list-title")).Padding(14, 12, 22, 12).Gap(8).Children(func() {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6).MaxLines(2)
			count := fmt.Sprintf("%d 首", len(tracks))
			if req != nil {
				switch {
				case req.cancel != nil:
					count += " · 正在读取音源…"
				case req.failed:
					count += " · 音源没有响应，请检查连接"
				case a.pl.CustomSources.Load() != nil:
					count += " · 在线音源与本地音乐"
				default:
					count += " · 本地音乐"
				}
			}
			ui.Text(c, count).FontSize(13).TextColor(p.muted)
			ui.Row(c.Key("actions")).Gap(10).Margin(10, 0, 0, 0).AlignItems(ui.Center).Wrap().Children(func() {
				if len(tracks) > 0 {
					if pillButton(c.Key("all"), iconPlay, "播放全部", p.accent, p.onAccent).Clicked() {
						a.playList(tracks, false)
					}
					if a.wordPill(c.Key("shuffle"), iconShuffle, "随机播放", true).Clicked() {
						a.playList(tracks, true)
					}
				}
				switch r.page {
				case pageHome, pageSearch:
					if r.page == pageSearch {
						label := "全部音源"
						if id := a.catalog.filter; id != "" {
							label = a.pl.CustomSources.Load().Name(id)
							if id == "local" {
								label = "本地音乐"
							}
						}
						if b := a.wordPill(c.Key("filter"), iconHeadset, label, true); b.Clicked() {
							var options []menuAction
							add := func(id, name string) {
								options = append(options, menuAction{label: name, do: func() { a.catalog.filter = id }})
							}
							add("", "全部音源")
							add("local", "本地音乐")
							cfg := a.sources.runtimeConfig()
							for _, spec := range cfg.Sources {
								if spec.Enabled && cfg.Enabled {
									add(customsource.Describe(spec).ID, spec.Name)
								}
							}
							a.menuBelow(b, false, [][]menuAction{options}, nil)
						}
					}
					if b := a.wordPill(c.Key("manage"), iconHeadset, "管理音源", true); b.Clicked() {
						a.manageSources(b)
					}
					if a.wordPill(c.Key("rescan"), iconReload, "刷新", true).Clicked() {
						a.queryCatalog(r.query)
						if a.lib.loaded {
							a.scanLibraryLater()
						}
					}
				case pageDaily:
					if a.wordPill(c.Key("open-fm"), iconRadio, "私人 FM", true).Clicked() {
						a.open(route{page: pageFM})
					}
				case pageDownloads:
					if b := a.countPill(c.Key("queue"), iconQueue, "下载队列", len(a.offline), true); b.Clicked() {
						a.growFrom("download-queue", b, 14)
						a.openDownloadQueue()
					}
					if a.wordPill(c.Key("folder"), iconFolder, "打开文件夹", true).Clicked() {
						a.openDownloadFolder()
					}
					if a.wordPill(c.Key("rescan"), iconReload, "重新扫描", true).Clicked() {
						a.loadDownloads(true)
					}
				case pagePlaylist:
					if r.id > 0 {
						b := a.wordPill(c.Key("edit-list"), iconMore, "管理歌单", true)
						if b.Clicked() {
							a.menuBelow(b, false, a.listMenu(r.id), nil)
						}
					}
				}
			})
			if len(tracks) == 0 && (req == nil || req.cancel == nil && !req.failed) {
				ui.Text(c, empty).Margin(28, 0, 0, 0).FontSize(13).TextColor(p.muted)
			}
		})
	})
}

func (a *app) emptyCatalog(c *ui.Context) {
	p := a.pal
	top, bottom := a.insets(c)
	title, body := "添加你的音乐", "添加本地 FLAC、WAV 文件夹，或在音源管理中导入并启用音源。"
	req := a.catalog.listing
	active := a.pl.CustomSources.Load() != nil
	if a.sources.loading || req.cancel != nil {
		title, body = "正在读取音乐库", "正在载入歌曲和专辑信息…"
	} else if req.failed {
		title, body = "暂时无法读取曲库", "打开音源管理测试连接，或直接搜索歌曲。"
	} else if active {
		title, body = "曲库里还没有歌曲", "试试搜索歌名，或在音源管理中检查服务地址。"
	}
	configured := len(a.sources.config.Sources) > 0 || len(a.sources.packs.entries) > 0
	needsRepair := a.sources.invalid || a.sources.packs.invalid
	welcome := !active && !configured && !needsRepair && !a.settings.SkippedWelcome && !a.sources.loading && req.cancel == nil && !req.failed && len(a.settings.LocalFolders) == 0 && a.privateCloud.device.Token == ""
	sourceLabel := "管理音源"
	if !active && !a.sources.loading && !a.sources.saving {
		switch {
		case needsRepair:
			title, body = "音源配置暂时无法读取", "原文件已保留。请在音源管理中检查配置后重新读取。"
		case configured:
			title, body = "已有音源，尚未启用", "请在音源管理中核对来源，选择要使用的音源并启用。"
			sourceLabel = "查看已导入的音源"
		}
	}
	if welcome {
		title, body = "欢迎使用 Cloudy Music", "选择音乐来源，或连接私人云恢复收藏和歌单。你也可以稍后在设置中完成。"
		sourceLabel = "导入音源"
	}
	ui.Column(c.Key("library-empty")).Grow(1).Padding(top, 32, bottom, 32).Center().Gap(12).Children(func() {
		ui.Image(c, a.iconBitmap(a.settings.IconLook, c.Theme().Dark)).Size(96, 96).Fit(ui.Cover).Margin(0, 0, 10, 0)
		ui.Text(c, title).FontSize(26).FontWeight(700).LetterSpacing(-0.6)
		ui.Text(c, body).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
		ui.Row(c).Gap(10).Margin(14, 0, 0, 0).Wrap().Children(func() {
			b := pillButton(c.Key("sources"), iconHeadset, sourceLabel, p.accent, p.onAccent)
			if b.Clicked() {
				a.manageSources(b)
				if welcome {
					// The first import should reveal its switch. Leave an existing
					// user's collapsed list alone when editing settings directly.
					a.sources.listOpen = true
					a.openImportChoice()
				} else if configured && !active {
					a.sources.listOpen = true
				}
			}
			if pillButton(c.Key("folders"), iconFolder, "添加文件夹", p.hover.Over(p.bg), p.text).Clicked() {
				a.pickLibraryFolder()
			}
			if welcome && pillButton(c.Key("connect-cloud"), iconCloud, "连接私人云", p.hover.Over(p.bg), p.text).Clicked() {
				if a.privateCloud.mode == 0 && !a.privateCloud.busy {
					a.privateCloud.mode = 1
				}
				a.openSettingsAt(settingsHome)
			}
			if active && req.cancel == nil && iconButton(c.Key("refresh"), iconReload, 18, p.muted, "重新加载").Clicked() {
				a.queryCatalog("")
			}
		})
		if welcome && ui.ButtonBase(c.Key("skip-welcome")).Label("跳过").Padding(8, 16, 8, 16).Radius(8).Children(func() { ui.Text(c, "跳过").FontSize(13).TextColor(p.muted) }).Clicked() {
			a.settings.SkippedWelcome = true
			a.changed()
		}

	})
}
