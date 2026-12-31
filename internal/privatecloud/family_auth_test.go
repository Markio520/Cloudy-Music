//go:build !android

package privatecloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFamilyAccountDefaultsAndPasswordMin8(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	// Verify global defaults: public registration OFF, limit 2, approval mode "device".
	defs, ok, err := LocalServerDefaults(dir)
	if !ok || err != nil {
		t.Fatalf("LocalServerDefaults: ok=%v err=%v", ok, err)
	}
	if defs.PublicRegistration || defs.DefaultDeviceLimit != 2 || defs.DefaultApprovalMode != ApprovalDevice || !defs.DefaultAllowSelfRemove || !defs.DefaultAllowPassword {
		t.Fatalf("unexpected defaults: %+v", defs)
	}
	// Public registration must always be rejected.
	if err := s.SetServerDefaults(ServerDefaults{PublicRegistration: true, DefaultDeviceLimit: 2, DefaultApprovalMode: ApprovalDevice}); err == nil {
		t.Fatal("public registration should be forbidden")
	}

	// Admin has unlimited devices by default.
	users, err := s.Users()
	if err != nil || len(users) != 1 || !users[0].Admin || users[0].DeviceLimit != 0 {
		t.Fatalf("unexpected admin user: %+v err=%v", users, err)
	}

	// Password minimum length is 8 (7 rejected, 8 accepted).
	inv, err := s.InviteMember(MemberInviteOptions{Nickname: "小明"})
	if err != nil || len(inv.Code) != 6 {
		t.Fatalf("InviteMember: %+v err=%v", inv, err)
	}
	if _, err := Register(ctx, inv.Link, "xiaoming", "1234567", "书房电脑"); err == nil {
		t.Fatal("7-char password should be rejected")
	}
	dev, err := Register(ctx, inv.Link, "xiaoming", "12345678", "书房电脑")
	if err != nil {
		t.Fatalf("8-char password register failed: %v", err)
	}
	info, err := dev.AccountInfo(ctx)
	if err != nil {
		t.Fatalf("AccountInfo: %v", err)
	}
	if info.Nickname != "小明" || info.Username != "xiaoming" || !info.HasPassword || info.DeviceLimit != 2 || info.DeviceCount != 1 || info.ApprovalMode != ApprovalDevice {
		t.Fatalf("unexpected account info: %+v", info)
	}

	// Changing global defaults must NOT overwrite existing members' policies.
	if _, err := LocalSetServerDefaults(dir, ServerDefaults{DefaultDeviceLimit: 4, DefaultApprovalMode: ApprovalAdmin, DefaultAllowSelfRemove: false, DefaultAllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	infoAfter, err := dev.AccountInfo(ctx)
	if err != nil || infoAfter.DeviceLimit != 2 || infoAfter.ApprovalMode != ApprovalDevice || !infoAfter.AllowSelfRemove {
		t.Fatalf("existing member policy was overwritten by global defaults: %+v err=%v", infoAfter, err)
	}
}

func TestFamilyFirstJoinSkipAndAntiTakeover(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	// Admin issues member invite (with 6-digit short code) -> member joins & skips password.
	inv, ok, err := LocalInviteMember(dir, MemberInviteOptions{Nickname: "妈妈"})
	if !ok || err != nil || len(inv.Code) != 6 {
		t.Fatalf("LocalInviteMember: ok=%v err=%v inv=%+v", ok, err, inv)
	}
	res, err := PairDetailed(ctx, s.Base+"#"+inv.Code, "客厅电脑", "Windows")
	if err != nil {
		t.Fatalf("PairDetailed first join: %v", err)
	}
	if !res.FirstJoin || !res.CanSetPassword || res.HasPassword || res.Nickname != "妈妈" {
		t.Fatalf("unexpected first join result: %+v", res)
	}

	// Skipped password: sync works normally, and later member sets password via trusted device.
	if _, err := res.Device.Exchange(ctx, Batch{}); err != nil {
		t.Fatalf("sync without password failed: %v", err)
	}
	if err := res.Device.SetInitialPassword(ctx, "mama", "short77", "妈妈"); err == nil {
		t.Fatal("7-char initial password should fail")
	}
	if err := res.Device.SetInitialPassword(ctx, "mama", "mama1234", "妈妈的音乐"); err != nil {
		t.Fatalf("SetInitialPassword: %v", err)
	}
	info, err := res.Device.AccountInfo(ctx)
	if err != nil || !info.HasPassword || info.Username != "mama" || info.Nickname != "妈妈的音乐" {
		t.Fatalf("after SetInitialPassword: %+v err=%v", info, err)
	}

	// Anti-takeover: existing member adds second device via pairing -> FirstJoin=false, CanSetPassword=false, cannot overwrite password!
	devInv, err := res.Device.InviteDevice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := PairDetailed(ctx, devInv.Link, "手机", "Android")
	if err != nil {
		t.Fatalf("second device pair: %v", err)
	}
	if second.FirstJoin || second.CanSetPassword || !second.HasPassword {
		t.Fatalf("existing member pair must never allow password setup/takeover: %+v", second)
	}
	if err := second.Device.SetInitialPassword(ctx, "hijack", "hijack1234", ""); !errors.Is(err, ErrPasswordAlreadySet) {
		t.Fatalf("expected ErrPasswordAlreadySet, got %v", err)
	}
	// Wrong current password cannot change password.
	if err := second.Device.ChangePassword(ctx, "wrongpass", "newpass123"); !errors.Is(err, ErrAccountDenied) {
		t.Fatalf("expected ErrAccountDenied on wrong current password, got %v", err)
	}
	// Correct current password changes password.
	if err := second.Device.ChangePassword(ctx, "mama1234", "mama5678"); err != nil {
		t.Fatalf("ChangePassword failed: %v", err)
	}
	// Rename device & nickname.
	if err := second.Device.RenameDevice(ctx, "", "妈妈的手机"); err != nil {
		t.Fatalf("RenameDevice: %v", err)
	}
	if err := second.Device.UpdateNickname(ctx, "老妈"); err != nil {
		t.Fatalf("UpdateNickname: %v", err)
	}
	devs, err := res.Device.MyDevices(ctx)
	if err != nil || len(devs) != 2 || devs[1].Name != "妈妈的手机" || devs[1].Platform != "Android" {
		t.Fatalf("unexpected devices: %+v err=%v", devs, err)
	}
}

func TestFamilyDeviceLimitFullBlockAndConcurrentRace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	// Create member with limit=2, approval=self to stress concurrent logins & all paths at quota.
	limit2 := 2
	inv, err := s.InviteMember(MemberInviteOptions{Nickname: "爸爸", DeviceLimit: &limit2, ApprovalMode: ApprovalSelf})
	if err != nil {
		t.Fatal(err)
	}
	d1, err := Register(ctx, inv.Link, "baba", "baba1234", "客厅电脑")
	if err != nil {
		t.Fatal(err)
	}

	// Concurrent login storm: 6 goroutines try to add devices simultaneously when 1/2 used -> AT MOST 1 succeeds!
	var okCount atomic.Int32
	var limitCount atomic.Int32
	var wg sync.WaitGroup
	var d2 Device
	var d2Mu sync.Mutex
	for i := range 6 {
		wg.Go(func() {
			dev, e := LoginDetailed(ctx, s.Base, "baba", "baba1234", "并发设备", "Windows")
			if e == nil {
				okCount.Add(1)
				d2Mu.Lock()
				d2 = dev
				d2Mu.Unlock()
			} else if errors.Is(e, ErrDeviceLimitReached) {
				limitCount.Add(1)
			} else if !errors.Is(e, ErrAccountBusy) {
				t.Errorf("goroutine %d unexpected err: %v", i, e)
			}
		})
	}
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("expected exactly 1 concurrent login to succeed (limit=2, had 1), got %d", okCount.Load())
	}
	info, _ := d1.AccountInfo(ctx)
	if info.DeviceCount != 2 {
		t.Fatalf("expected exactly 2 devices, got %d", info.DeviceCount)
	}

	// Full quota (2/2): ALL 3 paths must be blocked!
	// 1) Password login blocked
	var limErr *DeviceLimitError
	if _, err := LoginDetailed(ctx, s.Base, "baba", "baba1234", "第三台", "iOS"); !errors.As(err, &limErr) || limErr.Current != 2 || limErr.Limit != 2 {
		t.Fatalf("expected DeviceLimitError on login, got %v", err)
	}
	// 2) Self-invite blocked
	if _, err := d1.InviteDevice(ctx); !errors.Is(err, ErrDeviceLimitReached) {
		t.Fatalf("expected ErrDeviceLimitReached on self-invite, got %v", err)
	}
	// 3) Admin-issued device invite link & 6-digit code BOTH blocked at redeem time!
	admInv, err := s.InviteUser(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Pair(ctx, admInv.Link); !errors.Is(err, ErrDeviceLimitReached) {
		t.Fatalf("expected ErrDeviceLimitReached on admin invite link, got %v", err)
	}
	if _, err := Pair(ctx, s.Base+"#"+admInv.Code); !errors.Is(err, ErrDeviceLimitReached) {
		t.Fatalf("expected ErrDeviceLimitReached on admin invite code, got %v", err)
	}

	// Downgrade protection: admin lowers limit from 2 -> 1 -> existing 2 devices STAY authorized, new auth blocked!
	if err := s.SetUserPolicy(info.UserID, UserPolicy{DeviceLimit: 1, ApprovalMode: ApprovalSelf, AllowSelfRemove: false, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := d1.Exchange(ctx, Batch{}); err != nil {
		t.Fatalf("downgrade must not kick d1: %v", err)
	}
	if _, err := d2.Exchange(ctx, Batch{}); err != nil {
		t.Fatalf("downgrade must not kick d2: %v", err)
	}
	// Self-remove disabled check:
	if err := d1.RemoveDevice(ctx, digest(d2.Token)); !errors.Is(err, ErrSelfRemoveDisabled) {
		t.Fatalf("expected ErrSelfRemoveDisabled, got %v", err)
	}
	// Re-enable self-remove and raise limit back to 2, remove d2 -> frees slot -> login succeeds!
	if err := s.SetUserPolicy(info.UserID, UserPolicy{DeviceLimit: 2, ApprovalMode: ApprovalSelf, AllowSelfRemove: true, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	if err := d1.RemoveDevice(ctx, digest(d2.Token)); err != nil {
		t.Fatalf("RemoveDevice failed: %v", err)
	}
	if _, err := LoginDetailed(ctx, s.Base, "baba", "baba1234", "新手机", "Android"); err != nil {
		t.Fatalf("login after freeing slot failed: %v", err)
	}
}

func TestFamilyThreeApprovalModesAndQuotaRequests(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	// Mode 1: Default "device" (已授权设备确认) — approve & reject
	inv1, err := s.InviteMember(MemberInviteOptions{Nickname: "设备确认成员"})
	if err != nil {
		t.Fatal(err)
	}
	devA, err := Register(ctx, inv1.Link, "devuser", "pass1234", "主力电脑")
	if err != nil {
		t.Fatal(err)
	}
	var pend *PendingApprovalError
	if _, err := LoginDetailed(ctx, s.Base, "devuser", "pass1234", "新平板", "iPadOS"); !errors.As(err, &pend) || pend.ApprovalMode != ApprovalDevice {
		t.Fatalf("expected device pending approval, got %v", err)
	}
	// Poll while pending
	poll1, err := PollDeviceApproval(ctx, s.Base, pend.PollToken)
	if err != nil || poll1.Status != ApprovalStatusPending {
		t.Fatalf("poll pending: %+v err=%v", poll1, err)
	}
	// Authorized device sees pending request and rejects it first
	reqs, err := devA.PendingDeviceApprovals(ctx)
	if err != nil || len(reqs) != 1 || reqs[0].ID != pend.ApprovalID || reqs[0].DeviceName != "新平板" {
		t.Fatalf("PendingDeviceApprovals: %+v err=%v", reqs, err)
	}
	if err := devA.ResolveDeviceApproval(ctx, pend.ApprovalID, false); err != nil {
		t.Fatalf("reject device: %v", err)
	}
	pollRej, err := PollDeviceApproval(ctx, s.Base, pend.PollToken)
	if err != nil || pollRej.Status != ApprovalStatusRejected {
		t.Fatalf("expected rejected poll, got %+v err=%v", pollRej, err)
	}

	// Now retry login and approve from authorized device
	var pend2 *PendingApprovalError
	if _, err := LoginDetailed(ctx, s.Base, "devuser", "pass1234", "新手机", "Android"); !errors.As(err, &pend2) {
		t.Fatalf("expected pending approval, got %v", err)
	}
	if err := devA.ResolveDeviceApproval(ctx, pend2.ApprovalID, true); err != nil {
		t.Fatalf("approve device: %v", err)
	}
	pollOk, err := PollDeviceApproval(ctx, s.Base, pend2.PollToken)
	if err != nil || pollOk.Status != ApprovalStatusApproved || !validID(pollOk.Token) {
		t.Fatalf("expected approved token, got %+v err=%v", pollOk, err)
	}
	// One-time claim: polling again must NOT re-issue token!
	pollAgain, err := PollDeviceApproval(ctx, s.Base, pend2.PollToken)
	if err != nil || pollAgain.Token != "" || pollAgain.Status != ApprovalStatusClaimed {
		t.Fatalf("poll replay should not return token: %+v err=%v", pollAgain, err)
	}
	devB := Device{Base: s.Base, Token: pollOk.Token, Library: pollOk.Library}
	if _, err := devB.Exchange(ctx, Batch{}); err != nil {
		t.Fatalf("approved device sync failed: %v", err)
	}

	// Quota increase request from blocked 3rd login -> admin approves -> limit becomes 3!
	qReq, err := RequestQuotaWithLogin(ctx, s.Base, "devuser", "pass1234", 3, "新增平板")
	if err != nil || qReq.Kind != ApprovalKindQuotaIncrease || qReq.RequestedLimit != 3 {
		t.Fatalf("RequestQuotaWithLogin: %+v err=%v", qReq, err)
	}
	pendingAdmin, ok, err := LocalApprovals(dir, ApprovalStatusPending)
	if !ok || err != nil || len(pendingAdmin) != 1 || pendingAdmin[0].ID != qReq.ID {
		t.Fatalf("LocalApprovals: %+v err=%v", pendingAdmin, err)
	}
	if _, err := LocalResolveApproval(dir, qReq.ID, true); err != nil {
		t.Fatalf("approve quota increase: %v", err)
	}
	info, _ := devA.AccountInfo(ctx)
	if info.DeviceLimit != 3 {
		t.Fatalf("expected limit 3 after approval, got %d", info.DeviceLimit)
	}

	// Mode 2: "admin" approval mode (cannot be bypassed by login OR self-invite pairing!)
	if _, err := LocalSetUserPolicy(dir, info.UserID, UserPolicy{DeviceLimit: 4, ApprovalMode: ApprovalAdmin, AllowSelfRemove: true, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	selfInv, err := devA.InviteDevice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var pendAdmin *PendingApprovalError
	if _, err := PairDetailed(ctx, selfInv.Link, "绕过测试", "Linux"); !errors.As(err, &pendAdmin) || pendAdmin.ApprovalMode != ApprovalAdmin {
		t.Fatalf("self-invite under admin mode must require admin approval, got %v", err)
	}
	if _, err := LocalResolveApproval(dir, pendAdmin.ApprovalID, true); err != nil {
		t.Fatalf("admin approve device: %v", err)
	}
	pollAdm, err := PollDeviceApproval(ctx, s.Base, pendAdmin.PollToken)
	if err != nil || pollAdm.Status != ApprovalStatusApproved || !validID(pollAdm.Token) {
		t.Fatalf("admin approved poll: %+v err=%v", pollAdm, err)
	}
}

func TestFamilyPasswordResetAndRestartBackupConsistency(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	inv, err := s.InviteMember(MemberInviteOptions{Nickname: "妹妹", ApprovalMode: ApprovalSelf})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Register(ctx, inv.Link, "meimei", "oldpass88", "笔记本")
	if err != nil {
		t.Fatal(err)
	}
	info, _ := dev.AccountInfo(ctx)

	// Admin issues one-time password reset authorization
	reset, ok, err := LocalIssuePasswordReset(dir, info.UserID)
	if !ok || err != nil || !strings.HasPrefix(reset.Code, "RST-") || !strings.Contains(reset.Link, "#reset-") {
		t.Fatalf("LocalIssuePasswordReset: %+v ok=%v err=%v", reset, ok, err)
	}
	// Wrong reset code rejected
	if err := ResetPasswordWithCode(ctx, s.Base, "meimei", "RST-000000", "newpass99"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("expected ErrResetInvalid, got %v", err)
	}
	// Valid reset code succeeds and is single-use
	if err := ResetPasswordWithCode(ctx, s.Base, "meimei", reset.Code, "newpass99"); err != nil {
		t.Fatalf("ResetPasswordWithCode: %v", err)
	}
	if err := ResetPasswordWithCode(ctx, s.Base, "meimei", reset.Code, "again1234"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("reset code replay must fail, got %v", err)
	}
	// Old password fails, new password succeeds
	if _, err := Login(ctx, s.Base, "meimei", "oldpass88", "测试"); !errors.Is(err, ErrAccountDenied) {
		t.Fatalf("old password should fail, got %v", err)
	}

	// Custom policy + global defaults survive backup, restart, and restore!
	if err := s.SetServerDefaults(ServerDefaults{DefaultDeviceLimit: 3, DefaultApprovalMode: ApprovalAdmin, DefaultAllowSelfRemove: false, DefaultAllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserPolicy(info.UserID, UserPolicy{DeviceLimit: 5, ApprovalMode: ApprovalSelf, AllowSelfRemove: true, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Backup()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if _, err := VerifyBackup(snap); err != nil {
		t.Fatalf("VerifyBackup: %v", err)
	}
	s.Close()

	// Restart server and verify persistence
	s2, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defs2, err := s2.ServerDefaults()
	if err != nil || defs2.DefaultDeviceLimit != 3 || defs2.DefaultApprovalMode != ApprovalAdmin || defs2.DefaultAllowSelfRemove {
		t.Fatalf("defaults lost after restart: %+v err=%v", defs2, err)
	}
	pol2, err := s2.UserPolicyOf(info.UserID)
	if err != nil || pol2.DeviceLimit != 5 || pol2.ApprovalMode != ApprovalSelf {
		t.Fatalf("user policy lost after restart: %+v err=%v", pol2, err)
	}
	if _, err := Login(ctx, s2.Base, "meimei", "newpass99", "重启后设备"); err != nil {
		t.Fatalf("login with reset password after restart failed: %v", err)
	}
	s2.Close()

	// Restore into a fresh directory and verify policies & new password preserved!
	fresh := t.TempDir()
	if _, err := RestoreServerBackup(fresh, snap, true); err != nil {
		t.Fatalf("RestoreServerBackup: %v", err)
	}
	s3, err := StartWithOptions(Options{Dir: fresh, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close()
	defs3, err := s3.ServerDefaults()
	if err != nil || defs3.DefaultDeviceLimit != 3 || defs3.DefaultApprovalMode != ApprovalAdmin {
		t.Fatalf("defaults lost after restore: %+v err=%v", defs3, err)
	}
	pol3, err := s3.UserPolicyOf(info.UserID)
	if err != nil || pol3.DeviceLimit != 5 || pol3.ApprovalMode != ApprovalSelf {
		t.Fatalf("user policy lost after restore: %+v err=%v", pol3, err)
	}
	if _, err := Login(ctx, s3.Base, "meimei", "newpass99", "恢复后设备"); err != nil {
		t.Fatalf("login after restore failed: %v", err)
	}
}

func TestP0NoRecursiveDBLockDeadlockDuringBackupAndSync(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	inv, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		var wg sync.WaitGroup
		var firstErr atomic.Value
		setErr := func(e error) {
			if e != nil {
				firstErr.CompareAndSwap(nil, e)
			}
		}
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := range 25 {
				// Force touchDeviceSeen to hit DB on every exchange.
				s.accounts.seenMu.Lock()
				clear(s.accounts.lastSeen)
				s.accounts.seenMu.Unlock()
				if _, err := dev.Exchange(t.Context(), Batch{
					After: int64(i),
					Changes: []Change{{
						ID:   ID(),
						Kind: "create",
						List: ID(),
						Name: fmt.Sprintf("sync-%d", i),
					}},
				}); err != nil {
					setErr(fmt.Errorf("exchange %d: %w", i, err))
					return
				}
			}
		}()
		go func() {
			defer wg.Done()
			for i := range 8 {
				if _, err := s.BackupWithRetention(2); err != nil {
					setErr(fmt.Errorf("backup %d: %w", i, err))
					return
				}
			}
		}()
		wg.Wait()
		if v := firstErr.Load(); v != nil {
			done <- v.(error)
			return
		}
		done <- nil
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("deadlock detected between exchange/touchDeviceSeen and BackupWithRetention")
	}
}

func TestP0NoTxLeakOnFailedApprovalAndQuota(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	inv, err := s.InviteMember(MemberInviteOptions{Nickname: "小李"})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Register(ctx, inv.Link, "xiaoli", "pass1234", "主力机")
	if err != nil {
		t.Fatal(err)
	}

	// Trigger error paths in resolveApprovalTx and createQuotaRequestTx via HTTP endpoints.
	if err := dev.ResolveDeviceApproval(ctx, ID(), true); err == nil {
		t.Fatal("expected error resolving nonexistent approval")
	}
	if _, err := dev.RequestQuotaIncrease(ctx, -5, "bad limit"); err == nil {
		t.Fatal("expected error for negative requested limit")
	}
	if _, err := RequestQuotaWithLogin(ctx, s.Base, "xiaoli", "pass1234", -1, "bad limit"); err == nil {
		t.Fatal("expected error for negative requested limit via recovery")
	}

	// Single SQLite connection must NOT be leaked/hung.
	done := make(chan error, 1)
	go func() {
		if _, err := dev.AccountInfo(ctx); err != nil {
			done <- err
			return
		}
		if _, err := dev.Exchange(ctx, Batch{}); err != nil {
			done <- err
			return
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("server failed after error paths: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SQLite transaction leaked and hung server")
	}
}

func TestP0UnauthTouchDeviceSeenNoPollutionAndCap(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Send unauthenticated requests with random tokens to protected routes.
	for _, ep := range []struct {
		path string
		body string
	}{
		{"/v1/my-devices", `{"Action":"list"}`},
		{"/v1/capabilities", `{}`},
		{"/v1/packages", `{}`},
		{"/v1/package-info", `{}`},
		{"/v1/bridge", `{}`},
		{"/v1/sync", `{}`},
		{"/v1/order", `{}`},
		{"/v1/extras", `{}`},
		{"/v1/profile", `{}`},
		{"/v1/account", `{"action":"info"}`},
	} {
		req := httptest.NewRequest(http.MethodPost, ep.path, strings.NewReader(ep.body))
		req.Header.Set("Authorization", "Bearer "+ID())
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != 401 && w.Code != 403 {
			t.Fatalf("%s unauth got %d, want 401/403", ep.path, w.Code)
		}
	}

	var metaRows int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM device_meta").Scan(&metaRows); err != nil || metaRows != 0 {
		t.Fatalf("unauthenticated requests polluted device_meta: rows=%d err=%v", metaRows, err)
	}
	s.accounts.seenMu.Lock()
	seenCount := len(s.accounts.lastSeen)
	s.accounts.seenMu.Unlock()
	if seenCount != 0 {
		t.Fatalf("unauthenticated requests polluted lastSeen map: %d entries", seenCount)
	}

	// Direct touchDeviceSeen stress: non-existent device hashes never enter device_meta,
	// and in-memory lastSeen enforces hard cap <= maxSeenCacheEntries (1024).
	for range 1500 {
		s.touchDeviceSeen(digest(ID()))
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM device_meta").Scan(&metaRows); err != nil || metaRows != 0 {
		t.Fatalf("touchDeviceSeen inserted unknown devices into device_meta: rows=%d err=%v", metaRows, err)
	}
	s.accounts.seenMu.Lock()
	seenCount = len(s.accounts.lastSeen)
	s.accounts.seenMu.Unlock()
	if seenCount > maxSeenCacheEntries {
		t.Fatalf("lastSeen exceeded hard cap %d: got %d", maxSeenCacheEntries, seenCount)
	}

	// Authenticated endpoints DO update last_seen_at for real devices.
	inv, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	h := digest(dev.Token)
	resetSeen := func() {
		s.accounts.seenMu.Lock()
		delete(s.accounts.lastSeen, h)
		s.accounts.seenMu.Unlock()
		if _, err := s.db.Exec("UPDATE device_meta SET last_seen_at=0 WHERE hash=?", h); err != nil {
			t.Fatal(err)
		}
	}
	assertSeenUpdated := func(label string) {
		t.Helper()
		var ts int64
		if err := s.db.QueryRow("SELECT last_seen_at FROM device_meta WHERE hash=?", h).Scan(&ts); err != nil || ts == 0 {
			t.Fatalf("%s did not update last_seen_at: ts=%d err=%v", label, ts, err)
		}
	}
	for _, tc := range []struct {
		name string
		fn   func() error
	}{
		{"capabilities", func() error { _, _, e := dev.Capabilities(t.Context()); return e }},
		{"my-devices", func() error { _, e := dev.MyDevices(t.Context()); return e }},
		{"order", func() error { _, _, e := dev.ExchangeOrder(t.Context(), OrderBatch{}); return e }},
		{"extras", func() error { _, _, e := dev.ExchangeExtras(t.Context(), ExtrasBatch{}); return e }},
		{"profile", func() error { _, e := dev.LoadProfile(t.Context()); return e }},
		{"packages", func() error { _, e := dev.Packages(t.Context()); return e }},
		{"package-info", func() error { _, e := dev.PackageInfos(t.Context()); return e }},
		{"bridge", func() error { _, e := dev.BridgeManifests(t.Context()); return e }},
	} {
		resetSeen()
		if err := tc.fn(); err != nil {
			t.Fatalf("%s call failed: %v", tc.name, err)
		}
		assertSeenUpdated(tc.name)
	}
}

func TestP0MemberInviteShortCodeLockoutAndHighEntropyBypass(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	memInv, err := s.InviteMember(MemberInviteOptions{Nickname: "成员甲"})
	if err != nil || !shortCode(memInv.Code) {
		t.Fatalf("InviteMember: %+v err=%v", memInv, err)
	}
	devInv, err := s.InviteUser("admin")
	if err != nil || !shortCode(devInv.Code) {
		t.Fatalf("InviteUser: %+v err=%v", devInv, err)
	}
	if memInv.Code == devInv.Code {
		t.Fatal("member invite code collided with active device invite code")
	}

	// Pick a guaranteed wrong 6-digit code and fail 5 times to trigger lockout.
	bad := "000000"
	for bad == memInv.Code || bad == devInv.Code {
		bad = fmt.Sprintf("%06d", (int(bad[5]-'0')+1)%10)
	}
	for range 5 {
		if _, err := PairDetailed(ctx, s.Base+"#"+bad, "探测机", "Windows"); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("expected ErrUnauthorized on wrong code, got %v", err)
		}
	}
	// While locked out, BOTH the valid 6-digit member invite code and device invite code must fail.
	if _, err := PairDetailed(ctx, s.Base+"#"+memInv.Code, "趁机加入", "Windows"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("6-digit member invite bypassed lockout: %v", err)
	}
	if _, err := PairDetailed(ctx, s.Base+"#"+devInv.Code, "趁机配对", "Windows"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("6-digit device invite bypassed lockout: %v", err)
	}
	// High-entropy links remain usable during short-code lockout!
	res, err := PairDetailed(ctx, memInv.Link, "高熵链接成员", "Windows")
	if err != nil || !res.FirstJoin {
		t.Fatalf("high-entropy member invite link blocked by short-code lockout: %+v err=%v", res, err)
	}
	if _, err := PairDetailed(ctx, devInv.Link, "高熵链接设备", "Windows"); err != nil {
		t.Fatalf("high-entropy device invite link blocked by short-code lockout: %v", err)
	}
}

func TestP1AllowPasswordEnforcement(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	inv, err := s.InviteMember(MemberInviteOptions{Nickname: "小张", ApprovalMode: ApprovalSelf})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Register(ctx, inv.Link, "xiaozhang", "zhang1234", "电脑")
	if err != nil {
		t.Fatal(err)
	}
	info, err := dev.AccountInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Issue a password reset BEFORE disabling allow_password.
	preReset, err := s.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}

	// Admin disables password login for this member.
	if err := s.SetUserPolicy(info.UserID, UserPolicy{
		DeviceLimit:     2,
		ApprovalMode:    ApprovalSelf,
		AllowSelfRemove: true,
		AllowPassword:   false,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := LoginDetailed(ctx, s.Base, "xiaozhang", "zhang1234", "第二台", "Windows"); !errors.Is(err, ErrPasswordNotAllowed) {
		t.Fatalf("expected ErrPasswordNotAllowed on login, got %v", err)
	}
	if err := dev.ChangePassword(ctx, "zhang1234", "zhang5678"); !errors.Is(err, ErrPasswordNotAllowed) {
		t.Fatalf("expected ErrPasswordNotAllowed on change-password, got %v", err)
	}
	if _, err := s.IssuePasswordReset(info.UserID); !errors.Is(err, ErrPasswordNotAllowed) {
		t.Fatalf("expected ErrPasswordNotAllowed on IssuePasswordReset, got %v", err)
	}
	if err := ResetPasswordWithCode(ctx, s.Base, "xiaozhang", preReset.Code, "zhang9999"); !errors.Is(err, ErrResetInvalid) && !errors.Is(err, ErrPasswordNotAllowed) {
		t.Fatalf("expected pre-issued reset rejected after allow_password=0, got %v", err)
	}
	if _, err := RequestQuotaWithLogin(ctx, s.Base, "xiaozhang", "zhang1234", 4, "need more"); !errors.Is(err, ErrPasswordNotAllowed) {
		t.Fatalf("expected ErrPasswordNotAllowed on request-quota, got %v", err)
	}
}

func TestP1PasswordResetUsernameCheckAndReissueSafety(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	inv, err := s.InviteMember(MemberInviteOptions{Nickname: "重置测试", ApprovalMode: ApprovalSelf})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Register(ctx, inv.Link, "alice", "alice1234", "电脑")
	if err != nil {
		t.Fatal(err)
	}
	info, _ := dev.AccountInfo(ctx)

	rst1, err := s.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}

	// Bad username format fails with 400 immediately before PBKDF2/lookup.
	badBody, _ := json.Marshal(accountRecoveryRequest{
		Action:      "reset-password",
		Username:    "bad\x00name",
		ResetCode:   rst1.Code,
		NewPassword: "newpass1234",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/account-recovery", bytes.NewReader(badBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("invalid username format got %d, want 400", w.Code)
	}

	// Mismatched non-empty username returns ErrResetInvalid without consuming rst1.
	if err := ResetPasswordWithCode(ctx, s.Base, "wronguser", rst1.Code, "newpass1234"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("mismatched username expected ErrResetInvalid, got %v", err)
	}

	// Admin re-issues a newer reset code (rst2); rst1 must fail without deleting rst2!
	rst2, err := s.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if err := ResetPasswordWithCode(ctx, s.Base, "alice", rst1.Code, "oldcode1234"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("superseded reset code accepted: %v", err)
	}
	// Case-insensitive username match succeeds with rst2!
	if err := ResetPasswordWithCode(ctx, s.Base, "ALICE", rst2.Code, "finalpass99"); err != nil {
		t.Fatalf("case-insensitive reset with newer code failed: %v", err)
	}
	if _, err := Login(ctx, s.Base, "alice", "finalpass99", "验证机"); err != nil {
		t.Fatalf("login after reset failed: %v", err)
	}
}

func TestP1ExpiredUnclaimedApprovedDeviceReclaimed(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	limit2 := 2
	inv, err := s.InviteMember(MemberInviteOptions{Nickname: "回收测试", DeviceLimit: &limit2, ApprovalMode: ApprovalDevice})
	if err != nil {
		t.Fatal(err)
	}
	devA, err := Register(ctx, inv.Link, "reclaim", "reclaim12", "电脑A")
	if err != nil {
		t.Fatal(err)
	}

	// Device B requests login -> approved by devA -> occupies slot 2/2, never claimed.
	var pend *PendingApprovalError
	if _, err := LoginDetailed(ctx, s.Base, "reclaim", "reclaim12", "幽灵设备", "Windows"); !errors.As(err, &pend) {
		t.Fatalf("expected pending approval, got %v", err)
	}
	if err := devA.ResolveDeviceApproval(ctx, pend.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	infoFull, err := devA.AccountInfo(ctx)
	if err != nil || infoFull.DeviceCount != 2 {
		t.Fatalf("expected 2 devices before expiry, got %+v err=%v", infoFull, err)
	}

	// Simulate claim timeout without client ever calling poll.
	expiredAt := time.Now().Unix() - approvedTokenTTLSec - 10
	if _, err := s.db.Exec(`UPDATE approval_requests SET resolved_at=? WHERE id=?`, expiredAt, pend.ApprovalID); err != nil {
		t.Fatal(err)
	}
	s.accounts.invitations.Lock()
	g := s.accounts.approvedTokens[pend.ApprovalID]
	g.Expires = expiredAt
	s.accounts.approvedTokens[pend.ApprovalID] = g
	s.accounts.invitations.Unlock()

	// AccountInfo & quota check reclaim the ghost device and clear approvedTokens!
	infoAfter, err := devA.AccountInfo(ctx)
	if err != nil || infoAfter.DeviceCount != 1 {
		t.Fatalf("ghost unclaimed device not reclaimed: %+v err=%v", infoAfter, err)
	}
	s.accounts.invitations.Lock()
	_, tokenStillHeld := s.accounts.approvedTokens[pend.ApprovalID]
	s.accounts.invitations.Unlock()
	if tokenStillHeld {
		t.Fatal("expired plaintext approvedToken was not cleared")
	}

	// Member can now authorize a new device cleanly (not blocked by ghost quota).
	var pend2 *PendingApprovalError
	if _, err := LoginDetailed(ctx, s.Base, "reclaim", "reclaim12", "新设备B", "macOS"); !errors.As(err, &pend2) {
		t.Fatalf("expected new login to enter approval after quota reclaimed, got %v", err)
	}
	if err := devA.ResolveDeviceApproval(ctx, pend2.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	// Simulate server restart wiping in-memory approvedTokens before poll -> poll reclaims cleanly.
	s.accounts.invitations.Lock()
	delete(s.accounts.approvedTokens, pend2.ApprovalID)
	s.accounts.invitations.Unlock()
	pollRes, err := PollDeviceApproval(ctx, s.Base, pend2.PollToken)
	if err != nil || pollRes.Status != ApprovalStatusExpired {
		t.Fatalf("expected expired after restart loss, got %+v err=%v", pollRes, err)
	}
	infoFinal, err := devA.AccountInfo(ctx)
	if err != nil || infoFinal.DeviceCount != 1 {
		t.Fatalf("restart-lost approved device not reclaimed on poll: %+v err=%v", infoFinal, err)
	}
}

func TestP2PendingApprovalCapInviteDeepCopyCreateUserDupAndPairTrim(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	// InviteMember deep-copies pointer fields so mutating caller's variables doesn't alter invite.
	limit := 3
	allowPwd := true
	inv, err := s.InviteMember(MemberInviteOptions{
		Nickname:      "深拷贝成员",
		DeviceLimit:   &limit,
		AllowPassword: &allowPwd,
		ApprovalMode:  ApprovalDevice,
	})
	if err != nil {
		t.Fatal(err)
	}
	limit = 99
	allowPwd = false

	// PairDetailed trims trailing '/' on base and enforces unified validPlatform.
	if _, err := PairDetailed(ctx, s.Base+"/#"+inv.Code, "设备1", strings.Repeat("p", 33)); err == nil {
		t.Fatal("33-rune platform should be rejected by validPlatform")
	}
	if _, err := PairDetailed(ctx, s.Base+"/#"+inv.Code, "设备1", "Win\u202e11"); err == nil {
		t.Fatal("Bidi platform should be rejected by validPlatform")
	}
	res, err := PairDetailed(ctx, s.Base+"/#"+inv.Code, "设备1", "Windows")
	if err != nil || !res.CanSetPassword {
		t.Fatalf("PairDetailed with trailing slash failed or mutated allowPwd: %+v err=%v", res, err)
	}
	if err := res.Device.SetInitialPassword(ctx, "deepcopyuser", "pass1234", "深拷贝成员"); err != nil {
		t.Fatal(err)
	}
	info, err := res.Device.AccountInfo(ctx)
	if err != nil || info.DeviceLimit != 3 {
		t.Fatalf("expected DeviceLimit=3 (deep copied), got %+v err=%v", info, err)
	}

	// CreateUser rejects Bidi control chars and rejects names colliding with user_policies.username.
	if _, err := s.CreateUser("bad\u202euser"); err == nil {
		t.Fatal("CreateUser accepted Bidi control character")
	}
	if _, err := s.CreateUser("DEEPCOPYUSER"); err == nil {
		t.Fatal("CreateUser accepted name colliding with existing user_policies.username")
	}

	// Pending device_auth cap: submitting 7 pending requests leaves at most 5 pending (2 oldest expired).
	var ids []string
	for i := range 7 {
		var pend *PendingApprovalError
		if _, err := LoginDetailed(ctx, s.Base, "deepcopyuser", "pass1234", fmt.Sprintf("新设备-%d", i), "Linux"); !errors.As(err, &pend) {
			t.Fatalf("login %d expected pending approval, got %v", i, err)
		}
		ids = append(ids, pend.ApprovalID)
	}
	pending, err := res.Device.PendingDeviceApprovals(ctx)
	if err != nil || len(pending) != maxPendingDeviceApprovals {
		t.Fatalf("expected %d pending approvals after cap, got %d err=%v", maxPendingDeviceApprovals, len(pending), err)
	}
	// Oldest two should now be expired.
	for i := range 2 {
		var st string
		if err := s.db.QueryRow("SELECT status FROM approval_requests WHERE id=?", ids[i]).Scan(&st); err != nil || st != ApprovalStatusExpired {
			t.Fatalf("expected oldest request %d expired, got %q err=%v", i, st, err)
		}
	}
}
