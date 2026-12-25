package customsource

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// searchFuncSource lets a test control Search and Resolve independently.
// Without a descriptor it advertises every capability.
type searchFuncSource struct {
	recordingSource
	search func(context.Context, string) ([]Track, error)
}

func (s searchFuncSource) Search(ctx context.Context, q string) ([]Track, error) {
	return s.search(ctx, q)
}

// A 429 with a long Retry-After during a download must cool the source so a
// follow-up download does not touch upstream again.
func TestDownload429CoolsSource(t *testing.T) {
	var calls atomic.Int32
	s := searchFuncSource{recordingSource{"s", func(context.Context, Track) (Result, error) {
		calls.Add(1)
		return Result{}, &statusError{Code: 429, RetryAfter: 20 * time.Minute}
	}}, nil}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Minute}
	open := func(context.Context, Result) error { return nil }
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "1", Downloadable: true}, open); err == nil {
		t.Fatal("429 download unexpectedly succeeded")
	}
	if m.available("s") {
		t.Fatal("download 429 did not cool source")
	}
	before := calls.Load()
	err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "2", Downloadable: true}, open)
	if err == nil || !strings.Contains(err.Error(), "temporarily unavailable") || calls.Load() != before {
		t.Fatalf("second download: err=%v calls=%d before=%d", err, calls.Load(), before)
	}
}

// The download cooldown must expire on its own and allow downloads again.
func TestDownloadRecoversAfterCooldown(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	s := searchFuncSource{recordingSource{"s", func(context.Context, Track) (Result, error) {
		calls.Add(1)
		if fail.Load() {
			return Result{}, &statusError{Code: 429, RetryAfter: 40 * time.Millisecond}
		}
		return Result{Downloadable: true}, nil
	}}, nil}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Millisecond}
	open := func(context.Context, Result) error { return nil }
	tr := Track{SourceID: "s", Key: "1", Downloadable: true}
	if err := m.TryDownload(t.Context(), tr, open); err == nil {
		t.Fatal("429 download unexpectedly succeeded")
	}
	if m.available("s") {
		t.Fatal("download 429 did not cool source")
	}
	deadline := time.Now().Add(2 * time.Second)
	for !m.available("s") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !m.available("s") {
		t.Fatal("download cooldown did not expire")
	}
	fail.Store(false)
	if err := m.TryDownload(t.Context(), tr, open); err != nil || calls.Load() != 2 {
		t.Fatalf("recovered download: err=%v calls=%d", err, calls.Load())
	}
}

// Server errors and timeouts during a download cool the source as well.
func TestDownloadServiceFailuresCoolSource(t *testing.T) {
	for _, tc := range []struct {
		name    string
		resolve func(context.Context, Track) (Result, error)
		timeout time.Duration
	}{
		{"5xx", func(context.Context, Track) (Result, error) {
			return Result{}, &statusError{Code: 503}
		}, time.Second},
		{"deadline", func(ctx context.Context, _ Track) (Result, error) {
			<-ctx.Done()
			return Result{}, ctx.Err()
		}, 30 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			s := searchFuncSource{recordingSource{"s", func(ctx context.Context, tr Track) (Result, error) {
				calls.Add(1)
				return tc.resolve(ctx, tr)
			}}, nil}
			m := Manager{sources: []Source{s}, timeout: tc.timeout, total: 3 * time.Second, backoffBase: time.Minute}
			open := func(context.Context, Result) error { return nil }
			if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "1", Downloadable: true}, open); err == nil {
				t.Fatal("download unexpectedly succeeded")
			}
			if m.available("s") {
				t.Fatal("download failure did not cool source")
			}
			before := calls.Load()
			err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "2", Downloadable: true}, open)
			if err == nil || calls.Load() != before {
				t.Fatalf("second download: err=%v calls=%d before=%d", err, calls.Load(), before)
			}
		})
	}
}

// A local save failure is not a source failure: the source stays available and
// the next song from the same source still downloads.
func TestDownloadSaveFailureDoesNotCoolSource(t *testing.T) {
	var calls atomic.Int32
	var reject atomic.Bool
	s := searchFuncSource{recordingSource{"s", func(context.Context, Track) (Result, error) {
		calls.Add(1)
		if reject.Load() {
			return Result{}, &statusError{Code: 429, RetryAfter: time.Minute}
		}
		return Result{Downloadable: true}, nil
	}}, nil}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Minute}
	err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "1", Downloadable: true}, func(context.Context, Result) error {
		return errors.New("disk full")
	})
	if err == nil || err.Error() == "audio validation failed" {
		t.Fatalf("save failure not reported distinctly: %v", err)
	}
	if !m.available("s") {
		t.Fatal("local save failure cooled the source")
	}
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "2", Downloadable: true}, func(context.Context, Result) error { return nil }); err != nil || calls.Load() != 2 {
		t.Fatalf("next download after save failure: err=%v calls=%d", err, calls.Load())
	}
	// A real upstream rejection is still recorded.
	reject.Store(true)
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "3", Downloadable: true}, func(context.Context, Result) error { return nil }); err == nil {
		t.Fatal("429 download unexpectedly succeeded")
	}
	if m.available("s") {
		t.Fatal("429 download did not cool source")
	}
	before := calls.Load()
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "4", Downloadable: true}, func(context.Context, Result) error { return nil }); err == nil || calls.Load() != before {
		t.Fatalf("cooling download: err=%v calls=%d before=%d", err, calls.Load(), before)
	}
}

