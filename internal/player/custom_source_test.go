package player

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/netease"
)

// The audio frames, not the URL or the first frame alone, set the quality.
func TestSourceMP3Quality(t *testing.T) {
	cbr, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	vbr, err := os.ReadFile("testdata/vbr.mp3")
	if err != nil {
		t.Fatal(err)
	}
	// A valid 320 kbps, 48 kHz silent Layer III frame with empty granules.
	frame := make([]byte, 960)
	copy(frame, []byte{0xff, 0xfb, 0xe4, 0})
	high := bytes.Repeat(frame, 125)
	for _, tc := range []struct {
		data    []byte
		minimum int
		ms      int64
		want    bool
	}{
		{high, 320, 3000, true},
		{high, 0, 3000, false},
		{high, 192, 180000, false},
		{append(frame, cbr...), 192, 5000, false},
		{cbr, 192, 5000, false},
		{cbr, 128, 5000, true},
		{vbr, 192, 8000, false},
		{vbr, 48, 8000, true},
		{cbr[:len(cbr)-1], 128, 5000, false},
	} {
		dl := downloaded(tc.data)
		info, s, err := openSourceAudio(dl, tc.ms, tc.minimum)
		if (err == nil) != tc.want {
			t.Fatalf("size=%d min=%d ms=%d accepted=%t err=%v", len(tc.data), tc.minimum, tc.ms, err == nil, err)
		}
		if err == nil {
			frames, err := decodeSource(t.Context(), s)
			if err != nil {
				t.Fatal(err)
			}
			measured, err := probeMP3(dl, id3Size(dl), dl.totalSize(), true)
			if err != nil || measured.frames != frames || measured.kbps < tc.minimum || info.Type != "mp3" || netease.Lossless(info.Level) {
				t.Fatalf("info=%+v decoded=%d measured=%+v err=%v", info, frames, measured, err)
			}
		}
		dl.Close()
	}
	dl := downloaded(high[:len(high)-1])
	defer dl.Close()
	if _, err := probeMP3(dl, 0, dl.totalSize(), true); err == nil {
		t.Fatal("partial final frame accepted")
	}
}

// Lossy custom source playback accepts M4A/AAC streams when minKbps > 0 and rejects them in lossless-only mode.
func TestSourceAACQuality(t *testing.T) {
	m4a, err := os.ReadFile("testdata/sine.m4a")
	if err != nil {
		t.Fatal(err)
	}
	dl0 := downloaded(m4a)
	if _, _, err := openSourceAudio(dl0, 0, 0); err == nil {
		dl0.Close()
		t.Fatal("lossless-only mode accepted M4A")
	}
	dl0.Close()

	dl := downloaded(m4a)
	defer dl.Close()
	info, s, err := openSourceAudio(dl, 0, 128)
	if err != nil {
		t.Fatalf("openSourceAudio M4A: %v", err)
	}
	defer s.Close()
	if info.Type != "m4a" || info.SourceQuality != "AAC (M4A)" {
		t.Fatalf("unexpected info: %+v", info)
	}
}

// A truncated FLAC still opens, but an end-to-end check must reject it.
func TestCheckFullSource(t *testing.T) {
	flac, err := os.ReadFile("testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{flac, flac[:len(flac)/2]} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/resolve" {
				fmt.Fprintf(w, `{"url":"http://%s/audio"}`, r.Host)
				return
			}
			w.Write(data)
		}))
		p := fallbackPlayer(t, netease.ErrUnavailable, srv.URL+"/resolve")
		m := p.CustomSources.Load()
		q := customsource.Track{ID: 32}
		if _, err := CheckCustomSource(t.Context(), m, q); err != nil {
			t.Fatal(err)
		}
		got, err := CheckFullSource(t.Context(), m, q)
		srv.Close()
		if (err == nil) != (len(data) == len(flac)) || err == nil && !strings.Contains(got, "FLAC") {
			t.Fatalf("bytes=%d result=%q err=%v", len(data), got, err)
		}
	}
}

