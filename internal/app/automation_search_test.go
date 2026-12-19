package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestAutomationSearchArgs(t *testing.T) {
	if _, _, err := automationSearchArgs("   ", nil); err == nil {
		t.Fatal("expected error for blank query")
	}
	if _, _, err := automationSearchArgs(strings.Repeat("a", 513), nil); err == nil {
		t.Fatal("expected error for query over 512 bytes")
	}

	q, limit, err := automationSearchArgs("  Christmas Tree  ", nil)
	if err != nil || q != "Christmas Tree" || limit != 10 {
		t.Fatalf("default args = (%q, %d, %v), want (%q, 10, nil)", q, limit, err, "Christmas Tree")
	}

	_, limit, err = automationSearchArgs("test", map[string]any{"limit": float64(5)})
	if err != nil || limit != 5 {
		t.Fatalf("float64 limit = (%d, %v), want (5, nil)", limit, err)
	}

	_, limit, err = automationSearchArgs("test", map[string]any{"limit": float64(99)})
	if err != nil || limit != 30 {
		t.Fatalf("clamped limit = (%d, %v), want (30, nil)", limit, err)
	}

	_, limit, err = automationSearchArgs("test", map[string]any{"limit": float64(0)})
	if err != nil || limit != 10 {
		t.Fatalf("non-positive limit = (%d, %v), want (10, nil)", limit, err)
	}
}

func TestDescribeAutomationTrack(t *testing.T) {
	got := describeAutomationTrack(model.Track{
		ID:       42,
		Name:     "Song",
		Duration: 180000,
		Artists:  []model.Artist{{Name: "A"}, {Name: "B"}},
	})
	if got.ID != 42 || got.Name != "Song" || got.Artist != "A / B" || got.Duration != 180000 || got.Local {
		t.Fatalf("unexpected track description: %+v", got)
	}
}

// A configured source may return fuzzy matches before the exact ID, even for play_song.
func TestAutomationIndependentLookup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resolve":
			json.NewEncoder(w).Encode(map[string]string{"url": "http://" + r.Host + "/audio"})
			return
		case "/audio":
			w.Write(offlineWAV(44100))
			return
		}
		var body struct {
			Query string `json:"query"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || (body.Query != "test" && body.Query != "42" && body.Query != "99") {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"tracks":[{"id":7,"title":"42"},{"id":42,"title":"test","lyrics":"line"}]}`))
	}))
	defer server.Close()
	a := customSourceApp(t, strings.Replace(testCustomSources, "http://127.0.0.1:8080", server.URL, 1))
	songs, err := a.automationSongs(automationRequest{Action: "search", Query: " test ", Args: map[string]any{"limit": 1}})
	if err != nil || len(songs) != 1 || songs[0].SourceKey != "42" {
		t.Fatalf("bounded search: %v, %v", songs, err)
	}
	songs, err = a.automationSongs(automationRequest{Action: "play_song", Args: map[string]any{"id": "42"}})
	if err != nil || len(songs) != 1 || songs[0].SourceKey != "42" || songs[0].CustomLyrics != "line" {
		t.Fatalf("selected song: %v, %v", songs, err)
	}
	if _, err := a.automationSongs(automationRequest{Action: "play_song", ID: 99}); err == nil {
		t.Fatal("played a different song on an ID miss")
	}
	a.pl.CustomSources.Store(nil)
	for _, req := range []automationRequest{{Action: "search", Query: "test"}, {Action: "play_song", ID: 42}} {
		if _, err := a.automationSongs(req); err == nil || !strings.Contains(err.Error(), "no enabled sources") {
			t.Fatalf("%s without a source: %v", req.Action, err)
		}
	}
}

func TestAutomationActionDescriptions(t *testing.T) {
	byName := map[string]string{}
	for _, a := range automationActions {
		byName[a.Name] = a.About
	}
	if !strings.Contains(byName["play_song"], "listening history") {
		t.Fatalf("play_song description missing listening history: %q", byName["play_song"])
	}
}

func TestAutomationWaitsForInitialSourcePublication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resolve":
			json.NewEncoder(w).Encode(map[string]string{"url": "http://" + r.Host + "/audio"})
		case "/audio":
			w.Write(offlineWAV(44100))
		default:
			w.Write([]byte(`{"tracks":[{"id":42,"title":"test"}]}`))
		}
	}))
	defer server.Close()
	for _, valid := range []bool{true, false} {
		raw := "{"
		if valid {
			raw = strings.Replace(testCustomSources, "http://127.0.0.1:8080", server.URL, 1)
		}
		a := customSourceApp(t, raw)
		a.pl.CustomSources.Store(nil)
		posted := make(chan func(), 1)
		a.sources.post = func(f func()) { posted <- f }
		a.loadInitialSources()
		publish := wait(t, posted, "source publication")
		result := make(chan error, 1)
		go func() {
			songs, err := a.automationSongs(automationRequest{Action: "search", Query: "test"})
			if valid && err == nil && (len(songs) != 1 || songs[0].SourceKey != "42") {
				t.Error("wrong source result")
			}
			result <- err
		}()
		select {
		case <-result:
			t.Fatal("search escaped before publication")
		case <-time.After(50 * time.Millisecond):
		}
		publish()
		select {
		case err := <-result:
			if valid && err != nil || !valid && (err == nil || !strings.Contains(err.Error(), "no enabled sources")) {
				t.Fatalf("valid=%v error=%v", valid, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("search still waiting")
		}
	}
}
