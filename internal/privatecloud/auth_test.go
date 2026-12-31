//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// productionCost and productionPBKDF2Iterations are captured before init lowers
// the costs: at full strength sign-in and account tests outlast timeouts or add
// minutes of CPU time without changing protocol behavior.
var (
	productionCost             = adminBcryptCost
	productionPBKDF2Iterations = accountPBKDF2Iterations
)

func init() {
	adminBcryptCost = bcrypt.MinCost
	accountPBKDF2Iterations = 1000
}

func legacyDigest(pass string) string {
	sum := sha256.Sum256([]byte(pass))
	return hex.EncodeToString(sum[:])
}

func TestAdminPasswordDigest(t *testing.T) {
	if productionCost != 12 {
		t.Fatal("production bcrypt cost", productionCost)
	}
	if productionPBKDF2Iterations != 600000 {
		t.Fatal("production PBKDF2 iterations", productionPBKDF2Iterations)
	}
	long := strings.Repeat("a", 100)
	h := HashAdminPassword(long)
	if !strings.HasPrefix(h, adminHashPrefix+"$2") || h == HashAdminPassword(long) {
		t.Fatal("digest must be salted bcrypt", h)
	}
	// Bytes beyond bcrypt's 72 byte limit still count.
	if !VerifyAdminPassword(h, long) || VerifyAdminPassword(h, long[:99]+"b") {
		t.Fatal("long password verification")
	}
	if !VerifyAdminPassword(strings.ToUpper(legacyDigest("old")), "old") || VerifyAdminPassword(legacyDigest("old"), "new") {
		t.Fatal("legacy verification")
	}
	// Short passwords are allowed; only unusable or empty digests are refused.
	for _, ok := range []string{HashAdminPassword("1"), legacyDigest("1")} {
		if err := checkAdminDigest(ok); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"", "abc", adminHashPrefix + "junk", HashAdminPassword(""), legacyDigest("")} {
		if checkAdminDigest(bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestLoginLimiter(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newLoginLimiter()
	l.now = func() time.Time { return now }
	fail := func(key string) time.Duration {
		t.Helper()
		if wait, ok := l.begin(key); !ok {
			t.Fatal("refused", key, wait)
		}
		return l.done(key, false)
	}
	for range loginFreeFailures {
		if fail("a") != 0 {
			t.Fatal("locked too early")
		}
	}
	for i, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute} {
		if got := fail("a"); got != want {
			t.Fatal("lock", i, got, want)
		}
		if _, ok := l.begin("a"); ok || l.locked("a") != want {
			t.Fatal("lock not enforced")
		}
		now = now.Add(want)
	}
	for range 30 {
		now = now.Add(fail("a"))
	}
	if got := fail("a"); got != loginMaxLock {
		t.Fatal("cap", got)
	}
	if fail("b") != 0 {
		t.Fatal("addresses must be independent")
	}
	// Forgotten after a quiet day past the lock.
	now = now.Add(loginMaxLock + loginForget + time.Second)
	if fail("a") != 0 {
		t.Fatal("stale failures kept")
	}
	// Success clears, and only one attempt per address runs at a time.
	l.begin("c")
	if _, ok := l.begin("c"); ok {
		t.Fatal("parallel attempt accepted")
	}
	l.done("c", true)
	if l.clients["c"] != nil {
		t.Fatal("success must clear")
	}
}

func TestLoginLimiterBounded(t *testing.T) {
	l := newLoginLimiter()
	for range loginFreeFailures + 1 {
		l.begin("locked")
		l.done("locked", false)
	}
	for i := range loginMaxClients * 2 {
		key := fmt.Sprint(i)
		l.begin(key)
		l.done(key, false)
	}
	if len(l.clients) > loginMaxClients || l.locked("locked") == 0 {
		t.Fatal("unbounded or locked client evicted", len(l.clients))
	}
}

func TestLoginAddr(t *testing.T) {
	for remote, want := range map[string][2]string{
		"203.0.113.9:5":          {"203.0.113.9", "203.0.113.9"},
		"[::ffff:203.0.113.9]:5": {"203.0.113.9", "203.0.113.9"},
		"[2001:db8:1:2::3]:5":    {"2001:db8:1:2::3", "2001:db8:1:2::/64"},
	} {
		if ip, key := loginAddr(remote); ip != want[0] || key != want[1] {
			t.Fatal(remote, ip, key)
		}
	}
}

// RFC 6238 appendix B, SHA-1.
func TestTOTPRFC6238(t *testing.T) {
	key := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59: "94287082", 1111111109: "07081804", 1111111111: "14050471",
		1234567890: "89005924", 2000000000: "69279037", 20000000000: "65353130",
	} {
		if got := totpCode(key, uint64(unix/totpPeriod), 8); got != want {
			t.Fatal(unix, got, want)
		}
	}
	secret := secretEncoding.EncodeToString(key)
	now := time.Unix(1111111111, 0)
	step := now.Unix() / totpPeriod
	code := totpCode(key, uint64(step), totpDigits)
	if got, ok := matchTOTP(secret, code, now, 0); !ok || got != step {
		t.Fatal("current code rejected")
	}
	if _, ok := matchTOTP(secret, code, now, step); ok {
		t.Fatal("replay accepted")
	}
	if _, ok := matchTOTP(secret, code, now.Add(30*time.Second), 0); !ok {
		t.Fatal("previous step rejected")
	}
	if _, ok := matchTOTP(secret, code, now.Add(90*time.Second), 0); ok {
		t.Fatal("old code accepted")
	}
}

type adminBrowser struct {
	t       *testing.T
	a       *adminServer
	remote  string
	header  http.Header
	cookies map[string]*http.Cookie
}

func newBrowser(t *testing.T, a *adminServer, remote string) *adminBrowser {
	return &adminBrowser{t: t, a: a, remote: remote, header: http.Header{}, cookies: map[string]*http.Cookie{}}
}

func (b *adminBrowser) do(path string, form url.Values) *httptest.ResponseRecorder {
	b.t.Helper()
	method := "GET"
	if form != nil {
		method = "POST"
		if s, ok := b.session(); ok && path != "/admin/login" {
			form.Set("csrf", s.csrf)
		}
	}
	req := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(form.Encode()))
	req.RemoteAddr = b.remote
	req.Header = b.header.Clone()
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	b.a.ServeHTTP(w, req)
	for _, c := range w.Result().Cookies() {
		b.cookies[c.Name] = c
	}
	return w
}

