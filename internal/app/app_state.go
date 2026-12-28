package app

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
)

// The app's state, grouped by what it is for.

// downloadState is the songs saved to disk, the ones on their way there,
// and where both are kept.
type downloadState struct {
	rows      queueRowsKept // the queue window's rows (ui_job_queue.go)
	items     []download.Item
	loaded    bool
	err       string
	queue     jobQueue[model.Track, songKey]
	fetch     downloadFetcher
	artDir    string // where covers found in the folder are kept
	index     string // where the index of downloaded songs is kept
	box       ui.Handle
	pathDraft string // the folder path being typed in the settings
	view      queueWindow
	deletion  downloadDelete
	confirm   downloadConfirm
	// The folder being read: scanning is the scan's number while it runs,
	// scanGen the last begun; scanned says how far it has read.
	scanning, scanGen int
	scanned           *scanCount
	// files is the file of each song in items, by its ID, for the player,
	// which reads it off the window's goroutine; noteDownloads keeps it.
	files atomic.Value // map[string]string
	// origins says which online song each file downloaded is.
	origins downloadOrigins
	// rev counts the changes to items; tracks are they as the player
	// queues them, made once for tracksRev, not each frame.
	rev, tracksRev int
	tracks         []model.Track
	// Cached summary stats of items, keyed by rev (and length fallback for
	// tests that assign items directly), so render frames never run os.Stat.
	statsRev, statsLen int
	totalBytes         int64
	totalDur           time.Duration
	scanNotify         bool
}

// scanCount is how many of how many songs a scan has read, as it reads.
type scanCount struct{ done, all atomic.Int64 }

// sleepState is the timer that pauses the music once the time set is up.
type sleepState struct {
	timer   *time.Timer
	at      time.Time // when
	minutes int       // what the listener chose
}

// shortcutState is the global keys and the menu keys.
type shortcutState struct {
	bound       map[string]string // the global key registered for each action
	held        []string          // the global keys held, to let them go
	taken       map[string]bool   // the actions all of whose keys other apps hold
	unavailable map[string]bool   // actions the desktop cannot register
	holder      string            // who holds them, as said to the listener, or "" when it is not known
	setup       shortcutEditor
	paused      bool             // the global keys and menu keys are let go, for a recording
	items       []*mygo.MenuItem // the menu items with keys of their own
}

// settingsView is the state of the settings panel, apart from the settings.
type settingsView struct {
	// confirming is the key of the action that takes something away
	// asking again since confirmAt (settingsKit.confirm).
	confirming string
	confirmAt  time.Time
	open       bool
	// fromNp is whether Now Playing's gear opened them, where the category
	// chosen is kept for the gear (keepNpGear).
	fromNp bool
	// drawn is whether the pane was drawn last frame, its exit included:
	// its switches keep the cover's color until it is gone (#97).
	drawn  bool
	tab    settingsCategory
	scroll [settingsCategoryCount]ui.ScrollState
	// query is what is searched in the settings, searchBox its field, and
	// searchScroll how far what it found is scrolled.
	query        string
	searchBox    ui.Handle
	searchScroll ui.ScrollState
	dirtySlider  string                 // the slider waiting for release
	accentDraft  accentPick             // the color well open, and the color it shows
	fontPick     fontPicker             // the dialog of the system's fonts
	fontLang     int                    // the language of the fonts the settings show (fontLangs)
	confirmGlass bool                   // asking before enabling global liquid glass
	materialOpen bool                   // the parts of the material show, to set each
	latentOpen   bool                   // the rows that set 隐现 out show
	thumbs       map[string]*sceneThumb // the backdrops' pictures on their cards
	preview      npPreview              // Now Playing in small, at the head of its page
	viewTop      float32                // the top of the page's view, as last laid out
	glassPv      npPreview              // the glass in small, over the two sliders that set it
}
