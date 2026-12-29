package serverui

import (
	"context"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestMemberListNoRegularMemberLabel(t *testing.T) {
	for _, dark := range []bool{false, true} {
		w := &window{
			settings: settings{Port: "19763", Base: "https://music.example.invalid"},
			state: state{
				online:     true,
				defaultsOK: true,
				defaults: cloud.ServerDefaults{
					DefaultDeviceLimit:     2,
					DefaultApprovalMode:    cloud.ApprovalDevice,
					DefaultAllowSelfRemove: true,
					DefaultAllowPassword:   true,
				},
				users: []cloud.User{
					{ID: "admin", Name: "管理员", Nickname: "Markio", Username: "markio", HasPassword: true, Admin: true, DeviceCount: 3, DeviceLimit: 0, ApprovalMode: cloud.ApprovalSelf, AllowSelfRemove: true, AllowPassword: true},
					{ID: "u-baba", Name: "baba", Nickname: "爸爸", Username: "baba", HasPassword: true, DeviceCount: 2, DeviceLimit: 2, ApprovalMode: cloud.ApprovalAdmin, AllowSelfRemove: true, AllowPassword: true},
					{ID: "u-mama", Name: "mama", Nickname: "妈妈", HasPassword: false, DeviceCount: 1, DeviceLimit: 2, ApprovalMode: cloud.ApprovalDevice, AllowSelfRemove: true, AllowPassword: true},
					{ID: "u-guest", Name: "guest", Nickname: "访客", Disabled: true, DeviceCount: 0, DeviceLimit: 2},
				},
			},
			page: pagePeople,
		}
		tt := ui.NewTester(w.view, 880, 620)
		tt.SetDark(dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()

		for _, want := range []string{
			"Markio", "管理员", "爸爸", "妈妈", "访客", "已停用", "离线", "邀请", "手动创建",
		} {
			if !tt.HasText(want) {
				t.Fatalf("dark=%v missing %q in %v", dark, want, tt.Texts())
			}
		}
		if err := tt.Click("手动创建"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("新用户名称") || !tt.HasText("创建") || tt.HasText("生成邀请") {
			t.Fatal(tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if err := tt.Click("邀请"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		for _, want := range []string{"邀请成员", "可设密码", "仅配对", "生成邀请", "成员昵称", "加入方式"} {
			if !tt.HasText(want) {
				t.Fatalf("dark=%v missing %q in %v", dark, want, tt.Texts())
			}
		}
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "普通成员") || txt == "新用户名称" || txt == "连接我自己的其他设备" {
				t.Fatalf("member list must never render 普通成员 label, found %q", txt)
			}
		}
		// Exercise invite stepper, unlimited toggle, and segmented pill.
		if err := tt.Click("增加设备上限"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if w.inviteLimit != 3 || w.inviteUnlimited {
			t.Fatalf("inviteLimit=%d unlimited=%v, want 3 false", w.inviteLimit, w.inviteUnlimited)
		}
		if err := tt.Click("不限设备数量"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !w.inviteUnlimited {
			t.Fatalf("expected inviteUnlimited=true")
		}
		if err := tt.Click("仅配对"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if w.inviteMode != 1 {
			t.Fatalf("inviteMode=%d, want 1", w.inviteMode)
		}
	}
}

func TestMemberDetailDowngradeProtectionAndPasswordReset(t *testing.T) {
	baba := cloud.User{
		ID:              "u-baba",
		Name:            "baba",
		Nickname:        "爸爸",
		Username:        "baba",
		HasPassword:     true,
		DeviceCount:     2,
		DeviceLimit:     2,
		ApprovalMode:    cloud.ApprovalAdmin,
		AllowSelfRemove: true,
		AllowPassword:   true,
	}
	w := &window{
		settings: settings{Port: "19763", Base: "https://music.example.invalid"},
		state: state{
			online: true,
			users:  []cloud.User{baba},
		},
		page:     pagePeople,
		selected: baba.ID,
		memberDevices: []cloud.AccountDevice{
			{Hash: "8f3c2a910000111122223333444455556666777788889999aaaabbbbccccdddd", Name: "客厅电脑", Platform: "Windows 11", Online: true},
			{Hash: "4b19e7020000111122223333444455556666777788889999aaaabbbbccccdddd", Name: "爸爸的手机", Platform: "Android", Online: false},
		},
		usage: cloud.SpaceUsage{Used: 3600000},
		passwordReset: &cloud.PasswordReset{
			UserID:   baba.ID,
			UserName: "爸爸",
			Code:     "RST-739204",
			Link:     "https://music.example.invalid#reset-abcdef1234567890abcdef1234567890",
			Expires:  time.Now().Add(15 * time.Minute).Unix(),
		},
	}
	tt := ui.NewTester(w.view, 880, 620)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	// The reset code waits in its own dialog over the member.
	for _, want := range []string{"密码重置码", "RST-739204", "复制重置码", "复制重置链接"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.passwordReset != nil {
		t.Fatal("reset dialog did not close")
	}
	for _, want := range []string{
		"爸爸", "1 台在线 · baba", "添加设备", "2 / 2",
		"权限", "设备数量上限", "台", "新设备审批", "管理员审批", "已授权设备", "自主管理",
		"允许自行移除旧设备", "允许密码登录",
		"客厅电脑", "Windows 11",
		"爸爸的手机", "Android · 离线",
		"存储", "不限", "已用 3.60 MB", "调整上限",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if tt.HasText("应用") {
		t.Fatal("应用 must only appear for a changed device limit")
	}
	if err := tt.Click("更多操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"重置密码", "备份个人空间", "停用成员"} {
		if !tt.HasText(want) {
			t.Fatalf("missing menu item %q in %v", want, tt.Texts())
		}
	}
	if err := tt.Click("停用成员"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.busy || w.confirm != "disable"+baba.ID || !tt.HasText("确认停用成员") {
		t.Fatal("disabling must ask first", w.confirm, tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "普通成员") {
			t.Fatalf("member detail must never render 普通成员 label, found %q", txt)
		}
	}

	// Lower device limit below authorized device count (2 -> 1) -> downgrade-protection warning must appear.
	if err := tt.Click("减少设备上限"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wantWarn := "当前已授权 2 台，高于上限 1 台。现有设备已保留，系统将阻止新增授权，可手动移除。"
	if w.policyLimit != 1 || !tt.HasText(wantWarn) {
		t.Fatalf("missing downgrade protection warning %q in %v", wantWarn, tt.Texts())
	}

	// Toggle unlimited -> warning disappears and approval footnote returns.
	if err := tt.Click("不限设备数量"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.policyUnlimited || tt.HasText(wantWarn) {
		t.Fatalf("downgrade warning should clear when unlimited is enabled")
	}
}

func TestApprovalsPageAndSidebarBadge(t *testing.T) {
	now := time.Now().Unix()
	w := &window{
		settings: settings{Port: "19763"},
		state: state{
			online: true,
			approvals: []cloud.ApprovalRequest{
				{
					ID:             "a1",
					Kind:           cloud.ApprovalKindDeviceAuth,
					Owner:          "u1",
					Nickname:       "小明",
					Status:         cloud.ApprovalStatusPending,
					DeviceName:     "小米 15",
					Platform:       "Android",
					CurrentDevices: 1,
					DeviceLimit:    2,
					CreatedAt:      now,
				},
				{
					ID:             "a2",
					Kind:           cloud.ApprovalKindQuotaIncrease,
					Owner:          "u2",
					Nickname:       "爸爸",
					Status:         cloud.ApprovalStatusPending,
					CurrentDevices: 2,
					DeviceLimit:    2,
					RequestedLimit: 3,
					Reason:         "新换了平板",
					CreatedAt:      now,
				},
			},
		},
		page: pageApprovals,
	}
	tt := ui.NewTester(w.view, 880, 620)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	for _, want := range []string{
		"审批请求", "小明", "添加设备「小米 15」",
		"爸爸", "设备上限 2 → 3 · 新换了平板", "允许", "拒绝",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}

	// Empty state
	w.approvals = nil
	tt.Frame()
	if !tt.HasText("暂无待处理审批请求") {
		t.Fatalf("missing empty approvals state in %v", tt.Texts())
	}
}

func TestSettingsGlobalDefaultsView(t *testing.T) {
	w := &window{
		settings: settings{Port: "19763"},
		state: state{
			online:     true,
			defaultsOK: true,
			defaults: cloud.ServerDefaults{
				PublicRegistration:     false,
				DefaultDeviceLimit:     2,
				DefaultApprovalMode:    cloud.ApprovalDevice,
				DefaultAllowSelfRemove: true,
				DefaultAllowPassword:   true,
			},
		},
		page: pageSettings,
	}
	tt := ui.NewTester(w.view, 880, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	for _, want := range []string{
		"新成员默认规则", "公开注册", "仅管理员邀请",
		"默认设备上限", "台", "默认新设备审批", "管理员审批", "已授权设备", "自主管理",
		"允许自行移除旧设备", "允许自行设置密码", "保存默认规则",
		"修改仅对后续新加入成员生效，已有成员保留各自设置。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}

	if err := tt.Click("增加设备上限"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("管理员审批"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	draft := w.currentDefaultsDraft()
	if draft.DefaultDeviceLimit != 3 || draft.DefaultApprovalMode != cloud.ApprovalAdmin || draft.PublicRegistration {
		t.Fatalf("unexpected defaults draft: %+v", draft)
	}
}

func TestFamilyAuthLocalControlRoundTrip(t *testing.T) {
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

	s, err := snapshot(dir, "synthetic")
	if err != nil || !s.online || !s.defaultsOK || s.defaults.DefaultDeviceLimit != 2 {
		t.Fatalf("snapshot failed: err=%v online=%v defaultsOK=%v defaults=%+v", err, s.online, s.defaultsOK, s.defaults)
	}

	w := &window{dir: dir, state: s, settings: settings{Base: srv.Base}}

	// 1. Update global defaults via saveDefaultsTask.
	nextDef := cloud.ServerDefaults{
		DefaultDeviceLimit:     3,
		DefaultApprovalMode:    cloud.ApprovalAdmin,
		DefaultAllowSelfRemove: false,
		DefaultAllowPassword:   true,
	}
	apply, err := w.saveDefaultsTask(nextDef)()
	if err != nil {
		t.Fatalf("saveDefaultsTask: %v", err)
	}
	apply()
	gotDef, ok, err := cloud.LocalServerDefaults(dir)
	if !ok || err != nil || gotDef != nextDef {
		t.Fatalf("LocalServerDefaults = %+v (ok=%v err=%v), want %+v", gotDef, ok, err, nextDef)
	}

	// 2. Invite new member with custom device limit & nickname via inviteMemberTask.
	limit := 1
	allowPwd := true
	apply, err = w.inviteMemberTask(cloud.MemberInviteOptions{
		Nickname:      "小明",
		DeviceLimit:   &limit,
		AllowPassword: &allowPwd,
	})()
	if err != nil {
		t.Fatalf("inviteMemberTask: %v", err)
	}
	apply()
	if w.code == nil || len(w.invite.Code) != 6 || !strings.Contains(w.invite.Link, "#register-") {
		t.Fatalf("unexpected member invite: code=%q link=%q bitmap=%v", w.invite.Code, w.invite.Link, w.code != nil)
	}

	// 3. Redeem the member invite over loopback to create member + first device.
	ctx := context.Background()
	dev, err := cloud.PairNamed(ctx, srv.Base+"#"+w.invite.Code, "书房电脑")
	if err != nil {
		t.Fatalf("PairNamed member invite: %v", err)
	}

	s, err = snapshot(dir, "synthetic")
	if err != nil || len(s.users) != 2 {
		t.Fatalf("snapshot after join: err=%v users=%+v", err, s.users)
	}
	w.updateState(s)
	var member cloud.User
	for _, u := range w.users {
		if !u.Admin {
			member = u
		}
	}
	if member.ID == "" || userDisplayName(member) != "小明" || member.DeviceLimit != 1 {
		t.Fatalf("unexpected joined member: %+v", member)
	}

	// 4. Load member device details via loadMember.
	apply, err = w.loadMember(member)()
	if err != nil {
		t.Fatalf("loadMember: %v", err)
	}
	apply()
	if len(w.memberDevices) != 1 || w.memberDevices[0].Name != "书房电脑" {
		t.Fatalf("unexpected memberDevices: %+v", w.memberDevices)
	}

	// 5. Update member policy via saveMemberPolicyTask.
	newPol := cloud.UserPolicy{
		DeviceLimit:     2,
		ApprovalMode:    cloud.ApprovalDevice,
		AllowSelfRemove: true,
		AllowPassword:   true,
	}
	apply, err = w.saveMemberPolicyTask(member.ID, newPol)()
	if err != nil {
		t.Fatalf("saveMemberPolicyTask: %v", err)
	}
	s, err = snapshot(dir, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	w.updateState(s)
	apply()
	if w.policyLimit != 2 || w.policyMode != 1 || !w.policySelfRem || !w.policyAllowPwd {
		t.Fatalf("member policy draft not synced: limit=%d mode=%d selfRem=%v allowPwd=%v", w.policyLimit, w.policyMode, w.policySelfRem, w.policyAllowPwd)
	}

	// 6. Issue one-time password reset via issuePasswordResetTask.
	apply, err = w.issuePasswordResetTask(member.ID)()
	if err != nil {
		t.Fatalf("issuePasswordResetTask: %v", err)
	}
	apply()
	if w.passwordReset == nil || !strings.HasPrefix(w.passwordReset.Code, "RST-") || !strings.Contains(w.passwordReset.Link, "#reset-") {
		t.Fatalf("unexpected passwordReset: %+v", w.passwordReset)
	}

	// 7. Submit a quota increase approval request and approve it via resolveApprovalTask.
	req, err := dev.RequestQuotaIncrease(ctx, 4, "新增平板设备")
	if err != nil {
		t.Fatalf("RequestQuotaIncrease: %v", err)
	}
	s, err = snapshot(dir, "synthetic")
	if err != nil || len(s.approvals) != 1 || s.approvals[0].ID != req.ID {
		t.Fatalf("snapshot approvals = %+v (err=%v)", s.approvals, err)
	}
	apply, err = w.resolveApprovalTask(req.ID, true)()
	if err != nil {
		t.Fatalf("resolveApprovalTask: %v", err)
	}
	apply()

	s, err = snapshot(dir, "synthetic")
	if err != nil || len(s.approvals) != 0 {
		t.Fatalf("pending approvals after resolve = %+v (err=%v)", s.approvals, err)
	}
	for _, u := range s.users {
		if u.ID == member.ID && u.DeviceLimit != 4 {
			t.Fatalf("member DeviceLimit = %d, want 4 after approval", u.DeviceLimit)
		}
	}
}