func (b *adminBrowser) session() (adminSession, bool) {
	c := b.cookies["cloudy_admin"]
	if c == nil {
		return adminSession{}, false
	}
	b.a.mu.Lock()
	defer b.a.mu.Unlock()
	s, ok := b.a.sessions[c.Value]
	return s, ok
}

func (b *adminBrowser) login(pass string, extra url.Values, want int) *httptest.ResponseRecorder {
	b.t.Helper()
	delete(b.cookies, "cloudy_admin")
	form := url.Values{"password": {pass}}
	for k, v := range extra {
		form[k] = v
	}
	w := b.do("/admin/login", form)
	if w.Code != want {
		b.t.Fatalf("login got %d want %d: %s", w.Code, want, w.Body.String()[max(0, w.Body.Len()-600):])
	}
	return w
}

func startAuthServer(t *testing.T, dir, digest string) *Server {
	t.Helper()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminPasswordHash: digest, EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func currentCode(t *testing.T, a *adminServer) string {
	t.Helper()
	var secret string
	// Forget the last used step so each test login may use the current code.
	if err := a.store.update(func(st *adminAuthState) error { secret, st.TOTPLast = st.TOTPSecret, 0; return nil }); err != nil {
		t.Fatal(err)
	}
	return codeFor(t, secret)
}

func codeFor(t *testing.T, secret string) string {
	t.Helper()
	key, err := secretEncoding.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return totpCode(key, uint64(time.Now().Unix()/totpPeriod), totpDigits)
}

// enroll turns 2FA on through the web flow and returns the backup codes.
func enroll(t *testing.T, b *adminBrowser, pass string) []string {
	t.Helper()
	page := b.do("/admin/security/totp/begin", url.Values{"password": {pass}})
	if page.Code != 200 || !strings.Contains(page.Body.String(), `src="data:image/png;base64,`) {
		t.Fatal("no QR", page.Code)
	}
	secret := b.a.pending.secret
	if !strings.Contains(page.Body.String(), secret[:4]+" "+secret[4:8]) {
		t.Fatal("manual key missing")
	}
	if w := b.do("/admin/security/totp/confirm", url.Values{"code": {"abcdef"}}); w.Code != 400 {
		t.Fatal("wrong code", w.Code)
	}
	if st, _ := b.a.store.state(); st.TOTPSecret != "" {
		t.Fatal("enabled without a valid code")
	}
	done := b.do("/admin/security/totp/confirm", url.Values{"code": {codeFor(t, secret)}})
	codes := regexp.MustCompile(`<code>([a-z2-7]{4}-[a-z2-7]{4}-[a-z2-7]{4})</code>`).FindAllStringSubmatch(done.Body.String(), -1)
	if done.Code != 200 || len(codes) != backupCodeCount {
		t.Fatal("backup codes", done.Code, len(codes))
	}
	var out []string
	for _, m := range codes {
		out = append(out, m[1])
	}
	return out
}

func TestAdminLockoutPerAddress(t *testing.T) {
	s := startAuthServer(t, t.TempDir(), HashAdminPassword("pw"))
	defer s.Close()
	bad := newBrowser(t, s.admin, "203.0.113.7:1000")
	for i := range 5 {
		// Forwarding headers must not let a client pick its own identity.
		bad.header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i))
		bad.login("nope", nil, 401)
	}
	w := bad.login("pw", nil, 429)
	if w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "后再试") {
		t.Fatal("missing retry hint")
	}
	newBrowser(t, s.admin, "203.0.113.8:1000").login("pw", nil, 303)
	logs, err := s.admin.store.logins()
	if err != nil || len(logs) != 6 || !logs[0].OK || logs[0].IP != "203.0.113.8" || logs[1].OK || logs[1].IP != "203.0.113.7" || logs[0].Time == 0 {
		t.Fatal("history (locked requests are not recorded)", err, logs)
	}
}

