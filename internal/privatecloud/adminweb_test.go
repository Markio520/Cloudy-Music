//go:build !android

package privatecloud

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestAdminWebHTTPS(t *testing.T) {
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	client := fixture.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Timeout = 5 * time.Second
	pass := ID()
	srv, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminPasswordHash: HashAdminPassword(pass), AdminTLS: &tls.Config{Certificates: fixture.TLS.Certificates}})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	a := srv.admin
	base := "https://" + a.addr + "/admin"
	var cookie *http.Cookie
	request := func(endpoint string, values url.Values, want int, origin string) string {
		t.Helper()
		method := "GET"
		if values != nil {
			method = "POST"
		}
		req, err := http.NewRequest(method, base+endpoint, strings.NewReader(values.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("request %s got %d want %d err=%v", endpoint, res.StatusCode, want, err)
		}
		if endpoint == "/login" && want == 303 {
			if len(res.Cookies()) != 1 {
				t.Fatal("cookie missing")
			}
			cookie = res.Cookies()[0]
			if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
				t.Fatal("unsafe cookie")
			}
		}
		return string(raw)
	}
	request("/status", nil, 401, "")
	login := url.Values{"password": {pass}}
	request("/login", login, 403, "https://example.invalid")
	request("/login", login, 303, "")
	if !strings.Contains(request("/status", nil, 200, ""), "HeapBytes") {
		t.Fatal("missing status")
	}
	a.mu.Lock()
	csrf := a.sessions[cookie.Value].csrf
	a.mu.Unlock()
	form := url.Values{"csrf": {csrf}, "name": {"<fake>"}}
	request("/register-invite", form, 403, "https://example.invalid")
	reg := request("/register-invite", form, 200, "")
	if !strings.Contains(reg, srv.Base+"#register-") || !strings.Contains(reg, "data:image/png;base64,") {
		t.Fatal("missing registration link or QR")
	}
	request("/users", form, 403, "https://example.invalid")
	request("/users", form, 303, "")
	users, err := srv.Users()
	if err != nil || len(users) != 2 {
		t.Fatal("creation failed")
	}
	form.Set("id", users[1].ID)
	request("/revoke", form, 400, "")
	form.Set("mb", "-1")
	request("/quota", form, 400, "")
	form.Set("mb", "27")
	request("/quota", form, 303, "")
	if _, quota, err := srv.UserStorage(users[1].ID); err != nil || quota != 27_000_000 {
		t.Fatal("wrong quota")
	}
	if msg := request("/space", form, 200, ""); !strings.Contains(msg, "space-") || strings.Contains(msg, srv.dir) {
		t.Fatal("invalid personal backup response")
	}
	request("/disable", form, 303, "")
	request("/invite", form, 400, "")
	request("/enable", form, 303, "")
	invite := request("/invite", form, 200, "")
	if !strings.Contains(invite, "data:image/png;base64,") || !strings.Contains(invite, srv.Base+"#") {
		t.Fatal("missing QR or pairing link")
	}
	pair, err := srv.InviteUser(users[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = PairNamed(t.Context(), pair.Link, "<test-device>"); err != nil {
		t.Fatal(err)
	}
	dash := request("", nil, 200, "")
	if !strings.Contains(dash, "&lt;test-device&gt;") {
		t.Fatal("escaped device label missing")
	}
	if strings.Contains(dash, "<fake>") || !strings.Contains(dash, "&lt;fake&gt;") || strings.Contains(dash, srv.Base+"#") || strings.Contains(dash, pass) || !strings.Contains(dash, "viewport") {
		t.Fatal("unsafe dashboard")
	}
	request("/backup", form, 303, "")
	backups, err := ListBackups(srv.dir)
	if err != nil || len(backups) == 0 {
		t.Fatal("missing backup")
	}
	form.Set("id", filepath.Base(backups[0].Path))
	request("/verify", form, 200, "")
	form.Set("id", "../server.sqlite")
	request("/verify", form, 400, "")
	request("/logout", form, 303, "")
	request("/status", nil, 401, "")
	request("/login", login, 303, "")
	a.mu.Lock()
	a.sessions[cookie.Value] = adminSession{expires: time.Now().Add(-time.Minute)}
	a.mu.Unlock()
	request("/status", nil, 401, "")
}

func TestSafeAdminReturn(t *testing.T) {
	allowed := []string{
		"/admin",
		"/admin#users",
		"/admin#approvals",
		"/admin#defaults",
		"/admin#packages",
		"/admin#backups",
		"/admin/backups/1",
		"/admin/backups/42",
	}
	for _, in := range allowed {
		if got := safeAdminReturn(in); got != in {
			t.Fatalf("safeAdminReturn(%q) = %q, want %q", in, got, in)
		}
	}
	rejected := []string{
		"",
		"https://evil.example/admin",
		"//evil.example/admin",
		"/admin?x=1",
		"/admin#other",
		"/admin/backups/0",
		"/admin/backups/-1",
		"/admin/backups/01",
		"/admin/backups/2?x=1",
		"/admin/backups/2#backups",
		"/admin/backups/2/extra",
		"/admin/backups/../users",
		"/admin/users",
		`/\evil.example`,
	}
	for _, in := range rejected {
		if got := safeAdminReturn(in); got != "/admin" {
			t.Fatalf("safeAdminReturn(%q) = %q, want /admin", in, got)
		}
	}
}

func TestAdminErrorContextAndUploadHTML(t *testing.T) {
	pass := ID()
	srv, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminPasswordHash: HashAdminPassword(pass)})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	base := "http://" + srv.admin.addr + "/admin"
	loginRes, err := client.PostForm(base+"/login", url.Values{"password": {pass}})
	if err != nil || loginRes.StatusCode != 303 || len(loginRes.Cookies()) != 1 {
		t.Fatalf("login failed: res=%v err=%v", loginRes, err)
	}
	loginRes.Body.Close()
	cookie := loginRes.Cookies()[0]
	srv.admin.mu.Lock()
	csrf := srv.admin.sessions[cookie.Value].csrf
	srv.admin.mu.Unlock()

	post := func(endpoint string, values url.Values, want int) string {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+endpoint, strings.NewReader(values.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("POST %s got %d want %d err=%v", endpoint, res.StatusCode, want, err)
		}
		return string(b)
	}

	// Quota error preserves #users return and offers retry link.
	quotaErr := post("/quota", url.Values{"csrf": {csrf}, "id": {"admin"}, "mb": {"-5"}, "return": {"/admin#users"}}, 400)
	if !strings.Contains(quotaErr, `href="/admin#users">返回重试</a>`) || !strings.Contains(quotaErr, `href="/admin">返回管理页</a>`) {
		t.Fatalf("quota error missing safe return/retry link: %s", quotaErr)
	}

	// Untrusted open-redirect/query return is clamped to /admin.
	tampered := post("/quota", url.Values{"csrf": {csrf}, "id": {"admin"}, "mb": {"-5"}, "return": {"https://evil.example/?x=1"}}, 400)
	if strings.Contains(tampered, "evil.example") || !strings.Contains(tampered, `href="/admin">返回重试</a>`) {
		t.Fatalf("tampered return not sanitized: %s", tampered)
	}

	// Review for nonexistent package returns 404 HTML.
	missingReview := post("/review", url.Values{"csrf": {csrf}, "action": {"packages/delete"}, "id": {"demo-pack"}, "return": {"/admin#packages"}}, 404)
	if !strings.Contains(missingReview, "<h1>操作未完成</h1>") || !strings.Contains(missingReview, `href="/admin#packages">返回重试</a>`) {
		t.Fatalf("missing package review did not return 404 HTML: %s", missingReview)
	}

	// Stage a valid signed package so review succeeds and preserves #packages return context.
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	demoPack, err := sourcepack.Sign([]byte(`{"format":1,"id":"demo-pack","version":"1.0.0","minClient":"1.0.0","origin":"https://lib.example","permissions":["network"],"source":{"type":"http","name":"Demo","endpoint":"https://lib.example/resolve"}}`), priv)
	if err != nil {
		t.Fatal(err)
	}
	packPath := filepath.Join(srv.PackageDir(), "demo-pack.cloudysource")
	if err := os.WriteFile(packPath, demoPack, 0600); err != nil {
		t.Fatal(err)
	}
	review := post("/review", url.Values{"csrf": {csrf}, "action": {"packages/delete"}, "id": {"demo-pack"}, "return": {"/admin#packages"}}, 200)
	if !strings.Contains(review, `<a href="/admin#packages">取消</a>`) || !strings.Contains(review, `name="return" value="/admin#packages"`) {
		t.Fatalf("review did not preserve #packages return: %s", review)
	}

	// Removing the file directly on disk evicts stale pkgCache entry on next listing.
	if err := os.Remove(packPath); err != nil {
		t.Fatal(err)
	}
	ids, err := srv.listValidPackageIDs()
	if err != nil || len(ids) != 0 {
		t.Fatalf("expected empty package list after removal, got %v err=%v", ids, err)
	}
	srv.pkgMu.Lock()
	_, stillCached := srv.pkgCache["demo-pack.cloudysource"]
	srv.pkgMu.Unlock()
	if stillCached {
		t.Fatal("stale pkgCache entry was not evicted after file deletion")
	}

	// Upload error renders HTML adminError with #packages return instead of raw text.
	boundary := "cloudytestboundary"
	body := "--" + boundary + "\r\n" +
		`Content-Disposition: form-data; name="csrf"` + "\r\n\r\n" + csrf + "\r\n" +
		"--" + boundary + "\r\n" +
		`Content-Disposition: form-data; name="return"` + "\r\n\r\n/admin#packages\r\n" +
		"--" + boundary + "\r\n" +
		`Content-Disposition: form-data; name="pack"; filename="bad.cloudysource"` + "\r\n\r\nnot-a-valid-pack\r\n" +
		"--" + boundary + "--\r\n"
	req, err := http.NewRequest(http.MethodPost, base+"/packages/upload", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	req.AddCookie(cookie)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	uploadErr := string(raw)
	if res.StatusCode != 400 || !strings.Contains(uploadErr, "<h1>操作未完成</h1>") || !strings.Contains(uploadErr, `href="/admin#packages">返回重试</a>`) {
		t.Fatalf("upload error not rendered via adminError: status=%d body=%s", res.StatusCode, uploadErr)
	}

	// Oversized multipart upload (> 1 MiB + 4 KiB) renders HTML adminError with exact size message.
	var big bytes.Buffer
	big.WriteString("--" + boundary + "\r\n")
	big.WriteString(`Content-Disposition: form-data; name="csrf"` + "\r\n\r\n" + csrf + "\r\n")
	big.WriteString("--" + boundary + "\r\n")
	big.WriteString(`Content-Disposition: form-data; name="pack"; filename="huge.cloudysource"` + "\r\n\r\n")
	big.Write(bytes.Repeat([]byte("x"), sourcepack.MaxSize+8192))
	big.WriteString("\r\n--" + boundary + "--\r\n")
	bigReq, err := http.NewRequest(http.MethodPost, base+"/packages/upload", &big)
	if err != nil {
		t.Fatal(err)
	}
	bigReq.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	bigReq.AddCookie(cookie)
	bigRes, err := client.Do(bigReq)
	if err != nil {
		t.Fatal(err)
	}
	bigRaw, _ := io.ReadAll(bigRes.Body)
	bigRes.Body.Close()
	bigErr := string(bigRaw)
	if bigRes.StatusCode != 400 || !strings.Contains(bigErr, "<h1>操作未完成</h1>") || !strings.Contains(bigErr, "音源包超过 1 MiB") || !strings.Contains(bigErr, `href="/admin#packages">返回重试</a>`) {
		t.Fatalf("oversized multipart upload not rendered via adminError: status=%d body=%s", bigRes.StatusCode, bigErr)
	}

	// Uppercase hex device hash is rejected in both /review and /revoke.
	upperHash := strings.Repeat("AB", 32)
	post("/review", url.Values{"csrf": {csrf}, "action": {"revoke"}, "hash": {upperHash}}, 400)
	post("/revoke", url.Values{"csrf": {csrf}, "hash": {upperHash}}, 400)

	// Out-of-range backup page renders HTML 404 with #backups link.
	oomReq, _ := http.NewRequest(http.MethodGet, base+"/backups/99", nil)
	oomReq.AddCookie(cookie)
	oomRes, err := client.Do(oomReq)
	if err != nil {
		t.Fatal(err)
	}
	oomRaw, _ := io.ReadAll(oomRes.Body)
	oomRes.Body.Close()
	if oomRes.StatusCode != 404 || !strings.Contains(string(oomRaw), "<h1>操作未完成</h1>") || !strings.Contains(string(oomRaw), `href="/admin#backups"`) {
		t.Fatalf("out-of-range backup page not HTML 404: status=%d body=%s", oomRes.StatusCode, oomRaw)
	}

	// Trailing '?' (ForceQuery) is rejected with 403.
	fqReq, _ := http.NewRequest(http.MethodGet, base+"?", nil)
	fqReq.AddCookie(cookie)
	fqRes, err := client.Do(fqReq)
	if err != nil {
		t.Fatal(err)
	}
	fqRes.Body.Close()
	if fqRes.StatusCode != 403 {
		t.Fatalf("ForceQuery expected 403, got %d", fqRes.StatusCode)
	}
}

