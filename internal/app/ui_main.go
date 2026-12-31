package app

import (
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// sidebarWidth is the sidebar's width until the listener drags its edge.
const sidebarWidth = 232

func (a *app) editor(e ui.Element) ui.Element {
	a.editing = a.editing || e.Focused()
	return e
}

func (a *app) view(c *ui.Context) {
	wasEditing := a.editing
	a.editing = false
	if !a.settingsView.open || a.settingsView.tab != settingsHome {
		a.privateCloud.account.password = ""
		a.privateCloud.account.repeat = ""
		a.privateCloud.account.invitation = ""
		a.privateCloud.pairCode = ""
	}
	if !a.settingsView.open || a.settingsView.tab != settingsMyAccount {
		a.privateCloud.own.pairing.Link = ""
		a.privateCloud.own.qr = nil
	}
	a.mk.frame++
	a.mk.cards = 0
	// The desktop asking for opaque surfaces makes the app's own glass solid.
	a.settings.opaque = a.sysOpaque && !a.settings.IgnoreSystemTransparency
	t := *c.Theme()
	a.pal = paletteFor(&t)
	if accent := a.chosenAccent(); accent != "" {
		// The color the listener chose: the buttons take it, and the window,
		// the sidebar and the panes with no glass a breath of it.
		a.pal = themeAccent(a.pal, accent)
	}
	a.motion = a.motionLevel(c)
	setMotionContext(c, a.motion)
	a.followCover()
	if accent, ok := a.coverAccent(); ok && a.settings.AccentCover {
		// Following the cover, the buttons take its color, and the ink on
		// them is chosen for it; the window and the panes keep the color
		// chosen, not to change with every song (54fd5fa).
		a.pal.accent = accent
		a.pal.onAccent = inkOnAccent(accent)
	}
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.3)
	t.Font = a.fontFamily()
	c.SetTheme(&t)
	a.zoom(c)
	a.revealFrame(c)

	a.syncThumbs()
	// The bar says where its button is, if it shows it this frame.
	a.deskBtn = ui.Rect{}
	a.npTopShown = false

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	npOpen, npSettled := a.npState(c)
	a.npK = a.npProgress(root, npOpen)
	foreground := float32(1)
	background := float32(1)
	if a.settings.GlobalGlass {
		// Give the two layers of text separate halves of the transition.
		foreground = 1 - easeRange(a.npK, 0, npTextStart)
		background = npPageBackground(a.npK)
	}
	root.Children(func() {
		page := ui.Row(c).Fill().AlignItems(ui.Stretch).Opacity(background)
		page.Children(func() {
			if npOpen && (npSettled || a.npK == 1) {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			sideGlass, mainGlass := a.settings.sidebarGlass(), a.settings.mainGlass()
			sharedGlass := sideGlass && mainGlass
			style := a.settings.gradientStyle()
			// The listener's own picture takes the place of the cover's
			// colors behind both (#222).
			image := a.pageImageOn()
			// 主页渐变: a gradient behind both panes, or neither, plain.
			plain := !image && style == gradientOff
			gradient := !image && style != "" && !plain
			switch {
			case image:
				a.imagePageBackdrop(page)
			case gradient:
				a.gradientPageBackdrop(page)
			case plain:
			case mainGlass || sideGlass:
				a.glassPageBackdrop(page)
			}
			winW, _ := c.Size()
			side := ui.Column(c).Width(a.sideWidth(winW))
			switch {
			case image:
				// A heavier veil than the page's, which tells it apart.
				side.Background(p.bg.Alpha(0.34))
			case gradient:
			case plain:
				side.Background(a.sidebarColor())
			case sideGlass:
				if !sharedGlass {
					side.Background(p.bg.Alpha(0.16))
				}
			case a.settings.PowerSaver || !c.Vibrancy() || mainGlass:
				a.sideColor = side.AnimateColor("tint", a.sidebarColor(), ui.Animation{Duration: 700 * time.Millisecond})
				side.Background(a.sideColor)
			case a.chosenAccent() != "":
				// The window's material shows through the sidebar, which has
				// no color of its own: lay the color over it, thin enough
				// that the material still shows, so the color covers the
				// sidebar too.
				a.sideColor = side.AnimateColor("tint", a.sidebarColor(), ui.Animation{Duration: 700 * time.Millisecond})
				side.Background(a.sideColor.Alpha(0.55))
			}
			side.Children(func() {
				a.sidebar(c, foreground)
				a.sidebarResizer(c, winW)
			})
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			main := ui.Box(c.Key("main")).Grow(1)
			switch {
			case image, gradient:
			case plain:
				main.Background(p.bg)
			case mainGlass && !sharedGlass:
				main.Background(p.bg.Alpha(0.16))
			case !mainGlass:
				main.Background(p.bg)
			}
			main.Children(func() {
				a.plView.hasFilter = false
				a.content(c, foreground)
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop(c, foreground)
				a.playerBar(c, foreground)
				a.batchBar(c, foreground)
			})
		})
		a.coverFlightView(c)
		a.nowPlayingLayer(c, npOpen, npSettled)
		a.splash(c)
		a.syncAppIcon(c.Theme().Dark)
	})
	a.dialogsUp = 0 // counted as they are built, for the keys after (seekKeys)

	a.settingsPanel(c)
	a.cloudInvitationDialog(c)
	a.firstJoinSetupDialog(c)
	a.accountPasswordDialog(c)
	a.passwordResetDialog(c)
	a.deviceLimitDialog(c)
	a.pendingApprovalDialog(c)
	a.deviceApproveDialog(c)
	a.automixDownloadDialog(c)
	a.lyricDownloadDialog(c)
	a.downloadQueueDialog(c)
	a.downloadConfirmDialog(c)
	a.removeBatchDialog(c)
	a.downloadDeleteDialog(c)

	a.sourceDialog(c)
	a.bridgeConfirmDialog(c)
	a.bridgeInstallDialog(c)
	a.libraryDialog(c)
	a.playlistImportDialog(c)

	a.globalGlassDialog(c)

	a.accentDialog(c)
	a.updateDialog(c)
	a.whatsNewDialog(c)
	a.shortcutRecording(c)
	a.fontPickerDialog(c)
	a.effectsDialog(c)
	a.motionPickDialog(c)

	a.paneToasts(c)

	a.windowControlsOverlay(c, npOpen)
	a.menuOverlay(c)
	a.shortcuts(c)
	if wasEditing != a.editing {
		a.syncMenuKeys()
	}
	editing := a.editing || a.sources.open || a.library.edit.open || a.playlistImport.open
	blocked := a.dialogsUp > 0 || a.menu.open || a.volumeOpen || a.pageGallery.open
	if !editing && a.keys.setup.recording == "" {
		if !blocked {
			// Space plays and pauses wherever the focus is, as in Music. On
			// the container around everything, it comes before a button the
			// pointer focused, which would take Space as a click; on the
			// window, it would come after.
			root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
			// And where nothing has the focus, as once Now Playing covers the
			// button that had it.
			c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		}
		if !a.pageGallery.open {
			a.seekKeys(c)
		}
	}
	a.showToasts(c)
	a.settleQueueTakeOut()
	a.syncWindows()
}

// glassPageBackdrop shares the cached, blurred cover across both panes.
// Only the image and a tint are painted; no full-window refraction runs.
func (a *app) glassPageBackdrop(page ui.Element) {
	g := &a.pageGlass
	url := ""
	if tr := a.pl.Current(); tr != nil {
		url = tr.Album.PicURL
	}
	// The cover of the next song shows once it is ready, faded over the
	// one before, which stays till then: a cover on its way has neither
	// colors nor a backdrop, and would show the plain page between them.
	switch {
	case url == "":
		g.to(nil)
	default:
		if cover := a.art.get(coverfile.Sized(url, 600), true); cover != nil && cover.failed {
			g.to(nil)
		} else if cover != nil && cover.backdrop != nil {
			g.to(cover)
		}
	}
	tint := a.pal.bg
	if g.shown != nil {
		tint = g.shown.tint
	} else if a.chosenAccent() != "" {
		tint = a.pal.accent
	}
	light := !a.pal.dark
	if light {
		tint = liftTint(tint)
	}
	tint = page.AnimateColor("glass-tint", tint, ui.Animation{Duration: backdropFade})
	at, still := g.at, a.motion == motionOff
	if still || time.Since(at) >= backdropFade {
		g.before = nil
	}
	shown, before := backdrop(g.shown), backdrop(g.before)
	page.Draw(func(p *ui.Painter, r ui.Rect) {
		// How far the cover has come, in each frame painted.
		k := float32(1)
		if !still {
			if k = min(float32(time.Since(at))/float32(backdropFade), 1); k < 1 {
				k = 1 - (1-k)*(1-k)*(1-k) // eased out, as Now Playing's backdrop fades
			}
		}
		p.FillGradient(r, ui.LinearGradient{Angle: 180, From: tint.Alpha(0.28), To: tint.Alpha(0.04)}, 0)
		if before != nil {
			p.ImageRegion(before, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(0.32 * (1 - k))})
		}
		if shown != nil {
			p.ImageRegion(shown, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(0.32 * k)})
		}
		if light {
			// A dark cover would darken the light page as a whole: as
			// dark as it is, a white veil lifts it back to a pastel of
			// itself, keeping its colors.
			if v := coverVeil(g.shown)*k + coverVeil(g.before)*(1-k); v > 0.005 {
				p.Fill(r, white.Alpha(v), 0)
			}
		}
		if k < 1 {
			p.AnimationFrame()
		}
	})
}

