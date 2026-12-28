package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
)

type libraryToast struct {
	title  string
	action string
	do     func()
}

type libraryEditor struct {
	clearRecent  []model.Track
	open         bool
	command      libraryCommand
	pickerQuery  string
	pickerSel    map[string]model.Track
	pickerOrder  []string
	pickerScroll ui.ListState
	pickerFound  pickerFound
	pendingToast *libraryToast
}

// draft reports whether the picker holds songs chosen but not yet added,
// which a press outside it or Esc should not lose.
func (d *libraryEditor) draft() bool {
	return d.command.kind == "pick" && len(d.pickerSel) > 0
}

// pickerFound keeps the songs the picker lists, for them to be worked out
// again only as the library or the words searched change, not each frame.
type pickerFound struct {
	made       bool
	from       [5]trackSpan
	downloads  int // a.dl.rev
	candidates []model.Track
	words      []string // of candidates, once searched
	asked      string
	shown      []model.Track
}

// trackSpan tells a snapshot of songs from another: they are replaced
// whole, never changed in place.
type trackSpan struct {
	first *model.Track
	n     int
}

func spanOf(tracks []model.Track) trackSpan { return trackSpan{firstTrack(tracks), len(tracks)} }

// pickerSongs returns the songs that can be added to pl, and those of them
// matching q, in lower case.
func (a *app) pickerSongs(d *libraryEditor, pl *model.Playlist, q string) (candidates, shown []model.Track) {
	f := &d.pickerFound
	from := [5]trackSpan{1: spanOf(a.catalog.tracks), 2: spanOf(a.lib.tracks), 3: spanOf(a.localLikes()), 4: spanOf(a.localRecent())}
	if pl != nil {
		from[0] = spanOf(pl.Tracks)
	}
	if !f.made || f.from != from || f.downloads != a.dl.rev {
		*f = pickerFound{made: true, from: from, downloads: a.dl.rev, candidates: a.pickerCandidates(pl)}
		f.shown = f.candidates
	}
	if q == f.asked {
		return f.candidates, f.shown
	}
	f.asked, f.shown = q, f.candidates
	if q != "" {
		if f.words == nil {
			f.words = make([]string, len(f.candidates))
			for i := range f.candidates {
				f.words[i] = trackWords(&f.candidates[i])
			}
		}
		f.shown = nil
		for i := range f.candidates {
			if strings.Contains(f.words[i], q) {
				f.shown = append(f.shown, f.candidates[i])
			}
		}
	}
	return f.candidates, f.shown
}

func (a *app) offerUndo(title string, undo func()) {
	a.library.edit.pendingToast = &libraryToast{
		title:  title,
		action: "撤销",
		do:     undo,
	}
	a.redraw()
}

func (a *app) createLocalPlaylist() {
	a.editLibrary(libraryCommand{kind: "create"})
}

func (a *app) editLibrary(c libraryCommand) {
	toast := a.library.edit.pendingToast
	a.library.edit = libraryEditor{open: true, command: c, pendingToast: toast}
}

func (a *app) openPlaylistPicker(id int64) {
	pl := a.localPlaylist(id)
	if id <= 0 || pl == nil {
		return
	}
	toast := a.library.edit.pendingToast
	a.library.edit = libraryEditor{
		open:         true,
		command:      libraryCommand{kind: "pick", id: id, name: pl.Name},
		pickerSel:    make(map[string]model.Track),
		pendingToast: toast,
	}
}

func (a *app) hasDuplicatePlaylistName(name string, excludeID int64) bool {
	return library.HasDuplicatePlaylistName(a.localPlaylists(), name, excludeID)
}

func (a *app) pickerCandidates(pl *model.Playlist) []model.Track {
	return library.PickerCandidates(pl,
		a.catalogTracks(""),
		a.lib.tracks,
		a.downloadTracks(),
		a.localLikes(),
		a.localRecent(),
	)
}

