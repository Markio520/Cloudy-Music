package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

func playlistImportFormatLabel(f string) string {
	switch f {
	case "csv":
		return "CSV"
	case "xlsx":
		return "XLSX"
	case "json":
		return "JSON"
	case "txt":
		return "TXT"
	case "m3u8":
		return "M3U/M3U8"
	case "share":
		return "分享文本"
	case "links":
		return "链接"
	}
	return f
}

// playlistImportEnabledSourceNames 列出会收到查询的已启用且可搜索的音源。
// 禁用项不在其中——它们不会被请求。
func (a *app) playlistImportEnabledSourceNames() []string {
	cfg := a.sources.runtimeConfig()
	if !cfg.Enabled {
		return nil
	}
	var names []string
	for _, spec := range cfg.Sources {
		if !spec.Enabled {
			continue
		}
		if customsource.Describe(spec).Capabilities&customsource.CapSearch == 0 {
			continue
		}
		names = append(names, spec.Name)
	}
	return names
}

// playlistImportSourceName 将音源 ID 映射为可读音源名称（避免改选菜单暴露 32 位哈希）。
func (a *app) playlistImportSourceName(id string) string {
	if id == "" {
		return "未知音源"
	}
	if m := a.pl.CustomSources.Load(); m != nil {
		if name := m.Name(id); name != "" {
			return name
		}
	}
	for _, spec := range a.sources.runtimeConfig().Sources {
		if customsource.Describe(spec).ID == id && spec.Name != "" {
			return spec.Name
		}
	}
	for _, spec := range a.sources.config.Sources {
		if customsource.Describe(spec).ID == id && spec.Name != "" {
			return spec.Name
		}
	}
	for _, entry := range a.sources.packs.entries {
		for _, ch := range entry.Sources {
			if customsource.Describe(ch.Source).ID == id && ch.Source.Name != "" {
				return ch.Source.Name
			}
		}
	}
	return id
}

func (a *app) playlistImportAutoRow(c *ui.Context, ink paneInk, s *playlistImportState) {
	ui.Row(c.Key("import-auto-row")).Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(4, 0, 2, 0).Children(func() {
		ui.Text(c, "用已启用的音源自动匹配").FontSize(13.5).TextColor(ink.text).Grow(1).Shrink(1).MinWidth(0)
		settingSwitch(c.Key("import-auto"), &s.auto).Label("用已启用的音源自动匹配")
	})
}

// playlistImportPickFile 用系统的文件选择器选歌单文件（只读文件，不执行）。
func (a *app) playlistImportPickFile() {
	win := a.win
	s := &a.playlistImport
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择歌单文件",
			Filters: []mygo.FileFilter{{Name: "歌单文件", Extensions: []string{"csv", "xlsx", "txt", "json", "m3u", "m3u8"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() {
			s.path = paths[0]
			s.text = ""
			s.previewErr = ""
		})
	}()
}

func (a *app) playlistImportDialog(c *ui.Context) {
	s := &a.playlistImport
	if s.wasOpen && !s.open {
		a.playlistImportOnClosed()
	}
	s.wasOpen = s.open
	shown := s.open
	defer func() {
		// 点外面或按 Esc：已填内容留着，由“取消”或 ✕ 放弃。
		if !shown && !s.draft() {
			s.open = false
		}
	}()
	a.dialog(c, "playlist-import", 0.35, &shown, func(panel ui.Element) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		w, _ := c.Size()
		panel.Width(min(560, w-40)).TextColor(ink.text)
		switch s.step {
		case 2:
			a.playlistImportStatusPanel(c, ink, s)
		case 1:
			a.playlistImportPreviewPanel(c, ink, s)
		default:
			a.playlistImportInputPanel(c, ink, s)
		}
	})
}

// draft 表示有填好但还没导入的内容：误点窗口外或按 Esc 不应丢掉。
func (s *playlistImportState) draft() bool {
	switch s.step {
	case 0:
		return strings.TrimSpace(s.text) != "" || s.path != ""
	case 1:
		return true
	}
	return false
}

