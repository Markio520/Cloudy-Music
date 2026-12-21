package library

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestMigrateV0ToV5FullPipeline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// Insert v0 rows: numeric track_key, duplicate recording under two keys,
	// and a signed cover URL with an unknown JSON field that must survive intact.
	raw1 := `{"id":1001,"name":"Song A","sourceId":"s1","sourceKey":"k1","al":{"name":"Alb","picUrl":"https://cdn.example.com/pic.jpg?sign=secret"},"extraBig":9007199254740993}`
	raw1Dup := `{"id":1002,"name":"Song A dup","sourceId":"s1","sourceKey":"k1","al":{"name":"Alb","picUrl":"https://cdn.example.com/ok.jpg?w=200"}}`
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,?,?)", LikedCollection, "1001/0", []byte(raw1)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(2,?,?,?)", LikedCollection, "1002/0", []byte(raw1Dup)); err != nil {
		t.Fatal(err)
	}

	backup, err := Migrate(db, path, nil)
	if err != nil {
		t.Fatalf("Migrate v0->v5: %v", err)
	}
	if backup == "" {
		t.Fatal("expected pre-migration backup path")
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	v, err := Version(db)
	if err != nil || v != SchemaVersion {
		t.Fatalf("version=%d err=%v, want %d", v, err, SchemaVersion)
	}

	// Duplicate recording should collapse to earlier seq=1 with stable key.
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=?", LikedCollection).Scan(&count); err != nil || count != 1 {
		t.Fatalf("entries count=%d err=%v, want 1", count, err)
	}
	var seq int64
	var key string
	var raw []byte
	if err := db.QueryRow("SELECT seq,track_key,track FROM entries WHERE playlist=?", LikedCollection).Scan(&seq, &key, &raw); err != nil {
		t.Fatal(err)
	}
	if seq != 1 {
		t.Fatalf("kept seq=%d, want 1", seq)
	}
	var tr model.Track
	if err := json.Unmarshal(raw, &tr); err != nil {
		t.Fatal(err)
	}
	if key != tr.IdentityKey() {
		t.Fatalf("track_key=%q, want %q", key, tr.IdentityKey())
	}
	if strings.Contains(string(raw), "sign=secret") {
		t.Fatalf("signed cover not cleared: %s", string(raw))
	}
	if !strings.Contains(string(raw), "9007199254740993") {
		t.Fatalf("unknown large integer field lost: %s", string(raw))
	}

	// v4 imported column must exist.
	tx, _ := db.Begin()
	hasImported, err := TableHasColumn(tx, "entries", "imported")
	_ = tx.Rollback()
	if err != nil || !hasImported {
		t.Fatalf("entries.imported missing: has=%v err=%v", hasImported, err)
	}

	// Idempotent second run must return empty backup and nil error.
	again, err := Migrate(db, path, nil)
	if err != nil || again != "" {
		t.Fatalf("second Migrate = (%q, %v), want (\"\", nil)", again, err)
	}
}