func fallbackPlayer(t *testing.T, original error, endpoints ...string) *Player {
	t.Helper()
	prev := songURL
	t.Cleanup(func() { songURL = prev })
	songURL = func(context.Context, int64, string) (*netease.Stream, error) { return nil, original }
	var sources []string
	for _, endpoint := range endpoints {
		sources = append(sources, fmt.Sprintf(`{"type":"http","enabled":true,"name":"Test","endpoint":%q}`, endpoint))
	}
	config := `{"version":1,"enabled":true,"sources":[` + strings.Join(sources, ",") + `]}`
	path := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := customsource.Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := &Player{Cache: NewCache(t.TempDir(), 1<<28)}
	p.CustomSources.Store(m)
	return p
}

// A preview, missing rights or failed lookup uses the first valid lossless file and leaves the native cache alone.
func TestCustomSourceOpensFallback(t *testing.T) {
	audio := wavFile(2, 24, false, true, 96000)
	for _, original := range []error{netease.ErrUnavailable, netease.ErrNoCopyright, &netease.StreamError{Song: true}, &netease.StreamError{Cause: context.DeadlineExceeded}} {
		t.Run(original.Error(), func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.UserAgent() == netease.UserAgent {
					t.Error("sent NetEase headers")
				}
				switch r.URL.Path {
				case "/one", "/two":
					attempts.Add(1)
					var q customsource.Track
					if json.NewDecoder(r.Body).Decode(&q) != nil || q.ID != 72 || q.Title != "歌曲" || strings.Join(q.Artists, ",") != "甲,乙" || q.Album != "专辑" || q.DurationMS != 1000 || q.Quality != "lossless" {
						t.Errorf("wrong request: %+v", q)
					}
					fmt.Fprintf(w, `{"url":"http://%s%s/audio?token=test","format":"wav"}`, r.Host, r.URL.Path)
				case "/one/audio":
					io.WriteString(w, "not really audio")
				case "/two/audio":
					w.Write(audio)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			}))
			defer srv.Close()
			p := fallbackPlayer(t, original, srv.URL+"/one", srv.URL+"/two")
			track := netease.Track{ID: 72, Name: "歌曲", Artists: []netease.Artist{{Name: "甲"}, {Name: "乙"}}, Album: netease.Album{Name: "专辑"}, Duration: 1000}
			ctx, cancel := context.WithCancel(t.Context())
			info, s, err := p.openContext(ctx, track, "exhigh")
			cancel()
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if attempts.Load() != 2 || info.Type != "wav" || info.Level != "hires" || info.URL != "" {
				t.Fatalf("attempts=%d info=%+v", attempts.Load(), info)
			}
			if n, err := s.Read(make([]float32, 2048)); err != nil || n != 2048 {
				t.Fatalf("read: %d %v", n, err)
			}
			if err := s.SetPosition(48000); err != nil {
				t.Fatal(err)
			}
			if n, err := s.Read(make([]float32, 2048)); err != nil || n != 2048 {
				t.Fatalf("seek: %d %v", n, err)
			}
			dl, _ := s.source()
			dl.waitFor(int64(len(audio)))
			if entries, err := os.ReadDir(p.Cache.Dir()); err != nil || len(entries) != 0 {
				t.Fatalf("cache: %v %v", entries, err)
			}
		})
	}
}

// Headers and the first audio frame must pass even when the resolver says the file is lossless.
func TestCustomSourceLosslessOnly(t *testing.T) {
	flac, err := os.ReadFile("testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	mp3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	cd := wavFile(2, 16, false, false, 44100)
	for _, tc := range []struct {
		name string
		data []byte
		ms   int64
		want bool
	}{
		{"flac", flac, 0, true}, {"cd", cd, 1000, true}, {"mp3", mp3, 0, false},
		{"low rate", wavFile(2, 16, false, false, 32000), 1000, false},
		{"low depth", wavFile(2, 8, false, false, 44100), 1000, false},
		{"short preview", cd, 180000, false}, {"truncated flac", flac[:50], 0, false},
		{"wrong edition", flac, 180000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dl := downloaded(tc.data)
			defer dl.Close()
			_, s, err := openLossless(dl, tc.ms)
			if (err == nil) != tc.want {
				t.Fatalf("accepted=%v, err=%v", err == nil, err)
			}
			if err == nil {
				if n, err := s.Read(make([]float32, 1024)); err != nil || n == 0 {
					t.Fatalf("read %d: %v", n, err)
				}
			}
		})
	}
}