// coverLiftFrom is how light a cover may be, on the whole, before the light
// page lifts it; coverVeilMost is the most white it lays over the darkest.
const (
	coverLiftFrom = 0.6
	coverVeilMost = 0.5
)

// coverVeil is how much white lifts art, a cover the light page shows.
func coverVeil(art *artwork) float32 {
	if art == nil || art.backdrop == nil {
		return 0
	}
	d := clamp01((coverLiftFrom - art.light) / coverLiftFrom)
	return coverVeilMost * d
}

// liftTint is c, a cover's color laid over the light page, mixed with white
// until it is at least as light as a pastel: a black cover's grey would
// make the whole page dim.
func liftTint(c ui.Color) ui.Color {
	const least = 0.72
	l := luminance(c)
	if l >= least {
		return c
	}
	t := (least - l) / (1 - l)
	mix := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*t + 0.5) }
	return ui.RGBA(mix(c.R), mix(c.G), mix(c.B), float32(c.A)/255)
}

// pageGlass is the cover the cover backgrounds show, and the one it fades
// from, as the song changes.
type pageGlass struct {
	shown, before *artwork
	at            time.Time // when shown came
}

// to shows art from now, fading over what showed.
func (g *pageGlass) to(art *artwork) {
	if art == g.shown {
		return
	}
	g.before, g.shown, g.at = g.shown, art, time.Now()
}