func TestLoginHistoryBoundedAndPersisted(t *testing.T) {
	store := &adminStore{dir: t.TempDir()}
	for i := range maxLoginRecords + 25 {
		if err := store.record(LoginRecord{Time: int64(i), IP: "192.0.2.1"}); err != nil {
			t.Fatal(err)
		}
	}
	logs, err := (&adminStore{dir: store.dir}).logins()
	if err != nil || len(logs) != maxLoginRecords || logs[0].Time != maxLoginRecords+24 {
		t.Fatal(err, len(logs))
	}
}

func TestLegacyDigestUpgradesOnLogin(t *testing.T) {
	dir := t.TempDir()
	s := startAuthServer(t, dir, legacyDigest("旧口令"))
	b := newBrowser(t, s.admin, "127.0.0.1:1")
	b.login("wrong", nil, 401)
	if _, err := os.Stat(filepath.Join(dir, adminHashFile)); !os.IsNotExist(err) {
		t.Fatal("upgraded without a successful login")
	}
	b.login("旧口令", nil, 303)
	raw, err := os.ReadFile(filepath.Join(dir, adminHashFile))
	if err != nil || !strings.HasPrefix(s.admin.password, adminHashPrefix) || strings.TrimSpace(string(raw)) != s.admin.password {
		t.Fatal("not upgraded", err)
	}
	b.login("旧口令", nil, 303)
	s.Close()
	s = startAuthServer(t, dir, strings.TrimSpace(string(raw)))
	defer s.Close()
	newBrowser(t, s.admin, "127.0.0.1:1").login("旧口令", nil, 303)
}

