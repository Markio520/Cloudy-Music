//go:build !android

package privatecloud

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdminSnapshotHistory(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			client := &http.Client{Transport: &http.Transport{}}
			var cfg *tls.Config
			if scheme == "https" {
				issuer := httptest.NewTLSServer(http.NotFoundHandler())
				defer issuer.Close()
				client = issuer.Client()
				cfg = &tls.Config{Certificates: issuer.TLS.Certificates}
			}
			client.Timeout = 5 * time.Second
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			defer client.CloseIdleConnections()
			check := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			pass := ID()
			s, e := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminTLS: cfg, AdminPasswordHash: HashAdminPassword(pass)})
			check(e)
			defer s.Close()
			base := scheme + "://" + s.admin.addr + "/admin"
			u, e := s.CreateUser("独立测试用户")
			check(e)
			p, e := s.InviteUser(u.ID)
			check(e)
			d, e := Pair(t.Context(), p.Link)
			check(e)
			private := "私人歌单" + ID()
			_, e = d.Exchange(t.Context(), Batch{Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: private}}})
			check(e)
			path, e := s.BackupWithRetention(0)
			check(e)
			data, e := os.ReadFile(path)
			check(e)
			// Copy the verified synthetic snapshot and order fixtures by timestamp.
			now := time.Now().Add(-time.Hour)
			for i := range 20 {
				name := filepath.Join(s.dir, fmt.Sprintf("backup-样本&%02d.sqlite", i))
				check(os.WriteFile(name, data, 0600))
				stamp := now.Add(time.Duration(i) * time.Second)
				check(os.Chtimes(name, stamp, stamp))
			}
			space, e := s.BackupUser(u.ID)
			check(e)
			check(os.WriteFile(filepath.Join(s.dir, "pre-restore-test.sqlite"), data, 0600))
			var cookie *http.Cookie
			request := func(route string, form url.Values, want int, origin string) string {
				t.Helper()
				method := http.MethodGet
				if form != nil {
					method = http.MethodPost
				}
				req, e := http.NewRequestWithContext(t.Context(), method, base+route, strings.NewReader(form.Encode()))
				check(e)
				if form != nil {
					req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				}
				if cookie != nil {
					req.AddCookie(cookie)
				}
				if origin != "" {
					req.Header.Set("Origin", origin)
				}
				res, e := client.Do(req)
				check(e)
				defer res.Body.Close()
				b, e := io.ReadAll(res.Body)
				check(e)
				if res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" {
					t.Fatalf("unexpected status or security headers for %s: %d", route, res.StatusCode)
				}
				body := string(b)
				for _, secret := range []string{private, p.Link, d.Token, u.Library, s.dir, pass, filepath.Base(space), "pre-restore-test.sqlite"} {
					if strings.Contains(body, secret) {
						t.Fatalf("private data on %s", route)
					}
				}
				if route == "/login" && want == 303 {
					if len(res.Cookies()) != 1 {
						t.Fatal("missing cookie")
					}
					cookie = res.Cookies()[0]
					if cookie.Secure != (scheme == "https") || cookie.SameSite != http.SameSiteStrictMode || !cookie.HttpOnly {
						t.Fatal("session cookie attributes")
					}
				}
				return body
			}
			request("/backups/2", nil, 401, "")
			request("/login", url.Values{"password": {pass}}, 303, "")
			dashboard := request("/backups", nil, 200, "")
			if !strings.Contains(dashboard, `href="/admin/backups/2"`) || strings.Count(dashboard, `class="row snapshot"`) != 10 {
				t.Fatal("older backups unreachable")
			}
			middle := request("/backups/2", nil, 200, "")
			for _, want := range []string{`href="/admin/backups/1"`, `href="/admin/backups/3"`, `aria-label="备份分页"`, `name="viewport"`, `action="/admin/verify"`, `name="csrf"`, `class="row snapshot"`, `<h1>备份</h1>`} {
				if !strings.Contains(middle, want) {
					t.Fatal("missing static markup", want)
				}
			}
			last := request("/backups/3", nil, 200, "")
			if strings.Count(last, `class="row snapshot"`) != 1 || !strings.Contains(last, "backup-样本&amp;00.sqlite") || strings.Contains(last, "下一页") || strings.Contains(last, u.Name) {
				t.Fatal("incorrect final page or unrelated user details")
			}
			for _, route := range []string{"/backups/0", "/backups/-1", "/backups/01", "/backups/4", "/backups/9223372036854775807", "/backups/%32", "/backups/2/extra"} {
				request(route, nil, 404, "")
			}
			request("/backups/2?extra=1", nil, 403, "")
			s.admin.mu.Lock()
			csrf := s.admin.sessions[cookie.Value].csrf
			s.admin.mu.Unlock()
			oldest := "backup-样本&00.sqlite"
			form := url.Values{"id": {oldest}}
			request("/verify", form, 403, "")
			form.Set("csrf", csrf)
			request("/verify", form, 403, "https://invalid.example")
			verified := request("/verify", form, 200, "")
			if !strings.Contains(verified, "备份校验通过") || !strings.Contains(verified, `class="toast"`) || !strings.Contains(verified, "backup-样本&amp;00.sqlite") {
				t.Fatal("oldest snapshot could not be verified")
			}
			// Corrupt an existing server snapshot on page 2 and verify it preserves page 2 return + safe POST retry.
			corruptName := "backup-样本&10.sqlite"
			check(os.WriteFile(filepath.Join(s.dir, corruptName), []byte("corrupt-data"), 0600))
			corruptForm := url.Values{"csrf": {csrf}, "id": {corruptName}, "return": {"/admin/backups/2"}}
			corruptResp := request("/verify", corruptForm, 400, "")
			if !strings.Contains(corruptResp, `href="/admin/backups/2">返回备份列表</a>`) || !strings.Contains(corruptResp, `action="/admin/verify"`) || !strings.Contains(corruptResp, "重新验证") {
				t.Fatalf("corrupt snapshot error missing page 2 return or safe retry form: %s", corruptResp)
			}
			// Tampered return on verify error must clamp to /admin.
			tamperedVerify := request("/verify", url.Values{"csrf": {csrf}, "id": {corruptName}, "return": {"/admin/backups/2?evil=1"}}, 400, "")
			if strings.Contains(tamperedVerify, "evil=1") || !strings.Contains(tamperedVerify, `href="/admin">返回备份列表</a>`) {
				t.Fatalf("tampered verify return not sanitized: %s", tamperedVerify)
			}
			check(os.Remove(filepath.Join(s.dir, oldest)))
			form.Set("return", "/admin/backups/3")
			missingResp := request("/verify", form, 400, "")
			if !strings.Contains(missingResp, `href="/admin/backups/3">返回备份列表</a>`) || strings.Contains(missingResp, "重新验证") {
				t.Fatalf("missing snapshot should preserve return without retry form: %s", missingResp)
			}
			form.Set("id", filepath.Base(space))
			request("/verify", form, 400, "")
			if e := os.Symlink(path, filepath.Join(s.dir, oldest)); e == nil {
				form.Set("id", oldest)
				request("/verify", form, 400, "")
			}
			request("/backups/3", nil, 404, "")
			request("/logout", form, 303, "")
			request("/backups/2", nil, 401, "")
		})
	}
}
