package serverui

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestAdminSnapshotInterrupted(t *testing.T) {
	for _, mode := range []string{"stopped", "users-failed", "partial-status"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "control.json")
			status := cloud.LocalStatus{Library: "reviewed", AdminAddr: webAddr}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/control/status":
					if mode == "stopped" {
						if err := os.Remove(path); err != nil {
							t.Error(err)
						}
					}
					if mode == "partial-status" {
						_, _ = w.Write([]byte(`{"admin_addr":"127.0.0.1:19764","library":"reviewed","backups":"bad"}`))
						return
					}
					_ = json.NewEncoder(w).Encode(status)
				case "/control/users":
					http.Error(w, "offline", http.StatusServiceUnavailable)
				default:
					t.Error("unexpected control request")
				}
			}))
			defer srv.Close()
			data, err := json.Marshal(map[string]string{"addr": srv.Listener.Addr().String(), "token": "fixture"})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			w := &window{state: state{online: true, status: status}}
			opened := false
			apply, err := w.adminPageTask(func(string) error { opened = true; return nil })()
			if err != nil {
				t.Fatal(err)
			}
			current, refreshErr := snapshot(dir, "synthetic")
			w.updateState(current)
			apply()
			if opened || w.notice == "" || w.status.AdminAddr != "" {
				t.Fatal("incomplete status exposed stale web administration")
			}
			if mode == "stopped" && w.online || mode != "stopped" && refreshErr == nil {
				t.Fatal("lost control failure or reported stopped service online")
			}
		})
	}
}

func adminFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("CLOUDY_ADMIN_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAdminExistingSettingsRetry(t *testing.T) {
	// Keep the synchronization port busy. Preflight must stop before probing
	// the web port or invoking the OS process launcher.
	_, port := setupPort(t)
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			secret := cloud.ID()
			cfg := settings{Port: port}
			w := &window{dir: `D:\合成样本\服务器`, settings: cfg, password: secret}
			tt := ui.NewTester(w.view, 510, 450)
			tt.SetDark(theme == "dark")
			if theme == "dark" {
				tt.SetScale(2)
			}
			tt.Advance(time.Second)
			if r, ok := tt.Find("启动服务"); ok && r.Y+r.H > 402 {
				tt.Scroll(225, 280, 0, 500)
				tt.Advance(time.Second)
			}
			if err := tt.Click("启动服务"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if w.busy || w.password != secret || !tt.HasText("占用") || tt.HasText(secret) {
				t.Fatal("retry lost password, exposed it, or launched despite conflict")
			}
			adminFrame(t, tt, theme+"-retry")
			w.resetSelection()
			active := state{online: true, users: []cloud.User{{ID: "admin", Name: "管理员", Admin: true}}, status: cloud.LocalStatus{Library: "isolated", AdminAddr: webAddr}}
			w.updateState(active)
			tt.Frame()
			tt.Advance(time.Second)
			if w.password != "" || !tt.HasText("打开网页管理") || !tt.HasText(webAddr) {
				t.Fatal("stale credential or missing active state")
			}
			adminFrame(t, tt, theme+"-active")
			w.updateState(state{})
			if w.password != "" {
				t.Fatal("password reappeared after stop")
			}
			active.status.AdminAddr = ""
			w.updateState(active)
			tt.Frame()
			tt.Advance(time.Second)
			if tt.HasText("打开网页管理") || !tt.HasText("网页管理") || !tt.HasText("未开启") {
				t.Fatal("stale admin button")
			}
			adminFrame(t, tt, theme+"-disabled")
		})
	}
}

func TestAdminRelaunchFailureClearsPassword(t *testing.T) {
	dir := t.TempDir()
	cfg := settings{Port: "19763"}
	if err := os.WriteFile(filepath.Join(dir, "manager.json"), cfg.encoded(), 0600); err != nil {
		t.Fatal(err)
	}
	w := &window{dir: dir, exe: filepath.Join(t.TempDir(), "Cloudy Server.exe"), settings: cfg, saved: cfg.version(), password: cloud.ID()}
	apply, err := w.startTask(nil)()
	if err != nil || apply == nil || w.password != "" {
		t.Fatal("missing retry action", err)
	}
	apply()
	if !strings.Contains(w.notice, "密码已清除") {
		t.Fatal("retry did not explain that web management needs a new password")
	}
}

