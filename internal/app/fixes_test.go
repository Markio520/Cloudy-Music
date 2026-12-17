package app

import (
	"bytes"
	"errors"
	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func saveFixFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("NM_FIX_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

// A failed cover retries after backoff and becomes available without restarting.
func TestFixArtworkRetriesAfterFailure(t *testing.T) {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	requests := make(chan struct{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- struct{}{}
		if len(requests) == 1 {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		w.Write(pic.Bytes())
	}))
	defer server.Close()
	old := coverfile.Remote
	t.Cleanup(func() { coverfile.Remote = old })
	coverfile.Remote = func(raw string, limit int64) ([]byte, error) {
		if raw != server.URL {
			return nil, errors.New("unexpected cover URL")
		}
		resp, err := server.Client().Get(raw)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, errors.New("offline")
		}
		return io.ReadAll(resp.Body)
	}
	posted := make(chan func(), 4)
	c := newArtCache(func(fn func()) { posted <- fn })
	now := time.Unix(1e9, 0)
	c.now = func() time.Time { return now }
	c.get(server.URL, false)
	wait(t, posted, "failed cover")()
	if a := c.get(server.URL, false); a == nil || !a.failed || len(requests) != 1 {
		t.Fatal("failed cover did not back off")
	}
	now = now.Add(artRetry + time.Second)
	if c.get(server.URL, false) != nil {
		t.Fatal("expired failure was returned")
	}
	wait(t, posted, "retried cover")()
	if a := c.get(server.URL, false); a == nil || a.failed || a.bmp == nil || len(requests) != 2 {
		t.Fatal("cover was not recovered after retry")
	}
}
