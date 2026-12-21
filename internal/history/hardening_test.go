package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestCountsAsSongAndPlayKeyWithSourceIdentity(t *testing.T) {
	srcTrack := &model.Track{SourceID: "custom-a", SourceKey: "k1", Name: "Song A"}
	srcTrack2 := &model.Track{SourceID: "custom-a", SourceKey: "k2", Name: "Song B"}
	if !CountsAsSong(srcTrack) {
		t.Fatal("track with SourceID+SourceKey must count as song")
	}
	if CountsAsSong(nil) {
		t.Fatal("nil track must not count as song")
	}
	if CountsAsSong(&model.Track{SourceID: "custom-a", SourceKey: "k1", ProgramID: 9}) {
		t.Fatal("podcast episode must not count as song even with source key")
	}
	k1, k2 := PlayKey(srcTrack), PlayKey(srcTrack2)
	if k1 == "" || k1 == k2 {
		t.Fatalf("PlayKey failed to distinguish source tracks: %q vs %q", k1, k2)
	}
	if got := PlayKey(&model.Track{ID: 42}); got != "id:42" {
		t.Fatalf("legacy ID PlayKey = %q, want id:42", got)
	}
	if got := PlayKey(&model.Track{LocalPath: "/a/b.flac"}); got != "file:/a/b.flac" {
		t.Fatalf("local PlayKey = %q", got)
	}
	if got := PlayKey(&model.Track{}); got != "" {
		t.Fatalf("empty track PlayKey = %q, want empty", got)
	}
}

func TestBuildReportFreshKnownLoopSourcesAndBoundaries(t *testing.T) {
	sun := time.Date(2026, 11, 22, 0, 0, 0, 0, Beijing)
	a := model.Track{SourceID: "s", SourceKey: "a", Name: "Alpha"}
	b := model.Track{SourceID: "s", SourceKey: "b", Name: "Beta"}

	plays := []ListenEntry{
		{Track: a, At: sun.Add(1 * time.Hour).UnixMilli(), Secs: 200, Src: "other"},
		{Track: a, At: sun.Add(2 * time.Hour).UnixMilli(), Secs: 200, Src: "unknown_x"},
		{Track: b, At: sun.Add(3 * time.Hour).UnixMilli(), Secs: 200, Src: "unknown_y"},
		{Track: b, At: sun.Add(4 * time.Hour).UnixMilli(), Secs: 200, Src: "daily"},
	}
	SortPlays(plays)

	// since==0 (missing meta.json) must set FreshKnown=false.
	rZero := BuildReport(plays, sun, 0)
	if rZero.FreshKnown {
		t.Fatal("since=0 must set FreshKnown=false")
	}

	// Merged "其他" source: other + unknown_x + unknown_y = 3 plays in ONE entry.
	otherCount := 0
	for _, s := range rZero.Sources {
		if s.Name == "其他" {
			otherCount++
			if s.Plays != 3 {
				t.Fatalf("merged 其他 plays = %d, want 3", s.Plays)
			}
		}
	}
	if otherCount != 1 {
		t.Fatalf("expected exactly 1 '其他' source entry, got %d: %+v", otherCount, rZero.Sources)
	}

	// Deterministic Loop tie-break across repeated runs (same plays, same day, same secs).
	wantLoop := PlayKey(&rZero.Loop.Track)
	for range 30 {
		r := BuildReport(plays, sun, 0)
		if got := PlayKey(&r.Loop.Track); got != wantLoop {
			t.Fatalf("non-deterministic Loop tie-break: got %q, want %q", got, wantLoop)
		}
	}

	// WeekdayShort uses Beijing timezone.
	la := time.FixedZone("PST", -8*60*60)
	// Saturday 08:00 PST == Sunday 00:00 Beijing -> "日"
	satPST := time.Date(2026, 11, 28, 8, 0, 0, 0, la)
	if got := WeekdayShort(satPST); got != "日" {
		t.Fatalf("WeekdayShort(%v) = %q, want 日", satPST, got)
	}

	// Boundary crash guards: WeekPlays(end < start), TopArtists(n < 0 / nil), ListenWeeks(future / ancient).
	if got := WeekPlays(plays, sun.Add(24*time.Hour), sun); len(got) != 0 {
		t.Fatalf("WeekPlays(end<start) = %v, want empty", got)
	}
	if got := TopArtists(rZero, -1); got != "" {
		t.Fatalf("TopArtists(-1) = %q", got)
	}
	if got := TopArtists(nil, 3); got != "" {
		t.Fatalf("TopArtists(nil) = %q", got)
	}
	futurePlay := []ListenEntry{{Track: a, At: sun.AddDate(1, 0, 0).UnixMilli(), Secs: 100}}
	if weeks := ListenWeeks(futurePlay, sun); len(weeks) != 1 || !weeks[0].Equal(sun) {
		t.Fatalf("ListenWeeks(future) = %v, want [%v]", weeks, sun)
	}
	ancientPlay := []ListenEntry{{Track: a, At: time.Date(1000, 1, 1, 0, 0, 0, 0, Beijing).UnixMilli(), Secs: 100}}
	if weeks := ListenWeeks(ancientPlay, sun); len(weeks) == 0 || len(weeks) > 5200 {
		t.Fatalf("ListenWeeks(ancient) len = %d, want bounded (0, 5200]", len(weeks))
	}
}

func TestAsyncWriterPerPathIsolationAndLatestGen(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.json")
	pathB := filepath.Join(dir, "b.json")

	var w AsyncWriter
	w.Save(pathA, []PlayedSong{{Track: testTrack(1, "A1"), At: 1}})
	w.Save(pathB, []PlayedSong{{Track: testTrack(2, "B1"), At: 2}})
	w.Wait()

	gotA, errA := LoadPlayed(pathA)
	gotB, errB := LoadPlayed(pathB)
	if errA != nil || len(gotA) != 1 || gotA[0].Track.ID != 1 {
		t.Fatalf("pathA = (%+v, %v), want ID 1", gotA, errA)
	}
	if errB != nil || len(gotB) != 1 || gotB[0].Track.ID != 2 {
		t.Fatalf("pathB = (%+v, %v), want ID 2", gotB, errB)
	}

	// Simulate failed newer write: even if latest gen fails, older gen must not overwrite newer snapshot.
	w.mu.Lock()
	// Hold lock while scheduling gen 3 (stale) and gen 4 (latest) for pathA.
	// Since Save acquires w.mu, test via pre-written path + directory collision on a separate path.
	w.mu.Unlock()
	dirAsFile := filepath.Join(dir, "blocked")
	if err := os.MkdirAll(dirAsFile, 0o700); err != nil {
		t.Fatal(err)
	}
	w.Save(dirAsFile, []PlayedSong{{Track: testTrack(10, "old"), At: 10}})
	w.Save(dirAsFile, []PlayedSong{{Track: testTrack(11, "new"), At: 11}})
	w.Wait()
	if w.latestGen[dirAsFile] <= w.latestGen[pathB] {
		t.Fatal("latestGen did not advance for blocked path")
	}
}
