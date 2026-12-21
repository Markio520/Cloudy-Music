package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func testTrack(id int64, name string) model.Track {
	return model.Track{ID: id, Name: name, Duration: 200000}
}

func TestAddPlayedLRUAndDedup(t *testing.T) {
	now := time.Now()
	var played []PlayedSong
	played = AddPlayed(played, testTrack(1, "a"), now)
	played = AddPlayed(played, testTrack(2, "b"), now.Add(time.Second))
	played = AddPlayed(played, testTrack(1, "a"), now.Add(2*time.Second))
	if len(played) != 2 || played[0].Track.ID != 1 || played[1].Track.ID != 2 {
		t.Fatalf("unexpected LRU order: %+v", played)
	}
	// Distinct local files with zero ID stay separate.
	played = AddPlayed(played, model.Track{Name: "x", LocalPath: `D:\x.flac`}, now)
	played = AddPlayed(played, model.Track{Name: "y", LocalPath: `D:\y.flac`}, now)
	if len(played) != 4 {
		t.Fatalf("expected 4 tracks, got %d", len(played))
	}
	// Cap at Limit (500).
	for i := range Limit + 25 {
		played = AddPlayed(played, testTrack(int64(100+i), "n"), now)
	}
	if len(played) != Limit || played[0].Track.ID != int64(100+Limit+24) {
		t.Fatalf("expected %d tracks with latest %d, got len=%d head=%d", Limit, 100+Limit+24, len(played), played[0].Track.ID)
	}
}

func TestShouldRememberThreshold(t *testing.T) {
	if ShouldRemember(9*time.Second, false) {
		t.Fatal("9s non-ended should not be remembered")
	}
	if !ShouldRemember(Threshold, false) {
		t.Fatal("10s threshold should be remembered")
	}
	if !ShouldRemember(2*time.Second, true) {
		t.Fatal("ended short track should be remembered")
	}
}

func TestRecentTracksDeduplicatesCurrent(t *testing.T) {
	cur := testTrack(2, "playing")
	played := []PlayedSong{
		{Track: testTrack(1, "one"), At: 100},
		{Track: testTrack(2, "playing"), At: 90},
		{Track: testTrack(3, "three"), At: 80},
	}
	got := RecentTracks(&cur, played)
	if len(got) != 3 || got[0].ID != 2 || got[1].ID != 1 || got[2].ID != 3 {
		t.Fatalf("unexpected recent tracks: %+v", got)
	}
	gotNoCur := RecentTracks(nil, played)
	if len(gotNoCur) != 3 || gotNoCur[0].ID != 1 {
		t.Fatalf("unexpected recent tracks without current: %+v", gotNoCur)
	}
}

func TestSaveLoadAndAsyncWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "history.json")
	now := time.Now()
	items := []PlayedSong{
		{Track: testTrack(10, "first"), At: now.UnixMilli()},
		{Track: testTrack(20, "second"), At: now.Add(-time.Minute).UnixMilli()},
	}
	if err := SavePlayed(path, items); err != nil {
		t.Fatalf("SavePlayed: %v", err)
	}
	loaded, err := LoadPlayed(path)
	if err != nil {
		t.Fatalf("LoadPlayed: %v", err)
	}
	if len(loaded) != 2 || loaded[0].Track.ID != 10 || loaded[1].Track.ID != 20 {
		t.Fatalf("loaded mismatch: %+v", loaded)
	}
	if _, err := os.Stat(path + ".part"); err == nil {
		t.Fatal("leftover .part file")
	}

	// Corrupt file returns error.
	corrupt := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(corrupt, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPlayed(corrupt); err == nil {
		t.Fatal("expected error for corrupt history.json")
	}

	// AsyncWriter writes latest generation cleanly.
	var w AsyncWriter
	for i := 1; i <= 5; i++ {
		w.Save(path, []PlayedSong{{Track: testTrack(int64(i), "gen"), At: int64(i)}})
	}
	w.Wait()
	final, err := LoadPlayed(path)
	if err != nil || len(final) != 1 || final[0].Track.ID != 5 {
		t.Fatalf("async final=%+v err=%v, want ID 5", final, err)
	}
}