func (a *app) playlistImportInputPanel(c *ui.Context, ink paneInk, s *playlistImportState) {
	dialogHeader(c, ink, "导入歌单", "", func() { a.playlistImportClose() })
	dialogBody(c).Padding(0, 28).Gap(8).Children(func() {
		ta := a.editor(ui.TextArea(c.Key("import-text"), &s.text)).Placeholder("粘贴分享文本、链接，或 CSV / XLSX / TXT / JSON / M3U8 文本").
			FontSize(13).Height(120).Label("歌单文本")
		if ta.Changed() && strings.TrimSpace(s.text) != "" {
			s.path = ""
			s.previewErr = ""
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if settingButton(c.Key("import-file"), ink, "选择文件…", iconFolder, false, false).Clicked() {
				a.playlistImportPickFile()
			}
			if s.path != "" {
				if iconButton(c.Key("clear-file"), iconX, 14, ink.muted, "清除文件").Disabled(s.preparing).Clicked() {
					s.path = ""
					s.previewErr = ""
				}
				ui.Text(c, s.path).Tooltip(s.path).FontSize(12).TextColor(ink.muted).SingleLine().MinWidth(0).Shrink(1)
			}
		})
		a.playlistImportAutoRow(c, ink, s)
		// What leaves the machine, said only when it will.
		if s.auto {
			ui.Text(c, "仅向已启用音源发送歌名与歌手").FontSize(12).TextColor(ink.muted)
		}
		if s.preparing {
			ui.Text(c, "正在读取…").FontSize(12).TextColor(ink.muted)
		}
		if s.previewErr != "" {
			ui.Text(c, s.previewErr).FontSize(12.5).TextColor(dangerColor)
		}
	})
	dialogFooter(c, func() {
		if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
			a.playlistImportClose()
		}
		empty := strings.TrimSpace(s.text) == "" && strings.TrimSpace(s.path) == ""
		if primaryButton(c.Key("preview"), "预览", nil, a.pal, empty || s.preparing).Clicked() && !empty && !s.preparing {
			a.playlistImportStartPrepare()
		}
	})
}

// playlistImportListHeight 是预览/状态页条目列表的最大高度：窗口矮时跟着
// 缩小，保证翻页与页脚按钮始终在窗口内可点。
func (a *app) playlistImportListHeight(c *ui.Context) float32 {
	h := a.winHeight(c)
	if h <= 0 {
		h = 800
	}
	return max(140, min(h*0.42, 420))
}

// playlistImportPageControls 画翻页控件（首页/上一页/页码/下一页/末页）。
func (a *app) playlistImportPageControls(c *ui.Context, ink paneInk, page *int, total int, prefix string) {
	pages := (total + playlistImportPageSize - 1) / playlistImportPageSize
	if pages <= 1 {
		return
	}
	if *page >= pages {
		*page = pages - 1
	}
	if *page < 0 {
		*page = 0
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		if settingButton(c.Key(prefix+"-first"), ink, "首页", nil, false, false).Disabled(*page == 0).Clicked() && *page > 0 {
			*page = 0
		}
		if settingButton(c.Key(prefix+"-prev"), ink, "上一页", nil, false, false).Disabled(*page == 0).Clicked() && *page > 0 {
			*page--
		}
		ui.Text(c, fmt.Sprintf("第 %d / %d 页", *page+1, pages)).FontSize(12).TextColor(ink.muted)
		if settingButton(c.Key(prefix+"-next"), ink, "下一页", nil, false, false).Disabled(*page >= pages-1).Clicked() && *page < pages-1 {
			*page++
		}
		if settingButton(c.Key(prefix+"-last"), ink, "末页", nil, false, false).Disabled(*page >= pages-1).Clicked() {
			*page = pages - 1
		}
	})
}