func (a *app) localListActions(id int64) []menuAction {
	pl := a.localPlaylist(id)
	if id <= 0 || pl == nil {
		return nil
	}
	name := pl.Name
	return []menuAction{
		{label: "重命名…", icon: iconRename, do: func() { a.editLibrary(libraryCommand{kind: "rename", id: id, name: name}) }},
		{label: "删除歌单…", icon: iconTrash, danger: true, do: func() { a.editLibrary(libraryCommand{kind: "delete", id: id, name: name}) }},
	}
}

func (a *app) localAddMenu(tracks []model.Track) [][]menuAction {
	tracks = a.onlineSongs(tracks)
	groups := [][]menuAction{{{label: "新建歌单…", icon: iconPlus, do: func() {
		a.editLibrary(libraryCommand{kind: "create", tracks: tracks})
	}}}}
	var lists []menuAction
	for _, pl := range a.localPlaylists() {
		id := pl.ID
		name := pl.Name
		count := 0
		seen := make(map[string]bool, len(pl.Tracks))
		for i := range pl.Tracks {
			library.MarkIdentity(seen, &pl.Tracks[i])
		}
		for i := range tracks {
			if library.IdentitySeen(seen, &tracks[i]) {
				count++
			}
		}
		if count > 0 {
			name += fmt.Sprintf(" · 已包含 %d 首", count)
		}
		locked := ""
		if count > 0 && count == len(tracks) {
			locked = "歌曲已在歌单中"
		}
		lists = append(lists, menuAction{label: name, locked: locked, icon: iconNote, pictured: true, cover: pl.Cover(), key: menuPlaylist(id),
			do: func() { a.changeLibrary(libraryCommand{kind: "add", id: id, tracks: tracks}) }})
	}
	if len(lists) > 0 {
		groups = append(groups, lists)
	}
	return groups
}

func (a *app) localPlaylistActions(t model.Track) []menuAction {
	pid := int64(0)
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	return a.playlistActions(&t, pid)
}

func (a *app) playlistActions(tr *model.Track, id int64) []menuAction {
	t := *tr
	tracks := []model.Track{t}
	actions := []menuAction{{label: "添加到歌单", icon: iconListPlus, sub: a.localAddMenu(tracks)}}
	if id > 0 {
		pl := a.localPlaylist(id)
		if pl != nil && slices.ContainsFunc(pl.Tracks, func(s model.Track) bool { return s.SameRecording(&t) }) {
			// Of a song listed more than once, only the copy asked about goes.
			var rows []int
			var listed []model.Track
			copies := 0
			for i := range pl.Tracks {
				if pl.Tracks[i].SameRecording(&t) {
					copies++
				}
			}
			unknown := a.actingRow == 0 && copies > 1
			if at := a.actingRow - 1; at >= 0 && at < len(pl.Tracks) && removeByRow(pl.Tracks, []int{at}) {
				rows, listed = []int{at}, slices.Clone(pl.Tracks)
			}
			actions = append(actions, menuAction{label: "从歌单中移除", icon: iconTrash, danger: true,
				do: func() {
					if unknown {
						a.say("library", "无法确定要移除哪一份，请在歌单里右键那一行")
						return
					}
					if rows != nil {
						a.changeLibrary(libraryCommand{kind: "remove", id: id, tracks: []model.Track{listed[rows[0]]},
							original: listed, rows: rows, gone: new([]library.RemovedRow)})
						return
					}
					original := slices.Clone(pl.Tracks)
					a.changeLibrary(libraryCommand{kind: "remove", id: id, tracks: tracks, original: original})
				}})
		}
	}
	return actions
}

