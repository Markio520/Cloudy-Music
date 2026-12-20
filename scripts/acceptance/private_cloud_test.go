//go:build windows

package acceptance

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type packagedTrack struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Artist     string `json:"artist"`
	DurationMS int64  `json:"duration_ms"`
	Source     string `json:"source"`
	Key        string `json:"key"`
}

// packagedPCResponse is one line of the packaged app's automation protocol,
// including the Extra payload of the private-cloud and bridge commands.
type packagedPCResponse struct {
	UI *struct {
		Background bool
		Nodes      []struct {
			ID, Label           string
			Offscreen, Disabled bool
		}
	} `json:"ui"`
	PNG   []byte `json:"png"`
	Error string `json:"error"`
	App   *struct {
		Isolated bool   `json:"isolated"`
		PID      int    `json:"pid"`
		Version  string `json:"version"`
	} `json:"app"`
	State *struct {
		Playing       bool            `json:"playing"`
		Ready         bool            `json:"ready"`
		PositionMS    int64           `json:"position_ms"`
		DurationMS    int64           `json:"duration_ms"`
		Volume        float64         `json:"volume"`
		CanLike       bool            `json:"can_like"`
		Liked         bool            `json:"liked"`
		PlaybackError string          `json:"playback_error"`
		QueueCount    int             `json:"queue_count"`
		Track         *packagedTrack  `json:"track"`
		LastEnded     *packagedTrack  `json:"last_ended"`
		SearchResults []packagedTrack `json:"search_results"`
	} `json:"state"`
	Extra map[string]any `json:"extra"`
}

type packagedApp struct {
	t       *testing.T
	exe     string
	profile string
	cmd     *exec.Cmd
	conn    net.Conn
	enc     *json.Encoder
	dec     *json.Decoder
	input   io.WriteCloser
}

