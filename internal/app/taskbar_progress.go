package app

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// progressSteps is how finely the taskbar button shows the song's progress:
// finer than its few dozen pixels, and coarse enough that a second does not
// always move it.
const progressSteps = 1000

// A progressShown is what the taskbar button shows of the song: how far it
// has played, in steps, and whether it is paused.
type progressShown struct {
	on     bool
	paused bool
	step   int
}

func (a *app) setProgressActive(on bool) {
	if a.progressActive == nil {
		a.progressActive = new(atomic.Bool)
	}
	was := a.progressActive.Swap(on)
	if on && !was && a.progressWake != nil {
		select {
		case a.progressWake <- struct{}{}:
		default:
		}
	}
}

// syncProgress shows on the taskbar button how far the song has played, if
// the listener wants it to: yellow while it is paused. It tells the taskbar
// only of a change.
func (a *app) syncProgress() {
	if a.pl == nil {
		a.setProgressActive(false)
		return
	}
	active := a.settings.TaskbarProgress && a.hasSong() && (a.pl.Playing() || a.pl.Loading())
	a.setProgressActive(active)
	if a.win == nil {
		return
	}
	var want progressShown
	if d := a.pl.Duration(); a.settings.TaskbarProgress && a.hasSong() && d > 0 {
		at := min(max(float64(a.pl.Position())/float64(d), 0), 1)
		want = progressShown{on: true, paused: !a.pl.Playing() && !a.pl.Loading(), step: int(at * progressSteps)}
	}
	if want == a.progressAt {
		return
	}
	a.progressAt = want
	switch {
	case !want.on:
		a.win.SetProgressBar(mygo.ProgressBar{})
	case want.paused:
		a.win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressPaused, Value: float64(want.step) / progressSteps})
	default:
		a.win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressNormal, Value: float64(want.step) / progressSteps})
	}
}

// followProgress moves the taskbar's progress on every second while playing,
// whether the window draws or not: minimized or in the tray, it doesn't.
// When paused, stopped, or disabled it parks with zero timer wakeups until
// playback resumes, and exits cleanly when stopProgress is called.
func (a *app) followProgress() {
	a.stopProgress()
	if a.progressActive == nil {
		a.progressActive = new(atomic.Bool)
	}
	flag := a.progressActive
	wake := make(chan struct{}, 1)
	stop := make(chan struct{})
	a.progressWake = wake
	a.progressStop = stop
	go func() {
		for {
			if !flag.Load() {
				select {
				case <-stop:
					return
				case <-wake:
					continue
				}
			}
			t := time.NewTicker(time.Second)
			for flag.Load() {
				select {
				case <-stop:
					t.Stop()
					return
				case <-wake:
				case <-t.C:
					if !flag.Load() {
						break
					}
					mygo.RunOnMain(a.syncProgress)
				}
			}
			t.Stop()
		}
	}()
}

// stopProgress terminates the taskbar progress polling goroutine, if running.
func (a *app) stopProgress() {
	if a.progressStop != nil {
		close(a.progressStop)
		a.progressStop = nil
	}
	a.progressWake = nil
}