// Missing download permission is per-track and must not cool the source, while
// a later real 429 still does.
func TestDownloadUnauthorizedDoesNotCoolSource(t *testing.T) {
	var calls atomic.Int32
	var deny, reject atomic.Bool
	deny.Store(true)
	s := searchFuncSource{recordingSource{"s", func(context.Context, Track) (Result, error) {
		calls.Add(1)
		if reject.Load() {
			return Result{}, &statusError{Code: 429, RetryAfter: time.Minute}
		}
		return Result{Downloadable: !deny.Load()}, nil
	}}, nil}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Minute}
	open := func(context.Context, Result) error { return nil }
	tr := Track{SourceID: "s", Key: "1", Downloadable: true}
	if err := m.TryDownload(t.Context(), tr, open); err == nil || err.Error() != "source did not authorize download" {
		t.Fatalf("unauthorized download: %v", err)
	}
	if !m.available("s") {
		t.Fatal("unauthorized download cooled the source")
	}
	// The catalogue-level refusal never reaches the manager or upstream.
	before := calls.Load()
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "1"}, open); err == nil || err.Error() != "track is unavailable for download" || calls.Load() != before || !m.available("s") {
		t.Fatalf("catalogue refusal: err=%v calls=%d", err, calls.Load())
	}
	deny.Store(false)
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "2", Downloadable: true}, open); err != nil || calls.Load() != before+1 {
		t.Fatalf("next download: err=%v calls=%d", err, calls.Load())
	}
	reject.Store(true)
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "3", Downloadable: true}, open); err == nil {
		t.Fatal("429 download unexpectedly succeeded")
	}
	if m.available("s") {
		t.Fatal("429 download did not cool source")
	}
}

// Cancelling a download is the caller's choice and must not cool the source.
func TestDownloadCanceledDoesNotCoolSource(t *testing.T) {
	started := make(chan struct{})
	var reject atomic.Bool
	s := searchFuncSource{recordingSource{"s", func(ctx context.Context, _ Track) (Result, error) {
		if reject.Load() {
			return Result{}, &statusError{Code: 429, RetryAfter: time.Minute}
		}
		close(started)
		<-ctx.Done()
		return Result{}, ctx.Err()
	}}, nil}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second, backoffBase: time.Minute}
	open := func(context.Context, Result) error { return nil }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- m.TryDownload(ctx, Track{SourceID: "s", Key: "1", Downloadable: true}, open)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("download did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled download: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled download did not stop")
	}
	if !m.available("s") {
		t.Fatal("canceled download cooled the source")
	}
	// Recording still works for a real rejection.
	reject.Store(true)
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "2", Downloadable: true}, open); err == nil {
		t.Fatal("429 download unexpectedly succeeded")
	}
	if m.available("s") {
		t.Fatal("429 download did not cool source")
	}
}

// A search request queued behind other workers must recheck the source's
// cooldown before it reaches upstream.
func TestSearchProgressSkipsSourceCooledWhileQueued(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	var late atomic.Int32
	list := make([]Source, 0, 5)
	for i := range 4 {
		id := "s" + strconv.Itoa(i)
		list = append(list, searchFuncSource{recordingSource{id, func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(ctx context.Context, _ string) ([]Track, error) {
			started <- struct{}{}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return nil, nil
		}})
	}
	list = append(list, searchFuncSource{recordingSource{"s4", func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(context.Context, string) ([]Track, error) {
		late.Add(1)
		return nil, nil
	}})
	m := Manager{sources: list, timeout: 2 * time.Second, total: 3 * time.Second}
	done := make(chan error, 1)
	go func() {
		_, err := m.Search(t.Context(), "q")
		done <- err
	}()
	for range 4 {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("search workers did not start")
		}
	}
	m.record("s4", &statusError{Code: 429, RetryAfter: time.Minute})
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("search did not finish")
	}
	if late.Load() != 0 {
		t.Fatalf("queued cooling source issued %d searches", late.Load())
	}
}