func (a *app) shortcuts(c *ui.Context) {
	if a.sources.open || a.library.edit.open || a.playlistImport.open {
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.sources.open {
				if !a.sources.saving {
					a.sources.open = false
				}
			} else if a.library.edit.open {
				if !a.library.edit.draft() {
					a.library.edit.open = false
				}
			} else if !a.playlistImport.draft() {
				a.playlistImportClose()
			}
		})
		return
	}
	// Settings itself counts as one dialog. A child dialog owns the keys.
	if a.settingsView.open && a.dialogsUp == 1 && !a.menu.open {
		c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.settingsView.searchBox.Focus(c) })
	}
	if a.settingsView.open || a.dialogsUp > 0 || a.menu.open {
		return
	}
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	// As the global key, for when those are off.
	c.OnShortcut(ui.Cmd|ui.Alt, ui.KeyV, a.likeCurrent)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		if a.nowPlaying && a.npPane == paneWall && a.pl.Current() != nil {
			a.openWallFind()
			return
		}
		if !a.nowPlaying && a.plView.hasFilter && a.plView.route == a.route {
			switch a.route.page {
			case pagePlaylist, pageLocal, pageDownloads:
				a.trackList.ScrollTo(0, ui.Start)
				a.plView.filterFocus = true
				a.filterBox.Focus(c)
				return
			}
		}
		a.nowPlaying = false
		a.plView.filterFocus = false
		a.searchBox.Focus(c)
	})
	// F11 goes in and out of full screen from any page.
	c.OnShortcut(0, ui.KeyF11, func() { a.setNpFull(!a.npFull) })
	if !a.nowPlaying && a.npFull && !a.batch.on {
		c.OnShortcut(0, ui.KeyEscape, func() { a.setNpFull(false) })
	}
	if !a.nowPlaying && a.batch.on && !a.menu.open && !a.songDrag.moving() {
		c.OnShortcut(0, ui.KeyEscape, a.cancelBatch)
		a.batchKeys(c)
	}
	if a.nowPlaying {
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.wallState.find.open {
				a.closeWallFind()
			} else if a.npFull {
				a.setNpFull(false)
			} else {
				a.nowPlaying = false
			}
		})
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	if !independentPage(r.page) {
		return
	}
	a.nowPlaying = false
	// A link in the dialog opens the page it covers.
	if r == a.route {
		return
	}
	a.pushHistory(a.route)
	a.forward = nil
	a.keepPage()
	a.keepRow = 0
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	if a.batch.on {
		keep := false
		switch {
		case a.batch.songs:
			keep = r == a.batch.at
		case a.batch.downloads:
			keep = r.page == pageDownloads
		default:
			keep = r.page == pagePlaylist && r.id == a.batch.playlist
		}
		if !keep {
			a.batch = batchSelection{}
		}
	}
	a.pageDir = pageLevel(r) - pageLevel(a.route)
	// The page left keeps its songs no longer: shownTracks shares the list
	// the page cache holds, which may go before the next page lists one.
	a.shownTracks = nil
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
	a.trimPageThumbs()
	// Pages shown long ago go, and once browsing stops a while, the
	// memory the pages left took.
	a.releaseAfter(pageDelay, eventWorth)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {

	a.loadIndependent(r)
	return

}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if _, open := a.albumOpen(); open && a.plView.route == a.route {
		a.closeAlbum()
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	// Kept while the page gone back to is still in the history, which the
	// keeps of pages no longer to be gone to are dropped by.
	a.keepPage()
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.flyBack(r)
	a.show(r)
	a.restorePage(r)
	a.pageDir = -1
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.pushHistory(a.route)
	a.keepPage()
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
	a.restorePage(r)
	a.pageDir = 1
}

