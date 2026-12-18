package customsource

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A cooling unrelated source must not block a healthy source from taking over
// an existing queue item through search fallback.
func TestCoolingUnrelatedSourceAllowsHealthyFallback(t *testing.T) {
	var aResolve, bSearch, bResolve atomic.Int32
	a := searchFixture{recordingSource{"a", func(context.Context, Track) (Result, error) {
		aResolve.Add(1)
		return Result{}, errors.New("a should be cooling")
	}}, nil}
	b := searchFixture{recordingSource{"b", func(context.Context, Track) (Result, error) {
		bResolve.Add(1)
		return Result{SourceName: "b"}, nil
	}}, []Track{{Key: "7", Title: "One", Artists: []string{"A"}, DurationMS: 180000}}}
	b.tracks = append([]Track(nil), b.tracks...)
	m := Manager{sources: []Source{a, b}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Minute}
	// Make only the unrelated source A cooling.
	m.record("a", &statusError{Code: 429, RetryAfter: time.Minute})
	tr := Track{SourceID: "a", Key: "3", Title: "One", Artists: []string{"A"}, DurationMS: 180000}
	var opened bool
	err := m.Try(t.Context(), tr, func(context.Context, Result) error { opened = true; return nil })
	if err != nil || !opened || bSearch.Load() != 0 || bResolve.Load() != 1 || aResolve.Load() != 0 {
		t.Fatalf("fallback failed: err=%v opened=%v bResolve=%d aResolve=%d", err, opened, bResolve.Load(), aResolve.Load())
	}

	// Pinned and download requests still refuse fallback while their only
	// source is cooling.
	pinned := tr
	pinned.PinnedSource = "a"
	if err := m.Try(t.Context(), pinned, func(context.Context, Result) error { return nil }); err == nil {
		t.Fatal("pinned cooling source unexpectedly resolved")
	}
	dl := tr
	dl.Downloadable = true
	if err := m.TryDownload(t.Context(), dl, func(context.Context, Result) error { return nil }); err == nil {
		t.Fatal("download fallback unexpectedly resolved")
	}
}

func TestAllSourcesCoolingReportsUnavailable(t *testing.T) {
	a := searchFixture{recordingSource{"a", func(context.Context, Track) (Result, error) { return Result{}, nil }}, nil}
	m := Manager{sources: []Source{a}, timeout: time.Second, total: time.Second, backoffBase: time.Minute}
	m.record("a", &statusError{Code: 429, RetryAfter: time.Minute})
	err := m.Try(t.Context(), Track{SourceID: "a", Key: "1", Title: "One", Artists: []string{"A"}}, func(context.Context, Result) error { return nil })
	if err == nil || err.Error() != "sources temporarily unavailable" {
		t.Fatalf("want cooling error, got %v", err)
	}
}

// A 429 must stop further probes of the same source in one SearchPlayable call.
func TestSearchPlayableStopsAfter429(t *testing.T) {
	var resolves atomic.Int32
	s := searchFixture{recordingSource{"s", func(context.Context, Track) (Result, error) {
		resolves.Add(1)
		return Result{}, &statusError{Code: 429, RetryAfter: time.Minute}
	}}, []Track{
		{Key: "1", Title: "One", Artists: []string{"A"}},
		{Key: "2", Title: "Two", Artists: []string{"A"}},
		{Key: "3", Title: "Three", Artists: []string{"A"}},
	}}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second}
	_, err := m.SearchPlayable(t.Context(), "A", func(ctx context.Context, r Result) (int64, error) {
		return 180000, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resolves.Load() != 1 || m.available("s") {
		t.Fatalf("429 dispatched %d resolves, available=%v", resolves.Load(), m.available("s"))
	}
}

// Three bad recordings on one source must not cool the source for other songs.
func TestBadAudioDoesNotCoolSource(t *testing.T) {
	var resolves atomic.Int32
	tracks := []Track{
		{Key: "1", Title: "Bad One", Artists: []string{"A"}},
		{Key: "2", Title: "Bad Two", Artists: []string{"A"}},
		{Key: "3", Title: "Bad Three", Artists: []string{"A"}},
	}
	s := searchFixture{recordingSource{"s", func(context.Context, Track) (Result, error) {
		resolves.Add(1)
		return Result{}, nil
	}}, tracks}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second}
	_, err := m.SearchPlayable(t.Context(), "A", func(ctx context.Context, r Result) (int64, error) {
		return 0, errors.New("invalid audio")
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resolves.Load() != 3 || !m.available("s") {
		t.Fatalf("bad audio cooled source: resolves=%d available=%v", resolves.Load(), m.available("s"))
	}
	// A good song from the same source still resolves and opens.
	good := Track{SourceID: "s", Key: "9", Title: "Good", Artists: []string{"A"}, DurationMS: 180000}
	opened := false
	if err := m.Try(t.Context(), good, func(context.Context, Result) error { opened = true; return nil }); err != nil || !opened {
		t.Fatalf("good song blocked after bad audio: %v opened=%v", err, opened)
	}
}

// A late success from a request started before a newer 429 must not clear
// the newer cooldown (Codex round 2).
func TestLateSuccessDoesNotClearNewerCooldown(t *testing.T) {
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	src := searchFixture{recordingSource{"s", func(context.Context, Track) (Result, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
			return Result{}, nil
		}
		return Result{}, &statusError{Code: 429, RetryAfter: time.Hour}
	}}, nil}
	m := Manager{sources: []Source{src}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Minute}
	open := func(context.Context, Result) error { return nil }
	done := make(chan error, 1)
	go func() {
		done <- m.Try(t.Context(), Track{SourceID: "s", Key: "1", Title: "One", Artists: []string{"A"}, PinnedSource: "s"}, open)
	}()
	<-entered
	if err := m.Try(t.Context(), Track{SourceID: "s", Key: "2", Title: "One", Artists: []string{"A"}, PinnedSource: "s"}, open); err == nil {
		t.Fatal("429 request unexpectedly succeeded")
	}
	if m.available("s") {
		t.Fatal("429 did not cool source")
	}
	close(release)
	<-done
	if m.available("s") {
		t.Fatal("late success cleared newer 429 cooldown")
	}
	if err := m.Try(t.Context(), Track{SourceID: "s", Key: "3", Title: "One", Artists: []string{"A"}, PinnedSource: "s"}, open); err == nil {
		t.Fatal("third request should be blocked while cooling")
	}
	if calls.Load() != 2 {
		t.Fatalf("cooling source issued %d resolves, want 2", calls.Load())
	}
}
