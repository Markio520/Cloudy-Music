package motion

import (
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
)

func TestFrameContextMatchesTrack(t *testing.T) {
	lines := []lyrics.Line{
		{
			At: 1 * time.Second, End: 4 * time.Second, Timed: true, Text: "Hello world",
			Words: []lyrics.Word{
				{Text: "Hello ", Start: 1000 * time.Millisecond, End: 2200 * time.Millisecond},
				{Text: "world", Start: 2200 * time.Millisecond, End: 4000 * time.Millisecond},
			},
		},
		{
			At: 5 * time.Second, End: 8 * time.Second, Timed: true, Text: "Second line",
			Words: []lyrics.Word{
				{Text: "Second ", Start: 5000 * time.Millisecond, End: 6500 * time.Millisecond},
				{Text: "line", Start: 6500 * time.Millisecond, End: 8000 * time.Millisecond},
			},
		},
		{At: 13 * time.Second, End: 16 * time.Second, Text: "After break"},
	}
	tr := Prepare(lines)
	times := []time.Duration{
		0,
		1500 * time.Millisecond,
		2500 * time.Millisecond,
		5100 * time.Millisecond,
		10 * time.Second,
		13200 * time.Millisecond,
	}
	for _, st := range Styles {
		cfg := Resolve(Prefs{Style: string(st.ID), Global: Full})
		for _, pos := range times {
			fc := tr.FrameContextAt(cfg, pos)
			for i := range lines {
				if got, want := fc.Line(i), tr.Line(cfg, pos, i); got != want {
					t.Fatalf("style=%s pos=%v line=%d: FrameContext.Line=%+v want %+v", st.ID, pos, i, got, want)
				}
				gotW := fc.Words(i, nil)
				wantW := tr.Words(cfg, pos, i, nil)
				if len(gotW) != len(wantW) {
					t.Fatalf("style=%s pos=%v line=%d: len(Words)=%d want %d", st.ID, pos, i, len(gotW), len(wantW))
				}
				for w := range gotW {
					if gotW[w] != wantW[w] {
						t.Fatalf("style=%s pos=%v line=%d word=%d: %+v want %+v", st.ID, pos, i, w, gotW[w], wantW[w])
					}
				}
			}
		}
	}
}
