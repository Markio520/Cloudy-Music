package app

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

type libraryEditor struct {
	open    bool
	command libraryCommand
}

func (a *app) createLocalPlaylist() {
	a.editLibrary(libraryCommand{kind: "create"})
}

func (a *app) editLibrary(c libraryCommand) {
	a.library.edit = libraryEditor{open: true, command: c}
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
	groups := [][]menuAction{{{label: "新建歌单…", icon: iconPlus, do: func() {
		a.editLibrary(libraryCommand{kind: "create", tracks: tracks})
	}}}}
	var lists []menuAction
	for _, pl := range a.localPlaylists() {
		id := pl.ID
		lists = append(lists, menuAction{label: pl.Name, icon: iconNote, pictured: true, cover: pl.Cover(), key: menuPlaylist(id),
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
			actions = append(actions, menuAction{label: "从歌单中移除", icon: iconTrash, danger: true,
				do: func() { a.changeLibrary(libraryCommand{kind: "remove", id: id, tracks: tracks}) }})
		}
	}
	return actions
}

func (a *app) libraryDialog(c *ui.Context) {
	d := &a.library.edit
	a.dialog(c, "local-playlist", 0.35, &d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		panel.Width(400).TextColor(ink.text)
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
			ui.Column(c).Padding(0, 28).Children(func() {
				in := a.editor(ui.TextInput(c.Key("name"), &d.command.name)).Label("歌单名称").Placeholder("歌单名称").FontSize(14).AutoFocus()
				if in.Submitted() {
					submit()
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
}
