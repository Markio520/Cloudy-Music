package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestSidebarAccountShortcutThreeModes(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)

	// State 1: Offline / local user
	if !tt.HasText("本地用户") || tt.HasText("未连接私人云") || tt.HasText("仅本地") {
		t.Fatalf("expected offline sidebar account card, got texts: %v", tt.Texts())
	}

	// Clicking sidebar shortcut opens Settings directly to "我的账号"
	if err := tt.Click("我的账号"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.settingsView.open || a.settingsView.tab != settingsMyAccount {
		t.Fatalf("clicking account shortcut opened open=%v tab=%d, want settingsMyAccount(%d)", a.settingsView.open, a.settingsView.tab, settingsMyAccount)
	}
	a.settingsView.open = false
	settle(tt)

	// State 2: Connected without password
	a.privateCloud.device = cloud.Device{Base: "https://music.example.com", Token: "fixture-token", Library: "fixture-lib"}
	a.privateCloud.accountInfo = &cloud.AccountInfo{
		UserID:        "u-mama",
		Nickname:      "妈妈",
		HasPassword:   false,
		AllowPassword: true,
		DeviceCount:   1,
		DeviceLimit:   2,
	}
	settle(tt)
	if !tt.HasText("妈妈") || !tt.HasText("已同步 · 未设密码") {
		t.Fatalf("expected no-password sidebar account card, got texts: %v", tt.Texts())
	}

	// State 3a: Connected with password and finite limit
	a.privateCloud.accountInfo = &cloud.AccountInfo{
		UserID:      "u-xm",
		Nickname:    "小明",
		Username:    "xiaoming",
		HasPassword: true,
		DeviceCount: 1,
		DeviceLimit: 2,
	}
	settle(tt)
	if !tt.HasText("小明") || !tt.HasText("已同步 · 1/2 台") {
		t.Fatalf("expected full-account sidebar card, got texts: %v", tt.Texts())
	}

	// State 3b: Connected with password and unlimited devices
	a.privateCloud.accountInfo.DeviceLimit = 0
	a.privateCloud.accountInfo.DeviceCount = 3
	settle(tt)
	if !tt.HasText("已同步 · 3 台") {
		t.Fatalf("expected unlimited sidebar card '已同步 · 3 台', got texts: %v", tt.Texts())
	}
}

