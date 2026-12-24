package app

import (
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

// queueWindow is the state of one queue's window.
type queueWindow struct {
	confirmClear bool
	askedAt      time.Time // when it asked, for a double click not to answer (confirmGuard)
	pending      map[string]bool
	one          queueEntry // the only one of pending, asked by its row's ✕
	open         bool
	selected     map[string]bool // by the queue's key
	list         ui.ListState
}

// queueEntry is one row of a queue's window.
type queueEntry struct {
	key    string
	title  string
	sub    string // the artist, or what stands for one
	cover  string // the cover's address, none for a note
	active bool
	done   int64
	size   int64
	pos    int    // 1 for the first waiting song
	failed string // why it failed, for a song that did
}

func (w *queueWindow) reset() {
	*w = queueWindow{open: true, selected: map[string]bool{}}
}

func (w *queueWindow) chosen(entries []queueEntry) int {
	n := 0
	for _, e := range entries {
		if w.selected[e.key] {
			n++
		}
	}
	return n
}

func (w *queueWindow) all(entries []queueEntry) bool {
	return len(entries) > 0 && w.chosen(entries) == len(entries)
}

func (w *queueWindow) toggle(key string) {
	if w.selected[key] {
		delete(w.selected, key)
	} else {
		w.selected[key] = true
	}
}

func (w *queueWindow) selectAll(entries []queueEntry) {
	all := w.all(entries)
	w.selected = make(map[string]bool, len(entries))
	if !all {
		for _, e := range entries {
			w.selected[e.key] = true
		}
	}
}

// queueEntries lists q as its window shows it: the job running, those
// waiting, then those that failed.
func queueEntries[T any, K jobKey[T]](q *jobQueue[T, K], show func(T) queueEntry) []queueEntry {
	var out []queueEntry
	entry := func(it T) queueEntry {
		e := show(it)
		e.key = q.key(it)
		return e
	}
	if it, ok := q.current(); ok {
		e := entry(it)
		e.active, e.done, e.size = true, q.Done, q.Size
		out = append(out, e)
	}
	for i, it := range q.Waiting {
		e := entry(it)
		e.pos = i + 1
		out = append(out, e)
	}
	for _, f := range q.Failed {
		e := entry(f.Item)
		e.failed = f.Reason
		out = append(out, e)
	}
	return out
}

// dropChosen takes the songs chosen in w out of q, stops the running one if
// it was chosen, and says how many went.
func dropChosen[T any, K jobKey[T]](q *jobQueue[T, K], w *queueWindow, stop func()) int {
	n, running := q.drop(w.selected)
	if running {
		n++
		stop()
	}
	w.selected = map[string]bool{}
	return n
}

// The download queue.

func (a *app) downloadQueueCount() int { return len(a.offline) + a.dl.queue.count() }

func (a *app) openDownloadQueue() {
	a.dl.view.reset()
	a.redraw()
}

// queueRowsKept are the rows of the download queue's window as they were
// last listed, with what they were listed from: listed again only as a job
// comes, goes or changes state, not each frame of a download.
type queueRowsKept struct {
	sources *customsource.Manager
	running *model.Track
	waiting []int64 // the songs' IDs
	failed  []queueFailed
	jobs    []offlineRowKept
	entries []queueEntry
	keys    []any // the entries' keys, for keyedRowsLeaving
}

type queueFailed struct {
	id     int64
	reason string
}

// offlineRowKept is a job from a source, and its state as it was listed.
type offlineRowKept struct {
	key    string
	job    *offlineJob
	active bool
	failed string
}

// current reports whether the rows are still those of a's queues.
func (k *queueRowsKept) current(a *app) bool {
	q := &a.dl.queue
	if k.entries == nil || k.sources != a.pl.CustomSources.Load() || k.running != q.Running ||
		len(k.waiting) != len(q.Waiting) || len(k.failed) != len(q.Failed) || len(k.jobs) != len(a.offline) {
		return false
	}
	for i := range q.Waiting {
		if k.waiting[i] != q.Waiting[i].ID {
			return false
		}
	}
	for i := range q.Failed {
		if k.failed[i] != (queueFailed{q.Failed[i].Item.ID, q.Failed[i].Reason}) {
			return false
		}
	}
	for i := range k.jobs {
		r := &k.jobs[i]
		if a.offline[r.key] != r.job || r.active != (r.job.cancel != nil) || r.failed != r.job.failed {
			return false
		}
	}
	return true
}

func (a *app) downloadQueueEntries() []queueEntry {
	k := &a.dl.rows
	if !k.current(a) {
		a.listDownloadQueue()
	}
	// What moves while the rows stay: how far those downloading are.
	if k.running != nil {
		k.entries[0].done, k.entries[0].size = a.dl.queue.Done, a.dl.queue.Size
	}
	first := len(k.entries) - len(k.jobs)
	for i := range k.jobs {
		if r := &k.jobs[i]; r.active {
			e := &k.entries[first+i]
			e.done, e.size = r.job.done.Load(), r.job.size.Load()
		}
	}
	return k.entries
}

// listDownloadQueue lists the rows of the download queue anew.
func (a *app) listDownloadQueue() {
	q, sources := &a.dl.queue, a.pl.CustomSources.Load()
	k := queueRowsKept{sources: sources, running: q.Running}
	k.entries = make([]queueEntry, 0, 1+len(q.Waiting)+len(q.Failed)+len(a.offline))
	k.entries = append(k.entries, queueEntries(q, func(tr model.Track) queueEntry {
		return queueEntry{title: tr.Name, sub: tr.ArtistNames(), cover: tr.Album.PicURL}
	})...)
	for i := range q.Waiting {
		k.waiting = append(k.waiting, q.Waiting[i].ID)
	}
	for i := range q.Failed {
		k.failed = append(k.failed, queueFailed{q.Failed[i].Item.ID, q.Failed[i].Reason})
	}
	waiting := 0
	for _, j := range a.offline.ordered() {
		tr := j.track
		source := tr.PinnedSource
		if source == "" {
			source = tr.SourceID
		}
		sub := tr.ArtistNames()
		if name := sources.Name(source); name != "" {
			sub += " · " + name
		}
		e := queueEntry{key: offlineKey(tr), title: tr.Name, sub: sub, cover: tr.Album.PicURL, active: j.cancel != nil, done: j.done.Load(), size: j.size.Load(), failed: j.failed}
		if !e.active && e.failed == "" {
			waiting++
			e.pos = waiting
		}
		k.jobs = append(k.jobs, offlineRowKept{key: e.key, job: j, active: e.active, failed: e.failed})
		k.entries = append(k.entries, e)
	}
	k.keys = make([]any, len(k.entries))
	for i := range k.entries {
		k.keys[i] = k.entries[i].key
	}
	a.dl.rows = k
}

// cancelSelectedDownloads takes the chosen songs out of the queue, cancels
// the one downloading if it was chosen, and forgets the chosen ones that
// failed.
func (a *app) cancelSelectedDownloads() {
	if len(a.dl.view.selected) == 0 {
		return
	}
	n := 0
	for key := range a.dl.view.selected {
		if a.removeOffline(key) {
			n++
		}
	}
	if n > 0 {
		a.saveOffline()
		a.pumpOffline()
	}
	if n += dropChosen(&a.dl.queue, &a.dl.view, a.cancelDownload); n > 0 {
		a.toast = fmt.Sprintf("已取消 %d 项下载", n)
	}
	a.saveDownloadQueue()
	a.redraw()
}

func (a *app) clearDownloadQueue() {
	if len(a.offline) > 0 {
		for k := range a.offline {
			a.removeOffline(k)
		}
		a.saveOffline()
	}
	a.dl.view.selected = map[string]bool{}
	if a.dl.queue.clear() {
		a.cancelDownload()
	}
	a.toast = "已清空下载队列"
	a.saveDownloadQueue()
	a.redraw()
}

// removeDownload takes one song out of the queue, cancels it while it is
// the one downloading, or forgets it once it failed.
func (a *app) removeDownload(id int64) {
	key := strconv.FormatInt(id, 10)
	delete(a.dl.view.selected, key)
	tr, how := a.dl.queue.remove(key)
	switch how {
	case wasRunning:
		a.cancelDownload()
		return
	case wasWaiting:
		a.toast = "已从下载队列移除：" + tr.Name
	}
	a.saveDownloadQueue()
	a.redraw()
}

func songID(key string) int64 {
	id, _ := strconv.ParseInt(key, 10, 64)
	return id
}

// downloadQueueDialog is the queue's own window.
func (a *app) downloadQueueDialog(c *ui.Context) {
	q := &a.dl.view
	if !q.open {
		a.dl.rows = queueRowsKept{}
		return
	}
	const id = "download-queue"
	entries := a.downloadQueueEntries()
	waiting, failed := 0, 0
	ink := a.inkOn(false)
	w, h := c.Size()
	active := 0
	for _, e := range entries {
		switch {
		case e.active:
			active++
		case e.failed != "":
			failed++
		default:
			waiting++
		}
	}
	if active > 0 && len(a.offline) > 0 {
		c.After(150 * time.Millisecond)
	}
	sub := fmt.Sprintf("正在下载 %d 首 · 等待 %d 首", active, waiting)
	if active == 0 {
		sub = fmt.Sprintf("等待下载 %d 首", waiting)
	}
	if failed > 0 {
		sub += fmt.Sprintf(" · 失败 %d 首", failed)
	}
	if len(entries) == 0 {
		sub = ""
	}
	a.dialog(c, id, 0.35, &q.open, func(panel ui.Element) {
		tall := min(560, h-80)
		if len(entries) == 0 {
			tall = min(300, tall)
		}
		panel.Width(min(680, w-80)).Height(tall).TextColor(ink.text)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "下载队列", sub, func() { q.open = false })
			fill, edge := a.cardColors()
			list := ui.Column(c).Grow(1).Shrink(1).MinHeight(0).Margin(0, 28).Radius(20).Background(fill).Border(0.5, edge).Clip()
			list.Children(func() {
				if len(entries) == 0 {
					ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
						ui.Icon(c, iconDownload).Size(26, 26).TextColor(ink.faint)
						ui.Text(c, "下载队列是空的").FontSize(13).TextColor(ink.muted)
					})
					return
				}
				// A song taken off the list, or done, leaves where it was,
				// those after it closing up (list_leave.go).
				list := "jobs:" + id
				leaving := a.keyedRowsLeaving(c, list, id, a.dl.rows.keys, func(i int) any { return entries[i] }, 10)
				for _, l := range leaving {
					e := l.item.(queueEntry)
					l.draw = func(c *ui.Context) { a.queueRow(c, q, e, -1) }
				}
				now := c.Now()
				ui.List(c.Key(id+"-list"), &q.list, len(entries)+len(leaving), func(n int) {
					i, gone := leaveRow(leaving, n)
					if gone != nil {
						a.leaveGhost(c, leaving, gone, 0)
						return
					}
					row := ui.Column(c.Key(entries[i].key))
					if y := a.leaveShift(leaving, i, 0, now); y > 0 {
						row.Translate(0, y)
					}
					row.Children(func() { a.queueRow(c, q, entries[i], i) })
					a.keyedRowLaid(list, entries[i].key, row.LayoutBounds().H)
				}).Grow(1).Padding(6)
			})
			chosen := q.chosen(entries)
			if len(entries) == 0 {
				ui.Box(c).Height(24) // nothing to act on
				return
			}
			dialogFooter(c, func() {
				if !q.confirmClear {
					ui.Textf(c, "共 %d 项，已选 %d 项", len(entries), chosen).FontSize(12).TextColor(ink.muted).Grow(1)
				}
				if q.confirmClear {
					ask := fmt.Sprintf("取消 %d 项，含所选失败记录。保留已下载文件", len(q.pending))
					if q.one.key != "" {
						ask = "取消下载“" + q.one.title + "”？"
						if q.one.failed != "" {
							ask = "不再下载“" + q.one.title + "”？"
						}
					}
					ui.Text(c, ask).FontSize(12).TextColor(ink.muted).Grow(1).Shrink(1).MinWidth(0).SingleLine().Tooltip(ask)
					if settingButton(c.Key("dq-back"), ink, "返回", nil, false, false).Clicked() {
						q.confirmClear = false
					}
					if settingButton(c.Key("dq-confirm"), ink, "确认取消下载", nil, len(q.pending) == 0, true).Clicked() && c.Now().Sub(q.askedAt) >= confirmGuard {
						q.confirmClear = false
						if q.one.key != "" {
							a.removeQueued(q.one.key)
							return
						}
						q.selected = q.pending
						q.pending = nil
						a.cancelSelectedDownloads()
					}
					return
				}
				if failed > 0 && settingButton(c.Key("dq-retry"), ink, "全部重试", iconReload, false, false).Clicked() {
					if len(a.offline) > 0 {
						a.retryOffline("")
					}
					if len(a.dl.queue.Failed) > 0 {
						a.retryDownloads()
					}
				}
				label := "全选"
				if q.all(entries) {
					label = "清除选择"
				}
				if settingButton(c.Key("dq-all"), ink, label, nil, len(entries) == 0, false).Clicked() {
					q.selectAll(entries)
					a.redraw()
				}
				if !q.all(entries) && settingButton(c.Key("dq-cancel"), ink, "取消所选下载", nil, chosen == 0, true).Clicked() {
					q.pending, q.one = make(map[string]bool), queueEntry{}
					for _, e := range entries {
						if q.selected[e.key] {
							q.pending[e.key] = true
						}
					}
					q.confirmClear, q.askedAt = true, c.Now()
				}
				if settingButton(c.Key("dq-clear"), ink, "取消全部下载", nil, len(entries) == 0, true).Clicked() {
					q.pending, q.one = make(map[string]bool), queueEntry{}
					for _, e := range entries {
						q.pending[e.key] = true
					}
					q.confirmClear, q.askedAt = true, c.Now()
				}
			})
		})
	})
}

