package app

import (
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/diag"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageFM
	pagePlaylist
	pageSearch
	pageAlbum
	pageDownloads
	pageRecent
	pageLocal // the listener's own music, in the folders they chose
)

type route struct {
	page pageKind
	// id identifies a local playlist.
	id int64
	// query is the search text.
	query string
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	sources        sourceSettings
	bridge         bridgeState
	fm             fmState
	library        independentLibrary
	offline        independentDownloadState
	catalog        independentCatalog
	playlistImport playlistImportState
	savingCover    bool // a cover fetch or save dialog is already in progress

	// automation is the socket tools on this computer operate the app
	// through, always (automation_server.go).
	automation *automationServer
	// autoExtra is the data of a private-cloud or bridge automation command,
	// attached to that one response only.
	autoExtra     map[string]any
	autoLastEnded *automationTrack // isolated profile only

	win   *mygo.Window
	notch *notch
	tray  *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art   *artCache
	pl    *player.Player
	pal   palette

	trayPopup trayPopupWindow // Windows' independent, short-lived tray menu
	// trayPopupGlass is whether it is glass, over trayBackdrop, the desktop
	// under it; trayPopupDone stops watching for a press outside it, and
	// trayPopupClosed is when a press outside last closed it.
	trayPopupGlass  bool
	trayPopupEnter  bool
	trayPopupOrigin ui.Point
	trayBackdrop    *ui.Bitmap
	trayPopupDone   chan struct{}
	trayPopupClosed time.Time

	// thumbsAt is what the taskbar thumbnail shows (thumbbar.go),
	// thumbDark whether the taskbar is dark, and altTab whether Alt+Tab is
	// open (thumbswitch_windows.go).
	thumbsAt    *thumbState
	thumbDark   bool
	altTab      bool
	altTabHooks [3]uintptr

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	// openWithOn is whether Cloudy is among the apps that open songs, as
	// the settings last asked the system; nil, not asked yet.
	openWithOn     *bool
	songDrag       songDrag
	orderGlide     int                    // frames until the list glides to its songs, to be ordered
	leaves         map[string][]*rowLeave // rows on their way out of lists (list_leave.go)
	queueTakeOut   []queueSlot            // songs to take out of the queue as it is built next
	queueRowsBuilt bool                   // a queue's rows were built this frame, to take them out with
	queueClearFor  *ui.ListState          // queue pane awaiting confirmation
	queueClearAt   time.Time              // when it asked (confirmGuard)
	trackSeen      trackSeen              // what the list of songs showed last (track_leave.go)
	tracksLeaving  bool                   // songs are leaving the list of songs
	seen           map[string]*keyedSeen  // what keyed lists showed last (list_leave.go)
	chorus         chorusState            // where songs' choruses are (chorus.go)
	cadenza        cadenzaState           // 心象's layouts and choruses (ui_stage_cadenza.go)
	toast          string                 // a message to show once
	toastAs        string                 // what the toast says the state of, to take the place of the last
	toasts         []ui.Toast             // all said since the last frame (say, showToasts)
	trackList      ui.ListState
	trackLayout    trackRowLayout
	trackRow       []int // the row of trackList each song shown is at
	groupRow       []int // the row of trackList each album's title is at, sorted by album
	batch          batchSelection
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll ui.ScrollState
	// listScroll is where the list of songs is scrolled, which its floating
	// buttons glide (listFloats); listBox is where it shows, and listLocate
	// the row it glides to, to be set right where the glide fell short, or
	// -1.
	listScroll ui.ScrollState
	listBox    ui.Rect
	listLocate int
	listAim    int // the row a glide is to head for, once it knows where it starts, or 0
	listWait   int // frames until then
	navScroll  ui.ScrollState
	scrolled   route // the page trackList and pageScroll are of

	query     string
	searchBox ui.Handle
	filterBox ui.Handle // the search among a playlist's songs
	searched  route     // the search last shown, which the sidebar goes back to

	nowPlaying  bool
	npFull      bool       // Now Playing taking the whole screen
	fullHintAt  time.Time  // when the bubble telling of F11 first showed in this run
	sysAccent   string     // the desktop's accent as #RRGGBB, "" where it has none
	sysOpaque   bool       // the desktop asks for opaque surfaces: Windows's transparency effects off
	npOpen      bool       // Now Playing as it last showed: open or not
	npChangedAt time.Time  // when it last opened or closed
	mem         memRelease // memory given back when the app is quiet (releaseSoon)
	npPane      int        // paneLyrics, paneQueue, paneStage, paneAnalysis, paneProgram, paneCaptions, paneWall or paneWiki
	// an is the analysis pane's state (ui_analysis.go), anScrub its
	// progress bar's.
	an           anView
	anScrub      scrubState
	npPaneTop    float32 // how far the cover beside the pane starts below its top
	lyricScroll  ui.ScrollState
	lyricGlide   lyricGlide
	lyricWheel   float32   // the wheel over a lyric value, short of a step
	lyricWheelAt time.Time // when it last turned, its value not kept yet
	lyricAt      int
	lyricDots    lyricDots // the dots through a break in the lyrics (#428)
	lyricTrack   int64
	lyricMotion  motionStage // the lyrics in a style of lyrics/motion (lyric_motion.go)
	motionPick   motionPick  // choosing it (lyric_motion_pick.go)
	// lyricClock follows where the music is as the line sung is lit, and
	// sweepLaid are the lines lit so laid out to be, the latest first:
	// Now Playing's and the desktop lyrics' (lyric_sweep.go); deskClock
	// is lyricClock for the desktop lyrics, whose frames come at times
	// of their own.
	lyricClock lyricClock
	// chisu is the page 尺素 last laid out, and chisuCam its camera.
	chisu    *chisuPage
	chisuCam chisuCam
	// scene is what 换景 keeps between frames.
	scene     sceneState
	sweepLaid [4]*sweepLayout
	deskClock lyricClock
	// deskLit is how many characters of the line sung standing on the
	// desktop have been sung, while it is laid out, or -1 (deskColumn).
	deskLit float32
	// sweepPosFixed is where the music is, for lyricNow, in tests without a player.
	sweepPosFixed   time.Duration
	queueList       ui.ListState
	queueAt         int           // the row of the queue pane last scrolled to, -1 while it is hidden
	more            moreState     // what 1.2.13's additions keep (more_state.go)
	loginKnown      *bool         // whether the app starts at login, once asked
	sideDragging    bool          // the sidebar's edge is being dragged
	shownTracks     []model.Track // the songs the page lists now, for choosing among them
	actingRow       int           // while a song's menu is made, its row in the playlist, from 1; 0 none
	recent          recentState   // the songs played on this computer
	privateCloud    privateCloudState
	exportingServer bool
	outputList      outputList // the audio outputs, as last listed

	volume     float64
	volumeOpen bool        // the volume popover of the player bar shows
	editing    bool        // a text editor in the main window has focus this frame
	effects    effectsView // the pane of the sound effects
	auto       autoState   // the effects chosen for the song playing
	mutedFrom  float64
	volumeSave *time.Timer // keeps the volume a moment after it last moved

	rowBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	glowColor             ui.Color     // the color of Now Playing's glow, from the cover's
	menu                  paneMenu     // the menu open, if one is (ui_pane.go)
	npPill                ui.Rect      // where the tab chosen is, in the row of tabs
	barBox                ui.Rect      // where the player bar is, which Now Playing grows from
	barSpot, npSpot       flightSpot   // what stays as it grows, in the bar and in the view
	npK                   float32      // how far Now Playing has opened, from 0 to 1
	npCoverScale          float32      // how its cover stands, which the flight lands at
	motion                int          // how much the app moves, in this frame
	mk                    motionKit    // what the motion of the app keeps from frame to frame (motion_kit.go)
	reveal                *themeReveal // light turning dark or back, revealed from the control (theme_reveal.go)
	dialogScaling         bool         // the dialog being built grows in (scalingBody)
	dialogsUp             int          // how many dialogs this frame built so far
	dialogFlying          bool         // the dialog being built flies out of what opened it, dialogFlyK of the way
	dialogFlyK            float32
	playFlies             func(ui.Element)   // what hides the play button being built as it flies
	pageDir               int                // the way the page last changed: 1 in, -1 back, 0 across
	feedback              feedbackState      // the message being written, in the settings
	deskWin, miniWin      *mygo.Window       // the windows that float, once opened
	splashed              bool               // the record has come in, as the app started
	splashAt              time.Time          // when it started to
	appIconKey            appIconKey         // which icon the taskbar or Dock was given (syncAppIcon)
	appIconSet            bool               // whether syncAppIcon has run at least once
	customIconAt          time.Time          // when the listener's own icon was last chosen, to read it again
	miniScrub             scrubState         // the progress of the mini window
	morph                 floatMorph         // the player on its way to or from it
	deskBtn               ui.Rect            // the player bar's button of the desktop lyrics, while it shows
	deskFly               deskFlight         // the desktop lyrics on their way out of it or back
	deskLineAt            ui.Rect            // where the desktop lyrics laid out their line last
	deskStood             []deskStood        // where the standing lyrics laid out each character last
	deskSlider            deskSlideState     // how far the desktop lyrics' long line has slid (desk_scroll.go)
	pageImg               pageImageState     // the main window's own background picture, as loaded
	pageImgOut            pageImageState     // the picture that was the background, fading out as none is chosen
	pageGallery           pageGallery        // the pictures kept for it, in a gallery (page_gallery.go)
	desk                  deskState          // the desktop lyrics' unlock button, and what they keep out of the way of
	sleep                 sleepState         // the timer that pauses the music
	keys                  shortcutState      // the global keys and the menu keys
	spin                  discState          // how far the bar's cover has turned
	npPointer             bool               // the pointer is over Now Playing
	npTopShown            bool               // Now Playing top bar controls are visible this frame
	headAt                ui.Rect            // where the cover of the page's header is
	cameFrom              cardOrigin         // the card this page was opened from
	restoreY              float32            // how far to scroll the page coming back
	keeps                 []pageKeep         // how the pages back and forward were left (nav_keep.go)
	keepRow               int                // the row of trackList to show at the top, coming back, or 0
	dlLayout              downloadLayoutView // the settings' rows of how downloads are laid out
	localFiles            atomic.Value       // the listener's files the player plays songs from (local_match.go)
	plView                plView             // how the playlist open is searched and sorted
	headGone              float32            // how far the page's header has scrolled away
	rowsRoute             route              // the page whose list last came in
	rowsAt                time.Time          // when it started to
	rowsPending           bool               // waiting for trackList's first layout
	rowsWaited            time.Time          // since when
	rowsStart, rowsCount  int                // the first song and count in the entrance batch
	sideColor             ui.Color           // what the sidebar shows, as it eases
	flight                coverFlight        // a cover on its way to the page it opens
	heldRoute             route              // the page opened from a card
	heldURL               string             // and the cover the card gave it
	playSpot              ui.Rect            // where the play button last built is
	backdropCache         backdropCache      // the backdrop of Now Playing, as last painted
	pageGlass             pageGlass          // the cover the cover backgrounds show, as it changes
	windowMaterial        mygo.Vibrancy
	npArt                 *artwork     // the cover whose colors Now Playing shows
	npCoverState          coverState   // the cover of Now Playing, as it is tilted and flicked
	wallState             wallState    // the wall of the queue's covers, as it is dragged
	captions              captionState // the episode playing's captions, and the model that writes them
	automix               automixState // the models of smart transitions, and the helper running them
	sig                   playerSig
	quitting              bool
	cleanedUp             bool

	settings     settings
	settingsView settingsView    // the settings panel
	shownLines   shownCache      // the lyrics shown, without credits if hidden
	update       updateState     // the update pane, and the update it found
	whatsNew     whatsNewState   // what the version updated to brought, said once
	cacheUsed    int64           // the bytes the song cache takes, -1 until measured
	otherUsed    int64           // and the pictures' (art_disk.go)
	updates      bool            // show update controls
	fontList     []uiFont        // the fonts on offer here (fontChoices)
	fontsLoaded  map[string]bool // the fonts of files registered, by id (loadFont)

	// The songs saved to disk, the ones on their way there, and where both
	// are kept.
	dl  downloadState
	lib localLibrary
	// The covers the listener chose for their playlists and songs.
	ownCovers ownCovers
	opened    *openedFiles // the songs opened with Cloudy, coming in

	restored     bool           // playback picked up where it was left
	savedSession string         // the session as last kept
	sessionDue   bool           // a save of the session is due
	sessionIO    *sessionWriter // serialized background writer for periodic session/resume saves
	resume       resumeState    // where playlists were left (#145)

	listen         listenState // 听歌账本: every play, by week (listen_log.go)
	searchFocus    bool        // the search has the focus, for Esc to leave it
	minSize        [2]int      // the main window's least size, as last set (ui_zoom.go)
	queueAdding    bool        // the queue's drawer of playlists to add it to is open
	lyricDownload  lyricDownloadState
	progressAt     progressShown // what the taskbar button last showed of the song
	progressActive *atomic.Bool  // whether followProgress should poll on the main thread
	progressWake   chan struct{} // wakes followProgress when playback resumes
	progressStop   chan struct{} // stops followProgress on quit

	fitArea  mygo.Rectangle // the work area of the screen the main window was last fit to
	moveRest *time.Timer    // runs as the main window rests from a move
}

