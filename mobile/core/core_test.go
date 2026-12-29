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

	list := privatecloud.ID()
	order := privatecloud.OrderUpdate{
		ID: privatecloud.ID(), List: list,
		Songs: []privatecloud.OrderSong{{Source: "demo", Key: "2"}, {Source: "demo", Key: "1"}},
	}
	for _, updates := range [][]privatecloud.OrderUpdate{{order}, nil} {
		out := mustInvoke(t, "cloud.exchange_order", map[string]any{"device": dev, "after": 0, "updates": updates})
		var batch struct {
			Supported bool                       `json:"supported"`
			After     int64                      `json:"after"`
			Records   []privatecloud.OrderRecord `json:"records"`
		}
		if !out.OK || json.Unmarshal(out.Data, &batch) != nil || !batch.Supported || batch.After != 1 ||
			len(batch.Records) != 1 || batch.Records[0].List != list || len(batch.Records[0].Songs) != 2 ||
			batch.Records[0].Songs[0] != order.Songs[0] || batch.Records[0].Songs[1] != order.Songs[1] {
			t.Fatalf("order exchange failed: %v, %s", out.Error, out.Data)
		}
	}
	if logout := mustInvoke(t, "cloud.logout", map[string]any{"device": dev}); !logout.OK {
		t.Fatal(logout.Error)
	}
	for _, method := range []string{"cloud.account_info", "cloud.my_devices", "cloud.logout"} {
		res := mustInvoke(t, method, map[string]any{"device": dev})
		if res.OK || res.Code != "unauthorized" {
			t.Fatalf("%s after logout: %q, want unauthorized", method, res.Code)
		}
	}
}

