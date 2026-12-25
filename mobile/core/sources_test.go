//go:build !android

package core

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// fakeSource is a source of one song that counts what it is asked.
type fakeSource struct {
	*httptest.Server
	searches, resolves atomic.Int64
	down               atomic.Bool
	mayDownload        atomic.Bool
	// lyrics comes with the search result when set.
	lyrics string
}

func newFakeSource(t *testing.T) *fakeSource {
	t.Helper()
	s := &fakeSource{}
	s.mayDownload.Store(true)
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, _ *http.Request) {
		s.searches.Add(1)
		if s.down.Load() {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tracks": []map[string]any{{
			"id": 101, "title": "夜曲", "artists": []string{"周杰伦"}, "durationMs": 226000, "downloadable": s.mayDownload.Load(),
			"lyrics": s.lyrics,
		}}})
	})
	mux.HandleFunc("/resolve", func(w http.ResponseWriter, _ *http.Request) {
		s.resolves.Add(1)
		if s.down.Load() {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"url": s.URL + "/1.flac", "codec": "flac", "bitrate": 1411, "durationMs": 226000, "downloadable": s.mayDownload.Load(),
		})
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *fakeSource) child(id string, permissions ...string) sourcepack.Child {
	return sourcepack.Child{
		ID: id, Origin: s.URL, Permissions: append([]string{"network"}, permissions...), Codecs: []string{"FLAC"},
		Source: customsource.SourceConfig{Name: "源" + id, Type: "http", Endpoint: s.URL + "/resolve", SearchEndpoint: s.URL + "/search"},
	}
}

// signedPack goes the way a package does on a device: signed, previewed, and
// kept as the text the preview gave.
func signedPack(t *testing.T, id string, children ...sourcepack.Child) (sourcePreviewDTO, packSpec) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(sourcepack.ManifestV2{Format: 2, ID: id, Version: "1.0.0", MinClient: "1.0.0", Sources: children})
	signed, err := sourcepack.Sign(payload, key)
	if err != nil {
		t.Fatal(err)
	}
	env := mustInvoke(t, "source.preview_bytes", map[string]string{"content": string(signed)})
	var preview sourcePreviewDTO
	if !env.OK || json.Unmarshal(env.Data, &preview) != nil {
		t.Fatalf("%+v", env)
	}
	spec := packSpec{Raw: preview.Raw}
	for _, c := range preview.Sources {
		spec.Children = append(spec.Children, c.ID)
	}
	return preview, spec
}

func searchSong(t *testing.T, packs ...packSpec) map[string]any {
	t.Helper()
	env := mustInvoke(t, "source.search", map[string]any{"query": "夜曲", "packs": packs})
	var out struct{ Tracks []map[string]any }
	if !env.OK || json.Unmarshal(env.Data, &out) != nil || len(out.Tracks) != 1 {
		t.Fatalf("%+v", env)
	}
	return out.Tracks[0]
}

func TestSignedLimitsHoldOnTheDevice(t *testing.T) {
	src := newFakeSource(t)
	preview, pack := signedPack(t, "demo-pack", src.child("one", "search", "resolve"))
	if len(preview.Sources) != 1 || preview.Sources[0].SourceID != "pack-demo-pack.one" || preview.Sources[0].ID != "one" {
		t.Fatalf("%+v", preview.Sources)
	}
	song := searchSong(t, pack)
	if song["sourceId"] != "pack-demo-pack.one" {
		t.Errorf("the desktop knows this source by another name: %v", song["sourceId"])
	}
	req := map[string]any{"track": song, "packs": []packSpec{pack}}
	if env := mustInvoke(t, "source.resolve", req); !env.OK {
		t.Errorf("play: %+v", env)
	}
	asked := src.resolves.Load()
	if env := mustInvoke(t, "source.resolve_download", req); env.Code != "download_denied" || src.resolves.Load() != asked {
		t.Errorf("the package does not allow downloads: %+v", env)
	}

	changed := packSpec{Raw: strings.Replace(pack.Raw, "resolve", "reso1ve", 1), Children: pack.Children}
	if changed.Raw == pack.Raw {
		// The manifest is encoded inside the package: change one of its letters.
		i := len(pack.Raw) / 2
		changed.Raw = pack.Raw[:i] + string(rune('A'+(pack.Raw[i]-'A'+1)%26)) + pack.Raw[i+1:]
	}
	if env := mustInvoke(t, "source.search", map[string]any{"query": "夜曲", "packs": []packSpec{changed}}); env.OK {
		t.Error("a changed package still runs")
	}
	off := packSpec{Raw: pack.Raw}
	if env := mustInvoke(t, "source.search", map[string]any{"query": "夜曲", "packs": []packSpec{off}}); env.Code != "no_sources" {
		t.Errorf("every child is off: %+v", env)
	}
}

func TestDownloadsStayWithTheChosenSource(t *testing.T) {
	first, second := newFakeSource(t), newFakeSource(t)
	all := []string{"search", "resolve", "download"}
	_, a := signedPack(t, "pack-a", first.child("one", all...))
	_, b := signedPack(t, "pack-b", second.child("one", all...))
	song := searchSong(t, a)
	req := map[string]any{"track": song, "packs": []packSpec{a, b}}

	env := mustInvoke(t, "source.resolve_download", req)
	if !env.OK || !strings.Contains(string(env.Data), first.URL) {
		t.Fatalf("%+v", env)
	}
	first.down.Store(true)
	if env := mustInvoke(t, "source.resolve_download", req); env.Code != "source_unavailable" {
		t.Errorf("the source is down: %+v", env)
	}
	if n := second.searches.Load() + second.resolves.Load(); n != 0 {
		t.Errorf("asked another source %d times for a download", n)
	}

	first.down.Store(false)
	asked := first.resolves.Load()
	song["downloadable"] = false
	if env := mustInvoke(t, "source.resolve_download", req); env.Code != "download_denied" || first.resolves.Load() != asked {
		t.Errorf("the catalogue says no: %+v", env)
	}
}

