package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestRepairGroup1BackupValidationMatrix(t *testing.T) {
	db, path := round2DB(t)
	dir := filepath.Dir(path)
	round2Like(t, db, round2bTrack("orig"))
	validSnap, err := backupLibrary(dir)
	if err != nil {
		t.Fatalf("backupLibrary: %v", err)
	}

	// 1. Unrelated SQLite file must fail both preview and confirm.
	unrelated := filepath.Join(t.TempDir(), "unrelated.sqlite")
	uDB, err := sql.Open("sqlite", unrelated)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uDB.Exec("CREATE TABLE notes(id INTEGER PRIMARY KEY, body TEXT)"); err != nil {
		t.Fatal(err)
	}
	_ = uDB.Close()
	if _, err := restoreLocalBackup(dir, unrelated, false); err == nil {
		t.Fatal("unrelated sqlite accepted in preview")
	}
	if _, err := restoreLocalBackup(dir, unrelated, true); err == nil {
		t.Fatal("unrelated sqlite accepted in confirm")
	}

	// 2. Corrupted JSON in entries must be rejected.
	corruptJSON := filepath.Join(t.TempDir(), "corrupt-json.sqlite")
	cDB, err := sql.Open("sqlite", corruptJSON)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cDB.Exec(librarySchema); err != nil {
		t.Fatal(err)
	}
	if _, err := cDB.Exec("PRAGMA user_version = 3"); err != nil {
		t.Fatal(err)
	}
	if _, err := cDB.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(-1,'bad',?)", []byte("{not-json")); err != nil {
		t.Fatal(err)
	}
	_ = cDB.Close()
	if _, err := restoreLocalBackup(dir, corruptJSON, false); err == nil {
		t.Fatal("corrupt entry JSON accepted in preview")
	}

	// 3. Valid older version (v0 / v2) must be accepted.
	oldVer := filepath.Join(t.TempDir(), "v2.sqlite")
	v2DB, err := sql.Open("sqlite", oldVer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v2DB.Exec(librarySchema); err != nil {
		t.Fatal(err)
	}
	if _, err := v2DB.Exec("PRAGMA user_version = 2"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(persistentTrack(round2bTrack("v2song")))
	if _, err := v2DB.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(-1,'v2song',?)", raw); err != nil {
		t.Fatal(err)
	}
	_ = v2DB.Close()
	if info, err := restoreLocalBackup(dir, oldVer, false); err != nil || info.Version != 2 || info.Likes != 1 {
		t.Fatalf("valid v2 backup rejected: info=%+v err=%v", info, err)
	}

	// 4. Snapshot swapped after preview must be rejected by expectedSHA.
	preview, err := restoreLocalBackup(dir, validSnap, false)
	if err != nil || preview.SHA256 == "" {
		t.Fatalf("preview validSnap: info=%+v err=%v", preview, err)
	}
	swapped := filepath.Join(t.TempDir(), "swapped.sqlite")
	b1, err := os.ReadFile(validSnap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(swapped, b1, 0600); err != nil {
		t.Fatal(err)
	}
	swPreview, err := restoreLocalBackup(dir, swapped, false)
	if err != nil {
		t.Fatal(err)
	}
	// Replace swapped file with v2 backup after preview.
	b2, err := os.ReadFile(oldVer)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(swapped, b2, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreLocalBackupExpected(dir, swapped, swPreview.SHA256, true); err == nil {
		t.Fatal("swapped snapshot after preview was not rejected")
	}

	// Live DB must still have its original 1 liked track and remain usable.
	if round2LikedN(t, db) != 1 {
		t.Fatalf("live db altered after rejected restores: likes=%d", round2LikedN(t, db))
	}
}

func TestRepairGroup1RestoreCrossLibraryAndOpenWorker(t *testing.T) {
	db, path := round2DB(t)
	dir := filepath.Dir(path)
	_, devA := round2Cloud(t)
	round2Like(t, db, round2bTrack("songA"))
	repairSync(t, db, devA)

	// Create a backup bound to a different library B.
	dbB, pathB := round2DB(t)
	_, devB := round2Cloud(t)
	round2Like(t, dbB, round2bTrack("songB"))
	repairSync(t, dbB, devB)
	snapB, err := backupLibrary(filepath.Dir(pathB))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restoreLocalBackup(dir, snapB, false); err == nil {
		t.Fatal("cross-library backup accepted in preview")
	}
	if _, err := restoreLocalBackup(dir, snapB, true); err == nil {
		t.Fatal("cross-library backup accepted in confirm")
	}

	// Take valid backup of A, unlike songA, then restore via restore_backup command on open DB.
	snapA, err := backupLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	previewA, err := restoreLocalBackup(dir, snapA, false)
	if err != nil {
		t.Fatal(err)
	}
	round2Like(t, db, round2bTrack("songA"))
	if round2LikedN(t, db) != 0 {
		t.Fatalf("expected 0 likes before restore")
	}
	lists, err := transactLibrary(db, libraryCommand{
		kind:        "restore_backup",
		restoreDir:  dir,
		restorePath: snapA,
		restoreSHA:  previewA.SHA256,
	})
	if err != nil {
		t.Fatalf("restore_backup command failed: %v", err)
	}
	if len(lists) == 0 || round2LikedN(t, db) != 1 {
		t.Fatalf("restore_backup did not restore likes: lists=%d likes=%d", len(lists), round2LikedN(t, db))
	}
}

func TestRepairGroup1SwitchLibraryFailurePreservesOldState(t *testing.T) {
	db, _ := round2DB(t)
	_, devA := round2Cloud(t)
	round2Like(t, db, round2bTrack("keepA"))
	repairSync(t, db, devA)

	// Target server rejects auth (401) and records whether any local changes were uploaded.
	var uploaded atomic.Int32
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b cloud.Batch
		if json.NewDecoder(r.Body).Decode(&b) == nil && len(b.Changes) > 0 {
			uploaded.Add(int32(len(b.Changes)))
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer badSrv.Close()
	devBad := cloud.Device{Base: badSrv.URL, Token: cloud.ID(), Library: cloud.ID()}

	if _, err := transactLibrary(db, libraryCommand{kind: "switch_library", device: devBad, ctx: context.Background()}); err == nil {
		t.Fatal("expected error switching to unauthorized server")
	}
	if uploaded.Load() != 0 {
		t.Fatalf("uploaded %d local changes before target server auth was verified", uploaded.Load())
	}
	st := round2State(t, db)
	if st.Library != devA.Library || st.Revision != 1 || len(st.Pending) != 0 {
		t.Fatalf("old state corrupted after failed switch: lib=%s rev=%d pending=%d", st.Library, st.Revision, len(st.Pending))
	}
	if _, err := syncLibrary(db, devA); err != nil {
		t.Fatalf("retry sync with original library failed: %v", err)
	}
}

func TestRepairGroup1PrebindAndMismatchBlockUploads(t *testing.T) {
	a := newTestApp()
	a.pl.SetVolume(0)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	a.privateCloud.device = cloud.Device{Base: srv.URL, Token: cloud.ID(), Library: cloud.ID()}
	a.settings.CloudSyncProgress = true
	a.settings.CloudSyncHistory = true
	a.settings.CloudAutoSync = true

	tr := round2bTrack("sample")
	tr.Duration = 20000
	if !a.pl.Restore(player.Session{Queue: []model.Track{tr}, Order: []int{0}, At: 0}) {
		t.Fatal("failed to restore session")
	}

	// Case 1: pendingBind = true
	a.privateCloud.pendingBind = true
	a.syncCloudExtras(false)
	a.syncCloudExtras(true)
	a.triggerAutoSyncDebounced()

	// Case 2: libraryMismatch = true
	a.privateCloud.pendingBind = false
	a.privateCloud.libraryMismatch = true
	a.syncCloudExtras(false)
	a.syncCloudExtras(true)
	a.triggerAutoSyncDebounced()

	time.Sleep(150 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("expected 0 requests while pendingBind or libraryMismatch, got %d", hits.Load())
	}
}
