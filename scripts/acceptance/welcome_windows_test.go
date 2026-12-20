package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// Exercise the same hidden window and automation socket as desktop testing.
// Only the loopback fixture is authorized, and audio remains muted.
func TestPackagedWelcomeImport(t *testing.T) {
	exe := os.Getenv("CLOUDY_WELCOME_PLAYER")
	if exe == "" {
		t.Skip("requires packaged player")
	}
	profile := t.TempDir()
	var requests, audio, matches atomic.Int32
	wav := silentWAV()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/source.json" {
			fmt.Fprintf(w, `{"type":"http","name":"Cloudy Lab","enabled":true,"endpoint":"http://%s/resolve","searchEndpoint":"http://%s/search"}`, r.Host, r.Host)
			return
		}
		requests.Add(1)
		switch r.URL.Path {
		case "/search":
			var query struct{ Query string }
			if json.NewDecoder(r.Body).Decode(&query) != nil || (query.Query != "合成晨曲" && query.Query != "晨曲") {
				fmt.Fprint(w, `{"tracks":[]}`)
				return
			}
			matches.Add(1)
			fmt.Fprint(w, `{"tracks":[{"id":777,"title":"合成晨曲","artists":["Cloudy Lab"],"durationMs":10000}]}`)
		case "/resolve":
			fmt.Fprintf(w, `{"url":"http://%s/sample.wav","format":"wav","size":%d,"durationMs":10000}`, r.Host, len(wav))
		case "/sample.wav":
			audio.Add(1)
			http.ServeContent(w, r, "sample.wav", time.Time{}, bytes.NewReader(wav))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := bootPackagedApp(t, exe, profile)
	hello := a.call("hello", nil)
	if hello.App == nil || !hello.App.Isolated || hello.App.PID != a.cmd.Process.Pid || hello.State == nil || hello.State.Volume != 0 {
		t.Fatal("not isolated and muted")
	}
	ui := func(input map[string]any) packagedPCResponse {
		resp := a.call("ui", map[string]any{"ui": input, "window": "main"})
		if resp.UI == nil || !resp.UI.Background {
			t.Fatal("expected hidden background window")
		}
		return resp
	}
	press := func(label, action string) {
		t.Helper()
		until := time.Now().Add(15 * time.Second)
		for time.Now().Before(until) {
			for _, node := range ui(map[string]any{"action": "inspect"}).UI.Nodes {
				if node.Offscreen || node.Disabled || node.Label != label {
					continue
				}
				ui(map[string]any{"action": action, "element": node.ID})
				t.Logf("hidden %s %s", action, label)
				time.Sleep(400 * time.Millisecond)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("missing control", label)
	}
	click := func(label string) { t.Helper(); press(label, "click") }
	shot := func(name string) {
		if dir := os.Getenv("CLOUDY_WELCOME_SHOTS"); dir != "" {
			data := a.call("capture", map[string]any{"window": "main"}).PNG
			if len(data) == 0 {
				t.Fatal("empty frame")
			}
			if err := os.WriteFile(filepath.Join(dir, name+".png"), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	click("导入音源")
	shot("choices")
	click("JSON 配置链接")
	click("音源链接")
	ui(map[string]any{"action": "type", "text": srv.URL + "/source.json"})
	click("预览")
	shot("review")
	click("确认导入")
	saved := func(enabled bool) {
		t.Helper()
		var cfg customsource.Config
		for end := time.Now().Add(6 * time.Second); time.Now().Before(end); {
			b, e := os.ReadFile(filepath.Join(profile, "app", "custom-sources.json"))
			if e == nil && json.Unmarshal(b, &cfg) == nil && len(cfg.Sources) == 1 && cfg.Sources[0].Enabled == enabled {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("wrong persisted source state")
	}
	saved(false)
	if requests.Load() != 0 {
		t.Fatal("source contacted before opt-in")
	}
	shot("disabled")
	click("音源开关 1. Cloudy Lab")
	saved(true)
	shot("enabled")
	a.call("close_settings", nil)
	time.Sleep(500 * time.Millisecond)
	click("搜索")
	// A shorter query keeps the page heading distinct from the track row.
	ui(map[string]any{"action": "type", "text": "晨曲"})
	ui(map[string]any{"action": "key", "key": "Enter"})
	click("合成晨曲")
	if matches.Load() == 0 {
		t.Fatal("UI did not search for fixture title")
	}
	var id string
	var played bool
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
		s := a.call("state", nil).State
		if s == nil || s.Volume != 0 || s.PlaybackError != "" {
			t.Fatal("lost muted playback")
		}
		if s.Playing && s.Ready && s.Track != nil && s.Track.Name == "合成晨曲" && s.Track.Key == "777" && s.PositionMS > 0 {
			id = s.Track.ID
			if id == "" || fmt.Sprint(customsource.GlobalID(s.Track.Source, s.Track.Key)) != id {
				t.Fatal("invalid playing identity")
			}
			// Rendering a hidden high-DPI frame can outlast the entire song on
			// a busy machine. Observe playback before requesting the screenshot.
			if !played {
				t.Logf("playing id=%s source=%s key=%s position_ms=%d muted=true", id, s.Track.Source, s.Track.Key, s.PositionMS)
				played = true
				shot("playing")
			}
		}
		if e := s.LastEnded; e != nil {
			if !played || e.ID != id || e.Key != "777" || e.Source == "" || audio.Load() == 0 {
				t.Fatalf("end identity mismatch: played=%t id=%s endID=%s key=%s source=%s audioHits=%d", played, id, e.ID, e.Key, e.Source, audio.Load())
			}
			t.Logf("verified activation, exact search, muted playback and natural end id=%s", id)
			st := a.call("search", map[string]any{"query": "合成晨曲"}).State
			if st == nil || len(st.SearchResults) != 1 || st.SearchResults[0].ID != id || st.SearchResults[0].Name != "合成晨曲" {
				t.Fatal("search identity did not match playback")
			}
			// Explicitly disable and restart. A fresh automation search must wait
			// for configuration, then fail without contacting the previous endpoint.
			a.call("open_sources", nil)
			time.Sleep(500 * time.Millisecond)
			click("音源开关 1. Cloudy Lab")
			saved(false)
			a.quit()
			previous := requests.Load()
			again := bootPackagedApp(t, exe, profile)
			h := again.call("hello", nil)
			if h.App == nil || !h.App.Isolated || h.App.PID != again.cmd.Process.Pid || h.State == nil || h.State.Volume != 0 {
				t.Fatal("restart not isolated")
			}
			refused := again.callRaw("search", map[string]any{"query": "合成晨曲"})
			if !strings.Contains(refused.Error, "no enabled sources") || requests.Load() != previous {
				t.Fatalf("disabled source used after restart, error=%q", refused.Error)
			}
			again.quit()
			t.Log("restart retained disabled source, no requests sent")
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("missing natural end")
}
