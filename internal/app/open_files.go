package app

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// openedFiles are the songs opened with Cloudy from the file manager, as
// they come: one at a time, a launch each, which the single instance hands
// on. Those that come together play together.
type openedFiles struct {
	ctx             context.Context
	cancel          context.CancelFunc
	mu              sync.Mutex
	paths           []string
	timer           *time.Timer
	generation      uint64
	deliver         func([]string)
	loading, closed bool
}

// openedTogether is how long after one opened song the next still comes
// with it: the file manager opens a selection one file at a time.
const openedTogether = 400 * time.Millisecond

// listenForOpenedFiles plays the songs opened with Cloudy. Registered before
// the app runs, it hears those it was launched with too.
func (a *app) listenForOpenedFiles() {
	a.opened = newOpenedFiles()
	mygo.App.OnOpenFile(a.opened.add)
}

// File-manager and drag-and-drop workers share the window's lifetime.
func newOpenedFiles() *openedFiles {
	ctx, cancel := context.WithCancel(context.Background())
	return &openedFiles{ctx: ctx, cancel: cancel}
}

func (o *openedFiles) add(path string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.closed && path != "" {
		o.paths = append(o.paths, path)
		o.schedule()
	}
}

// Start only after the main window and player have been initialized.
// A file-open notification can precede the application's ready callback.
func (o *openedFiles) start(deliver func([]string)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.closed {
		o.deliver = deliver
		o.schedule()
	}
}

func (o *openedFiles) schedule() {
	if o.deliver == nil || o.loading || len(o.paths) == 0 {
		return
	}
	if o.timer != nil {
		o.timer.Stop()
	}
	o.generation++
	gen := o.generation
	o.timer = time.AfterFunc(openedTogether, func() { o.flush(gen) })
}

func (o *openedFiles) flush(gen uint64) {
	o.mu.Lock()
	// Stop does not wait for a callback already racing a later notification.
	if gen != o.generation || o.timer == nil {
		o.mu.Unlock()
		return
	}
	paths, deliver := o.paths, o.deliver
	o.paths, o.timer, o.loading = nil, nil, true
	o.mu.Unlock()
	deliver(paths)
	o.mu.Lock()
	o.loading = false
	o.schedule()
	o.mu.Unlock()
}

func (o *openedFiles) stop() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.timer != nil {
		o.timer.Stop()
	}
	o.closed, o.timer, o.paths, o.deliver = true, nil, nil, nil
	if o.cancel != nil {
		o.cancel()
	}
}

func (a *app) playOpenedFiles(paths []string) {
	ctx := a.opened.ctx
	if ctx.Err() != nil {
		return
	}
	art := ""
	if cache, err := mygo.App.Path(mygo.PathCache); err == nil {
		art = filepath.Join(cache, "local-covers")
	}
	tracks, other := droppedTracksContext(ctx, paths, art)
	if ctx.Err() != nil {
		return
	}
	a.post(func() {
		if !a.quitting {
			a.playOpened(tracks, other)
		}
	})
}

// playOpened brings the main window, out of the mini window too, and plays
// the songs opened.
func (a *app) playOpened(tracks []model.Track, other int) {
	a.openMain()
	a.playDropped(tracks, other)
}

// Use a separate registration so both builds can coexist.
const appIdentifier = "com.markio520.cloudymusic"
