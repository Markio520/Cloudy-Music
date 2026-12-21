package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type bridgeComponentHarness struct {
	t  *testing.T
	a  *app
	mu sync.Mutex
}

// newBridgeComponentHarness isolates settings and the data directory, and runs
// every posted UI update inline under mu so tests observe state safely.
func newBridgeComponentHarness(t *testing.T, dev cloud.Device) *bridgeComponentHarness {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.privateCloud.device = dev
	a.privateCloud.mode = 1
	a.privateCloud.dataDirOverride = t.TempDir()
	h := &bridgeComponentHarness{t: t, a: a}
	a.bridge.post = func(fn func()) {
		h.mu.Lock()
		fn()
		h.mu.Unlock()
	}
	t.Cleanup(func() { a.stopManagedBridge() })
	return h
}

func (h *bridgeComponentHarness) with(fn func(a *app)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(h.a)
}

func (h *bridgeComponentHarness) wait(what string, fn func(a *app) bool) {
	h.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		ok := fn(h.a)
		h.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	comp := &h.a.bridge.comp
	h.t.Fatalf("timed out waiting for %s (listing=%v downloading=%v message=%q items=%d)", what, comp.listing, comp.downloading, comp.message, len(comp.items))
}

func (h *bridgeComponentHarness) list() {
	h.t.Helper()
	h.with(func(a *app) { a.listBridgeComponents() })
	h.wait("component list", func(a *app) bool { return !a.bridge.comp.listing })
}

func (h *bridgeComponentHarness) item(version string) bridgeComponentItem {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, item := range h.a.bridge.comp.items {
		if item.preview.Version == version {
			return item
		}
	}
	h.t.Fatalf("manifest %s not listed", version)
	return bridgeComponentItem{}
}

func (h *bridgeComponentHarness) itemBySHA(sha string) bridgeComponentItem {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, item := range h.a.bridge.comp.items {
		if item.preview.SHA256 == sha {
			return item
		}
	}
	h.t.Fatalf("manifest %s not listed", sha)
	return bridgeComponentItem{}
}

func setTestBridgeKey(t *testing.T, pub ed25519.PublicKey) {
	t.Helper()
	old := bridgeTrustedKey
	bridgeTrustedKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { bridgeTrustedKey = old })
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func fakeComponentBinary(seed byte, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte(i*13)
	}
	return b
}