func TestMergedSongsKeepTheirOtherSources(t *testing.T) {
	first, second := newFakeSource(t), newFakeSource(t)
	_, a := signedPack(t, "pack-c", first.child("one", "search", "resolve"))
	_, b := signedPack(t, "pack-d", second.child("one", "search", "resolve"))
	song := searchSong(t, a, b)
	if others, _ := song["candidates"].([]any); len(others) == 0 {
		t.Fatalf("no other sources in %v", song)
	}
	first.down.Store(true)
	second.searches.Store(0)
	env := mustInvoke(t, "source.resolve", map[string]any{"track": song, "packs": []packSpec{a, b}})
	if !env.OK || !strings.Contains(string(env.Data), second.URL) {
		t.Fatalf("%+v", env)
	}
	if n := second.searches.Load(); n != 0 {
		t.Errorf("searched %d times for a song it already had", n)
	}
}

func TestFailingSourcesAreLeftAlone(t *testing.T) {
	src := newFakeSource(t)
	src.down.Store(true)
	_, pack := signedPack(t, "pack-e", src.child("one", "search", "resolve"))
	req := map[string]any{"query": "夜曲", "packs": []packSpec{pack}}
	status := func() (retryAt int64) {
		t.Helper()
		env := mustInvoke(t, "source.status", map[string]any{"packs": []packSpec{pack}})
		var out struct {
			Sources []struct {
				ID      string `json:"id"`
				RetryAt int64  `json:"retryAt"`
			}
		}
		if json.Unmarshal(env.Data, &out) != nil || len(out.Sources) != 1 || out.Sources[0].ID != "pack-pack-e.one" {
			t.Fatalf("%+v", env)
		}
		return out.Sources[0].RetryAt
	}
	if status() != 0 {
		t.Error("nothing failed yet")
	}
	for range 5 {
		mustInvoke(t, "source.search", req)
	}
	asked := src.searches.Load()
	if env := mustInvoke(t, "source.search", req); env.Code != "source_unavailable" || src.searches.Load() != asked || asked >= 5 {
		t.Errorf("%+v after %d requests", env, asked)
	}
	if status() == 0 {
		t.Error("the listener is not told")
	}
	src.down.Store(false)
	mustInvoke(t, "source.reset_status", nil)
	if status() != 0 {
		t.Error("still cooling after a reset")
	}
	searchSong(t, pack)
}

func TestASourceWhoseAddressDidNotPlayCanBeLeftOut(t *testing.T) {
	first, second := newFakeSource(t), newFakeSource(t)
	_, a := signedPack(t, "pack-f", first.child("one", "search", "resolve"))
	_, b := signedPack(t, "pack-g", second.child("one", "search", "resolve"))
	song := searchSong(t, a, b)
	req := map[string]any{"track": song, "packs": []packSpec{a, b}}

	env := mustInvoke(t, "source.resolve", req)
	if !env.OK || !strings.Contains(string(env.Data), `"sourceId":"pack-pack-f.one"`) {
		t.Fatalf("%+v %s", env, env.Data)
	}
	req["exclude"] = []string{"pack-pack-f.one"}
	env = mustInvoke(t, "source.resolve", req)
	if !env.OK || !strings.Contains(string(env.Data), second.URL) || !strings.Contains(string(env.Data), `"sourceId":"pack-pack-g.one"`) {
		t.Fatalf("%+v %s", env, env.Data)
	}
	req["exclude"] = []string{"pack-pack-f.one", "pack-pack-g.one"}
	if env = mustInvoke(t, "source.resolve", req); env.OK {
		t.Errorf("every source is left out: %s", env.Data)
	}

	// Without failover only the song's own source is asked.
	delete(req, "exclude")
	req["noFailover"] = true
	first.down.Store(true)
	second.resolves.Store(0)
	if env = mustInvoke(t, "source.resolve", req); env.OK || second.resolves.Load() != 0 {
		t.Errorf("went to another source: %+v, asked %d times", env, second.resolves.Load())
	}
}

func TestLyricsThatCameWithTheSearchResult(t *testing.T) {
	const lrc = "[00:01.00]一群嗜血的蚂蚁"
	ask := func(t *testing.T, pack string, permissions ...string) string {
		t.Helper()
		src := newFakeSource(t)
		src.lyrics = lrc
		_, spec := signedPack(t, pack, src.child("one", permissions...))
		req := map[string]any{"track": searchSong(t, spec), "packs": []packSpec{spec}}
		env := mustInvoke(t, "source.lyrics", req)
		var out struct{ Lrc string }
		if !env.OK || json.Unmarshal(env.Data, &out) != nil {
			t.Fatalf("%+v", env)
		}
		return out.Lrc
	}
	if got := ask(t, "lyrics-pack", "search", "resolve", "lyrics"); got != lrc {
		t.Errorf("lyrics of a source that may give them: %q", got)
	}
	if got := ask(t, "no-lyrics-pack", "search", "resolve"); got != "" {
		t.Errorf("the package does not allow lyrics: %q", got)
	}
}
