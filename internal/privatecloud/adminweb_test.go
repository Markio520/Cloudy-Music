//go:build !android

package privatecloud

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
