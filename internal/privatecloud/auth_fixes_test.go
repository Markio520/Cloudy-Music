//go:build !android

package privatecloud

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func startPlain(t *testing.T, opts Options) *Server {
	t.Helper()
	if opts.Dir == "" {
		opts.Dir = t.TempDir()
	}
	opts.Addr = "127.0.0.1:0"
	s, err := StartWithOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func pairAdmin(t *testing.T, s *Server) Device {
	t.Helper()
	inv, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	d, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func addMember(t *testing.T, s *Server, name string, o MemberInviteOptions) (Device, AccountInfo) {
	t.Helper()
	inv, err := s.InviteMember(o)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Register(t.Context(), inv.Link, name, "right-pass", "电脑")
	if err != nil {
		t.Fatal(err)
	}
	info, err := d.AccountInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return d, info
}

func create(name string) Change { return Change{ID: ID(), Kind: "create", List: ID(), Name: name} }

// push sends changes from a cursor and returns the new one.
func push(t *testing.T, d Device, after int64, changes ...Change) int64 {
	t.Helper()
	out, err := d.Exchange(t.Context(), Batch{After: after, Changes: changes})
	if err != nil {
		t.Fatalf("exchange after %d: %v", after, err)
	}
	return out.After
}

func rawPost(t *testing.T, s *Server, path, token, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "POST", s.Base+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// AUTH-01.
func TestMemberInviteAdmitsExactlyOne(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	for round := range 5 {
		inv, err := s.InviteMember(MemberInviteOptions{Nickname: fmt.Sprintf("成员%d", round)})
		if err != nil {
			t.Fatal(err)
		}
		before, _ := s.Users()
		var ok atomic.Int32
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if _, err := Pair(t.Context(), inv.Link); err == nil {
					ok.Add(1)
				}
			})
		}
		wg.Wait()
		after, _ := s.Users()
		if ok.Load() != 1 || len(after) != len(before)+1 {
			t.Fatalf("round %d: %d joined, %d new users", round, ok.Load(), len(after)-len(before))
		}
	}
	// Only one holder at a time; a failed attempt gives the invitation back.
	inv, _ := s.InviteMember(MemberInviteOptions{Nickname: "再来"})
	_, token, _ := strings.Cut(inv.Link, "#")
	hash := digest(strings.TrimPrefix(token, "member-"))
	giveBack, ok := s.claimMemberInvite(hash)
	if !ok {
		for h := range s.accounts.pending {
			hash = h
		}
		if giveBack, ok = s.claimMemberInvite(hash); !ok {
			t.Fatal("claim")
		}
	}
	if _, again := s.claimMemberInvite(hash); again {
		t.Fatal("claimed twice")
	}
	if _, err := Pair(t.Context(), inv.Link); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("used while claimed", err)
	}
	giveBack()
	if _, err := Pair(t.Context(), s.Base+"#"+inv.Code); err != nil {
		t.Fatal("short code after a failed attempt", err)
	}
}

