package app

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// round2DB builds a temporary library database for the stable-identity
// regression tests. No user database is touched.
func round2DB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "library.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(librarySchema); err != nil {
		t.Fatal(err)
	}
	return db, path
}

func round2Like(t *testing.T, db *sql.DB, tr model.Track) {
	t.Helper()
	if _, err := transactLibrary(db, libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{tr}}); err != nil {
		t.Fatal(err)
	}
}

func round2LikedN(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=?", likedCollection).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func round2Base() model.Track {
	return model.Track{ID: 42, Name: "同一录音", SourceID: "source-a", SourceKey: "a:1",
		Candidates: []customsource.Candidate{{SourceID: "source-a", Key: "a:1"}}}
}

func TestStableIdentityCandidateChanges(t *testing.T) {
	t.Run("single source favourite", func(t *testing.T) {
		db, _ := round2DB(t)
		round2Like(t, db, round2Base())
		if got := round2LikedN(t, db); got != 1 {
			t.Fatalf("single favourite: %d", got)
		}
	})
	t.Run("add second candidate with smaller id", func(t *testing.T) {
		db, _ := round2DB(t)
		round2Like(t, db, round2Base())
		grown := round2Base()
		grown.ID = 1 // the old minimum-derived numeric id would change here
		grown.Candidates = append(grown.Candidates, customsource.Candidate{SourceID: "source-b", Key: "b:1"})
		round2Like(t, db, grown)
		if got := round2LikedN(t, db); got != 0 {
			t.Fatalf("second click after a new candidate: %d favourites", got)
		}
	})
	t.Run("swap the preferred source", func(t *testing.T) {
		db, _ := round2DB(t)
		round2Like(t, db, round2Base())
		swapped := round2Base()
		swapped.SourceID, swapped.SourceKey = "source-b", "b:1"
		swapped.Candidates = []customsource.Candidate{{SourceID: "source-a", Key: "a:1"}, {SourceID: "source-b", Key: "b:1"}}
		round2Like(t, db, swapped)
		if got := round2LikedN(t, db); got != 0 {
			t.Fatalf("after source priority swap: %d favourites", got)
		}
	})
	t.Run("disable backup then remove primary", func(t *testing.T) {
		db, _ := round2DB(t)
		both := round2Base()
		both.Candidates = []customsource.Candidate{{SourceID: "source-a", Key: "a:1"}, {SourceID: "source-b", Key: "b:1"}}
		round2Like(t, db, both)
		onlyB := round2Base()
		onlyB.SourceID, onlyB.SourceKey = "source-b", "b:1"
		onlyB.Candidates = []customsource.Candidate{{SourceID: "source-b", Key: "b:1"}}
		round2Like(t, db, onlyB)
		if got := round2LikedN(t, db); got != 0 {
			t.Fatalf("after main source removed: %d", got)
		}
	})
	t.Run("re-enable primary", func(t *testing.T) {
		db, _ := round2DB(t)
		both := round2Base()
		both.Candidates = []customsource.Candidate{{SourceID: "source-a", Key: "a:1"}, {SourceID: "source-b", Key: "b:1"}}
		round2Like(t, db, both)
		onlyB := round2Base()
		onlyB.SourceID, onlyB.SourceKey = "source-b", "b:1"
		onlyB.Candidates = []customsource.Candidate{{SourceID: "source-b", Key: "b:1"}}
		round2Like(t, db, onlyB) // removes it (same recording via the candidate it shares)
		round2Like(t, db, both)  // re-enabled primary should add it back, not duplicate
		if got := round2LikedN(t, db); got != 1 {
			t.Fatalf("after re-enabled primary: %d", got)
		}
	})
	t.Run("two fast clicks return to the original state", func(t *testing.T) {
		db, _ := round2DB(t)
		round2Like(t, db, round2Base())
		round2Like(t, db, round2Base())
		if got := round2LikedN(t, db); got != 0 {
			t.Fatalf("two clicks left %d", got)
		}
	})
}