// A healthy native address and private, non-song, cancelled or disabled loads never contact the resolver.
func TestCustomSourceNoDisclosure(t *testing.T) {
	var called atomic.Int32
	audio := wavFile(2, 16, false, false, 44100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/native" {
			w.Write(audio)
			return
		}
		called.Add(1)
		w.WriteHeader(404)
	}))
	defer srv.Close()
	p := fallbackPlayer(t, netease.ErrUnavailable, srv.URL)
	for _, tr := range []netease.Track{{ID: 1, ProgramID: 7}, {ID: 2, Privilege: &netease.Privilege{Cs: true}}, {ID: -1}, {ID: 3, LocalPath: filepath.Join(t.TempDir(), "missing.wav")}} {
		if _, _, err := p.open(tr, "standard"); err == nil {
			t.Fatal("unexpected playable file")
		}
	}
	tr := netease.Track{ID: 5}
	songURL = func(context.Context, int64, string) (*netease.Stream, error) {
		return &netease.Stream{URL: srv.URL + "/native", Type: "wav", Level: "lossless"}, nil
	}
	_, s, err := p.open(tr, "standard")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	tr.ID++
	songURL = func(context.Context, int64, string) (*netease.Stream, error) { return nil, context.Canceled }
	if _, _, err = p.open(tr, "standard"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	p.CustomSources.Store(nil)
	songURL = func(context.Context, int64, string) (*netease.Stream, error) { return nil, netease.ErrUnavailable }
	if _, _, err = p.open(tr, "standard"); err != netease.ErrUnavailable {
		t.Fatal(err)
	}
	if called.Load() != 0 {
		t.Fatal("unexpected custom request")
	}
}

// Failure of the audio GET must preserve the original retry/skip decision and may not follow redirects.
func TestCustomSourceKeepsOriginalError(t *testing.T) {
	var followed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resolve":
			fmt.Fprintf(w, `{"url":"http://%s/audio"}`, r.Host)
		case "/audio":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		default:
			followed.Store(true)
		}
	}))
	defer srv.Close()
	original := &netease.StreamError{Code: 503}
	p := fallbackPlayer(t, original, srv.URL+"/resolve")
	if _, _, err := p.open(netease.Track{ID: 1}, "standard"); err != original || followed.Load() {
		t.Fatalf("error %v, redirected=%v", err, followed.Load())
	}
}

// Changing songs during a stalled audio response closes the request and never starts another source.
func TestCustomSourceCancelAudio(t *testing.T) {
	started := make(chan struct{})
	var next atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resolve":
			fmt.Fprintf(w, `{"url":"http://%s/audio"}`, r.Host)
		case "/audio":
			close(started)
			<-r.Context().Done()
		default:
			next.Store(true)
		}
	}))
	defer srv.Close()
	p := fallbackPlayer(t, netease.ErrUnavailable, srv.URL+"/resolve", srv.URL+"/next")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, _, err := p.openContext(ctx, netease.Track{ID: 7}, "lossless"); done <- err }()
	select {
	case <-started:
		cancel()
	case err := <-done:
		t.Fatalf("audio did not start: %v", err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) || next.Load() {
		t.Fatalf("err %v, next=%v", err, next.Load())
	}
}

// A failed audio request must not expose the signed address in a playback error.
func TestCustomSourceRedactsTransportErrors(t *testing.T) {
	client := customsource.AudioClient()
	client.Transport = navigationTransport(func(r *http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	})
	dl := startDownloadWithClient("https://library.test/song?token=secret", 0, nil, nil, nil, client)
	defer dl.Close()
	dl.waitFor(1)
	err := dl.errSnapshot()
	if !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "secret") || strings.Contains(dl.logHost(), "library.test") {
		t.Fatalf("error or host escaped redaction: %v %q", err, dl.logHost())
	}
	if _, ok := retryWait(err, 4); !ok {
		t.Fatal("redaction changed retry policy")
	}
}

// The original service's own timeout could otherwise exhaust the whole load deadline.
func TestCustomSourceReserveTime(t *testing.T) {
	p := fallbackPlayer(t, netease.ErrUnavailable, "http://127.0.0.1:8080/resolve")
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		songURL = func(c context.Context, _ int64, _ string) (*netease.Stream, error) { <-c.Done(); return nil, c.Err() }
		_, err := p.playbackURL(ctx, netease.Track{ID: 1}, "standard")
		if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			t.Fatal("no time left for resolver")
		}
	})
}
