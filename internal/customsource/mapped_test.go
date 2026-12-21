package customsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Matching numeric IDs and titles without an artist must not conflate two catalogues.
func TestMappedSharesV1Endpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			fmt.Fprint(w, `{"tracks":[{"id":42,"title":"同名","durationMs":5000}]}`)
		case "/resolve":
			var song Track
			if json.NewDecoder(r.Body).Decode(&song) != nil || song.ID != 42 {
				t.Error("global ID leaked to service")
			}
			fmt.Fprintf(w, `{"url":"http://%s/audio"}`, r.Host)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	mapped := mappedExample(t, server.URL)
	mapped.Enabled = true
	v1 := SourceConfig{Name: "v1", Type: "http", Endpoint: mapped.Endpoint, Enabled: true}
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []SourceConfig{mapped, v1}
	manager, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	songs, err := manager.Search(t.Context(), "同名")
	if err != nil || len(songs) != 2 || songs[0].ID == songs[1].ID || songs[0].SourceID == songs[1].SourceID {
		t.Fatalf("unexpected merge %v %v", songs, err)
	}
	for _, song := range songs {
		song.PinnedSource = song.SourceID
		err := manager.Try(t.Context(), song, func(_ context.Context, r Result) error {
			if r.SourceName != manager.Name(song.SourceID) {
				t.Error("changed source")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func mappedExample(t *testing.T, endpoint string) SourceConfig {
	t.Helper()
	data, err := os.ReadFile("../../docs/sources/mapped.example.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse([]byte(strings.ReplaceAll(string(data), "http://127.0.0.1:8080", endpoint)))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Sources[0]
}

// Mapping preserves large numeric keys and rejects previews and foreign media.
func TestMappedRequests(t *testing.T) {
	const query = "曲目 & artist=🎵"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("missing mapped auth")
		}
		switch r.URL.Path {
		case "/search":
			if r.Method != "GET" || r.URL.Query().Get("query") != query || r.URL.Query().Get("limit") != "200" || r.Header.Get("Accept") != "application/json" {
				t.Error("wrong mapped search")
			}
			fmt.Fprint(w, `{"data":[{"tracks":[
   {"id":1,"title":"Preview","preview":true},
   {"id":9007199254740993,"title":"Music","artists":["Artist"],"coverUrl":"https://other.example/cover","lyrics":"line","audio":{"type":"MP3"},"bitrate":320,"downloadable":true,"attribution":"CC0"}
   ]}]}`)
		case "/resolve":
			var body struct {
				ID      int64
				Quality string
			}
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body.ID != 9007199254740993 {
				t.Error("wrong mapped resolve")
			}
			switch body.Quality {
			case "hires":
				fmt.Fprintf(w, `{"url":"http://%s/file","downloadable":true}`, r.Host)
			case "preview":
				fmt.Fprintf(w, `{"url":"http://%s/file","preview":"true"}`, r.Host)
			default:
				fmt.Fprint(w, `{"url":"https://other.example/file"}`)
			}
		default:
			t.Error("unexpected request")
		}
	}))
	defer server.Close()
	spec := mappedExample(t, server.URL)
	spec.Mapping.Search.Method = "GET"
	spec.Mapping.Search.Path = "data.0.tracks"
	spec.Mapping.Search.Fields["codec"] = "audio.type"
	spec.Mapping.Bearer = true
	src, err := newMapped(spec)
	if err != nil {
		t.Fatal(err)
	}
	spec.Mapping.Search.Fields["title"] = "edited"
	t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":"mapped","endpoint":%q,"searchEndpoint":"https://other.example/search","token":"secret"}]`, spec.Endpoint))
	if _, err := src.Search(t.Context(), query); err == nil {
		t.Fatal("accepted mismatched credential")
	}
	t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":"mapped","endpoint":%q,"searchEndpoint":%q,"token":"secret"}]`, spec.Endpoint, spec.SearchEndpoint))
	tracks, err := src.Search(t.Context(), query)
	if err != nil || len(tracks) != 1 {
		t.Fatalf("search %v %v", tracks, err)
	}
	song := tracks[0]
	if song.Key != "9007199254740993" || song.Codec != "mp3" || song.Bitrate != 320 || song.CoverURL != "" || song.Lyrics != "line" || !song.Downloadable || song.Attribution != "CC0" {
		t.Fatalf("wrong mapped song %+v", song)
	}
	for _, q := range []string{"hires", "preview", "foreign"} {
		song.Quality = q
		result, err := src.Resolve(t.Context(), song)
		if (q == "hires") != (err == nil && result.Downloadable) || q != "hires" && err == nil {
			t.Fatalf("%s: %+v %v", q, result, err)
		}
	}
}

// An imported mapping cannot select local variables, add sensitive headers or issue arbitrary methods.
func TestMappedValidation(t *testing.T) {
	for _, edit := range []func(*Mapping){
		func(m *Mapping) { m.Search.Method = "DELETE" },
		func(m *Mapping) { m.Search.Headers["Authorization"] = "secret" },
		func(m *Mapping) { m.Resolve.Params["id"] = "{env:PATH}" },
		func(m *Mapping) { m.Resolve.Fields["redirect"] = "url" },
	} {
		spec := mappedExample(t, "https://music.example")
		edit(spec.Mapping)
		if _, err := newMapped(spec); err == nil {
			t.Fatal("accepted unsafe mapping")
		}
	}
}