func TestAdminOpenRechecksRunningLibrary(t *testing.T) {
	initial := state{online: true, status: cloud.LocalStatus{Library: "reviewed", AdminAddr: webAddr}}
	for _, tc := range []struct {
		name     string
		current  state
		wantOpen bool
	}{
		{"same", initial, true},
		{"stopped", state{}, false},
		{"restarted-without-web", state{online: true, status: cloud.LocalStatus{Library: "reviewed"}}, false},
		{"different-library", state{online: true, status: cloud.LocalStatus{Library: "different", AdminAddr: webAddr}}, false},
		{"different-address", state{online: true, status: cloud.LocalStatus{Library: "reviewed", AdminAddr: "127.0.0.1:1"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &window{state: initial}
			opened := false
			apply, err := w.adminPageTask(func(target string) error {
				if opened || target != "http://"+webAddr+"/admin" {
					t.Fatal("unexpected management URL")
				}
				opened = true
				return nil
			})()
			if err != nil || opened || apply == nil {
				t.Fatal("must wait for fresh status", err)
			}
			w.updateState(tc.current)
			apply()
			if opened != tc.wantOpen || !opened && w.notice == "" {
				t.Fatal("unverified launch or silent rejection")
			}
		})
	}
}

func TestAdminSessionStopAndReenable(t *testing.T) {
	dir := t.TempDir()
	// Use only private ephemeral loopback listeners. A cookie is sent manually
	// to the replacement instance to test session expiry independent of port.
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	startFixture := func(password string) (*cloud.Server, state) {
		t.Helper()
		opts := cloud.Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true}
		if password != "" {
			opts.AdminAddr = "127.0.0.1:0"
			opts.AdminPasswordHash = cloud.HashAdminPassword(password)
		}
		srv, err := cloud.StartWithOptions(opts)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Close)
		current, err := snapshot(dir, "synthetic")
		if err != nil || !current.online || current.status.Library != srv.Library || (current.status.AdminAddr != "") != (password != "") {
			t.Fatal("incorrect management status", err)
		}
		return srv, current
	}
	request := func(s state, pass string, cookie *http.Cookie, status int) *http.Cookie {
		t.Helper()
		method, uri, body := "GET", "http://"+s.status.AdminAddr+"/admin/status", ""
		if pass != "" {
			method, uri, body = "POST", "http://"+s.status.AdminAddr+"/admin/login", url.Values{"password": {pass}}.Encode()
		}
		req, err := http.NewRequestWithContext(t.Context(), method, uri, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if pass != "" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("management response %d, want %d", res.StatusCode, status)
		}
		if status == http.StatusSeeOther {
			if len(res.Cookies()) != 1 {
				t.Fatal("missing session")
			}
			return res.Cookies()[0]
		}
		return nil
	}
	password := cloud.ID()
	first, initial := startFixture(password)
	cookie := request(initial, password, nil, http.StatusSeeOther)
	request(initial, "", cookie, http.StatusOK)
	first.Close()
	stopped, err := snapshot(dir, "synthetic")
	if err != nil || stopped.online || stopped.status.AdminAddr != "" {
		t.Fatal("stale management status after shutdown", err)
	}
	plain, disabled := startFixture("")
	if disabled.status.Library != initial.status.Library {
		t.Fatal("changed library")
	}
	plain.Close()
	replacement := cloud.ID()
	_, next := startFixture(replacement)
	request(next, "", cookie, http.StatusUnauthorized)
	request(next, password, nil, http.StatusUnauthorized)
	session := request(next, replacement, nil, http.StatusSeeOther)
	request(next, "", session, http.StatusOK)
}
