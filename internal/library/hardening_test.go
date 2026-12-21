package library

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestSQLiteDSNSpecialCharsAndBackupStatGuard(t *testing.T) {
	// Directory containing # and % must work across Open, Backup, and RestoreSnapshot.
	dir := filepath.Join(t.TempDir(), "music #1 %20 dir")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Backup before library.sqlite exists must fail without creating an empty DB file.
	if _, err := Backup(dir, nil); !os.IsNotExist(err) {
		t.Fatalf("Backup on missing DB err = %v, want os.ErrNotExist", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "library.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("Backup created empty library.sqlite on missing DB: stat err=%v", err)
	}

	path := filepath.Join(dir, "library.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open special-char path: %v", err)
	}
	defer db.Close()
	if _, err := Migrate(db, path, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Verify foreign_keys and busy_timeout bound on connection.
	var fk, bt int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = (%d, %v), want 1", fk, err)
	}
	if err := db.QueryRow("PRAGMA busy_timeout").Scan(&bt); err != nil || bt != 1500 {
		t.Fatalf("busy_timeout = (%d, %v), want 1500", bt, err)
	}

	backupPath, err := Backup(dir, nil)
	if err != nil {
		t.Fatalf("Backup in special-char dir: %v", err)
	}
	if err := RestoreSnapshot(db, backupPath); err != nil {
		t.Fatalf("RestoreSnapshot from special-char dir: %v", err)
	}
}

