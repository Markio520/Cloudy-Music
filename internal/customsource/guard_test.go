package customsource

import (
	"context"
	"errors"
	"testing"
	"time"
)

// panicSource crashes wherever it is asked.
type panicSource struct{ id string }

func (s panicSource) Name() string                                    { return s.id }
func (s panicSource) ID() string                                      { return s.id }
func (s panicSource) Search(context.Context, string) ([]Track, error) { panic("search") }
func (s panicSource) Resolve(context.Context, Track) (Result, error)  { panic("resolve") }
func (s panicSource) Check(context.Context) error                     { panic("check") }

type workingSource struct{ panicSource }

func (s workingSource) Search(context.Context, string) ([]Track, error) {
	return []Track{{Key: "1", Title: "One", Artists: []string{"A"}, DurationMS: 180000}}, nil
}
func (s workingSource) Resolve(context.Context, Track) (Result, error) {
	return Result{URL: "https://cdn.example/1.mp3", DurationMS: 180000}, nil
}

// searchOnly finds the song and then crashes while resolving it.
type searchOnly struct{ workingSource }

func (s searchOnly) Resolve(context.Context, Track) (Result, error) { panic("resolve") }

func TestSourcePanicsStayWithTheSource(t *testing.T) {
	bad, half, good := panicSource{"bad"}, searchOnly{workingSource{panicSource{"half"}}}, workingSource{panicSource{"good"}}
	manager := func(s ...Source) *Manager {
		return &Manager{sources: s, timeout: time.Second, total: 2 * time.Second}
	}
	accept := func(context.Context, Result) error { return nil }
	start := time.Now()

	if tracks, err := manager(bad, good).Search(t.Context(), "One"); err != nil || len(tracks) != 1 {
		t.Errorf("search: %v %v", tracks, err)
	}
	if _, err := manager(bad).Search(t.Context(), "One"); !errors.Is(err, errSourcePanic) {
		t.Errorf("search with nothing else: %v", err)
	}
	if err := manager(bad, good).Try(t.Context(), Track{SourceID: "bad", Key: "1", Title: "One", Artists: []string{"A"}}, accept); err != nil {
		t.Errorf("play: %v", err)
	}
	// The one asked first is gone, so the others are searched side by side.
	if err := manager(bad, half, good).Try(t.Context(), Track{SourceID: "gone", Key: "1", Title: "One", Artists: []string{"A"}}, accept); err != nil {
		t.Errorf("fallback: %v", err)
	}
	open := func(_ context.Context, r Result) (int64, error) { return r.DurationMS, nil }
	if tracks, err := manager(bad, half, good).SearchPlayable(t.Context(), "One", open, nil); err != nil || len(tracks) != 1 || tracks[0].SourceID != "good" {
		t.Errorf("playable: %v %v", tracks, err)
	}
	crash := func(context.Context, Result) (int64, error) { panic("decoder") }
	if tracks, _ := manager(good).SearchPlayable(t.Context(), "One", crash, nil); len(tracks) != 0 {
		t.Errorf("decoder: %v", tracks)
	}
	if err := manager(bad).Check(t.Context(), nil); !errors.Is(err, errSourcePanic) {
		t.Errorf("check: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a crash left something waiting: %v", took)
	}
}

func TestManagersOfTheSameSourcesShareCooldowns(t *testing.T) {
	m := &Manager{sources: []Source{panicSource{"s"}}, timeout: time.Second, total: time.Second}
	high, err := m.WithOptions(Config{Version: 1, PreferLossy: true, MinKbps: 320})
	if err != nil {
		t.Fatal(err)
	}
	if !high.preferLossy || high.minKbps != 320 || high.timeout <= 0 {
		t.Fatalf("options: %+v", high)
	}
	m.record("s", context.DeadlineExceeded)
	if high.available("s") || high.Status()[0].Until.IsZero() {
		t.Fatal("the failure is only known to one of them")
	}
	high.Forgive()
	if !m.available("s") {
		t.Fatal("still cooling")
	}
}

func TestDownloadProblems(t *testing.T) {
	good := workingSource{panicSource{"s"}}
	save := func(context.Context, Result) error { return nil }
	m := &Manager{sources: []Source{good}, timeout: time.Second, total: time.Second}
	tr := Track{SourceID: "s", Key: "1", Title: "One", Artists: []string{"A"}, Downloadable: true}
	if err := m.TryDownload(t.Context(), Track{SourceID: "s", Key: "1"}, save); DownloadProblemOf(err) != DownloadDenied {
		t.Errorf("catalogue says no: %v", err)
	}
	if err := m.TryDownload(t.Context(), tr, save); DownloadProblemOf(err) != DownloadDenied {
		t.Errorf("source says no: %v", err)
	}
	gone := tr
	gone.SourceID = "gone"
	if err := m.TryDownload(t.Context(), gone, save); DownloadProblemOf(err) != DownloadMissing {
		t.Errorf("no such source: %v", err)
	}
	m.record("s", context.DeadlineExceeded)
	if err := m.TryDownload(t.Context(), tr, save); DownloadProblemOf(err) != DownloadUnavailable {
		t.Errorf("cooling: %v", err)
	}
}
