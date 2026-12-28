package library

import (
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestPolishCoreRelinkImportedDuplicates(t *testing.T) {
	db, _ := openTestLibrary(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	pid, err := CreatePlaylist(tx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("INSERT INTO playlist_import(playlist) VALUES(?)", pid); err != nil {
		t.Fatal(err)
	}
	old := model.Track{SourceID: "s", SourceKey: "old", Name: "晴天", CustomLyrics: "first"}
	second := old
	second.CustomLyrics = "second"
	target := model.Track{SourceID: "s", SourceKey: "new", Name: "晴天"}
	original := []model.Track{old, target, second}
	if err = ReorderPlaylist(tx, pid, original); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{LikedCollection, RecentCollection} {
		if err = ReorderPlaylist(tx, id, []model.Track{old, target}); err != nil {
			t.Fatal(err)
		}
	}
	if err = RelinkTrack(tx, old, target); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{pid, LikedCollection, RecentCollection} {
		lists, err := Rows(tx, id)
		if err != nil {
			t.Fatal(err)
		}
		got := lists[0].Tracks
		want := original
		if id != pid {
			want = original[:1]
		}
		if len(got) != len(want) {
			t.Errorf("playlist %d: retained %d/%d rows", id, len(got), len(want))
			continue
		}
		for i := range got {
			if !got[i].SameRecording(&target) || got[i].CustomLyrics != want[i].CustomLyrics {
				t.Errorf("playlist %d row %d lost override or identity", id, i)
			}
		}
	}
}

func TestPolishCoreRelinkCorruptDestination(t *testing.T) {
	db, _ := openTestLibrary(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	old := model.Track{SourceID: "s", SourceKey: "old", CustomLyrics: "keep"}
	target := model.Track{SourceID: "s", SourceKey: "new"}
	if err = ReorderPlaylist(tx, LikedCollection, []model.Track{old, target}); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("UPDATE entries SET track=? WHERE track_key=?", []byte("{"), target.IdentityKey()); err != nil {
		t.Fatal(err)
	}
	if err = RelinkTrack(tx, old, target); err == nil {
		t.Error("relink reported success despite unreadable destination")
	}
	if found, err := IdentityExists(tx, LikedCollection, &old); err != nil || !found {
		t.Fatalf("original favorite lost: %v", err)
	}
}
