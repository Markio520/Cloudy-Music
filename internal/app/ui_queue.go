package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// queueLook is how the rows of the queue are colored: white over Now
// Playing, the pane's ink in the bar's popover.
type queueLook struct {
	text, head, artist, time ui.Color
	on, hover, pill          ui.Color
	dark                     bool // its menus go over dark
}

// Keep the underlying queue slot across a play-order change. A playlist
// may contain several occurrences of the very same track.
type queueSlot struct {
	key   player.QueueKey
	index int
}

func queueSlotAt(queue []model.Track, i int) queueSlot {
	return queueSlot{player.QueueIdentity(&queue[i]), i}
}

// queueRows lists the songs to play, in the order they will, the one
// playing lit: a click plays one, a drag moves it, and the ✕ takes it out.
// list scrolls them; at is the row it last brought into view, -1 while
// they were not shown, for them to open at the song playing.
func (a *app) queueRows(c *ui.Context, list *ui.ListState, at *int, look queueLook, rowH, coverSize float32) {
	pl := a.pl
	a.queueRowsBuilt = true
	a.takeOutOfQueue(c.Now(), rowH, look, coverSize)
	order, cur := pl.PlayOrder()
	// Opened, it shows the track playing at its top; after, it follows it
	// as little as keeps it in view.
	if cur >= 0 && cur != *at {
		if *at < 0 {
			list.ScrollTo(cur, ui.Start)
		} else {
			list.ScrollIntoView(cur)
		}
		*at = cur
	}
	queue := pl.Queue()
	slot := func(row int) any { return queueSlotAt(queue, order[row]) }
	list.Key = slot
	// Dragged, the rows move in the play order; the song playing plays on.
	list.Reorder = func(rows []int, to int) {
		pl.Reorder(rows, to)
		a.markCloudExtraDirty("queue")
	}
	// Taken out, a song's row leaves where it was as those after it close
	// up (list_leave.go): the rows of the list are the songs and those.
	leaving := a.leavingRows(c, "queue")
	if len(leaving) > 0 {
		list.Key = func(row int) any {
			return leaveKeyOf(leaving, row, slot)
		}
		list.Reorder = func(rows []int, to int) {
			var songs []int
			for _, row := range rows {
				if r, l := leaveRow(leaving, row); l == nil {
					songs = append(songs, r)
				}
			}
			at, _ := leaveRow(leaving, to)
			if at < 0 {
				at, _ = leaveRow(leaving, to+1)
			}
			pl.Reorder(songs, max(at, 0))
			a.markCloudExtraDirty("queue")
		}
	}
	now := c.Now()
	// Taken out as the queue is built next: the player changes the order
	// in place, which the rows after it read still as this one is.
	remove := func(item queueSlot) {
		a.queueTakeOut = append(a.queueTakeOut, item)
		a.queueClearFor = nil
		a.redraw()
	}
	if len(order) > 0 {
		ui.Row(c.Key("queue-head")).Height(36).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
			if a.queueClearFor == list {
				ui.Text(c, "清空后将停止播放").FontSize(12).TextColor(look.head).Grow(1).MinWidth(0).SingleLine()
				if pillButton(c.Key("confirm-clear"), nil, "确认清空", look.pill, look.text).Clicked() && c.Now().Sub(a.queueClearAt) >= confirmGuard {
					a.clearPlayQueue(c)
				}
				if pillButton(c.Key("cancel-clear"), nil, "取消", look.pill, look.text).Clicked() {
					a.queueClearFor = nil
				}
				return
			}
			left := len(order) - max(cur, 0) - 1
			ui.Text(c, fmt.Sprintf("共 %d 首 · 接下来 %d 首", len(order), left)).FontSize(12).TextColor(look.head).Grow(1).MinWidth(0).SingleLine().
				Tooltip("拖动歌曲可调整顺序")
			// A playlist of theirs onto the end of the queue. The playlists
			// open in a drawer under the head, not a menu: over the queue's
			// pane a menu's press closed the pane, and the menu with it,
			// before it chose.
			add := iconButton(c.Key("queue-add-list"), iconPlus, 14, look.text, "添加歌单到播放队列").Size(28, 28)
			if a.queueAdding {
				add.Background(look.hover)
			}
			if add.Clicked() {

				if lists, _ := a.ownLists(); len(lists) == 0 {
					a.say("library", "还没有包含歌曲的歌单")
				} else {
					a.queueAdding = !a.queueAdding
				}

			}
			if pillButton(c.Key("clear-queue"), nil, "停止并清空队列", look.pill, look.text).Tooltip("清空整个播放队列，正在播放的歌曲也会停止").Clicked() {
				a.queueAdding = false
				a.queueClearFor, a.queueClearAt = list, c.Now()
			}
		})
		a.queueAddDrawer(c, look)
	}
	ui.List(c.Key("queue"), list, len(order)+len(leaving), func(n int) {
		r, gone := leaveRow(leaving, n)
		if gone != nil {
			a.leaveGhost(c, leaving, gone, 2)
			return
		}
		i := order[r]
		tr := &queue[i]
		playing := r == cur
		item := queueSlotAt(queue, i)
		row := actionBase(c.Key(item)).Height(rowH).PaddingX(10).Gap(14).Radius(14).AlignItems(ui.Center).Label(tr.Name)
		if y := a.leaveShift(leaving, r, 2, now); y > 0 {
			row.Translate(0, y)
		}
		a.contextMenu(row, look.dark, func() [][]menuAction {
			acts := a.songActions(tr, 0)
			if !playing {
				acts = append([][]menuAction{{{label: "从播放队列移除", icon: iconX, do: func() { remove(item) }}}}, acts...)
			}
			return acts
		}, a.songHead(tr))
		bg := look.hover.Alpha(0)
		switch {
		case playing:
			bg = look.on
		case row.Hovered() || a.menuHeld(row):
			bg = look.hover
		}
		row.Background(row.AnimateColor("bg", bg, motionHover))
		if !tr.Playable() {
			row.Opacity(0.4)
		}
		row.Children(func() {
			a.coverBox(c, nil, tr.Album.PicURL, 96, coverSize, 8, look.hover, look.artist)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				name := ui.Text(c, tr.Name).FontSize(14).FontWeight(600).TextColor(look.text).SingleLine().Tooltip(tr.Name)
				if playing && !look.dark {
					name.TextColor(a.pal.playingInk())
				}
				a.artistLinks(c, tr, look.artist, look.text).FontSize(12.5).SingleLine()
			})
			ui.Text(c, clock(tr.Length())).FontSize(12).FontFeatures("tnum").TextColor(look.time)
			// 播放中的歌曲不可移除，但仍保留操作区，让各行时长对齐。
			reveal(ui.Box(c.Key("remove-reveal")).Size(26, 26).Shrink(0), row.Hovered()).Children(func() {
				if !playing {
					if iconButton(c.Key("remove"), iconX, 12, look.artist, "从播放队列移除").Size(26, 26).Clicked() {
						remove(item)
					}
				}
			})
		})
		if row.Clicked() && !playing {
			if tr.Playable() {
				a.markCloudExtraDirty("queue")
				pl.Jump(i)
			} else {
				a.playGrey([]model.Track{*tr}, 0, func() {
					a.markCloudExtraDirty("queue")
					pl.Jump(i)
				})
			}
		}
	}).Grow(1).Padding(8, 0, 40, 0).Gap(2)
}

