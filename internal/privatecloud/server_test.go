//go:build !android

package privatecloud

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestPortableSongLocationsNeverCrossTransport(t *testing.T) {
	t.Parallel()
	op := Change{ID: ID(), Kind: "add", List: "likes", Song: Song{
		Source: "device-file", Key: "opaque", Duration: 2900,
		Title: "D:\\Fixture\\demo.wav", Artist: "/storage/emulated/0/Music/demo.wav",
		Album: "https://example.invalid/play?temporary=1",
	}}
	want := op
	want.Song.Title, want.Song.Artist, want.Song.Album = "", "", ""
	in := Batch{Changes: []Change{op}}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var b Batch
		if json.NewDecoder(r.Body).Decode(&b) != nil || len(b.Changes) != 1 || b.Changes[0] != want {
			t.Error("outbound change contained a location or lost its identity")
		}
		// Old history may still contain these tags.
		json.NewEncoder(w).Encode(Batch{After: 1, Changes: []Change{op}})
	}))
	defer srv.Close()
	d := Device{Base: srv.URL, Token: ID()}
	out, err := d.Exchange(t.Context(), in)
	if err != nil || len(out.Changes) != 1 || out.Changes[0] != want || in.Changes[0] != op || CleanChange(op) != want {
		t.Error("legacy replay, mobile checks or caller-owned metadata changed unexpectedly", err)
	}
	for _, title := range []string{"AC/DC", "A: Side One", "2026/12/26", "Run / Return", "C Major", "https in the title"} {
		good := want
		good.Song.Title = title
		if CleanChange(good) != good {
			t.Errorf("stripped ordinary title %q", title)
		}
	}
	bad := op
	bad.Song.Key = "file:///fixture/demo.wav"
	if _, err := d.Exchange(t.Context(), Batch{Changes: []Change{bad}}); !errors.Is(err, ErrInvalidChange) {
		t.Error("unsafe song key was not rejected locally")
	}
	if _, _, err := d.ExchangeOrder(t.Context(), OrderBatch{Updates: []OrderUpdate{{ID: ID(), List: "likes", Songs: []OrderSong{{Source: "demo", Key: bad.Song.Key}}}}}); !errors.Is(err, ErrInvalidChange) {
		t.Error("unsafe order was not rejected locally")
	}
	raw, _ := json.Marshal(QueueExtra{Songs: []Song{op.Song}})
	if _, _, err := d.ExchangeExtras(t.Context(), ExtrasBatch{Items: []ExtraItem{{Kind: "queue", Payload: raw}}}); !errors.Is(err, ErrInvalidChange) {
		t.Error("unsafe extra was not rejected locally")
	}
	if calls.Load() != 1 {
		t.Error("invalid items were sent to the server")
	}
}

// An authorized device can install a signed package and retain it after revocation.
func TestDevicePackages(t *testing.T) {
	t.Parallel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	srv, err := Start(dir, "127.0.0.1:0", "")
	check(err)
	defer srv.Close()
	invite, err := srv.Invite()
	check(err)
	d, err := Pair(t.Context(), invite)
	check(err)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	raw, err := sourcepack.Sign([]byte(`{"format":1,"id":"library","version":"1.0.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Library","endpoint":"https://library.example/resolve"}}`), key)
	check(err)
	check(os.WriteFile(filepath.Join(srv.PackageDir(), "library.cloudysource"), raw, 0600))
	check(os.WriteFile(filepath.Join(srv.PackageDir(), "wrong.cloudysource"), raw, 0600))
	ids, err := d.Packages(t.Context())
	check(err)
	if len(ids) != 1 || ids[0] != "library" {
		t.Fatal(ids)
	}
	p, err := d.Package(t.Context(), ids[0])
	check(err)
	store := sourcepack.Store{Dir: t.TempDir()}
	check(store.Install(p, p.Fingerprint))
	multi, err := sourcepack.Sign([]byte(`{"format":2,"id":"group","version":"2.0.0","minClient":"1.0.0","sources":[{"id":"one","origin":"https://example.invalid","permissions":["network","resolve"],"codecs":["WAV"],"source":{"name":"One","type":"http","endpoint":"https://example.invalid/one"}},{"id":"two","origin":"https://example.invalid","permissions":["network","search","resolve"],"codecs":["FLAC"],"source":{"name":"Two","type":"http","endpoint":"https://example.invalid/two"}}]}`), key)
	check(err)
	check(os.WriteFile(filepath.Join(srv.PackageDir(), "group.cloudysource"), multi, 0600))
	group, err := d.Package(t.Context(), "group")
	check(err)
	if len(group.Sources) != 2 || group.Subscription != "" || group.Fingerprint != p.Fingerprint {
		t.Fatal("v2 package changed in transit")
	}
	check(srv.Revoke(digest(d.Token)))
	if _, err = d.Package(t.Context(), ids[0]); err == nil {
		t.Fatal("revocation ignored")
	}
	entries, err := store.List()
	check(err)
	if len(entries) != 1 || entries[0].Enabled || entries[0].Subscription != "" {
		t.Fatal("installation coupled to server")
	}
}