func (a *app) playlistImportPreviewPanel(c *ui.Context, ink paneInk, s *playlistImportState) {
	p := s.preview
	title := "导入预览"
	if p.Name != "" {
		title = "导入预览 · " + p.Name
	}
	sub := fmt.Sprintf("%s · 共 %d 首 · 重复 %d · 缺项 %d", playlistImportFormatLabel(string(p.Format)), p.Count(), p.DuplicateCount(), p.MissingCount())
	if p.Partial {
		sub += " · 部分结果"
	}
	dialogHeader(c, ink, title, sub, func() { a.playlistImportClose() })
	dialogBody(c).Padding(0, 28).Gap(4).Children(func() {
		if s.reimport != 0 {
			d := playlistImportDiffFor(s.rows, s.removed, p.Entries)
			actualRemoved := len(d.Removed) - len(d.Protected)
			diffText := fmt.Sprintf("重导差异：新增 %d · 删除 %d · 变化 %d · 保留 %d",
				len(d.Added), actualRemoved, len(d.Changed), d.Kept+len(d.Protected))
			if len(d.Protected) > 0 {
				diffText += fmt.Sprintf("（含 %d 条锁定/人工保留）", len(d.Protected))
			}
			if d.Skipped > 0 {
				diffText += fmt.Sprintf(" · 已移除的 %d 首不恢复", d.Skipped)
			}
			ui.Text(c, diffText).FontSize(12.5).TextColor(ink.muted)
			ui.Text(c, "手动添加的歌、锁定与人工改选过的条目会保留，不会被覆盖。").FontSize(11.5).TextColor(ink.faint)
		}
		if p.Partial && p.LimitNote != "" {
			ui.Text(c, p.LimitNote).FontSize(12.5).TextColor(ink.muted)
		}
		start, end, _ := playlistImportPageOf(len(p.Entries), s.previewPage)
		ui.Scroll(c.Key("import-preview-rows")).MaxHeight(a.playlistImportListHeight(c)).Shrink(0).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for i := start; i < end; i++ {
					e := p.Entries[i]
					line := fmt.Sprintf("%d. %s", e.Pos, e.Title)
					if len(e.Artists) > 0 {
						line += " — " + strings.Join(e.Artists, " / ")
					}
					ui.Text(c, line).FontSize(13).SingleLine()
				}
			})
		})
		if len(p.Entries) > playlistImportPageSize {
			a.playlistImportPageControls(c, ink, &s.previewPage, len(p.Entries), "preview-page")
		} else if len(p.Entries) > 0 {
			ui.Text(c, fmt.Sprintf("共 %d 条", len(p.Entries))).FontSize(12).TextColor(ink.muted)
		}
		for i, d := range p.Duplicates {
			if i >= 5 {
				break
			}
			var positions []string
			for _, pos := range d.Positions {
				positions = append(positions, fmt.Sprint(pos))
			}
			ui.Text(c, fmt.Sprintf("重复：%s（第 %s 条，多 %d 次）", d.Title, strings.Join(positions, "、"), d.Count)).FontSize(12).TextColor(ink.muted)
		}
		for i, m := range p.Missing {
			if i >= 5 {
				break
			}
			ui.Text(c, fmt.Sprintf("缺项：第 %d 条无标题", m.Pos)).FontSize(12).TextColor(ink.muted)
		}
		for i, w := range p.Warnings {
			if i >= 3 {
				break
			}
			ui.Text(c, "提示："+w).FontSize(12).TextColor(ink.muted)
		}
		a.playlistImportAutoRow(c, ink, s)
		names := a.playlistImportEnabledSourceNames()
		note := "确认后会向已启用的音源查询 歌曲名 + 歌手。"
		if len(names) > 0 {
			note = "确认后会向这些已启用的音源查询 歌曲名 + 歌手：" + strings.Join(names, "、")
		} else {
			note = "没有已启用的可搜索音源：仍可保存歌单，之后可一键重试匹配。"
		}
		ui.Text(c, note).FontSize(12).TextColor(ink.muted).LineHeight(1.4)
		if s.confirming {
			ui.Text(c, "正在写入…").FontSize(12).TextColor(ink.muted)
		}
		if s.previewErr != "" {
			ui.Text(c, s.previewErr).FontSize(12.5).TextColor(dangerColor)
		}
	})
	dialogFooter(c, func() {
		if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
			a.playlistImportClose()
		}
		if settingButton(c.Key("back"), ink, "返回", nil, false, false).Disabled(s.confirming).Clicked() {
			s.step = 0
		}
		confirmLabel := fmt.Sprintf("确认导入 %d 首", p.Count())
		if s.reimport != 0 {
			confirmLabel = fmt.Sprintf("确认重导 %d 首", p.Count())
		}
		if primaryButton(c.Key("confirm"), confirmLabel, nil, a.pal, p.Count() == 0 || s.confirming).Clicked() && p.Count() > 0 && !s.confirming {
			if s.reimport != 0 {
				a.playlistImportReimportConfirm()
			} else {
				a.playlistImportConfirm()
			}
		}
	})
}

// playlistImportPageOf 返回第 page 页的 [start,end) 与总页数（page 越界时
// 调用方需先钳制；这里给出安全值）。
func playlistImportPageOf(n, page int) (start, end, pages int) {
	if n <= 0 {
		return 0, 0, 1
	}
	pages = (n + playlistImportPageSize - 1) / playlistImportPageSize
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	start = page * playlistImportPageSize
	end = min(start+playlistImportPageSize, n)
	return
}

