package app

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"rsc.io/qr"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestAccountClientRegistrationAndLogout(t *testing.T) {
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	grant, err := srv.InviteRegistration()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pass := cloud.ID()
	for _, mode := range []int{accountRegistration, accountLogin} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.path = filepath.Join(dir, "settings.json")
		a.settings.setAutoSyncChoice(false)
		replies := make(chan func(), 4)
		s := &a.privateCloud
		s.postOverride = func(fn func()) { replies <- fn }
		s.mode = 1
		s.pairName = "隔离客户端"
		s.pairBase = srv.Base
		s.account = accountForm{mode: mode, user: "体验用户", password: pass, repeat: pass, invitation: grant.Link}
		a.submitAccount(dir)
		if !s.busy || s.account.password != "" || s.account.repeat != "" {
			t.Fatal("password retained")
		}
		takeCloudReply(t, replies)()
		d := s.device
		if s.busy || d.Token == "" || s.identity.UserName != "体验用户" || s.identity.DeviceName != "隔离客户端" || s.canUpload() || !s.pendingBind {
			t.Fatalf("invalid preview: %s", s.lastError)
		}
		if s.account.invitation != "" || a.settings.CloudAutoSync {
			t.Fatal("registration state or manual sync choice was overwritten")
		}
		a.logoutAccount(dir)
		takeCloudReply(t, replies)()
		if s.device.Token != "" || s.busy || a.settings.CloudAutoSync {
			t.Fatal("logout state")
		}
		if _, ok, err := loadProtectedDevice(dir); err != nil || ok {
			t.Fatal("credential retained", err)
		}
		if _, err := d.MyDevices(t.Context()); !errors.Is(err, cloud.ErrUnauthorized) {
			t.Fatal("remote grant still active", err)
		}
	}
}

func TestAccountSettingsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES")
	}
	for _, mode := range []int{accountLogin, accountRegistration} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.open = true
		a.settingsView.tab = settingsHome
		a.privateCloud.mode = 1
		a.privateCloud.pairBase = "https://music.example.com"
		a.privateCloud.account = accountForm{mode: mode, invitation: "invalid", user: "示例用户"}
		tt := ui.NewTester(a.view, 940, 880)
		tt.SetDark(mode == accountLogin)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settle(tt)
		name := map[int]string{accountLogin: "account-login", accountRegistration: "account-register"}[mode]
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestCloudInvitationDialog(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open = true
	a.settingsView.tab = settingsMyAccount
	s := &a.privateCloud
	s.accountInfo = &cloud.AccountInfo{UserID: "fixture"}
	s.device = cloud.Device{Token: "fixture", Library: "fixture", Base: "https://music.example.com"}
	s.own.pairing = cloud.Pairing{Link: s.device.Base + "#demo", Code: "482916", Expires: time.Now().Unix() + 300}
	s.own.qr, _ = qr.Encode(s.own.pairing.Link, qr.M)
	tt := ui.NewTester(a.view, 1000, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if !tt.HasText("复制邀请链接") || !tt.HasText("482916") || !tt.HasText(s.device.Base) {
		t.Fatal(tt.Texts())
	}
	saveFixFrame(t, tt, "v5-invite.png")
	s.own.pairing.Expires = time.Now().Unix() - 1
	settle(tt)
	if tt.HasText("复制邀请链接") || tt.HasText("482916") {
		t.Fatal("expired invitation still visible")
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.own.pairing.Link != "" || s.own.qr != nil {
		t.Fatal("invitation retained after dismissal")
	}
}

func TestCloudLoginForgotPasswordOpensResetDialog(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open = true
	a.settingsView.tab = settingsHome
	a.privateCloud.mode = 1
	a.privateCloud.pairBase = "https://music.example.com"
	a.privateCloud.account = accountForm{mode: accountLogin, user: "xiaoming"}
	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if !tt.HasText("忘记密码？使用重置码") {
		t.Fatalf("missing forgot password action on login form: %v", tt.Texts())
	}
	if err := tt.Click("忘记密码？使用重置码"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.privateCloud.resetModal == nil || a.privateCloud.resetModal.base != "https://music.example.com" || a.privateCloud.resetModal.username != "xiaoming" {
		t.Fatalf("reset modal not pre-filled from login form: %+v", a.privateCloud.resetModal)
	}
}