func (a *app) clearPlayQueue(c *ui.Context) {
	a.queueClearFor = nil
	pl := a.pl
	session, ok := pl.Session()
	playing := pl.Playing()
	pl.Clear()
	a.markCloudExtraDirty("queue")
	if ok {
		c.ToastAction("已清空播放队列", "撤销", func() {
			if len(pl.Queue()) != 0 {
				a.toast = "播放队列已更改"
				return
			}
			if pl.Restore(session) {
				if playing {
					pl.TogglePlay()
				}
				a.markCloudExtraDirty("queue")
				a.redraw()
			}
		})
	}
}

// queueButton opens the queue from the player bar, in a pane over the
// page: the songs to play, the one playing in view.
func (a *app) queueButton(c *ui.Context, color ui.Color, size float32) {
	q := &a.more.queue
	tint := color
	if q.open {
		tint = a.pal.accent
	}
	b := iconButton(c.Key("queue-button"), crisp(iconQueue), size, tint, "播放队列").Tooltip("播放队列").Size(size+18, size+18)
	if b.Clicked() {
		switch {
		case q.open:
			q.open = false
		case !a.growJustShut("queue"):
			q.open = true
		}
	}
	if !q.open {
		q.at = -1
	}
	// It grows out of its button, up and to the left, and goes back into it.
	k := a.growK(c, "queue", q.open, growOpen)
	if !q.open && k <= growGone {
		return
	}
	r := b.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	ink := a.inkOn(false)
	ww, wh := c.Size()
	w := min(float32(400), ww-16)
	h := min(max(240, min(600, wh-160)), r.Y-20)
	full := ui.Rect{X: max(8, min(r.X+r.W-w, ww-w-8)), Y: r.Y - 12 - h, W: w, H: h}
	ui.Overlay(c, func() {
		spec := growSpec{key: "queue", k: k, open: q.open, from: r, fromRadius: min(r.H/2, 14), full: full, radius: 20}
		shape, _ := a.growPane(c, spec, func(panel ui.Element) {
			panel.Padding(10, 8, 0, 8).TextColor(ink.text).Label("播放队列")
			panel.Children(func() {
				ui.Row(c).PaddingX(10).Height(30).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "播放队列").FontSize(15).FontWeight(700).Grow(1)
					if iconButton(c.Key("queue-close"), iconX, 12, ink.muted, "关闭").Size(26, 26).Clicked() {
						q.open = false
					}
				})
				if len(a.pl.Queue()) == 0 {
					a.queueEmpty(c, ink)
					return
				}
				a.queueRows(c, &q.list, &q.at, queueLook{
					text: ink.text, head: ink.muted, artist: ink.muted, time: ink.faint,
					on: a.pal.accent.Alpha(0.12), hover: ink.hover, pill: ink.hover,
				}, 52, 38)
			})
		})
		// A press on a row's menu, over the pane, is not one outside it:
		// the menu closes first, and the pane stays for what it chose.
		if q.open && ((shape.PressedOutside() && !a.menu.open) || shape.OverlayShortcut(0, ui.KeyEscape)) {
			q.open = false
			a.growShut("queue")
		}
	})
}

