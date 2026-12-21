package library

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestSQLiteBusyTimeoutResilience(t *testing.T) {
	path := filepath.Join(t.TempDir(), "busy #1.sqlite")
	db1, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db1.Close()

	// Second connection holds a brief write lock (< busy_timeout=1500ms).
	db2, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open db2: %v", err)
	}
	defer db2.Close()

	tx2, err := db2.Begin()
	if err != nil {
		t.Fatalf("db2.Begin: %v", err)
	}
	if _, err := tx2.Exec("INSERT INTO playlists(name) VALUES('lock-holder')"); err != nil {
		_ = tx2.Rollback()
		t.Fatalf("db2 insert: %v", err)
	}

	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = tx2.Commit()
	}()

	tx1, err := db1.Begin()
	if err != nil {
		t.Fatalf("db1.Begin: %v", err)
	}
	if _, err := CreatePlaylist(tx1, "after-lock"); err != nil {
		_ = tx1.Rollback()
		t.Fatalf("CreatePlaylist under brief lock failed: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("tx1.Commit: %v", err)
	}
}

func TestPlaylistCRUDFavoritesReorderAndBatchOps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crud.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	pid, err := CreatePlaylist(tx, "我的歌单")
	if err != nil {
		t.Fatal(err)
	}
	// Built-in collections must not be renamed or deleted.
	if err := RenamePlaylist(tx, LikedCollection, "hacked"); err != nil {
		t.Fatal(err)
	}
	if err := DeletePlaylist(tx, RecentCollection); err != nil {
		t.Fatal(err)
	}
	t1 := model.Track{ID: 1, Name: "A", SourceID: "s1", SourceKey: "k1"}
	t2 := model.Track{ID: 2, Name: "B", SourceID: "s1", SourceKey: "k2"}
	t3 := model.Track{ID: 3, Name: "C", SourceID: "s1", SourceKey: "k3"}

	// Batch add + dedup.
	if err := ApplyTrackMutation(tx, "add", pid, []model.Track{t1, t2, t3, t2}, 0); err != nil {
		t.Fatal(err)
	}
	// Favorite toggle ON then OFF.
	if err := ApplyTrackMutation(tx, "like", LikedCollection, []model.Track{t1}, 0); err != nil {
		t.Fatal(err)
	}
	if err := ApplyTrackMutation(tx, "like", LikedCollection, []model.Track{t1}, 0); err != nil {
		t.Fatal(err)
	}
	// Reorder user playlist: C, A, B.
	if err := ReorderPlaylist(tx, pid, []model.Track{t3, t1, t2}); err != nil {
		t.Fatal(err)
	}
	// Batch remove A and C -> only B left.
	if err := ApplyTrackMutation(tx, "remove", pid, []model.Track{t1, t3}, 0); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	lists, err := AllRows(db)
	if err != nil {
		t.Fatal(err)
	}
	if !HasDuplicatePlaylistName(lists, "  我的歌单 ", 0) {
		t.Fatal("expected duplicate playlist name to be detected")
	}
	if HasDuplicatePlaylistName(lists, "我的歌单", pid) {
		t.Fatal("playlist should not conflict with its own excluded ID")
	}
	var foundUser, foundLiked, foundRecent bool
	for _, pl := range lists {
		switch pl.ID {
		case pid:
			foundUser = true
			if len(pl.Tracks) != 1 || pl.Tracks[0].ID != 2 {
				t.Fatalf("user playlist tracks = %+v, want [ID=2]", pl.Tracks)
			}
		case LikedCollection:
			foundLiked = true
			if pl.Name != "我喜欢的音乐" || len(pl.Tracks) != 0 {
				t.Fatalf("liked collection mutated unexpectedly: %+v", pl)
			}
		case RecentCollection:
			foundRecent = true
		}
	}
	if !foundUser || !foundLiked || !foundRecent {
		t.Fatalf("missing playlists: user=%v liked=%v recent=%v", foundUser, foundLiked, foundRecent)
	}
}
