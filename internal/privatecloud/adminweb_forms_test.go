//go:build !android

package privatecloud

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// webBrowser drives the management page the way a browser without scripts does.
type webBrowser struct {
	t      *testing.T
	srv    *Server
	pass   string
	client *http.Client
	cookie []*http.Cookie
}

func newWebBrowser(t *testing.T, opts ...func(*Options)) *webBrowser {
	t.Helper()
	b := &webBrowser{t: t, pass: ID(), client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	o := Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminPasswordHash: HashAdminPassword(b.pass)}
	for _, fn := range opts {
		fn(&o)
	}
	srv, err := StartWithOptions(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	b.srv = srv
	b.login(nil)
	return b
}

// login signs in, with extra form values, and returns where it leads.
func (b *webBrowser) login(extra url.Values) string {
	b.t.Helper()
	v := url.Values{}
	for k, x := range extra {
		v[k] = x
	}
	v.Set("password", b.pass)
	b.cookie = nil
	res, _ := b.do(http.MethodPost, "/admin/login", v)
	if res.StatusCode != 303 {
		b.t.Fatal("login failed", res.StatusCode)
	}
	b.cookie = res.Cookies()
	return res.Header.Get("Location")
}

func (b *webBrowser) do(method, path string, v url.Values) (*http.Response, string) {
	b.t.Helper()
	var body io.Reader
	if v != nil {
		body = strings.NewReader(v.Encode())
	}
	req, err := http.NewRequest(method, "http://"+b.srv.admin.addr+path, body)
	if err != nil {
		b.t.Fatal(err)
	}
	if v != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range b.cookie {
		req.AddCookie(c)
	}
	res, err := b.client.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return res, string(raw)
}

func (b *webBrowser) get(path string) string {
	b.t.Helper()
	res, body := b.do(http.MethodGet, path, nil)
	if res.StatusCode != 200 {
		b.t.Fatalf("GET %s = %d", path, res.StatusCode)
	}
	return body
}

func (b *webBrowser) post(path string, v url.Values, want int) (string, string) {
	b.t.Helper()
	res, body := b.do(http.MethodPost, path, v)
	if res.StatusCode != want {
		b.t.Fatalf("POST %s = %d, want %d\n%s", path, res.StatusCode, want, body)
	}
	return body, res.Header.Get("Location")
}

var (
	formInput = regexp.MustCompile(`<input[^>]*>`)
	inputName = regexp.MustCompile(` name="([^"]*)"`)
	inputVal  = regexp.MustCompile(` value="([^"]*)"`)
)

// form returns what a browser would submit for the first form on the page that
// posts to action and contains marker.
func (b *webBrowser) form(body, action, marker string) url.Values {
	b.t.Helper()
	for _, part := range strings.Split(body, "<form ")[1:] {
		part, _, _ = strings.Cut(part, "</form>")
		if !strings.Contains(part, `action="`+action+`"`) || !strings.Contains(part, marker) {
			continue
		}
		v := url.Values{}
		for _, in := range formInput.FindAllString(part, -1) {
			name := inputName.FindStringSubmatch(in)
			toggled := strings.Contains(in, `type="checkbox"`) || strings.Contains(in, `type="radio"`)
			if name == nil || toggled && !strings.Contains(in, " checked") {
				continue
			}
			value := ""
			if m := inputVal.FindStringSubmatch(in); m != nil {
				value = html.UnescapeString(m[1])
			}
			v.Add(name[1], value)
		}
		return v
	}
	b.t.Fatalf("no form for %s (%s)", action, marker)
	return nil
}

func (b *webBrowser) member(name string) User {
	b.t.Helper()
	u, err := b.srv.CreateUser(name)
	if err != nil {
		b.t.Fatal(err)
	}
	return u
}

// N-04: a tab opened before another change must not write its old values back.
func TestAdminStalePolicyFormIsRefused(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("小明")
	base := UserPolicy{DeviceLimit: 5, ApprovalMode: ApprovalDevice, AllowSelfRemove: true, AllowPassword: true}
	if err := b.srv.SetUserPolicy(u.ID, base); err != nil {
		t.Fatal(err)
	}
	page := "/admin/members/" + u.ID
	stale := b.form(b.get(page), "/admin/user-policy", "")

	// The other tab lowers the limit; this one only flips a switch.
	base.DeviceLimit = 3
	if err := b.srv.SetUserPolicy(u.ID, base); err != nil {
		t.Fatal(err)
	}
	stale.Del("allow_self_remove")
	body, _ := b.post("/admin/user-policy", stale, http.StatusConflict)
	if !strings.Contains(body, "刚在别处改过") || !strings.Contains(body, `name="device_limit" min="0" max="1000" value="3"`) {
		t.Fatal("conflict must be explained over the current values")
	}
	if got, _ := b.srv.UserPolicyOf(u.ID); got != base {
		t.Fatalf("stale form wrote %+v", got)
	}
	// Saving again from the redrawn page works.
	fresh := b.form(body, "/admin/user-policy", "")
	fresh.Del("allow_self_remove")
	b.post("/admin/user-policy", fresh, 303)
	base.AllowSelfRemove = false
	if got, _ := b.srv.UserPolicyOf(u.ID); got != base {
		t.Fatalf("saved %+v, want %+v", got, base)
	}

	// The same for the new member defaults.
	stale = b.form(b.get("/admin/defaults"), "/admin/defaults", "")
	d, err := b.srv.ServerDefaults()
	if err != nil {
		t.Fatal(err)
	}
	d.DefaultAllowPassword = false
	if err := b.srv.SetServerDefaults(d); err != nil {
		t.Fatal(err)
	}
	stale.Set("default_device_limit", "7")
	b.post("/admin/defaults", stale, http.StatusConflict)
	if got, _ := b.srv.ServerDefaults(); got != d {
		t.Fatalf("stale defaults wrote %+v", got)
	}
}

// N-04: the local control channel writes only what the manager changed, while
// the form without the original values keeps replacing the whole policy.
func TestLocalControlPolicyChange(t *testing.T) {
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, err := s.CreateUser("小红")
	if err != nil {
		t.Fatal(err)
	}
	seen := UserPolicy{DeviceLimit: 2, ApprovalMode: ApprovalDevice, AllowSelfRemove: true, AllowPassword: true}
	if err := s.SetUserPolicy(u.ID, seen); err != nil {
		t.Fatal(err)
	}
	if _, err := s.IssuePasswordReset(u.ID); err != nil {
		t.Fatal(err)
	}
	check := func(want UserPolicy) {
		t.Helper()
		if got, err := s.UserPolicyOf(u.ID); err != nil || got != want {
			t.Fatalf("policy = %+v (%v), want %+v", got, err, want)
		}
	}

	// Password sign-in is turned off elsewhere; the window still shows it on.
	closed := seen
	closed.AllowPassword = false
	if ok, err := LocalChangeUserPolicy(dir, u.ID, seen, closed); !ok || err != nil {
		t.Fatal(ok, err)
	}
	check(closed)
	s.accounts.invitations.Lock()
	left := len(s.accounts.resets)
	s.accounts.invitations.Unlock()
	if left != 0 {
		t.Fatal("reset code survived turning password sign-in off")
	}
	next := seen
	next.AllowSelfRemove = false
	if ok, err := LocalChangeUserPolicy(dir, u.ID, seen, next); !ok || err != nil {
		t.Fatal(ok, err)
	}
	closed.AllowSelfRemove = false
	check(closed)

	// The very field being edited was changed meanwhile.
	if err := s.SetUserPolicy(u.ID, UserPolicy{DeviceLimit: 9, ApprovalMode: ApprovalDevice}); err != nil {
		t.Fatal(err)
	}
	next = seen
	next.DeviceLimit = 4
	if ok, err := LocalChangeUserPolicy(dir, u.ID, seen, next); !ok || err == nil || err.Error() != ErrPolicyChanged.Error() {
		t.Fatal("expected a conflict", ok, err)
	}
	check(UserPolicy{DeviceLimit: 9, ApprovalMode: ApprovalDevice})
	if _, err := LocalChangeUserPolicy(dir, "missing", seen, next); err == nil || err.Error() != "找不到指定成员" {
		t.Fatal("missing member", err)
	}

	// Older managers send the whole policy and nothing else.
	if ok, err := LocalSetUserPolicy(dir, u.ID, seen); !ok || err != nil {
		t.Fatal(ok, err)
	}
	check(seen)

	was, err := s.ServerDefaults()
	if err != nil {
		t.Fatal(err)
	}
	other := was
	other.DefaultAllowPassword = !was.DefaultAllowPassword
	if ok, err := LocalSetServerDefaults(dir, other); !ok || err != nil {
		t.Fatal(ok, err)
	}
	mine := was
	mine.DefaultDeviceLimit = 6
	if ok, err := LocalChangeServerDefaults(dir, was, mine); !ok || err != nil {
		t.Fatal(ok, err)
	}
	other.DefaultDeviceLimit = 6
	if got, _ := s.ServerDefaults(); got != other {
		t.Fatalf("defaults = %+v, want %+v", got, other)
	}
}

func wantIn(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// openDialog is the dialog the server drew open over the page.
func openDialog(t *testing.T, body string) string {
	t.Helper()
	_, dialog, ok := strings.Cut(body, `<div class="veil">`)
	if !ok {
		t.Fatal("no open dialog")
	}
	return dialog
}

// WEB-03: an expired session says what was lost and leads back afterwards.
func TestAdminExpiredSessionExplainsAndReturns(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("小明")
	page := "/admin/members/" + u.ID
	form := b.form(b.get(page), "/admin/user-policy", "")
	b.cookie = nil
	body, _ := b.post("/admin/user-policy", form, 401)
	wantIn(t, body, "登录已过期，刚才的操作没有完成", `name="return" value="`+page+`"`)
	if got := b.login(b.form(body, "/admin/login", "")); got != page {
		t.Fatalf("signed in to %s", got)
	}
	b.cookie = nil
	for path, want := range map[string]string{"/admin/backups": "/admin/backups", "/admin/space": "/admin/members", page + "/disable": page, "/admin/nothing": "/admin"} {
		res, body := b.do(http.MethodGet, path, nil)
		if res.StatusCode != 401 || strings.Contains(body, "已过期") {
			t.Fatal("unexpected sign-in page", path, res.StatusCode)
		}
		if got := b.login(b.form(body, "/admin/login", "")); got != want {
			t.Fatalf("%s led to %s, want %s", path, got, want)
		}
		b.cookie = nil
	}
	if got := b.login(url.Values{"return": {"https://evil.example/"}}); got != "/admin" {
		t.Fatal("unsafe return", got)
	}
}

// WEB-04: a refused form comes back open, with what was entered and why.
func TestAdminRefusedDialogKeepsInput(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("小明")
	form := b.form(b.get("/admin/members"), "/admin/users", "")
	form.Set("name", "小明")
	body, _ := b.post("/admin/users", form, 400)
	wantIn(t, openDialog(t, body), "手动创建成员", `value="小明"`, "用户名是否重复", `href="/admin/members">取消</a>`)

	page := "/admin/members/" + u.ID
	form = b.form(b.get(page), "/admin/quota", "")
	for in, reason := range map[string]string{"1e3": "最多保留六位小数", "1.1234567": "最多保留六位小数", "99999999999999": "上限最大为 104857600 MB", "104857600.000001": "上限最大为 104857600 MB"} {
		form.Set("mb", in)
		body, _ = b.post("/admin/quota", form, 400)
		dialog := openDialog(t, body)
		wantIn(t, dialog, `value="`+in+`"`, reason)
		if again := b.form(dialog, "/admin/quota", ""); again.Get("id") != u.ID || again.Get("return") != page {
			t.Fatal("the redrawn form lost its target", again)
		}
	}
	form.Set("mb", "104857600")
	b.post("/admin/quota", form, 303)

	form = b.form(b.get("/admin/members"), "/admin/invite-member", "")
	form.Set("nickname", "<家人>")
	form.Set("device_limit", "5000")
	form.Set("invite_mode", "pairOnly")
	body, _ = b.post("/admin/invite-member", form, 400)
	wantIn(t, openDialog(t, body), `value="&lt;家人&gt;"`, `value="5000"`, `value="pairOnly" checked`, "0（不限）到 1000")
}

// WEB-05: reloading a result page repeats nothing.
func TestAdminReloadedResultIsNotRepeated(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("小明")
	page := "/admin/members/" + u.ID
	for _, action := range []string{"/admin/invite", "/admin/reset-password", "/admin/invite-member"} {
		form := b.form(b.get(page), action, "")
		first, _ := b.post(action, form, 200)
		link := html.UnescapeString(regexp.MustCompile(`<div class="link">.*?<span>([^<]*)</span>`).FindStringSubmatch(first)[1])
		body, _ := b.post(action, form, 409)
		if strings.Contains(body, `<div class="link">`) {
			t.Fatal("reload issued another code", action)
		}
		wantIn(t, openDialog(t, body), "没有生成新码")
		if action == "/admin/invite" {
			if _, err := Pair(t.Context(), link); err != nil {
				t.Fatal("the first code no longer works", err)
			}
		}
		// The page behind offers a form that works again.
		b.post(action, b.form(body, action, ""), 200)
	}
	form := b.form(b.get(page), "/admin/space", "")
	b.post("/admin/space", form, 200)
	b.post("/admin/space", form, 409)
	files, err := filepath.Glob(filepath.Join(b.srv.dir, "space-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("personal backup repeated", files, err)
	}
	// A refused submission may be sent again.
	form = b.form(b.get(page), "/admin/invite-member", "")
	form.Set("device_limit", "5000")
	b.post("/admin/invite-member", form, 400)
	form.Set("device_limit", "1")
	b.post("/admin/invite-member", form, 200)
}

// WEB-06, WEB-20: confirmations and search results are pages of their own.
func TestAdminConfirmAndSearchCanBeRevisited(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("小明")
	p, err := b.srv.InviteUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PairDetailed(t.Context(), p.Link, "平板", "Android"); err != nil {
		t.Fatal(err)
	}
	page := "/admin/members/" + u.ID
	body := b.get(page)
	wantIn(t, body, "<title>小明 · 成员 · Cloudy Server</title>", `href="`+page+`/disable"`)
	remove := regexp.MustCompile(`href="(` + page + `/remove/[0-9a-f]{64})"`).FindStringSubmatch(body)
	if remove == nil {
		t.Fatal("no removal link")
	}
	for _, c := range []struct{ path, action, title, detail string }{
		{remove[1], "/admin/revoke", "移除「平板」？", "小明 · Android · 刚刚在线"},
		{page + "/disable", "/admin/disable", "停用小明？", "数据保留"},
	} {
		dialog := openDialog(t, b.get(c.path))
		wantIn(t, dialog, c.title, c.detail, `href="`+page+`">取消</a>`, `tabindex="-1" autofocus`)
		if devices, _ := b.srv.UserDevices(u.ID); c.action == "/admin/revoke" && len(devices) != 1 {
			t.Fatal("showing the question removed the device")
		}
		if _, to := b.post(c.action, b.form(dialog, c.action, ""), 303); to != page {
			t.Fatal("returned to", to)
		}
		// Going back asks for the same address again.
		if res, _ := b.do(http.MethodGet, c.path, nil); res.StatusCode != 303 || res.Header.Get("Location") != page {
			t.Fatal("stale confirmation", res.StatusCode, res.Header.Get("Location"))
		}
	}

	form := b.form(b.get("/admin/members"), "/admin/search", "")
	form.Set("q", "小明")
	if _, to := b.post("/admin/search", form, 303); to != "/admin/search" {
		t.Fatal("search led to", to)
	}
	for range 2 {
		wantIn(t, b.get("/admin/search"), `value="小明"`, `href="`+page+`"`)
	}
	for path, want := range map[string]string{"/admin/users": "/admin/members", "/admin/invite": "/admin/members", "/admin/verify": "/admin/backups", "/admin/packages/upload": "/admin/sources", "/admin/security/totp/begin": "/admin/security", "/admin/review": "/admin"} {
		if res, _ := b.do(http.MethodGet, path, nil); res.StatusCode != 303 || res.Header.Get("Location") != want {
			t.Fatal(path, res.StatusCode, res.Header.Get("Location"))
		}
	}
}

// WEB-07: phones have the search too, sign-in names match, and a result that
// was cut off says so.
func TestAdminSearchOnPhonesAndLimit(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("logname")
	if _, err := b.srv.db.Exec("UPDATE user_policies SET nickname='爷爷' WHERE owner=?", u.ID); err != nil {
		t.Fatal(err)
	}
	_, phone, _ := strings.Cut(b.get("/admin/members"), `<div class="page only-m">`)
	phone, _, _ = strings.Cut(phone, `<div class="split only-d">`)
	form := b.form(phone, "/admin/search", "")
	search := func(q string) string {
		form.Set("q", q)
		b.post("/admin/search", form, 303)
		return b.get("/admin/search")
	}
	found := search("LOGNAME")
	_, phone, _ = strings.Cut(found, `<div class="page only-m">`)
	phone, _, _ = strings.Cut(phone, `<div class="split only-d">`)
	wantIn(t, phone, "爷爷", `href="/admin/members/`+u.ID+`"`)
	if strings.Contains(found, "请缩小范围") {
		t.Fatal("complete result announced as cut off")
	}
	wantIn(t, search("没有这个人"), "没有匹配的成员")
	for i := range 101 {
		b.member(fmt.Sprintf("家人%03d", i))
	}
	found = search("家人")
	wantIn(t, found, "只显示前 100 位，请缩小范围", "家人099")
	if strings.Contains(found, "家人100") {
		t.Fatal("more than the limit shown")
	}
}

func TestAdminMemberPageReclaimsBeforeFirstRender(t *testing.T) {
	b := newWebBrowser(t)
	d, info := addMember(t, b.srv, "reserved", MemberInviteOptions{ApprovalMode: ApprovalDevice})
	var pending *PendingApprovalError
	if _, err := Login(t.Context(), b.srv.Base, "reserved", "right-pass", "未领取设备"); !errors.As(err, &pending) {
		t.Fatal(err)
	}
	if err := d.ResolveDeviceApproval(t.Context(), pending.ApprovalID, true); err != nil {
		t.Fatal(err)
	}
	page := adminMemberPrefix + info.UserID
	wantIn(t, b.get(page), "未领取设备", "2 / 2")
	if _, err := b.srv.db.Exec("UPDATE approval_requests SET resolved_at=? WHERE id=?", time.Now().Unix()-approvedTokenTTLSec-1, pending.ApprovalID); err != nil {
		t.Fatal(err)
	}
	body := b.get(page)
	if strings.Contains(body, "未领取设备") || !strings.Contains(body, "1 / 2") {
		t.Fatal("expired reservation still visible on first refresh")
	}
}

// WEB-13: handling a request on the overview stays on the overview.
func TestAdminApprovalReturnsToOverview(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("小明")
	p, err := b.srv.InviteUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), p.Link)
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range map[string]string{"/admin": "/admin", "/admin/approvals": "/admin/approvals"} {
		if _, err := dev.RequestQuotaIncrease(t.Context(), 9, "理由"); err != nil {
			t.Fatal(err)
		}
		if _, to := b.post("/admin/approval/reject", b.form(b.get(page), "/admin/approval/reject", ""), 303); to != want {
			t.Fatalf("from %s to %s", page, to)
		}
	}
}

// WEB-14: messages name the actual cause, next to the field.
func TestAdminSecurityMessages(t *testing.T) {
	b := newWebBrowser(t)
	form := b.form(b.get("/admin/security"), "/admin/security/totp/begin", "")
	form.Set("password", "wrong")
	body, _ := b.post("/admin/security/totp/begin", form, 403)
	dialog := openDialog(t, body)
	wantIn(t, dialog, "开启二次验证", "密码错误", `name="password"`)
	if strings.Contains(dialog, "验证码错误") {
		t.Fatal("asks about a code that was not requested")
	}
	form.Set("password", b.pass)
	body, _ = b.post("/admin/security/totp/begin", form, 200)
	enroll := b.form(body, "/admin/security/totp/confirm", "")
	b.srv.admin.mu.Lock()
	secret := b.srv.admin.pending.secret
	b.srv.admin.mu.Unlock()
	enroll.Set("code", codeFor(t, secret))
	b.post("/admin/security/totp/confirm", enroll, 200)
	body, _ = b.post("/admin/security/totp/confirm", enroll, 400)
	wantIn(t, body, "二次验证已启用，备用码不再显示")

	form = b.form(b.get("/admin/defaults"), "/admin/defaults", "")
	form.Set("csrf", "stale")
	body, _ = b.post("/admin/defaults", form, 403)
	wantIn(t, body, "页面已过期，请重新操作")
}

// WEB-16
func TestAdminBackupsNameRetention(t *testing.T) {
	b := newWebBrowser(t, func(o *Options) { o.BackupKeep = 7 })
	b.post("/admin/backup", b.form(b.get("/admin/backups"), "/admin/backup", ""), 303)
	wantIn(t, b.get("/admin/backups"), "保留最近 7 份，超出自动清理")
}

// WEB-17, WEB-18
func TestAdminUploadReplacedVersionAndTimeout(t *testing.T) {
	b := newWebBrowser(t)
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csrf := b.form(b.get("/admin/sources"), "/admin/packages/upload", "").Get("csrf")
	upload := func(version string, body func(io.Writer, []byte)) (*http.Response, string) {
		pack, err := sourcepack.Sign([]byte(`{"format":1,"id":"demo","version":"`+version+`","minClient":"1.0.0","origin":"https://lib.example","permissions":["network"],"source":{"type":"http","name":"Demo","endpoint":"https://lib.example/resolve"}}`), priv)
		if err != nil {
			t.Fatal(err)
		}
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() {
			_ = mw.WriteField("csrf", csrf)
			part, _ := mw.CreateFormFile("pack", "demo.cloudysource")
			body(part, pack)
			_ = mw.Close()
			_ = pw.Close()
		}()
		req, _ := http.NewRequest(http.MethodPost, "http://"+b.srv.admin.addr+"/admin/packages/upload", pr)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		for _, c := range b.cookie {
			req.AddCookie(c)
		}
		res, err := b.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res, string(raw)
	}
	whole := func(w io.Writer, p []byte) { _, _ = w.Write(p) }
	for _, c := range [][2]string{{"1.0.0", "已上传共享音源包"}, {"0.9.0", "已将 1.0.0 替换为 0.9.0"}, {"0.9.0", "已上传共享音源包"}} {
		if res, body := upload(c[0], whole); res.StatusCode != 303 {
			t.Fatal(res.StatusCode, body)
		}
		wantIn(t, b.get("/admin/sources"), c[1])
	}

	// The upload has its own limit instead of the server's.
	// Configure ReadTimeout before starting a fresh admin server so no live
	// keep-alive connection concurrently reads httpSrv.ReadTimeout under -race.
	prevReadTimeout := adminReadTimeout
	adminReadTimeout = 300 * time.Millisecond
	b2 := newWebBrowser(t)
	adminReadTimeout = prevReadTimeout
	csrf2 := b2.form(b2.get("/admin/sources"), "/admin/packages/upload", "").Get("csrf")
	uploadTo := func(br *webBrowser, token, version string, body func(io.Writer, []byte)) (*http.Response, string) {
		pack, err := sourcepack.Sign([]byte(`{"format":1,"id":"demo","version":"`+version+`","minClient":"1.0.0","origin":"https://lib.example","permissions":["network"],"source":{"type":"http","name":"Demo","endpoint":"https://lib.example/resolve"}}`), priv)
		if err != nil {
			t.Fatal(err)
		}
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() {
			_ = mw.WriteField("csrf", token)
			part, _ := mw.CreateFormFile("pack", "demo.cloudysource")
			body(part, pack)
			_ = mw.Close()
			_ = pw.Close()
		}()
		req, _ := http.NewRequest(http.MethodPost, "http://"+br.srv.admin.addr+"/admin/packages/upload", pr)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		for _, c := range br.cookie {
			req.AddCookie(c)
		}
		res, err := br.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res, string(raw)
	}
	slow := func(w io.Writer, p []byte) {
		_, _ = w.Write(p[:10])
		time.Sleep(900 * time.Millisecond)
		_, _ = w.Write(p[10:])
	}
	if res, body := uploadTo(b2, csrf2, "1.1.0", slow); res.StatusCode != 303 {
		t.Fatal("slow upload was cut off", res.StatusCode, body)
	}
	was := uploadTimeout
	uploadTimeout = 300 * time.Millisecond
	defer func() { uploadTimeout = was }()
	if res, body := uploadTo(b2, csrf2, "1.2.0", slow); res.StatusCode != 400 || !strings.Contains(body, "上传超时，请检查网络后重试") {
		t.Fatal("timeout not named", res.StatusCode, body)
	}
}

// WEB-08, WEB-11, WEB-12: rules of the page style and shell.
func TestAdminStyleRules(t *testing.T) {
	layer := func(selector string) int {
		m := regexp.MustCompile(regexp.QuoteMeta(selector) + `\{[^}]*z-index:(\d+)`).FindStringSubmatch(adminHeader)
		if m == nil {
			t.Fatal("no layer for", selector)
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if layer("\n.toast") >= layer("\n.veil") {
		t.Error("a notice must not cover dialogs")
	}
	luminance := func(hex string) float64 {
		v, err := strconv.ParseUint(hex[1:], 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		sum := 0.0
		for i, k := range []float64{.0722, .7152, .2126} {
			c := float64(v>>(8*i)&255) / 255
			if c <= .04045 {
				c /= 12.92
			} else {
				c = math.Pow((c+.055)/1.055, 2.4)
			}
			sum += k * c
		}
		return sum
	}
	themes := regexp.MustCompile(`:root\{[^}]*\}`).FindAllString(adminHeader, 2)
	if len(themes) != 2 {
		t.Fatal("themes missing")
	}
	for i, css := range themes {
		color := func(name string) string {
			m := regexp.MustCompile(`--` + name + `:(#[0-9A-Fa-f]{3,6})`).FindStringSubmatch(css)
			if m == nil {
				t.Fatal("no color", name)
			}
			if len(m[1]) == 4 {
				return "#" + strings.Repeat(m[1][1:2], 2) + strings.Repeat(m[1][2:3], 2) + strings.Repeat(m[1][3:4], 2)
			}
			return m[1]
		}
		for _, pair := range [][2]string{{"#ffffff", color("btn")}, {color("ink2"), color("bg")}, {color("ink2"), color("surf")}, {color("ink2"), color("sunk")}, {color("ink2"), color("soft")}, {color("warn"), color("bg")}, {color("warn"), color("surf")}, {color("acc-ink"), color("soft")}} {
			a, b := luminance(pair[0]), luminance(pair[1])
			if ratio := (max(a, b) + .05) / (min(a, b) + .05); ratio < 4.5 {
				t.Errorf("theme %d: %s on %s is %.2f:1", i, pair[0], pair[1], ratio)
			}
		}
	}
	b := newWebBrowser(t)
	u := b.member("小明")
	page := b.get("/admin/members/" + u.ID + "/disable")
	wantIn(t, page, `<main inert>`, `<aside class="side" inert>`)
	if strings.Contains(b.get("/admin/members/"+u.ID), " inert>") {
		t.Error("page without a dialog must stay reachable")
	}
}

// WEB-10
func TestJoinPageCoversPairingAndReset(t *testing.T) {
	wantIn(t, joinPage, "打开 Cloudy 继续", "添加设备", "「私人云」（Windows：「私人云与同步」）", "请先安装 Cloudy Music", "重置密码", "忘记密码", "RST-", "失效请向管理员重新要")
	b := newWebBrowser(t)
	u := b.member("小明")
	body, _ := b.post("/admin/reset-password", b.form(b.get("/admin/members/"+u.ID), "/admin/reset-password", ""), 200)
	wantIn(t, openDialog(t, body), "安卓请在登录页点「忘记密码」输入重置码")
}

func TestAdminDeleteMemberByName(t *testing.T) {
	b := newWebBrowser(t)
	u := b.member("小明")
	page := "/admin/members/" + u.ID
	wantIn(t, b.get(page), page+"/delete-member")
	dialog := openDialog(t, b.get(page+"/delete-member"))
	wantIn(t, dialog, "输入成员昵称以确认", "无法撤销")
	form := b.form(dialog, "/admin/delete-member", "")
	form.Set("confirmation", "小华")
	b.post("/admin/delete-member", form, 400)
	wantIn(t, b.get(page), "小明")
	form.Set("confirmation", u.Name)
	if _, to := b.post("/admin/delete-member", form, 303); to != "/admin/members" {
		t.Fatal(to)
	}
	if users, err := b.srv.Users(); err != nil || len(users) != 1 || !users[0].Admin {
		t.Fatal(users, err)
	}
}