func TestStableIdentityKeepsVersionsApart(t *testing.T) {
	live := model.Track{Name: "晴天", SourceID: "s1", SourceKey: "1", Candidates: []customsource.Candidate{{SourceID: "s1", Key: "1"}}, Duration: 269000}
	live2 := model.Track{Name: "晴天", SourceID: "s2", SourceKey: "2", Candidates: []customsource.Candidate{{SourceID: "s2", Key: "2"}}, Duration: 269000}
	studio := live
	studio.SourceID, studio.SourceKey = "s1", "1"
	cover := live
	cover.SourceID, cover.SourceKey = "s3", "3"
	cover.Candidates = nil
	if live.SameRecording(&live2) {
		t.Fatal("same title by different artist/source must not be same recording")
	}
	if live.SameRecording(&cover) {
		t.Fatal("cover with no matched candidate must not be the same recording")
	}
	local := model.Track{LocalPath: "C:/music/a.wav", Name: "晴天"}
	if live.SameRecording(&local) || local.SameRecording(&live) {
		t.Fatal("local file must not equal an online recording")
	}
	if !live.SameRecording(&studio) {
		t.Fatal("same source and key must be the same recording")
	}
}

func TestStableIdentitySurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(librarySchema); err != nil {
		t.Fatal(err)
	}
	round2Like(t, db, round2Base())
	db.Close()

	again, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	lists, err := transactLibrary(again, libraryCommand{kind: "load"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) == 0 {
		t.Fatal("reloaded library is empty")
	}
	found := false
	for _, pl := range lists {
		if pl.ID == likedCollection && len(pl.Tracks) == 1 && pl.Tracks[0].SourceID == "source-a" {
			found = true
		}
	}
	if !found {
		t.Fatalf("favourite lost after restart: %+v", lists)
	}
}

func TestLegacyFixtureReadAndResave(t *testing.T) {
	raw, err := os.ReadFile("../model/testdata/legacy_tracks.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []model.Track
	if err := json.Unmarshal(raw, &fixtures); err != nil || len(fixtures) < 1 {
		t.Fatal(err)
	}
	db, path := round2DB(t)
	b, _ := json.Marshal(fixtures[0])
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,-1,'1330348068/0',?)", b); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateLibrary(db, path); err != nil {
		t.Fatal(err)
	}
	lists, err := transactLibrary(db, libraryCommand{kind: "load"})
	if err != nil {
		t.Fatal(err)
	}
	var got *model.Track
	for i := range lists {
		if lists[i].ID == likedCollection && len(lists[i].Tracks) == 1 {
			got = &lists[i].Tracks[0]
		}
	}
	if got == nil || got.SourceKey != fixtures[0].SourceKey || got.Duration != fixtures[0].Duration || got.Name != fixtures[0].Name {
		t.Fatalf("legacy fixture read lost: %+v", got)
	}
	out, _ := json.Marshal(got)
	if !json.Valid(out) {
		t.Fatal("resaved track invalid JSON")
	}
}

func TestLibraryIdentityMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(librarySchema); err != nil {
		t.Fatal(err)
	}
	old := model.Track{ID: 123, Name: "旧收藏", SourceID: "source-a", SourceKey: "a:1"}
	raw, _ := json.Marshal(old)
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,?,?)", likedCollection, "123/0", raw); err != nil {
		t.Fatal(err)
	}
	backup, err := migrateLibrary(db, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("no backup before migration: %v", err)
	}
	var key string
	if err := db.QueryRow("SELECT track_key FROM entries WHERE seq=1").Scan(&key); err != nil {
		t.Fatal(err)
	}
	if key != old.IdentityKey() {
		t.Fatalf("track_key did not migrate: %q", key)
	}
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v != librarySchemaVersion {
		t.Fatalf("user_version %d %v", v, err)
	}
	if again, err := migrateLibrary(db, path); err != nil || again != "" {
		t.Fatalf("migration not idempotent: %q %v", again, err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries").Scan(&count); err != nil || count != 1 {
		t.Fatalf("entry count after migration %d %v", count, err)
	}
}
