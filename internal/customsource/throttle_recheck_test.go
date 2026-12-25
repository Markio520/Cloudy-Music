package customsource

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// throttleSource advertises an interval so waitSearch makes concurrent requests
// queue behind the previous one. Without the descriptor the default interval is
// only 150 ms, too short to interleave a cooldown deterministically.
type throttleSource struct {
	recordingSource
	search   func(context.Context, string) ([]Track, error)
	interval int
}

func (t throttleSource) Descriptor() Descriptor {
	return Descriptor{Capabilities: CapSearch | CapResolve | CapDownload | CapCheck, IntervalMS: t.interval}
}

func (t throttleSource) Search(ctx context.Context, q string) ([]Track, error) {
	return t.search(ctx, q)
}

// A search worker that waited for its throttle slot must recheck the cooldown
// before it reaches upstream.
func TestSearchProgressRechecksAfterThrottleWait(t *testing.T) {
	var searches atomic.Int32
	s := throttleSource{recordingSource{"s", func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(context.Context, string) ([]Track, error) {
		searches.Add(1)
		return nil, nil
	}, 400}
	m := Manager{sources: []Source{s}, timeout: 3 * time.Second, total: 4 * time.Second}
	if _, err := m.Search(t.Context(), "q"); err != nil || searches.Load() != 1 {
		t.Fatalf("first search: err=%v calls=%d", err, searches.Load())
	}
	// The first request already reserved the next throttle slot, so the second
	// worker blocks in waitSearch until the cooldown is recorded below.
	done := make(chan error, 1)
	go func() {
		_, err := m.Search(t.Context(), "q")
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	m.record("s", &statusError{Code: 429, RetryAfter: time.Minute})
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("queued search succeeded during cooldown")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("queued search did not finish")
	}
	if got := searches.Load(); got != 1 {
		t.Fatalf("search issued %d upstream requests, want 1", got)
	}
	if m.available("s") {
		t.Fatal("cooldown was cleared by the queued search")
	}
}

// A fallback worker that waited for its throttle slot must recheck the cooldown
// before searching upstream.
func TestSearchFallbackRechecksAfterThrottleWait(t *testing.T) {
	var searches atomic.Int32
	s := throttleSource{recordingSource{"s", func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(context.Context, string) ([]Track, error) {
		searches.Add(1)
		return nil, nil
	}, 400}
	m := Manager{sources: []Source{s}, timeout: 3 * time.Second, total: 4 * time.Second}
	// Reserve the throttle slot without issuing a request.
	m.book().mu.Lock()
	m.book().sources["s"] = health{next: time.Now().Add(400 * time.Millisecond)}
	m.book().mu.Unlock()
	done := make(chan error, 1)
	go func() {
		done <- m.Try(t.Context(), Track{SourceID: "gone", Key: "1", Title: "One", Artists: []string{"A"}, DurationMS: 180000}, func(context.Context, Result) error { return nil })
	}()
	time.Sleep(100 * time.Millisecond)
	m.record("s", &statusError{Code: 429, RetryAfter: time.Minute})
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("fallback succeeded during cooldown")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("fallback did not finish")
	}
	if got := searches.Load(); got != 0 {
		t.Fatalf("fallback issued %d upstream searches during cooldown", got)
	}
}

// RecheckDownload must classify a cooldown recorded during its throttle wait as
// an unavailable source rather than a withdrawn catalogue permission.
func TestRecheckDownloadCooledDuringThrottleWait(t *testing.T) {
	var searches atomic.Int32
	s := throttleSource{recordingSource{"s", func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(context.Context, string) ([]Track, error) {
		searches.Add(1)
		return []Track{{Key: "1", Title: "One", Downloadable: true}}, nil
	}, 400}
	m := Manager{sources: []Source{s}, timeout: 3 * time.Second, total: 4 * time.Second}
	m.book().mu.Lock()
	m.book().sources["s"] = health{next: time.Now().Add(400 * time.Millisecond)}
	m.book().mu.Unlock()
	tr := Track{SourceID: "s", Key: "1", Title: "One", Downloadable: true, Candidates: []Candidate{{SourceID: "s", Key: "1", Downloadable: true}}}
	done := make(chan error, 1)
	go func() {
		_, err := m.RecheckDownload(t.Context(), tr)
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	m.record("s", &statusError{Code: 429, RetryAfter: time.Minute})
	select {
	case err := <-done:
		if err == nil || err.Error() != "sources temporarily unavailable" {
			t.Fatalf("want cooling error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("recheck did not finish")
	}
	if got := searches.Load(); got != 0 {
		t.Fatalf("recheck issued %d upstream searches during cooldown", got)
	}
}

// A pre-existing cooldown is classified the same way for every source index.
func TestRecheckDownloadCoolingErrorClassification(t *testing.T) {
	for _, id := range []string{"a", "b"} {
		t.Run(id, func(t *testing.T) {
			var searches atomic.Int32
			other := searchFuncSource{recordingSource{"other", func(context.Context, Track) (Result, error) { return Result{}, nil }}, nil}
			s := searchFuncSource{recordingSource{id, func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(context.Context, string) ([]Track, error) {
				searches.Add(1)
				return []Track{{Key: "1", Title: "One", Downloadable: true}}, nil
			}}
			m := Manager{sources: []Source{other, s}, timeout: time.Second, total: 3 * time.Second}
			m.record(id, &statusError{Code: 429, RetryAfter: time.Minute})
			tr := Track{SourceID: id, Key: "1", Title: "One", Downloadable: true, Candidates: []Candidate{{SourceID: id, Key: "1", Downloadable: true}}}
			if _, err := m.RecheckDownload(t.Context(), tr); err == nil || err.Error() != "sources temporarily unavailable" || searches.Load() != 0 {
				t.Fatalf("%s: err=%v searches=%d", id, err, searches.Load())
			}
		})
	}
}
