//go:build !android

package privatecloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"
)

// postFrom sends a request the way a proxy on this machine forwards it.
func postFrom(t *testing.T, s *Server, path, token string, body any, forwarded ...string) int {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), "POST", "http://"+s.ListenAddr()+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, v := range forwarded {
		req.Header.Add("X-Forwarded-For", v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return 0
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

func loginFrom(t *testing.T, s *Server, name, password string, forwarded ...string) int {
	t.Helper()
	return postFrom(t, s, "/v1/login", "", accountRequest{Name: name, Password: password}, forwarded...)
}

func wantLogin(t *testing.T, s *Server, want int, name, password string, forwarded ...string) {
	t.Helper()
	if got := loginFrom(t, s, name, password, forwarded...); got != want {
		t.Helper()
		t.Fatalf("login %s from %v: got %d, want %d", name, forwarded, got, want)
	}
}

// openMember may sign in on any number of devices.
func openMember(t *testing.T, s *Server, name string) (Device, AccountInfo) {
	t.Helper()
	d, info := addMember(t, s, name, MemberInviteOptions{ApprovalMode: ApprovalSelf})
	if err := s.SetUserPolicy(info.UserID, UserPolicy{DeviceLimit: 0, ApprovalMode: ApprovalSelf, AllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	return d, info
}

// AUTH-03: whoever knows a name can lock out only their own address.
func TestLoginLocksOnlyTheAddress(t *testing.T) {
	t.Parallel()
	for _, tunnel := range []bool{false, true} {
		t.Run(fmt.Sprint("tunnel=", tunnel), func(t *testing.T) {
			s := startPlain(t, Options{TrustedProxies: "127.0.0.1"})
			openMember(t, s, "victim")
			if tunnel {
				s.http.Handler = tunnelGateway(s.ListenAddr(), s)
			}
			const stranger, home = "203.0.113.7", "198.51.100.20"
			for range 5 {
				wantLogin(t, s, 403, "victim", "wrong-pass", stranger)
			}
			// The right password does not help the locked address either.
			wantLogin(t, s, 429, "victim", "right-pass", stranger)
			wantLogin(t, s, 429, "VICTIM", "right-pass", stranger)
			wantLogin(t, s, 200, "victim", "right-pass", home)
			// Someone else's success does not release it, waiting does.
			wantLogin(t, s, 429, "victim", "right-pass", stranger)
			if _, err := s.db.Exec("UPDATE login_limits SET expires=?", time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
			wantLogin(t, s, 200, "victim", "right-pass", stranger)
		})
	}
}

func TestLoginGroupsIPv6(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{TrustedProxies: "127.0.0.1"})
	openMember(t, s, "victim")
	for i := range 5 {
		wantLogin(t, s, 403, "victim", "wrong-pass", fmt.Sprintf("2001:db8:1:2::%x", i+1))
	}
	wantLogin(t, s, 429, "victim", "right-pass", "2001:db8:1:2:ffff::9")
	wantLogin(t, s, 200, "victim", "right-pass", "2001:db8:1:3::1")
}

// A header somebody made up must not buy extra guesses.
func TestForgedForwardingHeader(t *testing.T) {
	t.Parallel()
	t.Run("nobody trusted", func(t *testing.T) {
		s := startPlain(t, Options{})
		openMember(t, s, "victim")
		for i := range 5 {
			wantLogin(t, s, 403, "victim", "wrong-pass", fmt.Sprintf("198.51.100.%d", i))
		}
		wantLogin(t, s, 429, "victim", "wrong-pass", "198.51.100.99")
	})
	t.Run("sender not trusted", func(t *testing.T) {
		s := startPlain(t, Options{TrustedProxies: "192.0.2.1, 10.0.0.0/8"})
		openMember(t, s, "victim")
		for i := range 5 {
			wantLogin(t, s, 403, "victim", "wrong-pass", fmt.Sprintf("198.51.100.%d", i))
		}
		wantLogin(t, s, 429, "victim", "wrong-pass", "198.51.100.99")
	})
	t.Run("behind the proxy", func(t *testing.T) {
		s := startPlain(t, Options{TrustedProxies: "127.0.0.1"})
		openMember(t, s, "victim")
		for i := range 5 {
			// Appended to the same line, or sent as a line of its own.
			forged := fmt.Sprintf("198.51.100.%d", i)
			if i%2 == 0 {
				wantLogin(t, s, 403, "victim", "wrong-pass", forged+", 203.0.113.7")
			} else {
				wantLogin(t, s, 403, "victim", "wrong-pass", forged, "203.0.113.7")
			}
		}
		wantLogin(t, s, 429, "victim", "right-pass", "127.0.0.1, 198.51.100.99, 203.0.113.7")
		wantLogin(t, s, 200, "victim", "right-pass", "198.51.100.99")
	})
}

// Many addresses at one name slow it down, and lock nobody else out.
func TestLoginAttackFromManyAddresses(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{TrustedProxies: "127.0.0.1"})
	device, _ := openMember(t, s, "victim")
	openMember(t, s, "other")
	const home, office = "198.51.100.20", "198.51.100.30"
	// The member's paired device syncs at home.
	if got := postFrom(t, s, "/v1/sync", device.Token, Batch{}, home); got != 200 {
		t.Fatal("sync", got)
	}
	for i := range loginNameFailures {
		wantLogin(t, s, 403, "victim", "wrong-pass", fmt.Sprintf("203.0.113.%d", i))
	}
	// With the gate shut, home is known and other members are not affected.
	gate := &s.accounts.gate
	shut := func(until time.Time) {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		gate.names = map[string]*loginLine{digest("victim"): {next: until, waiting: map[string]bool{}}}
	}
	shut(time.Now().Add(time.Hour))
	wantLogin(t, s, 503, "victim", "wrong-pass", "203.0.113.90")
	wantLogin(t, s, 503, "victim", "right-pass", office)
	wantLogin(t, s, 200, "victim", "right-pass", home)
	wantLogin(t, s, 200, "other", "right-pass", office)

	// Twelve more at once share one attempt per interval.
	shut(time.Now())
	var mu sync.Mutex
	got := map[int]int{}
	var wg sync.WaitGroup
	start := time.Now()
	for i := range 12 {
		wg.Go(func() {
			code := loginFrom(t, s, "victim", "wrong-pass", fmt.Sprintf("203.0.113.%d", 100+i))
			mu.Lock()
			got[code]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if most := int(time.Since(start)/loginGateInterval) + 1; got[403] == 0 || got[403] > most || got[403]+got[503] != 12 {
		t.Fatal("not slowed down", got, "most", most)
	}
	// An address the member has never used waits its turn, gets in, and is
	// known from then on.
	wantLogin(t, s, 200, "victim", "right-pass", office)
	shut(time.Now().Add(time.Hour))
	wantLogin(t, s, 200, "victim", "right-pass", office)
	// Being known does not lift the limit of the address.
	for range 5 {
		wantLogin(t, s, 403, "victim", "wrong-pass", home)
	}
	wantLogin(t, s, 429, "victim", "right-pass", home)
}

// A name nobody has is slowed down just the same, so that says nothing.
func TestLoginAttackOnUnknownName(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{TrustedProxies: "127.0.0.1"})
	for i := range loginNameFailures {
		wantLogin(t, s, 403, "nobody", "wrong-pass", fmt.Sprintf("203.0.113.%d", i))
	}
	wantLogin(t, s, 403, "nobody", "wrong-pass", "203.0.113.100")
	start := time.Now()
	wantLogin(t, s, 403, "nobody", "wrong-pass", "203.0.113.101")
	if took := time.Since(start); took < loginGateInterval/2 {
		t.Fatal("unknown names answer faster", took)
	}
}

// One address trying one password on many names is stopped, alone.
func TestLoginLocksAddressForAllNames(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{TrustedProxies: "127.0.0.1"})
	openMember(t, s, "member")
	for i := range loginAddrFailures {
		wantLogin(t, s, 403, fmt.Sprint("name-", i), "wrong-pass", "203.0.113.7")
	}
	wantLogin(t, s, 429, "member", "right-pass", "203.0.113.7")
	wantLogin(t, s, 200, "member", "right-pass", "203.0.113.8")
	// During a flood as well, where unknown names take another path.
	flood(t, s)
	wantLogin(t, s, 429, "name-x", "wrong-pass", "203.0.113.7")

	// Without a trusted proxy that address may be everybody.
	s = startPlain(t, Options{})
	openMember(t, s, "member")
	for i := range loginAddrFailures {
		wantLogin(t, s, 403, fmt.Sprint("name-", i), "wrong-pass", "203.0.113.7")
	}
	wantLogin(t, s, 200, "member", "right-pass", "203.0.113.7")
}

// Six-digit codes keep one limit for everybody: changing address buys nothing.
func TestCodesKeepTheirGlobalLimit(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{TrustedProxies: "127.0.0.1"})
	_, info := openMember(t, s, "victim")
	for i := range 6 {
		want := 403
		if i == 5 {
			want = 429
		}
		if got := postFrom(t, s, "/v1/pair", "000000", struct{}{}, fmt.Sprintf("203.0.113.%d", i)); got != want {
			t.Fatal("pairing code", i, got)
		}
	}
	reset := func(code, from string) int {
		return postFrom(t, s, "/v1/account-recovery", "", accountRecoveryRequest{Action: "reset-password", ResetCode: code, NewPassword: "another-pass"}, from)
	}
	rst, err := s.IssuePasswordReset(info.UserID)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		if got := reset("RST-abcdef", fmt.Sprintf("203.0.113.%d", i)); got != 403 {
			t.Fatal("reset code", i, got)
		}
	}
	if got := reset(rst.Code, "203.0.113.200"); got != 429 {
		t.Fatal("reset code not locked", got)
	}
	// The link works, and lets the member in from an address locked before.
	const home = "198.51.100.20"
	for range 5 {
		wantLogin(t, s, 403, "victim", "wrong-pass", home)
	}
	wantLogin(t, s, 429, "victim", "right-pass", home)
	if err := ResetPasswordWithCode(t.Context(), s.Base, "", rst.Link, "another-pass"); err != nil {
		t.Fatal(err)
	}
	wantLogin(t, s, 200, "victim", "another-pass", home)

	// request-quota checks the same password behind the same limits.
	for range 5 {
		if got := postFrom(t, s, "/v1/account-recovery", "", accountRecoveryRequest{Action: "request-quota", Username: "victim", Password: "wrong-pass", Reason: "x"}, "203.0.113.50"); got != 403 {
			t.Fatal("quota request", got)
		}
	}
	wantLogin(t, s, 429, "victim", "another-pass", "203.0.113.50")
}

func TestLoginLimitTablesAreBounded(t *testing.T) {
	t.Parallel()
	s := startPlain(t, Options{})
	now := time.Now().Unix()
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	fail := func(name, key string, known bool) {
		t.Helper()
		if err := countLoginFailure(tx, loginAttempt{folded: digest(name), key: key, vouched: true}, known); err != nil {
			t.Fatal(err)
		}
	}
	for range 5 {
		fail("victim", "locked", true)
	}
	// A single failure behind an unknown proxy: nothing else counts there.
	shared := loginAttempt{folded: digest("victim"), key: "127.0.0.1"}
	if err := countLoginFailure(tx, shared, true); err != nil {
		t.Fatal(err)
	}
	if err := countBounded(tx, digest("change:victim"), now); err != nil {
		t.Fatal(err)
	}
	for i := range accountFloodNames {
		fail(fmt.Sprint("n", i), fmt.Sprint("k", i), false)
	}
	count := func(where string) (n int) {
		if err := tx.QueryRow("SELECT count(*) FROM login_limits WHERE " + where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	locked := loginAttempt{folded: digest("victim"), key: "locked", vouched: true}
	if n := count("1"); n > accountFloodNames+4 {
		t.Fatal("unbounded", n)
	}
	for _, bucket := range []string{locked.pair(), locked.addr(), "name:" + locked.folded} {
		if count("failures>=5 AND bucket='"+bucket+"'") != 1 {
			t.Fatal("a flood of addresses released", bucket)
		}
	}
	if count("bucket='"+shared.pair()+"'") != 1 {
		t.Fatal("a flood of names clears the count of a shared address")
	}
	if count("bucket='"+digest("change:victim")+"'") != 1 {
		t.Fatal("limit of another entry point dropped")
	}

	var f familiarAddrs
	for i := range familiarAddrMax + 5 {
		f.add("u", fmt.Sprint(i))
	}
	if len(f.seen) != familiarAddrMax || f.has("u", "0") || !f.has("u", fmt.Sprint(familiarAddrMax+4)) || f.has("v", fmt.Sprint(familiarAddrMax+4)) {
		t.Fatal("familiar addresses", len(f.seen))
	}

	var g loginGate
	for i := range accountFloodNames {
		if err := g.enter(t.Context(), fmt.Sprint(i), "k"); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := g.enter(t.Context(), "one more", "k"); !errors.Is(err, ErrServerBusy) || len(g.names) > accountFloodNames {
		t.Fatal(err, len(g.names))
	}
	for _, line := range g.names {
		line.next = time.Now().Add(-time.Second)
	}
	if err := g.enter(t.Context(), "one more", "k"); err != nil || len(g.names) != 1 {
		t.Fatal("idle names kept", err, len(g.names))
	}
}

func TestClientAddr(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"example.com", "10.0.0.0/33", "0.0.0.0/0", "::/0", "fe80::1%eth0", "*"} {
		if _, err := parseTrustedProxies(bad); err == nil {
			t.Error("accepted", bad)
		}
		if s, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", TrustedProxies: bad}); err == nil {
			s.Close()
			t.Error("started with", bad)
		}
	}
	nets, err := parseTrustedProxies(" 127.0.0.1, ::1,172.16.0.0/12,,192.0.2.1 ")
	if err != nil || len(nets) != 4 {
		t.Fatal(nets, err)
	}
	s := &Server{proxies: trustedProxies{nets: nets}}
	for _, tt := range []struct {
		remote, forwarded, key string
		vouched                bool
	}{
		{"127.0.0.1:1", "203.0.113.7", "203.0.113.7", true},
		{"[::1]:1", "203.0.113.7", "203.0.113.7", true},
		{"[::ffff:172.18.0.1]:1", "2001:db8::1", "2001:db8::/64", true},
		{"127.0.0.1:1", "[2001:db8::1]", "2001:db8::/64", true},
		{"127.0.0.1:1", "[2001:db8::1]:443", "2001:db8::/64", true},
		{"127.0.0.1:1", "203.0.113.7:5000", "203.0.113.7", true},
		{"127.0.0.1:1", "192.168.1.5", "192.168.1.5", true},
		// Two trusted proxies in a row; what the client claimed comes first.
		{"127.0.0.1:1", "198.51.100.1, 203.0.113.7, 192.0.2.1", "203.0.113.7", true},
		// Nothing usable: the peer, which everybody may share.
		{"127.0.0.1:1", "", "127.0.0.1", false},
		{"127.0.0.1:1", "203.0.113.7, unknown", "127.0.0.1", false},
		{"127.0.0.1:1", "203.0.113.7,", "127.0.0.1", false},
		{"127.0.0.1:1", "127.0.0.1", "127.0.0.1", false},
		// Not a trusted peer.
		{"203.0.113.9:1", "203.0.113.7", "203.0.113.9", false},
		{"10.0.0.1:1", "203.0.113.7", "10.0.0.1", false},
	} {
		r := &http.Request{RemoteAddr: tt.remote, Header: http.Header{}}
		if tt.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tt.forwarded)
		}
		// Other headers name an address too; none of them counts.
		for _, k := range []string{"X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip", "Forwarded"} {
			r.Header.Set(k, "198.51.100.200")
		}
		if key, vouched := s.clientAddr(r); key != tt.key || vouched != tt.vouched {
			t.Errorf("%+v: got %s %v", tt, key, vouched)
		}
	}
}

// The admin port keeps counting by peer: see loginAddr.
func TestAdminIgnoresTrustedProxies(t *testing.T) {
	t.Parallel()
	s := startAuthServer(t, t.TempDir(), HashAdminPassword("pw"))
	defer s.Close()
	s.proxies.nets, _ = parseTrustedProxies("172.18.0.1")
	b := newBrowser(t, s.admin, "172.18.0.1:1000")
	for i := range 5 {
		b.header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i))
		b.login("nope", nil, 401)
	}
	b.header.Set("X-Forwarded-For", "198.51.100.99")
	b.login("pw", nil, 429)
}