func (a *app) libraryDialog(c *ui.Context) {
	d := &a.library.edit
	if snap := d.clearRecent; snap != nil {
		open := true
		a.dialog(c, "clear-recent", 0.35, &open, func(panel ui.Element) {
			ink := a.inkOn(false)
			a.dialogPane(panel, 26, false)
			panel.Width(400).TextColor(ink.text)
			dialogHeader(c, ink, "清空最近播放", fmt.Sprintf("将清空全部 %d 条记录，包括筛选外的歌曲。", len(snap)), func() { open = false })
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					open = false
				}
				if dangerButton(c.Key("clear"), "确认清空", iconTrash, false).Clicked() {
					open = false
					if !sameTrackSnapshot(a.localRecent(), snap) {
						a.say("history", "记录已变化，请重新确认")
						return
					}
					a.changeLibrary(libraryCommand{kind: "clear_recent", id: recentCollection, original: snap})
				}
			})
		})
		if !open {
			d.clearRecent = nil
		}
	}
	if t := d.pendingToast; t != nil {
		d.pendingToast = nil
		c.ToastAction(t.title, t.action, t.do)
	}
	shown := d.open
	built := a.dialogProgress(c, "local-playlist", 0.35, &shown, func(panel ui.Element, _ float32, _ bool) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		panel.TextColor(ink.text)
		if d.command.kind == "pick" {
			a.playlistPickerBody(c, panel, ink, d)
			return
		}
		panel.Width(400)
		title, body, action := "新建歌单", "", "创建"
		deleting := d.command.kind == "delete"
		if deleting {
			name := []rune(d.command.name)
			if len(name) > 64 {
				name = append(name[:63], '…')
			}
			title, body, action = "删除歌单", "确定删除歌单“"+string(name)+"”吗？本地音乐文件会保留。", "删除"
		} else if d.command.kind == "rename" {
			title, action = "重命名歌单", "保存"
		}
		dialogHeader(c, ink, title, body, func() { d.open = false })
		submit := func() {
			if !d.open {
				return
			}
			cmd := d.command
			cmd.name = strings.TrimSpace(cmd.name)
			if !deleting && cmd.name == "" {
				return
			}
			d.open = false
			a.changeLibrary(cmd)
		}
		if !deleting {
			ui.Column(c).Padding(0, 28).Gap(8).Children(func() {
				in := a.editor(ui.TextInput(c.Key("name"), &d.command.name)).Label("歌单名称").Placeholder("歌单名称").FontSize(14).AutoFocus()
				if in.Submitted() {
					submit()
				}
				excludeID := int64(0)
				if d.command.kind == "rename" {
					excludeID = d.command.id
				}
				if a.hasDuplicatePlaylistName(d.command.name, excludeID) {
					ui.Text(c, "已存在同名歌单，建议换个名称以便区分").FontSize(12).TextColor(a.pal.accent)
				}
			})
		}
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
				d.open = false
			}
			if deleting {
				if dangerButton(c.Key("ok"), action, iconTrash, !d.open).Clicked() {
					submit()
				}
			} else if primaryButton(c.Key("ok"), action, nil, a.pal, !d.open || strings.TrimSpace(d.command.name) == "").Clicked() {
				submit()
			}
		})
	})
	// Dismissed from outside: songs chosen stay, for 取消 or ✕ to drop.
	if !shown && !d.draft() {
		d.open = false
	}
	if !built {
		d.pickerFound = pickerFound{}
	}
}

