package customsource

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		name, in string
		want     time.Duration
	}{
		{"empty", "", 0},
		{"zero", "0", 0},
		{"negative", "-5", 0},
		{"seconds", "12", 12 * time.Second},
		{"padded", " 7 ", 7 * time.Second},
		{"invalid", "soon", 0},
		{"huge", "999999999", maxRetryAfter},
		{"future date", now.Add(45 * time.Second).Format(http.TimeFormat), 45 * time.Second},
		{"past date", now.Add(-45 * time.Second).Format(http.TimeFormat), 0},
		{"far date", now.Add(48 * time.Hour).Format(http.TimeFormat), maxRetryAfter},
	} {
		if got := parseRetryAfter(tc.in, now); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestStatusErrorCarriesRetryAfter(t *testing.T) {
	if err := checkStatus(http.StatusServiceUnavailable); err == nil || err.Error() != "HTTP 503" {
		t.Fatalf("checkStatus: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/seconds":
			w.Header().Set("Retry-After", "3")
		case "/date":
			w.Header().Set("Retry-After", time.Now().Add(60*time.Second).UTC().Format(http.TimeFormat))
		case "/bad":
			w.Header().Set("Retry-After", "nonsense")
		}
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	for _, tc := range []struct {
		path string
		min  time.Duration
		max  time.Duration
	}{
		{"/seconds", 3 * time.Second, 3 * time.Second},
		{"/date", 50 * time.Second, 60 * time.Second},
		{"/bad", 0, 0},
	} {
		src, err := newHTTPSource(SourceConfig{Type: "http", Name: "test", Endpoint: srv.URL + tc.path})
		if err != nil {
			t.Fatal(err)
		}
		_, err = src.Resolve(t.Context(), Track{})
		var se *statusError
		if !errors.As(err, &se) || se.Code != http.StatusTooManyRequests || err.Error() != "HTTP 429" ||
			se.RetryAfter < tc.min || se.RetryAfter > tc.max {
			t.Fatalf("%s: err=%v status=%+v", tc.path, err, se)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/seconds", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	err = readServiceJSON(AudioClient(), req, 1024, &out)
	var se *statusError
	if !errors.As(err, &se) || se.RetryAfter != 3*time.Second {
		t.Fatalf("readServiceJSON: %v %+v", err, se)
	}
	checkSrc, err := newHTTPSource(SourceConfig{Type: "http", Name: "check", Endpoint: srv.URL + "/seconds"})
	if err != nil {
		t.Fatal(err)
	}
	err = checkSrc.Check(t.Context())
	se = nil
	if !errors.As(err, &se) || se.RetryAfter != 3*time.Second {
		t.Fatalf("Check: %v %+v", err, se)
	}
}

func TestSearchSkipsCoolingSource(t *testing.T) {
	var aCalls, bCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a/search":
			aCalls.Add(1)
			w.Header().Set("Retry-After", "10")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/b/search":
			bCalls.Add(1)
			fmt.Fprint(w, `{"tracks":[{"id":1,"title":"song","artists":["artist"]}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := DefaultConfig()
	cfg.Enabled = true
	a := sourceAt(srv.URL + "/a")
	a.SearchEndpoint = srv.URL + "/a/search"
	b := sourceAt(srv.URL + "/b")
	b.SearchEndpoint = srv.URL + "/b/search"
	cfg.Sources = []SourceConfig{a, b}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.backoffBase = 20 * time.Millisecond
	tracks, err := m.Search(t.Context(), "song")
	if err != nil || len(tracks) != 1 || aCalls.Load() != 1 || bCalls.Load() != 1 {
		t.Fatalf("first search: tracks=%d err=%v a=%d b=%d", len(tracks), err, aCalls.Load(), bCalls.Load())
	}
	if m.available(m.sources[0].ID()) {
		t.Fatal("rate limited source stayed available")
	}
	tracks, err = m.Search(t.Context(), "song")
	if err != nil || len(tracks) != 1 || aCalls.Load() != 1 || bCalls.Load() != 2 {
		t.Fatalf("second search: tracks=%d err=%v a=%d b=%d", len(tracks), err, aCalls.Load(), bCalls.Load())
	}

	cfg.Sources = []SourceConfig{a}
	only, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	only.backoffBase = 20 * time.Millisecond
	if _, err := only.Search(t.Context(), "song"); err == nil {
		t.Fatal("first search succeeded on a 429 source")
	}
	before := aCalls.Load()
	if _, err := only.Search(t.Context(), "song"); err == nil || !strings.Contains(err.Error(), "temporarily unavailable") || aCalls.Load() != before {
		t.Fatalf("all-cooling search: err=%v calls=%d before=%d", err, aCalls.Load(), before)
	}
}

func TestFailureDelayBackoff(t *testing.T) {
	m := &Manager{backoffBase: 20 * time.Millisecond}
	if got := m.failureDelay(1, errors.New("x")); got != 20*time.Millisecond {
		t.Fatalf("failure 1: %v", got)
	}
	if got := m.failureDelay(2, errors.New("x")); got != 40*time.Millisecond {
		t.Fatalf("failure 2: %v", got)
	}
	if got := m.failureDelay(3, &statusError{Code: 429, RetryAfter: time.Second}); got != time.Second {
		t.Fatalf("retry-after floor: %v", got)
	}
	if got := m.failureDelay(1, &statusError{Code: 429, RetryAfter: time.Hour}); got != time.Hour {
		t.Fatalf("server retry-after should not be capped by local exponential max: %v", got)
	}
	plain := &Manager{}
	if got := plain.failureDelay(1, errors.New("x")); got != 15*time.Second {
		t.Fatalf("default base: %v", got)
	}
	if got := plain.failureDelay(100, errors.New("x")); got != maxBackoff {
		t.Fatalf("exponential cap: %v", got)
	}
}

func TestSearchBackoffRecoveryAndSuccessReset(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"tracks":[{"id":1,"title":"song"}]}`)
	}))
	defer srv.Close()
	cfg := DefaultConfig()
	cfg.Enabled = true
	spec := sourceAt(srv.URL + "/resolve")
	spec.SearchEndpoint = srv.URL + "/search"
	cfg.Sources = []SourceConfig{spec}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.backoffBase = 200 * time.Millisecond
	id := m.sources[0].ID()
	if _, err := m.Search(t.Context(), "song"); err == nil {
		t.Fatal("search succeeded while source was failing")
	}
	m.book().mu.Lock()
	h := m.book().sources[id]
	m.book().mu.Unlock()
	if h.failures != 1 || h.until.IsZero() || m.available(id) {
		t.Fatalf("failure was not cooled down: %+v available=%v", h, m.available(id))
	}
	deadline := time.Now().Add(2 * time.Second)
	for !m.available(id) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !m.available(id) {
		t.Fatal("backoff did not expire")
	}
	fail.Store(false)
	if _, err := m.Search(t.Context(), "song"); err != nil {
		t.Fatalf("recovered search: %v", err)
	}
	m.book().mu.Lock()
	h = m.book().sources[id]
	m.book().mu.Unlock()
	if h.failures != 0 || !h.until.IsZero() || !m.available(id) {
		t.Fatalf("success did not reset health: %+v", h)
	}
}

func TestCanceledSearchDoesNotCoolSource(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	cfg := DefaultConfig()
	cfg.Enabled = true
	spec := sourceAt(srv.URL + "/resolve")
	spec.SearchEndpoint = srv.URL + "/search"
	cfg.Sources = []SourceConfig{spec}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := m.Search(ctx, "q")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("request did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled search: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("search did not stop")
	}
	id := m.sources[0].ID()
	m.book().mu.Lock()
	h := m.book().sources[id]
	m.book().mu.Unlock()
	if h.failures != 0 || !m.available(id) {
		t.Fatalf("canceled request punished source: %+v", h)
	}
}

func TestSearchTimeoutCoolsSource(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	cfg := DefaultConfig()
	cfg.Enabled = true
	spec := sourceAt(srv.URL + "/resolve")
	spec.SearchEndpoint = srv.URL + "/search"
	spec.TimeoutMS = 30
	cfg.Sources = []SourceConfig{spec}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Search(t.Context(), "q"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout search: %v", err)
	}
	id := m.sources[0].ID()
	m.book().mu.Lock()
	h := m.book().sources[id]
	m.book().mu.Unlock()
	if h.failures != 1 || m.available(id) {
		t.Fatalf("timeout was not recorded: %+v available=%v", h, m.available(id))
	}
}

func TestTryReportsCoolingSource(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []SourceConfig{sourceAt(srv.URL + "/resolve")}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Try(t.Context(), Track{ID: 1}, nil); err == nil {
		t.Fatal("resolve succeeded on a 429 source")
	}
	err = m.Try(t.Context(), Track{ID: 2}, nil)
	if err == nil || !strings.Contains(err.Error(), "temporarily unavailable") || calls.Load() != 1 {
		t.Fatalf("cooling try: err=%v calls=%d", err, calls.Load())
	}
	if strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("error leaked endpoint: %v", err)
	}
}

func TestCheckSourceUsesPerSourceTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	spec := SourceConfig{Type: "http", Name: "slow", Endpoint: srv.URL + "/resolve", TimeoutMS: 30}
	start := time.Now()
	err := CheckSource(t.Context(), spec, 5000)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("per-source timeout: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("per-source timeout ignored: %v", time.Since(start))
	}
	spec.TimeoutMS = 60001
	if err := CheckSource(t.Context(), spec, 5000); err == nil {
		t.Fatal("accepted invalid source timeout")
	}
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	defer ok.Close()
	fallback := SourceConfig{Type: "http", Name: "ok", Endpoint: ok.URL + "/resolve"}
	if err := CheckSource(t.Context(), fallback, 1000); err != nil {
		t.Fatalf("fallback timeout: %v", err)
	}
}
