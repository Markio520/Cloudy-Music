//go:build !android

package privatecloud

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAccountRegistrationAndDevices(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetServerDefaults(ServerDefaults{DefaultDeviceLimit: 0, DefaultApprovalMode: ApprovalSelf, DefaultAllowSelfRemove: true, DefaultAllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	pw := ID()
	ctx := t.Context()
	p, ok, err := LocalInviteRegistration(dir)
	if !ok || err != nil || p.Code != "" || p.Expires < time.Now().Unix()+295 {
		t.Fatal("missing invitation", err)
	}
	if _, err = Pair(ctx, p.Link); err == nil {
		t.Fatal("registration code paired as existing user")
	}
	if _, err = Register(ctx, p.Link, "管理员", pw, ""); !errors.Is(err, ErrNameTaken) {
		t.Fatal("replaced admin", err)
	}
	d, err := Register(ctx, p.Link, "新用户", pw, "电脑甲")
	if err != nil || d.Library == s.Library {
		t.Fatal("register", err)
	}
	id, err := d.Identity(ctx)
	if err != nil || id.UserName != "新用户" || id.DeviceName != "电脑甲" || id.UserID == "admin" {
		t.Fatal("identity", err)
	}
	if _, err = Register(ctx, p.Link, "重复", pw, ""); !errors.Is(err, ErrAccountDenied) {
		t.Fatal("replayed", err)
	}
	if _, err = Login(ctx, s.Base, "新用户", ID(), ""); !errors.Is(err, ErrAccountDenied) {
		t.Fatal("wrong password", err)
	}
	other, err := Login(ctx, s.Base, "新用户", pw, "电脑乙")
	if err != nil || other.Library != d.Library || other.Token == d.Token {
		t.Fatal("login", err)
	}
	if _, err = Login(ctx, s.Base, "管理员", pw, ""); !errors.Is(err, ErrAccountDenied) {
		t.Fatal("admin login via ordinary grant", err)
	}
	invite, err := other.InviteDevice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Register(ctx, invite.Link, "不允许", pw, ""); err == nil {
		t.Fatal("device link used to create account")
	}
	third, err := Pair(ctx, s.Base+"#"+invite.Code)
	if err != nil || third.Library != d.Library {
		t.Fatal("self invite", err)
	}
	list, err := d.MyDevices(ctx)
	if err != nil || len(list) != 3 || !list[0].Current || list[1].Name != "电脑乙" {
		t.Fatal("device list", err)
	}
	adminInvite, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	admin, err := Pair(ctx, adminInvite)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.RemoveDevice(ctx, digest(admin.Token)); err == nil {
		t.Fatal("removed administrator device")
	}
	if _, err = admin.Exchange(ctx, Batch{}); err != nil {
		t.Fatal(err)
	}
	pending, err := other.InviteDevice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.RemoveDevice(ctx, digest(other.Token)); err != nil {
		t.Fatal(err)
	}
	if _, err = Pair(ctx, pending.Link); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revocation retained pending grant", err)
	}
	if _, err = other.MyDevices(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revoked list", err)
	}
	if err = third.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = third.Exchange(ctx, Batch{}); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("logout did not revoke", err)
	}
	if err = s.SetUserDisabled(id.UserID, true); err != nil {
		t.Fatal(err)
	}
	if _, err = Login(ctx, s.Base, "新用户", pw, ""); !errors.Is(err, ErrAccountDenied) {
		t.Fatal("disabled login", err)
	}
	if _, err = d.InviteDevice(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("disabled invitation", err)
	}
}

func TestAccountLimitsAndRedeemRace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	ctx := t.Context()
	grant, err := s.InviteRegistration()
	if err != nil {
		t.Fatal(err)
	}
	pw := ID()
	var count atomic.Int32
	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			if _, e := Register(ctx, grant.Link, "User", pw, ""); e == nil {
				count.Add(1)
			} else if !errors.Is(e, ErrAccountBusy) && !errors.Is(e, ErrAccountDenied) {
				t.Error(e)
			}
		})
	}
	group.Wait()
	if count.Load() != 1 {
		t.Fatalf("%d account grants", count.Load())
	}
	for range 5 {
		if _, err = Login(ctx, s.Base, "user", ID(), ""); !errors.Is(err, ErrAccountDenied) {
			t.Fatal(err)
		}
	}
	exp, _ := s.InviteRegistration()
	_, token, _ := strings.Cut(exp.Link, "#register-")
	s.accounts.pending[digest(token)] = time.Now().Unix() - 1
	if _, err = Register(ctx, exp.Link, "Expired", pw, ""); !errors.Is(err, ErrAccountDenied) {
		t.Fatal(err)
	}
	s.Close()
	s, err = Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Login(ctx, s.Base, "USER", pw, ""); !errors.Is(err, ErrAccountBusy) {
		t.Fatal("limit lost", err)
	}
	if _, err = s.db.Exec("UPDATE login_limits SET expires=0"); err != nil {
		t.Fatal(err)
	}
	// Under default "device" approval mode, a verified second login returns ErrApprovalPending rather than ErrAccountBusy.
	if _, err = Login(ctx, s.Base, "USER", pw, ""); err != nil && !errors.Is(err, ErrApprovalPending) {
		t.Fatal("limit did not expire", err)
	}
}

func TestAccountBoundary(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, base := range []string{"http://example.invalid", "https://a:b@example.com", "https://example.com/path", "https://example.com?q"} {
		if _, err = RegistrationBase(base + "#register-" + ID()); err == nil {
			t.Fatal("bad address accepted")
		}
	}
	for _, path := range []string{"login", "register", "my-devices"} {
		req := httptest.NewRequest("POST", "/v1/"+path, strings.NewReader("{}"))
		req.Host = "cloud.test"
		req.Header.Set("Content-Type", "application/json")
		if path != "login" {
			req.Header.Set("Authorization", "Bearer "+ID())
		}
		req.Header.Set("Origin", "https://third.invalid")
		out := httptest.NewRecorder()
		tunnelGateway("cloud.test", s).ServeHTTP(out, req)
		if out.Code != http.StatusForbidden {
			t.Fatalf("%s %d", path, out.Code)
		}
	}
}