func TestMigrateV4ToV5BackfillsImportManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// Simulate a v4 database (playlist_import without sync_rev/sync_hash).
	v4DDL := `
PRAGMA foreign_keys=ON;
CREATE TABLE playlists (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
CREATE TABLE entries (
  seq INTEGER PRIMARY KEY,
  playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
  track_key TEXT NOT NULL,
  track BLOB NOT NULL,
  imported INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX entries_unique ON entries(playlist, track_key) WHERE imported = 0;
CREATE TABLE playlist_import (
  playlist INTEGER PRIMARY KEY REFERENCES playlists(id) ON DELETE CASCADE,
  kind TEXT NOT NULL DEFAULT '',
  platform TEXT NOT NULL DEFAULT '',
  origin_id TEXT NOT NULL DEFAULT '',
  imported_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE playlist_import_entries (
  playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
  pos INTEGER NOT NULL,
  entry_seq INTEGER NOT NULL DEFAULT 0,
  title TEXT NOT NULL DEFAULT '',
  artists TEXT NOT NULL DEFAULT '',
  album TEXT NOT NULL DEFAULT '',
  duration_ms INTEGER NOT NULL DEFAULT 0,
  source_id TEXT NOT NULL DEFAULT '',
  source_key TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (playlist, pos)
);
INSERT INTO playlists(id,name) VALUES(-1,'我喜欢的音乐'),(-2,'最近播放'),(10,'Imported');
INSERT INTO playlist_import(playlist,kind,platform,origin_id,imported_at) VALUES(10,'file','netease','orig-1',12345);
INSERT INTO playlist_import_entries(playlist,pos,title,artists,album,duration_ms,source_id,source_key) VALUES(10,1,'Hello','["Adele"]','25',295000,'s1','k1');
INSERT INTO entries(seq,playlist,track_key,track,imported) VALUES(1,10,'s1:k1','{"id":1,"name":"Hello","sourceId":"s1","sourceKey":"k1"}',1);
PRAGMA user_version = 4;
`
	if _, err := db.Exec(v4DDL); err != nil {
		t.Fatalf("seed v4: %v", err)
	}

	if _, err := Migrate(db, path, nil); err != nil {
		t.Fatalf("Migrate v4->v5: %v", err)
	}
	v, err := Version(db)
	if err != nil || v != SchemaVersion {
		t.Fatalf("version=%d err=%v", v, err)
	}
	var rev int64
	var hash string
	if err := db.QueryRow("SELECT sync_rev,sync_hash FROM playlist_import WHERE playlist=10").Scan(&rev, &hash); err != nil {
		t.Fatal(err)
	}
	if rev != 1 || len(hash) != 64 {
		t.Fatalf("expected rev=1 and 64-char sha256 hash, got rev=%d hash=%q", rev, hash)
	}
}

func TestMigrateRollbackAndBackupFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	raw := `{"id":1,"name":"Song","sourceId":"s1","sourceKey":"k1","al":{"picUrl":"https://cdn.example.com/a.jpg?token=xyz"}}`
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,?,?)", LikedCollection, "1/0", []byte(raw)); err != nil {
		t.Fatal(err)
	}

	// Backup failure must abort before running cover hook or starting tx.
	hookCalls := 0
	_, err = Migrate(db, path, &MigrateOptions{
		Backup:         func(*sql.DB, string) error { return errors.New("disk full") },
		CoverCleanHook: func() error { hookCalls++; return nil },
	})
	if err == nil || !strings.Contains(err.Error(), "备份") {
		t.Fatalf("expected backup error, got %v", err)
	}
	if hookCalls != 0 {
		t.Fatalf("hook called %d times after backup failure", hookCalls)
	}

	// CoverCleanHook failure must roll back the entire transaction.
	_, err = Migrate(db, path, &MigrateOptions{
		CoverCleanHook: func() error { return errors.New("injected cover failure") },
	})
	if err == nil || !strings.Contains(err.Error(), "injected cover failure") {
		t.Fatalf("expected injected error, got %v", err)
	}
	if v, _ := Version(db); v != 0 {
		t.Fatalf("version=%d after rollback, want 0", v)
	}

	// ImportSchemaHook failure must roll back the entire transaction.
	_, err = Migrate(db, path, &MigrateOptions{
		ImportSchemaHook: func() error { return errors.New("injected ddl failure") },
	})
	if err == nil || !strings.Contains(err.Error(), "injected ddl failure") {
		t.Fatalf("expected injected ddl error, got %v", err)
	}
	if v, _ := Version(db); v != 0 {
		t.Fatalf("version=%d after ddl rollback, want 0", v)
	}
}

func TestClearLegacyCoverSignatureRejectsMalformedJSON(t *testing.T) {
	if _, err := ClearLegacyCoverSignature([]byte(`not-json`)); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
	if _, err := ClearLegacyCoverSignature([]byte(`{"al":{"picUrl":123}}`)); err == nil {
		t.Fatal("expected error for non-string picUrl")
	}
	out, err := ClearLegacyCoverSignature([]byte(`{"id":1,"al":{"picUrl":"https://cdn.example.com/ok.jpg?w=200"}}`))
	if err != nil || out != nil {
		t.Fatalf("clean cover should return (nil, nil), got (%q, %v)", string(out), err)
	}
}