// removeQueued takes the song of key, a row of the window, out of the queue.
func (a *app) removeQueued(key string) {
	if a.offline[key] != nil {
		a.removeOffline(key)
		a.saveOffline()
		a.pumpOffline()
		return
	}
	a.removeDownload(songID(key))
}

func (a *app) queueRow(c *ui.Context, q *queueWindow, e queueEntry, i int) {
	pal, ink := a.pal, a.inkOn(false)
	selected := q.selected[e.key]
	row := ui.CheckboxBase(c.Key(i), &selected).Cursor(ui.CursorPointer).Height(62).PaddingX(12).Gap(12).Radius(14).
		AlignItems(ui.Center).FocusRing(false).Label(e.title)
	bg := ui.Transparent
	if selected {
		bg = pal.accent.Alpha(0.12)
	} else if row.Hovered() {
		bg = pal.hover
	}
	row.Background(row.AnimateColor("bg", bg, motionHover))
	row.Children(func() {
		a.batchCheck(c, selected)
		if e.cover != "" {
			a.cover(c, e.cover, 96, 36, 8).Shrink(0)
		} else {
			ui.Row(c).Size(36, 36).Shrink(0).Radius(8).Background(pal.press).Center().Children(func() {
				ui.Icon(c, iconNote).Size(16, 16).TextColor(ink.faint)
			})
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, e.title).FontSize(13).FontWeight(600).SingleLine()
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, e.sub).FontSize(11.5).TextColor(ink.muted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				status, color := fmt.Sprintf("等待中 · 第 %d 位", e.pos), statusInk(ink.text)
				switch {
				case e.failed != "":
					status, color = "下载失败 · "+e.failed, dangerColor
				case e.active:
					status = "正在下载 · " + sizeText(e.done)
					if e.size > 0 {
						status += " / " + sizeText(e.size)
					}
				}
				ui.Text(c, status).Tooltip(e.failed).FontSize(11.5).TextColor(color).SingleLine().Shrink(1).MinWidth(0).MaxWidth(260)
			})
			if e.active {
				share := float32(0)
				if e.size > 0 {
					share = min(float32(e.done)/float32(e.size), 1)
				}
				bar := ui.Box(c).Grow(1).MinWidth(40).Height(4).Radius(4).Background(pal.press)
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					if share > 0 {
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, pal.accent, 4)
					}
				})
			}
		})
		if e.failed != "" && iconButton(c.Key("retry"), iconReload, 13, ink.muted, "重新下载").Clicked() {
			if a.offline[e.key] != nil {
				a.retryOffline(e.key)
			} else {
				a.retryDownloads(songID(e.key))
			}
		}
		label := "移出队列"
		switch {
		case e.active:
			label = "取消下载"
		case e.failed != "":
			label = "不再下载"
		}
		if iconButton(c.Key("remove"), iconX, 13, ink.muted, label).Clicked() {
			// Asked in the foot, as for those chosen: it is beside 重新下载.
			q.pending, q.one = map[string]bool{e.key: true}, e
			q.confirmClear, q.askedAt = true, c.Now()
			a.redraw()
		}
	})
	if row.Changed() {
		q.toggle(e.key)
		a.redraw()
	}
}
