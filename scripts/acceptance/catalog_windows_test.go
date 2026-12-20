package acceptance

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

type catalogRow struct {
	Title, Artist, Key string
	DurationMS         int64
}

func (r catalogRow) matches(track packagedTrack) bool {
	return r.Title != "" && r.Artist != "" && r.Key != "" && r.DurationMS > 0 &&
		track.Source != "" && track.Name == r.Title && track.Artist == r.Artist &&
		track.Key == r.Key && track.DurationMS == r.DurationMS &&
		track.ID == fmt.Sprint(customsource.GlobalID(track.Source, r.Key))
}

func TestCatalogIdentity(t *testing.T) {
	r := catalogRow{"same title", "expected", "123", 1000}
	tr := packagedTrack{Source: "fixture", ID: fmt.Sprint(customsource.GlobalID("fixture", r.Key)), Key: r.Key, Artist: r.Artist, Name: r.Title, DurationMS: r.DurationMS}
	if !r.matches(tr) {
		t.Fatal("valid fixture rejected")
	}
	for _, change := range []func(*packagedTrack){
		func(p *packagedTrack) { p.Artist = "different" },
		func(p *packagedTrack) { p.Artist = "" },
		func(p *packagedTrack) { p.Name += " (live)" },
		func(p *packagedTrack) { p.DurationMS++ },
		func(p *packagedTrack) { p.Key = "124" },
		func(p *packagedTrack) { p.Source = "other" },
		func(p *packagedTrack) { p.ID = "" },
	} {
		copy := tr
		change(&copy)
		if r.matches(copy) {
			t.Fatal("incorrect recording accepted", copy)
		}
	}
}

func TestCatalogDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	a := &packagedApp{conn: client, enc: json.NewEncoder(client), dec: json.NewDecoder(client)}
	// The peer consumes the request, but deliberately sends no state.
	read := make(chan error, 1)
	go func() { read <- json.NewDecoder(server).Decode(&struct{ Action string }{}) }()
	_, err := a.callUntil("state", nil, time.Now().Add(200*time.Millisecond))
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("expected a bounded wait for the reply", err)
	}
	client.Close()
	if err := <-read; err != nil {
		t.Fatal(err)
	}
}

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
	var rows []catalogRow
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
		if st == nil || len(st.SearchResults) != 1 || !row.matches(st.SearchResults[0]) {
			t.Fatalf("wrong match %d", i+1)
		}
		id, src := st.SearchResults[0].ID, st.SearchResults[0].Source
		if seen[id] || id == "" {
			t.Fatal("missing or repeated identity")
		}
		start := time.Now()
		deadline := start.Add(6 * time.Second)
		play, err := a.callUntil("play_song", map[string]any{"args": map[string]any{"id": id}}, deadline)
		last := time.Now()
		command := last.Sub(start)
		if err != nil || play.Error != "" || !last.Before(deadline) {
			t.Fatalf("row %d play_song failed or late: elapsed=%v transport=%v app_error=%t", i+1, command, err, play.Error != "")
		}
		var maxGap, maxRPC, maxWait time.Duration
		polls := 0
		var first time.Duration
		var pos int64
		for time.Now().Before(deadline) {
			sent := time.Now()
			maxWait = max(maxWait, sent.Sub(last))
			resp, err := a.callUntil("state", nil, deadline)
			now := time.Now()
			maxRPC = max(maxRPC, now.Sub(sent))
			maxGap = max(maxGap, now.Sub(last))
			last = now
			polls++
			if err != nil || resp.Error != "" || !now.Before(deadline) {
				t.Fatalf("row %d state failed or late: elapsed=%v command=%v polls=%d max_rpc=%v max_wait=%v position=%d transport=%v app_error=%t", i+1, now.Sub(start), command, polls, maxRPC, maxWait, pos, err, resp.Error != "")
			}
			st = resp.State
			if st == nil || st.Volume != 0 || st.PlaybackError != "" {
				t.Fatalf("playback failed at %d", i+1)
			}
			if end := st.LastEnded; end != nil && end.ID == id {
				if first == 0 || end.Source != src || !row.matches(*end) || pos < row.DurationMS*7/10 {
					t.Fatalf("invalid completion at %d, position=%d first=%v command=%v polls=%d max_gap=%v max_rpc=%v max_wait=%v source_match=%t metadata_match=%t", i+1, pos, first, command, polls, maxGap, maxRPC, maxWait, end.Source == src, row.matches(*end))
				}
				seen[id] = true
				times = append(times, first)
				t.Logf("row=%d id=%s key=%s first=%v position=%d natural=true elapsed=%v command=%v polls=%d max_gap=%v max_rpc=%v max_wait=%v", i+1, id, row.Key, first, pos, now.Sub(start), command, polls, maxGap, maxRPC, maxWait)
				break
			}
			if tr := st.Track; tr != nil && tr.ID == id && st.Playing && st.Ready && st.PositionMS > 0 {
				if tr.Source != src || !row.matches(*tr) || st.DurationMS != row.DurationMS {
					t.Fatal("wrong key or duration")
				}
				if first == 0 {
					first = now.Sub(start)
				}
				pos = max(pos, st.PositionMS)
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !seen[id] {
			t.Fatalf("no natural end for row %d elapsed=%v command=%v polls=%d max_gap=%v max_rpc=%v max_wait=%v first=%v position=%d playing=%t ready=%t current_match=%t prior_end=%t", i+1, time.Since(start), command, polls, max(maxGap, time.Since(last)), maxRPC, max(maxWait, time.Since(last)), first, pos, st.Playing, st.Ready, st.Track != nil && st.Track.ID == id, st.LastEnded != nil)
		}
	}
	slices.Sort(times)
	slices.Sort(searches)
	t.Logf("isolated=true muted=true rows=%d playing=%d natural=%d poll=20ms search_median=%v search_p95=%v first_observed_median=%v first_observed_p95=%v", len(rows), len(times), len(seen), (searches[49]+searches[50])/2, searches[94], (times[49]+times[50])/2, times[94])
	a.quit()
}