func TestLogoutDeniedIsNotRevoked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	dev := deviceDTO{Base: srv.URL, Token: privatecloud.ID(), Library: privatecloud.ID()}
	res := mustInvoke(t, "cloud.logout", map[string]any{"device": dev})
	if res.OK || res.Code != "account_denied" {
		t.Fatalf("forbidden logout: %q, want account_denied", res.Code)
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
	qualities := make(chan string, 4)
	mux.HandleFunc("/resolve", func(w http.ResponseWriter, r *http.Request) {
		var track customsource.Track
		if err := json.NewDecoder(r.Body).Decode(&track); err != nil {
			t.Error(err)
		}
		qualities <- track.Quality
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
	packs := []packSpec{{Raw: preview.Raw, Children: []string{preview.Sources[0].ID}}}

	// Search declarative source
	searchEnv := mustInvoke(t, "source.search", map[string]any{
		"query": "夜曲",
		"packs": packs,
	})
	if !searchEnv.OK || !strings.Contains(string(searchEnv.Data), "夜曲") {
		t.Fatalf("source.search failed: %+v", searchEnv)
	}

	var found struct{ Tracks []customsource.Track }
	if err := json.Unmarshal(searchEnv.Data, &found); err != nil || len(found.Tracks) != 1 {
		t.Fatalf("search results: %v, %v", found, err)
	}
	for _, quality := range []string{"lossless", "high"} {
		track := found.Tracks[0]
		track.Quality = quality
		res := mustInvoke(t, "source.resolve", map[string]any{"track": track, "packs": packs})
		if !res.OK {
			t.Fatalf("source.resolve (%s): %s", quality, res.Error)
		}
		select {
		case got := <-qualities:
			if got != quality {
				t.Fatalf("resolved quality %q, want %q", got, quality)
			}
		default:
			t.Fatal("no resolve request")
		}
	}

	// Script sources are refused with a reason, however they are dressed.
	manifest.Source.Type, manifest.Source.Script = "lx", "globalThis.lx = {}"
	payload, _ = json.Marshal(manifest)
	if _, err := sourcepack.Sign(payload, priv); err == nil || !strings.Contains(err.Error(), "LX") {
		t.Fatalf("expected LX rejection, got %v", err)
	}
	// Loose settings are not a package: only what was signed runs.
	if env := mustInvoke(t, "source.search", map[string]any{"query": "x", "packs": []packSpec{{Raw: `{"name":"x"}`}}}); env.OK {
		t.Fatalf("unsigned source accepted: %+v", env)
	}
	if env := mustInvoke(t, "source.search", map[string]any{"query": "x"}); env.Code != "no_sources" {
		t.Fatalf("no sources: %+v", env)
	}
}

func TestDownloadHelpersAndPlaylistExport(t *testing.T) {
	// Safe filename strips invalid characters
	fnEnv := mustInvoke(t, "download.safe_filename", map[string]string{
		"title":  "Song: A/B*?",
		"artist": "Artist <1>",
		"ext":    ".flac",
	})
	if !fnEnv.OK {
		t.Fatalf("download.safe_filename failed: %s", fnEnv.Error)
	}
	var fnOut struct{ Filename string }
	if err := json.Unmarshal(fnEnv.Data, &fnOut); err != nil || !strings.HasSuffix(fnOut.Filename, ".flac") || strings.ContainsAny(fnOut.Filename, "/\\:*?<>|") {
		t.Fatalf("unsafe filename: %+v", fnOut)
	}

	// Validate audio headers: FLAC passes, HTML error page fails
	flacB64 := "ZkxhQwAAAA==" // "fLaC\x00\x00\x00"
	okEnv := mustInvoke(t, "download.validate_header", map[string]string{"headerBase64": flacB64})
	if !okEnv.OK || !strings.Contains(string(okEnv.Data), `"valid":true`) || !strings.Contains(string(okEnv.Data), `"FLAC"`) {
		t.Fatalf("expected valid FLAC header, got %+v", okEnv)
	}
	htmlB64 := "PCFET0NUWVBFIGh0bWw+PGh0bWw+NDA0PC9odG1sPg=="
	badEnv := mustInvoke(t, "download.validate_header", map[string]string{"headerBase64": htmlB64})
	if !badEnv.OK || !strings.Contains(string(badEnv.Data), `"valid":false`) {
		t.Fatalf("expected HTML header rejected, got %+v", badEnv)
	}

	// Playlist export M3U8, CSV, JSON
	tracks := []map[string]any{
		{"title": "Blue, \"Live\"", "artist": "Singer", "album": "Alb", "durationMs": 120000, "path": "content://media/1", "sourceId": "local", "sourceKey": "ms:1"},
		{"title": "Pending", "artist": "Unknown", "album": "", "durationMs": 0, "path": "Music/pending.mp3", "sourceId": "import", "sourceKey": "p1"},
	}
	for _, format := range []string{"m3u8", "csv", "json"} {
		expEnv := mustInvoke(t, "playlist.export", map[string]any{"name": "My List", "format": format, "tracks": tracks})
		if !expEnv.OK {
			t.Fatalf("playlist.export %s failed: %s", format, expEnv.Error)
		}
		var out struct {
			Content string
			Count   int
			Skipped int
		}
		if err := json.Unmarshal(expEnv.Data, &out); err != nil {
			t.Fatal(err)
		}
		if format == "m3u8" && (out.Count != 1 || out.Skipped != 1 || strings.Contains(out.Content, "content://") ||
			strings.Count(out.Content, "#EXTINF:") != 1 || !strings.Contains(out.Content, "# 跳过（无路径）: Singer - Blue") ||
			!strings.Contains(out.Content, "#EXTINF:-1,Unknown - Pending\nMusic/pending.mp3\n")) {
			t.Fatalf("unexpected m3u8 export: %+v", out)
		}
		if format == "csv" && (out.Count != 2 || !strings.Contains(out.Content, `"Blue, ""Live"""`)) {
			t.Fatalf("unexpected csv export: %+v", out)
		}
		if format == "json" && (out.Count != 2 || !strings.Contains(out.Content, `"My List"`)) {
			t.Fatalf("unexpected json export: %+v", out)
		}
	}
}

func TestCloudExtrasAndProfileSync(t *testing.T) {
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
		"deviceName": "Android-Test",
		"platform":   "android",
	})
	if !pairEnv.OK {
		t.Fatalf("pair failed: %s", pairEnv.Error)
	}
	var dev deviceDTO
	if err := json.Unmarshal(pairEnv.Data, &dev); err != nil {
		t.Fatal(err)
	}

	now := int64(1735000000000)
	progPayload, _ := json.Marshal(privatecloud.ProgressExtra{
		Song: privatecloud.Song{
			Source: "demo", Key: "k1", Title: "晴天", Artist: "周杰伦", Album: "叶惠美", Duration: 269000,
		},
		PositionMS: 92000,
		UpdatedAt:  now,
		DeviceName: "Windows-PC",
	})
	offPayload, _ := json.Marshal(privatecloud.LyricOffsetExtra{
		Offsets:   map[string]int{"demo\x00k1": -500},
		UpdatedAt: now,
	})
	exEnv := mustInvoke(t, "cloud.exchange_extras", map[string]any{
		"device": dev,
		"after":  0,
		"items": []privatecloud.ExtraItem{
			{Kind: "progress", UpdatedAt: now, Payload: progPayload},
			{Kind: "lyric_offset", UpdatedAt: now, Payload: offPayload},
		},
	})
	if !exEnv.OK {
		t.Fatalf("exchange_extras push failed: %s", exEnv.Error)
	}

	pullEnv := mustInvoke(t, "cloud.exchange_extras", map[string]any{
		"device": dev,
		"after":  0,
	})
	if !pullEnv.OK || !strings.Contains(string(pullEnv.Data), "Windows-PC") || !strings.Contains(string(pullEnv.Data), "-500") {
		t.Fatalf("exchange_extras pull unexpected: %+v", pullEnv)
	}

	// Save & Load Profile
	saveProf := mustInvoke(t, "cloud.save_profile", map[string]any{
		"device": dev,
		"profile": privatecloud.Profile{
			Version: 0,
			Preferences: &privatecloud.Preferences{
				Appearance: "dark",
				Motion:     "lite",
				LyricTrans: true,
			},
		},
	})
	if !saveProf.OK || !strings.Contains(string(saveProf.Data), `"Appearance":"dark"`) {
		t.Fatalf("save_profile failed: %+v", saveProf)
	}

	loadProf := mustInvoke(t, "cloud.load_profile", map[string]any{"device": dev})
	if !loadProf.OK || !strings.Contains(string(loadProf.Data), `"Appearance":"dark"`) {
		t.Fatalf("load_profile failed: %+v", loadProf)
	}

	// Preview restore snapshot
	prevEnv := mustInvoke(t, "cloud.preview_restore", map[string]any{"device": dev})
	if !prevEnv.OK || !strings.Contains(string(prevEnv.Data), "Windows-PC") || !strings.Contains(string(prevEnv.Data), `"Appearance":"dark"`) {
		t.Fatalf("preview_restore unexpected: %+v", prevEnv)
	}
}

func TestCloudErrorCodes(t *testing.T) {
	for status, code := range map[int]string{
		http.StatusInsufficientStorage: "storage_full",
		http.StatusConflict:            "cursor_rollback",
		http.StatusServiceUnavailable:  "server_busy",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if status == http.StatusServiceUnavailable {
				w.Header().Set("Retry-After", "5") // as writeBusy does
			}
			w.WriteHeader(status)
		}))
		device := map[string]any{"base": srv.URL, "token": strings.Repeat("a", 48), "library": strings.Repeat("b", 48)}
		for _, method := range []string{"cloud.exchange", "cloud.exchange_order"} {
			if res := mustInvoke(t, method, map[string]any{"device": device, "after": 0}); res.OK || res.Code != code {
				t.Errorf("%s with status %d = %q %q, want %q", method, status, res.Code, res.Error, code)
			}
		}
		srv.Close()
	}
}
