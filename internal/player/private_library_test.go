package player

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// Each implementation must authorize its own paged catalogue, reopen a saved
// key, seek, decode a real WAV, and stop on revocation, redirects and cancellation.
func TestPrivateLibraryPlayback(t *testing.T) {
	for _, kind := range []string{"webdav", "navidrome", "jellyfin", "openlist"} {
		t.Run(kind, func(t *testing.T) {
			tone := wavFile(2, 16, false, false, 48000)
			var revoke, redirect, block, cut, deny, foreign atomic.Bool
			var calls, media atomic.Int32
			started := make(chan struct{}, 1)
			trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("cross-origin contact") }))
			defer trap.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if revoke.Load() {
					http.Error(w, "secret", 401)
					return
				}
				p := r.URL.Path
				q := r.URL.Query()
				switch kind {
				case "webdav":
					user, pw, ok := r.BasicAuth()
					if !ok || user != "test" || pw != "secret" {
						t.Error("missing basic auth")
					}
					if r.Method == "PROPFIND" {
						if r.Header.Get("Depth") != "1" {
							t.Error("unbounded depth")
						}
						w.WriteHeader(207)
						fmt.Fprint(w, `<D:multistatus xmlns:D="DAV:">`)
						write := func(href, typ string) {
							fmt.Fprintf(w, `<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype>%s</D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, href, typ)
						}
						switch p {
						case "/base/":
							write("/base/", "<D:collection/>")
							write("/base/hidden/", "<D:collection/>")
							write(trap.URL+"/base/tone.wav", "")
							write("/base/../tone.wav", "")
							write("/base/%252e%252e/tone.wav", "")
							write("/base/other.wav", "")
						case "/base/hidden/":
							write("/base/hidden/Tone%201.wav", "")
						default:
							t.Error("wrong DAV directory")
						}
						fmt.Fprint(w, "</D:multistatus>")
						return
					}
					if p != "/base/hidden/Tone 1.wav" {
						t.Error("wrong DAV file")
					}
				case "navidrome":
					salt := q.Get("s")
					if len(salt) < 6 || q.Get("u") != "test" || q.Get("t") != fmt.Sprintf("%x", md5.Sum([]byte("secret"+salt))) || q.Get("p") != "" || q.Get("f") != "json" {
						t.Error("wrong subsonic auth")
					}
					switch p {
					case "/base/rest/ping.view":
						fmt.Fprint(w, `{"subsonic-response":{"status":"ok"}}`)
						return
					case "/base/rest/search3.view":
						if q.Get("query") != "tone" || q.Get("songCount") != "50" {
							t.Error("bad song query")
						}
						songs := strings.Repeat(`{"isDir":true},`, 49) + `{"isDir":true}`
						switch q.Get("songOffset") {
						case "0":
						case "50":
							songs = `{"title":"Tone 1","id":"track","suffix":"wav","duration":1}`
						default:
							t.Error("bad song offset")
						}
						fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[%s]}}}`, songs)
						return
					case "/base/rest/stream.view":
						if q.Get("id") != "track" || q.Get("format") != "raw" {
							t.Error("bad stream parameters")
						}
					default:
						t.Error("wrong Subsonic request")
					}
				case "jellyfin":
					if !strings.Contains(r.Header.Get("Authorization"), `Token="secret"`) || r.URL.RawQuery != "" && strings.Contains(r.URL.RawQuery, "secret") {
						t.Error("missing MediaBrowser token")
					}
					switch p {
					case "/base/Users/Me":
						fmt.Fprint(w, `{"Id":"me"}`)
						return
					case "/base/Items":
						if q.Get("UserId") != "me" || q.Get("SearchTerm") != "tone" || q.Get("IncludeItemTypes") != "Audio" {
							t.Error("bad item query")
						}
						switch q.Get("StartIndex") {
						case "0":
							fmt.Fprint(w, `{"Items":[{"Type":"Audio","Id":"blocked","Name":"Clip","PlayAccess":"None"}],"TotalRecordCount":2}`)
						case "1":
							fmt.Fprint(w, `{"Items":[{"Type":"Audio","Id":"track","Name":"Tone 1","Container":"wav","RunTimeTicks":10000000,"CanDownload":true}],"TotalRecordCount":2}`)
						default:
							t.Error("bad item offset")
						}
						return
					case "/base/Users/me/Items/track":
						fmt.Fprintf(w, `{"Type":"Audio","Id":"track","Name":"Tone 1","CanDownload":%t}`, !deny.Load())
						return
					case "/base/Audio/track/stream":
						if q.Get("Static") != "true" {
							t.Error("transcoded stream")
						}
					default:
						t.Error("wrong Jellyfin request")
					}
				case "openlist":
					if p == "/raw" {
						if r.Header.Get("Authorization") != "" || q.Get("sign") != "signed" {
							t.Error("raw token leak or missing signature")
						}
					} else {
						if r.Method != "POST" || r.Header.Get("Authorization") != "secret" {
							t.Error("wrong OpenList auth")
						}
						var params struct {
							Path  string
							Page  int
							Limit int `json:"per_page"`
						}
						if json.NewDecoder(r.Body).Decode(&params) != nil {
							t.Error("bad OpenList json")
						}
						switch p {
						case "/base/api/fs/list":
							if params.Path != "/hidden" || params.Limit != 50 {
								t.Error("wrong root or limit")
							}
							switch params.Page {
							case 1:
								fmt.Fprint(w, `{"code":200,"data":{"total":51,"content":[{"name":"../tone.wav"},{"name":"other.wav"}]}}`)
							case 2:
								fmt.Fprint(w, `{"code":200,"data":{"total":51,"content":[{"name":"Tone 1.wav"}]}}`)
							default:
								t.Error("bad list page")
							}
						case "/base/api/fs/get":
							if params.Path != "/hidden/Tone 1.wav" {
								t.Error("wrong OpenList file")
							}
							host := "http://" + r.Host
							if foreign.Load() {
								host = trap.URL
							}
							fmt.Fprintf(w, `{"code":200,"data":{"name":"Tone 1.wav","raw_url":"%s/raw?sign=signed"}}`, host)
						default:
							t.Error("wrong OpenList request")
						}
						return
					}
				}
				media.Add(1)
				if redirect.Load() {
					http.Redirect(w, r, trap.URL, 302)
					return
				}
				if block.Load() {
					started <- struct{}{}
					select {
					case <-r.Context().Done():
					case <-time.After(5 * time.Second):
						t.Error("stream did not cancel")
					}
					return
				}
				if cut.Load() {
					w.Header().Set("Content-Length", fmt.Sprint(len(tone)))
					w.Write(tone[:128])
					return
				}
				http.ServeContent(w, r, "tone.wav", time.Time{}, bytes.NewReader(tone))
			}))
			defer server.Close()
			ctx := t.Context()
			cfg := customsource.DefaultConfig()
			endpoint := server.URL + "/base"
			cfg.Sources = []customsource.SourceConfig{{Name: "Local", Type: kind, Endpoint: endpoint, Enabled: true}}
			makeManager := func() *customsource.Manager {
				m, err := customsource.New(cfg, nil)
				if err != nil {
					t.Fatal(err)
				}
				return m
			}
			m := makeManager()
			const variable = "CLOUDY_MUSIC_SOURCE_CREDENTIALS"
			cred := func(protocol, base string) string {
				return fmt.Sprintf(`[{"type":%q,"endpoint":%q,"username":"test","password":"secret","token":"secret","root":"/hidden"}]`, protocol, base)
			}
			for _, bad := range []string{cred(kind, endpoint+"/other"), cred("mapped", endpoint)} {
				t.Setenv(variable, bad)
				if m.Check(ctx, nil) == nil || calls.Load() != 0 {
					t.Fatal("credentials crossed library boundary")
				}
			}
			t.Setenv(variable, cred(kind, endpoint))
			if err := m.Check(ctx, nil); err != nil {
				t.Fatal(err)
			}
			tracks, err := m.Search(ctx, "tone")
			if err != nil || len(tracks) != 1 || tracks[0].Title != "Tone 1" {
				t.Fatalf("search returned %d (%v)", len(tracks), err)
			}
			track := tracks[0]
			if strings.Contains(track.Key, "hidden") || strings.Contains(track.Key, "/") || track.Downloadable != (kind == "jellyfin") {
				t.Fatal("unsafe key or download claim")
			}
			m = makeManager()
			if _, err := CheckCustomSource(ctx, m, track); err != nil {
				t.Fatal("first frame", err)
			}
			if label, err := CheckFullSource(ctx, m, track); err != nil || !strings.HasSuffix(label, "1000 ms") {
				t.Fatal("full decode", err)
			}
			var result customsource.Result
			if err := m.Try(ctx, track, func(_ context.Context, r customsource.Result) error { result = r; return nil }); err != nil || result.Client == nil {
				t.Fatal("stream lookup", err)
			}
			if strings.Contains(result.URL, "hidden") || strings.Contains(result.URL, "secret") || strings.Contains(result.URL, "signed") {
				t.Fatal("private URL exposed")
			}
			req, _ := http.NewRequestWithContext(ctx, "GET", result.URL, nil)
			req.Header.Set("Range", "bytes=1024-1039")
			resp, err := result.Client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || resp.StatusCode != 206 || !bytes.Equal(data, tone[1024:1040]) {
				t.Fatal("range mismatch")
			}
			if _, err := result.Client.Get(trap.URL); err == nil {
				t.Fatal("stream transport accepted arbitrary URL")
			}
			if kind == "openlist" {
				foreign.Store(true)
				if err := makeManager().Try(ctx, track, func(context.Context, customsource.Result) error { return nil }); err == nil {
					t.Fatal("cross-origin raw_url")
				}
				foreign.Store(false)
			}
			if kind == "jellyfin" {
				var saved bool
				if err := m.TryDownload(ctx, track, func(context.Context, customsource.Result) error { saved = true; return nil }); err != nil || !saved {
					t.Fatal("dual permission not honored")
				}
			}
			deny.Store(true)
			// Also challenge a forged or stale local allow bit.
			track.Downloadable = true
			track.Candidates[0].Downloadable = true
			before := media.Load()
			if err := m.TryDownload(ctx, track, func(context.Context, customsource.Result) error { t.Error("unauthorized save"); return nil }); err == nil || before != media.Load() {
				t.Fatal("download permission bypass")
			}
			revoke.Store(true)
			if err := m.Check(ctx, nil); err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatal("revocation not handled")
			}
			if _, err := result.Client.Get(result.URL); err == nil {
				t.Fatal("revoked playback")
			}
			revoke.Store(false)
			redirect.Store(true)
			if _, err := result.Client.Get(result.URL); err == nil {
				t.Fatal("redirect accepted")
			}
			redirect.Store(false)
			cut.Store(true)
			resp, err = result.Client.Get(result.URL)
			if err == nil {
				_, err = io.ReadAll(resp.Body)
				resp.Body.Close()
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("truncated stream accepted")
				}
			}
			cut.Store(false)
			block.Store(true)
			sub, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := result.Client.Do(req.Clone(sub)); done <- err }()
			select {
			case <-started:
				cancel()
			case <-sub.Done():
				t.Fatal("stream not opened")
			}
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation lost")
			}
		})
	}
}
