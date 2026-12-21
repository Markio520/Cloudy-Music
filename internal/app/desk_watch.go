package app

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	deskWatchActive = 120 * time.Millisecond
	deskWatchSlow   = time.Second
)

type deskFitCache struct {
	valid     bool
	text      string
	hasWords  bool
	wordsN    int
	size      float32
	family    string
	vertical  bool
	standRoom float32
	fitSize   float32
	scroll    bool
}

type deskNextSizeCache struct {
	valid  bool
	text   string
	size   float32
	family string
	out    float32
}

type deskColsCache struct {
	valid   bool
	text    string
	size    float32
	weight  int
	room    float32
	family  string
	fitSize float32
	cols    [][]deskPiece
}

type deskShapeCache struct {
	fit  deskFitCache
	next [2]deskNextSizeCache
	cols [3]deskColsCache
}

// deskState is what the desktop lyrics follow outside their window: the
// pointer over them while they are locked, which lets nothing else through
// to them, and whether a game or a video is full screen in front.
type deskState struct {
	stop      chan struct{} // stops watchDesk
	wake      chan struct{} // wakes watchDesk when idle sleep ends
	placed    mygo.Point    // where placeDesk last put the window
	placedSet bool          // and the window hasn't been moved since
	near      bool          // the pointer is over the locked lyrics
	// unlockWin is the button that unlocks locked lyrics, in a window of
	// its own over theirs while the pointer is over them, and unlockSince
	// when it last showed, for it to come in.
	unlockWin   *mygo.Window
	unlockSince time.Time
	covered     bool      // something full screen is in front
	checked     time.Time // when that was last asked
	idle        bool      // nothing plays, and they hide then
	idleSince   time.Time // when nothing has played since, or zero
	vertical    bool      // the window is made standing up
	// moreAt is the tools' more button, in the window; moreWin the panel
	// it opens, and moreShut when that last closed.
	moreAt ui.Rect
	bodyAt ui.Rect // the lyrics, lying or standing, in the window
	// toolsAt is the tools' capsule over unlocked lyrics, in the window,
	// over whether the pointer is over the lyrics, which shows it; through
	// that the window lets the pointer through, being away from both.
	toolsAt ui.Rect
	// place is where the tools are (desk_edge.go); turnShift is how much
	// lower than DeskY the window goes as the lyrics turn.
	place     deskPlace
	turnShift int
	drag      deskDrag // the lyrics dragged by the pointer (deskDraggable)
	moves     int      // the listener's moves of the window, for deskSettleSoon
	over      bool
	through   bool
	moreWin   *mygo.Window
	moreShut  time.Time
	more      deskMore
	swap      deskSwap // the lying line changing (desk_options.go)

	shapeCache deskShapeCache

	// gpu is whether the lyrics paint on the GPU, as last painted, once
	// gpuKnown: a line sliding fades as one there (deskFadeAsOne).
	gpu, gpuKnown bool

	// watchInterval is the desired watchDesk tick period in nanoseconds (0 = suspended while idle).
	watchInterval *atomic.Int64
}

func (a *app) deskWatchInterval() time.Duration {
	if a.desk.idle && (a.pl == nil || !a.pl.Playing()) {
		return 0
	}
	if a.deskWin == nil || a.desk.idle || a.desk.covered || !a.deskWin.IsVisible() {
		return deskWatchSlow
	}
	if a.settings.DeskLock && a.settings.DeskNoUnlock && a.settings.DeskDown {
		return deskWatchSlow
	}
	return deskWatchActive
}

func (a *app) wakeDeskWatch() {
	if a.desk.wake != nil {
		select {
		case a.desk.wake <- struct{}{}:
		default:
		}
	}
}