// Update schedules the callback asynchronously and already redraws the
// main window. Changes shared with floating views notify them separately.
func (a *app) post(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.syncThumbs()
	})
}

// postQuiet returns a post that runs fn on the main thread but redraws
// only if shown, asked there, says what fn changed is on screen: progress
// every tenth of a second that nothing shows wakes no window.
func (a *app) postQuiet(shown func() bool) func(func()) {
	return func(fn func()) {
		if a.win == nil {
			return
		}
		mygo.RunOnMain(func() {
			fn()
			if shown() {
				a.invalidateWindows(redrawMain)
			}
		})
	}
}

type redrawTarget uint8

const (
	redrawMain redrawTarget = 1 << iota
	redrawTray
	redrawNotch
	redrawDesk
	redrawMini
	redrawMiniMore

	redrawLyrics   = redrawMain | redrawDesk | redrawMini
	redrawPlayback = redrawLyrics | redrawTray | redrawNotch | redrawMiniMore
)

type redrawWindow interface {
	IsVisible() bool
	IsMinimized() bool
	Invalidate()
}

func invalidateIfShown(w redrawWindow) {
	if w.IsVisible() && !w.IsMinimized() {
		w.Invalidate()
	}
}

// Page edits and toasts belong to the main UI and its transient tray menu.
// Playback, lyrics and art changes explicitly name the other views involved.
func (a *app) redraw() { a.invalidateWindows(redrawMain | redrawTray) }