// queueEmpty is the queue's pane with nothing queued: says so, and lists the listener's own playlists, the liked songs first, each
// playing all its songs from the start when clicked.
func (a *app) queueEmpty(c *ui.Context, ink paneInk) {
	lists, names := a.ownLists()
	if len(lists) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "还没有要播放的歌曲").FontSize(13).TextColor(ink.muted)
		})
		return
	}
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Padding(28, 10, 14, 10).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "还没有要播放的歌曲").FontSize(13).TextColor(ink.muted)
		})
		ui.Scroll(c.Key("queue-lists")).Grow(1).MinHeight(0).Padding(0, 0, 12, 0).Children(func() {
			for i, pl := range lists {
				id, name := pl.ID, names[i]
				b := actionBase(c.Key(id)).Height(52).PaddingX(10).Gap(12).Radius(14).AlignItems(ui.Center).Justify(ui.Start).
					Label("播放歌单 " + name)
				bg := ink.hover.Alpha(0)
				if b.Hovered() {
					bg = ink.hover
				}
				b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
				b.Children(func() {
					ui.Box(c).Size(38, 38).Radius(8).Shrink(0).Children(func() { a.coverFill(c, pl.Cover(), 120, 8) })
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, name).FontSize(13.5).FontWeight(600).TextColor(ink.text).SingleLine()
						sub := fmt.Sprintf("%d 首", pl.TrackCount)
						ui.Text(c, sub).FontSize(12).TextColor(ink.muted).SingleLine()
					})
					ui.Icon(c, iconPlay).Size(14, 14).TextColor(ink.muted.Alpha(b.AnimateTo("play", b2f(b.Hovered()), ui.Snappy))).Shrink(0)
				})
				if b.Clicked() {

					a.markCloudExtraDirty("queue")
					a.pl.PlayQueue(pl.Tracks, 0)

				}
			}
		})
	})
}

// ownLists is the listener's own playlists, the liked songs first, each
// with the name the queue shows it by.
func (a *app) ownLists() (lists []*model.Playlist, names []string) {

	if len(a.localLikes()) > 0 {
		lists = append(lists, &a.library.likes)
		names = append(names, a.library.likes.Name)
	}
	for i := range a.library.lists {
		pl := &a.library.lists[i]
		if len(pl.Tracks) > 0 {
			lists = append(lists, pl)
			names = append(names, pl.Name)
		}
	}
	return lists, names

}