func TestDeletePlaylistCleansImportCandidates(t *testing.T) {
	db, _ := openTestLibrary(t)

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	pid, err := CreatePlaylist(tx, "Imported")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO playlist_import(playlist,kind,platform,origin_id,imported_at,sync_rev,sync_hash) VALUES(?,?,?,?,?,?,?)",
		pid, "file", "netease", "orig-1", 100, 1, "abc"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO playlist_import_candidates(playlist,pos,idx,source_id,source_key,title) VALUES(?,?,?,?,?,?)",
		pid, 1, 0, "s1", "k1", "Song"); err != nil {
		t.Fatal(err)
	}
	if err := DeletePlaylist(tx, pid); err != nil {
		t.Fatalf("DeletePlaylist: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var left int
	if err := db.QueryRow("SELECT COUNT(*) FROM playlist_import_candidates WHERE playlist=?", pid).Scan(&left); err != nil || left != 0 {
		t.Fatalf("orphan playlist_import_candidates left = %d, err = %v", left, err)
	}
}

func TestRestoreSnapshotPreservesImportedDuplicatesAndMetadata(t *testing.T) {
	db, dir := openTestLibrary(t)

	dupTrack := model.Track{ID: 1, Name: "Repeat", SourceID: "s1", SourceKey: "k1"}
	rawDup, _ := json.Marshal(dupTrack)

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	pid, err := CreatePlaylist(tx, "Imported List")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO playlist_import(playlist,kind,platform,origin_id,imported_at,sync_rev,sync_hash) VALUES(?,?,?,?,?,?,?)",
		pid, "link", "netease", "pl-99", 1700000000, 3, "deadbeef"); err != nil {
		t.Fatal(err)
	}
	// Insert TWO identical entries with imported=1 (allowed by partial unique index).
	if _, err := tx.Exec("INSERT INTO entries(seq,playlist,track_key,track,imported) VALUES(10,?,?,?,1),(11,?,?,?,1)",
		pid, dupTrack.IdentityKey(), rawDup, pid, dupTrack.IdentityKey(), rawDup); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO playlist_import_entries(playlist,pos,entry_seq,title,status) VALUES(?,1,10,'Repeat','matched'),(?,2,11,'Repeat','matched')",
		pid, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO playlist_import_candidates(playlist,pos,idx,source_id,source_key,title,score) VALUES(?,1,0,'s1','k1','Repeat',100)",
		pid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO playlist_import_sync_state(k,v) VALUES('cursor','42')"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO conflict_copies(id,list_id,name,created_at,reason,tracks) VALUES('c1','l1','Conflict',1234,'conflict','[]')"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	backupPath, err := Backup(dir, nil)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	// Wipe live DB state completely, then restore snapshot.
	tx, _ = db.Begin()
	_ = DeletePlaylist(tx, pid)
	_, _ = tx.Exec("DELETE FROM playlist_import_sync_state")
	_, _ = tx.Exec("DELETE FROM conflict_copies")
	_ = tx.Commit()

	if err := RestoreSnapshot(db, backupPath); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}

	var entryCnt, impCnt, impEntryCnt, candCnt, syncCnt, conflictCnt int
	_ = db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=? AND imported=1", pid).Scan(&entryCnt)
	_ = db.QueryRow("SELECT COUNT(*) FROM playlist_import WHERE playlist=? AND sync_rev=3 AND sync_hash='deadbeef'", pid).Scan(&impCnt)
	_ = db.QueryRow("SELECT COUNT(*) FROM playlist_import_entries WHERE playlist=? AND entry_seq IN (10,11)", pid).Scan(&impEntryCnt)
	_ = db.QueryRow("SELECT COUNT(*) FROM playlist_import_candidates WHERE playlist=?", pid).Scan(&candCnt)
	_ = db.QueryRow("SELECT COUNT(*) FROM playlist_import_sync_state WHERE k='cursor' AND v='42'", pid).Scan(&syncCnt)
	_ = db.QueryRow("SELECT COUNT(*) FROM conflict_copies WHERE id='c1'").Scan(&conflictCnt)

	if entryCnt != 2 {
		t.Fatalf("imported duplicate entries lost on restore: got %d, want 2", entryCnt)
	}
	if impCnt != 1 || impEntryCnt != 2 || candCnt != 1 || syncCnt != 1 || conflictCnt != 1 {
		t.Fatalf("restore metadata mismatch: imp=%d impEntries=%d cands=%d sync=%d conflict=%d",
			impCnt, impEntryCnt, candCnt, syncCnt, conflictCnt)
	}

	// Also verify RestoreSnapshot works with a legacy v2 backup lacking playlist_import* tables.
	legacyPath := filepath.Join(t.TempDir(), "legacy-v2.sqlite")
	legacyDB, err := sql.Open("sqlite", SQLiteDSN(legacyPath, false))
	if err != nil {
		t.Fatal(err)
	}
	legacyDDL := `
CREATE TABLE playlists (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
CREATE TABLE entries (seq INTEGER PRIMARY KEY, playlist INTEGER NOT NULL, track_key TEXT NOT NULL, track BLOB NOT NULL, UNIQUE(playlist, track_key));
INSERT INTO playlists(id,name) VALUES(-1,'我喜欢的音乐'),(-2,'最近播放'),(5,'OldList');
INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,5,'src:2:s1:k1','{"id":1,"name":"Repeat","sourceId":"s1","sourceKey":"k1"}');
PRAGMA user_version = 2;
`
	if _, err := legacyDB.Exec(legacyDDL); err != nil {
		t.Fatal(err)
	}
	_ = legacyDB.Close()

	if err := RestoreSnapshot(db, legacyPath); err != nil {
		t.Fatalf("RestoreSnapshot(legacy v2): %v", err)
	}
	var oldListEntries, leftoverSync int
	_ = db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=5").Scan(&oldListEntries)
	_ = db.QueryRow("SELECT COUNT(*) FROM playlist_import_sync_state").Scan(&leftoverSync)
	if oldListEntries != 1 || leftoverSync != 0 {
		t.Fatalf("legacy restore mismatch: entries=%d leftoverSync=%d", oldListEntries, leftoverSync)
	}
}