func (a *app) invalidateWindows(dirty redrawTarget) {
	// The tray popup is detached before being hidden.
	if dirty&redrawTray != 0 && a.trayPopup != nil {
		a.trayPopup.Invalidate()
	}
	if dirty&redrawMain != 0 && a.win != nil {
		invalidateIfShown(a.win)
	}
	if dirty&redrawNotch != 0 && a.notch != nil && a.notch.win != nil {
		invalidateIfShown(a.notch.win)
	}
	if dirty&redrawDesk != 0 && a.deskWin != nil {
		invalidateIfShown(a.deskWin)
	}
	if dirty&redrawMini != 0 && a.miniWin != nil {
		invalidateIfShown(a.miniWin)
	}
	if dirty&redrawMiniMore != 0 && a.more.miniMore.win != nil {
		invalidateIfShown(a.more.miniMore.win)
	}
}

// The first asynchronous lyrics result may arrive without a player Changed
// notification. A paused desktop or mini player has no animation to wake it.
func (a *app) postPlayer(fn func()) {
	a.post(func() {
		before, ready := a.pl.Lyrics()
		fn()
		after, loaded := a.pl.Lyrics()
		if ready != loaded || len(before) != len(after) || len(after) > 0 && &before[0] != &after[0] {
			a.invalidateWindows(redrawLyrics &^ redrawMain)
		}
	})
}

