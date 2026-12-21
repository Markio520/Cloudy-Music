//go:build !android

package privatecloud

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestFamilyAccountDefaultsAndPasswordMin8(t *testing.T) {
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
