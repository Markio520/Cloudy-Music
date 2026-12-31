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
	t.Parallel()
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
	s.dbRW.RLock()
	expected, fpErr := readStateFingerprint(s.db, "main")
	s.dbRW.RUnlock()
	if fpErr != nil {
		t.Fatal(fpErr)
	}
	verifyStaleErr := verifyBackupSnapshot(oldBackup, expected)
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
	t.Parallel()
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
	// verifyBackupSnapshot must fail without removing existing valid backups.
	badExpected := backupStateFingerprint{Library: s.Library, ChangeMaxSeq: 999, ChangeCount: 999}
	err = verifyBackupSnapshot(first, badExpected)
	if err == nil {
		t.Fatal("expected verification failure for mismatched fingerprint")
	}

	listAfter, err := ListBackups(dir)
	if err != nil || len(listAfter) != 1 || listAfter[0].Path != first {
		t.Fatalf("existing valid backup was altered or pruned after failure: %+v (%v)", listAfter, err)
	}
}

func TestRestorePreservesUserPoliciesAndDefaultsWithoutCollision(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	// Create two members and register passwords.
	inv1, err := s.InviteMember(MemberInviteOptions{Nickname: "甲", ApprovalMode: ApprovalSelf})
	if err != nil {
		t.Fatal(err)
	}
	d1, err := Register(ctx, inv1.Link, "userA", "passA1234", "PC1")
	if err != nil {
		t.Fatal(err)
	}
	info1, _ := d1.AccountInfo(ctx)

	inv2, err := s.InviteMember(MemberInviteOptions{Nickname: "乙", ApprovalMode: ApprovalSelf})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := Register(ctx, inv2.Link, "userB", "passB1234", "PC2")
	if err != nil {
		t.Fatal(err)
	}
	info2, _ := d2.AccountInfo(ctx)

	// Take snapshot 1 with initial defaults & policies.
	snap1, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}

	// Also build a simulated older v2 snapshot that lacks user_policies and server_defaults tables.
	preFamilySnap := filepath.Join(t.TempDir(), "pre-family.sqlite")
	if _, err := s.db.Exec("VACUUM INTO ?", preFamilySnap); err != nil {
		t.Fatal(err)
	}
	oldDB, err := sql.Open("sqlite", preFamilySnap)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`DROP TRIGGER init_user_policy; DROP TRIGGER forget_device_meta; DROP TABLE approval_requests; DROP TABLE device_meta; DROP TABLE user_policies; DROP TABLE server_defaults;`); err != nil {
		oldDB.Close()
		t.Fatal(err)
	}
	if err := oldDB.Close(); err != nil {
		t.Fatal(err)
	}

	// Mutate live defaults, policies, AND swap usernames between user1 and user2 (triggers UNIQUE collision under naive INSERT OR REPLACE!).
	if err := s.SetServerDefaults(ServerDefaults{
		DefaultDeviceLimit:     6,
		DefaultApprovalMode:    ApprovalAdmin,
		DefaultAllowSelfRemove: false,
		DefaultAllowPassword:   false,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserPolicy(info1.UserID, UserPolicy{DeviceLimit: 4, ApprovalMode: ApprovalAdmin, AllowSelfRemove: false, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserPolicy(info2.UserID, UserPolicy{DeviceLimit: 7, ApprovalMode: ApprovalSelf, AllowSelfRemove: true, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE user_policies SET username=NULL WHERE owner IN (?,?)`, info1.UserID, info2.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE user_policies SET username='userB' WHERE owner=?`, info1.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE user_policies SET username='userA' WHERE owner=?`, info2.UserID); err != nil {
		t.Fatal(err)
	}
	s.Close()

	// Restore snapshot 1 (same schema, colliding usernames) -> must preserve live defaults, policies, and swapped usernames!
	if _, err := RestoreServerBackup(dir, snap1, true); err != nil {
		t.Fatalf("RestoreServerBackup with username swap failed: %v", err)
	}
	s2, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defs, err := s2.ServerDefaults()
	if err != nil || defs.DefaultDeviceLimit != 6 || defs.DefaultApprovalMode != ApprovalAdmin || defs.DefaultAllowSelfRemove || defs.DefaultAllowPassword {
		s2.Close()
		t.Fatalf("server_defaults not preserved on restore: %+v err=%v", defs, err)
	}
	p1, err := s2.UserPolicyOf(info1.UserID)
	if err != nil || p1.DeviceLimit != 4 || p1.ApprovalMode != ApprovalAdmin || p1.AllowSelfRemove {
		s2.Close()
		t.Fatalf("user1 policy lost: %+v err=%v", p1, err)
	}
	p2, err := s2.UserPolicyOf(info2.UserID)
	if err != nil || p2.DeviceLimit != 7 || p2.ApprovalMode != ApprovalSelf {
		s2.Close()
		t.Fatalf("user2 policy lost: %+v err=%v", p2, err)
	}
	s2.Close()

	// Restore pre-family-auth v2 snapshot (no user_policies/server_defaults tables) onto live dir ->
	// must still preserve live defaults and user_policies!
	if _, err := RestoreServerBackup(dir, preFamilySnap, true); err != nil {
		t.Fatalf("RestoreServerBackup from pre-family v2 snapshot failed: %v", err)
	}
	s3, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close()
	defs3, err := s3.ServerDefaults()
	if err != nil || defs3.DefaultDeviceLimit != 6 || defs3.DefaultApprovalMode != ApprovalAdmin {
		t.Fatalf("server_defaults lost after pre-family restore: %+v err=%v", defs3, err)
	}
	p1After, err := s3.UserPolicyOf(info1.UserID)
	if err != nil || p1After.DeviceLimit != 4 || p1After.ApprovalMode != ApprovalAdmin {
		t.Fatalf("user1 policy lost after pre-family restore: %+v err=%v", p1After, err)
	}
	p2After, err := s3.UserPolicyOf(info2.UserID)
	if err != nil || p2After.DeviceLimit != 7 {
		t.Fatalf("user2 policy lost after pre-family restore: %+v err=%v", p2After, err)
	}
}
