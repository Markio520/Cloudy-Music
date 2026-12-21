package customsource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Private adapters require explicit manual endpoints and keep account data outside the config.
func TestPrivateManualConfig(t *testing.T) {
	for _, kind := range []string{"webdav", "openlist", "jellyfin", "navidrome"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", "[]")
			spec := SourceConfig{Type: kind, Name: "test", Endpoint: "https://example.invalid/music"}
			if err := ValidateSource(spec); err != nil {
				t.Fatal(err)
			}
			d := Describe(spec)
			caps := CapSearch | CapResolve | CapCheck
			if kind == "jellyfin" {
				caps |= CapDownload
			}
			if !d.NeedsKey || d.Capabilities != caps || d.ID == "" {
				t.Fatal("incorrect capabilities")
			}
			spec.Name = "renamed"
			if Describe(spec).ID != d.ID {
				t.Fatal("changed identity")
			}
			cfg := DefaultConfig()
			cfg.Sources = []SourceConfig{spec}
			if m, err := New(cfg, nil); m != nil || err != nil {
				t.Fatal("import activated source")
			}
			if err := CheckSource(t.Context(), spec, 1000); err == nil || !strings.Contains(err.Error(), "credential") {
				t.Fatal("missing credential must fail before contact")
			}
			for _, addr := range []string{"https://example.invalid/music?", "https://example.invalid/#", "https://user@example.invalid", "https://example.invalid/a/%2e%2E/b", "https://example.invalid/a/%252f", "https://example.invalid/a%2fb", "http://example.invalid"} {
				spec.Endpoint = addr
				if ValidateSource(spec) == nil {
					t.Error("unsafe endpoint accepted")
				}
			}
		})
	}
}

// Cancellation reaches an outstanding catalogue request for every protocol.
func TestPrivateSearchCancel(t *testing.T) {
	for _, kind := range []string{"webdav", "navidrome", "jellyfin", "openlist"} {
		t.Run(kind, func(t *testing.T) {
			started := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/Users/Me" {
					fmt.Fprint(w, `{"Id":"me"}`)
					return
				}
				// Read the POST/PROPFIND body before waiting for client disconnection.
				if r.Body != nil {
					r.Body.Close()
				}
				close(started)
				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
					t.Error("catalogue not cancelled")
				}
			}))
			defer srv.Close()
			t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":%q,"endpoint":%q,"username":"user","password":"pass","token":"token"}]`, kind, srv.URL))
			s, err := registeredSource(SourceConfig{Type: kind, Name: "test", Endpoint: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := s.Search(ctx, "song"); done <- err }()
			select {
			case <-started:
				cancel()
			case <-ctx.Done():
				t.Fatal("search not started")
			}
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal("lost cancellation", err)
			}
		})
	}
}

func TestSafeLibraryURLPath(t *testing.T) {
	allowed := []string{
		"/dav/%e6%99%b4%e5%a4%a9.flac",
		"/dav/%E6%99%B4%E5%A4%A9.flac",
		"/dav/%e5%91%a8%e6%9d%b0%e4%bc%a6%20%28Live%29%27s.flac",
		"/dav/Don%27t%20Stop%20%28Remix%29.mp3",
		"/dav/Dr.%20Dre%20%5B24bit%5D.wav",
		"https://example.invalid/d/%e6%99%b4%e5%a4%a9%20%28Live%29.flac?sign=abc%2Fdef",
	}
	for _, raw := range allowed {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if !safeLibraryURLPath(u) {
			t.Errorf("expected allowed URL path: %q", raw)
		}
	}

	rejected := []string{
		"/dav/a%2fb.flac",
		"/dav/a%2Fb.flac",
		"/dav/a%5cb.flac",
		"/dav/a%5Cb.flac",
		"/dav/a%252fb.flac",
		"/dav/a%25b.flac",
		"/dav/a%00b.flac",
		"/dav/%2e/song.flac",
		"/dav/%2E/song.flac",
		"/dav/%2e%2e/secret.flac",
		"/dav/%2e%2E/secret.flac",
		"/dav/.%2e/secret.flac",
		"/dav/%2e./secret.flac",
		"/dav/../secret.flac",
		"/dav/./song.flac",
		"/dav//song.flac",
		"/dav/a%0ab.flac",
	}
	for _, raw := range rejected {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if safeLibraryURLPath(u) {
			t.Errorf("expected rejected URL path: %q", raw)
		}
	}
}

