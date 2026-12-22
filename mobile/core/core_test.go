//go:build !android

package core

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func mustInvoke(t *testing.T, method string, payload any) Envelope {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	raw := Invoke(method, string(b))
	var env Envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v (%s)", err, raw)
	}
	return env
}

func TestVersionAndLyricsWordTimed(t *testing.T) {
	v := mustInvoke(t, "version", map[string]any{})
	if !v.OK {
		t.Fatalf("version failed: %s", v.Error)
	}
	if !strings.Contains(string(v.Data), `"lxSupported":false`) {
		t.Fatalf("expected lxSupported=false, got %s", v.Data)
	}

	yrc := "[1000,2000](1000,500,0)云(1500,500,0)端(2000,1000,0)音乐\n[4000,1500](4000,1500,0)纯净听歌"
	trans := "[00:01.00]Cloudy Music\n[00:04.00]Pure Listening"
	res := mustInvoke(t, "lyrics.parse", map[string]string{
		"yrc":         yrc,
		"translation": trans,
	})
	if !res.OK {
		t.Fatalf("lyrics.parse failed: %s", res.Error)
	}
	var out struct {
		Lines []lyricsLineDTO `json:"lines"`
	}
	if err := json.Unmarshal(res.Data, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) != 2 || !out.Lines[0].Timed || len(out.Lines[0].Words) != 3 {
		t.Fatalf("unexpected parsed lyrics: %+v", out.Lines)
	}
	if out.Lines[0].Translation != "Cloudy Music" {
		t.Fatalf("missing translation: %+v", out.Lines[0])
	}
}

func TestPlaylistImportAndTrackIdentity(t *testing.T) {
	m3u := "#EXTM3U\n#EXTINF:240,周杰伦 - 晴天\n/music/sunny.flac\n#EXTINF:215,陈奕迅 - 富士山下\n/music/fuji.flac\n"
	res := mustInvoke(t, "playlist.parse", map[string]string{
		"input": m3u,
		"name":  "夜晚精选",
	})
	if !res.OK {
		t.Fatalf("playlist.parse failed: %s", res.Error)
	}
	if !strings.Contains(string(res.Data), "晴天") || !strings.Contains(string(res.Data), "富士山下") {
		t.Fatalf("unexpected playlist preview: %s", res.Data)
	}

	idRes := mustInvoke(t, "track.identity", map[string]string{
		"sourceId":  "navidrome",
		"sourceKey": "tr-001",
	})
	if !idRes.OK || !strings.Contains(string(idRes.Data), "src:9:navidrome:tr-001") {
		t.Fatalf("unexpected identity: %+v", idRes)
	}
}

func TestPrivateCloudPairSyncAndAccountFlow(t *testing.T) {
	srv, err := privatecloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	code, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	pairEnv := mustInvoke(t, "cloud.pair", map[string]string{
		"invite":     code,
		"deviceName": "Pixel-Test",
		"platform":   "android",
	})
	if !pairEnv.OK {
		t.Fatalf("pair failed: %s", pairEnv.Error)
	}
	var dev deviceDTO
	if err := json.Unmarshal(pairEnv.Data, &dev); err != nil {
		t.Fatal(err)
	}
	if dev.Token == "" || dev.Library == "" {
		t.Fatalf("invalid paired device: %+v", dev)
	}

	// Bidirectional exchange: push 1 favorite and verify cursor advances.
	idEnv := mustInvoke(t, "cloud.new_id", map[string]any{})
	var idObj struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(idEnv.Data, &idObj)

	exEnv := mustInvoke(t, "cloud.exchange", map[string]any{
		"device": dev,
		"after":  0,
		"changes": []privatecloud.Change{
			{
				ID:   idObj.ID,
				Kind: "add",
				List: "likes",
				Song: privatecloud.Song{
					Source:   "demo",
					Key:      "song-1",
					Title:    "稻香",
					Artist:   "周杰伦",
					Album:    "魔杰座",
					Duration: 223000,
				},
			},
		},
	})
	if !exEnv.OK {
		t.Fatalf("exchange failed: %s", exEnv.Error)
	}
	if !strings.Contains(string(exEnv.Data), `"After":1`) {
		t.Fatalf("expected cursor 1, got %s", exEnv.Data)
	}

	// Verify account info & devices list.
	accEnv := mustInvoke(t, "cloud.account_info", map[string]any{"device": dev})
	if !accEnv.OK {
		t.Fatalf("account_info failed: %s", accEnv.Error)
	}
	devsEnv := mustInvoke(t, "cloud.my_devices", map[string]any{"device": dev})
	if !devsEnv.OK || !strings.Contains(string(devsEnv.Data), "Pixel-Test") {
		t.Fatalf("my_devices failed: %+v", devsEnv)
	}
}

func TestDeclarativeSourceVerifySearchAndRejectLX(t *testing.T) {
	mux := http.NewServeMux()
	var srvURL string
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tracks": []map[string]any{
				{
					"id":         101,
					"title":      "夜曲",
					"artists":    []string{"周杰伦"},
					"album":      "十一月的萧邦",
					"durationMs": 226000,
				},
			},
		})
	})
	mux.HandleFunc("/resolve", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"url":        srvURL + "/stream/101.flac",
			"codec":      "flac",
			"bitrate":    1411,
			"durationMs": 226000,
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	manifest := sourcepack.Manifest{
		Format:      1,
		ID:          "cloudy-demo-http",
		Version:     "1.0.0",
		MinClient:   "1.0.0",
		Origin:      srv.URL,
		Permissions: []string{"network"},
		Source: customsource.SourceConfig{
			Name:           "演示无损源",
			Type:           "http",
			Endpoint:       srv.URL + "/resolve",
			SearchEndpoint: srv.URL + "/search",
		},
	}
	payload, _ := json.Marshal(manifest)
	signed, err := sourcepack.Sign(payload, priv)
	if err != nil {
		t.Fatal(err)
	}

	prevEnv := mustInvoke(t, "source.preview_bytes", map[string]string{"content": string(signed)})
	if !prevEnv.OK {
		t.Fatalf("source.preview_bytes failed: %s", prevEnv.Error)
	}
	var preview sourcePreviewDTO
	if err := json.Unmarshal(prevEnv.Data, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.ID != "cloudy-demo-http" || len(preview.Sources) != 1 {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	// Search declarative source
	searchEnv := mustInvoke(t, "source.search", map[string]any{
		"query":   "夜曲",
		"sources": preview.Sources,
	})
	if !searchEnv.OK || !strings.Contains(string(searchEnv.Data), "夜曲") {
		t.Fatalf("source.search failed: %+v", searchEnv)
	}

	// Reject LX script source explicitly
	lxEnv := mustInvoke(t, "source.search", map[string]any{
		"query": "test",
		"sources": []customsource.SourceConfig{
			{Name: "LX", Type: "lx", Script: "globalThis.lx = {}"},
		},
	})
	if lxEnv.OK || !strings.Contains(lxEnv.Error, "LX") {
		t.Fatalf("expected LX rejection, got %+v", lxEnv)
	}
}
