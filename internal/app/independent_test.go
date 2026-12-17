package app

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

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A resolver can return HTTP 200 and still serve an error page or a
// short clip. Neither may appear in incremental results or the final queue.
func TestSearchSkipsUnplayableAudio(t *testing.T) {
	m := offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			w.Write([]byte(`{"tracks":[{"id":1,"title":"Song"},{"id":2,"title":"Song","durationMs":200000},{"id":3,"title":"Song"},{"id":4,"title":"Song"}]}`))
		case "/resolve":
			var tr customsource.Track
			json.NewDecoder(r.Body).Decode(&tr)
			path := map[int64]string{1: "bad", 2: "wav", 3: "missing", 4: "wav"}[tr.ID]
			json.NewEncoder(w).Encode(map[string]string{"url": "http://" + r.Host + "/" + path})
		case "/bad":
			w.Write([]byte("<html>Not available</html>"))
		case "/wav":
			w.Write(offlineWAV(44100))
		default:
			http.NotFound(w, r)
		}
	})
	songs, err := lookupSource(context.Background(), m, "Song")
	if err != nil || len(songs) != 1 || songs[0].SourceKey != "4" || songs[0].Duration != 1000 {
		t.Fatalf("unplayable audio or missing duration: %v %v", songs, err)
	}
}

// The default network path stays closed even when a configured library can resolve songs and artwork.
func TestIndependentNetworkBoundary(t *testing.T) {
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.UserAgent() == model.UserAgent {
			t.Error("credentials or native headers on source request")
		}
		switch r.URL.Path {
		case "/search":
			var body struct{ Query string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Query != "海浪" {
				t.Error("wrong query")
			}
			json.NewEncoder(w).Encode(map[string]any{"tracks": []customsource.Track{{ID: 72, Title: "海浪", Artists: []string{"甲", "乙"}, Album: "海边", DurationMS: 1000, CoverURL: "http://" + r.Host + "/art?signature=ok", Lyrics: "[00:01]风", Downloadable: true}}})
		case "/resolve":
			json.NewEncoder(w).Encode(map[string]string{"url": "http://" + r.Host + "/audio"})
		case "/audio":
			w.Write(offlineWAV(44100))
		case "/art":
			if r.URL.RawQuery != "signature=ok" {
				t.Errorf("signature changed: %q", r.URL.RawQuery)
			}
			w.Write(imageBytes.Bytes())
		default:
			t.Error("unauthorized service path reached")
		}
	}))
	defer server.Close()
	a := newTestApp()
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Name: "音乐", Type: "http", Endpoint: server.URL + "/resolve", Enabled: true}}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.pl.CustomSources.Store(m)
	old, oldCover := http.DefaultTransport, coverfile.Remote
	defer func() { http.DefaultTransport, coverfile.Remote = old, oldCover }()
	disableImplicitNetwork()
	coverfile.Remote = a.fetchIndependentCover
	if res, err := http.Get(server.URL + "/implicit"); err == nil {
		res.Body.Close()
		t.Fatal("implicit request escaped")
	}
	got, err := a.independentLookup(t.Context(), "海浪")
	if err != nil || len(got) != 1 {
		t.Fatalf("sources unavailable: %v", err)
	}
	s := got[0]
	if s.SourceID == "" || s.SourceKey != "72" || s.ID != customsource.GlobalID(s.SourceID, "72") || s.Name != "海浪" || s.Album.Name != "海边" || s.ArtistNames() != "甲, 乙" || s.Duration != 1000 || !s.Downloadable || s.CustomLyrics != "[00:01]风" {
		t.Fatalf("incomplete song: %+v", s)
	}
	url := coverfile.Sized(s.Album.PicURL, 256)
	if b, err := coverfile.FetchLimited(url, 2000); err != nil || !bytes.Equal(b, imageBytes.Bytes()) {
		t.Fatalf("cover error: %v", err)
	}
	a.pl.CustomSources.Store(nil)
	if _, err := coverfile.Fetch(url); err == nil || calls.Load() != 4 {
		t.Fatal("requests not restricted to configured source")
	}
}

// Automatic effects for a remote library song must analyze the track locally without querying its numeric ID.
func TestIndependentAutoEffects(t *testing.T) {
	before := independent
	independent = true
	defer func() { independent = before }()
	a := newTestApp()
	a.pl.Cue([]model.Track{{ID: 7, Name: "本地分析"}})
	a.settings.Effects.On, a.settings.EffectsPreset = true, smartPreset
	a.autoFollow()
	if a.auto.asked != 0 || a.auto.listen.IsZero() {
		t.Fatal("automatic effects did not use local audio analysis")
	}
}

// A local file also in the download directory appears once and stays searchable without any online source.
func TestIndependentCatalogSearch(t *testing.T) {
	a := newTestApp()
	a.lib.tracks = []model.Track{
		{ID: -1, Name: "本地", Artists: []model.Artist{{Name: "Soundscape"}}, LocalPath: "a.FLAC"},
		{ID: -2, Name: "小样", LocalPath: "demo.mp3"},
	}
	a.catalog.tracks = []model.Track{{ID: 7, Name: "曲库"}}
	a.dl.items = []download.Item{{Track: a.lib.tracks[0], Path: "a.FLAC"}}
	if got := a.catalogTracks(""); len(got) != 2 || got[0].ID != 7 || got[1].ID != -1 {
		t.Fatalf("unexpected catalog: %+v", got)
	}
	a.catalog.tracks = nil
	a.dl.items = nil
	if got := a.catalogTracks("SOUND"); len(got) != 1 || got[0].ID != -1 {
		t.Fatalf("artist filter: %+v", got)
	}
	a.lib.tracks = []model.Track{{ID: -3, Name: "其他", LocalPath: "other.wav"}}
	if got := a.catalogTracks("SOUND"); len(got) != 0 {
		t.Fatal("old result survived a folder rescan")
	}
	if got := a.catalogTracks(""); len(got) != 1 || got[0].ID != -3 {
		t.Fatalf("old library snapshot: %+v", got)
	}
}

// A late search reply must not restore an expired candidate or erase a working mirror.
func TestSearchExpiredCandidate(t *testing.T) {
	var req catalogRequest
	song := model.Track{PinnedSource: "a", Candidates: []customsource.Candidate{{SourceID: "a", Key: "1", Downloadable: true}, {SourceID: "b", Key: "1"}}}
	req.reject(song)
	song.PinnedSource = ""
	got := req.remaining([]model.Track{song})
	if len(got) != 1 || got[0].SourceID != "b" || got[0].Downloadable || len(got[0].Candidates) != 1 {
		t.Fatal(got)
	}
	req.reject(got[0])
	if len(req.remaining([]model.Track{song})) != 0 {
		t.Fatal("failed recording returned")
	}
	req.clear()
	if len(req.remaining([]model.Track{song})[0].Candidates) != 2 {
		t.Fatal("refresh lost candidates")
	}
}
