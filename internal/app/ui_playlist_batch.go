package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// downloadAll queues every song of tracks the listener may play and does
// not have yet, in their order.
func (a *app) downloadAll(tracks []model.Track) {
	a.loadDownloads(false)
	queued, skipped, have := 0, 0, 0
	for _, tr := range tracks {
		if tr.LocalPath != "" || a.downloaded(tr.ID) {
			skipped++
			have++
			continue
		}
		if tr.ProgramID != 0 || !tr.Playable() || a.downloadPending(tr.ID) || a.offline[offlineKey(tr)] != nil || !canDownloadTrack(tr) {
			skipped++
			continue
		}
		if tr.SourceID != "" || len(tr.Candidates) > 0 {
			a.downloadIndependent(tr)
		} else {
			a.dl.queue.add(tr)
		}
		queued++
	}
	switch {
	case queued == 0 && have > 0 && have == len(tracks):
		a.toast = "这些歌都已经下载过了"
	case queued == 0:
		a.toast = "没有可下载的歌曲"
	case skipped > 0:
		a.toast = fmt.Sprintf("已加入 %d 首下载，跳过 %d 首", queued, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首下载", queued)
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// downloadPending reports whether the song is being saved or waits in the
// download queue.
func (a *app) downloadPending(id int64) bool {
	return a.dl.queue.pending(songKey{}.key(model.Track{ID: id}))
}

// Use idempotent collection operations for a batch, never individual toggles.
func (a *app) likeAll(tracks []model.Track) {
	a.changeLibrary(libraryCommand{kind: "add", id: likedCollection, tracks: tracks})
}

func (a *app) unlikeAll(tracks []model.Track) {
	a.changeLibrary(libraryCommand{kind: "remove", id: likedCollection, tracks: tracks})
}

// addAllToQueue puts every playable song of tracks at the end of the play
// queue, skipping the songs already there.
func (a *app) addAllToQueue(tracks []model.Track) {
	var add []model.Track
	skipped := 0
	for _, tr := range tracks {
		if tr.Playable() && tr.ProgramID == 0 {
			add = append(add, tr)
		} else {
			skipped++
		}
	}
	added := a.pl.AddToQueue(add)
	if added > 0 {
		a.markCloudExtraDirty("queue")
	}
	switch {
	case added == 0:
		a.toast = "这些歌曲已经在播放队列里"
	case skipped > 0:
		a.toast = fmt.Sprintf("已加入 %d 首到播放队列，跳过 %d 首", added, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首到播放队列", added)
	}
	a.redraw()
}

type batchSelection struct {
	on        bool
	playlist  int64
	songs     bool  // the songs a page other than a playlist lists
	at        route // that page
	downloads bool
	order     bool // to change the playlist's order (ui_order_mode.go)
	selected  map[int64]bool
	// anchor is the song last clicked without Shift: a Shift-click chooses
	// the songs from it to the one clicked, as in Explorer.
	anchor        int64
	confirmRemove bool
	removing      []model.Track
}

// startBatch enters selection in the playlist itself: no dialog, just the
// songs, a check box each, and the actions that wait until songs are chosen.
func (a *app) startBatch(pl *model.Playlist) {
	a.batch = batchSelection{on: true, playlist: pl.ID, selected: map[int64]bool{}}
	a.redraw()
}

func (a *app) startDownloadBatch() {
	a.batch = batchSelection{on: true, downloads: true, selected: map[int64]bool{}}
	a.redraw()
}

func (a *app) cancelBatch() {
	if !a.batch.on {
		return
	}
	a.batch = batchSelection{}
	a.redraw()
}

func (a *app) batchActive(plID int64) bool {
	return a.batch.on && !a.batch.downloads && a.route.page == pagePlaylist && a.route.id == plID && a.batch.playlist == plID
}

func (a *app) downloadBatchActive() bool {
	return a.batch.on && a.batch.downloads && a.route.page == pageDownloads
}

func (a *app) rowsBatchActive() bool {
	if !a.batch.on {
		return false
	}
	if a.batch.songs {
		return a.route == a.batch.at
	}
	if a.batch.downloads {
		return a.route.page == pageDownloads
	}
	return a.batchActive(a.route.id)
}

// startSongsBatch chooses among the songs the page lists, as a playlist's
// batch does: an album's, an artist's, the daily songs, those found, those
// played lately.
func (a *app) startSongsBatch() {
	a.batch = batchSelection{on: true, songs: true, at: a.route, selected: map[int64]bool{}}
	a.redraw()
}

// songsBatchActive reports whether the page's songs are being chosen.
func (a *app) songsBatchActive() bool {
	return a.batch.on && a.batch.songs && a.route == a.batch.at
}

// batchEntry is the button that starts choosing among the page's songs.
func (a *app) batchEntry(c *ui.Context) {
	if a.rowsBatchActive() {
		return
	}
	p := a.pal
	if pillButton(c.Key("batch-start"), iconCheck, "批量操作", p.hover.Over(p.bg), p.text).Clicked() {
		switch a.route.page {
		case pageDownloads:
			a.startDownloadBatch()
		case pagePlaylist:
			if pl := a.localPlaylist(a.route.id); pl != nil {
				a.startBatch(pl)
			}
		default:
			a.startSongsBatch()
		}
	}
}

// chosenOf returns those of tracks chosen.
func (a *app) chosenOf(tracks []model.Track) []model.Track {
	var out []model.Track
	for _, tr := range tracks {
		if a.batch.selected[tr.ID] {
			out = append(out, tr)
		}
	}
	return out
}

func (a *app) toggleBatch(id int64) {
	if !a.batch.on {
		return
	}
	if a.batch.selected[id] {
		delete(a.batch.selected, id)
	} else {
		a.batch.selected[id] = true
	}
	a.batch.anchor = id
	a.redraw()
}

// clickBatch is a click on the at-th of tracks while they are chosen: with
// Shift, every song from the anchor to it takes the anchor's state, chosen
// or not; otherwise the song alone turns, and becomes the anchor.
func (a *app) clickBatch(tracks []model.Track, at int, mods ui.Modifiers) {
	if !a.batch.on || at < 0 || at >= len(tracks) {
		return
	}
	from := -1
	if mods&ui.Shift != 0 && a.batch.anchor != 0 {
		for i := range tracks {
			if tracks[i].ID == a.batch.anchor {
				from = i
				break
			}
		}
	}
	if from < 0 {
		a.toggleBatch(tracks[at].ID)
		return
	}
	lo, hi := min(from, at), max(from, at)
	choose := a.batch.selected[a.batch.anchor]
	for i := lo; i <= hi; i++ {
		if choose {
			a.batch.selected[tracks[i].ID] = true
		} else {
			delete(a.batch.selected, tracks[i].ID)
		}
	}
	a.redraw()
}

func (a *app) batchCount(pl *model.Playlist) int {
	n := 0
	for _, tr := range pl.Tracks {
		if a.batch.selected[tr.ID] {
			n++
		}
	}
	return n
}

func (a *app) batchAll(pl *model.Playlist) bool {
	return len(pl.Tracks) > 0 && a.batchCount(pl) == len(pl.Tracks)
}

func (a *app) downloadBatchCount() int {
	n := 0
	for _, it := range a.dl.items {
		if a.batch.selected[it.Track.ID] {
			n++
		}
	}
	return n
}

func (a *app) downloadBatchAll() bool {
	return len(a.dl.items) > 0 && a.downloadBatchCount() == len(a.dl.items)
}

func (a *app) downloadBatchSelectAll() {
	if a.downloadBatchAll() {
		a.batch.selected = map[int64]bool{}
	} else {
		a.batch.selected = make(map[int64]bool, len(a.dl.items))
		for _, it := range a.dl.items {
			a.batch.selected[it.Track.ID] = true
		}
	}
	a.redraw()
}

func (a *app) downloadBatchItems() []download.Item {
	var out []download.Item
	for _, it := range a.dl.items {
		if a.batch.selected[it.Track.ID] {
			out = append(out, it)
		}
	}
	return out
}

// batchCheck is the mark of a song chosen in the playlist.
func (a *app) batchCheck(c *ui.Context, selected bool) {
	pal := a.pal
	// Round, as every check of the app is.
	box := ui.Box(c).Size(18, 18).Radius(999).Shrink(0).Center().Border(1.5, pal.faint)
	if selected {
		box.Background(pal.accent).Border(1.5, pal.accent).Children(func() {
			ui.Icon(c, iconCheck).Size(12, 12).TextColor(pal.onAccent)
		})
	}
}

// batchBar is the row over the player bar while a playlist is being chosen:
// how many are chosen, Select All, the three actions, and Cancel.
func (a *app) batchBar(c *ui.Context, foreground float32) {
	if !a.batch.on {
		return
	}
	if a.batch.downloads {
		if a.route.page == pageDownloads {
			a.downloadBatchBar(c, foreground)
		}
		return
	}
	if a.songsBatchActive() {
		a.songsBar(c, a.shownTracks, false, foreground)
		return
	}
	if a.route.page != pagePlaylist {
		return
	}
	pl := a.localPlaylist(a.route.id)
	if pl == nil {
		return
	}
	if a.batch.order {
		a.orderBar(c, pl, foreground)
		return
	}
	a.songsBar(c, pl.Tracks, pl.ID == likedCollection, foreground)
}

// songsBar is the row over the player bar while songs of tracks are being
// chosen: how many are chosen, Select All, what to do with them, and
// Cancel. Those of the liked songs are unliked, the others liked.
func (a *app) songsBar(c *ui.Context, tracks []model.Track, liked bool, foreground float32) {
	pal := a.pal
	chosenN := len(a.chosenOf(tracks))
	all := len(tracks) > 0 && chosenN == len(tracks)
	pid := a.route.id
	canRemove := a.batchActive(pid) && pid > 0 && a.localPlaylist(pid) != nil
	w, _ := c.Size()
	page := w - a.sideWidth(w)
	compact, narrow := page < 960, page < 740
	bar := a.floatBar(c.Key("batch-bar")).Opacity(foreground)
	if narrow {
		bar.Gap(4)
	}
	bar.Children(func() {
		ui.Icon(c, iconCheck).Size(15, 15).TextColor(pal.accent)
		ui.Textf(c, "已选 %d 首", chosenN).FontSize(12.5).FontWeight(600).TextColor(pal.text).SingleLine()
		pill := func(key string, icon *ui.SVG, label string, bg, fg ui.Color, compact bool) ui.Element {
			if compact {
				return pillIcon(c.Key(key), icon, label, bg, fg)
			}
			return pillButton(c.Key(key), icon, label, bg, fg)
		}
		label := "全选"
		if all {
			label = "取消全选"
		}
		if pillButton(c.Key("batch-all"), nil, label, pal.hover.Over(pal.bg), pal.text).Clicked() {
			if all {
				a.batch.selected = map[int64]bool{}
			} else {
				a.batch.selected = make(map[int64]bool, len(tracks))
				for _, tr := range tracks {
					a.batch.selected[tr.ID] = true
				}
			}
		}
		ui.Spacer(c)
		download := pill("batch-download", iconDownload, "下载", pal.accent, pal.onAccent, narrow)
		// 喜欢, as the heart says everywhere else: 收藏 is for playlists
		// and albums.
		likeLabel, likeIcon := "喜欢", iconHeart
		if liked {
			likeLabel, likeIcon = "取消喜欢", iconHeartFill
		}
		like := pill("batch-like", likeIcon, likeLabel, pal.hover.Over(pal.bg), pal.text, narrow)
		next := pill("batch-next", iconNext, "下一首播放", pal.hover.Over(pal.bg), pal.text, compact)
		queue := pill("batch-queue", iconQueue, "加入队列", pal.hover.Over(pal.bg), pal.text, compact)
		toList := pill("batch-playlist", iconPlus, "加入歌单", pal.hover.Over(pal.bg), pal.text, compact)
		buttons := []ui.Element{download, like, next, queue, toList}
		var remove ui.Element
		if canRemove {
			remove = pillButton(c.Key("batch-playlist-remove"), iconTrash, "移除", pal.hover.Over(pal.bg), dangerColor)
			buttons = append(buttons, remove)
		}
		if chosenN == 0 {
			for _, b := range buttons {
				b.Disabled(true).Opacity(0.5)
			}
		}
		take := func() []model.Track {
			chosen := a.chosenOf(tracks)
			a.batch = batchSelection{}
			return chosen
		}
		switch {
		case download.Clicked():
			// The choice stays until the dialog says which of the songs
			// are downloaded already and the listener confirms (#86).
			a.confirmBatchDownload(a.chosenOf(tracks))
		case like.Clicked():
			if liked {
				a.unlikeAll(take())
			} else {
				a.likeAll(take())
			}
		case next.Clicked():
			a.playNext(take())
		case queue.Clicked():
			a.addAllToQueue(take())
		case toList.Clicked():
			// The choice stays until a playlist is picked: the menu may
			// be closed without one.
			a.addAllMenu(toList, false, a.chosenOf(tracks))
		case canRemove && remove.Clicked():
			a.growFrom("playlist-delete", remove, 999)
			a.batch.removing = a.chosenOf(tracks)
			a.batch.confirmRemove = true
		}
		if pillButton(c.Key("batch-cancel"), nil, "取消", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.cancelBatch()
		}
	})
}

// floatBar is a bar floating over the player bar, as wide as it and of its
// glass, its corners as round: the batch actions' while songs are chosen.
func (a *app) floatBar(c *ui.Context) ui.Element {
	const h = 52
	bar := ui.Row(c).Absolute().Left(glassBarSide).Right(glassBarSide).Bottom(playerBarHeight + 10).
		Height(h).Gap(8).AlignItems(ui.Center)
	if !a.settings.playerGlass() {
		a.pane(bar, h/2, false)
		return bar.PaddingX(14)
	}
	// The player bar's own glass, shadow and insets: its edges, its first
	// and its last control line up with the bar's under it.
	p := a.pal
	return bar.Padding(0, 20, 0, glassBarInset+6).Radius(h/2).Shadow(0, 6, 24, -6, ui.RGBA(0, 0, 0, 0.3)).
		Material(a.barMaterial(p.dark))
}

// downloadBatchBar is the row over the player bar while downloaded songs
// are chosen for deletion.
func (a *app) downloadBatchBar(c *ui.Context, foreground float32) {
	pal := a.pal
	count := a.downloadBatchCount()
	bar := a.floatBar(c.Key("batch-bar")).Opacity(foreground)
	bar.Children(func() {
		ui.Icon(c, iconCheck).Size(15, 15).TextColor(pal.accent)
		ui.Textf(c, "已选 %d 首", count).FontSize(12.5).FontWeight(600).TextColor(pal.text)
		label := "全选"
		if a.downloadBatchAll() {
			label = "取消全选"
		}
		if pillButton(c.Key("batch-all"), nil, label, pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.downloadBatchSelectAll()
		}
		ui.Spacer(c)
		remove := pillButton(c.Key("download-batch-delete"), iconTrash, "删除选中", dangerColor, white)
		if count == 0 {
			remove.Disabled(true).Opacity(0.5)
		}
		if remove.Clicked() {
			a.confirmDeleteSelectedDownloads()
		}
		if pillButton(c.Key("batch-cancel"), nil, "取消", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.cancelBatch()
		}
	})
}

// Capture the selection when asking so a refreshed list cannot change the removal.
func (a *app) removeBatchDialog(c *ui.Context) {
	b := &a.batch
	a.dialog(c, "playlist-delete", 0.35, &b.confirmRemove, func(panel ui.Element) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		panel.Width(400).TextColor(ink.text)
		dialogHeader(c, ink, "从歌单中移除", fmt.Sprintf("确定移除选中的 %d 首歌曲吗？本地音乐文件会保留。", len(b.removing)), func() { b.confirmRemove = false })
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
				b.confirmRemove = false
			}
			if dangerButton(c.Key("ok"), "确认移除", iconTrash, !b.confirmRemove).Clicked() && b.confirmRemove && b.playlist > 0 && a.batchActive(b.playlist) {
				a.changeLibrary(libraryCommand{kind: "remove", id: b.playlist, tracks: b.removing})
				a.cancelBatch()
			}
		})
	})
}
