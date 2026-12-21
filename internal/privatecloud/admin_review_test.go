//go:build !android

package privatecloud

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Flush a concurrent logout while a POST is still reading its form body.
type logoutDuringRead struct {
	io.Reader
	logout func()
}

type loginRecorder struct {
	*httptest.ResponseRecorder
	admin  *adminServer
	locked bool
}

func (w *loginRecorder) WriteHeader(status int) {
	if w.admin.mu.TryLock() {
		w.admin.mu.Unlock()
	} else {
		w.locked = true
	}
	w.ResponseRecorder.WriteHeader(status)
}

func TestAdminLoginDoesNotBlockSessionsWhileReplying(t *testing.T) {
	pass := ID()
	s, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminPasswordHash: HashAdminPassword(pass)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Occupied dashboard workers must not prevent a login or an error page.
	for len(s.admin.workers) < cap(s.admin.workers) {
		s.admin.workers <- struct{}{}
	}
	for _, tc := range []struct {
		password string
		status   int
	}{{"wrong", 401}, {pass, 303}} {
		req := httptest.NewRequest("POST", "http://localhost/admin/login", strings.NewReader(url.Values{"password": {tc.password}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := &loginRecorder{ResponseRecorder: httptest.NewRecorder(), admin: s.admin}
		s.admin.ServeHTTP(w, req)
		if w.locked || w.Code != tc.status {
			t.Fatalf("login response under lock=%t, got %d want %d", w.locked, w.Code, tc.status)
		}
	}
}

func (r *logoutDuringRead) Read(b []byte) (int, error) {
	if r.logout != nil {
		r.logout()
		r.logout = nil
	}
	return r.Reader.Read(b)
}

func TestAdminLogoutDuringFormRead(t *testing.T) {
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.admin != nil {
		t.Fatal("admin listener started by default")
	}
	a, err := startAdmin(s, "127.0.0.1:0", HashAdminPassword(ID()))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	cookie := &http.Cookie{Name: "cloudy_admin", Value: ID()}
	csrf := ID()
	a.mu.Lock()
	a.sessions[cookie.Value] = adminSession{csrf: csrf, expires: time.Now().Add(time.Minute)}
	a.mu.Unlock()
	submit := func(path string, body io.Reader) int {
		req := httptest.NewRequest("POST", "http://"+a.addr+"/admin/"+path, body)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie)
		response := httptest.NewRecorder()
		a.ServeHTTP(response, req)
		return response.Code
	}
	form := url.Values{"csrf": {csrf}, "name": {"should-not-exist"}}.Encode()
	got := submit("users", &logoutDuringRead{strings.NewReader(form), func() {
		if code := submit("logout", strings.NewReader(form)); code != 303 {
			t.Fatalf("logout: %d", code)
		}
	}})
	users, err := s.Users()
	if got != 401 || len(users) != 1 || err != nil {
		t.Fatalf("status %d users %d err %v", got, len(users), err)
	}
}

func TestAdminNoPrivateContentAndBackupPreserved(t *testing.T) {
	s, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", AdminAddr: "127.0.0.1:0", AdminPasswordHash: HashAdminPassword(ID())})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, err := s.CreateUser("private-user")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.InviteUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Pair(t.Context(), p.Link)
	if err != nil {
		t.Fatal(err)
	}
	privateName := "private-playlist-" + ID()
	if _, err = d.Exchange(t.Context(), Batch{Changes: []Change{{ID: ID(), List: ID(), Kind: "create", Name: privateName}}}); err != nil {
		t.Fatal(err)
	}
	a := s.admin
	cookie := &http.Cookie{Name: "cloudy_admin", Value: ID()}
	a.mu.Lock()
	a.sessions[cookie.Value] = adminSession{csrf: ID(), expires: time.Now().Add(time.Minute)}
	a.mu.Unlock()
	for _, route := range []string{"/admin", "/admin/status"} {
		req := httptest.NewRequest("GET", "http://"+a.addr+route, nil)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		for _, secret := range []string{privateName, d.Token, p.Link, u.Library, s.dir} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("private data in admin response", route)
			}
		}
	}
	path, err := s.BackupUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = RestoreServerBackup(t.TempDir(), path, true); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("restore modified source snapshot", err)
	}
}
