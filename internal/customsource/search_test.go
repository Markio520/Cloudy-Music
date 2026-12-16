package customsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func sourceAt(endpoint string) SourceConfig {
	return SourceConfig{Type: "http", Name: "test", Enabled: true, Endpoint: endpoint}
}

// A failed mirror, an invalid track and a duplicate cannot hide valid
// recordings of the same title. Covers must be local to their own service.
func TestSearchMergesByID(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("POST /search", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Query string
			Limit int
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Query != "曲" || q.Limit <= 0 {
			t.Errorf("bad query: %+v", q)
		}
		fmt.Fprintf(w, `{"tracks":[
			{"id":1,"title":"曲","artists":["甲"],"lyrics":"[00:00]测试","downloadable":true,"coverUrl":"http://%s/cover"},
			{"id":0,"title":"曲"},
			{"id":2,"title":"曲","artists":["乙"],"coverUrl":"https://other.example/cover"}]}`, r.Host)
	})
	mux.HandleFunc("POST /other", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tracks":[{"id":1,"title":"duplicate"},{"id":3,"title":"third"}]}`)
	})
	cfg := DefaultConfig()
	cfg.Enabled = true
	spec := sourceAt(srv.URL + "/resolve")
	second := spec
	second.SearchEndpoint = srv.URL + "/other"
	bad := spec
	bad.SearchEndpoint = srv.URL + "/missing"
	cfg.Sources = []SourceConfig{bad, spec, second}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Search(t.Context(), " 曲 ")
	if err != nil || len(got) != 3 || got[0].Key != "1" || got[1].Key != "2" || got[2].Key != "3" || got[0].Title != "曲" ||
		got[0].Lyrics != "[00:00]测试" || !got[0].Downloadable || got[0].CoverURL != srv.URL+"/cover" || got[1].CoverURL != "" {
		t.Fatalf("search: %+v %v", got, err)
	}
	if !m.AllowsURL(got[0].CoverURL) || m.AllowsURL("https://other.example/cover") || (*Manager)(nil).AllowsURL(got[0].CoverURL) {
		t.Fatal("incorrect artwork policy")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.Search(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled search: %v", err)
	}
	cfg.Sources = []SourceConfig{bad}
	m, err = New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Search(t.Context(), ""); err == nil {
		t.Fatal("all services failed but search succeeded")
	}
}

// Downloads require the catalogue and the selected mirror to opt in. A
// mirror may still stream a file it will not let the listener save.
func TestDownloadChecksBothPermissions(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in) != 6 || in["quality"] != "hires" {
			t.Errorf("leaked metadata or wrong quality: %v %v", in, err)
		}
		fmt.Fprintf(w, `{"url":"http://%s%s/audio","downloadable":%t}`, r.Host, r.URL.Path, r.URL.Path == "/save")
	}))
	defer srv.Close()
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []SourceConfig{sourceAt(srv.URL + "/stream"), sourceAt(srv.URL + "/save")}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	track := Track{ID: 42, Title: "Song", Lyrics: "private", CoverURL: "private"}
	opened := ""
	open := func(ctx context.Context, r Result) error { opened = r.URL; return nil }
	if err := m.TryDownload(t.Context(), track, open); err == nil || attempts.Load() != 0 {
		t.Fatal("unapproved download requested")
	}
	track.Downloadable = true
	if err := m.TryDownload(t.Context(), track, open); err != nil || opened != srv.URL+"/save/audio" || attempts.Load() != 2 {
		t.Fatalf("download: %s %v", opened, err)
	}
	if err := m.Try(t.Context(), track, open); err != nil || opened != srv.URL+"/stream/audio" {
		t.Fatalf("playback: %s %v", opened, err)
	}
}

// A draft can be probed before enabling it, without granting artwork access.
func TestDraftCheckAndEdit(t *testing.T) {
	var checks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" {
			t.Errorf("expected HEAD, got %s", r.Method)
		}
		checks.Add(1)
		w.WriteHeader(405)
	}))
	defer srv.Close()
	spec := sourceAt(srv.URL + "/resolve")
	spec.Enabled = false
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []SourceConfig{spec}
	if m, err := New(cfg, nil); err != nil || m != nil {
		t.Fatalf("disabled: %v %v", m, err)
	}
	if err := CheckSource(t.Context(), spec, 0); err != nil || checks.Load() != 1 {
		t.Fatalf("draft: %v", err)
	}
	spec.SearchEndpoint = "https://other.example/search"
	if ValidateSource(spec) == nil || CheckSource(t.Context(), spec, 0) == nil || checks.Load() != 1 {
		t.Fatal("accepted cross-origin search endpoint")
	}
}

// Turning failover off keeps each search result bound to its original
// service, even across reranking, while an ID alone uses the top service.
func TestDisableFailover(t *testing.T) {
	var a, b atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a/search":
			fmt.Fprint(w, `{"tracks":[]}`)
		case "/b/search":
			fmt.Fprint(w, `{"tracks":[{"id":11,"title":"song","sourceId":"forged","downloadable":true}]}`)
		case "/a":
			a.Add(1)
			http.NotFound(w, r)
		case "/b":
			b.Add(1)
			var metadata Track
			if json.NewDecoder(r.Body).Decode(&metadata) != nil || metadata.SourceID != "" {
				t.Error("sent a source reference to resolver")
			}
			fmt.Fprintf(w, `{"url":"http://%s/audio","downloadable":true}`, r.Host)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	cfg := DefaultConfig()
	cfg.Enabled, cfg.DisableFailover = true, true
	for _, path := range []string{"/a", "/b"} {
		spec := sourceAt(srv.URL + path)
		spec.SearchEndpoint = spec.Endpoint + "/search"
		cfg.Sources = append(cfg.Sources, spec)
	}
	manager := func() *Manager {
		t.Helper()
		m, err := New(cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := manager()
	tracks, err := m.Search(t.Context(), "")
	if err != nil || len(tracks) != 1 || tracks[0].SourceID == "" || tracks[0].SourceID == "forged" {
		t.Fatalf("search %+v %v", tracks, err)
	}
	tr := tracks[0]
	open := func(context.Context, Result) error { return nil }
	if err := m.Try(t.Context(), tr, open); err != nil || a.Load() != 0 || b.Load() != 1 {
		t.Fatalf("wrong playback service %v", err)
	}
	if err := m.TryDownload(t.Context(), tr, open); err != nil || a.Load() != 0 || b.Load() != 2 {
		t.Fatalf("wrong download service %v", err)
	}
	if err := m.Try(t.Context(), Track{ID: 9}, open); err == nil || a.Load() != 1 || b.Load() != 2 {
		t.Fatalf("fallback not disabled %v", err)
	}
	cfg.Sources[0], cfg.Sources[1] = cfg.Sources[1], cfg.Sources[0]
	if err := manager().Try(t.Context(), tr, open); err != nil || a.Load() != 1 || b.Load() != 3 {
		t.Fatalf("song lost after reorder %v", err)
	}
	cfg.Sources[0].Enabled = false
	if err := manager().Try(t.Context(), tr, open); err == nil || a.Load() != 1 || b.Load() != 3 {
		t.Fatalf("disabled service contacted %v", err)
	}
}
