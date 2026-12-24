package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// r4CloudApp is connected to a private cloud, whose replies wait in the
// channel returned.
func r4CloudApp(t *testing.T) (*app, chan func()) {
	a := auditListApp(5, pageHome)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Motion = "off"
	a.settings.CloudAutoSync = true
	replies := make(chan func(), 64)
	s := &a.privateCloud
	s.device = cloud.Device{Base: "http://127.0.0.1:1", Token: cloud.ID(), Library: cloud.ID()}
	s.accountInfo = &cloud.AccountInfo{UserID: "u", Nickname: "小明", Username: "xm", HasPassword: true, DeviceCount: 2, DeviceLimit: 3}
	s.dataDirOverride = t.TempDir()
	s.postOverride = func(f func()) { replies <- f }
	return a, replies
}

// r4Said reports whether a toast not drawn yet says text.
func r4Said(a *app, text string) bool {
	for _, x := range a.toasts {
		if strings.Contains(x.Title, text) {
			return true
		}
	}
	return false
}

// R4-DUI-03: after a failed sync neither the sidebar nor 我的账号 says all
// is synced.
func TestAccountTellsSyncTrouble(t *testing.T) {
	a, _ := r4CloudApp(t)
	tt := ui.NewTester(a.view, 1180, 780)
	settle(tt)
	if !tt.HasText("已同步 · 2/3 台") {
		t.Fatalf("texts %v", tt.Texts())
	}
	a.privateCloud.lastError = "无法连接私人云"
	settle(tt)
	if !tt.HasText("同步未完成 · 2/3 台") {
		t.Errorf("sidebar: %v", tt.Texts())
	}
	a.settingsView.open, a.settingsView.tab = true, settingsMyAccount
	settle(tt)
	all := strings.Join(tt.Texts(), "|")
	if strings.Contains(all, "已同步") || !strings.Contains(all, "同步未完成|") {
		t.Errorf("my account: %s", all)
	}
	a.privateCloud.lastError = ""
	a.settings.setAutoSyncChoice(false)
	settle(tt)
	if strings.Contains(strings.Join(tt.Texts(), "|"), "已同步 ·") {
		t.Error("the sidebar says synced with auto sync off")
	}
}

// R4-DUI-04: a sync in the background takes no letters from a name being
// typed, and saving during it says why it waits.
func TestNicknameTypedDuringSync(t *testing.T) {
	a, _ := r4CloudApp(t)
	a.settingsView.open, a.settingsView.tab = true, settingsMyAccount
	tt := ui.NewTester(a.view, 1000, 760)
	settle(tt)
	auditClick(t, tt, "修改")
	settle(tt)
	s := &a.privateCloud
	s.nicknameDraft = ""
	tt.Frame()
	for _, step := range []struct {
		sync bool
		text string
	}{{false, "甲"}, {true, "乙"}, {false, "丙"}} {
		s.busy, s.syncing = step.sync, step.sync
		tt.Frame()
		tt.Type(step.text)
		tt.Frame()
	}
	if s.nicknameDraft != "甲乙丙" {
		t.Errorf("typed 甲乙丙, got %q", s.nicknameDraft)
	}
	s.busy, s.syncing = true, true
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("正在同步，请稍后再保存") || !s.editingNickname {
		t.Errorf("saving during a sync: %v, editing %v", tt.Texts(), s.editingNickname)
	}
}