func (a *app) sidebar(c *ui.Context, foreground float32) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Opacity(foreground).Children(func() {
		if foreground == 0 {
			// Keep the sidebar's box and window drag region, but not its
			// fully transparent controls. Scroll and collapsed groups live
			// in app state, as when Now Playing covers the entire page.
			return
		}

		a.librarySearchField(c)

		// The scroll reaches into the sidebar's margin at the right, as far
		// as its bar is wide, the rows where they were: the bar, wider under
		// the pointer, lay over the rows' ends, the section heads' ＋ and
		// their hover.
		nav := ui.Box(c.Key("nav-box")).Grow(1).MinHeight(0).Margin(0, -14, 0, -6)
		if a.fullBatchBar(c) {
			nav.Margin(0, -14, 58, -6)
		}
		nav.Children(func() {
			nav := ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Fill().Padding(0, 14, 0, 6).Gap(4)
			top := easeRange(a.navScroll.Y, 0, 16)
			bottom := easeRange(a.navScroll.MaxY-a.navScroll.Y, 0, 16)
			if top > 0 || bottom > 0 {
				nav.Effect(scrollEdgeFade{depth: 34, top: top, bottom: bottom})
			}
			nav.Children(func() {

				a.libraryNavigation(c)

			})
		})
		a.sourceShortcut(c)
		a.accountShortcut(c)

	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	if r.page == pagePlaylist {
		selected = selected && a.route.id == r.id
	}
	d := a.side()
	b := actionBase(c.Key(r)).Height(d.row).Radius(8).Label(label)
	bg := ui.Transparent
	if (b.Hovered() || b.FocusVisible()) && !selected {
		bg = p.hover
	}
	b.Background(a.animColor(b, "bg", bg))
	color := p.text
	if selected {
		color = p.accent
	}
	// The icon takes its color as the pill slides to it, in step, rather
	// than before it gets there.
	if a.motion != motionOff {
		color = b.AnimateColor("ink", color, navMotion(a.motion))
	}
	weight := 400
	if selected {
		weight = 600
	}
	a.navRowContent(c, b, selected, 10, func() {
		ui.Icon(c, icon).Size(d.icon, d.icon).TextColor(color)
		ui.Text(c, label).FontSize(d.navText).FontWeight(weight).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0).Tooltip(label)
	})
	if b.Clicked() {
		a.open(r)
	}

	if r.page == pagePlaylist {
		a.contextMenu(b, false, func() [][]menuAction { return a.listMenu(r.id) }, nil)
	}

}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	top = topBar(c)
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	a.headGone = 0
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
		a.headGone = top + pageGap - b.Y
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// edgeFade returns edgeShown(el, under), or snaps immediately with motion off.
func (a *app) edgeFade(el ui.Element, under bool) float32 {
	if a.motion == motionOff {
		return b2f(under)
	}
	return edgeShown(el, under)
}

