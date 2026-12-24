//go:build !android

package privatecloud

import (
	"crypto/tls"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Exercise the embedded pages through real loopback listeners. The test
// signs in with a fresh management password and never prints response bodies.
func TestAdminUserDetails(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			check := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			client := &http.Client{Transport: &http.Transport{}}
			var cfg *tls.Config
			if scheme == "https" {
				tlsFixture := httptest.NewTLSServer(http.NotFoundHandler())
				defer tlsFixture.Close()
				client = tlsFixture.Client()
				cfg = &tls.Config{Certificates: tlsFixture.TLS.Certificates}
			}
			defer client.CloseIdleConnections()
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			client.Timeout = 5 * time.Second
			pass := ID()
			s, e := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminPasswordHash: HashAdminPassword(pass), AdminTLS: cfg})
			check(e)
			defer s.Close()
			u, e := s.CreateUser("用户 <甲> & A")
			check(e)
			other, e := s.CreateUser("保留用户")
			check(e)
			root := scheme + "://" + s.admin.addr + "/admin"
			var cookie *http.Cookie
			privateTitle, privateSong := ID(), ID()
			secrets := []string{pass, s.dir, s.Library, u.Library, other.Library, privateTitle, privateSong}
			request := func(path string, form url.Values, want int) string {
				t.Helper()
				method := "GET"
				if form != nil {
					method = "POST"
				}
				req, e := http.NewRequestWithContext(t.Context(), method, root+path, strings.NewReader(form.Encode()))
				check(e)
				if form != nil {
					req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				}
				if cookie != nil {
					req.AddCookie(cookie)
				}
				res, e := client.Do(req)
				check(e)
				defer res.Body.Close()
				raw, e := io.ReadAll(res.Body)
				check(e)
				if res.StatusCode != want {
					t.Errorf("%s status=%d want=%d", path, res.StatusCode, want)
				}
				if res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" {
					t.Fatal("unsafe cache or referrer policy")
				}
				if path == "/login" {
					if len(res.Cookies()) != 1 {
						t.Fatal("missing management cookie")
					}
					cookie = res.Cookies()[0]
				}
				body := string(raw)
				for _, secret := range secrets {
					if strings.Contains(body, secret) {
						t.Fatal("private data exposed", path)
					}
				}
				return body
			}
			if body := request("", nil, 200); strings.Contains(body, other.Name) {
				t.Fatal("anonymous access to accounts")
			}
			request("/login", url.Values{"password": {pass}}, 303)
			s.admin.mu.Lock()
			csrf := s.admin.sessions[cookie.Value].csrf
			s.admin.mu.Unlock()

			{
				previous, e := s.InviteUser("admin")
				if e != nil {
					t.Fatal(e)
				}
				for _, ids := range [][]string{nil, {""}, {u.ID, "admin"}, {"missing"}} {
					form := url.Values{"csrf": {csrf}, "id": ids}
					page := request("/invite", form, 400)
					if !strings.Contains(page, `role="alert"`) || strings.Contains(page, "data:image/png") || strings.Contains(page, s.Base+"#") {
						t.Error("expected safe recovery without grant")
					}
				}
				d, e := Pair(t.Context(), previous.Link)
				if e != nil || d.Library != s.Library {
					t.Error("invalid form changed the administrator invite")
				}
			}

			adminPage := request("/invite", url.Values{"id": {"admin"}, "csrf": {csrf}}, 200)
			if !strings.Contains(adminPage, "<bdi>管理员</bdi> · 5 分钟内有效，仅一次") {
				t.Error("explicit administrator pairing unavailable or ambiguous")
			}
			form := url.Values{"id": {u.ID}, "csrf": {csrf}}
			request("/invite", url.Values{"id": {u.ID}}, 403)
			page := request("/invite", form, 200)
			if !strings.Contains(page, "<bdi>"+html.EscapeString(u.Name)+"</bdi> · 5 分钟内有效") || strings.Contains(page, u.Name) || !strings.Contains(page, "当前地址仅限本机访问") || !strings.Contains(page, "data:image/png") {
				t.Error("pairing page must identify the intended recipient and loopback limitation")
			}
			_, after, ok := strings.Cut(page, `<div class="link">`)
			_, after, _ = strings.Cut(after, `<span>`)
			if !ok {
				t.Fatal("missing invite link")
			}
			link, _, _ := strings.Cut(after, "</span>")
			d, e := PairNamed(t.Context(), html.UnescapeString(link), "样本 <设备>")
			check(e)
			if d.Library != u.Library {
				t.Fatal("incorrect device owner")
			}
			secrets = append(secrets, d.Token, link)
			_, e = d.Exchange(t.Context(), Batch{Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: privateTitle}}})
			check(e)
			_, _, e = d.ExchangeOrder(t.Context(), OrderBatch{Updates: []OrderUpdate{{ID: ID(), List: "likes", Songs: []OrderSong{{Source: "local", Key: privateSong}}}}})
			check(e)
			_, _, e = d.ExchangeExtras(t.Context(), ExtrasBatch{Items: []ExtraItem{{Kind: "queue", Payload: []byte(`{"songs":[],"index":0}`)}}})
			check(e)
			check(s.SetUserQuota(u.ID, 1))
			// Member pages carry one member's details; the list beside them only names others.
			detail := func(id string) string {
				t.Helper()
				_, tail, ok := strings.Cut(request("/members/"+id, nil, 200), `<div class="inner">`)
				if !ok {
					t.Fatal("missing member detail")
				}
				return tail
			}
			first, second := detail(u.ID), detail(other.ID)
			for _, label := range []string{"设备<span class=\"sub\">1 / 2", "收藏与歌单修订 1", "排序修订 1", "附加状态修订 1", "已达到容量上限", "样本 &lt;设备&gt;"} {
				if !strings.Contains(first, label) || strings.Contains(second, label) {
					t.Error("missing or misattributed status", label)
				}
			}
			if !strings.Contains(second, "尚无同步记录") || !strings.Contains(second, "尚未添加设备") || !strings.Contains(second, `name="allow_password"`) {
				t.Error("missing empty state")
			}
			if list := request("/members", nil, 200); !strings.Contains(list, `name="viewport"`) || !strings.Contains(list, html.EscapeString(other.Name)) {
				t.Error("missing member list or mobile markup")
			}
			check(s.SetUserDisabled(u.ID, true))
			disabled := detail(u.ID)
			if !strings.Contains(disabled, "访问已暂停") || !strings.Contains(disabled, "恢复使用") || strings.Contains(disabled, `action="/admin/invite"`) || strings.Contains(disabled, `action="/admin/reset-password"`) {
				t.Error("disabled user still offered pairing or active access")
			}
			if body := request("/invite", form, 400); !strings.Contains(body, "禁用") || strings.Contains(body, s.Base+"#") {
				t.Error("missing disabled account guidance")
			}
			request("/logout", url.Values{"csrf": {csrf}}, 303)
			request("/invite", form, 401)
		})
	}
}
