package customsource

import (
	"context"
	"testing"
	"time"
)

type lyricFixture struct {
	resolver
	id, text string
	calls    *[]string
}

func (f lyricFixture) ID() string { return f.id }
func (f lyricFixture) Lyrics(_ context.Context, t Track) (string, error) {
	*f.calls = append(*f.calls, f.id+":"+t.Key)
	return f.text, nil
}

// Fallback uses the matching candidate key and honours source pinning and cancellation.
func TestLyricsByRecording(t *testing.T) {
	var calls []string
	m := Manager{sources: []Source{lyricFixture{id: "a", calls: &calls}, lyricFixture{id: "b", text: "lyrics", calls: &calls}}, timeout: time.Second}
	tr := Track{ID: 999, Candidates: []Candidate{{SourceID: "disabled", Key: "1"}, {SourceID: "a", Key: "42"}, {SourceID: "b", Key: "43"}}}
	if got := m.Lyrics(t.Context(), tr); got != "lyrics" || len(calls) != 2 || calls[0] != "a:42" || calls[1] != "b:43" {
		t.Fatal(got, calls)
	}
	tr.PinnedSource = "a"
	if m.Lyrics(t.Context(), tr) != "" || len(calls) != 3 {
		t.Fatal("ignored manual source")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if m.Lyrics(ctx, tr) != "" || len(calls) != 3 {
		t.Fatal("lookup after cancellation")
	}
}