func TestAdminSecondFactorAndTrustedDevices(t *testing.T) {
	dir := t.TempDir()
	const pass = "pw"
	s := startAuthServer(t, dir, HashAdminPassword(pass))
	defer func() { s.Close() }()
	a := s.admin
	owner := newBrowser(t, a, "127.0.0.1:1")
	// Off by default: no code field, no trust option.
	if page := owner.do("/admin", nil).Body.String(); strings.Contains(page, `name="code"`) || strings.Contains(page, `name="trust"`) {
		t.Fatal("2FA must be off by default")
	}
	owner.login(pass, nil, 303)
	other := newBrowser(t, a, "127.0.0.2:1")
	other.login(pass, nil, 303)
	if w := owner.do("/admin/security/totp/begin", url.Values{"password": {"wrong"}}); w.Code != 403 {
		t.Fatal("begin without password", w.Code)
	}
	codes := enroll(t, owner, pass)
	if _, ok := other.session(); ok {
		t.Fatal("other sessions survive enabling 2FA")
	}
	raw, err := os.ReadFile(filepath.Join(dir, adminAuthFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range codes {
		if strings.Contains(string(raw), c) || strings.Contains(string(raw), normalizeCode(c)) {
			t.Fatal("backup code stored in clear")
		}
	}

	c := newBrowser(t, a, "127.0.0.3:1")
	page := c.do("/admin", nil).Body.String()
	if !strings.Contains(page, `name="code"`) || !strings.Contains(page, `name="trust" value="1">`) || strings.Contains(page, `value="1" checked`) {
		t.Fatal("code field or unchecked trust box missing")
	}
	c.login(pass, nil, 401)
	// A TOTP code works once.
	code := currentCode(t, a)
	c.login(pass, url.Values{"code": {code}}, 303)
	if c.cookies[trustCookie] != nil {
		t.Fatal("trusted without asking")
	}
	c.login(pass, url.Values{"code": {code}}, 401)
	// A backup code works once, and a wrong password does not consume it.
	c.login("wrong", url.Values{"code": {codes[0]}}, 401)
	c.login(pass, url.Values{"code": {strings.ToUpper(codes[0])}}, 303)
	c.login(pass, url.Values{"code": {codes[0]}}, 401)
	if st, _ := a.store.state(); len(st.BackupCodes) != backupCodeCount-1 {
		t.Fatal("backup count", len(st.BackupCodes))
	}

	// Trusted browser: password only for 30 days.
	a.limiter.reset()
	c.login(pass, url.Values{"code": {codes[1]}, "trust": {"1"}}, 303)
	cookie := c.cookies[trustCookie]
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 30*24*3600 {
		t.Fatal("trust cookie", cookie)
	}
	if page := c.do("/admin/security", nil).Body.String(); !strings.Contains(page, "当前浏览器") || !strings.Contains(page, "登录记录") || strings.Contains(page, "<script") {
		t.Fatal("security page")
	}
	c.login(pass, nil, 303)
	newBrowser(t, a, "127.0.0.4:1").login(pass, nil, 401)
	c.login("wrong", nil, 401)

	// Expiry.
	a.store.update(func(st *adminAuthState) error { st.Trusted[0].Expires = time.Now().Unix() - 1; return nil })
	c.login(pass, nil, 401)
	// Delete from the admin page.
	a.limiter.reset()
	c.login(pass, url.Values{"code": {codes[2]}, "trust": {"1"}}, 303)
	st, _ := a.store.state()
	if len(st.Trusted) != 1 {
		t.Fatal("expired entry kept", len(st.Trusted))
	}
	c.do("/admin/security/trusted/delete", url.Values{"id": {st.Trusted[0].ID}})
	c.login(pass, nil, 401)
	c.login(pass, url.Values{"code": {codes[3]}, "trust": {"1"}}, 303)

	// Changing the password (a restart with a new one) revokes trust, even if
	// the old password later comes back.
	cookie = c.cookies[trustCookie]
	s.Close()
	s = startAuthServer(t, dir, HashAdminPassword("new-pw"))
	a = s.admin
	c = newBrowser(t, a, "127.0.0.3:1")
	c.cookies[trustCookie] = cookie
	c.login("new-pw", nil, 401)
	if st, _ := a.store.state(); len(st.Trusted) != 0 || st.TOTPSecret == "" {
		t.Fatal("password change must drop trust and keep 2FA")
	}

	// Disabling needs password and code, and revokes trust.
	a.limiter.reset()
	c.login("new-pw", url.Values{"code": {codes[4]}, "trust": {"1"}}, 303)
	if w := c.do("/admin/security/totp/disable", url.Values{"password": {"new-pw"}, "code": {"000"}}); w.Code != 403 {
		t.Fatal("disable without code", w.Code)
	}
	if w := c.do("/admin/security/totp/disable", url.Values{"password": {"new-pw"}, "code": {codes[5]}}); w.Code != 303 {
		t.Fatal("disable", w.Code, w.Body.String())
	}
	if st, _ := a.store.state(); st.TOTPSecret != "" || len(st.Trusted) != 0 || len(st.BackupCodes) != 0 {
		t.Fatal("state left after disable", st)
	}
	c.login("new-pw", nil, 303)
}

func TestAdminPublicWarning(t *testing.T) {
	s := startAuthServer(t, t.TempDir(), HashAdminPassword("pw"))
	defer s.Close()
	const banner = "未开启二次验证"
	local := newBrowser(t, s.admin, "127.0.0.1:1")
	local.login("pw", nil, 303)
	if strings.Contains(local.do("/admin", nil).Body.String(), banner) {
		t.Fatal("banner on loopback")
	}
	remote := newBrowser(t, s.admin, "8.8.8.8:1")
	remote.login("pw", nil, 303)
	if !strings.Contains(remote.do("/admin", nil).Body.String(), banner) {
		t.Fatal("no banner for a public client")
	}
	s.admin.addr = "[::]:19764"
	if !strings.Contains(local.do("/admin", nil).Body.String(), banner) {
		t.Fatal("no banner for a wildcard listener")
	}
	local.do("/admin/security/warning/dismiss", url.Values{})
	if strings.Contains(local.do("/admin", nil).Body.String(), banner) {
		t.Fatal("banner not dismissed")
	}
	// CSRF still guards the new routes.
	req := httptest.NewRequest("POST", "http://localhost/admin/security/trusted/clear", strings.NewReader("csrf=bad"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(local.cookies["cloudy_admin"])
	w := httptest.NewRecorder()
	s.admin.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("csrf", w.Code)
	}
}

func TestAdminExternalListenNeedsTLS(t *testing.T) {
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	digest := HashAdminPassword("pw")
	if a, err := startAdmin(s, "0.0.0.0:0", digest); err == nil {
		a.Close()
		t.Fatal("plaintext external listener accepted")
	}
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	a, err := startAdmin(s, "0.0.0.0:0", digest, &tls.Config{Certificates: fixture.TLS.Certificates})
	if err != nil {
		t.Fatal(err)
	}
	a.Close()
}
