package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestP0SearchScopeIsolationAndCancellation(t *testing.T) {
	wav := offlineWAV(44100)
	var hitsA, hitsB atomic.Int32
	blockA := make(chan struct{})
	startedA := make(chan struct{}, 4)
	canceledA := make(chan struct{}, 4)

	var srvA *httptest.Server
	srvA = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitsA.Add(1)
		switch r.URL.Path {
		case "/search":
			var req struct {
				Query string `json:"query"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Query == "slow" {
				startedA <- struct{}{}
				select {
				case <-r.Context().Done():
					canceledA <- struct{}{}
					return
				case <-blockA:
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tracks": []map[string]any{
					{"id": 1, "title": "海浪A", "artists": []string{"甲"}, "durationMs": 1000},
				},
			})
		case "/resolve":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"url":        srvA.URL + "/a.wav",
				"codec":      "wav",
				"durationMs": 1000,
			})
		case "/a.wav":
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(wav)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvA.Close()
	defer close(blockA)

	var srvB *httptest.Server
	srvB = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitsB.Add(1)
		switch r.URL.Path {
		case "/search":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tracks": []map[string]any{
					{"id": 2, "title": "海浪B", "artists": []string{"乙"}, "durationMs": 1000},
				},
			})
		case "/resolve":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"url":        srvB.URL + "/b.wav",
				"codec":      "wav",
				"durationMs": 1000,
			})
		case "/b.wav":
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(wav)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvB.Close()

	specA := customsource.SourceConfig{Name: "SrcA", Type: "http", Enabled: true, Endpoint: srvA.URL + "/resolve"}
	specB := customsource.SourceConfig{Name: "SrcB", Type: "http", Enabled: true, Endpoint: srvB.URL + "/resolve"}
	idA := customsource.Describe(specA).ID
	idB := customsource.Describe(specB).ID

	a := customSourceApp(t, "")
	posts := make(chan func(), 32)
	a.catalog.post = func(fn func()) { posts <- fn }
	cfg := a.sources.copyConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{specA, specB}
	publishFixture(t, a, cfg)

	drainSearch := func() {
		t.Helper()
		for a.catalog.searching.cancel != nil {
			select {
			case fn := <-posts:
				fn()
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for catalog search")
			}
		}
	}

	// 1. Single-source filter (idA) MUST NEVER touch SrcB.
	a.catalog.filter = idA
	a.queryCatalog("海浪")
	drainSearch()
	if a.catalog.searching.scope != idA || a.catalog.searching.failed {
		t.Fatalf("unexpected searching state: %+v", a.catalog.searching)
	}
	if len(a.catalog.matches) != 1 || a.catalog.matches[0].SourceID != idA {
		t.Fatalf("unexpected matches for SrcA: %+v", a.catalog.matches)
	}
	if hitsA.Load() == 0 || hitsB.Load() != 0 {
		t.Fatalf("single-source search leaked to SrcB: hitsA=%d hitsB=%d", hitsA.Load(), hitsB.Load())
	}

	// 2. Re-triggering the SAME query with a DIFFERENT scope (idB) cancels/replaces and queries SrcB only.
	beforeA := hitsA.Load()
	a.catalog.filter = idB
	a.queryCatalog("海浪")
	drainSearch()
	if a.catalog.searching.scope != idB || len(a.catalog.matches) != 1 || a.catalog.matches[0].SourceID != idB {
		t.Fatalf("scope switch to SrcB failed: state=%+v matches=%+v", a.catalog.searching, a.catalog.matches)
	}
	if hitsA.Load() != beforeA || hitsB.Load() == 0 {
		t.Fatalf("SrcB search touched SrcA: hitsA delta=%d hitsB=%d", hitsA.Load()-beforeA, hitsB.Load())
	}

	// 3. Switching to "local" while a remote search is in-flight cancels it, sends ZERO remote hits,
	//    and late context.Canceled callbacks never set failed=true.
	a.catalog.filter = idA
	a.queryCatalog("slow")
	select {
	case <-startedA:
	case <-time.After(3 * time.Second):
		t.Fatal("slow search did not reach SrcA")
	}
	hitsABeforeLocal, hitsBBeforeLocal := hitsA.Load(), hitsB.Load()
	genBefore := a.catalog.searching.gen
	a.catalog.filter = "local"
	a.queryCatalog("slow")
	select {
	case <-canceledA:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight remote search was not canceled on switch to local")
	}
	// Drain any late posted callbacks from the canceled goroutine.
	time.Sleep(30 * time.Millisecond)
	for len(posts) > 0 {
		(<-posts)()
	}
	if a.catalog.searching.cancel != nil || a.catalog.searching.failed || a.catalog.searching.scope != "local" || a.catalog.searching.gen <= genBefore {
		t.Fatalf("local scope state dirty after cancellation: %+v", a.catalog.searching)
	}
	if len(a.catalog.matches) != 0 {
		t.Fatalf("stale remote matches survived local switch: %+v", a.catalog.matches)
	}
	if hitsA.Load() != hitsABeforeLocal || hitsB.Load() != hitsBBeforeLocal {
		t.Fatal("local-only search sent remote requests")
	}
}

func TestP0CatalogProgressiveStabilityAndOriginalFirst(t *testing.T) {
	a := newTestApp()
	a.lib.tracks = []model.Track{
		{ID: -10, Name: "晴天 (本地无损)", LocalPath: "qingtian.flac"},
	}

	// Before remote results arrive, local track is at index 0.
	first := a.catalogTracks("晴天")
	if len(first) != 1 || first[0].ID != -10 {
		t.Fatalf("expected local match first, got %+v", first)
	}

	// Remote results arrive progressively (including cover + original); local track stays pinned at index 0
	// and original is promoted first among the remote section.
	cover := model.Track{ID: 1, Name: "晴天 (翻唱)", SourceID: "src-a", SourceKey: "1"}
	cover.Origin = &struct {
		ID int64 `json:"songId"`
	}{ID: 2}
	orig := model.Track{ID: 2, Name: "晴天", SourceID: "src-a", SourceKey: "2"}
	a.catalog.matches = []model.Track{cover, orig}

	second := a.catalogTracks("晴天")
	if len(second) != 3 || second[0].ID != -10 || second[1].ID != 2 || second[2].ID != 1 {
		t.Fatalf("unexpected order after progressive remote arrival: %+v", second)
	}
	if !a.isSearchOriginal(&second[1]) || a.isSearchOriginal(&second[2]) {
		t.Fatal("originalFirst did not mark promoted remote original")
	}

	// Local-only filter excludes remote matches cleanly.
	a.catalog.filter = "local"
	localOnly := a.catalogTracks("晴天")
	if len(localOnly) != 1 || localOnly[0].ID != -10 {
		t.Fatalf("local filter leaked remote tracks: %+v", localOnly)
	}
}

func TestP0CandidateMenuShowsCheckedActiveSource(t *testing.T) {
	specA := customsource.SourceConfig{Name: "音源甲", Type: "http", Enabled: true, Endpoint: "https://a.example/resolve"}
	specB := customsource.SourceConfig{Name: "音源乙", Type: "http", Enabled: true, Endpoint: "https://b.example/resolve"}
	idA := customsource.Describe(specA).ID
	idB := customsource.Describe(specB).ID

	a := customSourceApp(t, "")
	cfg := a.sources.copyConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{specA, specB}
	publishFixture(t, a, cfg)

	song := model.Track{
		ID:           99,
		Name:         "海浪",
		SourceID:     idA,
		SourceKey:    "1",
		PinnedSource: idB,
		Candidates: []customsource.Candidate{
			{SourceID: idA, Key: "1"},
			{SourceID: idB, Key: "2"},
		},
	}
	groups := a.independentSongActions(song)
	var candGroup []menuAction
	for _, g := range groups {
		for _, act := range g {
			if act.label == "用 音源甲 播放" || act.label == "用 音源乙 播放" {
				candGroup = g
				break
			}
		}
	}
	if len(candGroup) != 2 {
		t.Fatalf("expected 2 candidate menu actions, got %d", len(candGroup))
	}
	if candGroup[0].checked || !candGroup[1].checked {
		t.Fatalf("checked mismatch for pinned B: [0]=%v [1]=%v", candGroup[0].checked, candGroup[1].checked)
	}
	for _, act := range candGroup {
		if act.icon == nil {
			t.Fatalf("candidate menu action %q missing icon", act.label)
		}
	}

	// Without PinnedSource, SourceID (A) is checked.
	song.PinnedSource = ""
	groups = a.independentSongActions(song)
	candGroup = nil
	for _, g := range groups {
		for _, act := range g {
			if act.label == "用 音源甲 播放" {
				candGroup = g
				break
			}
		}
	}
	if len(candGroup) != 2 || !candGroup[0].checked || candGroup[1].checked {
		t.Fatalf("checked mismatch for default SourceID A: %+v", candGroup)
	}
}
