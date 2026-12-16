package player

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/netease"
)

// Loading, preloading and refreshing a restored song must stay offline without a service, even with a matching cached ID.
func TestIndependentOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		oldURL, oldLyrics, oldCover, oldMore, oldTransport := songURL, lyricsOf, fetchCover, MoreWords, http.DefaultTransport
		defer func() {
			songURL, lyricsOf, fetchCover, MoreWords, http.DefaultTransport = oldURL, oldLyrics, oldCover, oldMore, oldTransport
		}()
		songURL = func(context.Context, int64, string) (*netease.Stream, error) {
			t.Error("native URL lookup")
			return nil, context.Canceled
		}
		lyricsOf = func(int64) (netease.LyricTexts, error) {
			t.Error("native lyrics")
			return netease.LyricTexts{}, context.Canceled
		}
		fetchCover = func(netease.Track) ([]byte, error) { t.Error("native cover"); return nil, context.Canceled }
		MoreWords = func(netease.Track) []lyrics.Line { t.Error("external lyrics"); return nil }
		http.DefaultTransport = navigationTransport(func(r *http.Request) (*http.Response, error) {
			t.Errorf("unexpected request to %s", r.URL.Host)
			return nil, context.Canceled
		})
		tr := netease.Track{ID: 7, CustomLyrics: "[00:01]line", Album: netease.Album{PicURL: "https://p1.music.126.net/cover"}}
		p, ch := navigationPlayer(t, []netease.Track{tr})
		p.Independent = true
		p.LocalFile = func(netease.Track) string { t.Error("legacy ID match"); return "" }
		cacheNavigationTrack(t, p, tr.ID)
		p.startPreload(0)
		n := p.pre
		<-n.audio
		<-n.words.done
		<-n.art
		if n.err == nil || n.s != nil || n.cover != nil || len(n.words.lines) != 1 {
			t.Fatal("preload did not stay offline")
		}
		p.load(0)
		p.RefreshCover()
		p.ReloadLyrics(every)
		synctest.Wait()
		for len(ch) > 0 {
			(<-ch)()
		}
		if p.playing || p.loading || p.retryTimer != nil || !strings.Contains(p.Err(), "设置") || len(p.lyrics) != 1 || p.lyrics[0].Text != "line" {
			t.Fatalf("offline state: %q, lyrics=%v", p.Err(), p.lyrics)
		}
	})
}

// A configured library supplies audio and artwork without native lookup, redirects or cross-origin requests.
func TestIndependentLibrary(t *testing.T) {
	data := wavFile(2, 16, false, false, 44100)
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resolve":
			fmt.Fprintf(w, `{"url":"http://%s/audio"}`, r.Host)
		case "/audio":
			w.Write(data)
		case "/cover":
			w.Write(cover.Bytes())
		case "/redirect":
			http.Redirect(w, r, "/forbidden", 302)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	p := fallbackPlayer(t, netease.ErrUnavailable, srv.URL+"/resolve")
	p.Independent = true
	songURL = func(context.Context, int64, string) (*netease.Stream, error) {
		t.Fatal("native URL lookup")
		return nil, nil
	}
	tr := netease.Track{ID: 5, Name: "test", Album: netease.Album{PicURL: srv.URL + "/cover"}}
	st, s, err := p.open(tr, "exhigh")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if st.Type != "wav" || st.Level != "lossless" {
		t.Fatal(st)
	}
	if b, err := p.trackCover(t.Context(), tr); err != nil || !bytes.Equal(b, cover.Bytes()) {
		t.Fatalf("cover: %v", err)
	}
	for _, u := range []string{srv.URL + "/redirect", srv.URL + "/audio", "https://example.invalid/art"} {
		tr.Album.PicURL = u
		if b, err := p.trackCover(t.Context(), tr); err == nil || b != nil {
			t.Fatal("accepted unsafe cover")
		}
	}
}