// topVeilIdle is how much of the edge over the top shows at rest with
// TopVeil, over a page with a cover behind the strip (PR #40, mengzi0771).
const topVeilIdle = 0.5

// topShade returns how much of the scroll edge over el shows: all of it once
// content is under the bar; at rest, with TopVeil, a veil of it over a page
// whose cover's colors are behind the strip, where the window's own buttons
// would read against them otherwise (#35); none over a page of the plain
// color. Without TopVeil it is edgeShown.
func (a *app) topShade(el ui.Element) float32 {
	target := float32(0)
	switch {
	case a.underTop:
		target = 1
	case a.settings.TopVeil && a.pageArt() != "":
		target = topVeilIdle
	}
	if a.motion == motionOff {
		return target
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, what scrolls under it frosted
// as macOS 26's hard scroll edge does, or, beside a bar of glass that floats,
// fading away from it, as the soft one does, with no line across the window:
// it drags the window, and holds the back button once there is a page to go
// back to.
func (a *app) pageTop(c *ui.Context, foreground float32) {
	top, _ := a.insets(c)
	full := a.isNpFull()
	if a.pageBacked() && !a.settings.TopVeil {
		// The scrolling list fades its own top via scrollEdgeFade when content
		// scrolls under the strip, avoiding a pale colored band over the cover
		// backdrop while preventing rows from bleeding behind the top controls.
		drag := ui.Box(c.Key("top-drag")).Absolute().Top(0).Left(0).Right(0).Height(top)
		if !full {
			drag.DragWindow()
		}
	} else if a.pageBacked() || a.settings.barFloats() {
		edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top + 24).PassThrough()
		edge.Material(glass.ScrollEdge{Background: a.pal.bg})
		edge.Opacity(a.topShade(edge))
		drag := ui.Box(c.Key("top-drag")).Absolute().Top(0).Left(0).Right(0).Height(top)
		if !full {
			drag.DragWindow()
		}
	} else {
		edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).
			Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
		if !full {
			edge.DragWindow()
		}
		edge.Opacity(a.topShade(edge))
	}
	// The settings, left of the window's own buttons, where apps keep them;
	// the mini window beside them, at any width (PR #11, kept in 1.3.2).
	topRight := a.titleBarRight(c) + 10
	ui.Row(c.Key("top-settings")).Absolute().Top(0).Right(topRight).Height(topBar(c)).Gap(4).AlignItems(ui.Center).Opacity(foreground).Children(func() {
		if iconButton(c.Key("mini"), iconMiniWin, 17, a.pal.muted, "迷你窗口").Tooltip("迷你窗口").Clicked() {
			a.showMini()
		}
		gear := iconButton(c.Key("settings"), iconSettings, 17, a.pal.muted, "设置").Tooltip("设置")
		a.mk.gear = gear.Bounds()
		if gear.Clicked() {
			a.growFrom("settings", gear, 14)
			a.openSettings()
		}
	})
	hasNav := len(a.history) > 0 || len(a.forward) > 0
	hasTop := a.route.page == pagePlaylist && a.localPlaylist(a.route.id) != nil && !a.batchActive(a.route.id)
	if hasNav || hasTop {
		ui.Row(c.Key("top-left")).Absolute().Top(0).Left(20).Height(topBar(c)).AlignItems(ui.Center).Opacity(foreground).Children(func() {
			if hasNav {
				back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, "返回").Tooltip("返回").Disabled(len(a.history) == 0)
				if len(a.history) == 0 {
					back.Opacity(0.35)
				}
				if back.Clicked() {
					a.back()
				}
				if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, "前进").Tooltip("前进").Clicked() {
					a.goForward()
				}
			}
			a.playlistTop(c)
		})
	}
}