func bootPackagedApp(t *testing.T, exe, profile string) *packagedApp {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(profile, "app"), 0o700); err != nil {
		t.Fatal(err)
	}
	settingsFile := filepath.Join(profile, "app", "settings.json")
	if _, err := os.Stat(settingsFile); os.IsNotExist(err) {
		if err := os.WriteFile(settingsFile, []byte(`{"motion":"off","volume":0}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	id := fmt.Sprint(time.Now().UnixNano())
	sock := filepath.Join(os.TempDir(), "cm-c-"+id+".sock")
	_ = os.Remove(sock)
	cmd := exec.Command(exe, "--hidden")
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = append(os.Environ(),
		"CLOUDY_MCP_PROFILE="+profile, "CLOUDY_MCP_SESSION="+id, "CLOUDY_AUTOMATION_SOCKET="+sock,
		"CLOUDY_MCP_AUDIBLE=0", "CLOUDY_RESOURCES=", "CLOUDY_MUSIC_SOURCE_CREDENTIALS=")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var conn net.Conn
	for i := 0; i < 300; i++ {
		conn, err = net.DialTimeout("unix", sock, 200*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("automation socket not ready: %v", err)
	}
	app := &packagedApp{t: t, exe: exe, profile: profile, cmd: cmd, conn: conn, enc: json.NewEncoder(conn), dec: json.NewDecoder(conn), input: input}
	t.Cleanup(app.shutdown)
	app.call("hello", nil)
	return app
}

func (a *packagedApp) shutdown() {
	if a.conn != nil {
		_ = a.conn.Close()
		a.conn = nil
	}
	if a.input != nil {
		_ = a.input.Close()
		a.input = nil
	}
	if a.cmd != nil {
		_ = a.cmd.Wait()
		a.cmd = nil
	}
}

// callRaw sends one automation request; fields are merged at the top level of
// the request (paths, query, enabled, args, ...).
func (a *packagedApp) callRaw(action string, fields map[string]any) packagedPCResponse {
	a.t.Helper()
	resp, err := a.callUntil(action, fields, time.Now().Add(90*time.Second))
	if err != nil {
		a.t.Fatalf("%s: %v", action, err)
	}
	return resp
}

// A row with a fixed playback budget must not spend 90 seconds waiting
// for its last reply. A timed-out stream is terminal; never retry on it.
func (a *packagedApp) callUntil(action string, fields map[string]any, deadline time.Time) (packagedPCResponse, error) {
	var resp packagedPCResponse
	if a.conn == nil {
		return resp, fmt.Errorf("app is not running")
	}
	if err := a.conn.SetDeadline(deadline); err != nil {
		return resp, fmt.Errorf("deadline: %w", err)
	}
	req := map[string]any{"action": action}
	for k, v := range fields {
		req[k] = v
	}
	if err := a.enc.Encode(req); err != nil {
		return resp, fmt.Errorf("encode: %w", err)
	}
	if err := a.dec.Decode(&resp); err != nil {
		return resp, fmt.Errorf("decode: %w", err)
	}
	return resp, nil
}

func (a *packagedApp) call(action string, fields map[string]any) packagedPCResponse {
	a.t.Helper()
	resp := a.callRaw(action, fields)
	if resp.Error != "" {
		a.t.Fatalf("%s failed: %s", action, resp.Error)
	}
	return resp
}

func (a *packagedApp) quit() {
	a.t.Helper()
	resp := a.callRaw("quit", nil)
	if resp.Error != "" {
		a.t.Fatalf("quit: %s", resp.Error)
	}
	a.shutdown()
}

// cloudState polls cloud_state until fn accepts the extra map.
func (a *packagedApp) cloudState(what string, timeout time.Duration, fn func(ex map[string]any) bool) map[string]any {
	a.t.Helper()
	deadline := time.Now().Add(timeout)
	var last map[string]any
	for time.Now().Before(deadline) {
		resp := a.callRaw("cloud_state", nil)
		if resp.Error != "" {
			a.t.Fatalf("cloud_state: %s", resp.Error)
		}
		last = resp.Extra
		if fn(last) {
			return last
		}
		time.Sleep(150 * time.Millisecond)
	}
	a.t.Fatalf("timed out waiting for %s; last cloud_state=%v", what, last)
	return nil
}

func stateTrue(ex map[string]any, key string) bool {
	v, _ := ex[key].(bool)
	return v
}

func extraStrings(ex map[string]any, key string) []string {
	raw, _ := ex[key].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// serverChanges returns every change the cloud has recorded for an observer
// device.
func serverChanges(t *testing.T, dev cloud.Device) []cloud.Change {
	t.Helper()
	var all []cloud.Change
	after := int64(0)
	for {
		out, err := dev.Exchange(context.Background(), cloud.Batch{After: after})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, out.Changes...)
		if len(out.Changes) < 100 {
			return all
		}
		after = out.After
	}
}

func hasLikeChange(changes []cloud.Change, title string, add bool) bool {
	want := "remove"
	if add {
		want = "add"
	}
	for _, c := range changes {
		if c.Kind == want && c.List == "likes" && c.Song.Title == title {
			return true
		}
	}
	return false
}

// hasLikeRemoval reports whether a remove change took back the like that was
// added for title. Remove changes carry only the song's source and key.
func hasLikeRemoval(changes []cloud.Change, title string) bool {
	var source, key string
	for _, c := range changes {
		if c.Kind == "add" && c.List == "likes" && c.Song.Title == title {
			source, key = c.Song.Source, c.Song.Key
		}
	}
	if key == "" {
		return false
	}
	for _, c := range changes {
		if c.Kind == "remove" && c.List == "likes" && c.Song.Source == source && c.Song.Key == key {
			return true
		}
	}
	return false
}

func hasPlaylist(changes []cloud.Change, name string) bool {
	for _, c := range changes {
		if c.Kind == "create" && c.Name == name {
			return true
		}
	}
	return false
}

func waitServer(t *testing.T, dev cloud.Device, what string, timeout time.Duration, fn func([]cloud.Change) bool) {
	t.Helper()
	start := time.Now()
	for time.Since(start) < timeout {
		if fn(serverChanges(t, dev)) {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for server to have %s", what)
}

func portClosed(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
	if err != nil {
		return true
	}
	_ = conn.Close()
	return false
}

// enableSampleSource installs the test source pack, enables the package and
// its lossless sample source, then installs and starts the trusted bridge.
func enableSampleSource(t *testing.T, app *packagedApp) {
	t.Helper()
	app.call("packages_list", nil)
	app.call("package_install", map[string]any{"args": map[string]any{"id": "cloudy-sample-studio"}})
	app.cloudState("pack installed disabled", 15*time.Second, func(ex map[string]any) bool {
		for _, p := range ex["packs"].([]any) {
			m := p.(map[string]any)
			if m["id"] == "cloudy-sample-studio" && !stateTrue(m, "enabled") {
				for _, c := range m["children"].([]any) {
					if stateTrue(c.(map[string]any), "enabled") {
						return false
					}
				}
				return true
			}
		}
		return false
	})
	app.call("package_set_enabled", map[string]any{"enabled": true, "args": map[string]any{"id": "cloudy-sample-studio"}})
	app.call("package_set_child", map[string]any{"enabled": true, "args": map[string]any{"id": "cloudy-sample-studio", "child": "sample-lossless"}})
	app.cloudState("pack and chosen source enabled", 15*time.Second, func(ex map[string]any) bool {
		for _, p := range ex["packs"].([]any) {
			m := p.(map[string]any)
			if m["id"] != "cloudy-sample-studio" || !stateTrue(m, "enabled") {
				continue
			}
			for _, c := range m["children"].([]any) {
				cm := c.(map[string]any)
				if cm["id"] == "sample-lossless" {
					return stateTrue(cm, "enabled")
				}
			}
		}
		return false
	})
	list := app.call("bridge_list", nil)
	items, _ := list.Extra["items"].([]any)
	if len(items) != 1 || list.Extra["rejected"].(float64) != 0 {
		t.Fatalf("bridge_list: %v", list.Extra)
	}
	item := items[0].(map[string]any)
	if item["version"] != "1.3.0" || item["protocol"] != "http-v1" || !stateTrue(item, "compatible") || item["install"] != "安装" {
		t.Fatalf("bridge item: %v", item)
	}
	sha := item["sha256"].(string)
	installed := app.call("bridge_install", map[string]any{"args": map[string]any{"sha256": sha}})
	if installed.Extra["installed"] != "1.3.0" {
		t.Fatalf("bridge_install: %v", installed.Extra)
	}
	app.cloudState("bridge installed not started", 10*time.Second, func(ex map[string]any) bool {
		return ex["bridge_installed"] == "1.3.0" && ex["bridge_status"] == "stopped"
	})
	app.call("bridge_start", nil)
	running := app.cloudState("bridge running", 20*time.Second, func(ex map[string]any) bool {
		return ex["bridge_status"] == "running_managed"
	})
	if running["bridge_version"] != "1.3.0" || running["bridge_protocol"] != "http-v1" {
		t.Fatalf("bridge running state: %v", running)
	}
}

// waitCurrentTrack waits until the app has a current likeable track and
// returns its ID.
func waitCurrentTrack(t *testing.T, app *packagedApp) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		st := app.call("state", nil).State
		if st != nil && st.Track != nil && st.Track.ID != "" && st.CanLike {
			return st.Track.ID
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("no likeable current track")
	return ""
}

// playlistExtraRows returns the rows of a playlist_import_state / manage extra.
func playlistExtraRows(ex map[string]any) []map[string]any {
	raw, _ := ex["rows"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, v := range raw {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func rowAt(rows []map[string]any, pos int) map[string]any {
	for _, r := range rows {
		if int(r["pos"].(float64)) == pos {
			return r
		}
	}
	return nil
}

// playlistState polls playlist_import_state until fn accepts the extra map.
func (a *packagedApp) playlistState(what string, timeout time.Duration, fn func(ex map[string]any) bool) map[string]any {
	a.t.Helper()
	deadline := time.Now().Add(timeout)
	var last map[string]any
	for time.Now().Before(deadline) {
		resp := a.callRaw("playlist_import_state", nil)
		if resp.Error != "" {
			a.t.Fatalf("playlist_import_state: %s", resp.Error)
		}
		last = resp.Extra
		if fn(last) {
			return last
		}
		time.Sleep(150 * time.Millisecond)
	}
	a.t.Fatalf("timed out waiting for %s; last playlist_import_state=%v", what, last)
	return nil
}

// importCSV is the offline CSV the acceptance imports: entries that can match
// the self-made bridge media (the bridge generates its WAV samples in place;
// tone.wav is Pulse Horizon / Studio Synth 10000 ms, cover_resonance.wav is
// Cloudy Resonance / Cover Ensemble 4000 ms), a duplicate, an entry with no
// artist (pending), and an entry that matches nothing (the failure case).
const importCSV = "title,artist,album,duration\n" +
	"Cloudy Resonance,Cover Ensemble,Tribute Sessions,0:04\n" +
	"Pulse Horizon,Studio Synth,Round 4B Fixtures,0:10\n" +
	"Cloudy Resonance,Cover Ensemble,Tribute Sessions,0:04\n" +
	"Cloudy Resonance,,,0:04\n" +
	"Nonexistent Song,Nobody,Nowhere,0:03\n"

// TestPackagedPrivateCloudAndBridge drives the real packaged player through
// the C flow with three isolated profiles and a real private-cloud server:
// A pairs, confirms the bind (auto sync defaults on), installs the source
// pack and bridge, likes a bridge track and imports an offline CSV playlist
// without matching it; B installs fresh, pairs, opens the synced playlist's
// import management before it has any pack, confirms the source pack and
// trusted bridge component, rematches, checks original identity, order,
// duplicates, manual choice and lock, plays from the playlist entry (first
// frame, full decode, natural end, and an unplayable entry's failure), then
// unlikes A's track; A restarts and pulls the unlike with no action; C opens
// the same import management without packs, rematches after supplementing the
// pack, and is revoked.
func TestPackagedPrivateCloudAndBridge(t *testing.T) {
	exe := os.Getenv("CLOUDY_MUSIC_TEST_EXE")
	if exe == "" {
		t.Skip("set CLOUDY_MUSIC_TEST_EXE to the packaged player built with the test bridge key")
	}
	bridgeDir := os.Getenv("CLOUDY_TEST_BRIDGE_DIR")
	packFile := os.Getenv("CLOUDY_TEST_PACK")
	if bridgeDir == "" || packFile == "" {
		t.Skip("set CLOUDY_TEST_BRIDGE_DIR and CLOUDY_TEST_PACK to the staged test artifacts")
	}
	exe, _ = filepath.Abs(exe)

	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	packBytes, err := os.ReadFile(packFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.PackageDir(), "cloudy-sample-studio.cloudysource"), packBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srv.BridgeDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	bridgeEntries, err := os.ReadDir(bridgeDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range bridgeEntries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(bridgeDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(srv.BridgeDir(), e.Name()), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	observer, err := cloud.Pair(context.Background(), mustInvite(t, srv))
	if err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	csvFile := filepath.Join(work, "acceptance-import.csv")
	if err := os.WriteFile(csvFile, []byte(importCSV), 0o600); err != nil {
		t.Fatal(err)
	}
	const importName = "acceptance-import"
	const likeTitle = "Cloudy Resonance"
	// The source id a package's child gets in the source manager.
	const packSource = "pack-cloudy-sample-studio.sample-lossless"

	// ---------- Profile A: pair, confirm bind, like, import without matching ----------
	profileA := filepath.Join(work, "profile-A")
	a := bootPackagedApp(t, exe, profileA)
	pairA := a.call("cloud_pair", map[string]any{"args": map[string]any{"invite": mustInvite(t, srv)}})
	if !stateTrue(pairA.Extra, "paired") || !stateTrue(pairA.Extra, "pending_bind") || stateTrue(pairA.Extra, "auto_sync") {
		t.Fatalf("A after pairing: %v", pairA.Extra)
	}
	a.call("cloud_sync", nil)
	boundA := a.cloudState("A first bind", 20*time.Second, func(ex map[string]any) bool {
		return !stateTrue(ex, "pending_bind") && !stateTrue(ex, "busy") && ex["last_success"] != ""
	})
	if !stateTrue(boundA, "auto_sync") || boundA["auto_sync_choice"] != "on" {
		t.Fatalf("A first bind should default auto sync on: %v", boundA)
	}
	if ex, _ := boundA["extra_sync"].(map[string]any); ex != nil {
		for _, k := range []string{"history", "progress", "queue", "lyric_offset"} {
			if v, _ := ex[k].(bool); v {
				t.Fatalf("A optional sync range %s turned on by binding", k)
			}
		}
	}
	t.Log("A bound: auto sync default on, optional ranges off")

	enableSampleSource(t, a)
	foundA := a.call("search", map[string]any{"query": "Cloudy Resonance Cover Ensemble"})
	if foundA.State == nil || len(foundA.State.SearchResults) == 0 {
		t.Fatal("A: no bridge search results")
	}
	matchID := foundA.State.SearchResults[0].ID
	matchName := foundA.State.SearchResults[0].Name
	if matchName != likeTitle {
		t.Fatalf("A: first result for the exact query is %q, want %q", matchName, likeTitle)
	}
	a.call("play_song", map[string]any{"args": map[string]any{"id": matchID}})
	trackA := waitCurrentTrack(t, a)
	likeStart := time.Now()
	a.call("set_liked", map[string]any{"enabled": true, "args": map[string]any{"id": trackA}})
	imported := a.call("playlist_import_file", map[string]any{"args": map[string]any{"path": csvFile, "auto_match": false}})
	if imported.Extra == nil || imported.Extra["count"].(float64) != 5 {
		t.Fatalf("A import: %v", imported.Extra)
	}
	wantTitles := []string{"Cloudy Resonance", "Pulse Horizon", "Cloudy Resonance", "Cloudy Resonance", "Nonexistent Song"}
	waitServer(t, observer, "A's like and imported playlist manifest", 15*time.Second, func(ch []cloud.Change) bool {
		// The playlist header and its import manifest travel in separate requests.
		// Do not shut down A in the middle of the second request.
		if !hasLikeChange(ch, matchName, true) || !hasPlaylist(ch, importName) {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		batch, ok, err := observer.ExchangeExtras(ctx, cloud.ExtrasBatch{})
		if err != nil || !ok {
			t.Fatalf("read import manifest: supported=%v err=%v", ok, err)
		}
		for _, item := range batch.Items {
			if item.Kind != "playlist_import" || item.Clear {
				continue
			}
			manifest, err := cloud.DecodePlaylistImportExtra(item.Payload)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range ch {
				if c.Kind != "create" || c.Name != importName {
					continue
				}
				entries := manifest.Lists[c.List].Entries
				if len(entries) != len(wantTitles) {
					continue
				}
				for i, e := range entries {
					if e.Title != wantTitles[i] {
						t.Fatalf("server import row %d: wrong title", i+1)
					}
				}
				return true
			}
		}
		return false
	})
	t.Logf("A: liked %q and imported %q (5 entries, no matching yet); both reached the server by automatic sync in %v (debounce 1.5s + sync)", matchName, importName, time.Since(likeStart))
	a.quit()
	time.Sleep(500 * time.Millisecond)
	if !portClosed("127.0.0.1:18100") {
		t.Fatal("A's managed bridge kept listening after the app quit")
	}

	// ---------- Profile B: fresh install, pair, import management, rematch, play ----------
	profileB := filepath.Join(work, "profile-B")
	b := bootPackagedApp(t, exe, profileB)
	if stateTrue(b.call("cloud_state", nil).Extra, "paired") {
		t.Fatal("fresh B profile is already paired")
	}
	pairB := b.call("cloud_pair", map[string]any{"args": map[string]any{"invite": mustInvite(t, srv)}})
	if !stateTrue(pairB.Extra, "pending_bind") {
		t.Fatalf("B after pairing: %v", pairB.Extra)
	}
	b.call("cloud_sync", nil)
	boundB := b.cloudState("B first bind", 20*time.Second, func(ex map[string]any) bool {
		return !stateTrue(ex, "pending_bind") && !stateTrue(ex, "busy") && ex["last_success"] != ""
	})
	if !stateTrue(boundB, "auto_sync") {
		t.Fatal("B auto sync not on by default after bind")
	}
	if likes := extraStrings(boundB, "likes"); !containsString(likes, matchName) {
		t.Fatalf("B did not pull A's like: %v", likes)
	}
	if lists := extraStrings(boundB, "playlists"); !containsString(lists, importName) {
		t.Fatalf("B did not pull A's imported playlist: %v", lists)
	}
	t.Log("B fresh install: paired, bound, pulled A's favorite and imported playlist")

	// B has no pack yet: open the synced playlist's import management and check
	// the entries arrived with their original identity, order and duplicates.
	b.call("playlist_import_manage", map[string]any{"args": map[string]any{"name": importName}})
	bState := b.playlistState("B import rows loaded", 15*time.Second, func(ex map[string]any) bool {
		return len(playlistExtraRows(ex)) == 5
	})
	bRows := playlistExtraRows(bState)
	for i, r := range bRows {
		if int(r["pos"].(float64)) != i+1 || r["title"] != wantTitles[i] {
			t.Fatalf("B row %d original identity: %v", i+1, r)
		}
		if r["status"] != "unmatched" || r["chosen_key"] != "" || len(r["candidates"].([]any)) != 0 {
			t.Fatalf("B row %d without any pack should be unmatched with no candidates: %v", i+1, r)
		}
		if r["source_id"] != "" || r["source_key"] != "" {
			t.Fatalf("B row %d changed the original source identity: %v", i+1, r)
		}
	}
	if bRows[0]["artists"].([]any)[0] != "Cover Ensemble" || bRows[0]["album"] != "Tribute Sessions" || int(bRows[0]["duration_ms"].(float64)) != 4000 {
		t.Fatalf("B row 1 original identity: %v", bRows[0])
	}
	if bRows[2]["title"] != bRows[0]["title"] || bRows[2]["artists"].([]any)[0] != bRows[0]["artists"].([]any)[0] {
		t.Fatalf("B duplicate row lost: %v vs %v", bRows[0], bRows[2])
	}
	t.Logf("B import management before any pack: 5 entries in order, duplicate kept, original identity kept, all unmatched")

	plist := b.call("packages_list", nil)
	packs, _ := plist.Extra["packages"].([]any)
	if len(packs) != 1 {
		t.Fatalf("packages_list: %v", plist.Extra)
	}
	pack0 := packs[0].(map[string]any)
	if pack0["id"] != "cloudy-sample-studio" || pack0["version"] != "1.1.0" || pack0["format"].(float64) != 2 {
		t.Fatalf("unexpected package metadata: %v", pack0)
	}
	if srcs, _ := pack0["sources"].([]any); len(srcs) != 2 {
		t.Fatalf("package sources: %v", pack0["sources"])
	}
	t.Log("B package metadata: id, version, format, sources, permissions listed before download")

	enableSampleSource(t, b)
	t.Log("B: package installed disabled, package and sample-lossless enabled; bridge component verified, installed, started")

	// Rematch the synced playlist's entries against the enabled source.
	b.call("playlist_import_rematch", nil)
	bState = b.playlistState("B rematch finished", 25*time.Second, func(ex map[string]any) bool {
		if stateTrue(ex, "matching") {
			return false
		}
		r1 := rowAt(playlistExtraRows(ex), 1)
		return r1 != nil && r1["status"] == "matched"
	})
	bRows = playlistExtraRows(bState)
	if r := rowAt(bRows, 1); r["status"] != "matched" || r["chosen_source"] != packSource || r["chosen_key"] != "1003" {
		t.Fatalf("B row 1 after rematch: %v", r)
	}
	if r := rowAt(bRows, 2); r["status"] != "matched" || r["chosen_key"] != "1002" {
		t.Fatalf("B row 2 after rematch: %v", r)
	}
	if r := rowAt(bRows, 3); r["status"] != "matched" || r["chosen_key"] != "1003" {
		t.Fatalf("B duplicate row after rematch: %v", r)
	}
	if r := rowAt(bRows, 4); r["status"] != "pending" || len(r["candidates"].([]any)) < 1 || r["chosen_key"] != "" {
		t.Fatalf("B row 4 should be pending with a candidate and no automatic choice: %v", r)
	}
	if r := rowAt(bRows, 5); r["status"] != "unmatched" || len(r["candidates"].([]any)) != 0 {
		t.Fatalf("B row 5 should stay unmatched: %v", r)
	}
	t.Log("B rematch: rows 1/2/3 matched to sample-lossless 1003/1002/1003, row 4 pending, row 5 unmatched")

	// Manual choice for the pending row, then lock it.
	b.call("playlist_import_choose", map[string]any{"args": map[string]any{"pos": float64(4), "source": packSource, "key": "1003"}})
	b.playlistState("B row 4 chosen by hand", 10*time.Second, func(ex map[string]any) bool {
		r := rowAt(playlistExtraRows(ex), 4)
		return r != nil && r["status"] == "matched" && r["chosen_key"] == "1003" && r["manual"] == true
	})
	b.call("playlist_import_lock", map[string]any{"args": map[string]any{"pos": float64(4), "locked": true}})
	bState = b.playlistState("B row 4 locked", 10*time.Second, func(ex map[string]any) bool {
		r := rowAt(playlistExtraRows(ex), 4)
		return r != nil && r["locked"] == true
	})
	if r := rowAt(playlistExtraRows(bState), 4); r["chosen_key"] != "1003" || r["manual"] != true {
		t.Fatalf("B row 4 after lock: %v", r)
	}
	// Rematch again: the locked / manually chosen row must not change, the
	// other entries keep their matches, the duplicate stays.
	b.call("playlist_import_rematch", nil)
	bState = b.playlistState("B second rematch finished", 25*time.Second, func(ex map[string]any) bool {
		if stateTrue(ex, "matching") {
			return false
		}
		r := rowAt(playlistExtraRows(ex), 1)
		return r != nil && r["status"] == "matched"
	})
	bRows = playlistExtraRows(bState)
	if r := rowAt(bRows, 4); r["chosen_key"] != "1003" || r["manual"] != true || r["locked"] != true {
		t.Fatalf("B locked row changed after rematch: %v", r)
	}
	if r := rowAt(bRows, 3); r["status"] != "matched" || r["chosen_key"] != "1003" {
		t.Fatalf("B duplicate row changed after rematch: %v", r)
	}
	t.Log("B manual choice and lock kept across a second rematch; duplicates and order kept")

	// Play from the playlist entry (not a global search hit): row 1 is the
	// matched Cloudy Resonance, chosen sample-lossless/1003.
	if st := b.call("state", nil).State; st == nil || st.LastEnded != nil || st.Volume != 0 {
		t.Fatal("expected a fresh, muted playback session")
	}
	playStart := time.Now()
	played := b.call("playlist_play", map[string]any{"args": map[string]any{"name": importName, "index": float64(0)}})
	if played.Extra["source"] != packSource || played.Extra["key"] != "1003" || played.Extra["played"] != true {
		t.Fatalf("B playlist_play: %v", played.Extra)
	}
	wantID := fmt.Sprint(customsource.GlobalID(packSource, "1003"))
	var firstFrame time.Duration
	var durationMS int64
	naturalEnd := false
	var playedID, playedSource, playedKey string
	recorded := false
	for time.Since(playStart) < 40*time.Second {
		st := b.call("state", nil).State
		if st == nil {
			continue
		}
		if st.PlaybackError != "" {
			t.Fatalf("playback error: %s (track=%v)", st.PlaybackError, st.Track)
		}
		if end := st.LastEnded; end != nil {
			if end.ID != wantID || end.Source != packSource || end.Key != "1003" {
				t.Fatalf("unexpected playback end event: %v", end)
			}
			naturalEnd = true
			break
		}
		if st.Track == nil || st.Track.ID == "" {
			time.Sleep(60 * time.Millisecond)
			continue
		}
		if !recorded {
			playedID, playedSource, playedKey = st.Track.ID, st.Track.Source, st.Track.Key
			recorded = true
			if playedID != wantID {
				t.Fatalf("B playlist entry played %q (%s/%s), want %q", st.Track.Name, playedSource, playedKey, wantID)
			}
		}
		if st.Track.ID != wantID {
			t.Fatal("track changed without a matching playback end event")
		}
		if firstFrame == 0 && st.Ready && st.PositionMS > 0 {
			firstFrame = time.Since(playStart)
		}
		if st.DurationMS > 0 {
			durationMS = st.DurationMS
		}
		time.Sleep(60 * time.Millisecond)
	}
	if playedID != wantID || playedSource != packSource || playedKey != "1003" {
		t.Fatalf("B played track identity: id=%q source=%q key=%q (want id=%q source=%s key=1003)", playedID, playedSource, playedKey, wantID, packSource)
	}
	if firstFrame == 0 || !naturalEnd || durationMS != 4000 {
		t.Fatalf("B playlist playback did not complete naturally: firstFrame=%v duration=%d naturalEnd=%v", firstFrame, durationMS, naturalEnd)
	}
	elapsed := time.Since(playStart)
	fullDecode := b.call("check_full", map[string]any{"args": map[string]any{
		"source": packSource, "key": "1003", "title": "Cloudy Resonance", "duration_ms": float64(4000),
		"artists": []any{"Cover Ensemble"},
	}})
	info, _ := fullDecode.Extra["info"].(string)
	if !strings.Contains(info, "4000 ms") || fullDecode.Extra["source"] != packSource || fullDecode.Extra["key"] != "1003" {
		t.Fatalf("B full decode check: %v", fullDecode.Extra)
	}
	t.Logf("B playlist entry playback: entry=1 chosen=%s/1003 id=%s firstFrame=%v fullDecode=%q naturalEnd=true event=Listened(ended=true) duration=%dms total=%v muted=true",
		packSource, playedID, firstFrame, info, durationMS, elapsed)

	// Failure case: the unmatched entry (row 5) cannot play; the click path
	// refuses it and what plays does not change.
	failed := b.call("playlist_play", map[string]any{"args": map[string]any{"name": importName, "index": float64(4)}})
	if failed.Extra["played"] != false || failed.Extra["failure"] != "unplayable" || failed.Extra["playable"] != false {
		t.Fatalf("B unmatched entry: %v", failed.Extra)
	}
	t.Logf("B playlist entry failure: entry=5 unmatched entry refused (played=false, reason=unplayable), nothing else started")

	// B unlikes A's favorite: play the playlist entry again (same recording
	// sample-lossless/1003 that A liked) and take the like back.
	b.call("playlist_play", map[string]any{"args": map[string]any{"name": importName, "index": float64(0)}})
	var st *packagedPCResponse
	for i := 0; i < 60; i++ {
		r := b.call("state", nil)
		if r.State != nil && r.State.Track != nil && r.State.Track.ID == wantID && r.State.CanLike {
			st = &r
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st == nil || !st.State.Liked {
		t.Fatalf("B playlist entry should be the liked track: %+v", st)
	}
	b.call("set_liked", map[string]any{"enabled": false, "args": map[string]any{"id": st.State.Track.ID}})
	unliked := false
	for i := 0; i < 40; i++ {
		if s := b.call("state", nil).State; s != nil && !s.Liked {
			unliked = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !unliked {
		t.Fatalf("B did not unlike the track locally; cloud_state=%v", b.call("cloud_state", nil).Extra)
	}
	syncDeadline := time.Now().Add(12 * time.Second)
	removed := false
	for time.Now().Before(syncDeadline) {
		if hasLikeRemoval(serverChanges(t, observer), matchName) {
			removed = true
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !removed {
		t.Fatalf("B unlike did not reach the server; cloud_state=%v", b.call("cloud_state", nil).Extra)
	}
	t.Logf("B unliked %q from the playlist entry; removal synced to server", matchName)
	b.quit()
	time.Sleep(500 * time.Millisecond)
	if !portClosed("127.0.0.1:18100") {
		t.Fatal("managed bridge kept listening after the app quit")
	}
	t.Log("B quit: managed bridge stopped with the app")

	// ---------- Profile A restart: no action, auto pull ----------
	a2 := bootPackagedApp(t, exe, profileA)
	restartStart := time.Now()
	pulled := a2.cloudState("A restart auto pull", 45*time.Second, func(ex map[string]any) bool {
		likes := extraStrings(ex, "likes")
		return stateTrue(ex, "paired") && !containsString(likes, matchName)
	})
	t.Logf("A restart pulled without any user action in %v: likes=%v auto_sync=%v choice=%v", time.Since(restartStart), extraStrings(pulled, "likes"), pulled["auto_sync"], pulled["auto_sync_choice"])
	a2.quit()

	// ---------- Profile C: no packs, import management, supplement, revoke ----------
	beforeC, err := srv.Devices()
	if err != nil {
		t.Fatal(err)
	}
	profileC := filepath.Join(work, "profile-C")
	c := bootPackagedApp(t, exe, profileC)
	c.call("cloud_pair", map[string]any{"args": map[string]any{"invite": mustInvite(t, srv)}})
	c.call("cloud_sync", nil)
	boundC := c.cloudState("C first bind", 20*time.Second, func(ex map[string]any) bool {
		return !stateTrue(ex, "pending_bind") && !stateTrue(ex, "busy") && ex["last_success"] != ""
	})
	if likes := extraStrings(boundC, "likes"); containsString(likes, matchName) {
		t.Fatalf("C pulled the removed favorite: %v", likes)
	}
	if lists := extraStrings(boundC, "playlists"); !containsString(lists, importName) {
		t.Fatalf("C did not pull the imported playlist: %v", lists)
	}
	if len(boundC["packs"].([]any)) != 0 {
		t.Fatal("C unexpectedly has a pack installed")
	}
	// Without any pack the import management still shows the entries, all
	// unmatched, and a rematch asks for sources instead of matching.
	c.call("playlist_import_manage", map[string]any{"args": map[string]any{"name": importName}})
	cState := c.playlistState("C import rows loaded", 15*time.Second, func(ex map[string]any) bool {
		return len(playlistExtraRows(ex)) == 5
	})
	cRows := playlistExtraRows(cState)
	for i, r := range cRows {
		if int(r["pos"].(float64)) != i+1 || r["title"] != wantTitles[i] || r["status"] != "unmatched" || r["chosen_key"] != "" {
			t.Fatalf("C row %d before any pack: %v", i+1, r)
		}
	}
	c.call("playlist_import_rematch", nil)
	c.playlistState("C rematch without sources reports it", 10*time.Second, func(ex map[string]any) bool {
		notice, _ := ex["notice"].(string)
		return strings.Contains(notice, "没有已启用的可搜索音源")
	})
	cRows = playlistExtraRows(c.call("playlist_import_state", nil).Extra)
	if r := rowAt(cRows, 1); r["status"] != "unmatched" || r["chosen_key"] != "" {
		t.Fatalf("C matched without any pack: %v", r)
	}
	t.Log("C without packs: import management shows 5 entries in order, all unmatched; rematch reports no enabled source")

	c.call("packages_list", nil)
	enableSampleSource(t, c)
	c.call("playlist_import_rematch", nil)
	cState = c.playlistState("C rematch finished", 25*time.Second, func(ex map[string]any) bool {
		if stateTrue(ex, "matching") {
			return false
		}
		r := rowAt(playlistExtraRows(ex), 1)
		return r != nil && r["status"] == "matched"
	})
	cRows = playlistExtraRows(cState)
	if r := rowAt(cRows, 1); r["chosen_source"] != packSource || r["chosen_key"] != "1003" {
		t.Fatalf("C row 1 after rematch: %v", r)
	}
	if r := rowAt(cRows, 2); r["chosen_key"] != "1002" {
		t.Fatalf("C row 2 after rematch: %v", r)
	}
	if r := rowAt(cRows, 3); r["chosen_key"] != "1003" {
		t.Fatalf("C duplicate row after rematch: %v", r)
	}
	if r := rowAt(cRows, 5); r["status"] != "unmatched" {
		t.Fatalf("C row 5 after rematch: %v", r)
	}
	t.Log("C after supplementing pack + bridge: rematch matched rows 1/2/3 to sample-lossless 1003/1002/1003, duplicate kept, row 5 unmatched")

	// Revoke C (the device paired after beforeC): the next sync reports the
	// revoked authorization, and the app stops automatic uploads for it.
	afterC, err := srv.Devices()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, h := range beforeC {
		known[h] = true
	}
	var cHash string
	for _, h := range afterC {
		if !known[h] {
			cHash = h
		}
	}
	if cHash == "" {
		t.Fatal("could not identify C's device hash")
	}
	if err := srv.Revoke(cHash); err != nil {
		t.Fatal(err)
	}
	syncResp := c.callRaw("cloud_sync", nil)
	if syncResp.Error == "" {
		c.cloudState("C revoked sync reports unauthorized", 10*time.Second, func(ex map[string]any) bool {
			msg, _ := ex["last_error"].(string)
			return strings.Contains(msg, "授权")
		})
	}
	revoked := c.cloudState("C revoked state", 10*time.Second, func(ex map[string]any) bool {
		msg, _ := ex["last_error"].(string)
		return strings.Contains(msg, "授权") && stateTrue(ex, "revoked")
	})
	if !stateTrue(revoked, "auto_sync") {
		t.Fatal("revocation must keep the listener's auto sync switch")
	}
	t.Logf("C revoked: last_error=%v revoked=%v auto_sync=%v", revoked["last_error"], revoked["revoked"], revoked["auto_sync"])
	c.quit()
}

func mustInvite(t *testing.T, srv *cloud.Server) string {
	t.Helper()
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	return inv
}
