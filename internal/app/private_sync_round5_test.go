package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestRound5CredentialDPAPIMigration(t *testing.T) {
	dir := t.TempDir()
	orig := cloud.Device{
		Base:    "https://sync.example.com",
		Token:   cloud.ID(),
		Library: cloud.ID(),
	}
	raw, err := json.Marshal(orig)
	if err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(dir, legacyDeviceFile)
	if err := os.WriteFile(legacyPath, raw, 0600); err != nil {
		t.Fatal(err)
	}

	// Failure during protection must leave the legacy file intact and not downgrade.
	oldHook := protectBytesHook
	protectBytesHook = func([]byte) ([]byte, error) { return nil, os.ErrPermission }
	_, _, err = loadProtectedDevice(dir)
	protectBytesHook = oldHook
	if err == nil {
		t.Fatal("expected migration error when DPAPI fails")
	}
	if _, statErr := os.Stat(legacyPath); statErr != nil {
		t.Fatalf("legacy plaintext file lost after failed migration: %v", statErr)
	}

	// Normal migration writes DPAPI protected file, reads back, verifies, then removes legacy plaintext.
	got, ok, err := loadProtectedDevice(dir)
	if err != nil || !ok || got != orig {
		t.Fatalf("migration failed: got=%+v ok=%v err=%v", got, ok, err)
	}
	if _, statErr := os.Stat(legacyPath); !os.IsNotExist(statErr) {
		t.Fatalf("legacy plaintext file still present after verified migration: %v", statErr)
	}
	protBytes, err := os.ReadFile(filepath.Join(dir, protectedDeviceFile))
	if err != nil || strings.Contains(string(protBytes), orig.Token) {
		t.Fatalf("protected file missing or exposes plaintext token: err=%v", err)
	}

	// Corrupted protected file must fail explicitly without silent downgrade.
	if err := os.WriteFile(filepath.Join(dir, protectedDeviceFile), []byte(`{"format":1,"dpapi":"AAAA"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadProtectedDevice(dir); err == nil {
		t.Fatal("expected corrupted protected file to fail")
	}
}

func TestRound5OrderSyncAndConflictCopies(t *testing.T) {
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	a, _ := round2DB(t)
	b, _ := round2DB(t)
	da, dbDev := round2bPair(t, srv), round2bPair(t, srv)

	s1 := model.Track{ID: 1, Name: "First", SourceID: "demo", SourceKey: "k1"}
	s2 := model.Track{ID: 2, Name: "Second", SourceID: "demo", SourceKey: "k2"}
	s3 := model.Track{ID: 3, Name: "Third", SourceID: "demo", SourceKey: "k3"}

	made, err := transactLibrary(a, libraryCommand{kind: "create", name: "Ordered", tracks: []model.Track{s1, s2, s3}})
	if err != nil {
		t.Fatal(err)
	}
	lidA := made[0].ID
	if _, err := syncLibrary(a, da); err != nil {
		t.Fatal(err)
	}
	listsB, err := syncLibrary(b, dbDev)
	if err != nil {
		t.Fatal(err)
	}
	plB := round2bFindList(listsB, "Ordered")
	if len(plB.Tracks) != 3 || plB.Tracks[0].SourceKey != "k1" {
		t.Fatalf("unexpected initial tracks on B: %+v", plB.Tracks)
	}

	// Reorder on A: [k3, k1, k2] and persist via transactLibrary("reorder").
	if _, err := transactLibrary(a, libraryCommand{kind: "reorder", id: lidA, tracks: []model.Track{s3, s1, s2}}); err != nil {
		t.Fatal(err)
	}
	// Concurrent offline add on B: k4.
	s4 := model.Track{ID: 4, Name: "Fourth", SourceID: "demo", SourceKey: "k4"}
	if _, err := transactLibrary(b, libraryCommand{kind: "add", id: plB.ID, tracks: []model.Track{s4}}); err != nil {
		t.Fatal(err)
	}

	if _, err := syncLibrary(a, da); err != nil {
		t.Fatal(err)
	}
	listsB, err = syncLibrary(b, dbDev)
	if err != nil {
		t.Fatal(err)
	}
	plB = round2bFindList(listsB, "Ordered")
	var keysB []string
	for _, tr := range plB.Tracks {
		keysB = append(keysB, tr.SourceKey)
	}
	if !slices.Equal(keysB, []string{"k3", "k1", "k2", "k4"}) {
		t.Fatalf("expected [k3 k1 k2 k4] after order+concurrent add, got %v", keysB)
	}

	// Delete conflict recoverable copy: A deletes Ordered while B adds k5 offline.
	if _, err := transactLibrary(a, libraryCommand{kind: "delete", id: lidA}); err != nil {
		t.Fatal(err)
	}
	s5 := model.Track{ID: 5, Name: "Fifth", SourceID: "demo", SourceKey: "k5"}
	if _, err := transactLibrary(b, libraryCommand{kind: "add", id: plB.ID, tracks: []model.Track{s5}}); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(a, da); err != nil {
		t.Fatal(err)
	}
	listsB, err = syncLibrary(b, dbDev)
	if err != nil {
		t.Fatal(err)
	}
	if got := round2bFindList(listsB, "Ordered"); got != nil {
		t.Fatalf("expected deleted playlist to be removed from active playlists")
	}
	copies, err := listConflictCopies(b)
	if err != nil || len(copies) != 1 || copies[0].Name != "Ordered" || len(copies[0].Tracks) != 5 {
		t.Fatalf("expected 1 recoverable conflict copy with 5 tracks, got %+v err=%v", copies, err)
	}
	restored, err := transactLibrary(b, libraryCommand{kind: "restore_conflict", conflictID: copies[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	plRestored := round2bFindList(restored, "Ordered（冲突恢复）")
	if plRestored == nil || plRestored.ID == 0 || len(plRestored.Tracks) != 5 {
		t.Fatalf("conflict copy restore failed: %+v", plRestored)
	}
}

func TestRound5BackupRestorePreviewAndSwitch(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "library.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(librarySchema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 3"); err != nil {
		t.Fatal(err)
	}
	s1 := model.Track{ID: 1, Name: "KeepMe", SourceID: "demo", SourceKey: "keep-1"}
	if _, err := transactLibrary(db, libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{s1}}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	snap, err := backupLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := restoreLocalBackup(dir, snap, false)
	if err != nil || preview.Likes != 1 {
		t.Fatalf("preview failed: %+v %v", preview, err)
	}

	// Modify live DB (unlike s1), then restore snap and confirm s1 returns + pre-restore backup exists.
	db2, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	db2.SetMaxOpenConns(1)
	if _, err := transactLibrary(db2, libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{s1}}); err != nil {
		t.Fatal(err)
	}
	db2.Close()

	time.Sleep(15 * time.Millisecond)
	if _, err := restoreLocalBackup(dir, snap, true); err != nil {
		t.Fatal(err)
	}
	db3, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db3.Close()
	lists, err := transactLibrary(db3, libraryCommand{kind: "load"})
	if err != nil || len(lists) == 0 || len(lists[0].Tracks) != 1 || lists[0].Tracks[0].SourceKey != "keep-1" {
		t.Fatalf("restored library unexpected: %+v %v", lists, err)
	}

	// Future version backup must be rejected.
	badSnap := filepath.Join(t.TempDir(), "future.sqlite")
	bdb, _ := sql.Open("sqlite", badSnap)
	_, _ = bdb.Exec(librarySchema + "; PRAGMA user_version = 99;")
	bdb.Close()
	if _, err := restoreLocalBackup(dir, badSnap, true); err == nil {
		t.Fatal("expected future library version to be rejected")
	}

	// Library switch test: binding to server1 then switching to server2 preserves local data.
	srv1, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv1.Close()
	srv2, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.Close()
	d1, d2 := round2bPair(t, srv1), round2bPair(t, srv2)
	if _, err := syncLibrary(db3, d1); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(db3, d2); err == nil {
		t.Fatal("expected mismatch error when syncing against a different cloud library")
	}
	if _, err := transactLibrary(db3, libraryCommand{kind: "switch_library", device: d2}); err != nil {
		t.Fatalf("library switch failed: %v", err)
	}
	if _, err := syncLibrary(db3, d2); err != nil {
		t.Fatalf("post-switch sync failed: %v", err)
	}
}

func TestRound5SyncCancellationAndDefaults(t *testing.T) {
	s := defaultSettings()
	if s.CloudAutoSync || s.CloudSyncHistory || s.CloudSyncProgress || s.CloudSyncQueue || s.CloudSyncLyricOffset {
		t.Fatalf("opt-in cloud sync flags must default off: %+v", s)
	}

	// Verify syncLibraryCtx cancels immediately when context is cancelled on an active in-flight HTTP request.
	entered := make(chan struct{}, 1)
	done := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))
	defer func() {
		close(done)
		slow.Close()
	}()
	db, _ := round2DB(t)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-entered
		cancel()
	}()
	start := time.Now()
	_, err := syncLibraryCtx(ctx, db, cloud.Device{Base: slow.URL, Token: cloud.ID(), Library: cloud.ID()})
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("expected fast cancellation, err=%v elapsed=%v", err, time.Since(start))
	}
}