func (a *app) playlistImportStatusPanel(c *ui.Context, ink paneInk, s *playlistImportState) {
	st := playlistImportStatsOf(s.rows, s.candidates)
	title := "导入歌单"
	sub := fmt.Sprintf("已匹配 %d · 待确认 %d · 未匹配 %d · 查询失败 %d · 候选命中 %d · 目录可播 %d",
		st.Matched, st.Pending, st.Unmatched, st.QueryFailed, st.CandidateHits, st.Playable)
	dialogHeader(c, ink, title, sub, func() { a.playlistImportClose() })
	dialogBody(c).Padding(0, 28).Gap(4).Children(func() {
		if s.notice != "" {
			ui.Text(c, s.notice).FontSize(12.5).TextColor(ink.muted)
		}
		if s.syncNotice != "" && s.syncNotice != s.notice {
			ui.Text(c, s.syncNotice).FontSize(12.5).TextColor(ink.muted)
		}
		if s.matching {
			progressText := "正在匹配…（可点“取消匹配”停止，已完成的条目保留）"
			if s.matchTotal > 0 {
				progressText = fmt.Sprintf("正在匹配 %d / %d…（可点“取消匹配”停止，已完成的条目保留）", s.matchDone, s.matchTotal)
			}
			ui.Text(c, progressText).FontSize(12).TextColor(ink.muted)
		}
		pages := (len(s.rows) + playlistImportPageSize - 1) / playlistImportPageSize
		if s.page >= pages {
			s.page = max(0, pages-1)
		}
		if s.page < 0 {
			s.page = 0
		}
		start, end, _ := playlistImportPageOf(len(s.rows), s.page)
		ui.Scroll(c.Key("import-status-rows")).MaxHeight(a.playlistImportListHeight(c)).Shrink(0).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				for i := start; i < end; i++ {
					r := s.rows[i]
					label := playlistImportStatusLabel(r.Status)
					line := fmt.Sprintf("%d. %s — %s", r.Pos, r.Title, label)
					if r.Locked {
						line += " · 已锁定"
					}
					if r.Manual {
						line += " · 人工选择"
					}
					if r.Playable && !r.Verified && r.Status == playlistImportMatched {
						line += " · 目录可播（未验证）"
					}
					if r.Verified && r.Status == playlistImportMatched {
						line += " · 已验证可播"
					}
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, line).FontSize(12.5).SingleLine().Grow(1).Shrink(1).MinWidth(0)
						lockLabel := "锁定"
						if r.Locked {
							lockLabel = "解锁"
						}
						lb := settingButton(c.Key(fmt.Sprintf("import-lock-%d", r.Pos)), ink, lockLabel, nil, false, false)
						lb.Label(fmt.Sprintf("%s %d", lockLabel, r.Pos))
						if lb.Clicked() {
							a.playlistImportSetLocked(r.Pos, !r.Locked)
						}
						if cs := s.candidates[r.Pos]; len(cs) > 0 {
							pick := settingButton(c.Key(fmt.Sprintf("import-pick-%d", r.Pos)), ink, "改选", nil, false, false)
							pick.Label(fmt.Sprintf("改选 %d", r.Pos))
							if pick.Clicked() {
								var acts []menuAction
								for _, c := range cs {
									cc := c
									cl := cc.Title
									if len(cc.Artists) > 0 {
										cl += " — " + strings.Join(cc.Artists, " / ")
									}
									cl += " · " + a.playlistImportSourceName(cc.SourceID)
									if cc.Playable {
										cl += " · 目录可播"
									}
									acts = append(acts, menuAction{label: cl, icon: iconNote,
										do: func() { a.playlistImportChoose(r.Pos, cc.SourceID, cc.SourceKey) }})
								}
								a.menuBelow(pick, false, [][]menuAction{acts}, nil)
							}
						}
					})
				}
			})
		})
		if len(s.rows) > playlistImportPageSize {
			a.playlistImportPageControls(c, ink, &s.page, len(s.rows), "status-page")
		}
	})
	dialogFooter(c, func() {
		if s.matching {
			if settingButton(c.Key("import-cancel-match"), ink, "取消匹配", nil, false, false).Clicked() {
				a.playlistImportCancelMatch()
			}
		} else {
			if st.Unmatched+st.QueryFailed > 0 {
				if settingButton(c.Key("import-retry"), ink, "仅重试未解决项", nil, false, false).Clicked() {
					a.playlistImportStartRetryUnresolved()
				}
			}
			if settingButton(c.Key("import-rematch"), ink, "重新匹配", nil, false, false).Clicked() {
				a.playlistImportStartRematch()
			}
			if settingButton(c.Key("import-reimport"), ink, "重新导入…", nil, false, false).Clicked() {
				a.playlistImportStartReimport()
			}
		}
		if primaryButton(c.Key("import-done"), "完成", nil, a.pal, false).Clicked() {
			a.playlistImportClose()
		}
	})
}

func playlistImportStatusLabel(status string) string {
	switch status {
	case playlistImportMatched:
		return "已匹配"
	case playlistImportPending:
		return "待确认"
	case playlistImportQueryFailed:
		return "查询失败"
	}
	return "未匹配"
}
