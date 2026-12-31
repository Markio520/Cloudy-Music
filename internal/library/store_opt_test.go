package library

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestReorderPlaylistPreparedStatement(t *testing.T) {
	db, _ := openTestLibrary(t)

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	pid, err := CreatePlaylist(tx, "BatchReorder")
	if err != nil {
		t.Fatal(err)
	}
	const n = 120
	tracks := make([]model.Track, n)
	for i := range n {
		tracks[i] = model.Track{
			ID:        int64(i + 1),
			Name:      fmt.Sprintf("Track %03d", i),
			SourceID:  "src",
			SourceKey: fmt.Sprintf("k-%03d", i),
		}
	}
	if err := ReorderPlaylist(tx, pid, tracks); err != nil {
		t.Fatalf("ReorderPlaylist(%d tracks): %v", n, err)
	}
	got, err := Rows(tx, pid)
	if err != nil || len(got) != 1 || len(got[0].Tracks) != n {
		t.Fatalf("Rows after reorder: len=%d err=%v", len(got), err)
	}
	for i := range n {
		if got[0].Tracks[i].SourceKey != tracks[i].SourceKey {
			t.Fatalf("track[%d] = %q, want %q", i, got[0].Tracks[i].SourceKey, tracks[i].SourceKey)
		}
	}

	// Empty reorder clears all entries cleanly.
	if err := ReorderPlaylist(tx, pid, nil); err != nil {
		t.Fatalf("ReorderPlaylist(empty): %v", err)
	}
	got, err = Rows(tx, pid)
	if err != nil || len(got) != 1 || len(got[0].Tracks) != 0 {
		t.Fatalf("Rows after empty reorder: tracks=%d err=%v", len(got[0].Tracks), err)
	}

	// Built-in LikedCollection stores reversed on disk and reads newest-first.
	if err := ReorderPlaylist(tx, LikedCollection, tracks[:5]); err != nil {
		t.Fatalf("ReorderPlaylist(LikedCollection): %v", err)
	}
	liked, err := Rows(tx, LikedCollection)
	if err != nil || len(liked) != 1 || len(liked[0].Tracks) != 5 {
		t.Fatalf("LikedCollection rows: err=%v", err)
	}
	for i := range 5 {
		if liked[0].Tracks[i].SourceKey != tracks[i].SourceKey {
			t.Fatalf("liked[%d] = %q, want %q", i, liked[0].Tracks[i].SourceKey, tracks[i].SourceKey)
		}
	}
}

func TestRelinkTrackIndexedHitAndLegacyKeylessFallback(t *testing.T) {
	t.Run("indexed_hit", func(t *testing.T) {
		db, _ := openTestLibrary(t)
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		pid, err := CreatePlaylist(tx, "BigList")
		if err != nil {
			t.Fatal(err)
		}
		oldTrack := model.Track{
			ID:           1001,
			Name:         "Target Song",
			SourceID:     "srcA",
			SourceKey:    "old-1",
			CustomLyrics: "my-lyrics",
			Candidates:   []customsource.Candidate{{SourceID: "srcB", Key: "alt-1"}},
		}
		newTrack := model.Track{
			ID:        2001,
			Name:      "Target Song (Remastered)",
			SourceID:  "srcC",
			SourceKey: "new-1",
		}
		bulk := make([]model.Track, 0, 201)
		for i := range 200 {
			bulk = append(bulk, model.Track{
				ID:        int64(i + 1),
				Name:      fmt.Sprintf("Other %d", i),
				SourceID:  "srcA",
				SourceKey: fmt.Sprintf("other-%d", i),
			})
		}
		bulk = append(bulk, oldTrack)
		if err := ReorderPlaylist(tx, pid, bulk); err != nil {
			t.Fatal(err)
		}
		// Also place an alt-source copy in LikedCollection.
		altCopy := model.Track{
			ID:        1002,
			Name:      "Target Song",
			SourceID:  "srcB",
			SourceKey: "alt-1",
		}
		if err := ReorderPlaylist(tx, LikedCollection, []model.Track{altCopy}); err != nil {
			t.Fatal(err)
		}

		if err := RelinkTrack(tx, oldTrack, newTrack); err != nil {
			t.Fatalf("RelinkTrack indexed: %v", err)
		}

		plRows, err := Rows(tx, pid)
		if err != nil || len(plRows) != 1 || len(plRows[0].Tracks) != 201 {
			t.Fatalf("playlist rows after relink: err=%v", err)
		}
		relinked := plRows[0].Tracks[200]
		if relinked.IdentityKey() != newTrack.IdentityKey() || relinked.CustomLyrics != "my-lyrics" {
			t.Fatalf("relinked track mismatch: %+v", relinked)
		}
		likedRows, err := Rows(tx, LikedCollection)
		if err != nil || len(likedRows) != 1 || len(likedRows[0].Tracks) != 1 {
			t.Fatalf("liked rows after relink: err=%v", err)
		}
		if likedRows[0].Tracks[0].IdentityKey() != newTrack.IdentityKey() {
			t.Fatalf("alt-key liked track was not relinked: %+v", likedRows[0].Tracks[0])
		}
	})

	t.Run("legacy_keyless_fallback", func(t *testing.T) {
		db, _ := openTestLibrary(t)
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		pid, err := CreatePlaylist(tx, "LegacyList")
		if err != nil {
			t.Fatal(err)
		}
		oldTrack := model.Track{
			ID:           3001,
			Name:         "Legacy Song",
			SourceID:     "srcA",
			SourceKey:    "legacy-1",
			CustomLyrics: "keep-me",
		}
		newTrack := model.Track{
			ID:        3002,
			Name:      "Legacy Song Relinked",
			SourceID:  "srcB",
			SourceKey: "fresh-1",
		}
		raw, err := json.Marshal(oldTrack)
		if err != nil {
			t.Fatal(err)
		}
		// Insert a legacy row with empty track_key, plus a normal indexed row in LikedCollection.
		if _, err := tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", pid, "", raw); err != nil {
			t.Fatal(err)
		}
		if err := ReorderPlaylist(tx, LikedCollection, []model.Track{oldTrack}); err != nil {
			t.Fatal(err)
		}

		if err := RelinkTrack(tx, oldTrack, newTrack); err != nil {
			t.Fatalf("RelinkTrack legacy fallback: %v", err)
		}

		plRows, err := Rows(tx, pid)
		if err != nil || len(plRows) != 1 || len(plRows[0].Tracks) != 1 {
			t.Fatalf("legacy playlist rows after relink: err=%v", err)
		}
		if got := plRows[0].Tracks[0]; got.IdentityKey() != newTrack.IdentityKey() || got.CustomLyrics != "keep-me" {
			t.Fatalf("legacy keyless row not relinked properly: %+v", got)
		}
		var storedKey string
		if err := tx.QueryRow("SELECT track_key FROM entries WHERE playlist=?", pid).Scan(&storedKey); err != nil {
			t.Fatal(err)
		}
		if storedKey != newTrack.IdentityKey() {
			t.Fatalf("stored track_key = %q, want %q", storedKey, newTrack.IdentityKey())
		}
		likedRows, err := Rows(tx, LikedCollection)
		if err != nil || len(likedRows) != 1 || len(likedRows[0].Tracks) != 1 || likedRows[0].Tracks[0].IdentityKey() != newTrack.IdentityKey() {
			t.Fatalf("indexed liked row not relinked during fallback: %+v (err=%v)", likedRows, err)
		}
	})
}
