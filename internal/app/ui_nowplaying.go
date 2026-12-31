package app

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/lyrics/motion"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

var white = ui.RGB(255, 255, 255)

// npSettle is how long Now Playing takes to come or go, its spring at rest.
const npSettle = 640 * time.Millisecond

// npTextStart is when the playback controls and lyrics begin to appear.
const npTextStart = 0.45

// npPageBackground fades out what the transparent view still shows through
// before the page is unmounted, and fades it back after it is built again.
func npPageBackground(progress float32) float32 {
	return 1 - easeRange(progress, 0.52, 1)
}

// How Now Playing opens and closes. They end at rest rather than settling as
// a spring does, for what flies to land with nothing left of its speed, and
// closing starts gently, or it would cross the handover in a couple of frames.
var (
	npOpening = ui.Animation{Duration: 580 * time.Millisecond, Ease: ui.CubicBezier(0.32, 0.72, 0, 1)}
	npClosing = ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.CubicBezier(0.42, 0, 0.12, 1)}
)

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
func (a *app) npState(c *ui.Context) (open, settled bool) {
	open = a.nowPlaying && a.pl.Current() != nil
	now := c.Now()
	if open != a.npOpen {
		a.npOpen, a.npChangedAt = open, now
		// The window buttons light over its dark backdrop, and as the
		// theme over the pages (non-Windows with native window buttons).
		if a.win != nil && runtime.GOOS != "windows" {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
	}
	remaining := npSettle - now.Sub(a.npChangedAt)
	if remaining > 0 {
		// Each build must ask again. Another redraw during the transition
		// can replace the previous timer before the backdrop is released.
		c.After(remaining)
	}
	return open, remaining <= 0
}

// npProgress is shared by the playback view and the page beneath it, so
// their handover stays in sync even if the animation reverses midway.
func (a *app) npProgress(root ui.Element, open bool) float32 {
	to, move := float32(0), npClosing
	if open {
		to, move = 1, npOpening
	}
	if a.motion == motionOff || a.pl.Current() == nil {
		return to
	}
	return clamp01(root.AnimateTo("now-playing", to, move))
}

// nowPlayingLayer holds Now Playing over the whole window, growing out of
// the player bar as it opens and folding back into it as it closes: the
// bar's shape opens up to the window, showing the view through it, the view
// staying put where it is at full size, so that nothing in it stretches.
func (a *app) nowPlayingLayer(c *ui.Context, open, settled bool) {
	w, h := c.Size()
	// The player measures the analysis only while its pane shows.
	player.SetAnalyzing(open && a.npPane == paneAnalysis)
	if !open || a.npPane != paneAnalysis {
		// Shown again, its sleeve is there already, not coming in.
		a.an.sleeveTrack = 0
	}
	k := a.npK
	dim := 0.4 * k
	if a.settings.GlobalGlass {
		dim *= npPageBackground(k)
	}
	if dim > 0.001 {
		ui.Box(c.Key("now-playing-dim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
			Background(ui.RGB(0, 0, 0)).Opacity(dim)
	}
	layer := ui.Box(c.Key("now-playing-layer")).Absolute()
	if !open && settled || a.pl.Current() == nil {
		// Closed: nothing to paint or click.
		if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
			a.releaseSoon()
		}
		a.backdropCache = backdropCache{}
		layer.Top(0).Left(0).Right(0).Bottom(0).Invisible()
		a.queueAt, a.wallState.track, a.wallState.find = -1, 0, wallFind{}
		a.npK = 0
		return
	}
	if !open {
		// On its way out, the window under it takes the clicks.
		layer.PassThrough()
	}
	from := a.barBox
	if from.W <= 0 {
		from = ui.Rect{Y: h - playerBarHeight, W: w, H: playerBarHeight}
	}
	r := lerpRect(from, ui.Rect{W: w, H: h}, k)
	layer.Left(r.X).Top(r.Y).Width(r.W).Height(r.H)
	if k < 1 {
		layer.Clip()
	}
	layer.Children(func() {
		full := ui.Box(c.Key("now-playing-full")).Absolute().Left(-r.X).Top(-r.Y).Size(w, h)
		if k < 1 {
			full.Effect(nowPlayingReveal{rect: r, radius: from.H / 2 * (1 - k)})
		}
		full.Children(func() {
			a.nowPlayingView(c)
			// Over the view, not in it: they don't fade with it, for what they
			// take over from in the bar has left.
			a.flights(c, a.pl.Current(), k)
		})
	})
}

// Round the composite in one draw. Clipping the subtree itself makes each
// transformed child share a changing clip mask the size of the reveal.
// The composite has the window's fixed size throughout the transition.
type nowPlayingReveal struct {
	rect   ui.Rect
	radius float32
}

func (nowPlayingReveal) EffectMargin() ui.Point { return ui.Point{} }

func (r nowPlayingReveal) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	src := ui.Rect{X: inset.X, Y: inset.Y, W: box.W * scale, H: box.H * scale}
	p.Clip(r.rect, r.radius, func() { p.ImageRegion(content, src, box, ui.ImageOptions{}) })
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView(c *ui.Context) {
	pl := a.pl
	tr := pl.Current()
	w, h := c.Size()
	art := a.art.get(coverfile.Sized(tr.Album.PicURL, 600), true)
	shown := a.npArt
	tint := ui.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)
	a.glowColor = tint.Mix(white, 0.75)
	a.npScrub.lamp = a.settings.NpLight

	root := ui.Box(c.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.Hex("#0b0b0d")).TextColor(white)
	artOpacity := float32(1)
	if a.settings.GlobalGlass && c.Vibrancy() {
		root.Background(ui.Transparent)
		artOpacity = 0.53
	}
	// The pointer is over the view whenever it is in the window.
	pointerIn := root.Hovered()
	a.npPointer = pointerIn
	calm := a.npCalmness(c, root, pointerIn)
	// The tabs and the buttons over the view show with the pointer in it,
	// unless it has been still a while.
	// A menu open from it (律动效果, the song's menu) takes the pointer out
	// of the view, over it: the controls stay while it is open, the one
	// it came from among them.
	controls := (pointerIn || a.menu.open || a.dialogsUp > 0 || a.volumeOpen || root.FocusWithin()) && !a.more.npCalm.calm
	k := a.npK
	if k < 1 {
		// The view comes in through the bar's glass, and what is on it later,
		// once there is room for it.
		root.Opacity(easeRange(k, 0, 0.3))
	}
	root.Children(func() {
		// 换景 draws a set of its own over the whole view.
		if lines, _ := a.shownLyrics(); a.sceneOn(lines) {
			a.sceneStage(c, tr, art, shown, accent)
		} else {
			a.backdrop(c, shown, tint, artOpacity)
		}

		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		body := ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() { a.nowPlayingBody(c, tr, art, accent, w, h, controls, calm) })
		if k < 1 {
			body.Opacity(easeRange(k, npTextStart, 0.95))
		}
		a.npCalmCover(c)
	})
}