// watchDesk follows, while the desktop lyrics are open, the pointer over
// them and what is full screen, from a clock off the main thread: the
// window, locked, hears nothing of the pointer, and drawing it on a clock
// would take frames from a game. When the lyrics are hidden while idle and
// paused, the ticker parks completely until playback or settings wake it.
func (a *app) watchDesk() {
	a.stopDeskWatch()
	stop := make(chan struct{})
	wake := make(chan struct{}, 1)
	a.desk.stop = stop
	a.desk.wake = wake
	iv := new(atomic.Int64)
	iv.Store(int64(deskWatchActive))
	a.desk.watchInterval = iv
	go func() {
		cur := deskWatchActive
		t := time.NewTicker(cur)
		defer t.Stop()
		running := true
		for {
			want := time.Duration(iv.Load())
			if want <= 0 {
				if running {
					t.Stop()
					running = false
				}
				select {
				case <-stop:
					return
				case <-wake:
					if next := time.Duration(iv.Load()); next > 0 {
						cur = next
					} else {
						cur = deskWatchActive
					}
					t.Reset(cur)
					running = true
				}
				continue
			}
			if !running || want != cur {
				cur = want
				t.Reset(cur)
				running = true
			}
			select {
			case <-stop:
				return
			case <-wake:
			case <-t.C:
				mygo.RunOnMain(a.deskTick)
			}
		}
	}()
}

// stopDeskWatch stops watchDesk, as the lyrics close.
func (a *app) stopDeskWatch() {
	if a.desk.stop != nil {
		close(a.desk.stop)
		a.desk.stop = nil
	}
	a.desk.wake = nil
	a.desk.near, a.desk.covered, a.desk.idle = false, false, false
	a.desk.idleSince = time.Time{}
	a.dropFloat(&a.desk.unlockWin)
}

// deskMayTouchTaskbar reports whether a window at b overlaps the taskbar band
// (outside its display's WorkArea) or sits along a display edge (for auto-hide
// taskbars). When false, keepOverTaskbar can be skipped completely.
func deskMayTouchTaskbar(b mygo.Rectangle) bool {
	if !mygo.App.IsReady() {
		return true
	}
	d := mygo.Screen.DisplayMatching(b)
	wa := d.WorkArea
	if wa.Width <= 0 || wa.Height <= 0 {
		return true
	}
	if b.X < wa.X || b.Y < wa.Y || b.X+b.Width > wa.X+wa.Width || b.Y+b.Height > wa.Y+wa.Height {
		return true
	}
	if wa == d.Bounds {
		// Auto-hide taskbar: only check when close to a display edge.
		const edge = 8
		return b.X <= d.Bounds.X+edge || b.Y <= d.Bounds.Y+edge ||
			b.X+b.Width >= d.Bounds.X+d.Bounds.Width-edge ||
			b.Y+b.Height >= d.Bounds.Y+d.Bounds.Height-edge
	}
	return false
}

// deskTick is a tick of watchDesk, on the main thread.
func (a *app) deskTick() {
	defer func() {
		if a.desk.watchInterval != nil {
			next := a.deskWatchInterval()
			prev := time.Duration(a.desk.watchInterval.Swap(int64(next)))
			if next > 0 && prev <= 0 {
				a.wakeDeskWatch()
			}
		}
	}()
	w := a.deskWin
	if w == nil || a.desk.stop == nil {
		a.showDeskUnlock(false)
		return
	}
	s := &a.settings
	now := time.Now()
	// Nothing playing a moment, not between two songs, they go.
	switch {
	case !s.DeskHideStopped || a.pl.Playing():
		a.desk.idleSince = time.Time{}
	case a.desk.idleSince.IsZero():
		a.desk.idleSince = now
	}
	if idle := !a.desk.idleSince.IsZero() && now.Sub(a.desk.idleSince) >= 1500*time.Millisecond; idle != a.desk.idle {
		a.desk.idle = idle
		a.applyDeskLyrics()
	}
	if now.Sub(a.desk.checked) >= time.Second {
		a.desk.checked = now
		if covered := !s.DeskOverFullscreen && fullscreenInFront(w.NativeHandle()); covered != a.desk.covered {
			a.desk.covered = covered
			a.applyDeskLyrics()
		}
	}
	if !s.DeskDown && w.IsVisible() && a.deskFly.win == nil {
		// Left on the taskbar, over it, as it comes over them (#360): the
		// unlock button first, for the lyrics to go under it.
		if u := a.desk.unlockWin; u != nil && u.IsVisible() && deskMayTouchTaskbar(u.Bounds()) {
			keepOverTaskbar(u.NativeHandle())
		}
		if deskMayTouchTaskbar(w.Bounds()) {
			keepOverTaskbar(w.NativeHandle())
		}
	}
	if !w.IsVisible() || !s.DeskLock || a.deskFly.win != nil {
		a.desk.near = false
		a.showDeskUnlock(false)
		if w.IsVisible() && !s.DeskLock {
			a.deskPassAround(w)
		}
		return
	}
	p := mygo.Screen.CursorScreenPoint()
	b := w.Bounds()
	in := func(r mygo.Rectangle) bool {
		return p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.Width && p.Y < r.Y+r.Height
	}
	near := in(b)
	if u := a.desk.unlockWin; u != nil && u.IsVisible() && in(u.Bounds()) {
		near = true // over the button, which may reach past the window
	}
	a.desk.near = near
	// With no unlock button, a pointer over them in a game unlocks nothing
	// (#255): the tray's menu, the shortcut or the settings do.
	a.showDeskUnlock(near && !s.DeskNoUnlock)
}