func (a *app) content(c *ui.Context, foreground float32) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	if a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
		a.listScroll, a.listLocate = ui.ScrollState{}, -1
		a.pageScroll.Y, a.restoreY = a.restoreY, 0
	}
	a.headAt = ui.Rect{}
	a.mk.cards = 0
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	// Far away, unless its start is built, as it isn't scrolled out of view.
	a.headGone = 1 << 20
	// Keyed by its route, the page before leaves as this one comes.
	page := ui.Box(c.Key(a.route)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(foreground)
	a.pageMotion(page)
	if foreground == 0 {
		// Global glass has already faded this page out. Keep its keyed
		// shell and transition, but do not build invisible rows and text
		// on every frame of Now Playing's reveal. The app owns scrolling
		// and selection, just as when the settled playback view covers it.
		return
	}
	if url := a.pageArt(); url != "" && !a.pageBacked() && a.settings.gradientStyle() == "" {
		a.pageAura(page, url)
	}
	page.Children(func() {

		a.independentContent(c)
		return

	})
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		markView(c, 96, a.pal.muted.Alpha(.5))
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && pillButton(c.Key("retry"), iconReload, "重试", a.chip(), a.pal.text).Clicked() {
			retry()
		}
	})
}

var beijing = time.FixedZone("CST", 8*60*60)

// say says msg, in the place of what was last said of what, and beside
// what is said of all else before the next frame.
func (a *app) say(what, msg string) {
	a.keepToast()
	id := "state:" + what
	a.toasts = append(slices.DeleteFunc(a.toasts, func(t ui.Toast) bool { return t.ID == id }), ui.Toast{ID: id, Title: msg})
	// Unseen, as while the window is hidden, the oldest go.
	if n := len(a.toasts); n > maxToasts {
		a.toasts = slices.Delete(a.toasts, 0, n-maxToasts)
	}
	a.toast, a.toastAs = msg, id
}

// maxToasts is how many toasts show at once (ui.Context.Toast).
const maxToasts = 3

// keepToast adds what a.toast was set to since the last said to those to
// show: it is of no kind, for it not to replace another.
func (a *app) keepToast() {
	if n := len(a.toasts); a.toast != "" && (n == 0 || a.toasts[n-1].Title != a.toast) {
		a.toasts = append(a.toasts, ui.Toast{ID: a.toast, Title: a.toast})
	}
}

// showToasts shows what was said since the last frame. What has an ID
// replaces what the last of its kind said, in its place, rather than
// stacking over it.
func (a *app) showToasts(c *ui.Context) {
	a.keepToast()
	for _, t := range a.toasts {
		c.AddToast(t)
	}
	a.toasts, a.toast, a.toastAs = nil, "", ""
}

func firstPlayable(tracks []model.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}
