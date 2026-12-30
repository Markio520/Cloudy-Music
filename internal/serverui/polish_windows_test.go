package serverui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestPaletteSemanticTokensAndHierarchy(t *testing.T) {
	light := paletteFor(false)
	dark := paletteFor(true)
	if !(light.faint.A < light.muted.A) {
		t.Fatalf("light faint alpha %v must be less than muted alpha %v", light.faint.A, light.muted.A)
	}
	if !(dark.faint.A < dark.muted.A) {
		t.Fatalf("dark faint alpha %v must be less than muted alpha %v", dark.faint.A, dark.muted.A)
	}
	if light.warn == dark.warn || light.ok == dark.ok {
		t.Fatalf("warn/ok tokens must differ between light and dark palettes")
	}
	if light.warn != ui.Hex("#985800") || light.ok != ui.Hex("#19794a") {
		t.Fatalf("unexpected light semantic colors: warn=%v ok=%v", light.warn, light.ok)
	}
	if dark.warn != ui.Hex("#f5a623") || dark.ok != ui.Hex("#34c77b") {
		t.Fatalf("unexpected dark semantic colors: warn=%v ok=%v", dark.warn, dark.ok)
	}
	if light.surface != ui.Hex("#ffffff") || dark.surface != ui.Hex("#2c2c32") {
		t.Fatalf("unexpected toast surface colors: light=%v dark=%v", light.surface, dark.surface)
	}
	if light.disabledBg.A == 0 || light.disabledFg.A == 0 || dark.disabledBg.A == 0 || dark.disabledFg.A == 0 {
		t.Fatalf("disabled tokens must be configured")
	}
}

func TestSpaceQuotaDecimalAndNavigation(t *testing.T) {
	cases := []struct {
		in    string
		bytes int64
		fmt   string
	}{
		{"0", 0, "0"},
		{"3", 3_000_000, "3"},
		{"1.5", 1_500_000, "1.5"},
		{"0.123456", 123_456, "0.123456"},
		{"200.25", 200_250_000, "200.25"},
	}
	for _, tc := range cases {
		got, ok := parseQuotaMB(tc.in)
		if !ok || got != tc.bytes {
			t.Fatalf("parseQuotaMB(%q) = (%d, %v), want (%d, true)", tc.in, got, ok, tc.bytes)
		}
		if s := formatQuotaMB(got); s != tc.fmt {
			t.Fatalf("formatQuotaMB(%d) = %q, want %q", got, s, tc.fmt)
		}
	}
	for _, bad := range []string{"", "-1", "1.", "1.1234567", "abc", ".5"} {
		if _, ok := parseQuotaMB(bad); ok {
			t.Fatalf("parseQuotaMB(%q) unexpectedly succeeded", bad)
		}
	}

	u := cloud.User{ID: "u1", Name: "raw_name", Nickname: "小明", DeviceCount: 1, DeviceLimit: 2}
	w := &window{
		settings: settings{Port: "19763"},
		state:    state{online: true, users: []cloud.User{u}},
		page:     pagePeople,
		selected: u.ID,
		space:    u,
		usage:    cloud.SpaceUsage{Used: 500_000, Limit: 1_500_000},
		limit:    formatQuotaMB(1_500_000),
	}
	tt := ui.NewTester(w.view, 880, 620)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if !tt.HasText("个人空间 · 小明") {
		t.Fatalf("spaceView title should use userDisplayName, got %v", tt.Texts())
	}
	// Clicking 备份个人空间 must NOT enter red confirmation step ("确认备份个人空间").
	if !tt.HasText("备份个人空间") || tt.HasText("确认备份个人空间") {
		t.Fatalf("unexpected backupSpace button state: %v", tt.Texts())
	}
	// Escape in spaceView returns to member details without losing w.selected.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.space.ID != "" || w.selected != u.ID {
		t.Fatalf("first escape in spaceView should return to member details: space=%q selected=%q", w.space.ID, w.selected)
	}
	// Second Escape leaves member details back to member list, where the
	// list and the detail take turns.
	tt.SetSize(700, 620)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.selected != "" {
		t.Fatalf("second escape should return to member list: selected=%q", w.selected)
	}
}