func (a *app) coverReady(url string, backdrop bool) {
	// Most completed requests are list thumbnails. Only the floating queue
	// can show a song other than the current one.
	var dirty redrawTarget
	if !backdrop && a.more.miniMore.win != nil {
		dirty |= redrawMiniMore
	}
	pic, _ := coverfile.LocalSize(url)
	if tr := a.pl.Current(); tr != nil && tr.Album.PicURL == pic {
		if backdrop {
			dirty |= redrawDesk | redrawMini
		} else {
			dirty |= redrawTray | redrawNotch | redrawMini
		}
	}
	a.invalidateWindows(dirty)
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if automationQuiet() {
		// The AI's press, which leaves the window where it is.
		return
	}
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// Run runs the app until it quits.
func Run() error {
	if runtime.GOOS == "linux" {
		prepareLinuxDesktop()
	}
	independent = true
	// MyGo uses this technical name for PathUserData, updates and single-instance identity.
	if !isTestName(mygo.App.Name()) {
		mygo.App.SetName("Cloudy Music")
	}
	disableImplicitNetwork()
	if err := prepareIsolatedProfile(); err != nil {
		return err
	}
	a := &app{
		lyricAt:        -1,
		queueAt:        -1,
		cacheUsed:      -1,
		otherUsed:      -1,
		progressActive: new(atomic.Bool),
	}
	// One Cloudy at a time: launched again, it shows the window of the one
	// running, from the tray too, and goes. An update starts the new
	// version after the old one let go of the lock.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		// Started out of sight (the MCP server, in the background): the
		// window stays where it is.
		if hasArg(args, localCloudFlag) && a.win != nil {
			a.openMain()
			a.openLocalCloud()
			return
		}
		if !hasArg(args, "--hidden") {
			a.openMain()
		}
	})
	a.listenForOpenedFiles()
	// After the lock, and in the data directory where it stays.
	startCrashLog()
	mygo.App.SetLanguages(appLanguage)
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		a.settings.writer = &settingsWriter{failed: func(error) {
			a.post(func() { a.say("settings", "保存设置失败，请检查目录写入权限") })
		}}
		a.updates = true
		a.applySessionIsolation()
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			diag.Start(dir)
		}
		ui.SetIgnoreReduceMotion(a.settings.IgnoreSystemMotion)
		a.applyOutput()
		a.settings.applyAppearance()
		a.loadFont()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		a.art.ready = a.coverReady
		if dir := otherCacheDir(a.settings.CacheFolder); dir != "" {
			a.art.disk = newArtDisk(dir, int64(a.settings.OtherCacheMB)<<20)
		}
		if isolatedProfile {
			a.pl = player.NewIsolated(a.postPlayer)
		} else {
			a.pl = player.New(a.postPlayer)
		}
		a.pl.Independent = true
		coverfile.Remote = a.fetchIndependentCover
		a.pl.PodcastSpeed = a.settings.PodcastSpeed
		a.pl.SetEffects(a.currentEffects(), false)
		a.pl.Quality = func() string {
			if a.sources.config.PreferHiRes {
				return "hires"
			}
			return "lossless"
		}
		a.useOwnLyrics()
		a.useMediaCover(false)
		a.useOwnCovers()
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.Crossfade = a.crossfade
		a.pl.Smart = a.smartTransition
		a.pl.BuildUp = func() bool { return a.settings.BuildUp }
		a.useAutomix()
		a.pl.Cache = newSongCache(a.settings.CacheFolder, a.settings.CacheMB)
		a.pl.Loud = openLoudness()
		a.pl.Curves = openCurves()
		// 换景 sets each part of a song by how loud it is.
		a.pl.WantCurve = func() bool { return a.settings.StageStyle == "scene" }
		go player.DropStreamSpools()
		a.pl.LocalFile = a.playbackFile
		a.noteDownloadsAtStart()
		a.pl.SongStopped = func() {
			a.sleep.minutes = 0
			a.say("sleep", "定时结束，本首播完后已暂停")
		}
		a.pl.Skipped = func(t model.Track) { a.say("skip", "已跳过无法播放的「"+t.Name+"」") }
		a.pl.Changed = func() {
			a.keepSession()
			if a.pl.Ready() && a.pl.Playing() {
				a.autoFollow()
			}
			a.syncThumbs()
			a.noteIndependentPlay()
			if a.deskWin != nil && a.desk.stop != nil && a.desk.idle && a.pl.Playing() {
				a.deskTick()
			}
			// 暂停后的桌面歌词已停止定时刷新，恢复播放时需唤醒其他窗口。
			a.invalidateWindows(redrawPlayback)
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		a.windowMaterial = a.settings.mainWindowMaterial()
		startHidden := a.startsHidden()
		a.art.setHidden(startHidden)
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         playerName(),
			Width:         1180,
			Height:        780,
			MinWidth:      mainMinW,
			MinHeight:     mainMinH,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight:    buttonsHeight,
			HideWindowButtons: runtime.GOOS == "windows",
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             a.windowMaterial,
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
			// Started at login, as the listener asked: to the tray.
			Hidden: startHidden,
		})
		a.fitZoom()
		a.setMenu()
		a.initLibrary()
		a.initSources()
		if a.settings.readErr != nil {
			a.say("settings", "设置文件暂时读不到，本次使用默认设置且不会保存，请稍后重新打开")
		}
		if isolatedProfile {
			a.pl.Listened = func(track model.Track, _ time.Duration, ended bool) {
				if ended {
					last := describeAutomationTrack(track)
					a.autoLastEnded = &last
				}
			}
			quitWithParent()
		}
		a.syncAutomation()
		a.applyGlobalKeys()
		if !isolatedProfile {
			a.watchAltTab()
		}
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		}
		a.win.OnShow(func() {
			a.art.setHidden(false)
			a.win.Invalidate()
			a.syncDock()
		})
		a.win.OnRestore(func() {
			a.win.Invalidate()
			a.post(a.fitMoved)
		})
		a.win.OnMove(a.mainMoved)
		// Zoomed while it was maximized, it comes back at its old size.
		fit := func() { a.post(a.fitMoved) }
		a.win.OnUnmaximize(fit)
		a.win.OnLeaveFullScreen(fit)
		a.win.OnHide(func() {
			a.syncDock()
			a.releaseHidden(true)
		})
		// The listener may have deleted or moved files meanwhile.
		a.win.OnFocus(func() { a.post(a.checkOrigins) })
		a.win.OnBlur(func() {
			a.releaseAfter(blurDelay, eventWorth)
		})
		a.win.OnMinimize(func() {
			a.releaseHidden(false)
		})
		a.listenForDrops()
		a.opened.start(a.playOpenedFiles)
		mygo.Power.OnSuspend(func() {
			// Snapshot on the UI thread, leave I/O to the session writer.
			if !a.quitting && a.restored {
				a.saveSession()
			}
		})
		mygo.Power.OnResume(a.refreshAfterWake)
		a.watchQuiet()
		a.noteVersion(mygo.App.Version())
		a.scheduleUpdateCheck(12 * time.Second)
		a.loadLibraryLater()
		if hasArg(os.Args, localCloudFlag) {
			a.openLocalCloud()
		}
		a.scanDownloadsSoon()
		a.applyTray()
		// A failed tray leaves no way back after an automatic login.
		// An explicit background launch must remain hidden.
		if restoreLoginWindow(runtime.GOOS, startHidden, a.tray != nil, isolatedProfile, hasArg(os.Args, "--hidden")) {
			a.showMain()
		}
		a.syncDock()
		a.applyDeskLyrics()
		mygo.Screen.OnDisplaysChanged(func() {
			a.post(func() {
				a.fitZoom()
				a.refitFloats()
			})
		})
		// The thumbnail's buttons, and their glyphs as the taskbar turns
		// light or dark.
		a.readTaskbarDark()
		a.readSysAccent()
		mygo.Theme.OnUpdated(func() {
			a.post(func() {
				a.readTaskbarDark()
				a.readSysAccent()
			})
		})
		// A window restored in full screen (by a run that ended in it) is
		// known to be, so that F11 takes it out.
		a.npFull = a.win.IsFullScreen()
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// or the tray's brings it back. A Linux desktop without a tray
		// has neither, so there closing it quits, as it does wherever the
		// listener asked for that (settings.CloseQuits).
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			if !a.settings.CloseQuits && (runtime.GOOS == "darwin" || a.tray != nil) {
				a.hideMain()
			} else {
				mygo.App.Quit()
			}
		})
	})
	if !isolatedProfile {
		a.followProgress()
	}
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.cleanupOnQuit()
	})
	// Windows ending the session (shutting down, signing out) ends the app
	// without a quit: what was kept would be lost, the volume back at 80%
	// at every start (a viewer, 1.3.2).
	mygo.App.OnQuit(func() {
		a.cleanupOnQuit()
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.closeTrayPopup()
		if a.tray != nil {
			t := a.tray
			a.tray = nil
			t.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	return mygo.App.Run()
}

// cleanupOnQuit releases native hooks, timers, floating windows, helper
// processes and pending state once across OnBeforeQuit and OnQuit (session end).
func (a *app) cleanupOnQuit() {
	a.quitting = true
	if a.cleanedUp {
		return
	}
	a.cleanedUp = true
	a.opened.stop()
	a.privateCloud.stopAutoTimers()
	a.privateCloud.stopAccountPolling()
	a.stopMoveRest()

	// Out of full screen before the window's state is kept, or the next run
	// opens in it.
	a.setNpFull(false)
	a.stopAutomation()
	a.releaseGlobalKeys()
	a.unwatchAltTab()
	a.stopProgress()
	a.stopMemRelease()
	a.stopSleep()
	if a.volumeSave != nil {
		a.volumeSave.Stop()
		a.volumeSave = nil
	}
	if a.lib.changed != nil {
		a.lib.changed.Stop()
		a.lib.changed = nil
	}
	if a.art != nil {
		a.art.stop()
		if a.art.disk != nil {
			a.art.disk.stop()
		}
	}
	a.endMiniResize()
	a.stopDeskWatch()
	a.closeDeskMore()
	a.closeMiniMore()
	a.closeTrayPopup()
	a.dropFloat(&a.morph.win)
	a.dropFloat(&a.deskFly.win)
	a.dropFloat(&a.deskWin)
	a.dropFloat(&a.miniWin)
	if a.notch != nil {
		if a.notch.unwatch != nil {
			a.notch.unwatch()
			a.notch.unwatch, a.notch.watched = nil, false
		}
		a.dropFloat(&a.notch.win)
	}
	a.stopLibraryWatch()
	a.stopAutomix()
	if write := a.transcriptWrite(); write != nil {
		write()
	}
	a.stopCaptions()
	a.sources.packs.stop()
	a.sources.lx.stop()
	a.shutdownOffline()
	a.flushCloudProgressOnQuit(500 * time.Millisecond)
	a.privateCloud.cancelPending()
	a.stopManagedBridge()
	a.flushLibrary()
	if srv := a.privateCloud.server; srv != nil {
		srv.Close()
		a.privateCloud.server = nil
	}
	a.settings.Volume = a.volume
	a.settings.saveNow()
	a.flushSession()
	if a.pl != nil && a.pl.Playing() {
		a.pl.TogglePlay()
	}
	if a.tray != nil {
		t := a.tray
		a.tray = nil
		t.Destroy()
	}
}