// Local files use their own sidecar and the same lossless gate as downloaded files, regardless of extension.
func TestIndependentFiles(t *testing.T) {
	p := &Player{Independent: true}
	path := filepath.Join(t.TempDir(), "song.wav")
	if err := os.WriteFile(path, wavFile(2, 16, false, false, 44100), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "song.lrc"), []byte("[00:03]local"), 0600); err != nil {
		t.Fatal(err)
	}
	tr := netease.Track{ID: 44, LocalPath: path, Duration: 1000}
	words := p.startLyrics(tr)
	<-words.done
	if len(words.lines) != 1 || words.lines[0].Text != "local" || words.lines[0].At != 3*time.Second {
		t.Fatal(words.lines)
	}
	st, s, err := p.open(tr, "standard")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if st.Path != path || CheckLosslessFile(path, 1000) != nil || CheckLosslessFile(path, 8000) == nil {
		t.Fatal("wrong file or duration")
	}
	if err := os.WriteFile(path, wavFile(2, 16, false, false, 32000), 0600); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"testdata/seek.mp3", path} {
		if _, _, err := p.open(netease.Track{LocalPath: f}, "standard"); err == nil || CheckLosslessFile(f, 0) == nil {
			t.Fatal("accepted low quality file")
		}
	}

	if err := os.WriteFile(path, wavFile(2, 16, false, false, 44100)[:10000], 0600); err != nil {
		t.Fatal(err)
	}
	if CheckLosslessFile(path, 0) == nil {
		t.Fatal("accepted partial WAV")
	}
	flac, err := os.ReadFile("testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckLosslessFile("testdata/seek.flac", 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, flac[:len(flac)/2], 0600); err != nil {
		t.Fatal(err)
	}
	if CheckLosslessFile(path, 0) == nil {
		t.Fatal("accepted partial FLAC")
	}
}

// An already posted retry must not resume an old selection after changing services.
func TestIndependentSourcesChanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, ch := navigationPlayer(t, []netease.Track{{ID: 1}, {ID: 2}})
		p.playing = true
		if !p.retryLoad(0, 1, context.DeadlineExceeded) {
			t.Fatal("missing retry")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if len(ch) == 0 {
			t.Fatal("retry not posted")
		}
		p.Independent = true
		p.startPreload(1)
		n := p.pre
		ctx, cancel := context.WithCancel(t.Context())
		p.cancelLoad = cancel
		p.SourcesChanged()
		for len(ch) > 0 {
			(<-ch)()
		}
		synctest.Wait()
		if p.pre != nil || p.loading || p.playing || p.retryTimer != nil || ctx.Err() == nil || n.starting.Err() == nil {
			t.Fatal("stale load survived source change")
		}
	})
}

// Replacing a service cancels both requests even when its resolver and artwork are still stalled.
func TestIndependentCancelPreload(t *testing.T) {
	started := make(chan string, 2)
	done := make(chan string, 2)
	cleanup := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		started <- r.URL.Path
		select {
		case <-r.Context().Done():
			done <- r.URL.Path
		case <-cleanup:
		}
	}))
	defer srv.Close()
	defer close(cleanup)
	p := fallbackPlayer(t, netease.ErrUnavailable, srv.URL+"/resolve")
	p.Independent = true
	p.Cue([]netease.Track{{ID: 1}, {ID: 2, Album: netease.Album{PicURL: srv.URL + "/cover"}}})
	p.startPreload(1)
	n := p.pre
	defer func() {
		if p.pre != nil {
			p.pre.discard()
		}
	}()
	wait := func(events <-chan string) {
		t.Helper()
		seen := map[string]bool{}
		for len(seen) < 2 {
			select {
			case path := <-events:
				seen[path] = true
			case <-time.After(3 * time.Second):
				t.Fatalf("requests observed: %v", seen)
			}
		}
		if !seen["/resolve"] || !seen["/cover"] {
			t.Fatal(seen)
		}
	}
	wait(started)
	p.CustomSources.Store(nil)
	p.SourcesChanged()
	wait(done)
	<-n.audio
	<-n.art
	if n.s != nil || n.err == nil || n.coverErr == nil || p.pre != nil {
		t.Fatal("old preload survived")
	}
}
