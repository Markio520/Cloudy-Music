package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// testBridgePreview signs a manifest with the given throwaway key and
// verifies it with that key, exactly like a build pinned to that publisher.
func testBridgePreview(t *testing.T, priv ed25519.PrivateKey, version string) bridgecomponent.Preview {
	t.Helper()
	pub := priv.Public().(ed25519.PublicKey)
	bin := make([]byte, bridgecomponent.MinBinary)
	for i := range bin {
		bin[i] = byte(i*7 + 1)
	}
	sum := sha256.Sum256(bin)
	body, _ := json.Marshal(bridgecomponent.Manifest{
		Schema: 1, Component: bridgecomponent.Component, Version: version, OS: "windows", Arch: "amd64",
		Protocol: bridgecomponent.Protocol, Size: int64(len(bin)), SHA256: hex.EncodeToString(sum[:]),
		MinClient: "1.0.0", Notes: "示例组件（测试签名）",
	})
	raw, err := bridgecomponent.Sign(body, priv)
	if err != nil {
		t.Fatal(err)
	}
	p, err := bridgecomponent.VerifyTrusted(raw, pub)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestPrivateCloudCWalkthrough renders the 专项 C settings surfaces with the
// real view and real row builders: the pairing scope note, the default-on
// auto sync row, the optional sync ranges, the private-cloud package metadata
// list, the trusted bridge component group and its confirm dialog, plus Now
// Playing and glass-off frames in light and dark, wide and narrow windows.
// Set NM_FRAMES to a directory to save the PNGs and a record file.
func TestPrivateCloudCWalkthrough(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := &strings.Builder{}
	note := func(format string, args ...any) { fmt.Fprintf(rec, format+"\n", args...) }
	shot := func(tt *ui.Tester, name string) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		note("shot %s", name)
	}
	defer func() { _ = os.WriteFile(filepath.Join(dir, "c-walkthrough-record.txt"), []byte(rec.String()), 0o644) }()

	path := filepath.Join(t.TempDir(), "library.sqlite")
	a, next := openTestLibrary(t, path)
	next()
	a.pl.SetVolume(0)
	a.settings = defaultSettings()
	a.settings.Volume = 0
	a.restored = true

	// A trusted preview (and a newer one for the update row) from one key.
	_, bridgeKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p130 := testBridgePreview(t, bridgeKey, "1.3.0")
	p140 := testBridgePreview(t, bridgeKey, "1.4.0")
	pub := p130.PublicKey
	oldKey := bridgeTrustedKey
	bridgeTrustedKey = base64.StdEncoding.EncodeToString(pub)
	defer func() { bridgeTrustedKey = oldKey }()

	device := cloud.Device{Token: cloud.ID(), Library: cloud.ID()}
	info := cloud.PackageInfo{
		ID: "cloudy-sample-studio", Format: 2, Version: "1.1.0", MinClient: "1.0.0", Size: 1843,
		SHA256: strings.Repeat("ab", 32), Fingerprint: strings.Repeat("cd", 32),
		Sources: []cloud.PackageSourceInfo{
			{ID: "sample-lossless", Name: "自制示例曲库（无损）", Origin: "http://127.0.0.1:18100", Permissions: []string{"network", "search", "resolve", "check", "lyrics", "cover", "download"}, Codecs: []string{"FLAC", "WAV"}},
			{ID: "sample-compressed", Name: "自制示例曲库（有损）", Origin: "http://127.0.0.1:18100", Permissions: []string{"network", "search", "resolve", "check", "lyrics", "cover"}, Codecs: []string{"MP3", "AAC"}},
		},
	}
	a.library.likes = model.Playlist{ID: likedCollection, Name: "我喜欢的音乐", Tracks: []model.Track{{ID: 1, Name: "Cloudy Resonance", SourceID: "pack-cloudy-sample-studio.sample-lossless", SourceKey: "1001"}}}
	a.library.lists = []model.Playlist{{ID: 11, Name: "acceptance-import", TrackCount: 2}}

	newTester := func(w, h int, dark bool) *ui.Tester {
		tt := ui.NewTester(a.view, w, h)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		return tt
	}

	// Exercise the package request and UI completion before toggling sync.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/package-info" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]cloud.PackageInfo{info})
	}))
	defer srv.Close()
	device.Base = srv.URL
	replies := make(chan func(), 8)
	a.privateCloud.postOverride = func(f func()) { replies <- f }
	defer a.privateCloud.stopAutoTimers()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")

	// --- 1. Before pairing: scope note and pairing entry ---
	a.settingsView.open = true
	a.settingsView.tab = settingsHome
	a.privateCloud.mode = 1
	tt := newTester(1180, 800, false)
	if !tt.HasText("连接已有私人云") || !tt.HasText("连接并预览") || !tt.HasText("确认前不会上传本机内容") {
		t.Fatal("pairing scope note missing before pairing")
	}
	shot(tt, "c-01-pair-scope-light-1180.png")
	note("pair scope: %v", tt.HasText("确认前不会上传本机内容"))

	// --- 2. Bound device: default-on auto sync, optional ranges, package metadata ---
	a.privateCloud.device = device
	a.privateCloud.pendingBind = false
	a.privateCloud.lastSuccess = time.Now()
	a.privateCloud.summary = "1 首收藏 · 1 张歌单"
	a.settings.CloudAutoSync = true
	a.settings.CloudAutoSyncChoice = "on"
	a.settings.CloudBoundLibraries = []string{device.Library}
	a.settings.BridgePath = `C:\Users\demo\AppData\Roaming\Cloudy Music\bridge\components\cloudy-sources-bridge-1.3.0-windows-amd64.exe`
	a.settings.BridgeSHA256 = p130.SHA256
	a.settings.BridgeComponentVersion = "1.3.0"
	a.bridge.comp.items = []bridgeComponentItem{{preview: p130}, {preview: p140}}
	a.bridge.comp.rejected = 1

	tt = newTester(1180, 2400, false)
	if err := tt.Click("共享音源"); err != nil {
		t.Fatal(err)
	}
	for a.privateCloud.busy {
		select {
		case done := <-replies:
			done()
		case <-time.After(5 * time.Second):
			t.Fatal("package list request did not complete")
		}
	}
	settle(tt)
	if !tt.HasText("cloudy-sample-studio · v1.1.0") || !tt.HasText("查看并安装…") {
		t.Fatal("package metadata row missing")
	}
	shot(tt, "c-02-bound-settings-light-1180-tall.png")
	a.privateCloud.packsOpen = false

	tt = newTester(1180, 800, false)
	shot(tt, "c-03-bound-settings-light-1180.png")
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	shot(tt, "c-04-bound-settings-dark-1180.png")
	ttNarrow := newTester(880, 800, false)
	shot(ttNarrow, "c-05-bound-settings-light-880.png")

	// Scroll the narrow window down to the package and sync range rows.
	ttNarrow.Wheel(600, 500, 0, 1400)
	ttNarrow.Advance(300 * time.Millisecond)
	ttNarrow.Frame()
	shot(ttNarrow, "c-06-bound-settings-scrolled-880.png")

	// Operation: the real auto sync switch records a manual off and back on.
	a.settingsView.tab = settingsMyAccount
	a.privateCloud.accountInfo = &cloud.AccountInfo{UserID: "fixture", Nickname: "测试用户"}
	ttOp := newTester(1180, 1100, false)
	// The switch is in the last group of My Account.
	ttOp.Wheel(600, 500, 0, 1400)
	settle(ttOp)
	shot(ttOp, "c-06-account-sync-light-1180.png")
	clickAutoSync := func() {
		t.Helper()
		if err := ttOp.Click("自动同步开关"); err != nil {
			t.Fatal(err)
		}
		ttOp.Advance(300 * time.Millisecond)
		ttOp.Frame()
	}
	clickAutoSync()
	if a.settings.CloudAutoSync || a.settings.autoSyncChoice() != "off" {
		t.Fatalf("clicking the switch did not record a manual off: auto=%v choice=%q", a.settings.CloudAutoSync, a.settings.autoSyncChoice())
	}
	shot(ttOp, "c-06a-auto-sync-off-light-1180.png")
	clickAutoSync()
	if !a.settings.CloudAutoSync || a.settings.autoSyncChoice() != "on" {
		t.Fatalf("clicking again did not turn auto sync back on: auto=%v choice=%q", a.settings.CloudAutoSync, a.settings.autoSyncChoice())
	}
	note("auto sync switch clicked off then on: choice recorded each time")

	// --- 3. Source management: trusted bridge component group ---
	a.settingsView.tab = settingsAccount
	tt = newTester(1180, 2400, false)
	if err := tt.Click("本机辅助程序"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("安装与更新"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("获取组件列表") || !tt.HasText("cloudy-sources-bridge 1.3.0") {
		t.Fatal("trusted bridge component group missing")
	}
	if !tt.HasText("已拒绝 1 个未受信或损坏的清单") {
		t.Fatal("rejected manifest count missing")
	}
	if !tt.HasText("cloudy-sources-bridge 1.4.0") {
		t.Fatal("update candidate row missing")
	}
	shot(tt, "c-06b-bridge-component-group-light-1180-tall.png")
	// Operation: clicking 更新… opens the confirmation dialog; 取消 closes it
	// without downloading anything.
	if err := tt.Click("更新…"); err != nil {
		t.Fatalf("click 更新…: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.bridge.comp.confirm || !tt.HasText("确认下载并安装") {
		t.Fatal("clicking 更新… did not open the bridge install confirm dialog")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click 取消: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.bridge.comp.confirm {
		t.Fatal("clicking 取消 did not close the bridge install confirm dialog")
	}
	note("bridge confirm dialog opened by 更新… and cancelled by 取消")
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	shot(tt, "c-06c-bridge-component-group-dark-1180-tall.png")
	a.settingsView.tab = settingsHome

	// --- 4. Bridge component install confirmation dialog ---
	a.settingsView.tab = settingsAccount
	a.bridge.comp.target = p140
	a.bridge.comp.confirm = true
	tt = newTester(1180, 800, false)
	if !tt.HasText("确认下载并安装") || !tt.HasText("完整 SHA-256：") {
		t.Fatal("bridge install confirm dialog missing")
	}
	shot(tt, "c-07-bridge-confirm-light-1180.png")
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	shot(tt, "c-08-bridge-confirm-dark-1180.png")
	a.bridge.comp.confirm = false

	// --- 4. Now Playing with a matched track (light, dark, narrow) ---
	a.settingsView.open = false
	a.settings.GlobalGlass = true
	a.pl.Cue([]model.Track{{
		ID: 42, Name: "Cloudy Resonance", SourceID: "pack-cloudy-sample-studio.sample-lossless", SourceKey: "1001",
		Duration: 4000, Album: model.Album{Name: "Round 4B Fixtures"},
	}})
	a.nowPlaying = true
	tt = newTester(1180, 800, false)
	shot(tt, "c-09-now-playing-light-1180.png")
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	shot(tt, "c-10-now-playing-dark-1180.png")
	ttNarrow = newTester(880, 800, false)
	shot(ttNarrow, "c-11-now-playing-light-880.png")

	// --- 5. Glass off ---
	a.nowPlaying = false
	a.settings.GlobalGlass = false
	tt = newTester(1180, 800, false)
	shot(tt, "c-12-glass-off-light-1180.png")
	note("now playing: %v", true)
}
