package app

import (
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/player"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	inner := a.pageWidth(c) - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6)
	})
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

// sectionLarge is a section's title where the page turns on it, as the FM
// page does on heart mode and on roaming a style: set larger than the
// sections that only list things.
func (a *app) sectionLarge(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(24).FontWeight(700).LetterSpacing(-0.4).Margin(38, 0, 16, 0)
}

// coverCard is a playlist's card: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(c *ui.Context, name, cover string, playCount float64, sub string, play func()) bool {
	_, clicked := a.coverCardOf(c, name, cover, playCount, sub, play)
	return clicked
}

// coverCardOf is coverCard, with the card itself, for a menu of its own.
func (a *app) coverCardOf(c *ui.Context, name, cover string, playCount float64, sub string, play func()) (ui.Element, bool) {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := actionBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).Label(name)
	a.cardIn(card, 0)
	hovered := card.Hovered() || card.FocusVisible() || a.menuHeld(card)
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(14)
		artAt = art.Bounds()
		a.landBack(c, art, cover)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -5, Scale: 1.015}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		if a.motion == motionFull {
			art.AnimatePose(a.pressedLift(card, lift), motionPress)
		}
		art.Children(func() {
			a.coverFill(c, cover, 400, 14)
			if playCount > 0 {
				ui.Row(c).Absolute().Top(8).Right(8).Padding(2, 7).Radius(999).Gap(3).AlignItems(ui.Center).
					Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					ui.Icon(c, iconHeadset).Size(10, 10)
					ui.Text(c, plays(playCount)).FontSize(10.5).FontWeight(600)
				})
			}
			a.coverPlayButton(c, hovered, play)
		})
		ui.Text(c, name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35).Tooltip(name)
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0).Tooltip(sub)
		}
	})
	clicked := card.Clicked()
	if clicked {
		a.flyFrom(c, cover, artAt, 14)
	}
	return card, clicked
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	a.coverFillBox(c, nil, url, px, 0, radius)
}

func (a *app) coverFillBox(c *ui.Context, key any, url string, px, fallbackPx int, radius float32) {
	if key != nil {
		c = c.Key(key)
	}
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	bmp := a.coverBitmap(box, key != nil, url, px, fallbackPx)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// coverPlayButton plays a playlist from its card, without
// opening it.
func (a *app) coverPlayButton(c *ui.Context, shown bool, play func()) {
	b := a.coverPlay(c.Key("play"), shown, 38, "播放", true).Absolute().Bottom(10).Right(10)
	if b.Clicked() {
		play()
	}
}

// coverPlayControl reveals the private message play button on keyboard focus.
func (a *app) coverPlayControl(c *ui.Context, shown bool, size float32, label string) ui.Element {
	return a.coverPlay(c, shown, size, label, true)
}

func (a *app) coverPlay(c *ui.Context, shown bool, size float32, label string, revealOnFocus bool) ui.Element {
	scale := size / 38
	b := actionBase(c).Size(size, size).Radius(999).Center().
		TextColor(a.pal.onAccent).Label(label).Tooltip(label).
		Shadow(0, 4*scale, 12*scale, 0, ui.RGBA(0, 0, 0, 0.3))
	b.Background(a.pal.accent)
	visible := shown || b.Hovered() || (revealOnFocus && b.FocusVisible())
	if a.motion == motionOff {
		if !visible {
			b.Opacity(0)
		}
	} else {
		pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6 * scale}
		if visible {
			pose = ui.Pose{Scale: 1}
			if b.Hovered() && a.motion == motionFull {
				pose.Scale = 1.08
			}
		}
		anim := ui.Snappy
		if a.motion == motionLite {
			pose.Scale, pose.Y = 0, 0
			anim = motionHover
		}
		b.AnimatePose(pose, anim)
	}
	b.Children(func() { ui.Icon(c, iconPlay).Size(15*scale, 15*scale).Margin(0, 0, 0, 2*scale) })
	return b
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []model.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	a.trackRowsGrouped(c, tracks, nil, covers, header, footer...)
}