// An interrupted response can be retried without generating another revision.
func TestSyncRetry(t *testing.T) {
	t.Parallel()
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	invite, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	d, err := Pair(t.Context(), invite)
	if err != nil {
		t.Fatal(err)
	}
	batch := Batch{Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "同步"}}}
	for i := 0; i < 2; i++ {
		out, err := d.Exchange(t.Context(), batch)
		if err != nil || out.After != 1 || len(out.Changes) != 1 {
			t.Fatalf("retry %d: %+v %v", i, out, err)
		}
	}
}

func TestPlaylistImportExtraEmptyAndEqual(t *testing.T) {
	t.Parallel()
	nonEmpty, err := EncodePlaylistImportExtra(playlistImportExtraForTest())
	if err != nil {
		t.Fatal(err)
	}
	sameNewer := playlistImportExtraForTest()
	sameNewer.UpdatedAt = 99999
	sameNewerPayload, err := EncodePlaylistImportExtra(sameNewer)
	if err != nil {
		t.Fatal(err)
	}
	emptyPayload, err := EncodePlaylistImportExtra(PlaylistImportExtra{Lists: map[string]PlaylistImportList{}, UpdatedAt: 200})
	if err != nil {
		t.Fatal(err)
	}

	if isEmptyExtraPayload("playlist_import", nonEmpty) {
		t.Fatal("non-empty playlist_import reported as empty")
	}
	if !isEmptyExtraPayload("playlist_import", emptyPayload) {
		t.Fatal("empty playlist_import not recognized as empty")
	}
	if !bytesEqualExtra("playlist_import", nonEmpty, sameNewerPayload) {
		t.Fatal("identical playlist_import with different UpdatedAt not treated as equal")
	}
	if bytesEqualExtra("playlist_import", nonEmpty, emptyPayload) {
		t.Fatal("different playlist_import payloads reported as equal")
	}

	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}

	// Upload initial non-empty manifest -> version 1.
	out, ok, err := dev.ExchangeExtras(t.Context(), ExtrasBatch{
		After: 0,
		Items: []ExtraItem{{Kind: "playlist_import", UpdatedAt: 123, Payload: nonEmpty}},
	})
	if err != nil || !ok || out.After != 1 {
		t.Fatalf("initial upload failed: out=%+v ok=%t err=%v", out, ok, err)
	}

	// Re-uploading identical content with newer UpdatedAt must NOT bump version.
	out2, ok, err := dev.ExchangeExtras(t.Context(), ExtrasBatch{
		After: 1,
		Items: []ExtraItem{{Kind: "playlist_import", UpdatedAt: 99999, Payload: sameNewerPayload}},
	})
	if err != nil || !ok || out2.After != 1 || len(out2.Items) != 0 {
		t.Fatalf("identical re-upload bumped version: out=%+v ok=%t err=%v", out2, ok, err)
	}

	// Uploading implicit empty payload without Clear must NOT wipe existing manifest.
	out3, ok, err := dev.ExchangeExtras(t.Context(), ExtrasBatch{
		After: 1,
		Items: []ExtraItem{{Kind: "playlist_import", UpdatedAt: 200, Payload: emptyPayload}},
	})
	if err != nil || !ok || out3.After != 1 || len(out3.Items) != 0 {
		t.Fatalf("implicit empty payload wiped state: out=%+v ok=%t err=%v", out3, ok, err)
	}

	// Explicit Clear=true DOES wipe existing manifest and bump version to 2.
	out4, ok, err := dev.ExchangeExtras(t.Context(), ExtrasBatch{
		After: 1,
		Items: []ExtraItem{{Kind: "playlist_import", UpdatedAt: 300, Clear: true, Payload: emptyPayload}},
	})
	if err != nil || !ok || out4.After != 2 || len(out4.Items) != 1 {
		t.Fatalf("explicit clear failed: out=%+v ok=%t err=%v", out4, ok, err)
	}
}

