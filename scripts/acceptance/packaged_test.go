//go:build windows

package acceptance

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type state struct {
	Playing, Liked bool
	Position       int64 `json:"position_ms"`
	Volume         float64
	QueueCount     int                   `json:"queue_count"`
	Matches        []struct{ ID string } `json:"search_results"`
	PlaybackError  string                `json:"playback_error"`
}

// Exercise a packaged Windows binary in a fresh profile, then reopen the
// same profile twice, never sharing a socket or UI state with a live player.
func TestPackaged(t *testing.T) {
	exe := os.Getenv("CLOUDY_MUSIC_TEST_EXE")
	if exe == "" {
		t.Skip("set CLOUDY_MUSIC_TEST_EXE to a packaged Windows executable")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exe, err := filepath.Abs(exe)
	check(err)
	profile := t.TempDir()
	dir := filepath.Join(profile, "app")
	check(os.MkdirAll(dir, 0700))
	check(os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"motion":"off","volume":0}`), 0600))
	wav, err := filepath.Abs("../../build/acceptance/local.wav")
	check(err)
	audio, err := os.ReadFile(wav)
	check(err)
	var hits atomic.Int32
	library := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/search":
			fmt.Fprint(w, `{"tracks":[{"id":42,"title":"Cloudy local verification","artists":["Test"],"durationMs":10000,"lyrics":"[00:01]local"}]}`)
		case "/resolve":
			fmt.Fprintf(w, `{"url":"http://%s/song.wav","format":"wav","size":%d,"durationMs":10000}`, r.Host, len(audio))
		case "/song.wav":
			http.ServeContent(w, r, "song.wav", time.Time{}, bytes.NewReader(audio))
		default:
			http.NotFound(w, r)
		}
	}))
	defer library.Close()
	boot := func(test func(func(string, map[string]any) state)) {
		t.Helper()
		id := fmt.Sprint(time.Now().UnixNano())
		sock := filepath.Join(os.TempDir(), "cm-"+id+".sock")
		cmd := exec.CommandContext(t.Context(), exe, "--hidden")
		cmd.Dir = filepath.Dir(exe)
		cmd.Env = append(os.Environ(), "CLOUDY_MCP_PROFILE="+profile, "CLOUDY_MCP_SESSION="+id, "CLOUDY_AUTOMATION_SOCKET="+sock, "CLOUDY_MCP_AUDIBLE=0", "CLOUDY_RESOURCES=", "CLOUDY_MUSIC_SOURCE_CREDENTIALS=")
		input, err := cmd.StdinPipe()
		check(err)
		check(cmd.Start())
		defer func() { input.Close(); check(cmd.Wait()) }()
		var conn net.Conn
		for i := 0; i < 200; i++ {
			conn, err = net.DialTimeout("unix", sock, 200*time.Millisecond)
			if err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		check(err)
		defer conn.Close()
		check(conn.SetDeadline(time.Now().Add(45 * time.Second)))
		enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
		call := func(action string, m map[string]any) state {
			t.Helper()
			if m == nil {
				m = map[string]any{}
			}
			m["action"] = action
			check(enc.Encode(m))
			var reply struct {
				App struct {
					Isolated bool
					PID      int
					Version  string
				}
				State state
				Error string
			}
			check(dec.Decode(&reply))
			if reply.Error != "" {
				t.Fatalf("%s: %s", action, reply.Error)
			}
			if action == "hello" {
				if !reply.App.Isolated || reply.App.PID != cmd.Process.Pid {
					t.Fatal("wrong profile")
				}
				t.Log("isolated version", reply.App.Version)
			}
			if reply.State.Volume != 0 {
				t.Fatal("not muted")
			}
			return reply.State
		}
		call("hello", nil)
		time.Sleep(time.Second)
		test(call)
		call("quit", nil)
	}
	progress := func(call func(string, map[string]any) state) {
		t.Helper()
		for i := 0; i < 60; i++ {
			time.Sleep(150 * time.Millisecond)
			s := call("state", nil)
			if s.PlaybackError != "" {
				t.Fatal(s.PlaybackError)
			}
			if s.Playing && s.Position > 200 {
				t.Log("muted playback ms", s.Position)
				return
			}
		}
		t.Fatal("no playback progress")
	}
	boot(func(call func(string, map[string]any) state) {
		call("play_files", map[string]any{"paths": []string{wav}})
		progress(call)
	})
	if hits.Load() != 0 {
		t.Fatal("contacted unconfigured library")
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	pkg, err := sourcepack.Sign(fmt.Appendf(nil, `{"format":1,"id":"qa","version":"1.0.0","minClient":"1.0.0","origin":"%s","permissions":["network"],"source":{"type":"http","name":"QA","endpoint":"%s/resolve"}}`, library.URL, library.URL), key)
	check(err)
	dist := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(pkg) }))
	preview, err := sourcepack.Fetch(t.Context(), dist.URL)
	dist.Close()
	check(err)
	store := sourcepack.Store{Dir: dir}
	check(store.Install(preview, preview.Fingerprint))
	check(store.SetEnabled("qa", true))
	boot(func(call func(string, map[string]any) state) {
		s := call("search", map[string]any{"query": "Cloudy"})
		if len(s.Matches) != 1 {
			t.Fatalf("matches %d", len(s.Matches))
		}
		args := map[string]string{"id": s.Matches[0].ID}
		call("play_song", map[string]any{"args": args})
		progress(call)
		call("set_liked", map[string]any{"args": args, "enabled": true})
		for i := 0; i < 50; i++ {
			if call("state", nil).Liked {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("favorite not saved")
	})
	boot(func(call func(string, map[string]any) state) {
		s := call("state", nil)
		if s.QueueCount == 0 || !s.Liked {
			t.Fatalf("queue=%d liked=%t", s.QueueCount, s.Liked)
		}
		t.Log("queue and favorite restored, direct requests", hits.Load())
	})
}