func (a *app) playlistPickerBody(c *ui.Context, panel ui.Element, ink paneInk, d *libraryEditor) {
	p := a.pal
	panel.Width(520)
	pl := a.localPlaylist(d.command.id)
	sub := fmt.Sprintf("从现有曲库勾选歌曲加入“%s”", d.command.name)
	dialogHeader(c, ink, "添加歌曲", sub, func() { d.open = false })

	q := strings.ToLower(strings.TrimSpace(d.pickerQuery))
	candidates, shown := a.pickerSongs(d, pl, q)

	ui.Column(c).Shrink(1).MinHeight(0).Padding(0, 28).Gap(10).Children(func() {
		if len(candidates) > 0 {
			field := ui.Row(c.Key("picker-search")).Height(34).PaddingX(12).Gap(8).Radius(17).AlignItems(ui.Center).
				Background(ink.hover).Border(1, ink.line)
			field.Children(func() {
				ui.Icon(c, iconSearch).Size(13, 13).TextColor(ink.muted)
				a.editor(ui.TextInputBase(c.Key("picker-query"), &d.pickerQuery)).Grow(1).MinWidth(0).
					Placeholder("搜索歌名、歌手或专辑").FontSize(13).Label("搜索曲库歌曲").AutoFocus()
				if d.pickerQuery != "" && iconButton(c.Key("picker-clear"), iconX, 11, ink.muted, "清除搜索").Size(20, 20).Clicked() {
					d.pickerQuery = ""
				}
			})
		}
		if len(candidates) == 0 {
			ui.Column(c).Height(180).Center().Gap(12).Children(func() {
				ui.Text(c, "曲库里暂时没有可添加的新歌曲").FontSize(13.5).TextColor(ink.muted)
				if settingButton(c.Key("picker-folder"), ink, "添加文件夹", iconFolder, false, false).Clicked() {
					d.open = false
					a.pickLibraryFolder()
				}
			})
		} else if len(shown) == 0 {
			ui.Column(c).Height(180).Center().Children(func() {
				ui.Text(c, "没有匹配的歌曲").FontSize(13.5).TextColor(ink.muted)
			})
		} else {
			ui.List(c.Key("picker-list"), &d.pickerScroll, len(shown), func(i int) {
				tr := shown[i]
				key := historyKey(&tr)
				_, chosen := d.pickerSel[key]
				row := actionBase(c.Key(key)).Height(48).PaddingX(10).Gap(10).Radius(14).AlignItems(ui.Center).Label(tr.Name)
				bg := ui.Transparent
				if chosen {
					bg = p.accent.Alpha(0.12)
				} else if row.Hovered() {
					bg = ink.hover
				}
				row.Background(row.AnimateColor("bg", bg, motionHover))
				row.Children(func() {
					a.batchCheck(c, chosen)
					a.trackCover(c, &tr, 96, 34, 8).Shrink(0)
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
						meta := tr.ArtistNames()
						if tr.Album.Name != "" {
							if meta != "" {
								meta += " · "
							}
							meta += tr.Album.Name
						}
						ui.Text(c, meta).FontSize(11.5).TextColor(ink.muted).SingleLine()
					})
				})
				if row.Clicked() {
					if d.pickerSel == nil {
						d.pickerSel = make(map[string]model.Track)
					}
					if chosen {
						delete(d.pickerSel, key)
					} else {
						d.pickerSel[key] = tr
						if !slices.Contains(d.pickerOrder, key) {
							d.pickerOrder = append(d.pickerOrder, key)
						}
					}
				}
			}).Height(296).Shrink(1).MinHeight(0)
		}
	})

	count := len(d.pickerSel)
	okLabel := "添加"
	if count > 0 {
		okLabel = fmt.Sprintf("添加 (%d)", count)
	}
	dialogFooter(c, func() {
		if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
			d.open = false
		}
		if primaryButton(c.Key("ok"), okLabel, iconPlus, p, !d.open || count == 0).Clicked() {
			selected := make([]model.Track, 0, count)
			for _, k := range d.pickerOrder {
				if tr, ok := d.pickerSel[k]; ok {
					selected = append(selected, tr)
				}
			}
			pid := d.command.id
			d.open = false
			if len(selected) > 0 {
				if !a.tryChangeLibrary(libraryCommand{kind: "add", id: pid, tracks: selected}) {
					// It says why; the songs chosen stay, to try again.
					d.open = true
					return
				}
				a.say("library", fmt.Sprintf("已添加 %d 首歌曲到歌单", len(selected)))
			}
		}
	})
}