func (a *app) nowPlayingBody(c *ui.Context, tr *model.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool, calm float32) {
	a.npSpot = flightSpot{radius: 14, track: white.Alpha(0.18), fill: white.Alpha(0.9), smoke: accent.Mix(white, 0.35)}
	// An episode has what it is about and its captions in place of lyrics;
	// a song, lyrics in place of those.
	switch program := !independent && tr.ProgramID != 0; {
	case independent && a.npPane == paneWall:
		a.npPane = a.lyricsPaneChosen()
	case program && (a.npPane == paneWall || a.npPane == paneAnalysis):
		a.npPane = paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	}
	if a.npPane != paneQueue {
		a.queueAt = -1
	}
	if a.npPane != paneWall {
		a.wallState.track, a.wallState.find = 0, wallFind{}
	}
	{
		// The top strip drags the window; the chevron closes the view,
		// showing only while the pointer is in the window, as the pane tabs do.
		// In full screen there is no window to drag.
		strip := ui.Row(c).Height(topBar(c)).Justify(ui.Center).AlignItems(ui.Center)
		if !a.isNpFull() {
			strip.DragWindow()
		}
		groupClose := runtime.GOOS == "linux"
		if !groupClose {
			strip.Children(func() { a.npCloseButton(c, pointerIn) })
		}
		a.npTopButtons(c, pointerIn, groupClose)
		if a.npPane == paneStage {
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			// Calm, all but the lyrics and the progress fade away, as on
			// the lyrics.
			tabs := npTabsRow(c, w)
			npFade(a.npReveal(tabs, pointerIn), npCalmFade(calm)).Children(func() {
				a.paneTabs(c, tabs)
				a.stageStyleButton(c)
			})
			a.stage(c, tr, accent)
			a.stageBar(c, tr, art, accent, calm)
			return
		}
		if a.npPane == paneAnalysis {
			// The analysis takes the whole view too.
			tabs := npTabsRow(c, w)
			npFade(a.npReveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(c, tabs) })
			a.analysisPane(c, tr, art, accent, w, h, pointerIn, calm)
			return
		}
		if a.npPane == paneWall {
			// The wall takes the whole view too, under the song playing.
			a.wallPane(c, tr, art, accent, w, h, pointerIn)
			return
		}
		// On a small work area at high zoom even the minimum cover column
		// can leave no room for the queue, or push the tools off the foot.
		if h < 420 || w < 740 && h < 600 {
			a.more.npPortrait = false
			tabs := npTabsRow(c, w)
			npFade(a.npReveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(c, tabs); a.lyricMotionButton(c) })
			ui.Column(c.Key("np-compact")).Grow(1).MinHeight(0).Padding(npTabsHeight+4, 14, 4, 14).Children(func() {
				a.npCompactControls(c, tr, art, accent, calm)
				a.more.npPaneW = w - 28
				var tools lyricToolSet
				ui.Column(c.Key("pane")).Grow(1).MinHeight(0).Basis(0).Clip().Children(func() {
					tools = a.npPaneBody(c, tr, h)
				})
				if tools != lyricToolsNone {
					ui.Box(c.Key("tools")).Height(40).Children(func() {
						if calm < 0.5 {
							a.lyricTools(c, tr.ID, ui.Rect{Y: 4, W: w - 28}, tools)
						}
					})
				}
			})
			return
		}
		if a.npPortraitView(w, h) {
			// Tall, the cover and the controls go over the lyrics (#74).
			tabs := npTabsRow(c, w)
			npFade(a.npReveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(c, tabs); a.lyricMotionButton(c) })
			a.npPortrait(c, tr, art, accent, w, h, calm)
			return
		}

		// Keep the geometry stable as the controls fade.
		cs := &a.more.npCalm
		infoH, under := cs.infoH, cs.under
		if infoH <= 0 {
			infoH = 52
		}
		if under <= 0 {
			under = npRestGuess - 80
		}
		bar := topBar(c)
		big := func(room, under float32) float32 {
			return min(npSideMax(w), room-npTitleGap-infoH-under)
		}
		coverA := big(h-bar-npRowFoot-2*(npTabsHeight+npTabsGap), under)
		// With some slack, for a window resized about the threshold not to
		// go between the two at every step.
		card := func(cover float32, was bool) bool {
			if was {
				return cover < npCardCover+npCardSlack
			}
			return cover < npCardCover
		}
		cardA := card(coverA, cs.cardA)
		cs.cardA = cardA
		cardS := max(72, min(112, (h-bar)*.2))
		side := float32(npSideLeast)
		if !cardA {
			side = max(side, coverA)
		}
		inner := side
		stacked := cardA || side < npStackWidth
		foot := float32(npRowFoot)
		padX := npSideX(w)
		a.more.npPaneW = w - 2*padX - side - npGapX(w)
		tabs := npTabsRow(c, w)
		npFade(a.npReveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(c, tabs); a.lyricMotionButton(c) })
		row := ui.Row(c.Key("np-row")).Grow(1).Padding(0, padX, foot, padX).Gap(npGapX(w)).AlignItems(ui.Stretch)
		row.Children(func() {
			var coverTop float32
			var volume ui.Element
			col := ui.Column(c.Key("np-side")).Width(inner).Justify(ui.Center).Gap(0)
			col.Children(func() {
				coverTop = ui.Box(c.Key("cover-top")).Height(0).LayoutBounds().Y
				titleSize := float32(22)
				if cardA {
					titleSize = 19
				}
				var infoEl ui.Element
				info := func() { a.npInfo(c, tr, titleSize) }
				actions := func(size float32) { a.npActions(c, tr, size) }
				switch {
				case cardA:
					ui.Row(c.Key("np-card")).Width(inner).Gap(16).AlignItems(ui.Center).Children(func() {
						a.npCover(c, tr, art, cardS)
						infoEl = ui.Column(c.Key("np-info")).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(info)
					})
				default:
					a.npCover(c, tr, art, coverA)
					if stacked {
						infoEl = ui.Column(c.Key("np-info")).Margin(npTitleGap, 0, 0, 0).Gap(4).Children(info)
					}
				}
				if stacked {
					gap := float32(6)
					if cardA {
						gap = 14
					}
					// The heart and playlist button at the left, the menu at the
					// right, as under a song in a list. They fade in calm mode.
					a.npFold(c, "np-actions", calm, func() {
						ui.Row(c.Key("np-actions")).Padding(gap, 0, 10, 0).Margin(0, -6, 0, -6).Gap(14).AlignItems(ui.Center).Children(func() {
							actions(20)
							ui.Spacer(c)
							a.songMenu(c.Key("more"), tr, 20, white.Alpha(0.7))
						})
					})
				} else {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(npTitleGap+8, 0, 18, 0).Children(func() {
						infoEl = ui.Column(c.Key("np-info")).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(info)
						npFade(ui.Row(c.Key("np-actions")).Gap(8).AlignItems(ui.Center), npCalmFade(calm)).Children(func() {
							actions(22)
							a.songMenu(c.Key("more"), tr, 22, white.Alpha(0.7)).Margin(0, -8, 0, 0)
						})
					})
				}
				volume = a.npControls(c, tr, accent, calm)
				// How tall what is under the cover came out, for the cover's
				// size in the next frame.
				// How tall what plays and what goes under it came out awake,
				// for the cover's sizes in the next frame.
				end := ui.Box(c.Key("np-end")).Height(0).LayoutBounds().Y
				if ib, cv := infoEl.LayoutBounds(), a.npSpot.cover; calm == 0 && ib.H > 0 && cv.H > 0 && end > 0 {
					got := end - max(ib.Y+ib.H, cv.Y+cv.H)
					if math.Abs(float64(ib.H-cs.infoH)) > 0.5 || math.Abs(float64(got-cs.under)) > 0.5 {
						cs.infoH, cs.under = ib.H, got
						c.AnimationFrame()
					}
				}
			})
			// The rest of the column's room, for the lyrics to stay put.
			ui.Box(c.Key("np-side-room")).Width(side-inner).Margin(0, -npGapX(w), 0, 0)
			tools := lyricToolsNone

			pane := ui.Column(c.Key("pane")).Grow(1).Basis(0).MinWidth(0)
			pane.Children(func() {
				// The pane starts level with the cover beside it, but below the
				// tabs, which start level with the pane's top: they come and go
				// with the pointer, so they sit out of the flow, never over it.
				b := pane.LayoutBounds()
				// It stays put as the view calms: the lyrics would slide.
				switch {
				case b.H <= 0 || coverTop <= 0:
					c.AnimationFrame() // not laid out yet: the next frame places it
				case calm == 0:
					if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop {
						a.npPaneTop = top
						c.AnimationFrame()
					}
				}
				// Calm, it keeps where it was and asks for nothing: it asked
				// for a frame each frame, at the display's rate for as long as
				// the view was calm, and every glass over it blurred anew.
				// Eased: going over to the card or back moves the cover's top,
				// which the lyrics would follow in one jump.
				paneTop := a.npPaneTop
				if a.motion != motionOff {
					paneTop = pane.AnimateTo("pane-top", a.npPaneTop, ui.Animation{Duration: 300 * time.Millisecond, Ease: motionEase})
				}
				ui.Box(c).Height(paneTop)
				tools = a.npPaneBody(c, tr, h)
			})
			// The lyrics' tools go under the volume, in the room the column
			// leaves at its foot: out of its flow, which moves nothing in it.
			if tools != lyricToolsNone && calm < 0.5 {
				r, s, v := row.LayoutBounds(), col.LayoutBounds(), volume.LayoutBounds()
				if v.H == 0 {
					c.AnimationFrame() // not laid out yet: the next frame places them
					return
				}
				a.lyricTools(c, tr.ID, ui.Rect{X: s.X - r.X, Y: v.Y + v.H - r.Y + 12, W: s.W}, tools)
			}
		})
	}
}

