package customsource

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

type recordingSource struct {
	id string
	resolver
}

func (s recordingSource) ID() string { return s.id }

// Numeric collisions must not join unrelated recordings, and a failed open
// must resolve the other catalogue's own key rather than reuse the stale URL.
func TestRecordingFailover(t *testing.T) {
	var calls []string
	src := func(id string) Source {
		return recordingSource{id, func(ctx context.Context, q Track) (Result, error) {
			calls = append(calls, id+"/"+q.Key)
			return Result{URL: id}, nil
		}}
	}
	m := Manager{sources: []Source{src("a"), src("b")}, timeout: time.Second, total: time.Second}
	a := Track{Key: "1", Title: "Moon", Artists: []string{"Lee"}, DurationMS: 70000}
	b := a
	b.Key = "7"
	b.Title = "ＭＯＯＮ"
	b.DurationMS += 1000
	live := a
	live.Title = "Moon (Live)"
	tracks := m.merge([][]Track{{a}, {live, b}})
	if len(tracks) != 2 || tracks[0].ID == tracks[1].ID || len(tracks[0].Candidates) != 2 {
		t.Fatal(tracks)
	}
	open := func(_ context.Context, r Result) error {
		if r.URL == "a" {
			return errors.New("expired")
		}
		return nil
	}
	if err := m.Try(t.Context(), tracks[0], open); err != nil || !slices.Equal(calls, []string{"a/1", "b/7"}) {
		t.Fatal(calls, err)
	}
	tracks[0].PinnedSource = "b"
	calls = nil
	if err := m.Try(t.Context(), tracks[0], open); err != nil || !slices.Equal(calls, []string{"b/7"}) {
		t.Fatal(calls, err)
	}
	for _, title := range []string{"Moon (Cover)", "Moon Remix", "Moon II"} {
		b.Title = title
		if matching(a, b) {
			t.Fatal(title)
		}
	}
}