// R4-DUI-07: Enter in a field of the connection forms does what the form's
// button does.
func TestCloudFormEnterSubmits(t *testing.T) {
	a := auditListApp(3, pageHome)
	a.settings.Motion = "off"
	s := &a.privateCloud
	s.dataDirOverride = t.TempDir()
	s.postOverride = func(func()) {}
	s.mode = 1
	s.pairBase = "http://127.0.0.1:1"
	s.account = accountForm{mode: accountRegistration, user: "baba", password: "baba1234"}
	a.settingsView.open, a.settingsView.tab = true, settingsHome
	tt := ui.NewTester(a.view, 1000, 760)
	settle(tt)
	r, ok := tt.Find("确认密码")
	if !ok {
		t.Fatalf("no form: %v", tt.Texts())
	}
	tt.ClickAt(r.X+500, r.Y+r.H/2)
	tt.Frame()
	tt.Type("other123")
	tt.Frame()
	if s.account.repeat != "other123" {
		t.Fatalf("typed into the wrong field: %+v", s.account)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !strings.Contains(s.lastError, "两次输入的密码不一致") {
		t.Errorf("Enter did not submit: %q", s.lastError)
	}
}

// R4-DUI-08: a press outside a password dialog, or Esc, keeps what was
// typed; its own buttons still give it up.
func TestPasswordDialogsKeepDrafts(t *testing.T) {
	leave := map[string]func(*ui.Tester){
		"press": func(tt *ui.Tester) { tt.ClickAt(5, 400) },
		"Esc":   func(tt *ui.Tester) { tt.Key(0, ui.KeyEscape) },
	}
	for name, leave := range leave {
		a, _ := r4CloudApp(t)
		s := &a.privateCloud
		tt := ui.NewTester(a.view, 1000, 760)
		settle(tt)
		for _, d := range []struct {
			what, quit string
			open       func()
			fill       func()
			up         func() bool
		}{
			{"change", "取消", func() { a.openPasswordModal(passwordModeChange) }, func() { s.passwordModal.currentPassword = "old" },
				func() bool { return s.passwordModal != nil && s.passwordModal.open }},
			{"reset", "取消", func() { a.openPasswordReset("https://m.example.com", "", "xm") }, func() { s.resetModal.resetCode = "code" },
				func() bool { return s.resetModal != nil && s.resetModal.open }},
			{"first", "暂时跳过", func() { s.firstJoinPrompt = &firstJoinPrompt{open: true} }, func() { s.firstJoinPrompt.password = "new" },
				func() bool { return s.firstJoinPrompt != nil && s.firstJoinPrompt.open }},
		} {
			d.open()
			settle(tt)
			leave(tt)
			settle(tt)
			if d.up() {
				t.Errorf("%s, %s: the empty dialog stayed", d.what, name)
			}
			d.open()
			settle(tt)
			d.fill()
			settle(tt)
			leave(tt)
			settle(tt)
			if !d.up() {
				t.Errorf("%s, %s: what was typed was lost", d.what, name)
				continue
			}
			auditClick(t, tt, d.quit)
			settle(tt)
			if d.up() {
				t.Errorf("%s, %s: %s did not close it", d.what, name, d.quit)
			}
		}
	}
}

// R4-DUI-09: 刷新 with the server away says so, and the list says it could
// not be read.
func TestDevicesRefreshTellsFailure(t *testing.T) {
	a, replies := r4CloudApp(t)
	a.settingsView.open, a.settingsView.tab = true, settingsMyAccount
	a.route = route{page: pageDownloads} // no 刷新 of its own
	a.privateCloud.myDevicesSubpage = true
	tt := ui.NewTester(a.view, 1000, 760)
	settle(tt)
	auditClick(t, tt, "刷新")
	select {
	case f := <-replies:
		f()
	case <-time.After(10 * time.Second):
		t.Fatal("no reply in time")
	}
	said := r4Said(a, "刷新失败")
	settle(tt)
	if !said || !strings.Contains(strings.Join(tt.Texts(), "|"), "加载失败") {
		t.Errorf("said %v, texts %v", said, tt.Texts())
	}
}

// R4-DUI-15: a password too long is not called too short.
func TestLongPasswordMessage(t *testing.T) {
	pw := strings.Repeat("a", 300)
	if msg := validateNewPassword(pw, pw, "新密码"); !strings.Contains(msg, "过长") {
		t.Errorf("said %q", msg)
	}
	if msg := validateNewPassword("short", "short", "新密码"); !strings.Contains(msg, "至少") {
		t.Errorf("said %q", msg)
	}
}

// R4-DUI-16: syncing again by itself while the server is away says so once.
func TestSilentRetriesSayOnce(t *testing.T) {
	dir := t.TempDir()
	st := defaultSettings()
	st.path = filepath.Join(dir, "settings.json")
	st.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, dir, st, cloud.Device{Base: "http://127.0.0.1:1", Token: cloud.ID(), Library: cloud.ID()}, false)
	for try, want := range []bool{true, false} {
		h.wait("idle", func(a *app) bool { return !a.privateCloud.busy })
		var failures int
		h.read(func(a *app) bool {
			a.toasts = nil
			failures = a.privateCloud.autoSyncFailures
			if try == 0 {
				a.privateCloud.autoSyncFailures, failures = 0, 0
			}
			a.startAutoSync(dir, false)
			return true
		})
		h.wait("failure", func(a *app) bool { return !a.privateCloud.busy && a.privateCloud.autoSyncFailures > failures })
		h.read(func(a *app) bool {
			if got := r4Said(a, "同步失败"); got != want {
				t.Errorf("try %d: said %v, want %v (%s)", try, got, want, a.privateCloud.lastError)
			}
			return true
		})
	}
}