// Now Playing grows with its window rather than keeping to a column in the
// middle of it: in a wide window the room beside the cover's column, the
// gap after it, the cover and the lyrics' type all grow, so that the
// lyrics, still set from the left, take the width rather than leaving its
// right empty. Past npMaxWidth the two keep together in the middle.

// npMaxWidth is how wide the cover's column and the pane beside it go, at
// most.
const npMaxWidth = 1680

// npSideX is how far in from the sides of a view w wide the cover's column
// and the pane are: a share of the width, at least 72.
func npSideX(w float32) float32 {
	return max(72, w*0.075, (w-npMaxWidth)/2)
}

// npGapX is the room between the cover's column and the pane.
func npGapX(w float32) float32 {
	return max(64, min(136, w*0.055))
}

// npSideMax is how large the cover goes in a view w wide, room allowing.
func npSideMax(w float32) float32 {
	return min(w*0.34, 540)
}

// npLyricGrow is how much larger than at its usual size the lyrics are set
// in a pane paneW wide: none up to 640, at most a quarter more.
func npLyricGrow(paneW float32) float32 {
	return max(1, min(1.25, 1+(paneW-640)/1600))
}

// npLyricEdge is how far from the lyrics pane's top and foot their lines
// fade out.
const npLyricEdge = 72

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

const (
	npTabsGap = 16 // between the tabs and the cover under them, at least
	npRowFoot = 44 // under the cover's column, for the lyrics' tools
	// npCalmFoot is kept under the column calm: with none, a wide window
	// at its least height grew the cover until the progress touched its
	// foot, half out of sight (the user, 1.3.3-test.1).
	npCalmFoot   = 28
	npRestGuess  = 270 // what goes under the cover, before it is laid out
	npCoverLeast = 96  // the cover's least size, in the shortest window
	npSideLeast  = 280 // how narrow the cover's column goes
	// npStackWidth is the column's width under which the heart
	// and menu go under the title rather than beside it.
	npStackWidth = 380
	// npCardCover is how large the cover must come out over the title;
	// smaller, it goes beside it (the card).
	npCardCover = 150
	npCardSlack = 16 // how much larger it must be to leave the card
	npTitleGap  = 28 // between the cover and the title under it
)

// npPaneBody fills Now Playing's pane with the one chosen, and says which of
// the lyrics' tools it has use for.
func (a *app) npPaneBody(c *ui.Context, tr *model.Track, h float32) lyricToolSet {
	switch a.npPane {
	case paneLyrics:
		return a.lyricsPane(c, tr, h)
	case paneProgram:
		a.programPane(c, tr)
	case paneCaptions:
		a.captionsPane(c, tr, h)
	default:
		a.queuePane(c)
	}
	return lyricToolsNone
}

// npInfo is what plays, under or beside the cover: the title, and the
// singers under it.
func (a *app) npInfo(c *ui.Context, tr *model.Track, titleSize float32) {

	line, title := a.marqueeLine(c, "np-title", tr.Name, titleSize, 700, -0.3)
	line.Tooltip(tr.Name)
	a.npSpot.title = title.LayoutBounds()
	// Match fly-title's grayscale glyph coverage so landing on Windows
	// does not snap from grayscale AA to ClearType RGB subpixel fringes
	// after the opening motion finishes.
	title.Translate(-1e-4, 0)
	if a.npTitleFlying() {
		title.Opacity(0)
	}
	subTip := tr.ArtistNames()
	if tr.Album.Name != "" {
		if subTip != "" {
			subTip += " — " + tr.Album.Name
		} else {
			subTip = tr.Album.Name
		}
	}
	if !tr.Explicit() {
		art := a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(15).SingleLine()
		if subTip != "" {
			art.Tooltip(subTip)
		}
		return
	}
	// Its E before the singers (#87), not by the title, which flies.
	ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
		explicitBadge(c, white.Alpha(0.6), ui.RGB(28, 28, 32), 14)
		art := a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(15).SingleLine().Shrink(1).MinWidth(0)
		if subTip != "" {
			art.Tooltip(subTip)
		}
	})
}

// npActions puts the heart and playlist button by what plays.
func (a *app) npActions(c *ui.Context, tr *model.Track, size float32) {
	a.likeButton(c.Key("like"), tr, size, white.Alpha(0.7))
	a.npAddButton(c, tr, size, white.Alpha(0.7))
}

