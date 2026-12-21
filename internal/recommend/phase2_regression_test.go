package recommend

import (
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestVersionTagWordBoundaryDisambiguation(t *testing.T) {
	// Ordinary English words containing version substrings ("Alive"->"live",
	// "Deliver"->"live", "Discover"->"cover", "Adjust"->"dj") must stay "original"
	// so they never collide with real Live/Cover/Remix editions.
	for _, title := range []string{"Alive", "Deliver", "Discover", "Adjust"} {
		tr := &model.Track{Name: title, Artists: []model.Artist{{Name: "Artist"}}}
		if got := TrackVersionTag(tr); got != "original" {
			t.Fatalf("TrackVersionTag(%q) = %q, want original", title, got)
		}
	}

	orig := makeTestTrack(1, "Alive", "Artist A", "Alb", "s1", "k1")
	live := makeTestTrack(2, "Alive (Live)", "Artist A", "Alb Live", "s1", "k2")
	if TrackRecKey(&orig) == TrackRecKey(&live) {
		t.Fatalf("original %q and live %q collided on TrackRecKey %q", orig.Name, live.Name, TrackRecKey(&orig))
	}

	picks, _ := RankDaily(DailyInput{
		Day:    2026351,
		Groups: [][]model.Track{{orig, live}},
		Limit:  10,
	})
	if len(picks) != 2 {
		t.Fatalf("expected both Alive and Alive (Live) to survive dedup, got %d", len(picks))
	}
}

func TestFMExhaustedShortCircuitsAndDropsUnplayableCurrent(t *testing.T) {
	mp3 := model.Track{ID: 1, Name: "Lossy", LocalPath: "lossy.mp3", Artists: []model.Artist{{Name: "A"}}}
	flac := model.Track{ID: 2, Name: "Lossless", LocalPath: "lossless.flac", Artists: []model.Artist{{Name: "B"}}}
	remote := model.Track{ID: 3, Name: "Remote", SourceID: "s1", SourceKey: "k3", Artists: []model.Artist{{Name: "C"}}}

	var fm FMState
	// Start with remote track from enabled source s1.
	fm.Ensure(FMEnsureInput{
		Daily: DailyInput{
			Day:            2026351,
			Groups:         [][]model.Track{{remote}},
			EnabledSources: map[string]bool{"s1": true},
		},
		LibRev: 1,
		SrcRev: 1,
	})
	if fm.Current() == nil || fm.Current().ID != 3 {
		t.Fatalf("expected remote track as current, got %+v", fm.Current())
	}

	// Disable source s1 -> SrcRev bumps -> keepCurrent must NOT resurrect disabled remote track.
	needSearch := fm.Ensure(FMEnsureInput{
		Daily: DailyInput{
			Day:            2026351,
			Groups:         [][]model.Track{{remote}},
			EnabledSources: map[string]bool{},
		},
		LibRev: 1,
		SrcRev: 2,
	})
	if !needSearch || !fm.Exhausted || fm.Current() != nil {
		t.Fatalf("disabled source track leaked via keepCurrent: needSearch=%v exhausted=%v cur=%+v", needSearch, fm.Exhausted, fm.Current())
	}

	// Strict lossless toggle must drop lossy MP3 current track.
	var fm2 FMState
	fm2.Ensure(FMEnsureInput{
		Daily: DailyInput{
			Day:            2026351,
			Groups:         [][]model.Track{{mp3}},
			StrictLossless: false,
		},
		LibRev: 1,
		SrcRev: 1,
	})
	if fm2.Current() == nil || fm2.Current().ID != 1 {
		t.Fatalf("expected mp3 current when StrictLossless=false, got %+v", fm2.Current())
	}
	fm2.Ensure(FMEnsureInput{
		Daily: DailyInput{
			Day:            2026351,
			Groups:         [][]model.Track{{mp3, flac}},
			StrictLossless: true,
		},
		LibRev: 1,
		SrcRev: 2,
	})
	if fm2.Current() == nil || fm2.Current().ID != 2 {
		t.Fatalf("expected flac after StrictLossless=true, got %+v", fm2.Current())
	}

	// Exhausted FM must not repeatedly invoke BuildDaily when revisions are unchanged.
	buildCalls := 0
	var fm3 FMState
	in := FMEnsureInput{
		BuildDaily: func() DailyInput {
			buildCalls++
			return DailyInput{
				Day:            2026351,
				Groups:         [][]model.Track{{flac}},
				StrictLossless: true,
			}
		},
		LibRev: 1,
		SrcRev: 1,
	}
	fm3.Ensure(in)
	fm3.Next(in) // exhausts the 1-track pool
	if !fm3.Exhausted {
		t.Fatal("expected fm3 to be exhausted")
	}
	before := buildCalls
	for range 5 {
		if !fm3.Ensure(in) {
			t.Fatal("expected Ensure on exhausted FM to return needSearch=true")
		}
	}
	if buildCalls != before {
		t.Fatalf("exhausted Ensure re-ran BuildDaily %d times without revision change", buildCalls-before)
	}
}
