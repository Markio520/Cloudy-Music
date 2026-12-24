package player

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/audio"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// An online song downloaded plays from its file, keeping its identity, and
// from its source once the file is gone or damaged.
func TestIndependentDownloadedFile(t *testing.T) {
	data := wavFile(2, 16, false, false, 44100)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/resolve" {
			json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/audio", Size: int64(len(data))})
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Type: "http", Name: "test", Endpoint: srv.URL + "/resolve", Enabled: true}}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "song.wav")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	p := &Player{Independent: true, LocalFile: func(model.Track) string { return path }}
	tr := model.Track{ID: 7, Name: "song", SourceID: customsource.Describe(cfg.Sources[0]).ID, SourceKey: "7", Duration: 1000}

	// No source is needed for the file.
	info, s, err := p.openContext(t.Context(), tr, "lossless")
	if err != nil || info.Path != path {
		t.Fatalf("file: %+v, %v", info, err)
	}
	s.Close()
	p.CustomSources.Store(m)
	for name, spoil := range map[string]func() error{
		"damaged": func() error { return os.WriteFile(path, data[:60], 0o600) },
		"gone":    func() error { return os.Remove(path) },
	} {
		if err := spoil(); err != nil {
			t.Fatal(name, err)
		}
		before := hits.Load()
		info, s, err := p.openContext(t.Context(), tr, "lossless")
		if err != nil || info.Path != "" || hits.Load() == before {
			t.Fatalf("%s: %+v, %v", name, info, err)
		}
		s.Close()
		if name == "gone" {
			os.WriteFile(path, data, 0o600)
		}
	}
}

// Changing the sources stops a stream, not a song playing from its file.
func TestSourcesChangedKeepsDownloadedFile(t *testing.T) {
	p, _ := navigationPlayer(t, []model.Track{{ID: 1, SourceID: "a", SourceKey: "1"}})
	p.Independent = true
	p.Cue(p.queue)
	p.Attach(&audio.Player{})
	p.SetStream(&model.Stream{Path: "song.wav"})
	p.gen = 1
	p.SourcesChanged()
	kept := p.playing && p.out != nil
	p.out = nil // there is no real output to close
	if !kept {
		t.Fatal("stopped a song that needs no source")
	}
}