// npControls are the progress, the times by it, play and the volume, under
// what plays; calm, all but the progress fold up. It returns the volume's
// row, which the lyrics' tools go under.
func (a *app) npControls(c *ui.Context, tr *model.Track, accent ui.Color, calm float32) ui.Element {
	pl := a.pl
	var volume ui.Element
	scrub := a.scrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
	a.npSpot.scrub = scrub.LayoutBounds()
	a.flown(scrub)
	// As tall with the quality's badge as without it: the badge goes
	// while the next song loads, and the column would move with it.
	a.npFold(c, "np-times", calm, func() {
		ui.Row(c).Height(16).AlignItems(ui.Center).Children(func() {
			pos := a.scrubPos(&a.npScrub)
			ui.Text(c, clock(pos)).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			ui.Spacer(c)
			if tr.ProgramID != 0 {
				// An episode's speed, where a song shows its quality.
				a.speedButton(c)
			} else {
				a.qualityBadge(c)
			}
			ui.Spacer(c)
			status := "-" + clock(max(0, pl.Duration()-pos))
			if pl.Loading() {
				status = "正在缓冲…"
			}
			ui.Text(c, status).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
		})
	})
	// Calm, the controls fold up, play too: what plays is all
	// there is to see.
	a.npFold(c, "np-transport", calm, func() {
		ui.Box(c).Padding(14, 0, 18, 0).Children(func() {
			a.playFlies = a.flown
			a.transport(c, white, white.Alpha(0.45), accent, 28)
			a.playFlies = nil
			a.npSpot.play = a.playSpot
		})
	})
	a.npFold(c, "np-volume", calm, func() {
		volume = ui.Row(c.Key("np-volume-row")).Justify(ui.Center).Children(func() {
			a.npVolume(c, 28, white.Alpha(0.7), white.Alpha(0.18), white.Alpha(0.5))
		})
	})
	return volume
}

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left.
func npTabsRow(c *ui.Context, w float32) ui.Element {
	left := npSideX(w)
	if w < 740 {
		left = 14
	}
	return ui.Row(c.Key("tabs")).Absolute().Top(topBar(c)).Left(left).Height(npTabsHeight).Gap(6).AlignItems(ui.Center)
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown bool) ui.Element {
	pose := ui.Pose{Fade: 1}
	if shown {
		pose = ui.Pose{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
}

func (a *app) npReveal(e ui.Element, shown bool) ui.Element {
	if a.motion == motionOff {
		if !shown {
			e.Opacity(0)
		}
		return e
	}
	return reveal(e, shown)
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneProgram
	paneCaptions
	paneWall
	paneAnalysis
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	if tr := a.pl.Current(); !independent && tr != nil && tr.ProgramID != 0 {
		tabs := []npTab{{paneProgram, "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, "字幕"})
		}
		return append(tabs, npTab{paneQueue, "播放队列"})
	}
	tabs := []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneAnalysis, "分析"}, {paneQueue, "播放队列"}}
	if independent {
		return tabs
	}
	tabs = append(tabs, npTab{paneWall, "选歌"})
	return tabs
}

// paneTabs fills row with the tabs of Now Playing, a pill sliding under them
// to the one chosen, which it finds laid out in the frame before.
func (a *app) paneTabs(c *ui.Context, row ui.Element) {
	x, w, h := a.npPill.X, a.npPill.W, a.npPill.H
	switch a.motion {
	case motionFull:
		move := ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12}}
		x, w = row.AnimateTo("pill-x", a.npPill.X, move), row.AnimateTo("pill-w", a.npPill.W, move)
	case motionLite:
		x, w = row.AnimateTo("pill-x", a.npPill.X, motionHover), row.AnimateTo("pill-w", a.npPill.W, motionHover)
	}
	// Drawn on the row, under the tabs: over them, it would bend their words.
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if w <= 0 {
			return
		}
		pill := ui.Rect{X: r.X + x, Y: r.Y + (r.H-h)/2, W: w, H: h}
		p.Fill(pill, white.Alpha(0.14), h/2)
	})
	for _, t := range a.npTabs() {
		tab := a.paneTab(c, t.pane, t.label)
		if t.pane == a.npPane {
			b, r := tab.LayoutBounds(), row.LayoutBounds()
			if at := (ui.Rect{X: b.X - r.X, W: b.W, H: b.H}); at != a.npPill && b.W > 0 {
				a.npPill = at
				c.AnimationFrame()
			}
		}
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// qualityTier uses the decoded sample rate and bit depth to distinguish
// Hi-Res audio from ordinary lossless streams.
func qualityTier(st *model.Stream, rate, bits int) (string, ui.Color) {
	if st == nil {
		return "", ui.Color{}
	}
	switch {
	case st.Level == "hires" || bits == 1:
		return "Hi-Res", ui.Hex("#ffb86b")
	case !model.Lossless(st.Level) || rate <= 0:
		return "", ui.Color{}
	case bits >= 24 || rate > 48000:
		return "Hi-Res", ui.Hex("#ffb86b")
	}
	return "无损", ui.Hex("#f5d58a")
}

// qualityBadge marks a lossless or Hi-Res stream, as it plays. It
// is as tall as the row of times it sits in: taller, its top was cut off
// as the row folded open again after Now Playing calmed (1.4.1-test.10).
func (a *app) qualityBadge(c *ui.Context) {
	rate, bits := a.pl.SourceFormat()
	label, ink := qualityTier(a.pl.Stream(), rate, bits)
	if label == "" {
		return
	}
	tip := label
	if rate > 0 {
		rateStr := fmt.Sprintf("%.1f kHz", float64(rate)/1000)
		if rate%1000 == 0 {
			rateStr = fmt.Sprintf("%d kHz", rate/1000)
		}
		if bits > 0 {
			tip = fmt.Sprintf("%s · %d bit / %s", label, bits, rateStr)
		} else {
			tip = fmt.Sprintf("%s · %s", label, rateStr)
		}
	}
	ui.Box(c.Key("quality-badge")).Height(16).Padding(0, 6).Radius(4).Center().Border(1, ink.Alpha(0.55)).
		Label("音质：" + label).Tooltip(tip).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(700).LetterSpacing(0.4).TextColor(ink).SingleLine()
	})
}

