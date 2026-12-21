package download

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestJobQueueRestoreDoesNotAliasCallerSlice(t *testing.T) {
	var q JobQueue[string, strKey]
	callerFailed := []FailedJob[string]{
		{Item: "a", Reason: "err1"},
		{Item: "a", Reason: "err2"}, // duplicate key
		{Item: "b", Reason: "err3"},
	}
	q.Restore([]string{"a", "c"}, callerFailed)
	if len(callerFailed) != 3 || callerFailed[0].Item != "a" || callerFailed[1].Item != "a" {
		t.Fatalf("Restore mutated caller slice: %+v", callerFailed)
	}
	if len(q.Failed) != 1 || q.Failed[0].Item != "b" {
		t.Fatalf("q.Failed = %+v, want only [b]", q.Failed)
	}
	if len(q.Waiting) != 2 || q.Waiting[0] != "a" || q.Waiting[1] != "c" {
		t.Fatalf("q.Waiting = %+v, want [a c]", q.Waiting)
	}
}

func TestFetchCleansUpTempFileOnFaults(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "http500",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		},
		{
			name: "invalidAudioHead",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "audio/flac")
				_, _ = w.Write([]byte("<html>not audio</html>"))
			},
		},
		{
			name: "truncatedBody",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", "1024")
				_, _ = w.Write([]byte("fLaCshort"))
			},
		},
	}

	origResolve := resolveDownload
	defer func() { resolveDownload = origResolve }()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subDir := filepath.Join(dir, tc.name)
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			resolveDownload = func(_ context.Context, _ int64, _ string) (*model.Stream, error) {
				return &model.Stream{URL: srv.URL + "/track.flac", Type: "flac", Level: "lossless"}, nil
			}
			tr := model.Track{ID: 42, Name: "Test", Artists: []model.Artist{{Name: "Art"}}}
			if _, err := Fetch(context.Background(), tr, "lossless", subDir, nil); err == nil {
				t.Fatal("expected Fetch to fail")
			}
			entries, _ := os.ReadDir(subDir)
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".part") {
					t.Fatalf("leftover temp file %q after failed Fetch", e.Name())
				}
			}
		})
	}
}

func TestLayoutEscapesAllWindowsReservedDeviceNames(t *testing.T) {
	for _, dev := range []string{"CON", "COM4", "COM9", "LPT4", "LPT9"} {
		tr := model.Track{Name: dev}
		rel := (Layout{Name: "{title}"}).RelPath(tr, "flac")
		if rel != dev+"_.flac" {
			t.Fatalf("RelPath(%q) = %q, want %q", dev, rel, dev+"_.flac")
		}
	}
}
