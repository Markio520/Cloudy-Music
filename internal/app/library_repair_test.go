package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Check the startup path, not only the migration helper, for a newer database.
func TestRepairFutureLibraryStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	db, err := sql.Open("sqlite", path)
	repairCheck(t, err)
	_, err = db.Exec("PRAGMA user_version=42; CREATE TABLE newer(id INTEGER)")
	repairCheck(t, err)
	repairCheck(t, db.Close())
	before, err := os.ReadFile(path)
	repairCheck(t, err)
	commands := make(chan libraryCommand)
	close(commands)
	var loadErr error
	runLibrary(path, commands, make(chan struct{}), func(_ libraryCommand, _ []model.Playlist, e error) { loadErr = e })
	after, err := os.ReadFile(path)
	repairCheck(t, err)
	if loadErr == nil || !bytes.Equal(before, after) {
		t.Fatal("startup wrote to or accepted a future library")
	}
}

// The JSON decoder accepts case variants and so must the migration, even
// for libraries already marked current by the earlier migration.
func TestRepairCoverFieldVariants(t *testing.T) {
	for _, v := range []int{0, 2, 3} {
		db, path := round2DB(t)
		cover2bSetVersion(t, db, v)
		raw := []byte(`{"sourceId":"A","sourceKey":"1","name":"song","AL":{"coverSourceId":"B","coverKey":"2","picURL":"https://test.invalid/a?sig=SYNTHETIC_ONLY","unknown":9007199254740993}}`)
		_, err := db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(-1,'one',?)", raw)
		repairCheck(t, err)
		roll, err := migrateLibrary(db, path)
		repairCheck(t, err)
		if roll == "" {
			t.Errorf("v%d: missing private rollback", v)
		}
		var data []byte
		repairCheck(t, db.QueryRow("SELECT track FROM entries").Scan(&data))
		var tr model.Track
		repairCheck(t, json.Unmarshal(data, &tr))
		ref, ok := model.DecodeCoverRef(tr.Album.PicURL)
		if !ok || ref.SourceID != "B" || ref.SourceKey != "2" || !bytes.Contains(data, []byte("9007199254740993")) || bytes.Contains(data, []byte("SYNTHETIC_ONLY")) {
			t.Errorf("v%d: bad migrated cover or lost fields", v)
		}
		if again, err := migrateLibrary(db, path); err != nil || again != "" {
			t.Fatal("not idempotent")
		}
		normal, e := backupLibrary(filepath.Dir(path))
		repairCheck(t, e)
		backup, e := os.ReadFile(normal)
		repairCheck(t, e)
		if bytes.Contains(backup, []byte("SYNTHETIC_ONLY")) {
			t.Errorf("v%d: unsafe ordinary backup", v)
		}
	}
}

// A failed migration may keep a private rollback but never publish an unsafe backup.
func TestRepairBackupAfterMigrationFailure(t *testing.T) {
	db, path := round2DB(t)
	cover2bSetVersion(t, db, 2)
	_, e := db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(-1,'one',?)", cover2bSignedTrack(t, "demo", "1"))
	repairCheck(t, e)
	libraryMigrationHook = func() error { return errors.New("stop") }
	defer func() { libraryMigrationHook = nil }()
	private, err := migrateLibrary(db, path)
	if err == nil {
		t.Fatal("expected rollback")
	}
	if _, err = backupLibrary(filepath.Dir(path)); err == nil {
		t.Error("unsafe ordinary backup was allowed")
	}
	files, e := filepath.Glob(filepath.Join(filepath.Dir(path), "backups", "*.sqlite"))
	repairCheck(t, e)
	if len(files) != 0 {
		t.Error("ordinary backup published after failure")
	}
	raw, e := os.ReadFile(private)
	repairCheck(t, e)
	if !bytes.Contains(raw, []byte("FAKE_LEGACY_SIG")) {
		t.Fatal("private rollback damaged")
	}
}