// Keep two stable rows above the full-width pane. Reuse the cover gestures,
// track actions and transport from the regular player.
func (a *app) npCompactControls(c *ui.Context, tr *model.Track, art *artwork, accent ui.Color, calm float32) {
	a.tickTimes(c)
	dim := white.Alpha(0.7)
	ui.Row(c.Key("song")).Height(44).Gap(6).AlignItems(ui.Center).Children(func() {
		a.npCover(c, tr, art, 42)
		ui.Column(c.Key("info")).Grow(1).MinWidth(0).Children(func() { a.npInfo(c, tr, 16) })
		npFade(ui.Row(c.Key("actions")).Gap(4).AlignItems(ui.Center), npCalmFade(calm)).Children(func() {
			if tr.ProgramID != 0 {
				a.speedButton(c)
			} else {
				a.qualityBadge(c)
			}
			a.npActions(c, tr, 16)
			a.songMenu(c.Key("more"), tr, 16, dim)
			a.volumeButtonOn(c, dim, 16, true)
		})
	})
	ui.Row(c.Key("controls")).Height(40).Gap(6).AlignItems(ui.Center).Children(func() {
		npFade(ui.Row(c.Key("transport")), npCalmFade(calm)).Children(func() {
			a.playFlies = a.flown
			a.transport(c, white, dim, accent, 18)
			a.playFlies = nil
			a.npSpot.play = a.playSpot
		})
		ui.Text(c, clock(a.scrubPos(&a.npScrub))).FontSize(11).FontFeatures("tnum").TextColor(dim)
		scrub := a.scrubber(c.Key("np-scrub"), &a.npScrub, a.npSpot.track, a.npSpot.fill, 16, a.npSpot.smoke).Grow(1)
		a.npSpot.scrub = scrub.LayoutBounds()
		a.flown(scrub)
		status := "-" + clock(max(0, a.pl.Duration()-a.scrubPos(&a.npScrub)))
		if a.pl.Loading() {
			status = "正在缓冲…"
		}
		ui.Text(c, status).FontSize(11).FontFeatures("tnum").TextColor(dim)
	})
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(c *ui.Context, tr *model.Track, art *artwork, accent ui.Color, calm float32) {
	if w, _ := c.Size(); w < 740 {
		ui.Column(c.Key("stage-compact")).Padding(0, 14, 4, 14).Children(func() { a.npCompactControls(c, tr, art, accent, calm) })
		return
	}
	a.tickTimes(c)
	pl := a.pl
	ui.Column(c).Padding(0, 48, 28, 48).Gap(10).Children(func() {
		a.scrubber(c.Key("stage-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		// Calm, what plays and the controls fade, the progress stays.
		npFade(ui.Row(c.Key("stage-controls")), npCalmFade(calm)).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
				cov := ui.Box(c.Key(tr.ID)).Size(44, 44).Radius(8).Label("律动封面")
				a.coverContext(cov, tr)
				bmp := bitmap(art)
				in := artIn(cov, bmp)
				cov.Children(func() {
					if in < 1 {
						a.drawDefaultCover(c, tr, 44, 8, 1-in)
					}
					artImage(c, bmp, 8, in)
				})
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.Name).FontSize(14).FontWeight(700).SingleLine().Tooltip(tr.Name)
					artists := tr.ArtistNames()
					artEl := a.artistLinks(c, tr, white.Alpha(0.55), white).FontSize(12).SingleLine()
					if artists != "" {
						artEl.Tooltip(artists)
					}
				})
				a.likeButton(c.Key("like"), tr, 17, white.Alpha(0.6))
				a.npAddButton(c, tr, 17, white.Alpha(0.6))
				a.songMenu(c.Key("more"), tr, 17, white.Alpha(0.6)).Margin(0, 0, 0, -10)
			})
			a.transport(c, white, white.Alpha(0.45), white, 22)
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(6).Children(func() {
				a.volumeButtonOn(c, white.Alpha(.8), 16, true)
				ui.Text(c, clock(a.scrubPos(&a.npScrub))+" / "+clock(pl.Duration())).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).SingleLine().Shrink(0)
			})
		})
	})
}

func (a *app) paneTab(c *ui.Context, i int, label string) ui.Element {
	b := actionBase(c.Key(i)).Padding(6, 14).Radius(999).Label(label)
	bg, fg := ui.Transparent, white.Alpha(0.55)
	if a.npPane == i {
		fg = white
	} else if b.Hovered() || b.FocusVisible() {
		bg = white.Alpha(0.06)
		fg = white.Alpha(0.85)
	}
	b.Background(a.animColor(b, "bg", bg))
	fg = a.animColor(b, "fg", fg)
	b.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg)
	})
	if b.Clicked() {
		a.choosePane(i)
	}
	return b
}

// lyricsPane shows the lyrics of tr, and reports which of their tools to
// show with them.
func (a *app) lyricsPane(c *ui.Context, tr *model.Track, h float32) lyricToolSet {
	pl := a.pl
	lines, loaded := a.shownLyrics()
	if len(lines) == 0 {
		if loaded && h < 420 {
			ui.Scroll(c.Key("empty-lyrics-scroll")).Grow(1).MinHeight(0).Children(func() {
				a.emptyLyricsState(c, tr, 24)
			})
			return lyricToolsNone
		}
		col := ui.Column(c).Grow(1)
		if loaded {
			col.Center()
		}
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(c, npShimmer(c))
				return
			}
			a.emptyLyricsState(c, tr, 24)
		})
		// Nothing to size or time: the settings are at the top right.
		return lyricToolsNone
	}
	if lyrics.IsPlain(lines) {
		// Tall, the lyrics have the width of the view: centered in it.
		a.plainLyrics(c, "plain-lyrics", lines, 24*a.lyricScale(), a.more.npPortrait)
		return lyricToolsPlain
	}
	if cfg := a.lyricMotionConfig(); cfg.Style != motion.Classic {
		a.motionLyrics(c, tr, lines, h, cfg)
		return lyricToolsAll
	}
	a.leaveMotion()
	shift := a.lyricShift(tr.ID)
	pos := pl.Position() + shift
	cur := lyrics.Index(lines, pos)
	// Redraw as the next line begins.
	if pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		a.lyricScroll, a.lyricGlide, a.lyricDots = ui.ScrollState{}, lyricGlide{}, lyricDots{}
	}
	beforeY := a.lyricScroll.Y
	lag := a.lyricGlide.step(c, &a.lyricScroll)

	// A short pane may have less height than the usual half-window
	// trailing space. Keep that space inside the scrollable content.
	foot := h * 0.5
	var tail func()
	if h < 420 {
		tail = func() { ui.Box(c.Key("lyrics-tail")).Height(h * 0.5) }
		foot = 0
	}
	scroll := ui.Scroll(c.Key("lyrics")).Grow(1).MinHeight(0).TrackScroll(&a.lyricScroll).Padding(0, 8, foot, 0)
	a.lyricFace(scroll)
	// The lines dissolve at the pane's edges rather than being cut there:
	// a blurred line cut in half showed as a hard seam. The perspective
	// lyrics fade the pane as a whole, through an image of it; the flat
	// ones fade each line by where it is (linesStyle.edges), which costs
	// nothing: redrawing the image each frame made resizing the window
	// stutter.
	// Tall, the drum fades its lines as they turn away, and by the pane's
	// edges as the flat ones do: through the pane's image, the lines it
	// scales were drawn about points as far below them as the pane is
	// from the window's top, and those before the one sung crowded onto it.
	drum := a.settings.LyricPerspective && a.more.npPortrait
	if a.settings.LyricPerspective && !drum {
		scroll.Effect(scrollEdgeFade{depth: 72, top: easeRange(a.lyricScroll.Y, 0, 16), bottom: 1})
	}
	st := linesStyle{size: 30 * a.lyricScale() * npLyricGrow(a.more.npPaneW), weight: 800, lineHeight: 1.25, shift: shift,
		edges: !a.settings.LyricPerspective || drum, scrolled: a.lyricScroll.Y - beforeY,
		// Tall, the flat lyrics have the width of the view under the cover:
		// set from the left, they left its right half empty. The perspective
		// ones keep to their arc, which turns about their left ends.
		center: a.more.npPortrait && !a.settings.LyricPerspective}
	if a.settings.LyricPerspective {
		st.tilt = 2 * clamp01(float32(a.settings.LyricTilt))
		if a.motion != motionOff {
			st.bounce = clamp01(float32(a.settings.LyricBounce))
		}
	}
	if box := scroll.LayoutBounds(); st.tilt > 0 && box.H > 0 && drum {
		// Tall, the lyrics go round a drum: the line sung flat and centered
		// two fifths of the way down the pane, those before and after it
		// turning away over the top and under the foot (npDrum). The arc,
		// set beside the cover, turned the whole pane about its left edge
		// and put the line sung by the window's height, a little under the
		// head: across the width, the lines slid off down to the right.
		// By the room the pane shows, under the head and over its foot: the
		// scroll's own box runs past it.
		st.focusY = max(1, min(box.H, h-npPortraitFoot-box.Y)*npDrumFocus)
		st.arcY = box.Y + st.focusY + lag + a.lyricScroll.Y - beforeY
		st.drumR = npDrumRadius(st.size, st.tilt, st.focusY)
		st.center = true
		scroll.Padding(st.focusY, 8, max(h*0.5, box.H-st.focusY), 0)
	} else if box := scroll.LayoutBounds(); st.tilt > 0 && box.H > 0 {
		// The sung line passes through the rightmost point of the arc.
		st.focusY = max(1, min(box.H, h*0.53-box.Y))
		st.arcY = box.Y + st.focusY + lag + a.lyricScroll.Y - beforeY
		st.arcInset, st.arcRadius = min(125, box.W*0.17), box.H*0.82
		scroll.Padding(st.focusY, 8+st.arcInset*st.tilt, max(foot, box.H-st.focusY), 0).
			TransformOrigin(0, st.focusY/box.H).RotateY(-19 * st.tilt).Perspective(max(700, box.W*2.7))
	}
	// The perspective lyrics blur as they always did; the regular view
	// as the listener chose. Never to save power.
	st.blurLevel = clamp01(float32(a.settings.LyricBlurLevel))
	st.blur = (st.focusY > 0 || a.settings.LyricBlur) && !a.settings.PowerSaver && st.blurLevel > 0
	st.dots = true
	a.timedLines(c, scroll, lines, pos, cur, lag, st, tail)
	return lyricToolsAll
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	focusY     float32 // active line's anchor in the pane, or 0 in the regular view
	blur       bool    // the lines other than the one sung are blurred
	blurLevel  float32 // how much, 0 to 1, 0.5 as designed
	edges      bool    // lines fade as they near the pane's top and foot
	// scrolled is how far the offset moved since the lines were laid out
	// last, which their bounds are of: the frame the glide jumps to the
	// next line, they show that much higher than they were laid out.
	scrolled  float32
	arcY      float32 // arc center in the previous layout's coordinates
	arcInset  float32 // horizontal room reserved for the arc's rightmost point
	arcRadius float32
	tilt      float32       // 1 preserves the original arc, 0 uses the flat layout
	center    bool          // the lines are centered in the pane, not set from the left
	drumR     float32       // the radius of the drum the lines go round, tall, or 0
	bounce    float32       // the strength of the automatic scroll's overshoot
	dots      bool          // three dots stand through a long break (#428)
	shift     time.Duration // how early they run, as a line clicked seeks
}

