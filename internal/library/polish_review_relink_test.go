package library

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestPolishReviewRelinkAndUndo(t *testing.T) {
	db, dir := openTestLibrary(t)
	song := func(id int64, name string) model.Track {
		return model.Track{ID: id, Name: "同名", LocalPath: filepath.Join(dir, name)}
	}
	old, other, moved, extra := song(-1, "old.wav"), song(-2, "other.wav"), song(-3, "moved.wav"), song(-4, "extra.wav")
	old.CustomLyrics = "fixture"
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id, err := CreatePlaylist(tx, "fixture")
	must(err)
	must(ApplyTrackMutation(tx, "add", id, []model.Track{old, other}, 0))
	must(ApplyTrackMutation(tx, "like", LikedCollection, []model.Track{old}, 0))
	must(RelinkTrack(tx, old, moved))
	check := func(id int64, want ...model.Track) []model.Track {
		t.Helper()
		rows, err := Rows(tx, id)
		must(err)
		if len(rows) != 1 || len(rows[0].Tracks) != len(want) {
			t.Fatalf("playlist %d: expected %d tracks", id, len(want))
		}
		for i, tr := range rows[0].Tracks {
			if tr.LocalPath != want[i].LocalPath || tr.CustomLyrics != want[i].CustomLyrics {
				t.Fatalf("playlist %d row %d: path=%q lyrics=%q", id, i, tr.LocalPath, tr.CustomLyrics)
			}
		}
		return rows[0].Tracks
	}
	moved.CustomLyrics = old.CustomLyrics
	original := check(id, moved, other)
	check(LikedCollection, moved)
	must(ApplyTrackMutation(tx, "remove", id, []model.Track{moved}, 0))
	must(ApplyTrackMutation(tx, "add", id, []model.Track{extra}, 0))
	for range 2 {
		must(RestoreRemoved(tx, id, moved, original))
		check(id, moved, other, extra)
	}
	must(DeletePlaylist(tx, id))
	if err := RestoreRemoved(tx, id, moved, original); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("undo on deleted playlist: %v", err)
	}
	check(LikedCollection, moved)
	must(tx.Commit())
}