// queueAddDrawer is the listener's playlists, under the queue's head while
// they add one to the queue: the liked songs first, then the others; the
// one chosen goes onto the end of the queue, and the drawer closes.
func (a *app) queueAddDrawer(c *ui.Context, look queueLook) {
	drawer(c, "queue-add", a.queueAdding, func() {
		lists, names := a.ownLists()
		// Its rows scroll once they are more than a third of the window, for
		// the queue under them to keep its room.
		const rowH, rowGap = 40, 2
		rowsH := min(float32(len(lists)*(rowH+rowGap)-rowGap), clampF(a.winHeight(c)*0.35, 104, 300))
		ui.Text(c, "添加歌单到播放队列").FontSize(12).FontWeight(600).TextColor(look.head).Margin(4, 6, 6, 12)
		ui.Scroll(c.Key("queue-add-lists")).Height(rowsH).Margin(0, 0, 8, 0).PaddingX(6).Gap(rowGap).Children(func() {
			for i, pl := range lists {
				id, name := pl.ID, names[i]
				b := actionBase(c.Key(id)).Height(rowH).Shrink(0).PaddingX(10).Gap(10).Radius(14).AlignItems(ui.Center).Justify(ui.Start).
					Label("加入播放队列 " + name)
				bg := look.hover.Alpha(0)
				if b.Hovered() {
					bg = look.hover
				}
				b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})).TextColor(look.text)
				b.Children(func() {
					ui.Box(c).Size(28, 28).Radius(8).Shrink(0).Children(func() { a.coverFill(c, pl.Cover(), 80, 8) })
					ui.Text(c, name).FontSize(13.5).SingleLine().Shrink(1).MinWidth(0)
					ui.Box(c).Grow(1)
					ui.Textf(c, "%d 首", pl.TrackCount).FontSize(12).TextColor(look.time).SingleLine().Shrink(0)
				})
				if b.Clicked() {
					a.queueAdding = false
					a.queuePlaylist(id)
				}
			}
		})
	})
}

// queuePlaylist puts the playlist id's songs onto the end of the queue.
func (a *app) queuePlaylist(id int64) {

	if pl := a.localPlaylist(id); pl != nil {
		a.addAllToQueue(pl.Tracks)
	}
	return

}

// queueGhost draws the row of tr, a song just taken out of the queue, as
// it was as it was taken out: under the pointer, its ✕ showing.
func (a *app) queueGhost(c *ui.Context, tr *model.Track, look queueLook, rowH, coverSize float32) {
	ui.Row(c).Height(rowH).PaddingX(10).Gap(14).Radius(14).AlignItems(ui.Center).Background(look.hover).Children(func() {
		a.coverBox(c, nil, tr.Album.PicURL, 96, coverSize, 8, look.hover, look.artist)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, tr.Name).FontSize(14).FontWeight(600).TextColor(look.text).SingleLine()
			a.artistLinks(c, tr, look.artist, look.text).FontSize(12.5).SingleLine()
		})
		ui.Text(c, clock(tr.Length())).FontSize(12).FontFeatures("tnum").TextColor(look.time)
		ui.Box(c).Size(26, 26).Shrink(0).Center().Children(func() { ui.Icon(c, iconX).Size(12, 12).TextColor(look.artist) })
	})
}

// takeOutOfQueue takes the songs asked to be out of the queue, as its rows
// are built, each row leaving where it was (list_leave.go).
func (a *app) takeOutOfQueue(now time.Time, rowH float32, look queueLook, coverSize float32) {
	a.removeQueueSlots(func(at int, item queueSlot, gone model.Track) {
		a.rowsLeave("queue", now, rowGone{index: at, h: rowH, key: &item, draw: func(c *ui.Context) {
			a.queueGhost(c, &gone, look, rowH, coverSize)
		}})
	})
}

func (a *app) removeQueueSlots(removed func(int, queueSlot, model.Track)) {
	pl := a.pl
	// Remove high slots first so a batch cannot shift the next target.
	slices.SortFunc(a.queueTakeOut, func(x, y queueSlot) int { return y.index - x.index })
	last := -1
	for _, item := range a.queueTakeOut {
		order, _ := pl.PlayOrder()
		q := pl.Queue()
		if item.index == last || item.index < 0 || item.index >= len(q) || queueSlotAt(q, item.index) != item {
			continue
		}
		at := slices.Index(order, item.index)
		gone := q[item.index]
		if at < 0 || !pl.RemoveAt(at) {
			continue
		}
		last = item.index
		a.markCloudExtraDirty("queue")
		if removed != nil {
			removed(at, item, gone)
		}
	}
	clear(a.queueTakeOut)
	a.queueTakeOut = a.queueTakeOut[:0]
}

// settleQueueTakeOut takes out, at the end of a frame that built no queue
// rows, the songs still asked to go: the pane that asked closed, or went
// at once with motion off, and no row is left to leave from.
func (a *app) settleQueueTakeOut() {
	built := a.queueRowsBuilt
	a.queueRowsBuilt = false
	if !built {
		a.queueClearFor = nil
	}
	if built || len(a.queueTakeOut) == 0 {
		return
	}
	a.removeQueueSlots(nil)
}
