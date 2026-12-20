package acceptance

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Exercise the installed decoder through the same seek command as a user.
// A seek target can be reported before decoding has caught up, so require
// playback to advance past each target, then require a matching end event.
func TestPackagedADTSRewind(t *testing.T) {
	exe := os.Getenv("CLOUDY_TEST_AAC_PLAYER")
	if exe == "" {
		t.Skip("requires an isolated Windows player")
	}
	data, err := os.ReadFile("../../internal/player/testdata/sine.aac")
	if err != nil {
		t.Fatal(err)
	}
	profile := t.TempDir()
	path := filepath.Join(profile, "本地音频 回零.aac")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	// Local drops are restricted to lossless formats. Exercise AAC through
	// the supported HTTP source path, with a known synthetic recording.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			fmt.Fprint(w, `{"tracks":[{"id":42,"title":"Rewind","artists":["Fixture"],"codec":"aac","durationMs":2000}]}`)
		case "/resolve":
			fmt.Fprintf(w, `{"url":"http://%s/tone.aac","format":"aac","size":%d,"durationMs":2000}`, r.Host, len(data))
		case "/tone.aac":
			w.Header().Set("Content-Type", "audio/aac")
			http.ServeContent(w, r, "tone.aac", time.Time{}, bytes.NewReader(data))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	if err := os.MkdirAll(filepath.Join(profile, "app"), 0700); err != nil {
		t.Fatal(err)
	}
	// The fixture is 64 kbps AAC. Explicitly opt into compressed streams
	// in this temporary profile and require a known bitrate.
	cfg := fmt.Sprintf(`{"version":1,"enabled":true,"minKbps":64,"minAacKbps":64,"preferLossy":true,"rejectUnknownBitrate":true,"sources":[{"name":"Fixture","type":"http","enabled":true,"endpoint":"%s/resolve","searchEndpoint":"%s/search"}]}`, server.URL, server.URL)
	if err := os.WriteFile(filepath.Join(profile, "app", "custom-sources.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	a := bootPackagedApp(t, exe, profile)
	hello := a.call("hello", nil)
	if hello.App == nil || !hello.App.Isolated || hello.App.PID != a.cmd.Process.Pid || hello.State == nil || hello.State.Volume != 0 || hello.State.LastEnded != nil {
		t.Fatal("expected a fresh isolated muted player")
	}
	a.call("set_play_mode", map[string]any{"args": map[string]any{"mode": "order"}})
	if a.callRaw("play_files", map[string]any{"paths": []string{path}}).Error == "" {
		t.Fatal("unexpectedly accepted a lossy local drop")
	}
	results := a.call("search", map[string]any{"query": "Rewind"}).State
	row := catalogRow{"Rewind", "Fixture", "42", 2000}
	if results == nil || len(results.SearchResults) != 1 || !row.matches(results.SearchResults[0]) {
		t.Fatal("AAC search did not return the expected recording")
	}
	id := results.SearchResults[0].ID
	a.call("play_song", map[string]any{"args": map[string]any{"id": id}})
	wait := func(low, high int64, end bool) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			res, err := a.callUntil("state", nil, deadline)
			s := res.State
			if err != nil || res.Error != "" || s == nil || s.PlaybackError != "" || s.Volume != 0 {
				t.Fatalf("AAC state failed: %v", err)
			}
			if s.LastEnded != nil {
				if !end || id == "" || s.LastEnded.ID != id {
					t.Fatal("premature or unrelated completion")
				}
				t.Log("received matching natural end")
				return
			}
			if s.Track != nil && s.Ready && s.Playing {
				if id == "" || s.Track.ID != id || s.DurationMS < 1800 || s.DurationMS > 2200 {
					t.Fatal("wrong AAC identity or duration")
				}
				if !end && s.PositionMS >= low && s.PositionMS <= high {
					t.Logf("position_ms=%d duration_ms=%d", s.PositionMS, s.DurationMS)
					return
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("no playback progress in [%d,%d], awaiting end=%t", low, high, end)
	}
	wait(50, 750, false)
	for range 3 {
		a.call("seek", map[string]any{"position_ms": 1000})
		wait(1100, 1750, false)
		a.call("seek", map[string]any{"position_ms": 0})
		wait(100, 750, false)
	}
	wait(1450, 2200, false)
	wait(0, 0, true)
	a.quit()
}
