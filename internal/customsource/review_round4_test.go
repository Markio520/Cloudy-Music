package customsource

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// pacedSource reports a long search interval so waitSearch must wait.
type pacedSource struct {
	id       string
	searches atomic.Int32
	tracks   []Track
}

func (p *pacedSource) ID() string                  { return p.id }
func (p *pacedSource) Name() string                { return p.id }
func (p *pacedSource) Check(context.Context) error { return nil }
func (p *pacedSource) Descriptor() Descriptor {
	return Descriptor{ID: p.id, Name: p.id, IntervalMS: 300, Capabilities: CapSearch | CapResolve | CapDownload | CapCheck}
}
func (p *pacedSource) Search(context.Context, string) ([]Track, error) {
	p.searches.Add(1)
	return p.tracks, nil
}
func (p *pacedSource) Resolve(context.Context, Track) (Result, error) { return Result{}, nil }

// Codex round 4: a 429 recorded while a request waits for its search slot must
// stop that request before it reaches the source.
func TestSearchSlotWaitRespectsNewCooldown(t *testing.T) {
	src := &pacedSource{id: "p", tracks: []Track{{Key: "1", Title: "A", Artists: []string{"B"}}}}
	m := Manager{sources: []Source{src}, timeout: time.Second, total: 5 * time.Second}
	// Occupy the first slot so the next search has to wait ~300ms.
	if _, err := m.Search(t.Context(), "A"); err != nil {
		t.Fatal(err)
	}
	if src.searches.Load() != 1 {
		t.Fatalf("warmup searches=%d", src.searches.Load())
	}
	done := make(chan error, 1)
	go func() {
		_, err := m.Search(t.Context(), "A")
		done <- err
	}()
	time.Sleep(60 * time.Millisecond)
	m.record("p", &statusError{Code: 429, RetryAfter: time.Hour})
	if err := <-done; err == nil {
		t.Fatal("search succeeded while the source was cooling")
	}
	if got := src.searches.Load(); got != 1 {
		t.Fatalf("cooling source received %d searches, want 1", got)
	}
	if m.available("p") {
		t.Fatal("local skip cleared the cooldown")
	}
	// A skipped wait must not be recorded as a fresh failure either.
	m.book().mu.Lock()
	failures := m.book().sources["p"].failures
	m.book().mu.Unlock()
	if failures != 1 {
		t.Fatalf("local skip changed failure count to %d, want 1", failures)
	}
}

// The same wait path is used by fallback search and download recheck.
func TestFallbackAndDownloadWaitRespectCooldown(t *testing.T) {
	src := &pacedSource{id: "q", tracks: []Track{{Key: "5", Title: "One", Artists: []string{"A"}, Downloadable: true}}}
	m := Manager{sources: []Source{src}, timeout: time.Second, total: 5 * time.Second}
	if _, err := m.Search(t.Context(), "One"); err != nil {
		t.Fatal(err)
	}
	dl := Track{SourceID: "q", Key: "5", Title: "One", Artists: []string{"A"}, Downloadable: true}
	done := make(chan error, 1)
	go func() {
		_, err := m.RecheckDownload(t.Context(), dl)
		done <- err
	}()
	time.Sleep(60 * time.Millisecond)
	m.record("q", &statusError{Code: 429, RetryAfter: time.Hour})
	if err := <-done; err == nil || err.Error() != "sources temporarily unavailable" {
		t.Fatalf("download recheck during cooldown: %v", err)
	}
	if got := src.searches.Load(); got != 1 {
		t.Fatalf("cooling source received %d searches, want 1", got)
	}
}
