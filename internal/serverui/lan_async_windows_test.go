package serverui

import (
	"sync/atomic"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestAdapterListAsyncNonBlocking(t *testing.T) {
	origAdapters := lanAdapters
	origRunOnMain := lanRunOnMain
	defer func() {
		lanAdapters = origAdapters
		lanRunOnMain = origRunOnMain
	}()

	var calls atomic.Int32
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	mainDone := make(chan struct{}, 2)

	lanAdapters = func() ([]cloud.LANAdapter, error) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		return []cloud.LANAdapter{{Name: "WLAN", IP: "192.168.1.50", Gateway: true}}, nil
	}
	lanRunOnMain = func(fn func()) {
		fn()
		mainDone <- struct{}{}
	}

	w := &window{}

	// First call must return immediately without blocking on lanAdapters().
	t0 := time.Now()
	initial := w.adapterList()
	if elapsed := time.Since(t0); elapsed > 100*time.Millisecond {
		t.Fatalf("adapterList blocked render thread for %v", elapsed)
	}
	if len(initial) != 0 {
		t.Fatalf("expected empty initial cache, got %+v", initial)
	}
	if !w.adaptersLoading {
		t.Fatal("expected adaptersLoading=true while background fetch is in flight")
	}

	// Second call while still loading must not spawn a duplicate background call.
	_ = w.adapterList()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("background lanAdapters did not start")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 background lanAdapters call, got %d", got)
	}

	// Release background fetch and verify cache updates on main callback.
	close(release)
	select {
	case <-mainDone:
	case <-time.After(time.Second):
		t.Fatal("main callback did not run")
	}
	if w.adaptersLoading {
		t.Fatal("expected adaptersLoading=false after completion")
	}
	got := w.adapterList()
	if len(got) != 1 || got[0].IP != "192.168.1.50" {
		t.Fatalf("unexpected cached adapters: %+v", got)
	}
	// Within the 3-second cache window, no new background call is triggered.
	if calls.Load() != 1 {
		t.Fatalf("expected cached read without extra lanAdapters call, got %d", calls.Load())
	}

	// After cleanup(), stale callbacks are discarded and no new refreshes start.
	w.cleanup()
	w.adaptersAt = time.Time{}
	_ = w.adapterList()
	if calls.Load() != 1 {
		t.Fatalf("expected no refresh after cleanup, got %d calls", calls.Load())
	}
}