func TestOrderExchangeBytePagination(t *testing.T) {
	t.Parallel()
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}

	// Build 4 playlists with ~700 KiB JSON each (~2.8 MiB total > 2 MiB response cap).
	makeSongs := func(prefix string, n int) []OrderSong {
		songs := make([]OrderSong, n)
		pad := strings.Repeat("k", 200)
		for i := range n {
			songs[i] = OrderSong{Source: "demo", Key: fmt.Sprintf("%s-%04d-%s", prefix, i, pad)}
		}
		return songs
	}
	for i := range 4 {
		songs := makeSongs(fmt.Sprintf("p%d", i), 2800)
		if _, _, err := dev.ExchangeOrder(t.Context(), OrderBatch{
			After:   int64(i),
			Updates: []OrderUpdate{{ID: ID(), List: ID(), Songs: songs}},
		}); err != nil {
			t.Fatalf("seed order %d failed: %v", i, err)
		}
	}

	// Pulling from After=0 must paginate under 2 MiB and advance After incrementally.
	var total int
	var after int64
	pages := 0
	for {
		out, ok, err := dev.ExchangeOrder(t.Context(), OrderBatch{After: after})
		if err != nil || !ok {
			t.Fatalf("page %d failed: ok=%t err=%v", pages, ok, err)
		}
		if len(out.Records) == 0 {
			break
		}
		pages++
		total += len(out.Records)
		if out.After <= after {
			t.Fatalf("After did not advance: prev=%d got=%d", after, out.After)
		}
		after = out.After
		if pages > 10 {
			t.Fatal("pagination did not terminate")
		}
	}
	if total != 4 || pages < 2 {
		t.Fatalf("expected 4 records across >=2 pages, got total=%d pages=%d", total, pages)
	}
}

func TestValidateExtraDeviceNameAndLyricOffsetHardening(t *testing.T) {
	t.Parallel()
	goodSong := Song{Source: "demo", Key: "k1", Title: "t"}
	for _, badDev := range []string{"pc\n1", "pc\u202e1", `pc\name`, "pc\x001"} {
		raw, _ := json.Marshal(ProgressExtra{Song: goodSong, PositionMS: 100, DeviceName: badDev})
		if err := ValidateExtra(ExtraItem{Kind: "progress", Payload: raw}); err == nil {
			t.Fatalf("accepted bad ProgressExtra.DeviceName %q", badDev)
		}
	}
	// Raw invalid UTF-8 bytes in Payload must be rejected instead of silently coerced to U+FFFD.
	invalidUTF8Progress := []byte("{\"song\":{\"Source\":\"demo\",\"Key\":\"k1\",\"Title\":\"t\"},\"positionMs\":100,\"deviceName\":\"pc\xff\xfe\"}")
	if err := ValidateExtra(ExtraItem{Kind: "progress", Payload: invalidUTF8Progress}); err == nil {
		t.Fatal("accepted raw invalid UTF-8 in ProgressExtra payload")
	}
	// JSON \u005c bypasses naive raw `\\` substring check; decoded check must catch it.
	escapedProgress := []byte(`{"song":{"Source":"demo","Key":"k1","Title":"t"},"positionMs":10,"deviceName":"a\u005cb"}`)
	if err := ValidateExtra(ExtraItem{Kind: "progress", Payload: escapedProgress}); err == nil {
		t.Fatal("accepted \\u005c backslash in ProgressExtra.DeviceName")
	}
	for _, badKey := range []string{"k\n1", "k\u202e1", `a\b`} {
		raw, _ := json.Marshal(LyricOffsetExtra{Offsets: map[string]int{badKey: 100}})
		if err := ValidateExtra(ExtraItem{Kind: "lyric_offset", Payload: raw}); err == nil {
			t.Fatalf("accepted bad LyricOffsetExtra key %q", badKey)
		}
	}
	escapedOffset := []byte(`{"offsets":{"a\u005cb":100}}`)
	if err := ValidateExtra(ExtraItem{Kind: "lyric_offset", Payload: escapedOffset}); err == nil {
		t.Fatal("accepted \\u005c backslash in LyricOffsetExtra key")
	}
}

func TestPackagesAndBridgeStrictJSON(t *testing.T) {
	t.Parallel()
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/packages", "/v1/package-info", "/v1/bridge"} {
		for _, body := range []string{`{"unknown":1}`, `{}{}`} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+dev.Token)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			srv.ServeHTTP(w, req)
			if w.Code != 400 {
				t.Fatalf("%s with %s got %d, want 400", path, body, w.Code)
			}
		}
	}
}