// A source cooled while an earlier candidate is resolving must not be resolved.
func TestTrySkipsSourceCooledBeforeResolve(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var bResolves atomic.Int32
	a := searchFuncSource{recordingSource{"a", func(context.Context, Track) (Result, error) {
		close(entered)
		<-release
		return Result{}, errors.New("bad recording")
	}}, nil}
	b := searchFuncSource{recordingSource{"b", func(context.Context, Track) (Result, error) {
		bResolves.Add(1)
		return Result{}, nil
	}}, nil}
	m := Manager{sources: []Source{a, b}, timeout: 2 * time.Second, total: 3 * time.Second}
	done := make(chan error, 1)
	go func() {
		done <- m.Try(t.Context(), Track{ID: 1}, func(context.Context, Result) error { return nil })
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first source was not resolved")
	}
	m.record("b", &statusError{Code: 429, RetryAfter: time.Minute})
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("try did not finish")
	}
	if bResolves.Load() != 0 {
		t.Fatalf("cooling source resolved %d times", bResolves.Load())
	}
}

// A fallback worker that waited for a concurrency slot must recheck the
// source's cooldown before searching upstream.
func TestSearchFallbackSkipsSourceCooledWhileWaiting(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	var searches atomic.Int32
	list := make([]Source, 0, 8)
	for i := range 8 {
		id := "f" + strconv.Itoa(i)
		list = append(list, searchFuncSource{recordingSource{id, func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(ctx context.Context, _ string) ([]Track, error) {
			searches.Add(1)
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return []Track{{Key: "9", Title: "One", Artists: []string{"A"}, DurationMS: 180000}}, nil
		}})
	}
	m := Manager{sources: list, timeout: 2 * time.Second, total: 3 * time.Second}
	done := make(chan error, 1)
	go func() {
		done <- m.Try(t.Context(), Track{SourceID: "gone", Key: "1", Title: "One", Artists: []string{"A"}, DurationMS: 180000}, func(context.Context, Result) error { return nil })
	}()
	// The concurrency limit is four: once four workers are inside Search the
	// remaining sources are still queued for a slot.
	for range 4 {
		select {
		case <-started:
		case err := <-done:
			t.Fatalf("fallback finished early: %v", err)
		case <-time.After(time.Second):
			t.Fatal("fallback workers did not start")
		}
	}
	for i := range 8 {
		m.record("f"+strconv.Itoa(i), &statusError{Code: 429, RetryAfter: time.Minute})
	}
	close(release)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("fallback succeeded on a cooling source")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("fallback did not finish")
	}
	if got := searches.Load(); got != 4 {
		t.Fatalf("cooling fallback sources reached upstream: %d searches, want 4", got)
	}
}

// RecheckDownload is a download-path upstream request: it must respect and
// record the source's cooldown.
func TestRecheckDownloadHonorsCooldown(t *testing.T) {
	var searches atomic.Int32
	var reject atomic.Bool
	s := searchFuncSource{recordingSource{"s", func(context.Context, Track) (Result, error) { return Result{}, nil }}, func(context.Context, string) ([]Track, error) {
		searches.Add(1)
		if reject.Load() {
			return nil, &statusError{Code: 429, RetryAfter: time.Minute}
		}
		return []Track{{Key: "1", Title: "One", Downloadable: true}}, nil
	}}
	tr := Track{SourceID: "s", Key: "1", Title: "One", Downloadable: true, Candidates: []Candidate{{SourceID: "s", Key: "1", Downloadable: true}}}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second}
	m.record("s", &statusError{Code: 429, RetryAfter: time.Minute})
	if _, err := m.RecheckDownload(t.Context(), tr); err == nil || searches.Load() != 0 {
		t.Fatalf("cooling recheck: err=%v searches=%d", err, searches.Load())
	}
	fresh := Manager{sources: []Source{s}, timeout: time.Second, total: 3 * time.Second}
	reject.Store(true)
	if _, err := fresh.RecheckDownload(t.Context(), tr); err == nil {
		t.Fatal("429 recheck unexpectedly succeeded")
	}
	if fresh.available("s") || searches.Load() != 1 {
		t.Fatalf("429 recheck did not cool source: available=%v searches=%d", fresh.available("s"), searches.Load())
	}
	before := searches.Load()
	if _, err := fresh.RecheckDownload(t.Context(), tr); err == nil || searches.Load() != before {
		t.Fatalf("second recheck: err=%v searches=%d before=%d", err, searches.Load(), before)
	}
	reject.Store(false)
	fresh.book().mu.Lock()
	fresh.book().sources["s"] = health{}
	fresh.book().mu.Unlock()
	got, err := fresh.RecheckDownload(t.Context(), tr)
	if err != nil || len(got.Candidates) != 1 || searches.Load() != before+1 || !fresh.available("s") {
		t.Fatalf("recovered recheck: %+v err=%v searches=%d available=%v", got, err, searches.Load(), fresh.available("s"))
	}
}