func TestAdminLoopbackHostAndHelpers(t *testing.T) {
	for _, host := range []string{"localhost", "LOCALHOST", "localhost:19764", "127.0.0.1", "127.0.0.1:8080", "[::1]", "[::1]:19764"} {
		if !isLoopbackHost(host) {
			t.Fatalf("expected loopback host %q to be allowed", host)
		}
	}
	for _, host := range []string{"", "example.com", "example.com:80", "localhost.evil.com", "127.0.0.2:80"} {
		if isLoopbackHost(host) {
			t.Fatalf("expected non-loopback host %q to be rejected", host)
		}
	}
	if n, ok := parseQuotaMB(" 12.5 "); !ok || n != 12_500_000 {
		t.Fatalf("parseQuotaMB trimmed failed: n=%d ok=%t", n, ok)
	}
	// Empty message on login omits empty alert paragraph.
	w := httptest.NewRecorder()
	(&adminServer{}).renderLogin(w, httptest.NewRequest("GET", "/admin", nil), "")
	if strings.Contains(w.Body.String(), `role="alert"`) {
		t.Fatal("renderLogin with empty message rendered empty alert")
	}
}

func TestAdminWebFamilyAuthConsole(t *testing.T) {
	pass := ID()
	srv, err := StartWithOptions(Options{
		Dir:               t.TempDir(),
		Addr:              "127.0.0.1:0",
		AdminAddr:         "127.0.0.1:0",
		AdminPasswordHash: HashAdminPassword(pass),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	base := "http://" + srv.admin.addr + "/admin"
	loginRes, err := client.PostForm(base+"/login", url.Values{"password": {pass}})
	if err != nil || loginRes.StatusCode != 303 || len(loginRes.Cookies()) != 1 {
		t.Fatalf("login failed: res=%v err=%v", loginRes, err)
	}
	loginRes.Body.Close()
	cookie := loginRes.Cookies()[0]
	srv.admin.mu.Lock()
	csrf := srv.admin.sessions[cookie.Value].csrf
	srv.admin.mu.Unlock()

	reqHTML := func(method, endpoint string, values url.Values, want int) (string, *http.Response) {
		t.Helper()
		var body io.Reader
		if values != nil {
			body = strings.NewReader(values.Encode())
		}
		req, err := http.NewRequest(method, base+endpoint, body)
		if err != nil {
			t.Fatal(err)
		}
		if values != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.AddCookie(cookie)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s got %d want %d err=%v body=%s", method, endpoint, res.StatusCode, want, err, string(raw))
		}
		return string(raw), res
	}

	// 1. /admin/invite-member renders QR, 6-digit code, link, preset name, limit, and mode.
	invHTML, _ := reqHTML(http.MethodPost, "/invite-member", url.Values{
		"csrf":         {csrf},
		"nickname":     {"小明"},
		"device_limit": {"2"},
		"invite_mode":  {"password"},
		"return":       {"/admin#users"},
	}, 200)
	for _, want := range []string{"<h1>邀请新成员</h1>", "小明", "设备上限 2 台", "可设登录密码", srv.Base + "#register-", "data:image/png;base64,", `href="/admin#users">返回用户列表</a>`} {
		if !strings.Contains(invHTML, want) {
			t.Fatalf("invite-member missing %q in HTML: %s", want, invHTML)
		}
	}
	// Verify 6-digit short code is rendered inside pair-code-box strong tag.
	codeStart := strings.Index(invHTML, "短期邀请码 <strong>")
	if codeStart < 0 {
		t.Fatalf("invite-member missing short code box: %s", invHTML)
	}
	codeStr := invHTML[codeStart+len("短期邀请码 <strong>"):]
	codeEnd := strings.Index(codeStr, "</strong>")
	if codeEnd != 6 {
		t.Fatalf("expected 6-digit short code, got %q", codeStr[:max(0, codeEnd)])
	}
	shortInviteCode := codeStr[:codeEnd]

	// Redeem invite with first device, then set initial password so member has username + password.
	pairRes, err := PairDetailed(t.Context(), srv.Base+"#"+shortInviteCode, "书房电脑", "Windows 11")
	if err != nil {
		t.Fatalf("PairDetailed member invite failed: %v", err)
	}
	if !pairRes.FirstJoin || !pairRes.CanSetPassword {
		t.Fatalf("unexpected PairResult: %+v", pairRes)
	}
	if err := pairRes.Device.SetInitialPassword(t.Context(), "xiaoming", "MySecretPass#1", "小明"); err != nil {
		t.Fatalf("SetInitialPassword failed: %v", err)
	}

	// Find 小明 user ID and add a 2nd device via admin invite.
	users, err := srv.Users()
	if err != nil || len(users) != 2 {
		t.Fatalf("Users() = %v, err=%v", users, err)
	}
	memberID := users[1].ID
	p2, err := srv.InviteUser(memberID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PairDetailed(t.Context(), p2.Link, "随身手机", "Android"); err != nil {
		t.Fatalf("2nd device pair failed: %v", err)
	}

	// 2. /admin/user-policy: lower device limit from 2 -> 1 (downgrade protection must keep both devices & render warning).
	_, polRes := reqHTML(http.MethodPost, "/user-policy", url.Values{
		"csrf":              {csrf},
		"id":                {memberID},
		"device_limit":      {"1"},
		"approval_mode":     {ApprovalAdmin},
		"allow_self_remove": {"1"},
		"allow_password":    {"1"},
		"return":            {"/admin#users"},
	}, 303)
	if loc := polRes.Header.Get("Location"); loc != "/admin#users" {
		t.Fatalf("user-policy redirect = %q, want /admin#users", loc)
	}
	pol, err := srv.UserPolicyOf(memberID)
	if err != nil || pol.DeviceLimit != 1 || pol.ApprovalMode != ApprovalAdmin || !pol.AllowSelfRemove || !pol.AllowPassword {
		t.Fatalf("unexpected policy after update: %+v err=%v", pol, err)
	}
	devs, err := srv.UserDevices(memberID)
	if err != nil || len(devs) != 2 {
		t.Fatalf("downgrade protection must preserve existing 2 devices, got %d err=%v", len(devs), err)
	}
	dash, _ := reqHTML(http.MethodGet, "", nil, 200)
	if strings.Contains(dash, "普通成员") {
		t.Fatal("dashboard must NEVER render 普通成员 label")
	}
	if strings.Contains(strings.ToLower(dash), "<script") {
		t.Fatal("dashboard must remain strictly zero-JS")
	}
	for _, want := range []string{
		"已授权 2 / 1 台",
		"当前已授权 2 台，高于上限 1 台。现有设备已保留，系统将阻止新增授权，可在下方手动撤销。",
		"xiaoming",
		"书房电脑",
		"Windows 11",
		"随身手机",
		"Android",
		`href="#approvals"`,
		`href="#defaults"`,
	} {
		if !strings.Contains(dash, want) {
			t.Fatalf("dashboard missing %q", want)
		}
	}

	// 3. /admin/defaults: update defaults, keep public registration off, reject tampered public_registration=1.
	_, defRes := reqHTML(http.MethodPost, "/defaults", url.Values{
		"csrf":                      {csrf},
		"default_device_limit":      {"3"},
		"default_approval_mode":     {ApprovalAdmin},
		"default_allow_self_remove": {"1"},
		"return":                    {"/admin#defaults"},
	}, 303)
	if loc := defRes.Header.Get("Location"); loc != "/admin#defaults" {
		t.Fatalf("defaults redirect = %q, want /admin#defaults", loc)
	}
	defs, err := srv.ServerDefaults()
	if err != nil || defs.PublicRegistration || defs.DefaultDeviceLimit != 3 || defs.DefaultApprovalMode != ApprovalAdmin || !defs.DefaultAllowSelfRemove || defs.DefaultAllowPassword {
		t.Fatalf("unexpected ServerDefaults: %+v err=%v", defs, err)
	}
	dashAfterDef, _ := reqHTML(http.MethodGet, "", nil, 200)
	if !strings.Contains(dashAfterDef, "已保存新成员默认策略（不影响已有成员）") || !strings.Contains(dashAfterDef, "已关闭（仅管理员邀请）") {
		t.Fatalf("defaults flash or static closed label missing")
	}
	// Tampering public_registration=1 must fail with 400 and leave public_registration false.
	reqHTML(http.MethodPost, "/defaults", url.Values{
		"csrf":                  {csrf},
		"public_registration":   {"1"},
		"default_device_limit":  {"2"},
		"default_approval_mode": {ApprovalDevice},
	}, 400)
	if dCheck, err := srv.ServerDefaults(); err != nil || dCheck.PublicRegistration {
		t.Fatalf("public registration must stay off: %+v err=%v", dCheck, err)
	}

	// 4. Quota increase approval (/admin/approval/approve) & Device auth approval (/admin/approval/approve and /reject).
	qReq, err := pairRes.Device.RequestQuotaIncrease(t.Context(), 3, "新买了一台平板")
	if err != nil {
		t.Fatalf("RequestQuotaIncrease failed: %v", err)
	}
	dashPending, _ := reqHTML(http.MethodGet, "", nil, 200)
	for _, want := range []string{"审批 (1)", "申请提高设备上限 · 1 台 → 3 台", "新买了一台平板"} {
		if !strings.Contains(dashPending, want) {
			t.Fatalf("pending quota approval missing %q", want)
		}
	}
	_, appRes := reqHTML(http.MethodPost, "/approval/approve", url.Values{
		"csrf":   {csrf},
		"id":     {qReq.ID},
		"return": {"/admin#approvals"},
	}, 303)
	if loc := appRes.Header.Get("Location"); loc != "/admin#approvals" {
		t.Fatalf("approval approve redirect = %q, want /admin#approvals", loc)
	}
	if pol2, err := srv.UserPolicyOf(memberID); err != nil || pol2.DeviceLimit != 3 {
		t.Fatalf("expected limit raised to 3 after quota approval, got %+v err=%v", pol2, err)
	}

	// Now login from a 3rd device under ApprovalAdmin -> creates pending device_auth request.
	_, err = LoginDetailed(t.Context(), srv.Base, "xiaoming", "MySecretPass#1", "客厅平板", "iPadOS")
	var pendingErr *PendingApprovalError
	if err == nil || !strings.Contains(err.Error(), "管理员审批") {
		t.Fatalf("expected admin pending approval error, got %v", err)
	}
	if !asPendingApproval(err, &pendingErr) {
		t.Fatalf("expected *PendingApprovalError, got %T", err)
	}
	dashDevPending, _ := reqHTML(http.MethodGet, "", nil, 200)
	if !strings.Contains(dashDevPending, "申请添加设备 · 客厅平板 (iPadOS)") {
		t.Fatalf("pending device_auth approval missing in dashboard")
	}
	// Reject this device_auth request via /admin/approval/reject.
	reqHTML(http.MethodPost, "/approval/reject", url.Values{
		"csrf":   {csrf},
		"id":     {pendingErr.ApprovalID},
		"return": {"/admin#approvals"},
	}, 303)
	poll1, err := PollDeviceApproval(t.Context(), srv.Base, pendingErr.PollToken)
	if err != nil || poll1.Status != ApprovalStatusRejected {
		t.Fatalf("expected rejected poll status, got %+v err=%v", poll1, err)
	}

	// Submit another device_auth and approve it via /admin/approval/approve.
	_, err = LoginDetailed(t.Context(), srv.Base, "xiaoming", "MySecretPass#1", "卧室笔记本", "macOS")
	var pendingErr2 *PendingApprovalError
	if !asPendingApproval(err, &pendingErr2) {
		t.Fatalf("expected 2nd *PendingApprovalError, got %v", err)
	}
	reqHTML(http.MethodPost, "/approval/approve", url.Values{
		"csrf":   {csrf},
		"id":     {pendingErr2.ApprovalID},
		"return": {"/admin#approvals"},
	}, 303)
	poll2, err := PollDeviceApproval(t.Context(), srv.Base, pendingErr2.PollToken)
	if err != nil || poll2.Status != ApprovalStatusApproved || poll2.Token == "" {
		t.Fatalf("expected approved device grant, got %+v err=%v", poll2, err)
	}

	// 5. /admin/reset-password renders RST-XXXXXX, QR, #reset- link, and works end-to-end.
	rstHTML, _ := reqHTML(http.MethodPost, "/reset-password", url.Values{
		"csrf":   {csrf},
		"id":     {memberID},
		"return": {"/admin#users"},
	}, 200)
	for _, want := range []string{"<h1>重置登录密码</h1>", "小明", "RST-", srv.Base + "#reset-", "data:image/png;base64,", `href="/admin#users">返回用户列表</a>`} {
		if !strings.Contains(rstHTML, want) {
			t.Fatalf("reset-password missing %q: %s", want, rstHTML)
		}
	}
	rstIdx := strings.Index(rstHTML, "RST-")
	rstCode := rstHTML[rstIdx : rstIdx+10]
	if err := ResetPasswordWithCode(t.Context(), srv.Base, "xiaoming", rstCode, "BrandNewPass#99"); err != nil {
		t.Fatalf("ResetPasswordWithCode(%q) failed: %v", rstCode, err)
	}
}

func asPendingApproval(err error, target **PendingApprovalError) bool {
	if p, ok := err.(*PendingApprovalError); ok {
		*target = p
		return true
	}
	return false
}

func TestAdminFormatUptimeAndResourcesHelpers(t *testing.T) {
	cases := []struct {
		sec  int64
		want string
	}{
		{-5, "0 秒"},
		{0, "0 秒"},
		{42, "42 秒"},
		{60, "1 分钟"},
		{125, "2 分 5 秒"},
		{3600, "1 小时"},
		{3720, "1 小时 2 分"},
		{86400, "1 天"},
		{86400 + 7200, "1 天 2 小时"},
		{86400 + 180, "1 天 3 分"},
		{86400*2 + 3600*3 + 60*4, "2 天 3 小时 4 分"},
	}
	for _, tc := range cases {
		if got := formatUptimeCN(tc.sec); got != tc.want {
			t.Errorf("formatUptimeCN(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}

	resCases := []struct {
		raw      string
		wantCPU  string
		wantDisk string
	}{
		{"累计 CPU 1.25 秒 · 可用磁盘 128.40 GB", "1.25 秒", "128.40 GB"},
		{"累计 CPU 0.08 秒 · 可用磁盘 12.50 / 100.00 GB", "0.08 秒", "12.50 / 100.00 GB"},
		{"CPU 不可用 · 磁盘空间不可用", "不可用", "不可用"},
		{"", "不可用", "不可用"},
	}
	for _, tc := range resCases {
		cpu, disk := splitAdminResources(tc.raw)
		if cpu != tc.wantCPU || disk != tc.wantDisk {
			t.Errorf("splitAdminResources(%q) = (%q, %q), want (%q, %q)", tc.raw, cpu, disk, tc.wantCPU, tc.wantDisk)
		}
	}
}

func TestAdminWebLiquidGlassRefinements(t *testing.T) {
	// 1. Static CSS token & performance safeguards.
	for _, mustContain := range []string{
		"width: min(420px, calc(100% - 28px))",
		"--faint: rgba(60, 60, 67, 0.56)",
		"--muted: rgba(60, 60, 67, 0.72)",
		"--ok-text: #157a44",
		"--warn-text: #9a5600",
		"--danger-text: #c42b31",
		"--indigo-text: #26307a",
		"--indigo-text: #9aa4ff",
		"--accent-fill: oklch(0.55 0.20 22)",
		"prefers-reduced-transparency: reduce",
		"body::before",
		".status-dot::after",
		"grid-template-columns: repeat(3, minmax(0, 1fr))",
		"main.dash-wrap:has(#users:target)",
		".brand-text h1",
		"touch-action: manipulation",
		"input[type=checkbox][role=switch]",
		"textarea[readonly]",
	} {
		if !strings.Contains(adminHeader, mustContain) {
			t.Errorf("adminweb.html missing expected rule/token %q", mustContain)
		}
	}
	for _, mustNotContain := range []string{
		"<script",
		"background-attachment: fixed",
		"main p > strong",
		"font-weight: 500",
		"普通成员",
	} {
		if strings.Contains(strings.ToLower(adminHeader), strings.ToLower(mustNotContain)) {
			t.Errorf("adminweb.html must not contain %q", mustNotContain)
		}
	}

	// 2. Login error message renders above the form.
	w := httptest.NewRecorder()
	(&adminServer{}).renderLogin(w, httptest.NewRequest("GET", "/admin", nil), "管理员口令错误")
	loginHTML := w.Body.String()
	alertIdx := strings.Index(loginHTML, `role="alert"`)
	formIdx := strings.Index(loginHTML, `<form method="post" action="/admin/login">`)
	if alertIdx < 0 || formIdx < 0 || alertIdx > formIdx {
		t.Fatalf("login alert must appear before login form (alertIdx=%d, formIdx=%d)", alertIdx, formIdx)
	}

	// 3. Full dashboard integration checks for KPIs, switches, semantic buttons, pair-only badge, approvals, and dismissible flash.
	pass := ID()
	srv, err := StartWithOptions(Options{
		Dir:               t.TempDir(),
		Addr:              "127.0.0.1:0",
		AdminAddr:         "127.0.0.1:0",
		AdminPasswordHash: HashAdminPassword(pass),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Create a pair-only member (allow_password=false) and pair an unnamed device.
	allowPwdFalse := false
	pairOnlyInv, err := srv.InviteMember(MemberInviteOptions{
		Nickname:      "客厅音箱成员",
		AllowPassword: &allowPwdFalse,
	})
	if err != nil {
		t.Fatal(err)
	}
	pairOnlyDev, err := Pair(t.Context(), pairOnlyInv.Link)
	if err != nil {
		t.Fatal(err)
	}
	// Request a quota increase so pending approvals KPI + nav dot + emerald approve button render.
	if _, err := pairOnlyDev.RequestQuotaIncrease(t.Context(), 4, "新增书房播放器"); err != nil {
		t.Fatal(err)
	}

	// Create an idle user with quota set to verify progressbar + user-meta-foot + subtle unset-password badge.
	idleUser, err := srv.CreateUser("待启用成员")
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.SetUserQuota(idleUser.ID, 10_000_000); err != nil {
		t.Fatal(err)
	}

	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	base := "http://" + srv.admin.addr + "/admin"
	loginRes, err := client.PostForm(base+"/login", url.Values{"password": {pass}})
	if err != nil || loginRes.StatusCode != 303 || len(loginRes.Cookies()) != 1 {
		t.Fatalf("login failed: res=%v err=%v", loginRes, err)
	}
	loginRes.Body.Close()
	cookie := loginRes.Cookies()[0]
	srv.admin.mu.Lock()
	csrf := srv.admin.sessions[cookie.Value].csrf
	srv.admin.mu.Unlock()

	// Trigger a flash notice by updating defaults, then load dashboard.
	defReq, _ := http.NewRequest(http.MethodPost, base+"/defaults", strings.NewReader(url.Values{
		"csrf":                      {csrf},
		"default_device_limit":      {"2"},
		"default_approval_mode":     {ApprovalDevice},
		"default_allow_self_remove": {"1"},
		"default_allow_password":    {"1"},
	}.Encode()))
	defReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	defReq.AddCookie(cookie)
	defRes, err := client.Do(defReq)
	if err != nil || defRes.StatusCode != 303 {
		t.Fatalf("defaults post failed: res=%v err=%v", defRes, err)
	}
	defRes.Body.Close()

	dashReq, _ := http.NewRequest(http.MethodGet, base, nil)
	dashReq.AddCookie(cookie)
	dashRes, err := client.Do(dashReq)
	if err != nil || dashRes.StatusCode != 200 {
		t.Fatalf("GET /admin failed: res=%v err=%v", dashRes, err)
	}
	raw, _ := io.ReadAll(dashRes.Body)
	dashRes.Body.Close()
	dash := string(raw)

	for _, want := range []string{
		`id="flash-dismiss"`,
		`for="flash-dismiss"`,
		`class="nav-pending">审批 (1)</a>`,
		`<div class="chip"><small>Go 堆</small>`,
		`<div class="chip"><small>累计 CPU</small>`,
		`<div class="chip"><small>可用磁盘</small>`,
		`<a class="chip chip-warn" href="#approvals"><small>待审批</small><b>1 项</b></a>`,
		`class="invite-card"`,
		`<button class="primary">生成成员邀请</button>`,
		`<button class="secondary">创建用户</button>`,
		`pattern=".*\S.*"`,
		`role="switch"`,
		`inputmode="numeric"`,
		`inputmode="decimal"`,
		`step="any"`,
		`<button class="ok">允许</button>`,
		`<button class="danger">拒绝</button>`,
		`<button class="btn-accent">邀请配对</button>`,
		`<span class="badge">仅设备配对</span>`,
		`<span class="badge badge-subtle">未设登录密码</span>`,
		`未命名设备`,
		`role="progressbar"`,
		`class="user-meta-foot"`,
		`管理员审批`,
		`有效至 `,
		`class="upload-bar"`,
		`class="empty-state"`,
	} {
		if !strings.Contains(dash, want) {
			t.Errorf("dashboard missing expected markup %q", want)
		}
	}
	if strings.Contains(dash, "普通成员") || strings.Contains(strings.ToLower(dash), "<script") {
		t.Fatal("dashboard violated forbidden text or zero-JS red line")
	}
	// Invite-member card must precede secondary local user creation form.
	invIdx := strings.Index(dash, `action="/admin/invite-member"`)
	createIdx := strings.Index(dash, `action="/admin/users"`)
	if invIdx < 0 || createIdx < 0 || invIdx > createIdx {
		t.Fatalf("invite-member form must appear before secondary create-user form (invIdx=%d, createIdx=%d)", invIdx, createIdx)
	}
}
