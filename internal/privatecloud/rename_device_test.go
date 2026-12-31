//go:build !android

package privatecloud

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestRenameDeviceLocalAndAdminWeb(t *testing.T) {
	dir := t.TempDir()
	pass := ID()
	s, err := StartWithOptions(Options{
		Dir:                dir,
		Addr:               "127.0.0.1:0",
		AdminAddr:          "127.0.0.1:0",
		AdminPasswordHash:  HashAdminPassword(pass),
		EnableLocalControl: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	u, err := s.CreateUser("家庭成员")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateUser("其他成员")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := s.InviteUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Client API (/v1/pair and /v1/account) must reject Bidi control characters.
	if _, err := PairNamed(t.Context(), inv.Link, "我的\u202e手机"); err == nil {
		t.Fatal("expected PairNamed to reject Bidi control characters")
	}
	dev, err := Pair(t.Context(), inv.Link)
	if err != nil {
		t.Fatal(err)
	}
	if err := dev.RenameDevice(t.Context(), "", "我的\u202e电脑"); err == nil {
		t.Fatal("expected Device.RenameDevice to reject Bidi control characters")
	}
	hash := tokenHash(dev.Token)

	// Local control channel: valid rename and validation errors.
	if ok, err := LocalRenameDevice(dir, hash, "书房电脑"); !ok || err != nil {
		t.Fatalf("LocalRenameDevice failed: ok=%v err=%v", ok, err)
	}
	if got, err := s.DeviceName(hash); err != nil || got != "书房电脑" {
		t.Fatalf("DeviceName=%q err=%v, want 书房电脑", got, err)
	}
	if _, err := LocalRenameDevice(dir, hash, "   "); err == nil {
		t.Fatal("expected error for blank device name")
	}
	if _, err := LocalRenameDevice(dir, hash, strings.Repeat("音", 49)); err == nil {
		t.Fatal("expected error for 49-rune device name")
	}
	if _, err := LocalRenameDevice(dir, hash, "书房\u202e电脑"); err == nil {
		t.Fatal("expected error for Bidi control character")
	}
	if _, err := LocalRenameDevice(dir, strings.Repeat("a", 64), "有效名称"); err == nil {
		t.Fatal("expected error for non-existent device")
	}

	// Admin web: login, open rename dialog, reject cross-member & blank, accept valid rename.
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	root := "http://" + s.admin.addr + "/admin"
	var cookie *http.Cookie
	req := func(path string, form url.Values, want int) string {
		t.Helper()
		method := "GET"
		if form != nil {
			method = "POST"
		}
		r, err := http.NewRequestWithContext(t.Context(), method, root+path, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		if form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s status=%d want=%d", method, path, res.StatusCode, want)
		}
		if path == "/login" && len(res.Cookies()) > 0 {
			cookie = res.Cookies()[0]
		}
		return string(raw)
	}

	req("/login", url.Values{"password": {pass}}, 303)
	s.admin.mu.Lock()
	csrf := s.admin.sessions[cookie.Value].csrf
	s.admin.mu.Unlock()

	memberPage := req("/members/"+u.ID, nil, 200)
	if !strings.Contains(memberPage, renameDevicePath(u.ID, hash)) {
		t.Fatal("member page missing device rename link")
	}
	// Cross-member GET must be rejected (redirected back to member page).
	req("/members/"+other.ID+"/rename/"+hash, nil, 303)
	// Cross-member POST must be rejected and leave device name unchanged.
	req("/rename-device", url.Values{"csrf": {csrf}, "id": {other.ID}, "hash": {hash}, "name": {"越权设备"}, "return": {"/admin/members/" + other.ID}}, 404)
	if got, err := s.DeviceName(hash); err != nil || got != "书房电脑" {
		t.Fatalf("cross-member rename modified DeviceName to %q", got)
	}

	dlg := req("/members/"+u.ID+"/rename/"+hash, nil, 200)
	if !strings.Contains(dlg, "重命名设备") || !strings.Contains(dlg, "家庭成员 · 书房电脑") {
		t.Fatal("rename dialog missing title or owner/device subtitle")
	}
	// reviewAction with action=rename-device must read hash field.
	rev := req("/review", url.Values{"csrf": {csrf}, "action": {"rename-device"}, "id": {u.ID}, "hash": {hash}, "return": {"/admin/members/" + u.ID}}, 200)
	if !strings.Contains(rev, "家庭成员 · 书房电脑") {
		t.Fatal("reviewAction for rename-device missing expected dialog content")
	}

	bad := req("/rename-device", url.Values{"csrf": {csrf}, "id": {u.ID}, "hash": {hash}, "name": {"  "}, "return": {"/admin/members/" + u.ID}}, 400)
	if !strings.Contains(bad, "设备名称需为 1 到 48 个字符") {
		t.Fatal("expected validation message in rename dialog")
	}
	req("/rename-device", url.Values{"csrf": {csrf}, "id": {u.ID}, "hash": {hash}, "name": {"客厅主机"}, "return": {"/admin/members/" + u.ID}}, 303)
	if got, err := s.DeviceName(hash); err != nil || got != "客厅主机" {
		t.Fatalf("DeviceName after web rename=%q err=%v, want 客厅主机", got, err)
	}
}