func TestPrivateWebDAVAndOpenListUTF8AndSymbols(t *testing.T) {
	t.Run("webdav", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == "PROPFIND" && r.URL.Path == "/dav/":
				w.Header().Set("Content-Type", "application/xml; charset=utf-8")
				w.WriteHeader(http.StatusMultiStatus)
				_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?>
<d:multistatus xmlns:d="DAV:">
  <d:response><d:href>/dav/</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/%e6%99%b4%e5%a4%a9.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/%e5%91%a8%e6%9d%b0%e4%bc%a6%20%28Live%29%27s.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/%e4%b8%93%e8%be%91/</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/bad%2fname.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/bad%5cname.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/bad%252fname.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/bad%00.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/%2e%2e/escape.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/%2e/dot.flac</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
</d:multistatus>`)
			case r.Method == "PROPFIND" && r.URL.Path == "/dav/专辑/":
				w.Header().Set("Content-Type", "application/xml; charset=utf-8")
				w.WriteHeader(http.StatusMultiStatus)
				_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?>
<d:multistatus xmlns:d="DAV:">
  <d:response><d:href>/dav/%e4%b8%93%e8%be%91/</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop></d:propstat></d:response>
  <d:response><d:href>/dav/%e4%b8%93%e8%be%91/Don%27t%20Stop%20%28Remix%29.mp3</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>
</d:multistatus>`)
			case r.Method == http.MethodGet:
				_, _ = io.WriteString(w, "AUDIO:"+r.URL.Path)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		endpoint := srv.URL + "/dav"
		t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":"webdav","endpoint":%q,"username":"u","password":"p"}]`, endpoint))
		s, err := registeredSource(SourceConfig{Type: "webdav", Name: "dav", Endpoint: endpoint})
		if err != nil {
			t.Fatal(err)
		}
		tracks, err := s.Search(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		if len(tracks) != 3 {
			t.Fatalf("got %d tracks (%+v), want 3 valid UTF-8/symbol tracks only", len(tracks), tracks)
		}
		gotTitles := map[string]Track{}
		for _, tr := range tracks {
			gotTitles[tr.Title] = tr
		}
		for _, want := range []string{"晴天", "周杰伦 (Live)'s", "Don't Stop (Remix)"} {
			tr, ok := gotTitles[want]
			if !ok {
				t.Fatalf("missing expected track %q in %+v", want, tracks)
			}
			res, err := s.Resolve(t.Context(), tr)
			if err != nil {
				t.Fatalf("resolve %q: %v", want, err)
			}
			resp, err := res.Client.Get(res.URL)
			if err != nil {
				t.Fatalf("stream %q: %v", want, err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if !strings.HasPrefix(string(body), "AUDIO:/dav/") {
				t.Fatalf("unexpected stream body for %q: %q", want, string(body))
			}
		}
	})

	t.Run("openlist", func(t *testing.T) {
		var rawURL atomic.Value
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/fs/list":
				fmt.Fprint(w, `{"code":200,"data":{"total":1,"content":[{"name":"晴天 (Live)'s.flac","is_dir":false}]}}`)
			case "/api/fs/get":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"code": 200,
					"data": map[string]any{
						"name":    "晴天 (Live)'s.flac",
						"is_dir":  false,
						"raw_url": rawURL.Load().(string),
					},
				})
			default:
				if strings.HasPrefix(r.URL.Path, "/d/") {
					_, _ = io.WriteString(w, "OK:"+r.URL.Path)
					return
				}
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":"openlist","endpoint":%q,"token":"tok"}]`, srv.URL))
		s, err := registeredSource(SourceConfig{Type: "openlist", Name: "ol", Endpoint: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		tracks, err := s.Search(t.Context(), "晴天")
		if err != nil || len(tracks) != 1 {
			t.Fatalf("openlist search: %v %+v", err, tracks)
		}

		// Lowercase UTF-8 + (Live) + ' + signed query must be accepted.
		rawURL.Store(srv.URL + "/d/%e6%99%b4%e5%a4%a9%20%28Live%29%27s.flac?sign=sig%2F123")
		res, err := s.Resolve(t.Context(), tracks[0])
		if err != nil {
			t.Fatalf("openlist resolve valid UTF-8/symbols: %v", err)
		}
		resp, err := res.Client.Get(res.URL)
		if err != nil {
			t.Fatalf("openlist stream: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != "OK:/d/晴天 (Live)'s.flac" {
			t.Fatalf("unexpected openlist stream body: %q", string(body))
		}

		// Path traversal & encoded separator/dot/null smuggling must still be rejected.
		for _, badPath := range []string{
			"/d/a%2fb.flac",
			"/d/a%2Fb.flac",
			"/d/a%5cb.flac",
			"/d/a%5Cb.flac",
			"/d/a%252fb.flac",
			"/d/a%00.flac",
			"/d/%2e/song.flac",
			"/d/%2e%2e/secret.flac",
			"/d/.%2E/secret.flac",
			"/d/%2e./secret.flac",
			"/d/../secret.flac",
		} {
			rawURL.Store(srv.URL + badPath)
			if _, err := s.Resolve(t.Context(), tracks[0]); err == nil {
				t.Errorf("openlist accepted unsafe raw_url path %q", badPath)
			}
		}
	})
}

func TestFileLibraryIncrementalCacheAndCap(t *testing.T) {
	var listCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/fs/list":
			listCalls.Add(1)
			fmt.Fprint(w, `{"code":200,"data":{"total":3,"content":[
				{"name":"Alpha.flac","is_dir":false},
				{"name":"Beta.flac","is_dir":false},
				{"name":"Gamma.flac","is_dir":false}
			]}}`)
		case "/api/fs/get":
			var req struct{ Path string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			name := req.Path[strings.LastIndex(req.Path, "/")+1:]
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{
					"name":    name,
					"is_dir":  false,
					"raw_url": "http://" + r.Host + "/d/" + url.PathEscape(name),
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":"openlist","endpoint":%q,"token":"tok"}]`, srv.URL))
	newLib := func() *fileLibrary {
		s, err := registeredSource(SourceConfig{Type: "openlist", Name: "ol", Endpoint: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		return s.(*fileLibrary)
	}
	keyFor := func(p string) string {
		sum := sha256.Sum256([]byte(p))
		return hex.EncodeToString(sum[:])
	}

	// 1. Subsequent searches merge instead of clearing earlier mappings, and cache
	//    non-matching audio paths seen along the way.
	lib := newLib()
	alphaTracks, err := lib.Search(t.Context(), "alpha")
	if err != nil || len(alphaTracks) != 1 {
		t.Fatalf("search alpha: %v %+v", err, alphaTracks)
	}
	betaTracks, err := lib.Search(t.Context(), "beta")
	if err != nil || len(betaTracks) != 1 {
		t.Fatalf("search beta: %v %+v", err, betaTracks)
	}
	beforeResolve := listCalls.Load()
	for _, tr := range []Track{alphaTracks[0], betaTracks[0], {Key: keyFor("/Gamma.flac"), Title: "Gamma", Codec: "flac"}} {
		if _, err := lib.Resolve(t.Context(), tr); err != nil {
			t.Fatalf("cached resolve %q: %v", tr.Title, err)
		}
	}
	if listCalls.Load() != beforeResolve {
		t.Fatalf("Resolve rescanned after Search: listCalls %d -> %d", beforeResolve, listCalls.Load())
	}

	// 2. Cold Resolve caches all audio paths discovered during its scan so
	//    subsequent queue items resolve without per-track full rescans.
	listCalls.Store(0)
	cold := newLib()
	for _, p := range []string{"/Alpha.flac", "/Beta.flac", "/Gamma.flac"} {
		if _, err := cold.Resolve(t.Context(), Track{Key: keyFor(p), Codec: "flac"}); err != nil {
			t.Fatalf("cold resolve %s: %v", p, err)
		}
	}
	if got := listCalls.Load(); got != 1 {
		t.Fatalf("cold queue resolve performed %d directory scans, want 1", got)
	}

	// 3. Cache stays bounded at maxFileCache (4096) and evicts oldest entries.
	capped := newLib()
	batch := make([]cachedFile, 0, maxFileCache+128)
	for i := 0; i < maxFileCache+128; i++ {
		p := fmt.Sprintf("/track-%05d.flac", i)
		batch = append(batch, cachedFile{id: keyFor(p), path: p})
	}
	capped.cacheFiles(batch)
	capped.mu.Lock()
	defer capped.mu.Unlock()
	if len(capped.files) != maxFileCache || len(capped.order) != maxFileCache {
		t.Fatalf("cache size=%d order=%d, want %d", len(capped.files), len(capped.order), maxFileCache)
	}
	if _, stillHasOldest := capped.files[batch[0].id]; stillHasOldest {
		t.Fatal("oldest entry was not evicted past cache cap")
	}
	if got := capped.files[batch[len(batch)-1].id]; got != batch[len(batch)-1].path {
		t.Fatalf("newest entry missing from cache: got %q", got)
	}
}
