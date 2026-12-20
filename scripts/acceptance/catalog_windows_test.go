package acceptance

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// The external fixture owner supplies the same catalogue used by its
// decoder checks. Never send these queries to a non-loopback service.
func TestPackagedCatalogNatural(t *testing.T) {
	exe, base := os.Getenv("CLOUDY_TEST_CATALOG_PLAYER"), os.Getenv("CLOUDY_TEST_CATALOG_BASE")
	if exe == "" || base == "" {
		t.Skip("requires loopback fixture and packaged player")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || base != "http://"+u.Host {
		t.Fatal("expected local fixture")
	}
	var rows []struct {
		Title, Key string
		DurationMS int64
	}
	b, err := os.ReadFile(os.Getenv("CLOUDY_TEST_CATALOG_ROWS"))
	if err != nil || json.Unmarshal(b, &rows) != nil || len(rows) != 100 {
		t.Fatal("expected 100 fixture rows")
	}
	cfg := customsource.DefaultConfig()
	cfg.Sources = []customsource.SourceConfig{{Name: "synthetic", Type: "http", Enabled: true, Endpoint: base + "/resolve", SearchEndpoint: base + "/search"}}
	b, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	profile := t.TempDir()
	app := filepath.Join(profile, "app")
	if err = os.Mkdir(app, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(app, "custom-sources.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	a := bootPackagedApp(t, exe, profile)
	h := a.call("hello", nil)
	if h.App == nil || !h.App.Isolated || h.App.PID != a.cmd.Process.Pid || h.State == nil || h.State.Volume != 0 || h.State.LastEnded != nil || h.State.QueueCount != 0 {
		t.Fatal("profile not isolated and muted")
	}
	// The automation socket can be ready before asynchronous source loading.
	// Wait for the fixture to receive the startup catalogue request, without
	// issuing a warmup search or retrying a failed measurement.
	ready := time.Now()
	for {
		if _, err := os.Stat(os.Getenv("CLOUDY_TEST_CATALOG_ROWS") + ".ready"); err == nil {
			break
		}
		if time.Since(ready) > 15*time.Second {
			t.Fatal("no initial source catalogue request")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("source catalogue ready after hello=%v", time.Since(ready))
	a.call("set_play_mode", map[string]any{"args": map[string]any{"mode": "order"}})
	seen := map[string]bool{}
	var times []time.Duration
	var searches []time.Duration
	for i, row := range rows {
		begin := time.Now()
		st := a.call("search", map[string]any{"query": row.Title}).State
		searches = append(searches, time.Since(begin))
		if st == nil || len(st.SearchResults) != 1 || st.SearchResults[0].Name != row.Title {
			t.Fatalf("wrong match %d", i+1)
		}
		id := st.SearchResults[0].ID
		if seen[id] || id == "" {
			t.Fatal("missing or repeated identity")
		}
		start := time.Now()
		a.call("play_song", map[string]any{"args": map[string]any{"id": id}})
		last := time.Now()
		command := last.Sub(start)
		var maxGap time.Duration
		polls := 0
		var first time.Duration
		var src string
		var pos int64
		for time.Since(start) < 6*time.Second {
			st = a.call("state", nil).State
			now := time.Now()
			maxGap = max(maxGap, now.Sub(last))
			last = now
			polls++
			if st == nil || st.Volume != 0 || st.PlaybackError != "" {
				t.Fatalf("playback failed at %d", i+1)
			}
			if end := st.LastEnded; end != nil && end.ID == id {
				if first == 0 || src == "" || end.Source != src || end.Key != row.Key || fmt.Sprint(customsource.GlobalID(src, row.Key)) != id || pos < row.DurationMS*7/10 {
					t.Fatalf("invalid completion at %d, position=%d first=%v command=%v polls=%d max_gap=%v", i+1, pos, first, command, polls, maxGap)
				}
				seen[id] = true
				times = append(times, first)
				t.Logf("row=%d id=%s key=%s first=%v position=%d natural=true elapsed=%v command=%v polls=%d max_gap=%v", i+1, id, row.Key, first, pos, time.Since(start), command, polls, maxGap)
				break
			}
			if tr := st.Track; tr != nil && tr.ID == id && st.Playing && st.Ready && st.PositionMS > 0 {
				if tr.Key != row.Key || st.DurationMS != row.DurationMS {
					t.Fatal("wrong key or duration")
				}
				if first == 0 {
					first = time.Since(start)
					src = tr.Source
				}
				pos = max(pos, st.PositionMS)
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !seen[id] {
			t.Fatalf("no natural end for row %d elapsed=%v command=%v polls=%d max_gap=%v first=%v position=%d", i+1, time.Since(start), command, polls, max(maxGap, time.Since(last)), first, pos)
		}
	}
	slices.Sort(times)
	slices.Sort(searches)
	t.Logf("isolated=true muted=true rows=%d playing=%d natural=%d poll=20ms search_median=%v search_p95=%v first_observed_median=%v first_observed_p95=%v", len(rows), len(times), len(seen), (searches[49]+searches[50])/2, searches[94], (times[49]+times[50])/2, times[94])
	a.quit()
}