// AUTH-02.
func TestBusyLoginIsNotALockout(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	addMember(t, s, "busy", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	slot := s.accounts.loginSem
	slot.slot <- struct{}{}
	time.AfterFunc(1500*time.Millisecond, slot.release)
	if _, err := Login(t.Context(), s.Base, "busy", "right-pass", ""); err != nil {
		t.Fatalf("a short wait must succeed: %v", err)
	}
	slot.slot <- struct{}{}
	slot.waiting.Store(accountSlotQueue)
	_, err := Login(t.Context(), s.Base, "busy", "right-pass", "")
	if !errors.Is(err, ErrServerBusy) || !errors.Is(err, ErrAccountBusy) || err.Error() == ErrAccountBusy.Error() {
		t.Fatalf("full queue: %v", err)
	}
	slot.waiting.Store(0)
	slot.release()
}

// AUTH-03.
func TestStrangersCannotLockOutMembers(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	_, info := addMember(t, s, "victim", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	soon := time.Now().Unix() + 300
	if _, err := s.db.Exec("INSERT INTO login_limits VALUES('all',?,500)", soon); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := Login(t.Context(), s.Base, "victim", "wrong-pass", ""); !errors.Is(err, ErrAccountDenied) || time.Since(start) < accountFloodDelay {
		t.Fatal("wrong passwords must fail slowly", err, time.Since(start))
	}
	if _, err := Login(t.Context(), s.Base, "victim", "right-pass", ""); err != nil {
		t.Fatalf("right password during a flood: %v", err)
	}
	// The limit per name still holds, even for the right password.
	here := loginAttempt{folded: digest("victim"), key: "127.0.0.1"}
	if _, err := s.db.Exec("INSERT INTO login_limits VALUES(?,?,5) ON CONFLICT(bucket) DO UPDATE SET failures=5", here.pair(), soon); err != nil {
		t.Fatal(err)
	}
	if _, err := Login(t.Context(), s.Base, "victim", "right-pass", ""); !errors.Is(err, ErrAccountBusy) || errors.Is(err, ErrServerBusy) {
		t.Fatalf("limit per name: %v", err)
	}
	// Exhausted reset codes: the code is refused, the link is not.
	if _, err := s.db.Exec("INSERT INTO login_limits VALUES(?,?,10)", digest("reset-global"), soon); err != nil {
		t.Fatal(err)
	}
	rst, err := s.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if err := ResetPasswordWithCode(t.Context(), s.Base, "", rst.Code, "another-pass"); err == nil {
		t.Fatal("code accepted while locked")
	}
	if err := ResetPasswordWithCode(t.Context(), s.Base, "", ID(), "another-pass"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("invented link: %v", err)
	}
	if err := ResetPasswordWithCode(t.Context(), s.Base, "", rst.Link, "another-pass"); err != nil {
		t.Fatalf("link while codes are locked: %v", err)
	}
}

// AUTH-04.
func TestPairLockIsExplained(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	inv, err := s.InviteUser("admin")
	if err != nil {
		t.Fatal(err)
	}
	bad := "000000"
	if bad == inv.Code {
		bad = "000001"
	}
	var locked *PairLockedError
	for range 5 {
		if _, err = Pair(t.Context(), s.Base+"#"+bad); !errors.Is(err, ErrUnauthorized) || errors.As(err, &locked) {
			t.Fatalf("wrong code: %v", err)
		}
	}
	if _, err = Pair(t.Context(), s.Base+"#"+inv.Code); !errors.As(err, &locked) || locked.Seconds < 1 || !strings.Contains(err.Error(), "二维码") {
		t.Fatalf("lock not explained: %v", err)
	}
	if _, err = Pair(t.Context(), inv.Link); err != nil {
		t.Fatalf("link during the lock: %v", err)
	}
}

// AUTH-05/AUTH-13.
func TestQuotaRequestsNeverLowerOrPileUp(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	d, info := addMember(t, s, "quota", MemberInviteOptions{ApprovalMode: ApprovalSelf})
	limit := func() int {
		i, err := d.AccountInfo(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return i.DeviceLimit
	}
	set := func(n int) {
		if err := s.SetUserPolicy(info.UserID, UserPolicy{DeviceLimit: n, ApprovalMode: ApprovalSelf, AllowSelfRemove: true, AllowPassword: true}); err != nil {
			t.Fatal(err)
		}
	}
	request := func(n int) ApprovalRequest {
		r, err := d.RequestQuotaIncrease(t.Context(), n, "")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, raised := range []int{5, 0} {
		set(2)
		r := request(3)
		set(raised)
		if err := s.ResolveApproval(r.ID, true, "admin"); err != nil {
			t.Fatal(err)
		}
		if got := limit(); got != raised {
			t.Fatalf("approval changed the limit from %d to %d", raised, got)
		}
	}
	if _, err := d.RequestQuotaIncrease(t.Context(), 9, ""); err == nil {
		t.Fatal("request without a limit accepted")
	}
	set(2)
	first := request(3)
	for i := range 20 {
		request(4 + i)
	}
	last := request(3)
	var pending, rows int
	if err := s.db.QueryRow("SELECT COUNT(CASE WHEN status='pending' THEN 1 END),COUNT(*) FROM approval_requests").Scan(&pending, &rows); err != nil || pending != 1 || rows > 3 {
		t.Fatal("requests pile up", pending, rows, err)
	}
	if s.ResolveApproval(first.ID, true, "admin") == nil || limit() != 2 {
		t.Fatal("a replaced request was approved")
	}
	if err := s.ResolveApproval(last.ID, true, "admin"); err != nil || limit() != 3 {
		t.Fatal("ordinary approval", err, limit())
	}
}

// AUTH-06/AUTH-09.
func TestChangePasswordLimitAndPendingLogins(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	d, _ := addMember(t, s, "change", MemberInviteOptions{ApprovalMode: ApprovalDevice})
	var pending *PendingApprovalError
	if _, err := Login(t.Context(), s.Base, "change", "right-pass", "陌生设备"); !errors.As(err, &pending) {
		t.Fatal(err)
	}
	if err := d.ChangePassword(t.Context(), "wrong-pass", "second-pass"); !errors.Is(err, ErrAccountDenied) {
		t.Fatal(err)
	}
	if err := d.ChangePassword(t.Context(), "right-pass", "second-pass"); err != nil {
		t.Fatal(err)
	}
	if d.ResolveDeviceApproval(t.Context(), pending.ApprovalID, true) == nil {
		t.Fatal("login with the old password was still approved")
	}
	if p, err := PollDeviceApproval(t.Context(), s.Base, pending.PollToken); err != nil || p.Status != ApprovalStatusExpired || p.Token != "" {
		t.Fatal(p, err)
	}
	// The success above cleared the earlier failure.
	for i := range 5 {
		if err := d.ChangePassword(t.Context(), "wrong-pass", "third-pass"); !errors.Is(err, ErrAccountDenied) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if err := d.ChangePassword(t.Context(), "second-pass", "third-pass"); !errors.Is(err, ErrAccountBusy) {
		t.Fatalf("unlimited guesses: %v", err)
	}
	if _, err := Login(t.Context(), s.Base, "change", "second-pass", ""); !errors.Is(err, ErrApprovalPending) {
		t.Fatalf("the device's guesses must not block sign-in: %v", err)
	}
}

// A reservation may be withdrawn between approval and the next poll.
func TestWithdrawnReservationIsNotReportedAsApproved(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"revoke", "disable"} {
		t.Run(action, func(t *testing.T) {
			s := startPlain(t, Options{})
			d, info := addMember(t, s, "reserved", MemberInviteOptions{ApprovalMode: ApprovalDevice})
			var pending *PendingApprovalError
			if _, err := Login(t.Context(), s.Base, "reserved", "right-pass", "手机"); !errors.As(err, &pending) {
				t.Fatal(err)
			}
			if err := d.ResolveDeviceApproval(t.Context(), pending.ApprovalID, true); err != nil {
				t.Fatal(err)
			}
			list, err := s.UserDeviceDetails(info.UserID)
			if err != nil || len(list) != 2 || list[1].Online {
				t.Fatal("expected one offline reservation", err)
			}
			if action == "revoke" {
				err = s.Revoke(list[1].Hash)
			} else {
				err = s.SetUserDisabled(info.UserID, true)
			}
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				result, err := PollDeviceApproval(t.Context(), s.Base, pending.PollToken)
				if err != nil || result.Status != ApprovalStatusExpired || result.Token != "" {
					t.Errorf("withdrawn approval status=%q, err=%v", result.Status, err)
				}
			}
			list, err = s.UserDeviceDetails(info.UserID)
			if err != nil || len(list) != 1 {
				t.Error("withdrawn reservation still counted", err)
			}
		})
	}
}

// AUTH-14: a lost answer must not cost a place for good.
func TestLostApprovalAnswerFreesPlace(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	d, _ := addMember(t, s, "lost", MemberInviteOptions{ApprovalMode: ApprovalDevice})
	claim := func() ApprovalPollResult {
		var pending *PendingApprovalError
		if _, err := Login(t.Context(), s.Base, "lost", "right-pass", "手机"); !errors.As(err, &pending) {
			t.Fatal(err)
		}
		if err := d.ResolveDeviceApproval(t.Context(), pending.ApprovalID, true); err != nil {
			t.Fatal(err)
		}
		p, err := PollDeviceApproval(t.Context(), s.Base, pending.PollToken)
		if err != nil || p.Token == "" {
			t.Fatal(p, err)
		}
		return p
	}
	expire := func() {
		s.accounts.invitations.Lock()
		for id, g := range s.accounts.approvedTokens {
			if g.Token != "" {
				t.Error("token kept in memory after it was handed out")
			}
			g.Expires = time.Now().Unix() - 1
			s.accounts.approvedTokens[id] = g
		}
		s.accounts.invitations.Unlock()
	}
	devices := func() int {
		info, err := d.AccountInfo(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return info.DeviceCount
	}
	claim()
	if n := devices(); n != 2 {
		t.Fatal("before expiry", n)
	}
	expire()
	if n := devices(); n != 1 {
		t.Fatal("place not freed", n)
	}
	// A device that was used once stays.
	p := claim()
	used := Device{Base: s.Base, Token: p.Token, Library: p.Library}
	push(t, used, 0)
	expire()
	if n := devices(); n != 2 {
		t.Fatal("used device removed", n)
	}
	push(t, used, 0)
}

// A failed write or a restart must not turn an unused grant into a permanent device.
func TestUnusedDeviceGrantRecovery(t *testing.T) {
	t.Parallel()
	for _, failure := range []string{"rollback", "write-error", "restart", "used-before-restart"} {
		t.Run(failure, func(t *testing.T) {
			dir := t.TempDir()
			s := startPlain(t, Options{Dir: dir})
			d, info := addMember(t, s, "new-member", MemberInviteOptions{ApprovalMode: ApprovalDevice})
			var pending *PendingApprovalError
			if _, err := Login(t.Context(), s.Base, "new-member", "right-pass", "手机"); !errors.As(err, &pending) {
				t.Fatal(err)
			}
			if err := d.ResolveDeviceApproval(t.Context(), pending.ApprovalID, true); err != nil {
				t.Fatal(err)
			}
			p, err := PollDeviceApproval(t.Context(), s.Base, pending.PollToken)
			if err != nil || p.Token == "" {
				t.Fatal("claim", err)
			}
			devices, err := s.UserDeviceDetails(info.UserID)
			if err != nil || len(devices) != 2 || devices[1].Online {
				t.Fatal("a reserved place must not count as an online device", err)
			}
			want := 1
			if failure == "used-before-restart" {
				push(t, Device{Base: s.Base, Token: p.Token, Library: p.Library}, 0)
				want = 2
			}
			now := time.Now().Unix() + approvedTokenTTLSec + 1
			cleanup := func(commit bool) error {
				s.dbRW.RLock()
				defer s.dbRW.RUnlock()
				tx, err := s.db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				if err := s.cleanupExpiredApprovalsTx(tx, info.UserID, now); err != nil {
					return err
				}
				if commit {
					return tx.Commit()
				}
				return nil
			}
			switch failure {
			case "rollback":
				if err := cleanup(false); err != nil {
					t.Fatal(err)
				}
			case "write-error":
				if _, err := s.db.Exec("CREATE TEMP TRIGGER fail_free BEFORE DELETE ON devices BEGIN SELECT RAISE(ABORT,'write failed'); END"); err != nil {
					t.Fatal(err)
				}
				if err := cleanup(true); err == nil || !strings.Contains(err.Error(), "write failed") {
					t.Fatal("write failure not exercised", err)
				}
				if _, err := s.db.Exec("DROP TRIGGER fail_free"); err != nil {
					t.Fatal(err)
				}
			default:
				s.Close()
				s = startPlain(t, Options{Dir: dir})
			}
			if err := cleanup(true); err != nil {
				t.Fatal(err)
			}
			if got, err := s.UserDeviceDetails(info.UserID); err != nil || len(got) != want {
				t.Fatalf("devices = %d, want %d, err = %v", len(got), want, err)
			}
		})
	}
}

// AUTH-07.
func TestTrustedBrowserHasOwnLoginLimit(t *testing.T) {
	t.Parallel()
	const pass, addr = "pw", "192.0.2.1:9"
	dir := t.TempDir()
	s := startAuthServer(t, dir, HashAdminPassword(pass))
	defer s.Close()
	owner := newBrowser(t, s.admin, addr)
	owner.login(pass, nil, 303)
	codes := enroll(t, owner, pass)
	owner.login(pass, url.Values{"code": {codes[0]}, "trust": {"1"}}, 303)
	attacker := newBrowser(t, s.admin, addr)
	for range 5 {
		attacker.login("guess", nil, 401)
	}
	attacker.login(pass, nil, 429)
	owner.login(pass, nil, 303)
	// An invented cookie does not help, and the trusted browser is limited too.
	attacker.cookies[trustCookie] = &http.Cookie{Name: trustCookie, Value: ID()}
	attacker.login(pass, nil, 429)
	for range 5 {
		owner.login("guess", nil, 401)
	}
	owner.login(pass, nil, 429)
	// The local command clears the lock and nothing else.
	before, _ := s.admin.store.state()
	if err := UnlockAdminLogin(dir); err != nil {
		t.Fatal(err)
	}
	after, _ := s.admin.store.state()
	if after.TOTPSecret == "" || after.TOTPSecret != before.TOTPSecret || len(after.Trusted) != 1 {
		t.Fatal("unlocking changed the second factor")
	}
	owner.login(pass, nil, 303)
	attacker.login(pass, nil, 401)
}

// AUTH-08/AUTH-10.
func TestSecondFactorFailureAndRevocation(t *testing.T) {
	t.Parallel()
	const pass = "pw"
	s := startAuthServer(t, t.TempDir(), HashAdminPassword(pass))
	defer s.Close()
	a := s.admin
	owner := newBrowser(t, a, "192.0.2.1:9")
	owner.login(pass, nil, 303)
	codes := enroll(t, owner, pass)
	guest := newBrowser(t, a, "192.0.2.2:9")
	wrongCode := guest.login(pass, url.Values{"code": {"000000"}, "trust": {"1"}}, 401).Body.String()
	wrongPass := guest.login("no", url.Values{"code": {"000000"}, "trust": {"1"}}, 401).Body.String()
	if wrongCode != wrongPass {
		t.Fatal("the page tells which part was wrong")
	}
	logs, err := a.store.logins()
	if err != nil || logs[0].Via != "password" || logs[1].Via != "code" || logs[1].OK {
		t.Fatal("records", logs[:2], err)
	}
	if st, _ := a.store.state(); len(st.Trusted) != 0 || len(st.BackupCodes) != backupCodeCount {
		t.Fatal("a failed sign-in changed the state")
	}
	for i, step := range []struct {
		path string
		form func(st adminAuthState) url.Values
	}{
		{"trusted/delete", func(st adminAuthState) url.Values { return url.Values{"id": {st.Trusted[0].ID}} }},
		{"trusted/clear", func(adminAuthState) url.Values { return url.Values{} }},
		{"totp/disable", func(adminAuthState) url.Values { return url.Values{"password": {pass}, "code": {codes[9]}} }},
	} {
		a.limiter.reset()
		guest.login(pass, url.Values{"code": {codes[i]}, "trust": {"1"}}, 303)
		st, _ := a.store.state()
		if w := owner.do(adminSecurityPrefix+step.path, step.form(st)); w.Code != 303 {
			t.Fatal(step.path, w.Code)
		}
		if _, ok := guest.session(); ok {
			t.Error(step.path, "left the other session signed in")
		}
		if _, ok := owner.session(); !ok {
			t.Fatal(step.path, "signed out the acting browser")
		}
	}
}
