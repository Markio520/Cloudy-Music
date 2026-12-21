package customsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Check probes each configured endpoint without track metadata and Try
// sends only the agreed lossless query, even with a lossy native quality.
func TestHTTPResolverAndHealth(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("credentials sent")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /health":
			w.WriteHeader(http.StatusNoContent)
		case "HEAD /second":
			w.WriteHeader(http.StatusMethodNotAllowed)
		case "POST /first":
			posts.Add(1)
			http.NotFound(w, r)
		case "POST /second":
			posts.Add(1)
			var in map[string]any
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
			}
			if len(in) != 6 || in["id"] != float64(1) || in["quality"] != "lossless" || in["durationMs"] != float64(180000) || in["title"] != "歌" || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("query %v", in)
			}
			fmt.Fprintf(w, `{"url":"http://%s/audio","durationMs":181000,"format":"FLAC","size":123456}`, r.Host)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	cfg := fmt.Sprintf(`{"version":1,"enabled":true,"sources":[
		{"enabled":false},
		{"name":"a","type":"http","enabled":true,"endpoint":"%[1]s/first","healthEndpoint":"%[1]s/health"},
		{"name":"b","type":"http","enabled":true,"endpoint":"%[1]s/second"}]}`, srv.URL)
	m, err := Load(configPath(t, "\ufeff"+cfg), nil)
	if err != nil {
		t.Fatal(err)
	}
	var checked string
	err = m.Check(t.Context(), func(name string, err error) { checked += name })
	if err != nil || checked != "ab" || posts.Load() != 0 {
		t.Fatalf("health: %v %s %d", err, checked, posts.Load())
	}
	tr := Track{ID: 1, Title: "歌", Artists: []string{"歌手"}, DurationMS: 180000, Quality: "exhigh"}
	var got Result
	err = m.Try(t.Context(), tr, func(ctx context.Context, r Result) error { got = r; return nil })
	if err != nil || posts.Load() != 2 || got.URL != srv.URL+"/audio" || got.Size != 123456 || got.Format != "flac" {
		t.Fatalf("resolve: %v %d %+v", err, posts.Load(), got)
	}
}

// A service cannot redirect the query or a subsequent audio request,
// change origin, or smuggle a lossy format or a preview past the resolver.
func TestHTTPRejectsUntrustedResponses(t *testing.T) {
	var redirected atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Store(true) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := "http://" + r.Host + "/song?token=secret"
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
		case "/foreign":
			fmt.Fprintf(w, `{"url":%q}`, other.URL)
		case "/userinfo":
			fmt.Fprintf(w, `{"url":"http://secret@%s/audio"}`, r.Host)
		case "/lossy":
			fmt.Fprintf(w, `{"url":%q,"format":"mp3"}`, u)
		case "/preview":
			fmt.Fprintf(w, `{"url":%q,"durationMs":30000}`, u)
		case "/huge":
			fmt.Fprintf(w, `{"url":%q,"extra":%q}`, u, strings.Repeat("x", 65536))
		case "/bad":
			fmt.Fprint(w, "secret")
		}
	}))
	defer srv.Close()
	for _, path := range []string{"/redirect", "/foreign", "/userinfo", "/lossy", "/preview", "/huge", "/bad"} {
		s, err := newHTTPSource(SourceConfig{Type: "http", Name: "test", Endpoint: srv.URL + path})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Resolve(t.Context(), Track{DurationMS: 180000}); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", path, err)
		}
	}
	res, err := AudioClient().Get(srv.URL + "/redirect")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if redirected.Load() || res.StatusCode != http.StatusTemporaryRedirect {
		t.Fatal("followed redirect")
	}
}

func TestSourceTransportHardening(t *testing.T) {
	if sourceTransport.ResponseHeaderTimeout != 10*time.Second {
		t.Fatalf("ResponseHeaderTimeout = %v, want 10s", sourceTransport.ResponseHeaderTimeout)
	}
	if sourceTransport.MaxResponseHeaderBytes != 64<<10 {
		t.Fatalf("MaxResponseHeaderBytes = %d, want %d", sourceTransport.MaxResponseHeaderBytes, 64<<10)
	}
	if AudioClient().Transport != sourceTransport {
		t.Fatal("AudioClient does not use hardened sourceTransport")
	}
}
