package app

import (
	"path/filepath"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestCloudSettingsQuickStart(t *testing.T) {
	srv, _ := round2Cloud(t)
	registration, err := srv.InviteRegistration()
	repairCheck(t, err)
	invite, err := srv.Invite()
	repairCheck(t, err)
	dir := t.TempDir()
	h := newAutoSyncHarness(t, dir, loadSettingsFrom(filepath.Join(dir, "settings.json")), cloud.Device{}, false)
	var tt *ui.Tester
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	h.read(func(a *app) bool {
		s := &a.privateCloud
		s.mode = 0
		a.settingsView.open = true
		a.settingsView.tab = settingsHome
		tt = ui.NewTester(a.view, 880, 800)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settle(tt)
		saveFixFrame(t, tt, "cloud-start.png")
		if !tt.HasText("粘贴邀请链接") || tt.HasText("使用配对码") || tt.HasText("立即备份") {
			t.Fatal("unexpected quick start controls")
		}
		click("账号登录")
		if s.account.mode != accountLogin || !tt.HasText("登录并预览") {
			t.Fatal("missing login form")
		}
		click("配对码")
		if !tt.HasText("六位配对码") || s.busy {
			t.Fatal("switching forms must not connect")
		}
		a.useCloudInvitation(dir, registration.Link)
		settle(tt)
		if s.busy || s.account.invitation != registration.Link || !tt.HasText("创建账号并预览") {
			t.Fatal("registration must wait for credentials")
		}
		click("返回")
		if s.account.invitation != "" {
			t.Fatal("registration link retained")
		}
		a.useCloudInvitation(dir, "not an invitation")
		if s.busy || s.lastError == "" {
			t.Fatal("invalid paste needs guidance")
		}
		a.useCloudInvitation(dir, invite)
		return true
	})
	h.wait("device preview", func(a *app) bool { return !a.privateCloud.busy })
	h.read(func(a *app) bool {
		settle(tt)
		saveFixFrame(t, tt, "cloud-preview.png")
		s := &a.privateCloud
		if !s.pendingBind || s.canUpload() || s.lastError != "" || !tt.HasText("备份并同步") || tt.HasText("恢复并同步历史") {
			t.Fatal("expected a read-only preview with optional controls closed")
		}
		click("备份并同步")
		return true
	})
	h.wait("first sync", func(a *app) bool { return !a.privateCloud.pendingBind && !a.privateCloud.busy })
	h.read(func(a *app) bool {
		settle(tt)
		saveFixFrame(t, tt, "cloud-ready.png")
		if !a.settings.CloudAutoSync || !tt.HasText("已同步") || !tt.HasText("立即同步") || tt.HasText("断开本机连接") {
			t.Fatal("missing sync status or unexpected management controls")
		}
		click("连接详情")
		if !tt.HasText("断开本机连接") {
			t.Fatal("missing connection details")
		}
		click("连接详情")
		a.settingsView.query = "同步播放历史"
		settle(tt)
		if !tt.HasText("同步播放历史") || a.privateCloud.extrasOpen {
			t.Fatal("search did not reveal collapsed option")
		}
		a.settingsView.query = ""
		a.privateCloud.lastError = "无法连接私人云"
		settle(tt)
		click("重试")
		if !a.privateCloud.syncing {
			t.Fatal("retry did not start sync")
		}
		return true
	})
	h.wait("retry", func(a *app) bool { return !a.privateCloud.syncing && a.privateCloud.lastError == "" })
}

func TestCloudSyncGuidance(t *testing.T) {
	a := newTestApp()
	s := &a.privateCloud
	a.settings = defaultSettings()
	a.settings.setAutoSyncChoice(false)
	check := func(title, action string) {
		t.Helper()
		got, hint, button := a.cloudSyncStatus()
		if got != title || hint == "" || button != action {
			t.Fatalf("unexpected status %q %q %q", got, hint, button)
		}
	}
	check("自动同步已关闭", "立即同步")
	s.pendingOps = 3
	check("有 3 项更改待同步", "立即同步")
	a.library.scope = scopeNeither
	check("收藏和歌单已暂停", "选择内容")
	s.lastError = "无法连接私人云"
	check("同步遇到问题", "重试")
	s.syncing = true
	check("正在同步", "同步中")
}