func TestMemberPolicyIsolationPickDisabledAndExpiredReset(t *testing.T) {
	u := cloud.User{
		ID:              "u-1",
		Name:            "alice",
		Nickname:        "爱丽丝",
		Username:        "alice",
		HasPassword:     true,
		DeviceCount:     1,
		DeviceLimit:     2,
		ApprovalMode:    cloud.ApprovalDevice,
		AllowSelfRemove: true,
		AllowPassword:   true,
	}
	w := &window{
		settings: settings{Port: "19763"}, // local mode (Base == "")
		state:    state{online: true, users: []cloud.User{u}},
		page:     pagePeople,
		selected: u.ID,
		passwordReset: &cloud.PasswordReset{
			UserID:  u.ID,
			Code:    "RST-000001",
			Expires: time.Now().Add(-time.Minute).Unix(),
		},
	}
	tt := ui.NewTester(w.view, 880, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	// Expired passwordReset must be cleared automatically.
	if w.passwordReset != nil || tt.HasText("RST-000001") {
		t.Fatalf("expired passwordReset was not cleared")
	}
	// Local mode member detail must explain local-only state without rendering 查看连接方式.
	if tt.HasText("查看连接方式") {
		t.Fatalf("local mode member detail must never show 查看连接方式")
	}
	if !tt.HasText("当前仅启用本机访问") {
		t.Fatalf("missing local-mode guidance in member detail: %v", tt.Texts())
	}

	// Stepping limit draft to 3 must NOT change the header subtitle (which reads saved u.DeviceLimit = 2).
	if err := tt.Click("增加设备上限"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.policyLimit != 3 {
		t.Fatalf("policyLimit = %d, want 3", w.policyLimit)
	}
	if !tt.HasText("0 / 2") {
		t.Fatalf("header subtitle should show saved u.DeviceLimit=2, got %v", tt.Texts())
	}

	// Verify userSavedPolicy isolates single-field commits from unapplied policyLimit draft.
	pol := userSavedPolicy(u)
	pol.AllowPassword = false
	if pol.DeviceLimit != 2 {
		t.Fatalf("single-field policy piggybacked unapplied draft: got DeviceLimit=%d, want 2", pol.DeviceLimit)
	}

	// k.pick must ignore clicks when w.busy is true.
	w.busy = true
	beforeMode := w.policyMode
	tt.Frame()
	_ = tt.Click("管理员审批")
	tt.Frame()
	if w.policyMode != beforeMode {
		t.Fatalf("disabled k.pick mutated policyMode from %d to %d while busy", beforeMode, w.policyMode)
	}
}

func TestStepperMax1000AndUnlimitedDisablesButtons(t *testing.T) {
	w := &window{
		settings: settings{Port: "19763"},
		state: state{
			online:     true,
			defaultsOK: true,
			defaults: cloud.ServerDefaults{
				DefaultDeviceLimit:     20,
				DefaultApprovalMode:    cloud.ApprovalDevice,
				DefaultAllowSelfRemove: true,
				DefaultAllowPassword:   true,
			},
		},
		page: pageSettings, settingsTab: 1,
	}
	tt := ui.NewTester(w.view, 880, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if err := tt.Click("增加设备上限"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.defaultsDraftLimit != 21 {
		t.Fatalf("stepper max should allow >20 (up to 1000), got %d", w.defaultsDraftLimit)
	}

	// Enable unlimited -> +/- buttons must be disabled and not mutate limit or unlimited.
	if err := tt.Click("不限设备数量"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.defaultsDraftUnlimited {
		t.Fatal("expected unlimited toggle to enable")
	}
	_ = tt.Click("增加设备上限")
	_ = tt.Click("减少设备上限")
	tt.Frame()
	if !w.defaultsDraftUnlimited || w.defaultsDraftLimit != 21 {
		t.Fatalf("unlimited stepper buttons should stay disabled: unlim=%v limit=%d", w.defaultsDraftUnlimited, w.defaultsDraftLimit)
	}
}

func TestNoticeSeqRefreshesIdenticalNoticeAndDoesNotBlockBottomAction(t *testing.T) {
	w := &window{
		dir:        `D:\合成样本\服务器`,
		settings:   settings{Port: "19763"},
		appearance: appearance{Motion: 1},
	}
	tt := ui.NewTester(w.view, 510, 450)
	tt.SetFocused(true)
	tt.Advance(time.Second)

	// Show notice, let it expire, then trigger the exact same message via setNotice.
	w.setNotice("已复制本机同步地址")
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("已复制本机同步地址") {
		t.Fatal("first toast not shown")
	}
	tt.Advance(5 * time.Second)
	tt.Advance(time.Second)
	if tt.HasText("已复制本机同步地址") {
		t.Fatal("first toast did not time out")
	}
	w.setNotice("已复制本机同步地址")
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("已复制本机同步地址") {
		t.Fatal("identical notice via setNotice did not re-show toast")
	}

	// Scroll to bottom at 510x450 while toast is visible; bottom 启动服务 button must remain clear above toast.
	tt.Scroll(225, 280, 0, 800)
	tt.Advance(time.Second)
	btnRect, ok := tt.Find("启动服务")
	if !ok {
		t.Fatal("missing 启动服务 button")
	}
	toastClose, ok := tt.Find("关闭提示")
	if !ok {
		t.Fatal("missing toast close button")
	}
	if btnRect.Y+btnRect.H > toastClose.Y {
		t.Fatalf("bottom button (bottom=%.1f) overlapped by bottom toast (top=%.1f)", btnRect.Y+btnRect.H, toastClose.Y)
	}
}

func TestCompactNav2x4GridAndMidWidth(t *testing.T) {
	w := &window{
		settings: settings{Port: "19763"},
		state: state{
			online: true,
			approvals: []cloud.ApprovalRequest{
				{ID: "a1", Kind: cloud.ApprovalKindDeviceAuth, Nickname: "小明", DeviceName: "手机", Status: cloud.ApprovalStatusPending},
			},
		},
	}
	// Narrow 510x450: all 8 rail icons visible and clickable even with approval badge.
	tt := ui.NewTester(w.view, 510, 450)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for _, i := range navigationOrder {
		label := navItems[i].label
		if err := tt.Click(label); err != nil {
			t.Fatalf("narrow rail failed to click %q: %v", label, err)
		}
		tt.Frame()
		if w.activePage() != i {
			t.Fatalf("clicked %q: activePage = %d, want %d", label, w.activePage(), i)
		}
	}
	// Mid-width 640x520 folds the sidebar into an icon rail.
	if sidebarWidth(640) != 60 || sidebarWidth(880) != 60 || sidebarWidth(1040) != 224 || sidebarWidth(510) != 60 {
		t.Fatalf("unexpected sidebarWidth breakpoints")
	}
	tt.SetSize(640, 520)
	tt.Frame()
	if !tt.HasText("运行中") {
		t.Fatalf("mid-width render failed: %v", tt.Texts())
	}
}

func TestSetupStep2DirectoryPreflightReturnsToStep1(t *testing.T) {
	dir := t.TempDir()
	badFile := filepath.Join(dir, "not-a-dir.txt")
	if err := os.WriteFile(badFile, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	_, port := setupPort(t)
	w := &window{
		dir:      badFile,
		settings: settings{Port: port},
		confirm:  setupOptions,
		state:    state{firstRun: true},
	}
	tt := ui.NewTester(w.view, 680, 648)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if w.setupStep() != 2 {
		t.Fatalf("setupStep = %d, want 2", w.setupStep())
	}
	if err := tt.Click("检查并继续"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.setupStep() != 1 || !strings.Contains(w.setupErr, "无法写入") {
		t.Fatalf("step 2 unwritable dir should return to step 1: step=%d err=%q", w.setupStep(), w.setupErr)
	}
}

func TestEmptyMembersOnlineBackupConflictEscapeAndApprovalSubject(t *testing.T) {
	// 0 members empty state.
	w := &window{
		settings: settings{Port: "19763"},
		state:    state{online: true},
		page:     pagePeople,
	}
	tt := ui.NewTester(w.view, 880, 620)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if !tt.HasText("暂无成员记录") {
		t.Fatalf("0-member empty state missing: %v", tt.Texts())
	}

	// Online backup page with settings conflict renders read-only reminder, not reload view.
	w.page = pageBackup
	w.disk.version[0] = 1
	tt.Frame()
	if !tt.HasText("启动设置提醒") || tt.HasText("重新载入设置") {
		t.Fatalf("online backup conflict should be read-only reminder: %v", tt.Texts())
	}

	// Esc on overview closes QR invite.
	w.page = pageOverview
	w.code, _ = inviteBitmap("https://music.example.invalid#123456")
	w.invite = cloud.Pairing{Code: "123456", Link: "https://music.example.invalid#123456", Expires: time.Now().Add(5 * time.Minute).Unix()}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.code != nil {
		t.Fatal("escape did not close overview QR invitation")
	}

	// Esc on share page cancels packDraft.
	w.page = pageShare
	w.packDraft = &packDraft{name: "草稿"}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.packDraft != nil {
		t.Fatal("escape did not cancel packDraft")
	}

	// Approval subject formatting.
	devSub := approvalSubject(cloud.ApprovalRequest{Kind: cloud.ApprovalKindDeviceAuth, Nickname: "小明", DeviceName: "小米 15"})
	if devSub != "小明 的设备「小米 15」" {
		t.Fatalf("unexpected device approval subject: %q", devSub)
	}
	quotaSub := approvalSubject(cloud.ApprovalRequest{Kind: cloud.ApprovalKindQuotaIncrease, Nickname: "爸爸"})
	if quotaSub != "爸爸 的设备上限申请" {
		t.Fatalf("unexpected quota approval subject: %q", quotaSub)
	}
}

func TestCleanupReleaseTransientMemoryAndDiskCache(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	timerFired := false
	w := &window{
		diag:          diagnostics{cancel: cancel},
		inviteTimer:   time.AfterFunc(time.Hour, func() { timerFired = true }),
		logTail:       "some logs",
		logLoaded:     true,
		invite:        cloud.Pairing{Link: "https://example.invalid#abc"},
		passwordReset: &cloud.PasswordReset{Code: "RST-111111"},
	}
	w.releaseTransientMemory()
	if w.inviteTimer != nil || w.logTail != "" || w.logLoaded || w.invite.Link != "" || w.passwordReset != nil {
		t.Fatalf("releaseTransientMemory did not clear transient state")
	}
	w.cleanup()
	if !w.closed || ctx.Err() == nil || timerFired {
		t.Fatalf("cleanup did not mark closed or cancel diagnostics")
	}

	// measureDiskUsage 10s TTL cache & invalidation.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.sqlite"), make([]byte, 1000), 0600); err != nil {
		t.Fatal(err)
	}
	u1 := measureDiskUsage(dir)
	if u1.dataBytes != 1000 {
		t.Fatalf("u1.dataBytes = %d, want 1000", u1.dataBytes)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra.dat"), make([]byte, 500), 0600); err != nil {
		t.Fatal(err)
	}
	// Cached within TTL.
	u2 := measureDiskUsage(dir)
	if u2.dataBytes != 1000 {
		t.Fatalf("expected cached dataBytes=1000, got %d", u2.dataBytes)
	}
	invalidateDiskUsageCache(dir)
	u3 := measureDiskUsage(dir)
	if u3.dataBytes != 1500 {
		t.Fatalf("after invalidation dataBytes = %d, want 1500", u3.dataBytes)
	}
}

func TestLaunchEarlyExitWithoutLeak(t *testing.T) {
	dir := t.TempDir()
	cfg := settings{Port: "19763"}
	// Point to an executable outside dir that exits immediately.
	whereExe := filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe")
	if _, err := os.Stat(whereExe); err != nil {
		t.Skip("where.exe not found")
	}
	startTime := time.Now()
	var v settingsVersion
	err := v.launch(dir, whereExe, cfg, "valid-password-1234", nil, false)
	elapsed := time.Since(startTime)
	if err == nil {
		t.Fatal("expected early-exit launch to fail")
	}
	if elapsed > 5*time.Second {
		t.Fatalf("early-exit launch took too long (%v); process exit detection may have stalled", elapsed)
	}
}

func TestMemberPolicySingleFieldCommitAndRollback(t *testing.T) {
	dir := t.TempDir()
	srv, err := cloud.StartWithOptions(cloud.Options{
		Dir:                dir,
		Addr:               "127.0.0.1:0",
		EnableLocalControl: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)

	u, ok, err := cloud.LocalCreateUser(dir, "bob")
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	s, err := snapshot(dir, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	var bob cloud.User
	for _, cur := range s.users {
		if cur.ID == u.ID {
			bob = cur
			break
		}
	}
	w := &window{dir: dir, state: s}
	w.syncMemberPolicyDraft(bob)

	// Step policyLimit draft to 5 WITHOUT applying, then save single-field AllowPassword=false.
	w.policyLimit = 5
	pol := userSavedPolicy(bob)
	pol.AllowPassword = false
	apply, err := w.saveMemberPolicyTask(bob.ID, pol)()
	if err != nil {
		t.Fatalf("saveMemberPolicyTask failed: %v", err)
	}
	s2, err := snapshot(dir, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	w.updateState(s2)
	apply()
	for _, cur := range s2.users {
		if cur.ID == bob.ID {
			if cur.DeviceLimit != bob.DeviceLimit || cur.AllowPassword {
				t.Fatalf("single-field commit corrupted DeviceLimit or failed AllowPassword: got limit=%d allowPwd=%v", cur.DeviceLimit, cur.AllowPassword)
			}
		}
	}

	// Simulate failure (stopped server) -> saveMemberPolicyTask fails and syncMemberPolicyDraft rolls back draft.
	srv.Close()
	w.policyAllowPwd = true
	if _, err := w.saveMemberPolicyTask(bob.ID, userSavedPolicy(bob))(); err == nil {
		t.Fatal("expected saveMemberPolicyTask to fail on stopped server")
	}
	for _, cur := range w.users {
		if cur.ID == bob.ID {
			w.syncMemberPolicyDraft(cur)
		}
	}
	if w.policyAllowPwd {
		t.Fatal("draft AllowPassword was not rolled back after failure")
	}
}

func TestApplyBaseClearsRemoteDiagAndLeaveLogsClearsTail(t *testing.T) {
	w := &window{
		settings:    settings{Port: "19763"},
		page:        pageHelp,
		editingBase: true,
		baseDraft:   "https://music.example.org",
		diag:        diagnostics{remote: "旧诊断", remoteErr: true},
	}
	tt := ui.NewTester(w.view, 880, 620)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.Base != "https://music.example.org" || w.diag.remote != "" || w.diag.remoteErr {
		t.Fatalf("apply-base did not clear remote diag: base=%q remote=%q err=%v", w.Base, w.diag.remote, w.diag.remoteErr)
	}

	// Leaving pageLogs clears logTail/logLoaded.
	w.logTail = "sensitive-cached-tail"
	w.logLoaded = true
	w.selectPage(pageOverview)
	if w.logTail != "" || w.logLoaded || w.logLoading {
		t.Fatalf("leaving logs page did not clear logTail: tail=%q loaded=%v loading=%v", w.logTail, w.logLoaded, w.logLoading)
	}
}

func TestSelectDirectoryResetsDefaultsAndInviteInit(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "old")
	nextDir := filepath.Join(root, "next")
	if err := os.MkdirAll(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nextDir, 0700); err != nil {
		t.Fatal(err)
	}
	w := &window{
		dir:               oldDir,
		location:          filepath.Join(root, "location.json"),
		exe:               filepath.Join(t.TempDir(), "Cloudy Server.exe"),
		defaultsDraftInit: true,
		inviteInit:        true,
	}
	_, apply, err := w.selectDirectoryWithState(nextDir)
	if err != nil {
		t.Fatal(err)
	}
	apply()
	if w.defaultsDraftInit || w.inviteInit {
		t.Fatalf("directory switch did not reset draft init flags: defaults=%v invite=%v", w.defaultsDraftInit, w.inviteInit)
	}
}
