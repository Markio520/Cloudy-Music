package player

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func waitIntegrity(t *testing.T, d *download) (string, error) {
	t.Helper()
	defer d.Close()
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		d.mu.Lock()
		if d.done {
			data, err := string(d.data), d.err
			d.mu.Unlock()
			return data, err
		}
		d.mu.Unlock()
		time.Sleep(time.Millisecond)
	}
	t.Fatal("transfer did not stop")
	return "", nil
}

func TestResumeIntegrity(t *testing.T) {
	for _, tc := range []struct {
		name, span, etag string
		ok               bool
	}{
		{"confirmed-total", "bytes 4-7/*", `"one"`, true},
		{"correct", "bytes 4-7/8", `"one"`, true},
		{"wrong-offset", "bytes 3-6/8", `"one"`, false},
		{"different-length", "bytes 4-7/9", `"one"`, false},
		{"bad-end", "bytes 4-6/8", `"one"`, false},
		{"missing-range", "", `"one"`, false},
		{"changed-entity", "bytes 4-7/8", `"two"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var validated atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") == "" {
					w.Header().Set("ETag", `"one"`)
					w.Header().Set("Content-Length", "8")
					io.WriteString(w, "abcd")
					return
				}
				validated.Store(r.Header.Get("If-Range") == `"one"` && r.Header.Get("Range") == "bytes=4-")
				w.Header().Set("ETag", tc.etag)
				if tc.span != "" {
					w.Header().Set("Content-Range", tc.span)
				}
				w.WriteHeader(http.StatusPartialContent)
				io.WriteString(w, "efgh")
			}))
			defer srv.Close()
			got, err := waitIntegrity(t, startDownload(srv.URL, 8, nil, nil, nil))
			if tc.ok && (err != nil || got != "abcdefgh") || !tc.ok && (err == nil || got != "abcd") {
				t.Fatalf("unexpected bytes %q, err %v", got, err)
			}
			if !validated.Load() {
				t.Error("resume ignored original strong validator")
			}
		})
	}
}

func TestStreamRefusesHTTPDowngrade(t *testing.T) {
	var hits atomic.Int32
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "plain")
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, plain.URL, http.StatusFound) }))
	defer secure.Close()
	got, err := waitIntegrity(t, startDownloadWithClient(secure.URL, 0, nil, nil, nil, secure.Client()))
	if err == nil || got != "" || hits.Load() != 0 {
		t.Fatal("redirect downgraded HTTPS")
	}
	// An HTTP-only listener cannot complete TLS. Never retry a signed URL in plaintext.
	got, err = waitIntegrity(t, startDownload("https"+plain.URL[4:], 0, nil, nil, nil))
	if err == nil || got != "" || hits.Load() != 0 {
		t.Fatal("TLS failure downgraded HTTPS")
	}
}

func TestChunkedResumeCorrectsCatalogSize(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprint("changed=", changed), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("ETag", `W/"one"`)
				if r.Header.Get("Range") == "" {
					w.(http.Flusher).Flush()
					io.WriteString(w, "abcd")
					w.(http.Flusher).Flush()
					// Abort before the terminating chunk, so the client has no HTTP size.
					panic(http.ErrAbortHandler)
				}
				if r.Header.Get("If-Range") != "" {
					t.Error("weak tag sent as If-Range")
				}
				if changed {
					w.Header().Set("ETag", `W/"two"`)
				}
				w.Header().Set("Content-Range", "bytes 4-7/8")
				w.WriteHeader(http.StatusPartialContent)
				io.WriteString(w, "efgh")
			}))
			defer srv.Close()
			d := startDownload(srv.URL, 7, nil, nil, nil)
			got, err := waitIntegrity(t, d)
			if changed {
				if got != "abcd" || err == nil {
					t.Errorf("mixed entities %q: %v", got, err)
				}
			} else if got != "abcdefgh" || err != nil || d.totalSize() != 8 {
				t.Errorf("resume failed %q: %v", got, err)
			}
		})
	}
}

func TestAudioEntityTag(t *testing.T) {
	for _, values := range [][]string{{`"one", "two"`}, {`"one"`, `"two"`}, {`"space here"`}, {`"not"valid"`}, {"broken"}} {
		h := http.Header{}
		for _, v := range values {
			h.Add("ETag", v)
		}
		if audioEntityTag(h) != "" {
			t.Fatal("invalid validator", values)
		}
	}
}

func TestResumeLearnsLaterValidator(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Range") {
		case "":
			w.Header().Set("Content-Length", "12")
			io.WriteString(w, "abcd")
		case "bytes=4-":
			w.Header().Set("Content-Range", "bytes 4-11/12")
			w.Header().Set("Content-Length", "8")
			w.Header().Set("ETag", `"one"`)
			w.WriteHeader(http.StatusPartialContent)
			io.WriteString(w, "efgh")
		case "bytes=8-":
			if r.Header.Get("If-Range") != `"one"` {
				t.Error("missing learned validator")
			}
			w.Header().Set("Content-Range", "bytes 8-11/12")
			w.Header().Set("ETag", `"two"`)
			w.WriteHeader(http.StatusPartialContent)
			io.WriteString(w, "ijkl")
		default:
			t.Error("unexpected resume")
		}
	}))
	defer srv.Close()
	got, err := waitIntegrity(t, startDownload(srv.URL, 12, nil, nil, nil))
	if got != "abcdefgh" || err == nil {
		t.Fatalf("mixed entities %q, err=%v", got, err)
	}
}
