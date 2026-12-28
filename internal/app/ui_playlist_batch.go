package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// downloadAll queues every song of tracks the listener may play and does
// not have yet, in their order.
func (a *app) downloadAll(tracks []model.Track) {
	a.loadDownloads(false)
	queued, have := 0, 0
	var offline, legacy []model.Track
	for _, tr := range tracks {
		if tr.LocalPath != "" || a.hasDownload(tr, true) {
			have++
			continue
		}
		if tr.ProgramID != 0 || !tr.Playable() || a.offline[offlineKey(tr)] != nil || !canDownloadTrack(tr) {
			continue
		}
		if tr.SourceID != "" || len(tr.Candidates) > 0 {
			if !a.downloadPending(tr) {
				offline = append(offline, tr)
			}
		} else {
			legacy = append(legacy, tr)
		}
	}
	failed := false
	if len(legacy) > 0 {
		q := &a.dl.queue
		// Restore merges in one pass and rebuilds Failed without mutating
		// the old slice, so a failed save can put retries back unchanged.
		waiting, failures := q.Waiting, q.Failed
		q.restore(legacy, failures)
		queued = len(q.Waiting) - len(waiting)
		if queued > 0 {
			if err := a.saveDownloadQueue(); err != nil {
				clear(q.Waiting[len(waiting):])
				q.Waiting, q.Failed = waiting, failures
				a.say("download", "下载队列保存失败，请检查配置目录")
				queued, failed = 0, true
			} else {
				a.pumpDownload()
				if q.Running == nil {
					// pumpDownload moved the jobs to Failed (folder unavailable).
					a.saveDownloadQueue()
					queued, failed = 0, true
				}
			}
		}
	}
	if len(offline) > 0 {
		queued += a.enqueueOffline(offline)
	}
	skipped := len(tracks) - queued
	switch {
	case queued == 0 && (failed || len(offline) > 0):
		// Keep the specific reason from the failed queue operation.
	case queued == 0 && have > 0 && have == len(tracks):
		a.toast = "这些歌都已经下载过了"
	case queued == 0:
		a.toast = "没有可下载的歌曲"
	case skipped > 0:
		a.toast = fmt.Sprintf("已加入 %d 首下载，跳过 %d 首", queued, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首下载", queued)
	}
	a.redraw()
}

// downloadPending reports whether the song is being saved or waits in the
// download queue.
func (a *app) downloadPending(tr model.Track) bool {
	if tr.SourceID != "" || len(tr.Candidates) > 0 {
		return a.offline[offlineKey(tr)] != nil
	}
	return a.dl.queue.pending(songKey{}.key(tr))
}

// Use idempotent collection operations for a batch, never individual toggles.
func (a *app) likeAll(tracks []model.Track) bool {
	return a.tryChangeLibrary(libraryCommand{kind: "add", id: likedCollection, tracks: tracks})
}

func (a *app) unlikeAll(tracks []model.Track) bool {
	return a.tryChangeLibrary(libraryCommand{kind: "remove", id: likedCollection, tracks: tracks})
}

// addAllToQueue puts every playable song of tracks at the end of the play
// queue, skipping the songs already there.
func queueEligible(tracks []model.Track) ([]model.Track, int) {
	var add []model.Track
	skipped := 0
	for _, tr := range tracks {
		if tr.Playable() && tr.ProgramID == 0 {
			add = append(add, tr)
		} else {
			skipped++
		}
	}
	return add, skipped
}
func (a *app) addAllToQueue(tracks []model.Track) {
	add, skipped := queueEligible(tracks)
	added := a.pl.AddToQueue(add)
	if added > 0 {
		a.markCloudExtraDirty("queue")
	}
	switch {
	case len(add) == 0:
		a.toast = "所选歌曲暂时不可播"
	case skipped > 0 || added < len(add):
		a.toast = fmt.Sprintf("已加入 %d 首，已在队列 %d 首，不可播 %d 首", added, len(add)-added, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首到播放队列", added)
	}
	a.redraw()
}

type batchSelection struct {
	on         bool
	playlist   int64
	songs      bool  // the songs a page other than a playlist lists
	at         route // that page
	downloads  bool
	order      bool // to change the playlist's order (ui_order_mode.go)
	selected   map[trackKey]bool
	scopeFirst *model.Track
	scopeCount int
	// anchor is the song last clicked without Shift: a Shift-click chooses
	// the songs from it to the one clicked, as in Explorer.
	anchor        trackKey
	anchorRow     int // where the anchor was among the songs shown
	confirmRemove bool
	removing      []model.Track
	removeRows    []int         // those of removing by row, of removeFrom; nil to remove by song
	removeFrom    []model.Track // the playlist as the removal was asked
	// copies says which rows are chosen of a song the playlist lists more
	// than once; a chosen song not in it has every copy chosen. copiesOf is
	// the list those rows are of.
	copies   map[trackKey]map[int]bool
	copiesOf []model.Track
	places   rowPlaces
	rev      int // counts the changes to selected
	sum      batchSum
}

// batchSum is what the bar says of the songs chosen, worked out as they or
// the list change rather than by copying them each frame.
type batchSum struct {
	of                       trackSpan
	rev, selected            int
	downloads, offline, jobs int  // what canDownload was worked out against
	n                        int  // of the list's songs, those chosen
	canDownload              bool // whether one of them can be
}

// batchSumOf is the batchSum of the songs chosen of tracks.
func (a *app) batchSumOf(tracks []model.Track) batchSum {
	b := &a.batch
	want := batchSum{of: spanOf(tracks), rev: b.rev, selected: len(b.selected),
		downloads: a.dl.rev, offline: len(a.offline), jobs: a.dl.queue.count()}
	have := b.sum
	have.n, have.canDownload = 0, false
	if want.of.n > 0 && have == want {
		return b.sum
	}
	if len(b.selected) > 0 {
		for i := range tracks {
			tr := &tracks[i]
			if !a.chosenAt(tr, i) {
				continue
			}
			want.n++
			want.canDownload = want.canDownload || tr.LocalPath == "" && tr.ProgramID == 0 && tr.Playable() && canDownloadTrack(*tr) &&
				a.offline[offlineKey(*tr)] == nil && !a.downloadPending(*tr) && !a.hasDownload(*tr, false)
		}
	}
	b.sum = want
	return want
}

// startBatch enters selection in the playlist itself: no dialog, just the
// songs, a check box each, and the actions that wait until songs are chosen.
func (a *app) startBatch(pl *model.Playlist) {
	a.batch = batchSelection{on: true, playlist: pl.ID, selected: map[trackKey]bool{}}
	a.redraw()
}

func (a *app) startDownloadBatch() {
	a.batch = batchSelection{on: true, downloads: true, selected: map[trackKey]bool{}}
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
	a.batch = batchSelection{on: true, songs: true, at: a.route, selected: map[trackKey]bool{}}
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
	if pillButton(c.Key("batch-start"), iconCheck, "批量操作", a.chip(), p.text).Clicked() {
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
	for i := range tracks {
		if a.chosenRow(tracks, i) {
			out = append(out, tracks[i])
		}
	}
	return out
}

// rowList is the playlist whose rows are chosen one by one: the listener's
// own, outside the order mode, which moves songs with their copies.
func (a *app) rowList() *model.Playlist {
	id := a.route.id
	if a.batch.order || id <= 0 || !a.batchActive(id) {
		return nil
	}
	return a.localPlaylist(id)
}

// rowPlaces keeps what listRows and copyRows worked out, for a list and the
// songs of it that show: both are new slices when they change.
type rowPlaces struct {
	list, shown trackSpan
	rows        []int
	of          trackSpan
	copies      map[trackKey][]int
}

// listRows says which row of pl each of tracks, its songs as they show, is;
// nil if that cannot be told. Filtering and sorting run again over copies
// that carry their rows where neither looks.
func (a *app) listRows(pl *model.Playlist, tracks []model.Track) []int {
	c := &a.batch.places
	if list, shown := spanOf(pl.Tracks), spanOf(tracks); c.list != list || c.shown != shown {
		c.list, c.shown, c.rows = list, shown, a.findRows(pl, tracks)
	}
	return c.rows
}

func (a *app) findRows(pl *model.Playlist, tracks []model.Track) []int {
	if len(tracks) == 0 || len(pl.Tracks) == 0 {
		return nil
	}
	rows := make([]int, 0, len(tracks))
	if &tracks[0] == &pl.Tracks[0] {
		for i := range tracks {
			rows = append(rows, i)
		}
		return rows
	}
	v := &a.plView
	q := strings.ToLower(strings.TrimSpace(v.query))
	var shown []model.Track
	for i, tr := range pl.Tracks {
		if q == "" || strings.Contains(trackWords(&tr), q) {
			tr.CustomLyrics = strconv.Itoa(i)
			shown = append(shown, tr)
		}
	}
	a.sortShown(shown)
	var groups []albumGroup
	switch v.sort {
	case sortAlbum:
		groups = albumGroups(shown)
	case sortArtist:
		groups = artistGroups(shown)
	}
	if v.album != "" {
		if k := slices.IndexFunc(groups, func(g albumGroup) bool { return g.key == v.album }); k >= 0 {
			shown = shown[groups[k].start : groups[k].start+groups[k].n]
		}
	}
	if len(shown) != len(tracks) {
		return nil
	}
	for i := range shown {
		row, err := strconv.Atoi(shown[i].CustomLyrics)
		if err != nil || keyOfTrack(&tracks[i]) != keyOfTrack(&pl.Tracks[row]) {
			return nil
		}
		rows = append(rows, row)
	}
	return rows
}

// copyRows are the rows of pl holding the song of key.
func (a *app) copyRows(pl *model.Playlist, key trackKey) []int {
	c := &a.batch.places
	if of := spanOf(pl.Tracks); c.of != of {
		c.of, c.copies = of, make(map[trackKey][]int, len(pl.Tracks))
		for i := range pl.Tracks {
			k := keyOfTrack(&pl.Tracks[i])
			c.copies[k] = append(c.copies[k], i)
		}
	}
	return c.copies[key]
}

// keepCopies drops the choice of single copies if the rows it names are no
// longer what they were, so another copy is never taken for one chosen.
func (a *app) keepCopies() {
	b := &a.batch
	pl := a.rowList()
	if len(b.copies) == 0 || pl == nil || len(pl.Tracks) == len(b.copiesOf) && len(pl.Tracks) > 0 && &pl.Tracks[0] == &b.copiesOf[0] {
		return
	}
	if library.SameRows(pl.Tracks, b.copiesOf) {
		b.copiesOf = pl.Tracks
		return
	}
	for key := range b.copies {
		delete(b.selected, key)
	}
	b.copies, b.copiesOf, b.anchor = nil, nil, trackKey{}
	b.rev++
	a.say("selection", "歌单已更新，请重新选择重复的歌曲")
}

// excludeHidden drops the choice of what tracks, the songs shown, no longer
// have, of single copies too, and reports whether anything was dropped. What
// is dropped does not come back as the list shows it again.
func (a *app) excludeHidden(tracks []model.Track) bool {
	b := &a.batch
	a.keepCopies()
	visible := make(map[trackKey]bool, len(b.selected))
	for i := range tracks {
		if key := keyOfTrack(&tracks[i]); b.selected[key] {
			visible[key] = true
		}
	}
	dropped := len(visible) != len(b.selected)
	b.selected = visible
	for key := range b.copies {
		if !visible[key] {
			delete(b.copies, key)
		}
	}
	if pl := a.rowList(); pl != nil && len(visible) > 0 {
		if rows := a.listRows(pl, tracks); len(rows) > 0 {
			shown := make(map[int]bool, len(rows))
			for _, row := range rows {
				shown[row] = true
			}
			for key := range visible {
				all := a.copyRows(pl, key)
				if len(all) < 2 {
					continue
				}
				set, single := b.copies[key]
				kept := map[int]bool{}
				for _, row := range all {
					if shown[row] && (!single || set[row]) {
						kept[row] = true
					}
				}
				had := len(all)
				if single {
					had = len(set)
				}
				if len(kept) == had {
					continue
				}
				dropped = true
				if b.copies == nil {
					b.copies = map[trackKey]map[int]bool{}
				}
				b.copies[key], b.copiesOf = kept, pl.Tracks
				if len(kept) == 0 {
					delete(b.copies, key)
					delete(b.selected, key)
				}
			}
		}
	}
	if dropped {
		b.rev++
		b.anchor = trackKey{}
	}
	return dropped
}

// chosenAt reports whether tr, the at-th song shown, is chosen.
func (a *app) chosenAt(tr *model.Track, at int) bool {
	key := keyOfTrack(tr)
	if !a.batch.selected[key] {
		return false
	}
	a.keepCopies()
	chosen, single := a.batch.copies[key]
	if !single {
		return a.batch.selected[key]
	}
	pl := a.rowList()
	if pl == nil {
		return true
	}
	rows := a.listRows(pl, a.shownTracks)
	return at >= 0 && at < len(rows) && chosen[rows[at]]
}

// chosenRow is chosenAt for the i-th of tracks, which are those shown or the
// playlist itself.
func (a *app) chosenRow(tracks []model.Track, i int) bool {
	key := keyOfTrack(&tracks[i])
	if !a.batch.selected[key] {
		return false
	}
	a.keepCopies()
	chosen, single := a.batch.copies[key]
	if !single {
		return a.batch.selected[key]
	}
	pl := a.rowList()
	if pl == nil {
		return true
	}
	rows := a.listRows(pl, tracks)
	return i < len(rows) && chosen[rows[i]]
}

// chooseRow chooses the at-th of tracks or lets it go: its own row alone if
// the playlist lists the song more than once.
func (a *app) chooseRow(tracks []model.Track, at int, choose bool) {
	b := &a.batch
	key := keyOfTrack(&tracks[at])
	if pl := a.rowList(); pl != nil {
		a.keepCopies()
		all := a.copyRows(pl, key)
		var rows []int
		if len(all) > 1 {
			rows = a.listRows(pl, tracks)
		}
		if at < len(rows) {
			set, single := b.copies[key]
			if !single || !b.selected[key] {
				set = map[int]bool{}
				if b.selected[key] {
					for _, row := range all {
						set[row] = true
					}
				}
			}
			if choose {
				set[rows[at]] = true
			} else {
				delete(set, rows[at])
			}
			if b.copies == nil {
				b.copies = map[trackKey]map[int]bool{}
			}
			b.copies[key], b.copiesOf = set, pl.Tracks
			if len(set) == 0 {
				delete(b.copies, key)
				delete(b.selected, key)
			} else {
				b.selected[key] = true
			}
			return
		}
	}
	if choose {
		b.selected[key] = true
	} else {
		delete(b.selected, key)
	}
}

func (a *app) toggleBatch(tracks []model.Track, at int) {
	if !a.batch.on {
		return
	}
	a.chooseRow(tracks, at, !a.chosenRow(tracks, at))
	a.batch.rev++
	a.batch.anchor, a.batch.anchorRow = keyOfTrack(&tracks[at]), at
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
	if mods&ui.Shift != 0 && a.batch.anchor != (trackKey{}) {
		// The row clicked if the song is still there, else its first copy.
		if i := a.batch.anchorRow; i < len(tracks) && keyOfTrack(&tracks[i]) == a.batch.anchor {
			from = i
		} else {
			for i := range tracks {
				if keyOfTrack(&tracks[i]) == a.batch.anchor {
					from = i
					break
				}
			}
		}
	}
	if from < 0 {
		a.toggleBatch(tracks, at)
		return
	}
	lo, hi := min(from, at), max(from, at)
	choose := a.chosenRow(tracks, from)
	for i := lo; i <= hi; i++ {
		a.chooseRow(tracks, i, choose)
	}
	a.batch.rev++
	a.redraw()
}

func (a *app) batchCount(pl *model.Playlist) int {
	n := 0
	for i := range pl.Tracks {
		if a.chosenRow(pl.Tracks, i) {
			n++
		}
	}
	return n
}

func (a *app) batchAll(pl *model.Playlist) bool {
	return len(pl.Tracks) > 0 && a.batchCount(pl) == len(pl.Tracks)
}

func (a *app) downloadBatchCount() int { return a.batchSumOf(a.shownTracks).n }
func (a *app) downloadBatchAll() bool {
	return len(a.shownTracks) > 0 && a.downloadBatchCount() == len(a.shownTracks)
}
func (a *app) downloadBatchSelectAll() {
	a.chooseAll(a.shownTracks, !a.downloadBatchAll())
	a.redraw()
}

// chooseAll chooses every song of tracks, or none.
func (a *app) chooseAll(tracks []model.Track, all bool) {
	a.batch.selected, a.batch.copies, a.batch.copiesOf = map[trackKey]bool{}, nil, nil
	a.batch.rev++
	if all {
		for i := range tracks {
			a.batch.selected[keyOfTrack(&tracks[i])] = true
		}
	}
}

// batchKeys are the keys of a page whose songs are being chosen: Ctrl+A
// chooses them all, and Delete asks to take out those chosen, where the
// bar has a button for it.
func (a *app) batchKeys(c *ui.Context) {
	if a.batch.order || !a.rowsBatchActive() {
		return
	}
	c.OnShortcut(ui.Cmd, ui.KeyA, func() {
		a.chooseAll(a.shownTracks, true)
		a.redraw()
	})
	c.OnShortcut(0, ui.KeyDelete, func() {
		switch {
		case a.batch.downloads:
			a.confirmDeleteSelectedDownloads()
		case a.batchCanRemove() && a.batchSumOf(a.shownTracks).n > 0:
			a.askRemoveChosen(a.shownTracks)
		}
	})
}

// batchCanRemove reports whether the songs chosen can leave the list: it is
// a playlist of the listener's.
func (a *app) batchCanRemove() bool {
	pid := a.route.id
	return a.batchActive(pid) && pid > 0 && a.localPlaylist(pid) != nil
}

// rowAsked is the row of playlist pid whose song tr is, tr being one of the
// songs shown; -1 if it is none of them.
func (a *app) rowAsked(tr *model.Track, pid int64) int {
	pl := a.localPlaylist(pid)
	if pid <= 0 || pl == nil {
		return -1
	}
	for i := range a.shownTracks {
		if &a.shownTracks[i] == tr {
			if rows := a.listRows(pl, a.shownTracks); i < len(rows) {
				return rows[i]
			}
			break
		}
	}
	return -1
}

// askRemoveChosen asks before those chosen of tracks leave the playlist.
func (a *app) askRemoveChosen(tracks []model.Track) {
	b := &a.batch
	b.removing = a.chosenOf(tracks)
	b.removeRows, b.removeFrom = nil, nil
	if pl := a.rowList(); pl != nil {
		var rows []int
		at := a.listRows(pl, tracks)
		for i := range at {
			if a.chosenRow(tracks, i) {
				rows = append(rows, at[i])
			}
		}
		if removeByRow(pl.Tracks, rows) {
			b.removeRows, b.removeFrom = rows, slices.Clone(pl.Tracks)
		}
	}
	b.confirmRemove = true
}

// removeByRow reports whether taking out the rows of tracks would leave
// another copy of one of their songs, which removing by song takes too.
func removeByRow(tracks []model.Track, rows []int) bool {
	gone := make(map[int]bool, len(rows))
	for _, row := range rows {
		gone[row] = true
	}
	kept := map[string]bool{}
	for i := range tracks {
		if !gone[i] {
			library.MarkIdentity(kept, &tracks[i])
		}
	}
	for _, row := range rows {
		if slices.ContainsFunc(tracks[row].IdentityKeys(), func(k string) bool { return kept[k] }) {
			return true
		}
	}
	return false
}
func (a *app) downloadBatchItems() []download.Item {
	var out []download.Item
	for i, tr := range a.downloadTracks() {
		if a.batch.selected[keyOfTrack(&tr)] {
			out = append(out, a.dl.items[i])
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
	first := firstTrack(a.shownTracks)
	if a.rowsBatchActive() && !a.batch.order && len(a.batch.selected) > 0 && (a.batch.scopeFirst != first || a.batch.scopeCount != len(a.shownTracks)) {
		a.batch.scopeFirst, a.batch.scopeCount = first, len(a.shownTracks)
		if a.excludeHidden(a.shownTracks) {
			a.say("selection", "已排除不在当前列表中的选择")
		}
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
	a.songsBar(c, a.shownTracks, pl.ID == likedCollection, foreground)
}

// songsBar is the row over the player bar while songs of tracks are being
// chosen: how many are chosen, Select All, what to do with them, and
// Cancel. Those of the liked songs are unliked, the others liked.
func (a *app) songsBar(c *ui.Context, tracks []model.Track, liked bool, foreground float32) {
	pal := a.pal
	sum := a.batchSumOf(tracks)
	chosenN := sum.n
	all := len(tracks) > 0 && chosenN == len(tracks)
	canRemove := a.batchCanRemove()
	w, _ := c.Size()
	page := w - a.sideWidth(w)
	compact, narrow := page < 960, page < 740
	tight := page < 640
	bar := a.floatBar(c.Key("batch-bar")).Opacity(foreground)
	if tight {
		bar.Gap(3).PaddingX(8)
	} else if narrow {
		bar.Gap(4)
	}
	bar.Children(func() {
		if !tight {
			ui.Icon(c, iconCheck).Size(15, 15).TextColor(pal.accent)
		}
		ui.Textf(c, "已选 %d 首", chosenN).FontSize(12.5).FontWeight(600).TextColor(pal.text).SingleLine()
		pill := func(key string, icon *ui.SVG, label string, bg, fg ui.Color, compact bool) ui.Element {
			if tight {
				if icon != nil {
					return pillIcon(c.Key(key), icon, label, bg, fg).Width(32)
				}
				return pillButton(c.Key(key), nil, label, bg, fg).PaddingX(6)
			}
			if compact {
				return pillIcon(c.Key(key), icon, label, bg, fg)
			}
			return pillButton(c.Key(key), icon, label, bg, fg)
		}
		label := "全选"
		if all {
			label = "取消全选"
		}
		if len(a.shownTracks) > 0 && pill("batch-all", nil, label, pal.hover.Over(pal.bg), pal.text, false).Clicked() {
			a.chooseAll(tracks, !all)
		}
		ui.Spacer(c)
		var download ui.Element
		canDownload := chosenN == 0 && a.route.page != pageLocal || sum.canDownload
		if canDownload {
			download = pill("batch-download", iconDownload, "下载", pal.hover.Over(pal.bg), pal.text, narrow)
		}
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
		buttons := []ui.Element{like, next, queue, toList}
		if canDownload {
			buttons = append(buttons, download)
		}
		var remove ui.Element
		if canRemove {
			remove = pill("batch-playlist-remove", iconTrash, "移除", pal.hover.Over(pal.bg), dangerColor, false)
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
		case canDownload && download.Clicked():
			// The choice stays until the dialog says which of the songs
			// are downloaded already and the listener confirms (#86).
			a.confirmBatchDownload(a.chosenOf(tracks))
		case like.Clicked():
			submit := a.likeAll
			if liked {
				submit = a.unlikeAll
			}
			if submit(a.chosenOf(tracks)) {
				a.cancelBatch()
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
			a.askRemoveChosen(tracks)
		}
		if pill("batch-cancel", nil, "取消", pal.hover.Over(pal.bg), pal.text, false).Clicked() {
			a.cancelBatch()
		}
	})
}

// A zoomed page can be just 240 DIP wide. Share the strip above the player
// with the sidebar, whose shortcuts then sit beside the player.
func (a *app) fullBatchBar(c *ui.Context) bool {
	return a.batch.on && a.pageWidth(c) < 480
}

func (a *app) floatBar(c *ui.Context) ui.Element {
	const h = 52
	bar := ui.Row(c).Absolute().Left(glassBarSide).Right(glassBarSide).Bottom(playerBarHeight + 10).
		Height(h).Gap(8).AlignItems(ui.Center)
	if a.fullBatchBar(c) {
		w, _ := c.Size()
		bar.Left(glassBarSide - a.sideWidth(w))
	}
	if !a.settings.playerGlass() {
		if a.gradientShown() {
			a.plainPane(bar.Radius(h/2), false)
		} else {
			a.pane(bar, h/2, false)
		}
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
		if len(a.shownTracks) > 0 && pillButton(c.Key("batch-all"), nil, label, pal.hover.Over(pal.bg), pal.text).Clicked() {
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
				if a.tryChangeLibrary(libraryCommand{kind: "remove", id: b.playlist, tracks: b.removing, rows: b.removeRows, original: b.removeFrom}) {
					a.cancelBatch()
				} else {
					b.confirmRemove = false
				}
			}
		})
	})
}