func signedComponentManifest(t *testing.T, key ed25519.PrivateKey, version, goos, goarch, minClient string, bin []byte, notes string) []byte {
	t.Helper()
	m := bridgecomponent.Manifest{
		Schema: 1, Component: bridgecomponent.Component, Version: version,
		OS: goos, Arch: goarch, Protocol: bridgecomponent.Protocol,
		Size: int64(len(bin)), SHA256: sha256Hex(bin), MinClient: minClient, Notes: notes,
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := bridgecomponent.Sign(b, key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func stageComponent(t *testing.T, srv *cloud.Server, raw, bin []byte) bridgecomponent.Preview {
	t.Helper()
	p, err := bridgecomponent.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srv.BridgeDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.BridgeDir(), p.SHA256+".exe"), bin, 0600); err != nil {
		t.Fatal(err)
	}
	name := p.Component + "-" + p.Version + "-" + p.OS + "-" + p.Arch + ".cloudybridge"
	if err := os.WriteFile(filepath.Join(srv.BridgeDir(), name), raw, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func componentPath(dir, version string) string {
	return filepath.Join(dir, "bridge", "components", bridgecomponent.Component+"-"+version+"-"+runtime.GOOS+"-"+runtime.GOARCH+".exe")
}

func TestBridgeComponentListAndTrust(t *testing.T) {
	srv, dev := round2Cloud(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	setTestBridgeKey(t, pub)
	h := newBridgeComponentHarness(t, dev)

	bin1 := fakeComponentBinary(1, bridgecomponent.MinBinary)
	raw1 := signedComponentManifest(t, priv, "1.2.0", runtime.GOOS, runtime.GOARCH, "1.0.0", bin1, "stable")
	stageComponent(t, srv, raw1, bin1)
	// Signed by a valid but untrusted key: the server relays it, the client rejects it.
	bin2 := fakeComponentBinary(2, bridgecomponent.MinBinary+64)
	rawOther := signedComponentManifest(t, other, "1.9.0", runtime.GOOS, runtime.GOARCH, "", bin2, "untrusted")
	stageComponent(t, srv, rawOther, bin2)
	// Trusted key, but for another platform.
	bin3 := fakeComponentBinary(3, bridgecomponent.MinBinary+128)
	stageComponent(t, srv, signedComponentManifest(t, priv, "1.3.0", "linux", "arm64", "", bin3, ""), bin3)
	// Trusted key, but needs a newer client.
	bin4 := fakeComponentBinary(4, bridgecomponent.MinBinary+256)
	stageComponent(t, srv, signedComponentManifest(t, priv, "1.4.0", runtime.GOOS, runtime.GOARCH, "9.0.0", bin4, ""), bin4)

	h.list()
	h.with(func(a *app) {
		comp := &a.bridge.comp
		if comp.message != "" || comp.lastListErr != "" {
			t.Fatalf("unexpected message=%q lastListErr=%q", comp.message, comp.lastListErr)
		}
		if comp.rejected != 1 {
			t.Fatalf("want 1 rejected manifest, got %d", comp.rejected)
		}
		if len(comp.items) != 3 {
			t.Fatalf("want 3 verified manifests, got %d", len(comp.items))
		}
		// Newest first.
		if comp.items[0].preview.Version != "1.4.0" || comp.items[1].preview.Version != "1.3.0" || comp.items[2].preview.Version != "1.2.0" {
			t.Fatalf("unexpected order: %s, %s, %s", comp.items[0].preview.Version, comp.items[1].preview.Version, comp.items[2].preview.Version)
		}
		if !strings.Contains(comp.items[0].reason, "升级播放器") {
			t.Fatalf("minClient reason missing: %q", comp.items[0].reason)
		}
		if !strings.Contains(comp.items[1].reason, "不兼容") {
			t.Fatalf("arch reason missing: %q", comp.items[1].reason)
		}
		if comp.items[2].reason != "" || comp.items[2].preview.Fingerprint != bridgecomponent.FingerprintOf(pub) {
			t.Fatalf("trusted manifest not installable: %+v", comp.items[2])
		}
		if comp.items[2].preview.Notes != "stable" {
			t.Fatalf("notes lost: %q", comp.items[2].preview.Notes)
		}
	})

	// Protocol incompatibility is refused as well (a valid signed manifest
	// always carries http-v1, so check the compatibility rule directly).
	if reason := bridgeComponentReason(bridgecomponent.Manifest{OS: runtime.GOOS, Arch: runtime.GOARCH, Protocol: "http-v2"}); !strings.Contains(reason, "协议") {
		t.Fatalf("protocol reason missing: %q", reason)
	}

	// Tampered manifest bytes and untrusted signatures are dropped and counted.
	tampered := append([]byte(nil), raw1...)
	tampered[len(tampered)-3] ^= 0x01
	items, rejected := verifyBridgeManifests([][]byte{raw1, tampered, rawOther}, pub)
	if len(items) != 1 || rejected != 2 || items[0].preview.Version != "1.2.0" {
		t.Fatalf("verifyBridgeManifests: items=%d rejected=%d", len(items), rejected)
	}

	// Installing an untrusted preview is refused even when requested directly.
	untrusted, err := bridgecomponent.Parse(rawOther)
	if err != nil {
		t.Fatal(err)
	}
	h.with(func(a *app) {
		a.requestBridgeComponentInstall(untrusted)
		if a.bridge.comp.confirm || !strings.Contains(a.bridge.comp.message, "可信发布者") {
			t.Fatalf("untrusted preview opened confirm=%v message=%q", a.bridge.comp.confirm, a.bridge.comp.message)
		}
	})
	// An incompatible manifest is refused at request time.
	h.with(func(a *app) {
		a.requestBridgeComponentInstall(h.a.bridge.comp.items[0].preview) // 1.4.0 needs a newer client
		if a.bridge.comp.confirm || !strings.Contains(a.bridge.comp.message, "升级播放器") {
			t.Fatalf("incompatible preview opened confirm=%v message=%q", a.bridge.comp.confirm, a.bridge.comp.message)
		}
	})
}

func TestBridgeComponentRefusesWithoutPinnedKey(t *testing.T) {
	_, dev := round2Cloud(t)
	old := bridgeTrustedKey
	bridgeTrustedKey = ""
	t.Cleanup(func() { bridgeTrustedKey = old })
	h := newBridgeComponentHarness(t, dev)
	h.with(func(a *app) { a.listBridgeComponents() })
	h.with(func(a *app) {
		comp := &a.bridge.comp
		if comp.listing || len(comp.items) != 0 || !strings.Contains(comp.message, "未内置组件发布者公钥") {
			t.Fatalf("empty pinned key not refused: listing=%v items=%d message=%q", comp.listing, len(comp.items), comp.message)
		}
	})
}

func TestBridgeComponentUntrustedSignerRefused(t *testing.T) {
	srv, dev := round2Cloud(t)
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	setTestBridgeKey(t, pub)
	h := newBridgeComponentHarness(t, dev)
	bin := fakeComponentBinary(31, bridgecomponent.MinBinary)
	raw := signedComponentManifest(t, other, "2.0.0", runtime.GOOS, runtime.GOARCH, "", bin, "")
	stageComponent(t, srv, raw, bin)

	h.list()
	h.with(func(a *app) {
		comp := &a.bridge.comp
		if len(comp.items) != 0 || comp.rejected != 1 {
			t.Fatalf("untrusted manifest kept: items=%d rejected=%d", len(comp.items), comp.rejected)
		}
	})
	p, err := bridgecomponent.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	h.with(func(a *app) { a.requestBridgeComponentInstall(p) })
	h.with(func(a *app) {
		comp := &a.bridge.comp
		if comp.confirm || !strings.Contains(comp.message, "可信发布者") {
			t.Fatalf("request accepted untrusted signer: confirm=%v message=%q", comp.confirm, comp.message)
		}
		// Even a forced confirm must refuse before any download starts.
		comp.target = p
		a.confirmBridgeComponentInstall()
		if comp.downloading || a.settings.BridgePath != "" || !strings.Contains(comp.message, "可信发布者") {
			t.Fatalf("confirm accepted untrusted signer: downloading=%v path=%q message=%q", comp.downloading, a.settings.BridgePath, comp.message)
		}
	})
}

func TestBridgeComponentInstallUpdateRollback(t *testing.T) {
	srv, dev := round2Cloud(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	setTestBridgeKey(t, pub)
	h := newBridgeComponentHarness(t, dev)
	a := h.a

	bin1 := fakeComponentBinary(11, bridgecomponent.MinBinary)
	stageComponent(t, srv, signedComponentManifest(t, priv, "1.0.0", runtime.GOOS, runtime.GOARCH, "1.0.0", bin1, "first"), bin1)
	h.list()
	h.with(func(a *app) { a.requestBridgeComponentInstall(h.a.bridge.comp.items[0].preview) })
	if !a.bridge.comp.confirm {
		t.Fatalf("install confirm did not open: %q", a.bridge.comp.message)
	}
	h.with(func(a *app) { a.confirmBridgeComponentInstall() })
	h.wait("install 1.0.0", func(a *app) bool {
		return !a.bridge.comp.downloading && a.settings.BridgeComponentVersion == "1.0.0"
	})

	path1, sum1 := componentPath(a.privateCloud.dataDirOverride, "1.0.0"), sha256Hex(bin1)
	h.with(func(a *app) {
		if a.bridge.comp.message != "" {
			t.Fatalf("install message: %q", a.bridge.comp.message)
		}
		if a.settings.BridgePath != path1 || a.settings.BridgeSHA256 != sum1 || a.settings.BridgeComponentVersion != "1.0.0" {
			t.Fatalf("settings after install: path=%q sha=%q ver=%q", a.settings.BridgePath, a.settings.BridgeSHA256, a.settings.BridgeComponentVersion)
		}
		if a.settings.BridgePrevPath != "" || a.settings.BridgePrevSHA256 != "" {
			t.Fatalf("unexpected previous after first install: %+v", a.settings)
		}
		if a.bridge.starting || a.bridge.status == bridgeRunningManaged || a.hasManagedBridge() {
			t.Fatalf("install started the component: starting=%v status=%v", a.bridge.starting, a.bridge.status)
		}
		if a.settings.BridgeAutoStart {
			t.Fatal("install enabled auto start")
		}
	})
	got, err := os.ReadFile(path1)
	if err != nil || string(got) != string(bin1) {
		t.Fatalf("installed file differs: %v", err)
	}
	if loaded := loadSettingsFrom(a.settings.path); loaded.BridgeComponentVersion != "1.0.0" || loaded.BridgePath != path1 || loaded.BridgeSHA256 != sum1 {
		t.Fatalf("settings not saved: %+v", loaded)
	}
	if kind, err := a.bridgeInstallKind(h.item("1.0.0").preview); err != nil || kind != "重新安装" {
		t.Fatalf("same version should be 重新安装: %q %v", kind, err)
	}

	// Update to 1.1.0 keeps 1.0.0 as previous.
	bin2 := fakeComponentBinary(12, bridgecomponent.MinBinary+100)
	stageComponent(t, srv, signedComponentManifest(t, priv, "1.1.0", runtime.GOOS, runtime.GOARCH, "1.0.0", bin2, "second"), bin2)
	h.list()
	item2 := h.item("1.1.0")
	if kind, err := a.bridgeInstallKind(item2.preview); err != nil || kind != "更新" {
		t.Fatalf("newer version should be 更新: %q %v", kind, err)
	}
	h.with(func(a *app) { a.requestBridgeComponentInstall(item2.preview) })
	h.with(func(a *app) { a.confirmBridgeComponentInstall() })
	h.wait("update 1.1.0", func(a *app) bool {
		return !a.bridge.comp.downloading && a.settings.BridgeComponentVersion == "1.1.0"
	})
	path2, sum2 := componentPath(a.privateCloud.dataDirOverride, "1.1.0"), sha256Hex(bin2)
	h.with(func(a *app) {
		if a.bridge.comp.message != "" {
			t.Fatalf("update message: %q", a.bridge.comp.message)
		}
		if a.settings.BridgePath != path2 || a.settings.BridgeSHA256 != sum2 || a.settings.BridgeComponentVersion != "1.1.0" {
			t.Fatalf("settings after update: path=%q sha=%q ver=%q", a.settings.BridgePath, a.settings.BridgeSHA256, a.settings.BridgeComponentVersion)
		}
		if a.settings.BridgePrevPath != path1 || a.settings.BridgePrevVersion != "1.0.0" || a.settings.BridgePrevSHA256 != sum1 {
			t.Fatalf("previous not kept: path=%q ver=%q sha=%q", a.settings.BridgePrevPath, a.settings.BridgePrevVersion, a.settings.BridgePrevSHA256)
		}
	})
	if _, err := os.Stat(path1); err != nil {
		t.Fatalf("previous file removed: %v", err)
	}

	// Downgrade is refused.
	old := h.item("1.0.0")
	h.with(func(a *app) {
		a.requestBridgeComponentInstall(old.preview)
		if a.bridge.comp.confirm || !strings.Contains(a.bridge.comp.message, "降级") {
			t.Fatalf("downgrade not refused: confirm=%v message=%q", a.bridge.comp.confirm, a.bridge.comp.message)
		}
	})
	// Same version with another digest is refused.
	bin3 := fakeComponentBinary(13, bridgecomponent.MinBinary+200)
	raw3 := signedComponentManifest(t, priv, "1.1.0", runtime.GOOS, runtime.GOARCH, "1.0.0", bin3, "rebuilt")
	stageComponent(t, srv, raw3, bin3)
	h.list()
	sameDiff := h.itemBySHA(sha256Hex(bin3))
	h.with(func(a *app) {
		a.requestBridgeComponentInstall(sameDiff.preview)
		if a.bridge.comp.confirm || !strings.Contains(a.bridge.comp.message, "摘要不同") {
			t.Fatalf("same version other digest not refused: confirm=%v message=%q", a.bridge.comp.confirm, a.bridge.comp.message)
		}
	})
	// The installed version with the installed digest may be reinstalled.
	if kind, err := a.bridgeInstallKind(item2.preview); err != nil || kind != "重新安装" {
		t.Fatalf("installed digest should be 重新安装: %q %v", kind, err)
	}

	// Rollback swaps current and previous.
	h.with(func(a *app) { a.rollbackBridgeComponent() })
	h.with(func(a *app) {
		if a.bridge.comp.message != "" {
			t.Fatalf("rollback message: %q", a.bridge.comp.message)
		}
		if a.settings.BridgePath != path1 || a.settings.BridgeSHA256 != sum1 || a.settings.BridgeComponentVersion != "1.0.0" {
			t.Fatalf("settings after rollback: path=%q sha=%q ver=%q", a.settings.BridgePath, a.settings.BridgeSHA256, a.settings.BridgeComponentVersion)
		}
		if a.settings.BridgePrevPath != path2 || a.settings.BridgePrevVersion != "1.1.0" || a.settings.BridgePrevSHA256 != sum2 {
			t.Fatalf("previous after rollback: path=%q ver=%q sha=%q", a.settings.BridgePrevPath, a.settings.BridgePrevVersion, a.settings.BridgePrevSHA256)
		}
	})

	// A tampered previous file is never restored.
	if err := os.WriteFile(path2, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	h.with(func(a *app) { a.rollbackBridgeComponent() })
	h.with(func(a *app) {
		if !strings.Contains(a.bridge.comp.message, "拒绝回滚") || a.settings.BridgeComponentVersion != "1.0.0" {
			t.Fatalf("tampered previous restored: message=%q ver=%q", a.bridge.comp.message, a.settings.BridgeComponentVersion)
		}
	})
}

func TestBridgeComponentInstallFailureKeepsInstalled(t *testing.T) {
	srv, dev := round2Cloud(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	setTestBridgeKey(t, pub)
	h := newBridgeComponentHarness(t, dev)
	a := h.a

	bin1 := fakeComponentBinary(21, bridgecomponent.MinBinary)
	stageComponent(t, srv, signedComponentManifest(t, priv, "1.0.0", runtime.GOOS, runtime.GOARCH, "", bin1, ""), bin1)
	h.list()
	item1 := h.item("1.0.0")
	h.with(func(a *app) { a.requestBridgeComponentInstall(item1.preview); a.confirmBridgeComponentInstall() })
	h.wait("install 1.0.0", func(a *app) bool { return !a.bridge.comp.downloading && a.settings.BridgeComponentVersion == "1.0.0" })
	goodPath := componentPath(a.privateCloud.dataDirOverride, "1.0.0")
	goodSHA := sha256Hex(bin1)

	bin2 := fakeComponentBinary(22, bridgecomponent.MinBinary+32)
	raw2 := signedComponentManifest(t, priv, "1.1.0", runtime.GOOS, runtime.GOARCH, "", bin2, "")
	p2, err := bridgecomponent.Parse(raw2)
	if err != nil {
		t.Fatal(err)
	}
	wrongHash := append([]byte(nil), bin2...)
	wrongHash[len(wrongHash)-1] ^= 0xff

	// Fake server serves bytes that do not match the manifest digest.
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/bridge", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ SHA256 string }
		_ = json.NewDecoder(r.Body).Decode(&q)
		switch q.SHA256 {
		case "":
			_ = json.NewEncoder(w).Encode(struct{ Items []string }{[]string{base64.StdEncoding.EncodeToString(raw2)}})
		case p2.SHA256:
			_ = json.NewEncoder(w).Encode(wrongHash)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()
	base := dev
	base.Base = fake.URL
	h.with(func(a *app) { a.privateCloud.device = base })
	h.list()
	badItem := h.item("1.1.0")
	h.with(func(a *app) { a.requestBridgeComponentInstall(badItem.preview); a.confirmBridgeComponentInstall() })
	h.wait("hash mismatch failure", func(a *app) bool { return !a.bridge.comp.downloading })
	h.with(func(a *app) {
		if !strings.Contains(a.bridge.comp.message, "摘要") {
			t.Fatalf("hash mismatch message: %q", a.bridge.comp.message)
		}
	})
	h.assertInstalledIntact(goodPath, goodSHA, bin1)

	// Fake server serves a truncated file (size mismatch).
	short := bin2[:len(bin2)-10]
	mux2 := http.NewServeMux()
	mux2.HandleFunc("/v1/bridge", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ SHA256 string }
		_ = json.NewDecoder(r.Body).Decode(&q)
		if q.SHA256 == "" {
			_ = json.NewEncoder(w).Encode(struct{ Items []string }{[]string{base64.StdEncoding.EncodeToString(raw2)}})
			return
		}
		_ = json.NewEncoder(w).Encode(short)
	})
	fake2 := httptest.NewServer(mux2)
	defer fake2.Close()
	base2 := dev
	base2.Base = fake2.URL
	h.with(func(a *app) { a.privateCloud.device = base2 })
	h.list()
	badItem2 := h.item("1.1.0")
	h.with(func(a *app) { a.requestBridgeComponentInstall(badItem2.preview); a.confirmBridgeComponentInstall() })
	h.wait("size mismatch failure", func(a *app) bool { return !a.bridge.comp.downloading })
	h.with(func(a *app) {
		if !strings.Contains(a.bridge.comp.message, "大小") {
			t.Fatalf("size mismatch message: %q", a.bridge.comp.message)
		}
	})
	h.assertInstalledIntact(goodPath, goodSHA, bin1)

	// Network error: the server is gone.
	closed := httptest.NewServer(mux2)
	closedURL := closed.URL
	closed.Close()
	base3 := dev
	base3.Base = closedURL
	h.with(func(a *app) { a.privateCloud.device = base3 })
	h.with(func(a *app) { a.requestBridgeComponentInstall(p2); a.confirmBridgeComponentInstall() })
	h.wait("network failure", func(a *app) bool { return !a.bridge.comp.downloading })
	h.with(func(a *app) {
		if !strings.Contains(a.bridge.comp.message, "组件安装失败") {
			t.Fatalf("network failure message: %q", a.bridge.comp.message)
		}
	})
	h.assertInstalledIntact(goodPath, goodSHA, bin1)

	// Timeout: the server answers slower than the download deadline.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(bin2)
	}))
	defer slow.Close()
	oldTimeout := bridgeDownloadTimeout
	bridgeDownloadTimeout = 40 * time.Millisecond
	t.Cleanup(func() { bridgeDownloadTimeout = oldTimeout })
	base4 := dev
	base4.Base = slow.URL
	h.with(func(a *app) { a.privateCloud.device = base4 })
	h.with(func(a *app) { a.requestBridgeComponentInstall(p2); a.confirmBridgeComponentInstall() })
	h.wait("timeout failure", func(a *app) bool { return !a.bridge.comp.downloading })
	h.with(func(a *app) {
		if !strings.Contains(a.bridge.comp.message, "超时") {
			t.Fatalf("timeout message: %q", a.bridge.comp.message)
		}
	})
	h.assertInstalledIntact(goodPath, goodSHA, bin1)

	// No staged temp file is left behind.
	entries, err := os.ReadDir(filepath.Dir(goodPath))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(goodPath) {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("unexpected files in components dir: %v", names)
	}
}

func (h *bridgeComponentHarness) assertInstalledIntact(path, sha string, bin []byte) {
	h.t.Helper()
	h.with(func(a *app) {
		if a.settings.BridgePath != path || a.settings.BridgeSHA256 != sha || a.settings.BridgeComponentVersion != "1.0.0" {
			h.t.Fatalf("settings changed by failed install: path=%q sha=%q ver=%q", a.settings.BridgePath, a.settings.BridgeSHA256, a.settings.BridgeComponentVersion)
		}
		if a.settings.BridgePrevPath != "" || a.settings.BridgePrevSHA256 != "" || a.settings.BridgePrevVersion != "" {
			h.t.Fatalf("previous changed by failed install: %+v", a.settings)
		}
	})
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(bin) {
		h.t.Fatalf("installed file changed by failed install: %v", err)
	}
	if _, err := os.Stat(componentPath(aDataDir(h.a), "1.1.0")); !os.IsNotExist(err) {
		h.t.Fatalf("failed install left a 1.1.0 file: %v", err)
	}
}

func aDataDir(a *app) string { return a.privateCloud.dataDirOverride }

func TestBridgeComponentOldServerUnsupported(t *testing.T) {
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/packages" {
			_ = json.NewEncoder(w).Encode([]string{"legacy"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer old.Close()
	dev := cloud.Device{Base: old.URL, Token: cloud.ID(), Library: cloud.ID()}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	setTestBridgeKey(t, pub)
	h := newBridgeComponentHarness(t, dev)
	h.list()
	h.with(func(a *app) {
		comp := &a.bridge.comp
		if comp.message != "服务器版本过旧，不支持可信组件分发" || comp.lastListErr != comp.message {
			t.Fatalf("unsupported message: message=%q lastListErr=%q", comp.message, comp.lastListErr)
		}
		if len(comp.items) != 0 || comp.rejected != 0 {
			t.Fatalf("old server produced items=%d rejected=%d", len(comp.items), comp.rejected)
		}
	})
	// The source pack list falls back to the legacy ID list.
	n := &privateCloudState{device: dev}
	if err := h.a.listCloudPackages(context.Background(), n); err != nil {
		t.Fatalf("legacy fallback failed: %v", err)
	}
	if !n.packagesLegacy || len(n.packageInfos) != 0 || len(n.packages) != 1 || n.packages[0] != "legacy" {
		t.Fatalf("legacy fallback state: legacy=%v infos=%d packages=%v", n.packagesLegacy, len(n.packageInfos), n.packages)
	}
}

func TestBridgeComponentStopLeavesForeignProcessAlive(t *testing.T) {
	a := newTestApp()
	foreign := exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 > nul")
	if err := foreign.Start(); err != nil {
		t.Skipf("cannot start helper process: %v", err)
	}
	foreignDone := make(chan struct{})
	go func() {
		_ = foreign.Wait()
		close(foreignDone)
	}()
	t.Cleanup(func() {
		_ = foreign.Process.Kill()
		select {
		case <-foreignDone:
		case <-time.After(2 * time.Second):
		}
	})
	time.Sleep(150 * time.Millisecond)
	a.bridge.status, a.bridge.detail = bridgeRunningExternal, "运行中（外部实例）"
	a.stopManagedBridge()
	if a.bridge.status != bridgeRunningExternal || a.bridge.detail != "运行中（外部实例）" {
		t.Fatalf("external status clobbered: status=%v detail=%q", a.bridge.status, a.bridge.detail)
	}
	select {
	case <-foreignDone:
		t.Fatal("stopManagedBridge terminated a process this app did not spawn")
	case <-time.After(300 * time.Millisecond):
	}

	// A managed process this app did spawn is still stopped and cleared.
	managed := exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 > nul")
	if err := managed.Start(); err != nil {
		t.Fatal(err)
	}
	managedDone := make(chan struct{})
	go func() {
		_ = managed.Wait()
		close(managedDone)
	}()
	p := a.bridge.ensureProc()
	p.mu.Lock()
	p.cmd, p.pid, p.done = managed, managed.Process.Pid, managedDone
	p.run++
	p.mu.Unlock()
	a.bridge.status, a.bridge.detail = bridgeRunningManaged, "运行中（本程序按需启动）"
	a.stopManagedBridge()
	if a.bridge.status != bridgeStopped {
		t.Fatalf("managed stop status=%v", a.bridge.status)
	}
	select {
	case <-managedDone:
	case <-time.After(3 * time.Second):
		t.Fatal("managed process was not stopped")
	}
	if a.hasManagedBridge() {
		t.Fatal("managed handle not cleared")
	}
}

func TestBridgeComponentRecoveryAfterUnexpectedExit(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	// Do not discover an unrelated live bridge on the default port.
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	a.sources.config.Sources = []customsource.SourceConfig{{Endpoint: closed.URL + "/resolve", Enabled: true}}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bridge.exe")
	if err := os.WriteFile(bin, []byte("not a real executable"), 0600); err != nil {
		t.Fatal(err)
	}
	sum, err := verifyBridgeBinary(bin)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.BridgePath = bin
	a.settings.BridgeSHA256 = sum
	a.settings.BridgeAutoStart = true
	oldDelay := bridgeRecoveryDelay
	bridgeRecoveryDelay = 10 * time.Millisecond
	t.Cleanup(func() {
		bridgeRecoveryDelay = oldDelay
		a.stopManagedBridge()
	})
	var mu sync.Mutex
	a.bridge.post = func(fn func()) {
		mu.Lock()
		fn()
		mu.Unlock()
	}

	a.bridge.status = bridgeRunningManaged
	p := a.bridge.ensureProc()
	cmd := exec.Command("cmd", "/c", "exit 0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	<-done
	p.mu.Lock()
	p.cmd, p.pid, p.done = cmd, cmd.Process.Pid, done
	p.run++
	run, pid := p.run, p.pid
	p.mu.Unlock()
	// The managed process exits unexpectedly: recovery retries at most twice,
	// then reports stopped with a clear detail.
	a.watchManagedBridge(a.bridge.gen, p, run, pid, done)
	deadline := time.Now().Add(8 * time.Second)
	for {
		mu.Lock()
		status, detail, recovering := a.bridge.status, a.bridge.detail, a.bridge.recovering
		mu.Unlock()
		if status == bridgeStopped && strings.Contains(detail, "自动恢复已停止") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("recovery did not settle: status=%v detail=%q recovering=%v", status, detail, recovering)
		}
		time.Sleep(15 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if a.bridge.recovering || a.bridge.recoveries != 0 || a.bridge.starting {
		t.Fatalf("recovery state not reset: recovering=%v recoveries=%d starting=%v", a.bridge.recovering, a.bridge.recoveries, a.bridge.starting)
	}
	if a.hasManagedBridge() {
		t.Fatal("failed recovery left a managed handle")
	}
}

func TestSourcePackPackageInfosFromServer(t *testing.T) {
	srv, dev := round2Cloud(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sourcepack.Sign([]byte(`{"format":1,"id":"library","version":"1.2.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Library","endpoint":"https://library.example/resolve"}}`), key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.PackageDir(), "library.cloudysource"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	n := &privateCloudState{device: dev}
	if err := a.listCloudPackages(context.Background(), n); err != nil {
		t.Fatalf("listCloudPackages: %v", err)
	}
	if n.packagesLegacy || len(n.packageInfos) != 1 {
		t.Fatalf("metadata list: legacy=%v infos=%d packages=%v", n.packagesLegacy, len(n.packageInfos), n.packages)
	}
	info := n.packageInfos[0]
	if info.ID != "library" || info.Version != "1.2.0" || info.Format != 1 || len(info.Sources) != 1 {
		t.Fatalf("unexpected package info: %+v", info)
	}
	src := info.Sources[0]
	if src.Origin != "https://library.example" || len(src.Permissions) == 0 || len(src.Codecs) == 0 {
		t.Fatalf("source metadata missing: %+v", src)
	}
	desc := packageInfoDesc(info)
	for _, want := range []string{"https://library.example", "同源网络", "搜索", "FLAC", "指纹 " + shortHash(info.Fingerprint)} {
		if !strings.Contains(desc, want) {
			t.Fatalf("package description %q lacks %q", desc, want)
		}
	}
}

func TestBridgeComponentAndPackageRowsRender(t *testing.T) {
	was := independent
	independent = true
	t.Cleanup(func() { independent = was })
	a := customSourceApp(t, "")
	a.restored = true
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(filepath.Dir(a.sources.path), "settings.json")
	a.settingsView.open = true
	a.settingsView.tab = settingsAccount
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	setTestBridgeKey(t, pub)
	bin := fakeComponentBinary(41, bridgecomponent.MinBinary)
	raw := signedComponentManifest(t, priv, "1.3.0", runtime.GOOS, runtime.GOARCH, "1.0.0", bin, "组件说明")
	p, err := bridgecomponent.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a.privateCloud.mode = 1
	a.privateCloud.device = cloud.Device{Base: "http://127.0.0.1:1", Token: cloud.ID(), Library: cloud.ID()}
	a.privateCloud.dataDirOverride = dir
	a.bridge.comp.items = []bridgeComponentItem{{preview: p}}
	a.settings.BridgePath = componentPath(dir, "1.2.0")
	a.settings.BridgeSHA256 = strings.Repeat("a", 64)
	a.settings.BridgeComponentVersion = "1.2.0"
	a.settings.BridgePrevPath = componentPath(dir, "1.1.0")
	a.settings.BridgePrevVersion = "1.1.0"
	a.settings.BridgePrevSHA256 = strings.Repeat("b", 64)
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		c.Root().Background(a.pal.bg)
		a.settingsPanel(c)
		a.bridgeInstallDialog(c)
	}, 1100, 1400)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("本机辅助程序"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("安装与更新"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{
		"获取组件列表", "回滚桥接组件", "已安装组件",
		bridgecomponent.FingerprintOf(pub)[:32] + "\n" + bridgecomponent.FingerprintOf(pub)[32:],
		"cloudy-sources-bridge 1.3.0 · " + runtime.GOOS + "/" + runtime.GOARCH + " · http-v1",
		"更新…",
	} {
		if !tt.HasText(want) {
			t.Fatalf("settings missing %q", want)
		}
	}
	if err := tt.Click("更新…"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.bridge.comp.confirm {
		t.Fatalf("install dialog did not open: %q", a.bridge.comp.message)
	}
	for _, want := range []string{
		"确认下载并安装",
		"完整 SHA-256：",
		p.SHA256[:32] + "\n" + p.SHA256[32:],
		"签名者指纹：",
		p.Fingerprint[:32] + "\n" + p.Fingerprint[32:],
	} {
		if !tt.HasText(want) {
			t.Fatalf("install dialog missing %q", want)
		}
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.bridge.comp.confirm {
		t.Fatal("cancel did not close the install dialog")
	}

	// Package metadata rows on the 私人云与同步 page.
	a.settingsView.tab = settingsHome
	a.privateCloud.packageInfos = []cloud.PackageInfo{{
		ID: "library", Version: "1.2.0", Fingerprint: strings.Repeat("c", 64),
		Sources: []cloud.PackageSourceInfo{{Origin: "https://library.example", Permissions: []string{"network"}, Codecs: []string{"FLAC"}}},
	}}
	tt2 := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		c.Root().Background(a.pal.bg)
		a.settingsPanel(c)
	}, 1100, 1600)
	tt2.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt2)
	if tt2.HasText("library · v1.2.0") {
		t.Fatal("package list should start collapsed")
	}
	if err := tt2.Click("共享音源"); err != nil {
		t.Fatal(err)
	}
	settle(tt2)
	for _, want := range []string{"library · v1.2.0", "查看并安装…"} {
		if !tt2.HasText(want) {
			t.Fatalf("package metadata row missing %q", want)
		}
	}
}
