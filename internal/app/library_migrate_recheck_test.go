package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// TestRound2FinalDuplicateCoverFieldsSafe covers the Codex recheck issue:
// duplicate JSON object members are lost by a map decode, so a shadowed
// signed cover can survive migration and a real ordinary backup.
func TestRound2FinalDuplicateCoverFieldsSafe(t *testing.T) {
	t.Run("lowercase duplicate picUrl is cleaned and snapshot is safe", func(t *testing.T) {
		const mark = "SYNTHETIC_DUP_LC_MARK"
		raw := []byte(`{"id":111,"name":"sample","sourceId":"demo","sourceKey":"1","al":{"name":"album","picUrl":"https://example.invalid/a?signature=` + mark + `","picUrl":"https://example.invalid/b?w=300","albumFuture":"keep"},"futureField":{"keep":true,"n":9007199254740993}}`)
		db, path := round2DB(t)
		if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'src:4:demo:1',?)", likedCollection, raw); err != nil {
			t.Fatal(err)
		}
		cover2bSetVersion(t, db, 3)
		backup, err := migrateLibrary(db, path)
		if err != nil {
			t.Fatal(err)
		}
		if backup == "" {
			t.Fatal("migration did not create a private rollback copy")
		}
		var got []byte
		if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(got, []byte(mark)) || bytes.Contains(got, []byte("signature=")) {
			t.Fatalf("active row still has the signed cover: %s", got)
		}
		if bytes.Count(got, []byte(model.CoverRefPrefix)) != 1 {
			t.Fatalf("signed duplicate was not turned into one cover reference: %s", got)
		}
		if !json.Valid(got) {
			t.Fatal("migrated JSON is invalid")
		}
		var top map[string]json.RawMessage
		if err := json.Unmarshal(got, &top); err != nil {
			t.Fatal(err)
		}
		if string(top["futureField"]) != `{"keep":true,"n":9007199254740993}` {
			t.Fatalf("unknown top field changed: %s", top["futureField"])
		}
		if !bytes.Contains(got, []byte(`"albumFuture":"keep"`)) {
			t.Fatal("unknown album field lost")
		}
		snapshot, err := backupLibrary(filepath.Dir(path))
		if err != nil {
			t.Fatalf("ordinary backup after cleaning: %v", err)
		}
		blob, err := os.ReadFile(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(blob, []byte(mark)) {
			t.Fatal("real ordinary backup SQLite still contains shadowed signature")
		}
		snapDB, err := sql.Open("sqlite", snapshot)
		if err != nil {
			t.Fatal(err)
		}
		defer snapDB.Close()
		var snapTrack []byte
		if err := snapDB.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&snapTrack); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(snapTrack, []byte(mark)) || !bytes.Contains(snapTrack, []byte("albumFuture")) {
			t.Fatalf("snapshot ordered content wrong: %s", snapTrack)
		}
		orig, err := os.ReadFile(backup)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(orig, []byte(mark)) {
			t.Fatal("private rollback copy must retain the original value for restore")
		}
		// Restart: close and reopen the database, a second migrate is a
		// no-op, and the copied private rollback can be migrated again.
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		reopened, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Close()
		reopened.SetMaxOpenConns(1)
		var afterRestart []byte
		if err := reopened.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&afterRestart); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(afterRestart, got) {
			t.Fatal("reopened database changed the cleaned row")
		}
		if again, err := migrateLibrary(reopened, path); err != nil || again != "" {
			t.Fatalf("second migrate: %q %v", again, err)
		}
		restoreDir := t.TempDir()
		restorePath := filepath.Join(restoreDir, "library.sqlite")
		if err := os.WriteFile(restorePath, orig, 0600); err != nil {
			t.Fatal(err)
		}
		restored, err := sql.Open("sqlite", restorePath)
		if err != nil {
			t.Fatal(err)
		}
		defer restored.Close()
		restored.SetMaxOpenConns(1)
		if _, err := migrateLibrary(restored, restorePath); err != nil {
			t.Fatalf("re-migrate restored copy: %v", err)
		}
		var restoredTrack []byte
		if err := restored.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&restoredTrack); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(restoredTrack, []byte(mark)) {
			t.Fatal("restored copy migration left the signature")
		}
	})

	t.Run("mixed case al and picUrl are cleaned", func(t *testing.T) {
		const mark = "SYNTHETIC_DUP_MIX_MARK"
		raw := []byte(`{"id":112,"name":"mixed","sourceId":"demo","sourceKey":"2","AL":{"Name":"album","PICURL":"https://example.invalid/a?signature=` + mark + `","PICURL":"https://example.invalid/b?w=300"}}`)
		db, path := round2DB(t)
		if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'src:4:demo:2',?)", likedCollection, raw); err != nil {
			t.Fatal(err)
		}
		cover2bSetVersion(t, db, 3)
		if _, err := migrateLibrary(db, path); err != nil {
			t.Fatal(err)
		}
		var got []byte
		if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(got, []byte(mark)) || !bytes.Contains(got, []byte(model.CoverRefPrefix)) {
			t.Fatalf("mixed-case duplicate not cleaned: %s", got)
		}
	})

	t.Run("duplicate al objects are all cleaned", func(t *testing.T) {
		raw := []byte(`{"id":113,"name":"multi","sourceId":"demo","sourceKey":"3","al":{"picUrl":"https://example.invalid/a?signature=SYNTHETIC_DUP_AL_A"},"AL":{"picUrl":"https://example.invalid/b?signature=SYNTHETIC_DUP_AL_B"},"al":{"name":"last","picUrl":"https://example.invalid/c?w=300","albumFuture":"keep"},"futureField":{"keep":true}}`)
		db, path := round2DB(t)
		if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'src:4:demo:3',?)", likedCollection, raw); err != nil {
			t.Fatal(err)
		}
		cover2bSetVersion(t, db, 3)
		if _, err := migrateLibrary(db, path); err != nil {
			t.Fatal(err)
		}
		var got []byte
		if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(got, []byte("SYNTHETIC_DUP_AL_A")) || bytes.Contains(got, []byte("SYNTHETIC_DUP_AL_B")) {
			t.Fatalf("duplicate al signature survived: %s", got)
		}
		if bytes.Count(got, []byte(model.CoverRefPrefix)) != 2 || !bytes.Contains(got, []byte(`"albumFuture":"keep"`)) {
			t.Fatalf("duplicate al cleanup count or unknown field wrong: %s", got)
		}
	})

	t.Run("normal public cover can still be backed up unchanged", func(t *testing.T) {
		raw := []byte(`{"id":114,"name":"public","sourceId":"demo","sourceKey":"4","al":{"name":"album","picUrl":"https://cdn.example/cover.jpg?w=300&h=300"},"futureField":{"x":1}}`)
		db, path := round2DB(t)
		// Build the actual current schema before adding the row. Changing
		// only user_version would leave required import tables missing.
		if _, err := migrateLibrary(db, path); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'src:4:demo:4',?)", likedCollection, raw); err != nil {
			t.Fatal(err)
		}
		if v, err := libraryVersion(db); err != nil || v != librarySchemaVersion {
			t.Fatal("expected current schema", v, err)
		}
		snap, err := backupLibrary(filepath.Dir(path))
		if err != nil {
			t.Fatalf("public cover backup failed: %v", err)
		}
		blob, err := os.ReadFile(snap)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(blob, []byte("https://cdn.example/cover.jpg?w=300&h=300")) {
			t.Fatal("public cover value was dropped from the backup")
		}
		if again, err := migrateLibrary(db, path); err != nil || again != "" {
			t.Fatalf("public cover migration: %q %v", again, err)
		}
		var got []byte
		if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, raw) {
			t.Fatalf("public cover row changed: %s", got)
		}
	})

	t.Run("ambiguous duplicate refuses ordinary backup and keeps source", func(t *testing.T) {
		const mark = "SYNTHETIC_DUP_AMBIG_MARK"
		raw := []byte(`{"id":115,"name":"ambig","sourceId":"demo","sourceKey":"5","al":{"picUrl":"https://example.invalid/a?signature=` + mark + `","picUrl":17}}`)
		db, path := round2DB(t)
		if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,?,'src:4:demo:5',?)", likedCollection, raw); err != nil {
			t.Fatal(err)
		}
		cover2bSetVersion(t, db, 3)
		if _, err := migrateLibrary(db, path); err == nil || !strings.Contains(err.Error(), "歧义") {
			t.Fatalf("ambiguous duplicate should be refused with a clear reason: %v", err)
		}
		if v := cover2bVersion(t, db); v != 3 {
			t.Fatalf("ambiguous migration changed user_version to %d", v)
		}
		var got []byte
		if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, raw) {
			t.Fatal("ambiguous migration changed the source row")
		}
		if _, err := backupLibrary(filepath.Dir(path)); err == nil {
			t.Fatal("ambiguous duplicate allowed an ordinary backup")
		}
		files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "backups", "*.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != 0 {
			t.Fatalf("ordinary backup was published: %v", files)
		}
	})
}

func TestIncompleteCurrentBackupRejected(t *testing.T) {
	db, path := round2DB(t)
	cover2bSetVersion(t, db, librarySchemaVersion)
	if _, err := backupLibrary(filepath.Dir(path)); err == nil {
		t.Fatal("claimed current schema missing import columns passed backup validation")
	}
}
