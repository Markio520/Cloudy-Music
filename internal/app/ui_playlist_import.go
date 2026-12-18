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
	case "m3u8":
		return "M3U8"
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

// playlistImportPickFile 用系统的文件选择器选 CSV / M3U8（只读文件，不执行）。
func (a *app) playlistImportPickFile() {
	win := a.win
	s := &a.playlistImport
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择歌单文件",
			Filters: []mygo.FileFilter{{Name: "歌单文件", Extensions: []string{"csv", "m3u8", "m3u"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { s.path = paths[0] })
	}()
}

func (a *app) playlistImportDialog(c *ui.Context) {
	s := &a.playlistImport
	a.dialog(c, "playlist-import", 0.35, &s.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		panel.Width(560).TextColor(ink.text)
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

func (a *app) playlistImportInputPanel(c *ui.Context, ink paneInk, s *playlistImportState) {
	dialogHeader(c, ink, "导入歌单", "粘贴分享文本或链接，或选择一个 CSV / M3U8 文件。", func() { s.open = false })
	ui.Column(c).Padding(0, 28).Gap(8).Children(func() {
		ui.TextArea(c.Key("import-text"), &s.text).Placeholder("粘贴分享文本、链接，或 CSV / M3U8 文本").
			FontSize(13).Height(120).Label("歌单文本")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if settingButton(c.Key("import-file"), ink, "选择文件…", iconFolder, false, false).Clicked() {
				a.playlistImportPickFile()
			}
			if s.path != "" {
				ui.Text(c, s.path).FontSize(12).TextColor(ink.muted).SingleLine().MinWidth(0).Shrink(1)
			}
		})
		ui.Switch(c.Key("import-auto"), &s.auto).Label("用已启用的音源自动匹配")
		ui.Text(c, "确认后会向已启用的音源查询 歌曲名 + 歌手（不会发送整张歌单或链接）。").
			FontSize(12).TextColor(ink.muted).LineHeight(1.4)
		if s.previewErr != "" {
			ui.Text(c, s.previewErr).FontSize(12.5).TextColor(dangerColor)
		}
	})
	dialogFooter(c, func() {
		if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
			s.open = false
		}
		empty := strings.TrimSpace(s.text) == "" && strings.TrimSpace(s.path) == ""
		if primaryButton(c.Key("preview"), "预览", nil, a.pal, empty).Clicked() && !empty {
			a.playlistImportPrepare()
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
	dialogHeader(c, ink, title, sub, func() { s.open = false })
	ui.Column(c).Padding(0, 28).Gap(4).Children(func() {
		if s.reimport != 0 {
			d := playlistImportDiffOf(s.rows, p.Entries)
			ui.Text(c, fmt.Sprintf("重导差异：新增 %d · 删除 %d · 变化 %d · 保留 %d",
				len(d.Added), len(d.Removed), len(d.Changed), d.Kept)).FontSize(12.5).TextColor(ink.muted)
			ui.Text(c, "锁定与人工改选过的条目会保留，不会被覆盖。").FontSize(11.5).TextColor(ink.faint)
		}
		if p.Partial && p.LimitNote != "" {
			ui.Text(c, p.LimitNote).FontSize(12.5).TextColor(ink.muted)
		}
		limit := min(len(p.Entries), 20)
		for i := 0; i < limit; i++ {
			e := p.Entries[i]
			line := fmt.Sprintf("%d. %s", e.Pos, e.Title)
			if len(e.Artists) > 0 {
				line += " — " + strings.Join(e.Artists, " / ")
			}
			ui.Text(c, line).FontSize(13).SingleLine()
		}
		if len(p.Entries) > limit {
			ui.Text(c, fmt.Sprintf("… 还有 %d 首未显示", len(p.Entries)-limit)).FontSize(12).TextColor(ink.muted)
		}
		for i, d := range p.Duplicates {
			if i >= 5 {
				break
			}
			ui.Text(c, fmt.Sprintf("重复：%s（位置 %v，多 %d 次）", d.Title, d.Positions, d.Count)).FontSize(12).TextColor(ink.muted)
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
		ui.Switch(c.Key("import-auto"), &s.auto).Label("用已启用的音源自动匹配")
		names := a.playlistImportEnabledSourceNames()
		note := "确认后会向已启用的音源查询 歌曲名 + 歌手。"
		if len(names) > 0 {
			note = "确认后会向这些已启用的音源查询 歌曲名 + 歌手：" + strings.Join(names, "、")
		} else {
			note = "没有已启用的可搜索音源：仍可保存歌单，之后可一键重试匹配。"
		}
		ui.Text(c, note).FontSize(12).TextColor(ink.muted).LineHeight(1.4)
		if s.auto {
			ui.Text(c, "将查询：歌曲名 + 歌手").FontSize(11.5).TextColor(ink.faint)
		}
		if s.previewErr != "" {
			ui.Text(c, s.previewErr).FontSize(12.5).TextColor(dangerColor)
		}
	})
	dialogFooter(c, func() {
		if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
			s.open = false
		}
		if settingButton(c.Key("back"), ink, "返回", nil, false, false).Clicked() {
			s.step = 0
		}
		confirmLabel := fmt.Sprintf("确认导入 %d 首", p.Count())
		if s.reimport != 0 {
			confirmLabel = fmt.Sprintf("确认重导 %d 首", p.Count())
		}
		if primaryButton(c.Key("confirm"), confirmLabel, nil, a.pal, p.Count() == 0).Clicked() && p.Count() > 0 {
			if s.reimport != 0 {
				a.playlistImportReimportConfirm()
			} else {
				a.playlistImportConfirm()
			}
		}
	})
}

func (a *app) playlistImportStatusPanel(c *ui.Context, ink paneInk, s *playlistImportState) {
	st := playlistImportStatsOf(s.rows, s.candidates)
	title := "导入歌单"
	sub := fmt.Sprintf("已匹配 %d · 待确认 %d · 未匹配 %d · 查询失败 %d · 候选命中 %d · 可播 %d",
		st.Matched, st.Pending, st.Unmatched, st.QueryFailed, st.CandidateHits, st.Playable)
	dialogHeader(c, ink, title, sub, func() { s.open = false })
	ui.Column(c).Padding(0, 28).Gap(4).Children(func() {
		if s.notice != "" {
			ui.Text(c, s.notice).FontSize(12.5).TextColor(ink.muted)
		}
		limit := min(len(s.rows), 20)
		for i := 0; i < limit; i++ {
			r := s.rows[i]
			label := playlistImportStatusLabel(r.Status)
			line := fmt.Sprintf("%d. %s — %s", r.Pos, r.Title, label)
			if r.Locked {
				line += " · 已锁定"
			}
			if r.Playable && r.Status == playlistImportMatched {
				line += " · 可播"
			}
			ui.Text(c, line).FontSize(12.5).SingleLine()
			ui.Row(c).Gap(6).Children(func() {
				lockLabel := "锁定"
				if r.Locked {
					lockLabel = "解锁"
				}
				if settingButton(c.Key(fmt.Sprintf("import-lock-%d", r.Pos)), ink, lockLabel, nil, false, false).Clicked() {
					a.playlistImportSetLocked(r.Pos, !r.Locked)
				}
				if cs := s.candidates[r.Pos]; len(cs) > 0 {
					pick := settingButton(c.Key(fmt.Sprintf("import-pick-%d", r.Pos)), ink, "改选", nil, false, false)
					if pick.Clicked() {
						var acts []menuAction
						for _, c := range cs {
							cc := c
							cl := cc.Title
							if len(cc.Artists) > 0 {
								cl += " — " + strings.Join(cc.Artists, " / ")
							}
							cl += " · " + cc.SourceID
							if cc.Playable {
								cl += " · 可播"
							}
							acts = append(acts, menuAction{label: cl, icon: iconNote,
								do: func() { a.playlistImportChoose(r.Pos, cc.SourceID, cc.SourceKey) }})
						}
						a.menuBelow(pick, false, [][]menuAction{acts}, nil)
					}
				}
			})
		}
		if len(s.rows) > limit {
			ui.Text(c, fmt.Sprintf("… 还有 %d 条未显示", len(s.rows)-limit)).FontSize(12).TextColor(ink.muted)
		}
	})
	dialogFooter(c, func() {
		if settingButton(c.Key("import-retry"), ink, "仅重试未解决项", nil, false, false).Clicked() {
			a.playlistImportStartRetryUnresolved()
		}
		if settingButton(c.Key("import-rematch"), ink, "重新匹配", nil, false, false).Clicked() {
			a.playlistImportStartRematch()
		}
		if settingButton(c.Key("import-reimport"), ink, "重新导入…", nil, false, false).Clicked() {
			a.playlistImportStartReimport()
		}
		if settingButton(c.Key("import-cancel-match"), ink, "取消匹配", nil, false, false).Clicked() {
			a.playlistImportCancelMatch()
		}
		if primaryButton(c.Key("import-done"), "完成", nil, a.pal, false).Clicked() {
			s.open = false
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