func TestMigrateIdentityKeysHandlesChainAndDeletedReplay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chain.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Chain collision (NOT duplicates):
	// seq=1 has key="10/0", track wants key="20/0" (ID=20)
	// seq=2 has key="20/0", track wants key="30/0" (ID=30)
	// seq=3 has key="30/0", track wants key="40/0" (ID=40)
	// Plus true duplicate replay:
	// seq=4 has key="oldA", track wants "src:2:s1:k1"
	// seq=5 has key="oldB", track wants "src:2:s1:k1"
	// seq=6 has key="src:2:s1:k1", track wants "src:2:s1:k1"
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		seq int64
		key string
		raw string
	}{
		{1, "10/0", `{"id":20,"name":"S1"}`},
		{2, "20/0", `{"id":30,"name":"S2"}`},
		{3, "30/0", `{"id":40,"name":"S3"}`},
		{4, "oldA", `{"id":100,"name":"Dup","sourceId":"s1","sourceKey":"k1"}`},
		{5, "oldB", `{"id":101,"name":"Dup","sourceId":"s1","sourceKey":"k1"}`},
		{6, "src:2:s1:k1", `{"id":102,"name":"Dup","sourceId":"s1","sourceKey":"k1"}`},
	}
	for _, r := range rows {
		if _, err := tx.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(?,?,?,?)", r.seq, LikedCollection, r.key, []byte(r.raw)); err != nil {
			t.Fatal(err)
		}
	}
	if err := MigrateIdentityKeys(tx); err != nil {
		t.Fatalf("MigrateIdentityKeys: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// All 3 chain songs + 1 deduplicated song (seq=4) = 4 total rows must survive!
	var cnt int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries WHERE playlist=?", LikedCollection).Scan(&cnt); err != nil || cnt != 4 {
		t.Fatalf("entries after MigrateIdentityKeys = %d, want 4", cnt)
	}
	for seq, wantKey := range map[int64]string{1: "20/0", 2: "30/0", 3: "40/0", 4: "src:2:s1:k1"} {
		var gotKey string
		if err := db.QueryRow("SELECT track_key FROM entries WHERE seq=?", seq).Scan(&gotKey); err != nil || gotKey != wantKey {
			t.Fatalf("seq %d track_key = (%q, %v), want %q", seq, gotKey, err, wantKey)
		}
	}
}

func TestApplyTrackMutationAddImportedFlagAndHasTempCoverPrefilter(t *testing.T) {
	db, _ := openTestLibrary(t)

	tx, _ := db.Begin()
	impID, _ := CreatePlaylist(tx, "Imp")
	_, _ = tx.Exec("INSERT INTO playlist_import(playlist,kind) VALUES(?,'file')", impID)
	regID, _ := CreatePlaylist(tx, "Reg")
	tr := model.Track{ID: 7, Name: "Song", SourceID: "s1", SourceKey: "k7"}
	if err := ApplyTrackMutation(tx, "add", impID, []model.Track{tr}, 0); err != nil {
		t.Fatal(err)
	}
	if err := ApplyTrackMutation(tx, "add", regID, []model.Track{tr}, 0); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit()

	var impFlag, regFlag int
	_ = db.QueryRow("SELECT imported FROM entries WHERE playlist=?", impID).Scan(&impFlag)
	_ = db.QueryRow("SELECT imported FROM entries WHERE playlist=?", regID).Scan(&regFlag)
	if impFlag != 1 || regFlag != 0 {
		t.Fatalf("imported flags: imp=%d reg=%d, want 1 and 0", impFlag, regFlag)
	}

	// Fast pre-filter cases.
	if mayHaveTemporaryCover([]byte(`{"al":{"picUrl":"cloudy-cover:abc"}}`)) {
		t.Fatal("cover ref should be rejected by pre-filter")
	}
	if mayHaveTemporaryCover([]byte(`{"al":{"picUrl":"https://cdn.example.com/a.jpg"}}`)) {
		t.Fatal("plain URL without ? or @ should be rejected by pre-filter")
	}
	if !mayHaveTemporaryCover([]byte(`{"al":{"picUrl":"HTTPS://cdn.example.com/a.jpg?sig=1"}}`)) {
		t.Fatal("uppercase HTTPS with ? should pass pre-filter")
	}
	if !mayHaveTemporaryCover([]byte(`{"al":{"picUrl":"http://user:pass@cdn.example.com/a.jpg"}}`)) {
		t.Fatal("HTTP URL with @ should pass pre-filter")
	}
	// Clean DB has no temporary covers.
	dirty, err := HasTemporaryCovers(db)
	if err != nil || dirty {
		t.Fatalf("HasTemporaryCovers(clean) = (%v, %v), want (false, nil)", dirty, err)
	}
	// Inserting a track with userinfo '@' cover must be caught.
	_, _ = db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)",
		LikedCollection, "src:1:a:9", []byte(`{"id":9,"al":{"picUrl":"http://u:p@cdn.example.com/x.jpg"}}`))
	dirty, err = HasTemporaryCovers(db)
	if err != nil || !dirty {
		t.Fatalf("HasTemporaryCovers(userinfo @) = (%v, %v), want (true, nil)", dirty, err)
	}
}
