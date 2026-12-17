package customsource

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type policyFixture struct {
	searchFixture
	caps     Capability
	searches atomic.Int32
}

func (p *policyFixture) Descriptor() Descriptor { return Descriptor{Capabilities: p.caps} }
func (p *policyFixture) Search(ctx context.Context, q string) ([]Track, error) {
	p.searches.Add(1)
	return p.searchFixture.Search(ctx, q)
}

// A resolver-only service must never receive search terms, and other capabilities are independent.
func TestPolicyCapabilities(t *testing.T) {
	var calls int
	resolve := func(context.Context, Track) (Result, error) { calls++; return Result{Downloadable: true}, nil }
	makeSource := func(id string, caps Capability) *policyFixture {
		return &policyFixture{searchFixture: searchFixture{recordingSource{id, resolve}, []Track{{Title: id, Key: "9", Downloadable: true, CoverURL: "cover", Lyrics: "words"}}}, caps: caps}
	}
	a, b := makeSource("a", CapResolve), makeSource("b", CapSearch)
	m := Manager{sources: []Source{a, b}, timeout: time.Second, total: time.Second}
	got, err := m.Search(t.Context(), "song")
	if err != nil || len(got) != 1 || got[0].Title != "b" || got[0].Lyrics != "" || got[0].CoverURL != "" || got[0].Downloadable || a.searches.Load() != 0 {
		t.Errorf("search=%+v err=%v calls=%d", got, err, a.searches.Load())
	}
	open := func(context.Context, Result) error { return nil }
	if m.Try(t.Context(), Track{SourceID: "b", Key: "9"}, open) == nil || calls != 0 {
		t.Error("resolved without permission")
	}
	if m.TryDownload(t.Context(), Track{SourceID: "a", Key: "9", Downloadable: true}, open) == nil || calls != 0 {
		t.Error("downloaded without permission")
	}
}

// The fallback search must respect the full artist list, album and the direct attempt budget.
func TestPolicyFallback(t *testing.T) {
	for _, tc := range []struct {
		name, album string
		artists     []string
		want        int
	}{
		{"album", "Live", []string{"A"}, 0}, {"duet", "Studio", []string{"A", "B"}, 0}, {"bounded", "Studio", []string{"A"}, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := Manager{timeout: time.Second, total: time.Second}
			var calls int
			for i := range 12 {
				m.sources = append(m.sources, searchFixture{recordingSource{fmt.Sprint(i), func(context.Context, Track) (Result, error) { calls++; return Result{}, errors.New("dead") }}, []Track{{Title: "One", Key: "3", DurationMS: 180000, Artists: tc.artists, Album: tc.album}}})
			}
			err := m.Try(t.Context(), Track{SourceID: "gone", Key: "2", Title: "One", Artists: []string{"A"}, DurationMS: 180000, Album: "Studio"}, func(context.Context, Result) error { return nil })
			if err == nil || calls != tc.want {
				t.Fatalf("calls=%d want=%d err=%v", calls, tc.want, err)
			}
		})
	}
}

// Both catalogue and resolver preview flags must veto even a plausible duration.
func TestPolicyPreview(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search" {
			fmt.Fprint(w, `{"tracks":[{"id":2,"title":"P","preview":true}]}`)
			return
		}
		fmt.Fprintf(w, `{"url":"http://%s/song","preview":true,"durationMs":180000}`, r.Host)
	}))
	defer srv.Close()
	s, err := newHTTPSource(sourceAt(srv.URL + "/resolve"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Search(t.Context(), "P"); err != nil || len(got) > 0 {
		t.Error("preview in search", err)
	}
	if _, err := s.Resolve(t.Context(), Track{ID: 2, DurationMS: 180000}); err == nil {
		t.Error("resolved preview")
	}
}

// A slow earlier probe cannot replace the later search's recent cache.
func TestPolicyLateSearch(t *testing.T) {
	s := searchFixture{recordingSource{"s", func(context.Context, Track) (Result, error) { return Result{}, nil }}, []Track{{Title: "A", Key: "3"}}}
	m := Manager{sources: []Source{s}, timeout: 5 * time.Second, total: 5 * time.Second}
	ready, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		_, err := m.SearchPlayable(t.Context(), "A", func(context.Context, Result) (int64, error) { close(ready); <-release; return 120000, nil }, nil)
		done <- err
	}()
	<-ready
	got, err := m.SearchPlayable(t.Context(), "B", func(context.Context, Result) (int64, error) { return 240000, nil }, nil)
	close(release)
	if old := <-done; old != nil || err != nil || len(got) != 1 {
		t.Fatal(old, err, len(got))
	}
	if tr, ok := m.Recent(got[0].ID); !ok || tr.DurationMS != 240000 {
		t.Fatal("stale result", tr.DurationMS)
	}
}

// Explicit HTTP credits must reach ranking, and a failed surrogate ID must not poison a different recording.
func TestPolicyCreditsAndCollision(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tracks":[{"id":1,"title":"Moon","artists":["X"]},{"id":2,"title":"Moon","artists":["Y"],"original":true}]}`)
	}))
	defer srv.Close()
	s, err := newHTTPSource(sourceAt(srv.URL + "/resolve"))
	if err != nil {
		t.Fatal(err)
	}
	m := Manager{sources: []Source{s}, timeout: time.Second, total: time.Second}
	list, err := m.Search(t.Context(), "Moon")
	if err != nil || len(list) != 2 || !list[0].Original || list[0].Key != "2" {
		t.Error("HTTP original credit unavailable")
	}
	src := recordingSource{"a", func(_ context.Context, q Track) (Result, error) {
		if q.Key == "1" {
			return Result{}, errors.New("unavailable")
		}
		return Result{}, nil
	}}
	p := Manager{sources: []Source{src}, timeout: time.Second, total: time.Second}
	open := func(context.Context, Result) error { return nil }
	if p.Try(t.Context(), Track{ID: 77, SourceID: "a", Key: "1"}, open) == nil {
		t.Fatal("expected failure")
	}
	if err := p.Try(t.Context(), Track{ID: 77, SourceID: "a", Key: "2"}, open); err != nil {
		t.Error(err)
	}
}
