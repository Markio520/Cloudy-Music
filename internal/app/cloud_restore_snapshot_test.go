package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Inject a real write between reading playback data and reading preferences.
// Both the writer and the reader use a temporary loopback server.
func TestFirstRestoreConcurrentPlayback(t *testing.T) {
	for _, mode := range []string{"preview", "preview busy", "confirm", "unselected", "busy", "revoke", "playback only", "profile only"} {
		t.Run(mode, func(t *testing.T) {
			d, r := firstRestoreFixture(t)
			u, err := url.Parse(d.Base)
			repairCheck(t, err)
			proxy := httputil.NewSingleHostReverseProxy(u)
			var profiles, extras atomic.Int32
			relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch req.URL.Path {
				case "/v1/profile":
					n := profiles.Add(1)
					if strings.HasSuffix(mode, "busy") || n == 1 {
						q := *r.extra.Queue
						q.PositionMS = int64(n) * 1000
						data, err := json.Marshal(q)
						if err == nil {
							_, err = exchangeCloudExtras(req.Context(), d, r.extra.After+int64(n)-1, []cloud.ExtraItem{{Kind: "queue", Payload: data}})
						}
						if err != nil {
							t.Error(err)
							w.WriteHeader(http.StatusBadGateway)
							return
						}
					}
				case "/v1/extras":
					if extras.Add(1) == 2 && mode == "revoke" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
				}
				req.Host = u.Host
				proxy.ServeHTTP(w, req)
			}))
			defer relay.Close()
			reader := d
			reader.Base = relay.URL
			r.dir = t.TempDir()
			r.queue = mode != "unselected" && mode != "profile only"
			r.history = mode != "profile only"
			r.preferences = mode != "playback only"
			if mode == "preview busy" {
				p, err := firstRestorePreview(t.Context(), reader)
				repairCheck(t, err)
				if !p.extraFailed || p.extra.Queue != nil || p.profile == nil || profiles.Load() != 2 {
					t.Fatal("unstable playback offered or independent profile hidden")
				}
				return
			}
			if mode == "preview" {
				p, err := firstRestorePreview(t.Context(), reader)
				repairCheck(t, err)
				if p.extra.Queue == nil || p.extra.Queue.PositionMS != 1000 || p.profile == nil {
					t.Fatal("preview mixed old playback and new profile")
				}
				return
			}
			if mode == "busy" {
				a := newTestApp()
				a.library.commands = make(chan libraryCommand, 1)
				posts := make(chan func(), 1)
				s := &a.privateCloud
				s.device, s.pendingBind, s.restore = reader, true, r
				s.summary = "1 首收藏 · 1 张歌单"
				s.postOverride = func(f func()) { posts <- f }
				a.startLibrarySync(r.dir, false)
				wait(t, posts, "busy playback")()
				if s.busy || !s.pendingBind || r.checking || r.notice != errRestoreChanging.Error() || profiles.Load() != 2 || !r.queue || !r.preferences || len(a.library.commands) != 0 {
					t.Fatal("ongoing changes must stop binding after one retry and preserve choices")
				}
				saveFixFrame(t, restoreRecheckView(t, a, r.dir, true), "restore-changing-dark.png")
				return
			}
			next, err := r.recheck(t.Context(), reader)
			switch mode {
			case "revoke":
				if !errors.Is(err, cloud.ErrUnauthorized) || next != nil {
					t.Fatal("revocation during verification ignored", err)
				}
			case "confirm":
				repairCheck(t, err)
				if next.queue || !next.history || !next.preferences || next.dir != "" || !strings.Contains(next.notice, "队列") || next.extra.Queue.PositionMS != 1000 {
					t.Fatal("stale playback accepted or unrelated choices cleared")
				}
			default:
				repairCheck(t, err)
				if next.notice != "" || next.dir == "" {
					t.Fatal("unrelated change blocked confirmation")
				}
				if mode == "unselected" && profiles.Load() != 1 || mode == "profile only" && extras.Load() != 0 || mode == "playback only" && (profiles.Load() != 0 || extras.Load() != 1) {
					t.Fatal("unnecessary reads", profiles.Load(), extras.Load())
				}
			}
		})
	}
}
