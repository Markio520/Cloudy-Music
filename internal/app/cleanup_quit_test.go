package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCleanupOnQuitStopsTimersAndPending(t *testing.T) {
	a := newTestApp()

	var fired atomic.Int32
	fire := func() { fired.Add(1) }

	s := &a.privateCloud
	s.autoSyncTimer = time.AfterFunc(40*time.Millisecond, fire)
	s.autoPullTimer = time.AfterFunc(40*time.Millisecond, fire)
	s.accountPollTimer = time.AfterFunc(40*time.Millisecond, fire)
	s.autoSyncQueued = true
	s.busy = true
	s.syncing = true

	syncCtx, syncCancel := context.WithCancel(context.Background())
	extrasCtx, extrasCancel := context.WithCancel(context.Background())
	s.cancel = syncCancel
	s.extrasCancel = extrasCancel

	a.moveRest = time.AfterFunc(40*time.Millisecond, fire)

	bmp := solidBitmap(ui.RGB(80, 120, 160))
	a.art.scheduleRelease(bmp)

	a.cleanupOnQuit()

	if !a.quitting || !a.cleanedUp {
		t.Fatalf("expected quitting and cleanedUp to be true, got quitting=%v cleanedUp=%v", a.quitting, a.cleanedUp)
	}
	if s.autoSyncTimer != nil || s.autoPullTimer != nil || s.accountPollTimer != nil {
		t.Fatalf("expected privateCloud timers to be nil after cleanupOnQuit")
	}
	if a.moveRest != nil {
		t.Fatalf("expected moveRest timer to be nil after cleanupOnQuit")
	}
	if s.autoSyncQueued || s.busy || s.syncing {
		t.Fatalf("expected privateCloud pending flags cleared, got queued=%v busy=%v syncing=%v", s.autoSyncQueued, s.busy, s.syncing)
	}
	if syncCtx.Err() != context.Canceled {
		t.Fatalf("expected privateCloud sync context canceled, got %v", syncCtx.Err())
	}
	if extrasCtx.Err() != context.Canceled {
		t.Fatalf("expected privateCloud extras context canceled, got %v", extrasCtx.Err())
	}
	if s.cancel != nil || s.extrasCancel != nil {
		t.Fatalf("expected cancel funcs cleared after cleanupOnQuit")
	}
	a.art.releaseMu.Lock()
	timerStillSet := a.art.releaseTimer != nil
	queued := len(a.art.releaseQueue)
	a.art.releaseMu.Unlock()
	if timerStillSet || queued != 0 {
		t.Fatalf("expected artCache release timer stopped and queue cleared, got timer=%v queued=%d", timerStillSet, queued)
	}

	// Idempotent second call must not panic.
	a.cleanupOnQuit()

	// Ensure none of the stopped timers fire after cleanup.
	time.Sleep(80 * time.Millisecond)
	if n := fired.Load(); n != 0 {
		t.Fatalf("expected 0 stopped timer callbacks to fire, got %d", n)
	}
}

func TestArtworkCoalescedReleaseTimer(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now = func() time.Time { return now }
	defer c.stop()

	bmp1 := solidBitmap(ui.RGB(10, 20, 30))
	bmp2 := solidBitmap(ui.RGB(40, 50, 60))

	c.scheduleRelease(bmp1)
	c.releaseMu.Lock()
	firstTimer := c.releaseTimer
	c.releaseMu.Unlock()
	if firstTimer == nil {
		t.Fatal("expected releaseTimer to be created")
	}

	now = now.Add(500 * time.Millisecond)
	c.scheduleRelease(bmp2)
	c.releaseMu.Lock()
	secondTimer := c.releaseTimer
	queueLen := len(c.releaseQueue)
	c.releaseMu.Unlock()
	if secondTimer != firstTimer {
		t.Fatal("expected second cover to reuse the single coalesced timer")
	}
	if queueLen != 2 {
		t.Fatalf("expected 2 queued covers, got %d", queueLen)
	}

	// Advance past bmp1's deadline (1s from start) but before bmp2's (1.5s).
	now = now.Add(600 * time.Millisecond)
	c.flushReleases()
	c.releaseMu.Lock()
	remaining := len(c.releaseQueue)
	hasTimer := c.releaseTimer != nil
	c.releaseMu.Unlock()
	if remaining != 1 || !hasTimer {
		t.Fatalf("expected 1 remaining cover with rescheduled timer, got remaining=%d hasTimer=%v", remaining, hasTimer)
	}

	// Advance past bmp2's deadline.
	now = now.Add(500 * time.Millisecond)
	c.flushReleases()
	c.releaseMu.Lock()
	remaining = len(c.releaseQueue)
	hasTimer = c.releaseTimer != nil
	c.releaseMu.Unlock()
	if remaining != 0 || hasTimer {
		t.Fatalf("expected 0 remaining covers and nil timer, got remaining=%d hasTimer=%v", remaining, hasTimer)
	}
}