// deskUnlockSize is how large the unlock button's window is: the button,
// and room for its shadow.
const deskUnlockSize = 52

// showDeskUnlock shows the button that unlocks locked lyrics, over them
// where their tools are, or hides it. The lyrics' window lets the pointer
// through all the while; the button has a window of its own, which takes
// it. The lyrics' window took the pointer itself over where the button
// showed in it, as a clock found it there: a click just as the pointer
// got there, or before the button had been laid out, went through to what
// was under it, and the button could not be pressed (1.3.9).
func (a *app) showDeskUnlock(on bool) {
	u := a.desk.unlockWin
	if !on {
		if u != nil && u.IsVisible() {
			u.Hide()
		}
		return
	}
	b := a.deskWin.Bounds()
	t := a.deskToolsNow()
	x, y := b.X+int(t.X+t.W/2)-deskUnlockSize/2, b.Y+int(t.Y+t.H/2)-deskUnlockSize/2
	if a.desk.vertical {
		y = b.Y + int(t.Y) + 15 - deskUnlockSize/2 // by the first of them
	}
	if u == nil {
		u = a.floatWindow(" 解锁桌面歌词", x, y, deskUnlockSize, deskUnlockSize, a.deskUnlockView, func() {
			a.showDeskUnlock(false)
		})
		showAtOnce(u.NativeHandle())
		a.desk.unlockWin = u
	}
	if u.IsVisible() {
		if ub := u.Bounds(); ub.X != x || ub.Y != y {
			u.SetPosition(x, y)
		}
		return
	}
	a.desk.unlockSince = time.Now()
	u.Show()
	// A flyout shows by its anchor: over the lyrics, and over them in
	// front, both always on top.
	u.SetPosition(x, y)
	// Kept on the desktop, the lyrics are under the other windows: the
	// button with them, just over them, not over what covers them (#233).
	u.SetAlwaysOnTop(!a.settings.DeskDown)
	a.sinkDesk()
	u.Invalidate()
}

// deskHitPad is how far around the lyrics, and their tools, unlocked lyrics
// take the pointer.
const deskHitPad = 12

// deskPassAround lets the pointer through unlocked lyrics' window where
// nothing of them shows: the window is far larger than the line it shows,
// and clear all around it, which took the clicks meant for what is under
// it, the player bar's own buttons or the taskbar (1.3.9). Over the lyrics,
// or their tools while they show, the window takes the pointer, to be
// dragged, or its tools pressed. Off a clock, as the locked lyrics' unlock
// button is: the window hears nothing of the pointer while it lets it by.
func (a *app) deskPassAround(w *mygo.Window) {
	if a.deskFly.win != nil {
		return // the flight has the window let it through, or not
	}
	live := a.desk.bodyAt
	if live.W <= 0 {
		return // not laid out yet
	}
	if t := a.desk.toolsAt; a.desk.over && t.W > 0 {
		live = unionRect(live, t)
	}
	p := mygo.Screen.CursorScreenPoint()
	b := w.Bounds()
	x, y := float32(p.X-b.X), float32(p.Y-b.Y)
	in := x >= live.X-deskHitPad && y >= live.Y-deskHitPad && x < live.X+live.W+deskHitPad && y < live.Y+live.H+deskHitPad
	if through := !in; through != a.desk.through {
		a.desk.through = through
		w.SetIgnoreMouseEvents(through)
		w.Invalidate()
	}
}

// unionRect returns the least rectangle holding a and b.
func unionRect(a, b ui.Rect) ui.Rect {
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.W, b.X+b.W), max(a.Y+a.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
