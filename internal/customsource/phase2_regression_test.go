package customsource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSearchPlayableSetsSourceName(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tracks":[{"id":1,"title":"Song","artists":["Artist"],"durationMs":180000}]}`))
		case "/resolve":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"url":"` + srv.URL + `/audio.flac","format":"flac","durationMs":180000}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Sources = []SourceConfig{{
		Name:     "AlphaSource",
		Type:     "http",
		Enabled:  true,
		Endpoint: srv.URL + "/resolve",
	}}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	var gotSourceName string
	tracks, err := m.SearchPlayable(context.Background(), "Song", func(_ context.Context, r Result) (int64, error) {
		gotSourceName = r.SourceName
		return 180000, nil
	}, nil)
	if err != nil {
		t.Fatalf("SearchPlayable: %v", err)
	}
	if len(tracks) != 1 {
		t.Fatalf("len(tracks) = %d, want 1", len(tracks))
	}
	if gotSourceName != "AlphaSource" {
		t.Fatalf("Result.SourceName = %q, want %q", gotSourceName, "AlphaSource")
	}
}

func TestSearchFaultsDisabledExcludedAndNoInfiniteRetry(t *testing.T) {
	var disabledHits, rateLimitHits, badJSONHits, truncatedHits atomic.Int32

	disabledSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		disabledHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer disabledSrv.Close()

	rateLimitSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rateLimitHits.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer rateLimitSrv.Close()

	badJSONSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badJSONHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tracks":[`)) // truncated/malformed JSON
	}))
	defer badJSONSrv.Close()

	timeoutSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		truncatedHits.Add(1)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer timeoutSrv.Close()

	cfg := DefaultConfig()
	cfg.TimeoutMS = 120
	cfg.TotalTimeoutMS = 400
	cfg.Sources = []SourceConfig{
		{Name: "Disabled", Type: "http", Enabled: false, Endpoint: disabledSrv.URL + "/resolve"},
		{Name: "RateLimited", Type: "http", Enabled: true, Endpoint: rateLimitSrv.URL + "/resolve"},
		{Name: "BadJSON", Type: "http", Enabled: true, Endpoint: badJSONSrv.URL + "/resolve"},
		{Name: "SlowTimeout", Type: "http", Enabled: true, Endpoint: timeoutSrv.URL + "/resolve"},
	}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := m.Search(context.Background(), "query"); err == nil {
		t.Fatal("expected error when all enabled sources fail")
	}
	if disabledHits.Load() != 0 {
		t.Fatalf("disabled source received %d requests, want 0", disabledHits.Load())
	}
	if rateLimitHits.Load() != 1 || badJSONHits.Load() != 1 || truncatedHits.Load() != 1 {
		t.Fatalf("unexpected retry counts: 429=%d badJSON=%d timeout=%d (want 1 each)",
			rateLimitHits.Load(), badJSONHits.Load(), truncatedHits.Load())
	}

	// Second search immediately after 429 + timeout must respect cooldown on cooled sources.
	_, _ = m.Search(context.Background(), "query")
	if rateLimitHits.Load() != 1 {
		t.Fatalf("429 source was hit again during Retry-After cooldown: %d", rateLimitHits.Load())
	}
	if truncatedHits.Load() != 1 {
		t.Fatalf("timed-out source was hit again during cooldown: %d", truncatedHits.Load())
	}
}
