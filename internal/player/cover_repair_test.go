package player

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A restored track's media artwork must come from the named artwork
// provider, including when the audio provider has a different track key.
func TestRepairPlayerCover(t *testing.T) {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("requested art from audio provider") }))
	defer media.Close()
	art := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/search":
			json.NewEncoder(w).Encode(map[string]any{"tracks": []customsource.Track{{ID: 47, Title: "test", CoverURL: "http://" + r.Host + "/art"}}})
		case "/art":
			w.Write(pic.Bytes())
		default:
			t.Error("unexpected endpoint")
		}
	}))
	defer art.Close()
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Name: "A", Type: "http", Enabled: true, Endpoint: media.URL + "/resolve"}, {Name: "B", Type: "http", Enabled: true, Endpoint: art.URL + "/resolve"}}
	p := &Player{Independent: true}
	set := func() {
		m, err := customsource.New(cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		p.CustomSources.Store(m)
	}
	set()
	song := model.Track{SourceID: customsource.Describe(cfg.Sources[0]).ID, SourceKey: "2"}
	song.Album.PicURL = model.EncodeCoverRef(model.CoverRef{SourceID: customsource.Describe(cfg.Sources[1]).ID, SourceKey: "47", Title: "test"})
	data, err := p.trackCover(t.Context(), song)
	if err != nil || !bytes.Equal(data, pic.Bytes()) {
		t.Fatalf("restored artwork: %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := p.trackCover(ctx, song); err == nil {
		t.Fatal("ignored cancellation")
	}
	cfg.Sources[1].Enabled = false
	set()
	if _, err := p.trackCover(t.Context(), song); err == nil || calls.Load() != 2 {
		t.Fatal("unexpected access to disabled artwork provider")
	}
}