func TestMyAccountPageNoNormalMemberNoQuotaEditAndPasswordFlow(t *testing.T) {
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Create a normal member with no password via first-join invite
	inv, err := srv.InviteMember(cloud.MemberInviteOptions{Nickname: "妈妈"})
	if err != nil {
		t.Fatal(err)
	}
	pairRes, err := cloud.PairDetailed(t.Context(), srv.Base+"#"+inv.Code, "客厅电脑", "windows")
	if err != nil {
		t.Fatal(err)
	}
	info, err := pairRes.Device.AccountInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(dir, "settings.json")
	a.privateCloud.dataDirOverride = dir
	replies := make(chan func(), 16)
	a.privateCloud.postOverride = func(fn func()) { replies <- fn }
	until := cloudRepliesUntil(t, replies)

	// 1. Disconnected My Account page
	a.settingsView.open = true
	a.settingsView.tab = settingsMyAccount
	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if !tt.HasText("本地用户") || !tt.HasText("连接或加入私人云") || tt.HasText("使用重置码重置密码") || tt.HasText("忘记登录密码") || a.settingsCategoryOrder()[0] == settingsMyAccount {
		t.Fatalf("missing disconnected controls: %v", tt.Texts())
	}
	if err := tt.Click("连接或加入私人云"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settingsView.tab != settingsHome {
		t.Fatalf("expected switch to settingsHome, got %d", a.settingsView.tab)
	}

	if err := tt.Click("账号登录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("忘记密码？使用重置码"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.privateCloud.resetModal == nil || !tt.HasText("重置登录密码") {
		t.Fatal("reset password dialog did not open from account login")
	}
	a.privateCloud.resetModal = nil
	settle(tt)

	// 2. Connected non-admin member without password
	a.privateCloud.device = pairRes.Device
	a.privateCloud.pendingBind = false
	a.privateCloud.accountInfo = &info
	a.settingsView.tab = settingsMyAccount
	settle(tt)

	// Must NEVER display "普通成员", an exact "管理员" badge (for non-admin), or any storage quota edit controls.
	for _, forbidden := range []string{"普通成员", "管理空间", "空间配额", "设置账号密码"} {
		if tt.HasText(forbidden) {
			t.Fatalf("forbidden text %q appeared on non-admin My Account page", forbidden)
		}
	}
	for _, txt := range tt.Texts() {
		if txt == "管理员" {
			t.Fatalf("unexpected 管理员 badge appeared on non-admin My Account page")
		}
	}
	for _, required := range []string{"妈妈", "账号信息", "登录用户名", "未设置", "去设置", "我的设备", "1 / 2 台 ›", "已授权设备确认", "同步与操作", "退出登录"} {
		if !tt.HasText(required) {
			t.Fatalf("expected %q on My Account page, got: %v", required, tt.Texts())
		}
	}

	// 3. Inline nickname edit
	if err := tt.Click("修改"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.privateCloud.editingNickname {
		t.Fatal("expected inline nickname editor open")
	}
	a.privateCloud.nicknameDraft = "妈妈的音乐"
	settle(tt)
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	for a.privateCloud.busy {
		takeCloudReply(t, replies)()
	}
	settle(tt)
	if a.privateCloud.accountInfo.Nickname != "妈妈的音乐" {
		t.Fatalf("nickname not updated: %+v", a.privateCloud.accountInfo)
	}

	// 4. Initial password setup: 7 chars rejected, 8 chars accepted
	if err := tt.Click("去设置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.privateCloud.passwordModal == nil || !tt.HasText("补设登录密码") {
		t.Fatal("initial password modal did not open")
	}
	a.privateCloud.passwordModal.username = "mama"
	a.privateCloud.passwordModal.newPassword = "1234567"
	a.privateCloud.passwordModal.repeat = "1234567"
	a.submitAccountPassword()
	if !strings.Contains(a.privateCloud.passwordModal.err, "8") {
		t.Fatalf("expected 8-char validation error, got %q", a.privateCloud.passwordModal.err)
	}
	a.privateCloud.passwordModal.newPassword = "mama1234"
	a.privateCloud.passwordModal.repeat = "mama1234"
	a.submitAccountPassword()
	until("the first password", func() bool {
		s := &a.privateCloud
		return (s.passwordModal == nil || !s.passwordModal.open) && s.accountInfo.HasPassword && s.accountInfo.Username == "mama"
	})
	settle(tt)
	if a.privateCloud.passwordModal != nil || !a.privateCloud.accountInfo.HasPassword || a.privateCloud.accountInfo.Username != "mama" {
		t.Fatalf("initial password setup failed: modal=%v info=%+v", a.privateCloud.passwordModal, a.privateCloud.accountInfo)
	}
	if !tt.HasText("修改密码") {
		t.Fatalf("expected 修改密码 button after setting password, texts=%v", tt.Texts())
	}

	// 5. Change password flow
	if err := tt.Click("修改密码"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	a.privateCloud.passwordModal.currentPassword = "mama1234"
	a.privateCloud.passwordModal.newPassword = "mama5678"
	a.privateCloud.passwordModal.repeat = "mama5678"
	a.submitAccountPassword()
	until("the password change", func() bool { return a.privateCloud.passwordModal == nil || !a.privateCloud.passwordModal.open })
	settle(tt)
	if a.privateCloud.passwordModal != nil {
		t.Fatalf("change password modal stayed open: %+v", a.privateCloud.passwordModal)
	}

	// 6. Admin badge shown ONLY when Admin == true
	a.privateCloud.accountInfo.Admin = true
	settle(tt)
	foundAdminBadge := false
	for _, txt := range tt.Texts() {
		if txt == "管理员" {
			foundAdminBadge = true
			break
		}
	}
	if !foundAdminBadge {
		t.Fatal("expected exact 管理员 badge when Admin=true")
	}
	a.privateCloud.accountInfo.Admin = false
	settle(tt)

	// 7. Logout via two-step confirm
	pane, ok := tt.Find("我的账号设置项")
	if !ok {
		t.Fatal("settings pane not found")
	}
	tt.Scroll(pane.X+60, pane.Y+pane.H/2, 0, 500)
	settle(tt)
	if err := tt.Click("退出登录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("确认退出登录"); err != nil {
		t.Fatal(err)
	}
	until("the logout", func() bool { return a.privateCloud.device.Token == "" })
	settle(tt)
	if a.privateCloud.device.Token != "" {
		t.Fatal("expected disconnected after logout")
	}
}

// The account page refreshes itself every few seconds through the same queue, so
// replies are taken until the state asked for shows, however many it is.
// A closing dialog is only gone after the next frames (settle).
func cloudRepliesUntil(t *testing.T, replies <-chan func()) func(what string, done func() bool) {
	return func(what string, done func() bool) {
		t.Helper()
		limit := time.After(time.Minute)
		for !done() {
			select {
			case fn := <-replies:
				fn()
			case <-limit:
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}
}

func TestMyDevicesSubpageRenameRemoveLimitAndApprove(t *testing.T) {
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Member with default limit 2 & ApprovalDevice
	inv, err := srv.InviteMember(cloud.MemberInviteOptions{Nickname: "小明"})
	if err != nil {
		t.Fatal(err)
	}
	dev1, err := cloud.Register(t.Context(), inv.Link, "xiaoming", "pass1234", "书房电脑")
	if err != nil {
		t.Fatal(err)
	}
	// Trigger a pending new-device login request from a 2nd device (device approval mode!)
	_, loginErr := cloud.LoginDetailed(t.Context(), srv.Base, "xiaoming", "pass1234", "我的手机", "android")
	if loginErr == nil {
		t.Fatal("expected pending approval on second device login")
	}
	info, err := dev1.AccountInfo(t.Context())
	if err != nil || len(info.PendingApprovals) != 1 {
		t.Fatalf("expected 1 pending approval, got info=%+v err=%v", info, err)
	}
	devices, err := dev1.MyDevices(t.Context())
	if err != nil || len(devices) != 1 {
		t.Fatalf("expected 1 device, got %+v err=%v", devices, err)
	}

	dir := t.TempDir()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(dir, "settings.json")
	a.privateCloud.dataDirOverride = dir
	replies := make(chan func(), 16)
	a.privateCloud.postOverride = func(fn func()) { replies <- fn }
	until := cloudRepliesUntil(t, replies)
	a.privateCloud.device = dev1
	a.privateCloud.accountInfo = &info
	a.privateCloud.own.devices = devices
	a.settingsView.open = true
	a.settingsView.tab = settingsMyAccount

	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)

	// 1. Pending approval alert -> open deviceApproveDialog -> approve!
	if !tt.HasText("新设备登录请求") || !tt.HasText("查看并处理") {
		t.Fatalf("missing pending approval row: %v", tt.Texts())
	}
	if err := tt.Click("查看并处理"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.privateCloud.approveModal == nil || !tt.HasText("我的手机") || !tt.HasText("允许") || !tt.HasText("拒绝") {
		t.Fatalf("device approve dialog missing expected fields: %v", tt.Texts())
	}
	if err := tt.Click("允许"); err != nil {
		t.Fatal(err)
	}
	until("the approval", func() bool {
		s := &a.privateCloud
		return len(s.own.devices) == 2 && s.accountInfo.DeviceCount == 2
	})
	settle(tt)
	if a.privateCloud.approveModal != nil {
		t.Fatal("device approve modal should close after resolving last request")
	}
	if len(a.privateCloud.own.devices) != 2 || a.privateCloud.accountInfo.DeviceCount != 2 {
		t.Fatalf("expected 2 devices after approval, got %d / %+v", len(a.privateCloud.own.devices), a.privateCloud.accountInfo)
	}

	// 2. Navigate to "我的设备" subpage
	if err := tt.Click("2 / 2 台 ›"); err != nil {
		t.Fatal(err)
	}
	takeCloudReply(t, replies)() // background refresh triggered on entering subpage
	settle(tt)
	if !a.privateCloud.myDevicesSubpage || !tt.HasText("我的设备") || !tt.HasText("‹ 我的账号") {
		t.Fatalf("did not enter My Devices subpage: %v", tt.Texts())
	}

	// 3. Quota full -> clicking "申请增加额度" opens deviceLimitDialog -> submits RequestQuotaIncrease!
	if !tt.HasText("申请增加额度") {
		t.Fatalf("expected quota increase action when 2/2 full: %v", tt.Texts())
	}
	if err := tt.Click("申请增加额度"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.privateCloud.limitModal == nil || !tt.HasText("已达到设备数量上限") {
		t.Fatalf("device limit modal did not open: %v", tt.Texts())
	}
	a.privateCloud.limitModal.reason = "新增平板设备"
	a.submitQuotaIncreaseRequest()
	until("the quota request", func() bool { return a.privateCloud.limitModal.submitted })
	settle(tt)
	if !a.privateCloud.limitModal.submitted || !tt.HasText("已提交增加额度申请，等待管理员审批。") {
		t.Fatalf("quota increase request did not succeed: %+v", a.privateCloud.limitModal)
	}
	a.privateCloud.limitModal = nil
	settle(tt)

	// 4. Inline device rename on current device
	var currentHash, otherHash string
	for _, d := range a.privateCloud.own.devices {
		if d.Current {
			currentHash = d.Hash
		} else {
			otherHash = d.Hash
		}
	}
	if currentHash == "" || otherHash == "" {
		t.Fatalf("expected both current and other devices: %+v", a.privateCloud.own.devices)
	}
	a.privateCloud.renamingHash = currentHash
	a.privateCloud.renameDraft = "主卧台式机"
	settle(tt)
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	until("the rename", func() bool {
		for _, d := range a.privateCloud.own.devices {
			if d.Hash == currentHash {
				return d.Name == "主卧台式机"
			}
		}
		return false
	})
	settle(tt)
	if !tt.HasText("主卧台式机") {
		t.Fatalf("renamed device not displayed: %v", tt.Texts())
	}

	// 5. Inline two-step remove on non-current device ("移除" -> "确认移除")
	if err := tt.Click("移除"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.privateCloud.confirmRemoveHash != otherHash || !tt.HasText("确认移除") {
		t.Fatalf("expected inline confirm remove, hash=%q texts=%v", a.privateCloud.confirmRemoveHash, tt.Texts())
	}
	if err := tt.Click("确认移除"); err != nil {
		t.Fatal(err)
	}
	until("the removal", func() bool {
		return len(a.privateCloud.own.devices) == 1 && a.privateCloud.accountInfo.DeviceCount == 1
	})
	settle(tt)
	if len(a.privateCloud.own.devices) != 1 || a.privateCloud.accountInfo.DeviceCount != 1 {
		t.Fatalf("expected 1 device after removal, got %d", len(a.privateCloud.own.devices))
	}

	// 6. Back button returns to My Account
	if err := tt.Click("‹ 我的账号"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.privateCloud.myDevicesSubpage {
		t.Fatal("expected return to My Account page")
	}
}

func TestFirstJoinOptionalPasswordVsExistingMemberAntiTakeover(t *testing.T) {
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// 1. First-join member invite (6-digit code) -> opens firstJoinSetupDialog once
	inv, err := srv.InviteMember(cloud.MemberInviteOptions{Nickname: "妈妈", ApprovalMode: cloud.ApprovalSelf})
	if err != nil {
		t.Fatal(err)
	}
	dir1 := t.TempDir()
	a1 := newTestApp()
	a1.settings = defaultSettings()
	a1.settings.path = filepath.Join(dir1, "settings.json")
	replies1 := make(chan func(), 8)
	a1.privateCloud.postOverride = func(fn func()) { replies1 <- fn }
	a1.privateCloud.pairName = "客厅电脑"
	a1.useCloudInvitation(dir1, srv.Base+"#"+inv.Code)
	takeCloudReply(t, replies1)()

	if a1.privateCloud.firstJoinPrompt == nil || !a1.privateCloud.firstJoinPrompt.open || a1.privateCloud.firstJoinPrompt.nickname != "妈妈" {
		t.Fatalf("expected firstJoinPrompt open on first member join, got %+v", a1.privateCloud.firstJoinPrompt)
	}

	tt1 := ui.NewTester(a1.view, 1000, 720)
	tt1.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt1)
	if !tt1.HasText("设置登录账号") || !tt1.HasText("暂时跳过") || !tt1.HasText("设置并继续") {
		t.Fatalf("first join modal not rendered: %v", tt1.Texts())
	}

	// Clicking "暂时跳过" clears it and NEVER re-prompts
	if err := tt1.Click("暂时跳过"); err != nil {
		t.Fatal(err)
	}
	settle(tt1)
	if a1.privateCloud.firstJoinPrompt != nil || tt1.HasText("设置并继续") {
		t.Fatal("firstJoinPrompt was not cleared after skipping")
	}

	// 2. Existing member pairs a second device -> anti-takeover: NEVER opens firstJoinPrompt!
	devInv, err := a1.privateCloud.device.InviteDevice(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	dir2 := t.TempDir()
	a2 := newTestApp()
	a2.settings = defaultSettings()
	a2.settings.path = filepath.Join(dir2, "settings.json")
	replies2 := make(chan func(), 8)
	a2.privateCloud.postOverride = func(fn func()) { replies2 <- fn }
	a2.privateCloud.pairName = "书房笔记本"
	a2.useCloudInvitation(dir2, devInv.Link)
	takeCloudReply(t, replies2)()

	if a2.privateCloud.device.Token == "" {
		t.Fatalf("existing member second device pairing failed: %s", a2.privateCloud.lastError)
	}
	if a2.privateCloud.firstJoinPrompt != nil {
		t.Fatalf("anti-takeover violated: existing member pairing opened firstJoinPrompt: %+v", a2.privateCloud.firstJoinPrompt)
	}
}

func TestAccountPasswordMin8ResetLinkLoginLimitAndPendingApprovalPoll(t *testing.T) {
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// 1. 8-char password validation in submitAccount (7 rejected, 8 accepted)
	dir := t.TempDir()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(dir, "settings.json")
	replies := make(chan func(), 16)
	a.privateCloud.postOverride = func(fn func()) { replies <- fn }

	inv, err := srv.InviteMember(cloud.MemberInviteOptions{Nickname: "爸爸"})
	if err != nil {
		t.Fatal(err)
	}
	a.privateCloud.pairBase = srv.Base
	a.privateCloud.pairName = "书房电脑"
	a.privateCloud.account = accountForm{mode: accountRegistration, user: "baba", password: "1234567", repeat: "1234567", invitation: inv.Link}
	a.submitAccount(dir)
	if !strings.Contains(a.privateCloud.lastError, "8 个字符") {
		t.Fatalf("expected 8-char error for 7-char password, got %q", a.privateCloud.lastError)
	}

	a.privateCloud.account = accountForm{mode: accountRegistration, user: "baba", password: "baba1234", repeat: "baba1234", invitation: inv.Link}
	a.submitAccount(dir)
	takeCloudReply(t, replies)()
	if a.privateCloud.device.Token == "" {
		t.Fatalf("8-char registration failed: %s", a.privateCloud.lastError)
	}
	dev1 := a.privateCloud.device
	info, err := dev1.AccountInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// 2. #reset-<token> link detection & password reset dialog
	resetInfo, err := srv.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	wantBase, wantToken, ok := cloud.ResetBase(resetInfo.Link)
	if !ok {
		t.Fatalf("invalid reset link from server: %q", resetInfo.Link)
	}
	aReset := newTestApp()
	aReset.settings = defaultSettings()
	resetReplies := make(chan func(), 8)
	aReset.privateCloud.postOverride = func(fn func()) { resetReplies <- fn }
	aReset.useCloudInvitation(t.TempDir(), resetInfo.Link)
	if aReset.privateCloud.resetModal == nil || aReset.privateCloud.resetModal.base != wantBase || aReset.privateCloud.resetModal.resetCode != wantToken {
		t.Fatalf("reset link not detected by useCloudInvitation: %+v", aReset.privateCloud.resetModal)
	}
	// Also test detectInvitePaste
	aReset.privateCloud.resetModal = nil
	aReset.privateCloud.pairBase = resetInfo.Link
	aReset.detectInvitePaste(t.TempDir())
	if aReset.privateCloud.resetModal == nil || aReset.privateCloud.resetModal.resetCode != wantToken {
		t.Fatalf("reset link not detected by detectInvitePaste: %+v", aReset.privateCloud.resetModal)
	}
	aReset.privateCloud.resetModal.username = "baba"
	aReset.privateCloud.resetModal.newPassword = "newpass88"
	aReset.privateCloud.resetModal.repeat = "newpass88"
	aReset.submitPasswordReset()
	takeCloudReply(t, resetReplies)()
	if aReset.privateCloud.resetModal != nil {
		t.Fatalf("password reset failed: %+v", aReset.privateCloud.resetModal)
	}

	// 3. PendingApprovalError on LoginDetailed -> automatic polling -> auto acceptDevice when approved!
	oldPoll := approvalPollInterval
	approvalPollInterval = 20 * time.Millisecond
	defer func() { approvalPollInterval = oldPoll }()

	dir2 := t.TempDir()
	a2 := newTestApp()
	a2.settings = defaultSettings()
	a2.settings.path = filepath.Join(dir2, "settings.json")
	replies2 := make(chan func(), 16)
	a2.privateCloud.postOverride = func(fn func()) { replies2 <- fn }
	a2.privateCloud.pairBase = srv.Base
	a2.privateCloud.pairName = "随身平板"
	a2.privateCloud.account = accountForm{mode: accountLogin, user: "baba", password: "newpass88"}
	a2.submitAccount(dir2)
	takeCloudReply(t, replies2)()
	if a2.privateCloud.pendingApproval == nil || a2.privateCloud.pendingApproval.mode != cloud.ApprovalDevice {
		t.Fatalf("expected pendingApproval modal in device mode, got %+v err=%q", a2.privateCloud.pendingApproval, a2.privateCloud.lastError)
	}

	// Approve on dev1 while a2 polls
	pendingList, err := dev1.PendingDeviceApprovals(t.Context())
	if err != nil || len(pendingList) != 1 {
		t.Fatalf("expected 1 pending device approval on dev1, got %+v err=%v", pendingList, err)
	}
	if err := dev1.ResolveDeviceApproval(t.Context(), pendingList[0].ID, true); err != nil {
		t.Fatal(err)
	}

	// Drain poll timer -> poll result -> cloudJob acceptDevice reply
	deadline := time.After(5 * time.Second)
	for a2.privateCloud.device.Token == "" {
		select {
		case fn := <-replies2:
			fn()
		case <-deadline:
			t.Fatalf("timed out waiting for approval poll to auto-connect: pending=%+v err=%q", a2.privateCloud.pendingApproval, a2.privateCloud.lastError)
		}
	}
	if a2.privateCloud.pendingApproval != nil || !a2.privateCloud.pendingBind {
		t.Fatalf("expected pendingApproval closed and device in pendingBind preview: pending=%+v bind=%v", a2.privateCloud.pendingApproval, a2.privateCloud.pendingBind)
	}

	// 4. DeviceLimitError on 3rd device LoginDetailed -> limitModal -> RequestQuotaWithLogin!
	dir3 := t.TempDir()
	a3 := newTestApp()
	a3.settings = defaultSettings()
	a3.settings.path = filepath.Join(dir3, "settings.json")
	replies3 := make(chan func(), 16)
	a3.privateCloud.postOverride = func(fn func()) { replies3 <- fn }
	a3.privateCloud.pairBase = srv.Base
	a3.privateCloud.pairName = "第三台电脑"
	a3.privateCloud.account = accountForm{mode: accountLogin, user: "baba", password: "newpass88"}
	a3.submitAccount(dir3)
	takeCloudReply(t, replies3)()
	if a3.privateCloud.limitModal == nil || a3.privateCloud.limitModal.current != 2 || a3.privateCloud.limitModal.limit != 2 || a3.privateCloud.limitModal.loggedIn {
		t.Fatalf("expected unauthenticated device limit modal (2/2), got %+v err=%q", a3.privateCloud.limitModal, a3.privateCloud.lastError)
	}
	a3.privateCloud.limitModal.reason = "公司电脑也要同步"
	a3.submitQuotaIncreaseRequest()
	takeCloudReply(t, replies3)()
	if !a3.privateCloud.limitModal.submitted {
		t.Fatalf("expected RequestQuotaWithLogin to succeed, got %+v", a3.privateCloud.limitModal)
	}
}

// Regression: closing any of the 6 account modals or cloudInvitationDialog while
// exit animations are active (ReduceMotion: false, both motionFull and motionLite)
// must never dereference a nil modal pointer, must wipe secrets immediately, and
// must clear the modal pointer once the exit animation finishes.
func TestMyAccountModalsAnimatedExitNoPanic(t *testing.T) {
	skipSlowVisualInShort(t)
	for _, tc := range []struct {
		name   string
		motion string
	}{
		{"motionFull", ""},
		{"motionLite", "lite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.Motion = tc.motion
			a.settingsView.open = true
			a.settingsView.tab = settingsMyAccount
			a.privateCloud.device = cloud.Device{Base: "http://127.0.0.1:19888", Token: "tok-anim", Library: "lib-anim"}
			a.privateCloud.accountInfo = &cloud.AccountInfo{UserID: "u1", Nickname: "小明", Username: "ming", HasPassword: true, DeviceLimit: 2, DeviceCount: 2}

			tt := ui.NewTester(a.view, 1180, 780)
			tt.SetPreferences(ui.Preferences{ReduceMotion: false})
			stepFrames := func(n int) {
				for range n {
					tt.Frame()
					tt.Advance(20 * time.Millisecond)
				}
			}

			// 1. firstJoinSetupDialog
			a.privateCloud.firstJoinPrompt = &firstJoinPrompt{open: true, nickname: "小明", username: "ming", password: "secret88", repeat: "secret88"}
			stepFrames(12)
			if !a.privateCloud.firstJoinPrompt.drawn {
				t.Fatal("firstJoinPrompt did not draw")
			}
			a.privateCloud.closeFirstJoinPrompt()
			if a.privateCloud.firstJoinPrompt == nil || a.privateCloud.firstJoinPrompt.password != "" || a.privateCloud.firstJoinPrompt.repeat != "" {
				t.Fatalf("firstJoinPrompt should stay alive for exit animation with secrets wiped: %+v", a.privateCloud.firstJoinPrompt)
			}
			stepFrames(30)
			if a.privateCloud.firstJoinPrompt != nil {
				t.Fatalf("firstJoinPrompt not cleared after exit animation: %+v", a.privateCloud.firstJoinPrompt)
			}

			// 2. accountPasswordDialog
			a.openPasswordModal(passwordModeChange)
			a.privateCloud.passwordModal.currentPassword = "oldpass88"
			a.privateCloud.passwordModal.newPassword = "newpass88"
			a.privateCloud.passwordModal.repeat = "newpass88"
			stepFrames(12)
			a.privateCloud.closePasswordModal()
			if a.privateCloud.passwordModal == nil || a.privateCloud.passwordModal.currentPassword != "" || a.privateCloud.passwordModal.newPassword != "" {
				t.Fatalf("passwordModal should wipe secrets immediately: %+v", a.privateCloud.passwordModal)
			}
			stepFrames(30)
			if a.privateCloud.passwordModal != nil {
				t.Fatalf("passwordModal not cleared after exit: %+v", a.privateCloud.passwordModal)
			}

			// 3. passwordResetDialog
			a.openPasswordReset("http://127.0.0.1:19888", "reset-code", "ming")
			a.privateCloud.resetModal.newPassword = "newpass88"
			a.privateCloud.resetModal.repeat = "newpass88"
			stepFrames(12)
			a.privateCloud.closeResetModal()
			if a.privateCloud.resetModal == nil || a.privateCloud.resetModal.newPassword != "" || a.privateCloud.resetModal.resetCode != "" {
				t.Fatalf("resetModal should wipe secrets immediately: %+v", a.privateCloud.resetModal)
			}
			stepFrames(30)
			if a.privateCloud.resetModal != nil {
				t.Fatalf("resetModal not cleared after exit: %+v", a.privateCloud.resetModal)
			}

			// 4. deviceLimitDialog
			a.openDeviceLimitModal(2, 2, "小明", false, "http://127.0.0.1:19888", "ming", "secret88")
			stepFrames(12)
			a.privateCloud.closeLimitModal()
			if a.privateCloud.limitModal == nil || a.privateCloud.limitModal.password != "" {
				t.Fatalf("limitModal should wipe password immediately: %+v", a.privateCloud.limitModal)
			}
			stepFrames(30)
			if a.privateCloud.limitModal != nil {
				t.Fatalf("limitModal not cleared after exit: %+v", a.privateCloud.limitModal)
			}

			// 5. pendingApprovalDialog
			a.privateCloud.pendingApproval = &pendingApprovalModal{
				open: true, base: "http://127.0.0.1:19888", mode: cloud.ApprovalDevice,
				pollToken: "ptok", status: cloud.ApprovalStatusPending, message: "等待确认",
			}
			stepFrames(12)
			a.privateCloud.closePendingApproval()
			if a.privateCloud.pendingApproval == nil || a.privateCloud.pendingApproval.pollToken != "" {
				t.Fatalf("pendingApproval should wipe pollToken immediately: %+v", a.privateCloud.pendingApproval)
			}
			stepFrames(30)
			if a.privateCloud.pendingApproval != nil {
				t.Fatalf("pendingApproval not cleared after exit: %+v", a.privateCloud.pendingApproval)
			}

			// 6. deviceApproveDialog (including len(requests) == 0 during exit animation!)
			a.openDeviceApproveModal([]cloud.ApprovalRequest{{ID: "ar-1", DeviceName: "客厅电脑", Platform: "windows", CurrentDevices: 1, DeviceLimit: 2}})
			stepFrames(12)
			a.privateCloud.approveModal.requests = nil
			a.privateCloud.closeApproveModal()
			stepFrames(30)
			if a.privateCloud.approveModal != nil {
				t.Fatalf("approveModal not cleared after exit: %+v", a.privateCloud.approveModal)
			}

			// 7. cloudInvitationDialog
			a.privateCloud.own.pairing = cloud.Pairing{Code: "123456", Link: "https://cloud.example#123456", Expires: time.Now().Add(5 * time.Minute).Unix()}
			stepFrames(12)
			if err := tt.Click("完成"); err != nil {
				t.Fatalf("click 完成 on cloudInvitationDialog: %v", err)
			}
			stepFrames(30)
			if a.privateCloud.own.pairing.Link != "" {
				t.Fatalf("cloudInvitationDialog pairing not cleared after exit: %+v", a.privateCloud.own.pairing)
			}

			// 8. Defense-in-depth: resetDisconnected mid-animation must never panic.
			a.openPasswordModal(passwordModeSetup)
			stepFrames(6)
			a.privateCloud.resetDisconnected(1)
			stepFrames(25)
		})
	}
}

// Regression: busy modal close interception, quota cap raised to 1000 (no 20/20 deadlock),
// password reset allowing empty username + switching to settingsHome, setup password
// preserving nickname, claimed-without-token stopping polling, and Esc in inline edit.
func TestMyAccountStateMachineFixes(t *testing.T) {
	// 1. Quota cap raised to 1000 (20/20 is not deadlocked).
	a := newTestApp()
	a.settings = defaultSettings()
	a.openDeviceLimitModal(20, 20, "小明", true, "http://127.0.0.1:19888", "ming", "")
	if a.privateCloud.limitModal.requestedLimit != 21 {
		t.Fatalf("expected requestedLimit 21 for 20/20 quota, got %d", a.privateCloud.limitModal.requestedLimit)
	}
	a.openDeviceLimitModal(1000, 1000, "小明", true, "http://127.0.0.1:19888", "ming", "")
	if a.privateCloud.limitModal.requestedLimit != maxDeviceQuotaRequest {
		t.Fatalf("expected requestedLimit capped at %d, got %d", maxDeviceQuotaRequest, a.privateCloud.limitModal.requestedLimit)
	}

	// 2. Busy modal intercepts Esc close.
	a.settingsView.open = true
	a.settingsView.tab = settingsMyAccount
	a.privateCloud.device = cloud.Device{Base: "http://127.0.0.1:19888", Token: "tok", Library: "lib"}
	a.openPasswordModal(passwordModeChange)
	a.privateCloud.passwordModal.busy = true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.privateCloud.passwordModal == nil || !a.privateCloud.passwordModal.open {
		t.Fatalf("Esc closed passwordModal while busy: %+v", a.privateCloud.passwordModal)
	}
	a.privateCloud.passwordModal.busy = false
	a.privateCloud.closePasswordModal()
	settle(tt)

	// 3. Esc in inline nickname edit cancels edit WITHOUT closing Settings.
	a.privateCloud.accountInfo = &cloud.AccountInfo{UserID: "u1", Nickname: "小明", HasPassword: true}
	a.privateCloud.editingNickname = true
	a.privateCloud.nicknameDraft = "临时修改"
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !a.settingsView.open {
		t.Fatal("Esc in inline nickname edit unexpectedly closed Settings dialog")
	}
	if a.privateCloud.editingNickname {
		t.Fatal("Esc did not cancel inline nickname edit")
	}

	// 4. pollPendingApprovalOnce stops polling on ApprovalStatusClaimed with empty token.
	claimedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(cloud.ApprovalPollResult{Status: cloud.ApprovalStatusClaimed})
	}))
	defer claimedSrv.Close()
	aClaim := newTestApp()
	aClaim.settings = defaultSettings()
	replies := make(chan func(), 4)
	aClaim.privateCloud.postOverride = func(fn func()) { replies <- fn }
	aClaim.privateCloud.pendingApproval = &pendingApprovalModal{
		open: true, base: claimedSrv.URL, pollToken: "ptok-1",
		status: cloud.ApprovalStatusPending, seq: 1,
	}
	aClaim.pollPendingApprovalOnce(1)
	takeCloudReply(t, replies)()
	if aClaim.privateCloud.pendingApproval.status != cloud.ApprovalStatusClaimed {
		t.Fatalf("expected terminal claimed status, got %+v", aClaim.privateCloud.pendingApproval)
	}
	if aClaim.privateCloud.pendingApproval.timer != nil {
		t.Fatal("polling timer must stop on claimed without token")
	}

	// 5. Real server: passwordModeSetup preserves server nickname & password reset allows empty username and switches to settingsHome.
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	inv, err := srv.InviteMember(cloud.MemberInviteOptions{Nickname: "真名成员"})
	if err != nil {
		t.Fatal(err)
	}
	pr, err := cloud.PairDetailed(t.Context(), srv.Base+"#"+inv.Code, "主力电脑", "windows")
	if err != nil {
		t.Fatal(err)
	}
	aSetup := newTestApp()
	aSetup.settings = defaultSettings()
	aSetup.privateCloud.device = pr.Device
	aSetup.privateCloud.accountInfo = nil // fallback effectiveAccountInfo would say "家庭成员"
	setupReplies := make(chan func(), 8)
	aSetup.privateCloud.postOverride = func(fn func()) { setupReplies <- fn }
	aSetup.openPasswordModal(passwordModeSetup)
	aSetup.privateCloud.passwordModal.username = "realuser"
	aSetup.privateCloud.passwordModal.newPassword = "validpass88"
	aSetup.privateCloud.passwordModal.repeat = "validpass88"
	aSetup.submitAccountPassword()
	takeCloudReply(t, setupReplies)()
	info, err := pr.Device.AccountInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.Nickname != "真名成员" {
		t.Fatalf("passwordModeSetup overwrote member nickname: got %q, want 真名成员", info.Nickname)
	}

	resetInfo, err := srv.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	aReset := newTestApp()
	aReset.settings = defaultSettings()
	aReset.settingsView.tab = settingsMyAccount
	resetReplies := make(chan func(), 4)
	aReset.privateCloud.postOverride = func(fn func()) { resetReplies <- fn }
	aReset.openPasswordReset(srv.Base, resetInfo.Code, "") // empty username!
	aReset.privateCloud.resetModal.newPassword = "resetpass99"
	aReset.privateCloud.resetModal.repeat = "resetpass99"
	aReset.submitPasswordReset()
	takeCloudReply(t, resetReplies)()
	if aReset.privateCloud.resetModal != nil {
		t.Fatalf("reset with empty username failed: %+v", aReset.privateCloud.resetModal)
	}
	if aReset.settingsView.tab != settingsHome {
		t.Fatalf("expected tab switched to settingsHome after password reset, got %v", aReset.settingsView.tab)
	}
}