// trackRowsGrouped lists tracks as trackRows does, each of groups, the
// albums of a list sorted by album, under a title of its own.
func (a *app) trackRowsGrouped(c *ui.Context, tracks []model.Track, groups []albumGroup, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	p := a.pal
	// What each row of the list is, after the header: a song, by where it
	// is in tracks, or the title of an album, as -1 - which. Cached in plView
	// to avoid re-building O(N) row tables every frame.
	var tracksPtr *model.Track
	if len(tracks) > 0 {
		tracksPtr = &tracks[0]
	}
	var groupsPtr *albumGroup
	var firstStart, lastStart int
	if len(groups) > 0 {
		groupsPtr = &groups[0]
		firstStart, lastStart = groups[0].start, groups[len(groups)-1].start
	}
	v := &a.plView
	var items []int
	if v.rowsValid && v.rowsRoute == a.route &&
		v.rowsTracksOf == tracksPtr && v.rowsTracksN == len(tracks) &&
		v.rowsGroupsOf == groupsPtr && v.rowsGroupsN == len(groups) &&
		v.rowsFirstGroupStart == firstStart && v.rowsLastGroupStart == lastStart {
		items = v.rowsItems
		a.trackRow = v.rowsTrackRow
		a.groupRow = v.rowsGroupRow
	} else {
		items = v.rowsItems[:0]
		trackRow := v.rowsTrackRow[:0]
		groupRow := v.rowsGroupRow[:0]
		for g, i := 0, 0; i < len(tracks); i++ {
			if g < len(groups) && groups[g].start == i {
				groupRow = append(groupRow, len(items)+1)
				items = append(items, -1-g)
				g++
			}
			trackRow = append(trackRow, len(items)+1)
			items = append(items, i)
		}
		v.rowsValid = true
		v.located = false
		v.rowsRoute = a.route
		v.rowsTracksOf, v.rowsTracksN = tracksPtr, len(tracks)
		v.rowsGroupsOf, v.rowsGroupsN = groupsPtr, len(groups)
		v.rowsFirstGroupStart, v.rowsLastGroupStart = firstStart, lastStart
		v.rowsItems, v.rowsTrackRow, v.rowsGroupRow = items, trackRow, groupRow
		a.trackRow, a.groupRow = trackRow, groupRow
	}
	a.shownTracks = tracks
	batch := a.rowsBatchActive()
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	wide := a.pageWidth(c) > 820
	tight := a.pageWidth(c) < 400
	left, right, pad, gap := float32(pagePad-12), float32(pagePad-12), float32(12), float32(14)
	if tight {
		// The floating buttons get their own gutter. Keep the same metrics
		// for hovering, dragging and departing rows.
		left, right, pad, gap = 8, 46, 6, 4
	}
	top, bottom := a.insets(c)
	listBottom := bottom
	if batch {
		listBottom += 64
	}
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	rows := len(items) + 1 + len(footer)
	// Sorted by album, the albums may show as a grid of covers in place of
	// the songs, under the same header (ui_album_grid.go).
	grid := a.albumGridShown() && len(groups) > 1
	a.listOpened(c, items, grid)
	// Songs gone since the frame before leave where they were (track_leave.go).
	leaving := a.trackRowsLeaving(c, tracks, items, grid)
	a.tracksLeaving = len(leaving) > 0
	cols, lines := 1, 0
	if grid {
		cols = a.columns(c, 156)
		a.more.gridCols = cols
		lines = (len(groups) + cols - 1) / cols
		rows = 1 + lines + len(footer)
	}
	// Stable song identities let a row carry its animation to a new slot.
	// Keep the viewport offset while neighboring rows close a removed gap.
	likedRows := !grid && a.route.page == pagePlaylist && a.route.id == likedCollection
	// Songs of their own playlist are dragged to where they should be.
	own := a.orderable(tracks)
	if grid || len(groups) > 0 {
		own = nil
	}
	a.trackList.Reorder, a.trackList.Fixed, a.trackList.Lift = nil, nil, false
	if own != nil {
		a.trackList.Reorder = func([]int, int) { a.dropSongs(own) }
		a.trackList.Lift = true
		a.trackList.Fixed = func(row int) bool { return row == 0 || row > len(items) }
	}
	d := &a.songDrag
	_, h := c.Size()
	a.followSongDrag(own, h-listBottom)
	moveRows := likedRows || own != nil
	var positions []float32
	if moveRows {
		positions = a.movingTrackRows(c, tracks, items, groups, rows)
		// A song dragged away must not take what shows along.
		a.trackList.KeepOffset = likedRows && !d.on && time.Since(d.settleAt) > time.Second
	} else {
		a.trackList.Key = nil
		a.trackList.KeepOffset = false
		a.trackLayout = trackRowLayout{}
	}
	// The columns of a song's row, the at-th, which its card shows too as it
	// is dragged.
	ordering := own != nil && a.ordering(own.ID)
	// What can be done with a song, in its row as it is looked at (#245).
	actsFit := !batch && !ordering && rowActsFit(a.pageWidth(c))
	cells := func(c *ui.Context, row ui.Element, tr *model.Track, at int, hovered bool) {
		playing := cur != nil && sameSong(cur, tr)
		selected := batch && a.chosenAt(tr, at)
		length, timeInk := clock(tr.Length()), p.muted
		// The card is where no row stands: at the place it would take.
		held := d.moving() && at == d.slot
		if held && len(d.ids) > 1 {
			// How many its card stands for.
			length, timeInk = fmt.Sprintf("%d 首", len(d.ids)), p.accent
		}
		ui.Box(c).Width(26).Center().Children(func() {
			if ordering && !selected && !hovered {
				ui.Textf(c, "%d", at+1).FontSize(13).FontFeatures("tnum").TextColor(p.muted)
				return
			}
			if batch {
				a.batchCheck(c, selected)
				return
			}
			if playing {
				a.nowPlayingBars(c)
				return
			}
			a.indexOrPlay(c, row, at+1, hovered && tr.Playable(), p.text, p.muted)
		})
		if covers {
			cov := a.trackCover(c, tr, 96, 38, 8)
			if a.motion == motionFull {
				grown := float32(1)
				if hovered {
					grown = 1.08
				}
				cov.AnimatePose(ui.Pose{Scale: grown}, ui.Snappy)
			}
		}
		ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
			name := p.text
			if playing {
				name = p.playingInk()
			}
			spans := []ui.Span{{Text: tr.Name, Weight: 600, Color: name}}
			titleTip := tr.Name
			if len(tr.Alias) > 0 {
				spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Color: p.faint})
				titleTip += "（" + tr.Alias[0] + "）"
			}
			ui.RichText(c, spans...).FontSize(14).SingleLine().Tooltip(titleTip)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if tr.Explicit() {
					explicitBadge(c, p.muted, p.bg, 13)
				}
				if a.route.page == pageSearch && a.isSearchOriginal(tr) {
					originalBadge(c, p.muted)
				}
				artists := tr.ArtistNames()
				if batch {
					artEl := ui.Text(c, artists).FontSize(12.5).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
					if artists != "" {
						artEl.Tooltip(artists)
					}
				} else {
					artEl := a.artistLinks(c, tr, p.muted, p.text).FontSize(12.5).SingleLine().Shrink(1).MinWidth(0)
					if artists != "" {
						artEl.Tooltip(artists)
					}
				}
				if len(tr.Candidates) > 0 {
					candidate := tr.Candidates[0]
					for _, v := range tr.Candidates {
						if v.SourceID == tr.PinnedSource {
							candidate = v
						}
					}
					srcLabel := a.pl.CustomSources.Load().Name(candidate.SourceID)
					if srcLabel == "" && a.route.page == pagePlaylist && a.trackSourceMissing(*tr) {
						srcLabel = "来源未启用或已移除"
					}
					var tagParts []string
					if codec := strings.ToUpper(strings.TrimSpace(candidate.Codec)); codec != "" {
						tagParts = append(tagParts, codec)
					}
					if len(tr.Candidates) > 1 {
						tagParts = append(tagParts, fmt.Sprintf("+%d", len(tr.Candidates)-1))
					}
					metaTag := strings.Join(tagParts, " ")
					if srcLabel != "" {
						text := srcLabel
						if artists != "" {
							text = "· " + srcLabel
						}
						ui.Text(c, text).MaxWidth(120).FontSize(11.5).TextColor(statusInk(p.text)).SingleLine().Shrink(1).MinWidth(0).Tooltip(candidate.Attribution)
					}
					if metaTag != "" {
						ui.Text(c, metaTag).FontSize(10.5).FontWeight(600).TextColor(p.muted).Background(p.hover).Padding(1, 5).Radius(4).SingleLine().Shrink(0).Tooltip(candidate.Attribution)
					}
				} else if a.route.page == pagePlaylist && a.trackSourceMissing(*tr) {
					ui.Text(c, "本机缺少文件或来源").MaxWidth(140).FontSize(11.5).TextColor(statusInk(p.text)).SingleLine().Shrink(1).MinWidth(0)
				}
				if tight {
					ui.Text(c, length).FontSize(12.5).FontFeatures("tnum").TextColor(timeInk).SingleLine().Shrink(0)
				}
			})
		})
		if wide {
			// As quiet as the artists under the title, a column of the
			// list rather than a word floating in it; brighter as the row
			// is looked at.
			shade := p.muted.Alpha(0.85)
			if hovered {
				shade = p.text.Alpha(0.85)
			}
			shade = a.animColor(row, "album-ink", shade)
			album := ui.RichText(c.Key("album-column")).Grow(2).Basis(0).MinWidth(0).FontSize(12.5).TextColor(shade).SingleLine()
			if tr.Album.Name != "" {
				album.Tooltip(tr.Album.Name)
			}
			album.Children(func() {
				ui.Text(c, tr.Album.Name)
			})
		}
		// Keep a steady fixed-width slot for hover actions before the heart so
		// hovering a row never shifts the title or album columns horizontally.
		if actsFit {
			showActs := hovered || a.rowActsHeld(tr)
			ui.Row(c.Key("row-acts-slot")).Width(rowActsW + 10).Height(32).Shrink(0).AlignItems(ui.Center).Justify(ui.End).Children(func() {
				if showActs {
					a.rowActs(c, tr, pid)
				}
			})
		}
		// A liked song's heart shows; the others' as the pointer is on them.
		if !batch {
			ui.Box(c.Key("row-heart")).Size(32, 32).Center().Children(func() {
				if !heartless(tr) && (a.isLiked(tr) || hovered) {
					a.likeButton(c.Key("like"), tr, 15, p.muted)
				}
			})
		}
		if !tight {
			ui.Text(c, length).FontSize(12.5).FontFeatures("tnum").TextColor(timeInk).Width(44).TextAlign(ui.End)
		}
		if ordering {
			songGrip(c, p, hovered || held)
		}
	}
	rowAt := func(i int) {
		if i == 0 {
			// An album opening or closing: the head comes in with the rows.
			head := ui.Column(c.Key(listView{album: a.plView.album}))
			a.albumHeadIn(c, head)
			head.Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(items) {
			footer[i-len(items)-1](c)
			return
		}
		slot := i - 1
		i = items[slot]
		if i < 0 {
			a.albumTitle(c, groups[-1-i], -1-i == 0)
			return
		}
		tr := &tracks[i]
		playing := cur != nil && sameSong(cur, tr)
		selected := batch && a.chosenAt(tr, i)
		row := actionBase(c.Key(tr.ID)).Height(54).PaddingX(pad).Gap(gap).Radius(14).AlignItems(ui.Center).Label(tr.Name)
		shift := float32(0)
		if moveRows {
			shift = a.trackRowShift(row, positions[slot], float32(d.part(i)*songRowH))
		}
		if own != nil {
			d.noteRow(row, i)
		}
		if !batch {
			a.songContext(row, tr, pid)
		}
		hovered := row.Hovered() && !d.on
		focused := row.FocusVisible() && !d.on
		active := hovered || focused
		switch {
		case d.moving():
			row.Cursor(ui.CursorGrabbing)
		case ordering:
			row.Cursor(ui.CursorGrab)
		}
		// Its menu open, the row keeps its hover, as on macOS.
		held := active || a.menuHeld(row) || a.rowActsHeld(tr)
		a.trackRowBuilt(tr, held)
		bg := ui.Transparent
		switch {
		case selected:
			bg = p.accent.Alpha(0.14)
		case playing:
			bg = p.accent.Alpha(0.09)
		case held:
			bg = p.hover
			if tint, ok := a.rowTint(tr.Album.PicURL); ok {
				bg = tint.Alpha(0.16)
			}
		}
		row.Background(a.animColor(row, "bg", bg))
		if playing && !batch {
			a.rowGlow(row)
		}
		shown := a.rowIn(c, i)
		if shown < 1 {
			shift += 10 * (1 - shown)
		}
		if shift != 0 {
			row.Translate(0, shift)
		}
		if !tr.Playable() {
			shown *= 0.75
		}
		if own != nil {
			along := b2f(d.goesAlong(i))
			if a.motion != motionOff {
				along = row.AnimateTo("along", along, motionHover)
			}
			shown *= 1 - 0.65*along
		}
		if d.on && own != nil && i == d.from {
			// Its card shows it.
			shown = 0
		}
		if shown < 1 {
			row.Opacity(shown)
		}
		if !batch && a.route.page == pagePlaylist && a.listFiltered() && a.plView.album == "" {
			row.Tooltip("从此处接着播放原歌单")
		}
		a.pressPose(row, 0.99)
		row.Children(func() { cells(c, row, tr, i+d.part(i), active) })
		if row.Clicked() {
			switch {
			case batch:
				a.clickBatch(tracks, i, row.ClickModifiers())
			case tr.Playable() && a.route.page == pageSearch:
				// A song searched for joins what plays, after the one
				// playing, rather than the results replacing the queue.
				a.markCloudExtraDirty("queue")
				a.pl.PlayNow(*tr)
			case tr.Playable():
				a.playPicked(a.queueShown(tracks, i))
			default:
				// An unavailable track may have become playable.
				search := a.route.page == pageSearch
				queue, at := a.queueShown(tracks, i)
				a.playGrey(tracks, i, func() {
					if search {
						a.markCloudExtraDirty("queue")
						a.pl.PlayNow(tracks[i])
					} else {
						queue[at] = tracks[i] // as it is now
						a.playPicked(queue, at)
					}
				})
			}
		}
	}
	// Come back to, the list shows where it was left, once its rows are
	// there again (nav_keep.go).
	if r := a.keepRow; r > 0 && r < rows {
		a.trackList.ScrollTo(r, ui.Start)
		a.keepRow = 0
	}
	// The header stays as the rows under it switch between the songs and
	// the grid, those coming sliding in from the side of their button.
	// A song leaving shows as it was, among the rows (list_leave.go).
	for _, l := range leaving {
		g := l.item.(trackGhost)
		l.draw = func(c *ui.Context) {
			bg := ui.Transparent
			if g.held {
				bg = p.hover
			}
			row := ui.Row(c).Height(songRowH).PaddingX(pad).Gap(gap).Radius(14).AlignItems(ui.Center).Background(bg)
			row.Children(func() { cells(c, row, &g.track, g.at, g.held) })
		}
	}
	if k := a.trackList.Key; k != nil && len(leaving) > 0 {
		a.trackList.Key = func(n int) any { return leaveKeyOf(leaving, n, k) }
	}
	now := c.Now()
	list := ui.List(c.Key(a.route), &a.trackList, rows+len(leaving), func(n int) {
		i, gone := leaveRow(leaving, n)
		if gone != nil {
			a.leaveGhost(c, leaving, gone, 0)
			return
		}
		if i == 0 {
			rowAt(0)
			return
		}
		view := ui.Column(c.Key(listView{grid, a.plView.album}))
		if y := a.leaveShift(leaving, i, 0, now); y > 0 {
			view.Translate(0, y)
		}
		a.slideIn(c, view, grid)
		view.Children(func() {
			if !grid {
				rowAt(i)
				return
			}
			if i == rows-1 {
				defer a.endMark(c)
			}
			if i > lines {
				footer[i-lines-1](c)
				return
			}
			a.albumGridLine(c, i-1, cols, groups, tracks)
		})
	}).Grow(1).Padding(top+pageGap, right, listBottom+32, left).ScrollbarInsets(top, 0, listBottom, 0)
	if a.pageBacked() && !a.settings.TopVeil && a.underTop {
		list.Effect(scrollEdgeFade{topClear: max(0, top-10), depth: 26, top: 1})
	}
	// Only while it glides (listFloats): kept always, the offset it wrote
	// put the list a pixel off its rows where it was built again, as Now
	// Playing closed over it. A glide starts from where the list shows.
	if a.listScroll.Scrolling() {
		list.TrackScroll(&a.listScroll)
	}
	a.listBox = list.LayoutBounds()
	a.listFloats(c, listBottom, grid)
	a.orderGlides(c, top)
	a.songCard(c, own, top, h-listBottom, func(c *ui.Context, card ui.Element, tr *model.Track, at int, lift float32) {
		// The row it comes to be, chosen or playing, shows as its pane goes.
		rest := float32(0)
		switch {
		case batch && a.chosenAt(tr, at):
			rest = 0.14
		case cur != nil && sameSong(cur, tr):
			rest = 0.09
		}
		ui.Row(c.Key("cells")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PaddingX(pad).Gap(gap).AlignItems(ui.Center).
			Radius(14).Background(p.accent.Alpha(rest * (1 - lift))).Children(func() { cells(c, card, tr, at, false) })
	})
}

// listView keys the rows of a list apart as songs or as a grid of albums,
// and as the songs of an album opened.
type listView struct {
	grid  bool
	album string // the album opened (ui_album_open.go), or ""
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
