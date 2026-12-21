package customsource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSearchProgressForAndPlayableForScopeIsolation(t *testing.T) {
	var searchHitsA, resolveHitsA atomic.Int32
	var searchHitsB, resolveHitsB atomic.Int32

	makeServer := func(name string, searchHits, resolveHits *atomic.Int32) *httptest.Server {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/search":
				searchHits.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"tracks": []map[string]any{
						{
							"id":         101,
							"title":      "晴天",
							"artists":    []string{"周杰伦"},
							"durationMs": 269000,
						},
					},
				})
			case "/resolve":
				resolveHits.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"url":        srv.URL + "/audio.flac",
					"codec":      "flac",
					"durationMs": 269000,
				})
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(srv.Close)
		return srv
	}

	srvA := makeServer("SourceA", &searchHitsA, &resolveHitsA)
	srvB := makeServer("SourceB", &searchHitsB, &resolveHitsB)

	specA := SourceConfig{Name: "SourceA", Type: "http", Enabled: true, Endpoint: srvA.URL + "/resolve"}
	specB := SourceConfig{Name: "SourceB", Type: "http", Enabled: true, Endpoint: srvB.URL + "/resolve"}
	idA := Describe(specA).ID
	idB := Describe(specB).ID

	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []SourceConfig{specA, specB}
	m, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Scoped SearchProgressFor(idA): ONLY source A receives a search query.
	tracks, err := m.SearchProgressFor(t.Context(), idA, "晴天", nil)
	if err != nil {
		t.Fatalf("SearchProgressFor(A) failed: %v", err)
	}
	if len(tracks) != 1 || tracks[0].SourceID != idA {
		t.Fatalf("unexpected tracks from A: %+v", tracks)
	}
	if searchHitsA.Load() != 1 || searchHitsB.Load() != 0 {
		t.Fatalf("scope leak in SearchProgressFor: hitsA=%d hitsB=%d", searchHitsA.Load(), searchHitsB.Load())
	}

	// 2. Scoped SearchPlayableFor(idA): ONLY source A receives search, resolve, and audio probe.
	var probed []string
	open := func(_ context.Context, r Result) (int64, error) {
		probed = append(probed, r.URL)
		return 269000, nil
	}
	visible, err := m.SearchPlayableFor(t.Context(), idA, "晴天", open, nil)
	if err != nil {
		t.Fatalf("SearchPlayableFor(A) failed: %v", err)
	}
	if len(visible) != 1 || len(visible[0].Candidates) != 1 || visible[0].Candidates[0].SourceID != idA {
		t.Fatalf("unexpected playable tracks from A: %+v", visible)
	}
	if searchHitsA.Load() != 2 || resolveHitsA.Load() != 1 {
		t.Fatalf("expected source A search=2 resolve=1, got search=%d resolve=%d", searchHitsA.Load(), resolveHitsA.Load())
	}
	if searchHitsB.Load() != 0 || resolveHitsB.Load() != 0 {
		t.Fatalf("privacy leak: source B was contacted during single-source A search (search=%d resolve=%d)", searchHitsB.Load(), resolveHitsB.Load())
	}
	if len(probed) != 1 || probed[0] != srvA.URL+"/audio.flac" {
		t.Fatalf("unexpected audio probes: %v", probed)
	}

	// 3. Unknown sourceID must fail immediately without contacting ANY source.
	if _, err := m.SearchProgressFor(t.Context(), "unknown-id", "晴天", nil); err == nil {
		t.Fatal("expected error for unknown sourceID in SearchProgressFor")
	}
	if _, err := m.SearchPlayableFor(t.Context(), "unknown-id", "晴天", open, nil); err == nil {
		t.Fatal("expected error for unknown sourceID in SearchPlayableFor")
	}
	if searchHitsA.Load() != 2 || resolveHitsA.Load() != 1 || searchHitsB.Load() != 0 || resolveHitsB.Load() != 0 {
		t.Fatal("unknown sourceID contacted a source")
	}

	// 4. Empty sourceID ("" == all enabled sources) queries both A and B and merges candidates.
	probed = nil
	allVisible, err := m.SearchPlayableFor(t.Context(), "", "晴天", open, nil)
	if err != nil {
		t.Fatalf("SearchPlayableFor(all) failed: %v", err)
	}
	if len(allVisible) != 1 || len(allVisible[0].Candidates) != 2 {
		t.Fatalf("expected merged 2-candidate track for all-source search, got %+v", allVisible)
	}
	if searchHitsB.Load() != 1 || resolveHitsB.Load() != 1 || allVisible[0].Candidates[1].SourceID != idB {
		t.Fatalf("all-source search did not query source B: searchB=%d resolveB=%d", searchHitsB.Load(), resolveHitsB.Load())
	}
}
