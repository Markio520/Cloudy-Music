package app

import (
	"path/filepath"
	"runtime"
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
		if !tt.HasText("连接方式") || !tt.HasText("配对码") || !tt.HasText("账号登录") || !tt.HasText("连接并预览") || tt.HasText("立即备份") {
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
		click("邀请链接")
		s.account.invitation = invite
		click("连接并预览")
		return true
	})
	h.wait("device preview", func(a *app) bool { return !a.privateCloud.busy })
	h.read(func(a *app) bool {
		settle(tt)
		saveFixFrame(t, tt, "cloud-preview.png")
		s := &a.privateCloud
		if !tt.HasText(s.device.Base) || !s.pendingBind || s.canUpload() || s.lastError != "" || !tt.HasText("备份并同步") || tt.HasText("恢复并同步历史") {
			t.Fatal("expected a read-only preview with optional controls closed")
		}
		click("备份并同步")
		return true
	})
	h.wait("first sync", func(a *app) bool { return !a.privateCloud.pendingBind && !a.privateCloud.busy })
	h.read(func(a *app) bool {
		settle(tt)
		saveFixFrame(t, tt, "cloud-ready.png")
		for _, text := range []string{"本机服务", "添加手机或其他电脑", "我的设备", "邀请新设备", "退出登录", "暂停或切歌后", "合并本机和云端的收藏", "播放设置即时生效"} {
			if tt.HasText(text) {
				t.Fatalf("unexpected local-only setting or help text %q", text)
			}
		}
		if !a.settings.CloudAutoSync || !tt.HasText("已同步") || !tt.HasText("立即同步") || tt.HasText("断开本机连接") {
			t.Fatal("missing sync status or unexpected management controls")
		}
		tt.Wheel(600, 500, 0, 1350)
		settle(tt)
		if _, ok := tt.Find("自动同步开关"); ok {
			t.Fatal("duplicate auto-sync switch on cloud page")
		}
		click("设置分类：我的账号")
		a.settingsView.query = "自动同步"
		settle(tt)
		for _, want := range []string{"off", "on"} {
			click("自动同步开关")
			saved := loadSettingsFrom(a.settings.path)
			if a.settings.autoSyncChoice() != want || saved.autoSyncChoice() != want || tt.HasText("应用更改") {
				t.Fatalf("auto-sync %s should apply and persist immediately", want)
			}
		}
		a.settingsView.tab, a.settingsView.query = settingsHome, "已授权设备"
		settle(tt)
		info := a.effectiveAccountInfo()
		click(formatDeviceQuota(info.DeviceCount, info.DeviceLimit) + " ›")
		tt.Move(30, 40)
		settle(tt)
		saveFixFrame(t, tt, "devices-open.png")
		if a.settingsView.searching() || a.settingsView.tab != settingsMyAccount || !a.privateCloud.myDevicesSubpage || !tt.HasText("已授权设备") || !tt.HasText("刷新") || tt.HasText("撤销这台设备的授权，保留本机音乐库。") {
			t.Fatal("unexpected device management page")
		}
		click("‹ 我的账号")
		click("设置分类：私人云与同步")
		click("连接详情")
		if !tt.HasText("仅断开本机，保留名额") || !tt.HasText("退出并释放本机名额") {
			t.Fatal("missing connection details")
		}
		click("连接详情")
		a.settingsView.query = "同步播放历史"
		settle(tt)
		if !tt.HasText("同步播放历史") || a.privateCloud.extrasOpen {
			t.Fatal("search did not reveal collapsed option")
		}
		a.settingsView.query = ""
		settle(tt)
		tt.Wheel(600, 500, 0, -1350)
		settle(tt)
		settle(tt)
		a.privateCloud.lastError = "无法连接私人云"
		settle(tt)
		saveFixFrame(t, tt, "cloud-retry.png")
		click("重试")
		if !a.privateCloud.syncing {
			t.Fatalf("retry did not start sync: busy=%t err=%s", a.privateCloud.busy, a.privateCloud.lastError)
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

func TestCloudDistinctionAndServerSection(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.privateCloud.dataDirOverride = t.TempDir()
	a.settingsView.open = true
	a.settingsView.tab = settingsHome
	tt := ui.NewTester(a.view, 920, 820)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)

	if tt.HasText("接入已有音乐服务器…") {
		t.Fatalf("private cloud connection group should stay focused without music server jump button: %v", tt.Texts())
	}
	if runtime.GOOS == "windows" {
		if !tt.HasText("自建与部署服务端") || tt.HasText("打开 Cloudy Server") || tt.HasText("服务端管理") {
			t.Fatalf("server deployment section should be collapsed by default: %v", tt.Texts())
		}
		// Searching reveals collapsed server deployment items.
		a.settingsView.query = "导出独立服务端"
		settle(tt)
		if !tt.HasText("部署到其他电脑") || !tt.HasText("导出独立服务端") {
			t.Fatalf("search did not reveal collapsed server deployment row: %v", tt.Texts())
		}
		a.settingsView.query = ""
		settle(tt)
	}
}
