//go:build !android

package privatecloud

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A direct tunnel must reject ambiguous targets and oversized bodies before pairing.
func TestTunnelGateway(t *testing.T) {
	const host = "music.example.org"
	h := tunnelGateway(host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer client" || r.Header.Get("Cookie")+r.Header.Get("X-Forwarded-Authorization")+r.Header.Get("X-Cloudy-Control-Token") != "" {
			t.Error("unexpected credentials")
		}
		w.WriteHeader(204)
	}))
	for _, tt := range []struct {
		method, target, host string
		size                 int64
		want                 int
	}{
		{"POST", "/v1/pair", host, 1024, 204}, {"POST", "/v1/pair", host, 1025, 413},
		{"POST", "/v1/bridge", host, -1, 411}, {"POST", "/v1/sync", host, 2 << 20, 204},
		{"POST", "/v1/order", host, 2<<20 + 1, 413}, {"POST", "/v1/extras", host, 1<<20 + 1, 413},
		{"GET", "/v1/sync", host, 0, 404}, {"POST", "/v1/sync", "other.example.org", 0, 404},
		{"POST", "/v1/sync?", host, 0, 404}, {"POST", "/v1/sync?x=1", host, 0, 404},
		{"POST", "/v1/%73ync", host, 0, 404}, {"POST", "/admin", host, 0, 404},
		// GET / serves the invitation page and nothing else is opened with it.
		{"GET", "/", host, 0, 204}, {"GET", "/", "other.example.org", 0, 404}, {"POST", "/", host, 0, 404},
		{"HEAD", "/", host, 0, 404}, {"GET", "/?x=1", host, 0, 404}, {"GET", "/?", host, 0, 404},
		{"GET", "//", host, 0, 404}, {"GET", "/%2F", host, 0, 404}, {"GET", "/admin", host, 0, 404}, {"GET", "/healthz", host, 0, 404},
	} {
		r := httptest.NewRequest(tt.method, tt.target, nil)
		r.Host, r.ContentLength = tt.host, tt.size
		r.Header.Set("Authorization", "Bearer client")
		for _, k := range []string{"Cookie", "X-Forwarded-Authorization", "X-Cloudy-Control-Token"} {
			r.Header.Set(k, "drop")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tt.want || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%+v got %d %v", tt, w.Code, w.Header())
		}
	}
}

// The public listener enforces the tunnel host and never accepts a path prefix.
func TestTunnelListener(t *testing.T) {
	o := Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", Tunnel: true}
	for _, bad := range []string{"", "http://127.0.0.1", "https://music.example.org/path"} {
		o.Base = bad
		if s, err := StartWithOptions(o); err == nil {
			s.Close()
			t.Fatalf("accepted %q", bad)
		}
	}
	o.Base = "https://music.example.org"
	s, err := StartWithOptions(o)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for host, want := range map[string]int{"music.example.org": 401, "other.example.org": 404} {
		r := httptest.NewRequest("POST", "/v1/sync", nil)
		r.Host = host
		w := httptest.NewRecorder()
		s.http.Handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d", host, w.Code)
		}
	}
}

// The sync port answers a browser with one static page; all else stays closed.
func TestJoinPage(t *testing.T) {
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tt := range []struct {
		method, target string
		want           int
	}{
		{"GET", "/", 200}, {"HEAD", "/", 401}, {"POST", "/", 401}, {"GET", "/?x=1", 401}, {"GET", "/?", 401},
		{"GET", "/%2F", 401}, {"GET", "/admin", 401}, {"GET", "/v1/sync", 401}, {"GET", "/index.html", 401},
	} {
		r := httptest.NewRequest(tt.method, tt.target, nil)
		w := httptest.NewRecorder()
		s.http.Handler.ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Errorf("%s %s got %d want %d", tt.method, tt.target, w.Code, tt.want)
		}
		if tt.want != 200 {
			if w.Body.Len() != 0 {
				t.Errorf("%s %s leaked a body", tt.method, tt.target)
			}
			continue
		}
		body, h := w.Body.String(), w.Header()
		if h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" || !strings.HasPrefix(h.Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("unsafe join page headers %v", h)
		}
		if !strings.Contains(body, "加入私人云") || strings.Contains(body, "<script") || strings.Contains(body, "<form") || strings.Contains(body, s.Library) {
			t.Error("unexpected join page content")
		}
	}
}
