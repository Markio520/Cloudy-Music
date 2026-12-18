//go:build !android

package privatecloud

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestHotBackupConsistentUnderActiveReaderAndAllTables(t *testing.T) {
	dir := t.TempDir()
	s, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	inv1, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev1, err := Pair(context.Background(), inv1)
	if err != nil {
		t.Fatal(err)
	}
	inv2, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev2, err := Pair(context.Background(), inv2)
	if err != nil {
		t.Fatal(err)
	}

	// Seed initial state (rev 1) and take an initial valid backup.
	song1 := Song{Source: "demo", Key: "s1", Title: "Song 1"}
	b1, err := dev1.Exchange(context.Background(), Batch{
		Changes: []Change{{ID: ID(), Kind: "add", List: "likes", Song: song1}},
	})
	if err != nil || b1.After != 1 {
		t.Fatalf("seed add failed: rev=%d err=%v", b1.After, err)
	}
	oldBackup, err := s.BackupWithRetention(7)
	if err != nil {
		t.Fatal(err)
	}

	// Pin an external read transaction at rev 1 so WAL checkpoint(TRUNCATE) is blocked.
	roDB, err := sql.Open("sqlite", filepath.Join(dir, "server.sqlite")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer roDB.Close()
	tx, err := roDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var pinnedRev int64
	if err := tx.QueryRow("SELECT MAX(seq) FROM changes").Scan(&pinnedRev); err != nil || pinnedRev != 1 {
		t.Fatalf("expected pinned rev 1, got %d (%v)", pinnedRev, err)
	}

	// Perform confirmed mutations across all tables while reader holds WAL pin:
	// 1. Confirmed add + remove in changes
	song2 := Song{Source: "demo", Key: "s2", Title: "Song 2"}
	b2, err := dev1.Exchange(context.Background(), Batch{
		Changes: []Change{
			{ID: ID(), Kind: "add", List: "likes", Song: song2},
			{ID: ID(), Kind: "remove", List: "likes", Song: song1},
		},
	})
	if err != nil || b2.After != 3 {
		t.Fatalf("expected rev 3, got %d (%v)", b2.After, err)
	}
	// 2. Confirmed playlist order update
	_, supported, err := dev1.ExchangeOrder(context.Background(), OrderBatch{
		Updates: []OrderUpdate{{ID: ID(), List: "likes", BaseVersion: 0, Songs: []OrderSong{{Source: "demo", Key: "s2"}}}},
	})
	if err != nil || !supported {
		t.Fatalf("order update failed: supported=%v err=%v", supported, err)
	}
	// 3. Confirmed extras update (queue + history)
	qRaw, _ := json.Marshal(QueueExtra{Songs: []Song{song2}, Index: 0})
	hRaw, _ := json.Marshal(HistoryExtra{Songs: []Song{song2}})
	_, supported, err = dev1.ExchangeExtras(context.Background(), ExtrasBatch{
		Items: []ExtraItem{
			{Kind: "queue", Payload: qRaw},
			{Kind: "history", Payload: hRaw},
		},
	})
	if err != nil || !supported {
		t.Fatalf("extras update failed: supported=%v err=%v", supported, err)
	}
	// 4. Device revocation (dev2)
	if err := s.Revoke(digest(dev2.Token)); err != nil {
		t.Fatal(err)
	}

	// Take hot backup while external reader is STILL open.
	snapUnderReader, err := s.BackupWithRetention(7)
	if err != nil {
		t.Fatalf("backup under active reader failed: %v", err)
	}
	info, err := VerifyBackup(snapUnderReader)
	if err != nil {
		t.Fatal(err)
	}
	if info.Revision != 3 || info.Changes != 3 || info.Devices != 1 {
		t.Fatalf("snapshot missed confirmed writes: %+v", info)
	}

	// Verify stale snapshot detection catches outdated oldBackup (rev 1, 2 devices, 0 extras).
	s.dbRW.Lock()
	expected, fpErr := readStateFingerprint(s.db, "main")
	verifyStaleErr := s.verifyAttachedBackupLocked(oldBackup, expected)
	s.dbRW.Unlock()
	if fpErr != nil {
		t.Fatal(fpErr)
	}
	if verifyStaleErr == nil || !strings.Contains(verifyStaleErr.Error(), "过旧") {
		t.Fatalf("expected stale snapshot error, got %v", verifyStaleErr)
	}

	// Release reader and verify subsequent backup also succeeds and preserves retention.
	_ = tx.Rollback()
	_ = roDB.Close()

	snapAfterRelease, err := s.BackupWithRetention(7)
	if err != nil {
		t.Fatalf("backup after reader release failed: %v", err)
	}
	info2, err := VerifyBackup(snapAfterRelease)
	if err != nil {
		t.Fatal(err)
	}
	if info2.Revision != 3 || info2.Devices != 1 {
		t.Fatalf("post-release snapshot mismatch: %+v", info2)
	}

	// Restore snapUnderReader into a fresh directory (preview + confirm) and verify all tables.
	restoreDir := t.TempDir()
	preview, err := RestoreServerBackup(restoreDir, snapUnderReader, false)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Revision != 3 || preview.Devices != 1 {
		t.Fatalf("preview mismatch: %+v", preview)
	}
	if _, err := RestoreServerBackup(restoreDir, snapUnderReader, true); err != nil {
		t.Fatal(err)
	}

	restoredSrv, err := Start(restoreDir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer restoredSrv.Close()

	// Verify restored server state via live protocol: dev1 works, dev2 is revoked, extras & orders intact.
	rDev1 := dev1
	rDev1.Base = restoredSrv.Base
	rDev2 := dev2
	rDev2.Base = restoredSrv.Base
	if _, err := rDev2.Exchange(context.Background(), Batch{}); err == nil {
		t.Fatal("revoked device unexpectedly authorized after restore")
	}
	gotBatch, err := rDev1.Exchange(context.Background(), Batch{After: 0})
	if err != nil || gotBatch.After != 3 || len(gotBatch.Changes) != 3 {
		t.Fatalf("restored changes mismatch: after=%d len=%d err=%v", gotBatch.After, len(gotBatch.Changes), err)
	}
	gotExtras, supported, err := rDev1.ExchangeExtras(context.Background(), ExtrasBatch{After: 0})
	if err != nil || !supported || len(gotExtras.Items) != 2 {
		t.Fatalf("restored extras mismatch: supported=%v len=%d err=%v", supported, len(gotExtras.Items), err)
	}
	gotOrders, supported, err := rDev1.ExchangeOrder(context.Background(), OrderBatch{After: 0})
	if err != nil || !supported || len(gotOrders.Records) != 1 {
		t.Fatalf("restored orders mismatch: supported=%v len=%d err=%v", supported, len(gotOrders.Records), err)
	}
}

func TestHotBackupPreservesPreviousValidBackupOnFailure(t *testing.T) {
	dir := t.TempDir()
	s, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	first, err := s.BackupWithRetention(1)
	if err != nil {
		t.Fatal(err)
	}
	listBefore, err := ListBackups(dir)
	if err != nil || len(listBefore) != 1 || listBefore[0].Path != first {
		t.Fatalf("expected 1 valid backup before failure, got %+v (%v)", listBefore, err)
	}

	// Simulate a failed verification against a stale/mismatched fingerprint:
	// verifyAttachedBackupLocked must fail without removing existing valid backups.
	s.dbRW.Lock()
	badExpected := backupStateFingerprint{Library: s.Library, ChangeMaxSeq: 999, ChangeCount: 999}
	err = s.verifyAttachedBackupLocked(first, badExpected)
	s.dbRW.Unlock()
	if err == nil {
		t.Fatal("expected verification failure for mismatched fingerprint")
	}

	listAfter, err := ListBackups(dir)
	if err != nil || len(listAfter) != 1 || listAfter[0].Path != first {
		t.Fatalf("existing valid backup was altered or pruned after failure: %+v (%v)", listAfter, err)
	}
}