// lineEdge is how much of a line shows by the lyrics pane's top and foot,
// view: b is where it was laid out last, scrolled how far the offset has
// moved since, and lag how far the glide holds it back. The frame the glide
// jumps to the next line, the offset moves a line on and lag holds the lines
// back as far: they show where they were. Faded by where they were laid out,
// held back by lag alone, they faded as a line lower, and the line gone out
// at the top showed for that frame, a flash at the lyrics' top (#202).
func lineEdge(b, view ui.Rect, scrolled, lag float32) float32 {
	mid := b.Y + b.H/2 - scrolled - lag - view.Y
	if b.H > view.H/2 {
		// A wrapped line can fill a short pane while its midpoint is
		// outside it. Fade by the visible portion in that case.
		visible := min(view.H, mid+b.H/2) - max(float32(0), mid-b.H/2)
		return easeRange(visible, 0, min(npLyricEdge, view.H/2))
	}
	return min(easeRange(mid, 0, npLyricEdge), easeRange(view.H-mid, 0, npLyricEdge))
}

// placeLine sets line where the lyrics show it, as laid out last in view
// and held back by lag: faded by the pane's edges, and round the arc or
// the drum.
func (a *app) placeLine(line ui.Element, st linesStyle, view ui.Rect, lag float32) {
	edge := float32(1)
	if b := line.LayoutBounds(); st.edges && view.H > 0 && b.H > 0 {
		if edge = lineEdge(b, view, st.scrolled, lag); edge < 1 && st.drumR == 0 {
			line.Opacity(edge)
		}
	}
	if bounds := line.LayoutBounds(); st.arcRadius > 0 && bounds.H > 0 {
		// The left end follows a circle; the line turns gently
		// outward with its radius as the lyrics roll past.
		r := st.arcRadius
		dy := bounds.Y + bounds.H/2 - st.arcY
		dy = max(-0.8*r, min(0.8*r, dy))
		dx := float32(math.Sqrt(float64(r*r - dy*dy)))
		angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
		line.Rotate(angle*st.tilt).Translate(max(0, st.arcInset-(r-dx))*st.tilt, 0)
	}
	if bounds := line.LayoutBounds(); st.drumR > 0 && bounds.H > 0 {
		d := npDrumAt(bounds.Y+bounds.H/2-st.arcY, st.drumR)
		// Its light follows the drum frame by frame, not on the
		// fade's curve, which would lag behind it turning.
		line.Translate(0, d.shift).Scale(d.scale, d.scale*d.squash).Opacity(d.light * edge)
	}
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(c *ui.Context, scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	pl := a.pl
	var active ui.Element
	view := scroll.LayoutBounds()
	// Through a long break, three dots where the next line will come (#428).
	d := &a.lyricDots
	dotsOn := false
	if st.dots {
		if next, from, to := interludeAfterLine(lines, cur); next >= 0 && pos >= from && pos < to {
			if !d.shown || d.next != next {
				*d = lyricDots{shown: true, fresh: true, next: next}
			}
			d.from, d.to, dotsOn = from, to, true
		} else if next >= 0 && pos < from && pl.Playing() {
			c.After(from - pos + 20*time.Millisecond)
		}
	} else {
		d.shown = false
	}
	// The room they took in the layout the lines were placed by, and
	// where: they may close up at once this frame.
	dotsLaid, dotsWere, dotsNext := d.space, d.shown, d.next
	scroll.Children(func() {
		ui.Column(c).Gap(interludeGap).Translate(0, -lag).Children(func() {
			for i, l := range lines {
				if d.shown && i == d.next {
					if dots := a.interludeDots(c, d, dotsOn, pos, st, view, lag); dotsOn {
						active = dots
					}
				}
				l = a.npLine(l)
				align := ui.Start
				if st.center {
					align = ui.Center
				}
				line := actionBase(c.Key(i)).Column().AlignItems(align).Padding(10, 12).Radius(14).Gap(6).Label(l.Text)
				// Through a break the line before is sung: the dots stand
				// for the one to come.
				on := i == cur && !dotsOn
				hovered := line.Hovered()
				focused := line.FocusVisible()
				alpha, blur := lyricLineDepth(i, cur, on, hovered, focused, st.blur, st.blurLevel)
				lineBg := ui.Transparent
				if hovered || focused {
					lineBg = white.Alpha(0.06)
				}
				line.Background(a.animColor(line, "bg", lineBg))
				// The line sung stands up out of the rest (#354): they are
				// drawn smaller, it at its size, 1.25 times theirs,
				// so that it wraps where it is laid out. On the drum the
				// drum sizes them, and they keep near it.
				scale := float32(npLineRest)
				if st.drumR > 0 {
					scale = 0.94
				}
				if on {
					scale = 1
				}
				if st.center {
					line.TransformOrigin(0.5, 0.5)
				} else {
					line.TransformOrigin(0, 0.5)
				}
				a.placeLine(line, st, view, lag)
				line.AnimatePose(ui.Pose{Scale: scale}, a.npLineMotion())
				lights := a.settings.NpLight
				glows := on && lights
				line.Children(func() {
					// The line fades as a pose, in frames that only paint, rather
					// than building the view at the display's rate as it does.
					text := ui.Column(c).AlignItems(align).Gap(6)
					if a.motion == motionOff {
						text.Opacity(alpha)
					} else {
						text.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 380 * time.Millisecond})
					}
					if st.blur {
						if a.motion == motionOff {
							text.Blur(blur)
						} else {
							text.Blur(text.AnimateTo("depth", blur, ui.Animation{Duration: 300 * time.Millisecond}))
						}
					}
					var sungAt ui.Element
					hasSung := false
					subSize := max(13, st.size*(17.0/30.0))
					text.Children(func() {
						sung := ui.Box(c.Key("sung"))
						sungAt, hasSung = sung, true
						sung.Children(func() {
							if len(l.Words) > 0 {
								// Every line of words is built the same, lit or not:
								// the line coming in turned from one text into
								// a run per word, laid out anew, and the
								// lyrics hitched as they moved on (a viewer, 1.3.1).
								// The line sung keeps it for its room, unseen,
								// and is painted over it lit as far as it is
								// sung, through and across its words (跟唱高亮).
								words := ui.RichText(c.Key("words")).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(npLyricSpacing)
								if st.center {
									words.TextAlign(ui.Center)
								}
								words.Children(func() {
									for wi, wd := range l.Words {
										ui.Text(c.Key(wi), wd.Text).TextColor(white)
									}
								})
								if on {
									words.Opacity(0)
									sung.Draw(func(p *ui.Painter, r ui.Rect) { a.paintLineSung(p, r, l, st) })
								}
							} else {
								t := ui.Text(c, l.Text).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(npLyricSpacing).TextColor(white)
								if st.center {
									t.TextAlign(ui.Center)
								}
							}
						})
						if l.Translation != "" && a.settings.LyricTrans {
							t := ui.Text(c, l.Translation).FontSize(subSize).FontWeight(600).TextColor(white.Alpha(0.7))
							if st.center {
								t.TextAlign(ui.Center)
							}
						} else if l.Roman != "" && a.settings.LyricRoman {
							// How it reads, where the translation goes (1.4.0).
							t := ui.Text(c.Key("roman"), l.Roman).FontSize(subSize).FontWeight(600).TextColor(white.Alpha(0.7))
							if st.center {
								t.TextAlign(ui.Center)
							}
						}
					})
					// The glow over the line sung, where it was laid out, outside
					// the text: in it, the depth blur clearing as the line came on
					// cut the glow to the text's box, a hard-edged block for the
					// first 0.3 s of each line (test.41).
					// It is there, faded out, before the line is sung, and comes
					// in on the text's own curve as the line does: built only
					// then, it showed at once, at its full light while the text
					// was still coming in faint, the glow ahead of the line.
					if lights && hasSung {
						if sb, lb := sungAt.LayoutBounds(), line.LayoutBounds(); sb.W > 0 && sb.H > 0 {
							at := ui.Box(c.Key("glow-at")).Absolute().Left(sb.X-lb.X).Top(sb.Y-lb.Y).Size(sb.W, sb.H).PassThrough()
							fade := float32(1)
							if glows {
								fade = 0
								at.Children(func() { a.lineGlow(c, l, st) })
							}
							if a.motion == motionOff {
								at.Opacity(1 - fade)
							} else {
								at.AnimatePose(ui.Pose{Fade: fade}, ui.Animation{Duration: 380 * time.Millisecond})
							}
						}
					}
				})
				if line.Clicked() {
					pl.Seek(l.At - st.shift)
				}
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	box := scroll.LayoutBounds()
	// Recompute focus after the pane changes width and lines wrap again.
	focus := lyricFocus{st.focusY, box.W, box.H, st.size, st.tilt, a.lyricFamily(), a.settings.LyricTrans, a.settings.LyricRoman}
	// Wait for layout to take the new padding or type size before measuring the target.
	if focus != a.lyricGlide.focus {
		a.lyricGlide.focus = focus
		// The new layout may move the offset to keep it in range: not the
		// listener scrolling.
		a.lyricGlide.reflowed = true
		a.lyricAt = -2
		c.AnimationFrame()
		return
	}
	// Bring the line sung to the center of the arc, or a third of the way down.
	// Not while the listener looks through the lines.
	// The dots through a break are a place of their own to go to.
	at := cur
	if dotsOn {
		at = -3 - d.next
	}
	if at != a.lyricAt && !a.lyricGlide.holding(c, scroll) {
		if st.focusY == 0 {
			box = scroll.Bounds()
		}
		target := float32(0)
		if active.Valid() {
			// Where the glide is going, without where it still is.
			lb := active.LayoutBounds()
			laid := lb.H > 0
			if dotsOn {
				// They grow from nothing: where they will be, open.
				laid, lb.H = lb.W > 0, interludeHeight(st)
			} else if dotsWere && dotsNext <= cur {
				// The dots before it close up: it goes up by their room.
				lb.Y -= dotsLaid
			}
			if laid && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*0.3
				if st.focusY > 0 {
					target = lb.Y + lb.H/2 - box.Y + a.lyricScroll.Y - st.focusY
				}
				if lb.H > box.H {
					target = lb.Y - box.Y + a.lyricScroll.Y
				}
			} else {
				return // not laid out yet: the next frame scrolls
			}
		}
		a.lyricAt = at
		a.lyricGlide.to(c, &a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY), st.bounce)
		if a.npK < 0.5 {
			// Opening: they are there, rather than scrolling as the view grows.
			a.lyricGlide.on = false
		}
	}
}

// lyricFocus records the layout inputs that can move the line relative to the arc.
type lyricFocus struct {
	y, width, height, size, tilt float32
	font                         string
	translation, roman           bool
}

// lyricGlide scrolls the lyrics to the line sung with a damped spring.
// ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on                     bool
	a, b, decay, frequency float64
	start                  time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
	// When the listener last scrolled the lines: they stay where they
	// were taken for a while (lyricHold), to pick a line from.
	took  time.Time
	focus lyricFocus
	// The layout changed last frame: an offset moved with it is no
	// scroll of the listener.
	reflowed bool
}

// lyricHold is how long the lines stay where the listener scrolled them
// before following the song again; lyricHoldOver, while the pointer
// stays over them.
const (
	lyricHold     = 4 * time.Second
	lyricHoldOver = 10 * time.Second
)

// holding reports whether the lines stay where the listener scrolled
// them, rather than following the song.
func (g *lyricGlide) holding(c *ui.Context, scroll ui.Element) bool {
	if g.took.IsZero() {
		return false
	}
	hold := lyricHold
	if scroll.Hovered() {
		hold = lyricHoldOver
	}
	if left := hold - c.Now().Sub(g.took); left > 0 {
		c.After(left + 20*time.Millisecond)
		return true
	}
	g.took = time.Time{}
	return false
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-g.decay * t)
	if g.frequency == 0 {
		lag := g.a + g.b*t
		return lag * e, (g.b - g.decay*lag) * e
	}
	sin, cos := math.Sincos(g.frequency * t)
	lag = g.a*cos + g.b*sin
	return lag * e, (g.frequency*(g.b*cos-g.a*sin) - g.decay*lag) * e
}

// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(c *ui.Context, s *ui.ScrollState, target, bounce float32) {
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	motion := contextMotion(c)
	g.on = motion != motionOff
	if motion == motionLite {
		bounce = 0
	}
	g.start, g.a = now, shown-float64(target)
	// Long seeks should land gently as well. Limit the bounce of a jump
	// across many lines without changing the speed of ordinary line changes.
	strength := float64(bounce) * 220 / max(220, math.Abs(g.a))
	ratio := 1 - 0.45*strength
	g.decay = lyricOmega * ratio
	g.frequency = lyricOmega * math.Sqrt(1-ratio*ratio)
	g.b = v + g.decay*g.a
	if g.frequency > 0 {
		g.b /= g.frequency
	}
	c.AnimationFrame()
}

// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows, and holds the lines there a while.
func (g *lyricGlide) step(c *ui.Context, s *ui.ScrollState) float32 {
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	reflowed := g.reflowed
	g.reflowed = false
	lag, v := g.at(c.Now())
	if s.Y != g.set && reflowed {
		g.set = s.Y
	} else if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		if g.on {
			s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		}
		g.set, g.took = s.Y, c.Now()
		return 0
	}
	if !g.on {
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	c.AnimationFrame()
	return float32(lag)
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
func (a *app) queuePane(c *ui.Context) {
	a.queueRows(c, &a.queueList, &a.queueAt, queueLook{
		text: white, head: white.Alpha(0.76), artist: white.Alpha(0.72), time: white.Alpha(0.68),
		on: white.Alpha(0.12), hover: white.Alpha(0.08), pill: white.Alpha(0.1), dark: true,
	}, 58, 42)
}

// lyricLineDepth returns the text opacity and depth-of-field blur radius for
// lyric line i relative to the active line cur. The immediately upcoming line
// stays crisp and clearly legible for reading ahead, while distant upcoming and
// past lines progressively recede with soft blur.
func lyricLineDepth(i, cur int, on, hovered, focused, blurEnabled bool, blurLevel float32) (alpha, blur float32) {
	if on {
		return 1, 0
	}
	if hovered || focused {
		return 0.62, 0
	}
	// Keep the immediately upcoming line (or the opening line before singing
	// starts) sharp and easy to read ahead.
	nextUp := (cur >= 0 && i == cur+1) || (cur < 0 && i == 0)
	if nextUp {
		return 0.52, 0
	}
	if cur < 0 {
		return 0.34, 0
	}
	k := 2 * blurLevel
	if i < cur {
		distance := float32(cur - i)
		alpha = 0.30
		if blurEnabled {
			alpha *= 1 - 0.5*clamp01((distance-1)/4)
			blur = min(4*k, 0.9*distance*k)
		}
		return alpha, blur
	}
	// Distant upcoming lines (distance >= 2): start soft blur smoothly from
	// the line after nextUp.
	distance := float32(i - cur)
	alpha = 0.34
	if blurEnabled {
		alpha *= 1 - 0.5*clamp01((distance-2)/4)
		blur = min(4*k, 0.85*(distance-1)*k)
	}
	return alpha, blur
}

// emptyLyricsState renders a calm, clear empty state for pure-instrumental
// tracks vs tracks with missing/unavailable lyrics, offering retry and local
// lyric import when helpful.
func (a *app) emptyLyricsState(c *ui.Context, tr *model.Track, titleSize float32) {
	raw, _ := a.pl.Lyrics()
	isPure := pureMusic(raw)
	title := "暂无歌词"
	hint := "当前曲目暂无可用歌词，可重新获取或导入本地歌词"
	if isPure {
		title = "纯音乐，请欣赏"
		hint = "这首曲目不包含人声歌词"
	} else if tr != nil && tr.LocalPath != "" {
		hint = "未在音频标签或同目录找到歌词，可导入本地歌词文件"
	}
	ui.Column(c.Key("empty-lyrics")).AlignItems(ui.Center).Gap(10).Padding(0, 24).Children(func() {
		ui.Text(c, title).FontSize(titleSize).FontWeight(700).TextColor(white.Alpha(0.55)).TextAlign(ui.Center)
		ui.Text(c, hint).FontSize(13).TextColor(white.Alpha(0.36)).TextAlign(ui.Center).MaxWidth(420)
		if !isPure && tr != nil {
			canReload := tr.LocalPath == ""
			canImport := ownLyricsKey(*tr) != "" && a.ownLyricsDir() != ""
			if canReload || canImport {
				ui.Row(c).Gap(8).Margin(6, 0, 0, 0).Wrap().Justify(ui.Center).Children(func() {
					if canReload {
						btn := a.npSubtleAction(c.Key("retry-lyrics"), iconReload, "重新获取")
						if btn.Clicked() {
							id := tr.ID
							a.pl.ReloadLyrics(func(o model.Track) bool { return o.ID == id })
							a.say("lyrics", "正在重新获取歌词…")
						}
					}
					if canImport {
						btn := a.npSubtleAction(c.Key("import-lyrics"), iconLyrics, "导入歌词…")
						if btn.Clicked() {
							a.pickOwnLyrics(*tr)
						}
					}
				})
			}
		}
	})
}

// npSubtleAction is a quiet translucent capsule on Now Playing's dark backdrop.
func (a *app) npSubtleAction(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	b := actionBase(c).Height(32).PaddingX(14).Gap(6).Radius(999).AlignItems(ui.Center).TextColor(white.Alpha(0.78)).Label(label)
	bg := white.Alpha(0.08)
	if b.Hovered() || b.FocusVisible() {
		bg = white.Alpha(0.16)
	}
	b.Background(a.animColor(b, "bg", bg))
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(600).SingleLine()
	})
	return b
}

// npLineRest is how large Now Playing's lines are drawn beside the line
// sung, which is at its size.
const npLineRest = 0.8

// npLineMotion is how a line grows as it is sung and shrinks back after: a
// spring with motion full, a short ease without one lite, at once off.
func (a *app) npLineMotion() ui.Animation {
	switch a.motion {
	case motionOff:
		return ui.Animation{}
	case motionLite:
		return ui.Animation{Duration: 220 * time.Millisecond, Ease: motionEase}
	}
	return ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}}
}
