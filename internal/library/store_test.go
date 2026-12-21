package library

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func openTestLibrary(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "library.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := Migrate(db, path, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return db, dir
}

func TestVersionAndIntegrityCheck(t *testing.T) {
	db, _ := openTestLibrary(t)
	v, err := Version(db)
	if err != nil || v != SchemaVersion {
		t.Fatalf("Version = (%d, %v), want (%d, nil)", v, err, SchemaVersion)
	}
	if err := IntegrityCheck(db); err != nil {
		t.Fatalf("IntegrityCheck: %v", err)
	}

	// Unsupported future version must be rejected.
	if _, err := db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	if _, err := Version(db); err == nil || !strings.Contains(err.Error(), "99") {
		t.Fatalf("expected unsupported version error, got %v", err)
	}
}

func TestPlaylistCRUDAndIdentityDedup(t *testing.T) {
	db, _ := openTestLibrary(t)

	t1 := model.Track{
		ID:        101,
		Name:      "Track One",
		SourceID:  "srcA",
		SourceKey: "a1",
		Artists:   []model.Artist{{Name: "Artist A"}},
		Album:     model.Album{Name: "Album A", PicURL: "https://cdn.example.com/cover.jpg?w=300"},
		Candidates: []customsource.Candidate{
			{SourceID: "srcB", Key: "b1"},
		},
	}
	t1AltSource := model.Track{
		ID:        202,
		Name:      "Track One (Alt)",
		SourceID:  "srcB",
		SourceKey: "b1",
		Artists:   []model.Artist{{Name: "Artist A"}},
	}
	t2 := model.Track{
		ID:        102,
		Name:      "Track Two",
		SourceID:  "srcA",
		SourceKey: "a2",
		Album:     model.Album{PicURL: "https://cdn.example.com/private.jpg?token=secret123"},
	}

	// Create playlist + add tracks with cross-source dedup.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	pid, err := CreatePlaylist(tx, "Favorites Mix")
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyTrackMutation(tx, "create", pid, []model.Track{t1, t1AltSource, t2}, DefaultHistoryLimit); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	lists, err := AllRows(db)
	if err != nil {
		t.Fatal(err)
	}
	var got *model.Playlist
	for i := range lists {
		if lists[i].ID == pid {
			got = &lists[i]
			break
		}
	}
	if got == nil || got.Name != "Favorites Mix" || len(got.Tracks) != 2 {
		t.Fatalf("unexpected playlist after create: %+v", got)
	}
	// Signed cover URL on t2 must be persisted as stable cover ref, never raw token.
	if strings.Contains(got.Tracks[1].Album.PicURL, "secret123") {
		t.Fatalf("temporary signed cover leaked into DB: %q", got.Tracks[1].Album.PicURL)
	}

	// Rename & reorder.
	tx, _ = db.Begin()
	if err := RenamePlaylist(tx, pid, "Night Drive"); err != nil {
		t.Fatal(err)
	}
	if err := ReorderPlaylist(tx, pid, []model.Track{t2, t1}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx, _ = db.Begin()
	single, err := Rows(tx, pid)
	_ = tx.Rollback()
	if err != nil || len(single) != 1 || single[0].Name != "Night Drive" {
		t.Fatalf("unexpected rows after rename: %+v, err=%v", single, err)
	}
	if single[0].Tracks[0].SourceKey != "a2" || single[0].Tracks[1].SourceKey != "a1" {
		t.Fatalf("unexpected order after reorder: %+v", single[0].Tracks)
	}

	// Like toggle: first like adds, second like with alt-source candidate removes.
	tx, _ = db.Begin()
	if err := ApplyTrackMutation(tx, "like", LikedCollection, []model.Track{t1}, DefaultHistoryLimit); err != nil {
		t.Fatal(err)
	}
	exists, err := IdentityExists(tx, LikedCollection, &t1AltSource)
	if err != nil || !exists {
		t.Fatalf("expected alt source to match liked track: exists=%v err=%v", exists, err)
	}
	if err := ApplyTrackMutation(tx, "like", LikedCollection, []model.Track{t1AltSource}, DefaultHistoryLimit); err != nil {
		t.Fatal(err)
	}
	exists, err = IdentityExists(tx, LikedCollection, &t1)
	if err != nil || exists {
		t.Fatalf("expected second like toggle to remove track: exists=%v err=%v", exists, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// Play history with limit pruning & ClearRecent.
	tx, _ = db.Begin()
	for i := 1; i <= 5; i++ {
		tr := model.Track{ID: int64(i), Name: "Recent", SourceID: "src", SourceKey: string(rune('a' + i))}
		if err := ApplyTrackMutation(tx, "play", RecentCollection, []model.Track{tr}, 3); err != nil {
			t.Fatal(err)
		}
	}
	recentRows, err := Rows(tx, RecentCollection)
	if err != nil || len(recentRows) != 1 || len(recentRows[0].Tracks) != 3 {
		t.Fatalf("expected 3 recent tracks after limit pruning, got %+v err=%v", recentRows, err)
	}
	// Built-in collections are returned newest-first.
	if recentRows[0].Tracks[0].ID != 5 || recentRows[0].Tracks[2].ID != 3 {
		t.Fatalf("expected newest-first order [5,4,3], got %+v", recentRows[0].Tracks)
	}
	if err := ClearRecent(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// Delete playlist cascades entries.
	tx, _ = db.Begin()
	if err := DeletePlaylist(tx, pid); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx, _ = db.Begin()
	afterDel, err := Rows(tx, pid)
	_ = tx.Rollback()
	if err != nil || len(afterDel) != 0 {
		t.Fatalf("expected deleted playlist to be gone, got %+v err=%v", afterDel, err)
	}
}

func TestRelinkTrackPreservesOverridesAndDedupes(t *testing.T) {
	db, _ := openTestLibrary(t)

	oldT := model.Track{
		ID:           1,
		Name:         "Old",
		SourceID:     "srcOld",
		SourceKey:    "old1",
		CustomLyrics: "[00:01.00]custom",
		LocalPath:    "/music/old.flac",
		PinnedSource: "srcNew",
	}
	newT := model.Track{
		ID:        2,
		Name:      "New",
		SourceID:  "srcNew",
		SourceKey: "new1",
	}

	tx, _ := db.Begin()
	pid, _ := CreatePlaylist(tx, "Relink Test")
	_ = ApplyTrackMutation(tx, "add", pid, []model.Track{oldT}, DefaultHistoryLimit)
	if err := RelinkTrack(tx, oldT, newT); err != nil {
		t.Fatal(err)
	}
	rows, err := Rows(tx, pid)
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit()

	if len(rows) != 1 || len(rows[0].Tracks) != 1 {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	got := rows[0].Tracks[0]
	if got.SourceID != "srcNew" || got.CustomLyrics != "[00:01.00]custom" || got.LocalPath != "/music/old.flac" || got.PinnedSource != "srcNew" {
		t.Fatalf("relink lost overrides: %+v", got)
	}
}

func TestBackupAndRestoreSnapshot(t *testing.T) {
	db, dir := openTestLibrary(t)

	t1 := model.Track{ID: 1, Name: "Alpha", SourceID: "src", SourceKey: "k1"}
	t2 := model.Track{ID: 2, Name: "Beta", SourceID: "src", SourceKey: "k2"}

	tx, _ := db.Begin()
	pid, _ := CreatePlaylist(tx, "Roadtrip")
	_ = ApplyTrackMutation(tx, "add", pid, []model.Track{t1, t2}, DefaultHistoryLimit)
	_ = ApplyTrackMutation(tx, "like", LikedCollection, []model.Track{t1}, DefaultHistoryLimit)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	pruned := false
	backupPath, err := Backup(dir, &BackupOptions{
		Prune: func(d string) {
			if d == dir {
				pruned = true
			}
		},
	})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if !pruned {
		t.Fatal("expected Prune hook to run")
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	// Mutate live DB, then restore from backup.
	tx, _ = db.Begin()
	_ = DeletePlaylist(tx, pid)
	_, _ = DeleteIdentities(tx, LikedCollection, &t1)
	_ = tx.Commit()

	if err := RestoreSnapshot(db, backupPath); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	lists, err := AllRows(db)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var roadtripCount, likesCount int
	for _, pl := range lists {
		names = append(names, pl.Name)
		if pl.ID == pid {
			roadtripCount = len(pl.Tracks)
		}
		if pl.ID == LikedCollection {
			likesCount = len(pl.Tracks)
		}
	}
	if !slices.Contains(names, "Roadtrip") || roadtripCount != 2 || likesCount != 1 {
		t.Fatalf("restore mismatch: names=%v roadtrip=%d likes=%d", names, roadtripCount, likesCount)
	}

	// Dirty cover URL in DB must cause Backup to refuse.
	dirtyRaw, _ := json.Marshal(model.Track{
		ID:        9,
		Name:      "Dirty",
		SourceID:  "src",
		SourceKey: "dirty",
		Album:     model.Album{PicURL: "https://cdn.example.com/a.jpg?sig=deadbeef"},
	})
	if _, err := db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", LikedCollection, "src:dirty", dirtyRaw); err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(dir, nil); err == nil || !strings.Contains(err.Error(), "封面") {
		t.Fatalf("expected backup refusal on dirty cover, got %v", err)
	}
}
