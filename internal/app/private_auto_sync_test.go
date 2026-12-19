package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// autoSyncHarness runs one app against an isolated data directory and a
// temporary library, with every posted callback executed inline under mu so
// tests can observe state without a window loop.
type autoSyncHarness struct {
	t    *testing.T
	a    *app
	dir  string
	mu   sync.Mutex
	stop chan struct{}
}

func newAutoSyncHarness(t *testing.T, dir string, s settings, dev cloud.Device, pendingBind bool) *autoSyncHarness {
	t.Helper()
	a := newTestApp()
	a.pl.SetVolume(0)
	a.settings = s
	a.privateCloud.device = dev
	a.privateCloud.mode = 1
	a.privateCloud.pendingBind = pendingBind
	a.privateCloud.dataDirOverride = dir
	h := &autoSyncHarness{t: t, a: a, dir: dir, stop: make(chan struct{})}
	a.privateCloud.postOverride = func(fn func()) {
		h.mu.Lock()
		fn()
		h.mu.Unlock()
	}
	a.startLibrary(filepath.Join(dir, "library.sqlite"), func(fn func()) {
		h.mu.Lock()
		fn()
		h.mu.Unlock()
	})
	// Wait for the initial load to commit before a test starts a sync, the
	// same order a listener's clicks have after the window has drawn.
	h.wait("initial library load", func(a *app) bool { return a.library.commands != nil && a.library.revision > 0 })
	t.Cleanup(func() {
		h.mu.Lock()
		a.privateCloud.cancelPending()
		h.mu.Unlock()
		a.flushLibrary()
	})
	return h
}

func (h *autoSyncHarness) read(fn func(a *app) bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return fn(h.a)
}

func (h *autoSyncHarness) wait(what string, fn func(a *app) bool) {
	h.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if h.read(fn) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	// Report without holding mu: t.Fatal ends this goroutine, and the cleanup
	// must still be able to take the lock.
	h.mu.Lock()
	msg := fmt.Sprintf("timed out waiting for %s (pendingBind=%v busy=%v lastSuccess=%v lastError=%q failures=%d auto=%v choice=%q)",
		what, h.a.privateCloud.pendingBind, h.a.privateCloud.busy, h.a.privateCloud.lastSuccess, h.a.privateCloud.lastError,
		h.a.privateCloud.autoSyncFailures, h.a.settings.CloudAutoSync, h.a.settings.CloudAutoSyncChoice)
	h.mu.Unlock()
	h.t.Fatal(msg)
}

func (h *autoSyncHarness) close() {
	h.mu.Lock()
	h.a.privateCloud.cancelPending()
	h.mu.Unlock()
	h.a.flushLibrary()
}

func waitUntil(t *testing.T, what string, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func serverHasLiked(t *testing.T, dev cloud.Device, key string) bool {
	t.Helper()
	after := int64(0)
	for {
		out, err := dev.Exchange(context.Background(), cloud.Batch{After: after})
		if err != nil {
			return false
		}
		for _, c := range out.Changes {
			if (c.Kind == "add" || c.Kind == "like") && c.List == "likes" && c.Song.Key == key {
				return true
			}
		}
		if len(out.Changes) < 100 {
			return false
		}
		after = out.After
	}
}

func TestAutoSyncDefaultOnAfterFirstBind(t *testing.T) {
	srv, dev := round2Cloud(t)
	_ = srv
	dir := t.TempDir()
	s := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	h := newAutoSyncHarness(t, dir, s, dev, true)

	// Before the binding is confirmed: nothing uploads, nothing is enabled.
	if h.read(func(a *app) bool { return a.settings.CloudAutoSync }) {
		t.Fatal("auto sync must not be on before the first bind is confirmed")
	}
	if h.read(func(a *app) bool { return a.privateCloud.canUpload() }) {
		t.Fatal("pending bind must not upload")
	}
	h.read(func(a *app) bool {
		a.triggerAutoSyncDebounced()
		return a.privateCloud.autoSyncTimer != nil
	})
	if h.read(func(a *app) bool { return a.privateCloud.autoSyncTimer != nil }) {
		t.Fatal("pending bind scheduled an upload")
	}
	if serverHasLiked(t, dev, "anything") {
		t.Fatal("unexpected server change before bind")
	}

	// The listener confirms the first bind (the UI's "先备份并确认绑定").
	h.a.startLibrarySync(dir, false)
	h.wait("first bind sync", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	h.mu.Lock()
	if !h.a.settings.CloudAutoSync || h.a.settings.autoSyncChoice() != "on" {
		h.mu.Unlock()
		t.Fatalf("first bind should turn auto sync on by default: %+v", h.a.settings.CloudAutoSync)
	}
	extras := []bool{h.a.settings.CloudSyncHistory, h.a.settings.CloudSyncProgress, h.a.settings.CloudSyncQueue, h.a.settings.CloudSyncLyricOffset}
	pollScheduled := h.a.privateCloud.autoPullTimer != nil
	h.mu.Unlock()
	for i, on := range extras {
		if on {
			t.Fatalf("binding must not turn on optional sync range %d", i)
		}
	}
	if !pollScheduled {
		t.Fatal("auto poll should be scheduled after the default was turned on")
	}
	disk := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	if !disk.CloudAutoSync || disk.CloudAutoSyncChoice != "on" {
		t.Fatalf("default-on choice was not persisted: %+v", disk.CloudAutoSyncChoice)
	}
	if !slices.Contains(disk.CloudBoundLibraries, dev.Library) {
		t.Fatal("bound library was not remembered")
	}
}

func TestAutoSyncManualOffIsKept(t *testing.T) {
	_, dev := round2Cloud(t)
	dir := t.TempDir()
	settingsFile := filepath.Join(dir, "settings.json")
	s := loadSettingsFrom(settingsFile)
	s.CloudAutoSync = true
	s.CloudAutoSyncChoice = "off"
	s.CloudBoundLibraries = []string{dev.Library}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	h := newAutoSyncHarness(t, dir, s, dev, true)

	// Confirm the first bind: an explicit off is never overridden.
	h.a.startLibrarySync(dir, false)
	h.wait("first bind sync", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	h.mu.Lock()
	if h.a.settings.CloudAutoSync || h.a.settings.autoSyncChoice() != "off" {
		h.mu.Unlock()
		t.Fatalf("manual off was overridden: auto=%v choice=%q", h.a.settings.CloudAutoSync, h.a.settings.CloudAutoSyncChoice)
	}
	if h.a.privateCloud.autoPullTimer != nil {
		h.mu.Unlock()
		t.Fatal("manual off must not schedule auto poll")
	}
	h.mu.Unlock()
	h.close()

	// Restart and upgrade: the saved explicit off survives reload.
	reloaded := loadSettingsFrom(settingsFile)
	if reloaded.CloudAutoSync || reloaded.autoSyncChoice() != "off" {
		t.Fatalf("manual off lost after reload: %+v %q", reloaded.CloudAutoSync, reloaded.CloudAutoSyncChoice)
	}
	a := newTestApp()
	a.settings = reloaded
	a.privateCloud.dataDirOverride = dir
	a.autoRestoreCloudDevice()
	if a.privateCloud.device.Token != "" {
		t.Fatal("auto restore must not reconnect a device when auto sync is off")
	}

	// Re-pairing after an explicit off keeps it off.
	h2 := newAutoSyncHarness(t, t.TempDir(), reloaded, dev, true)
	h2.a.startLibrarySync(h2.dir, false)
	h2.wait("re-pair bind sync", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	if h2.read(func(a *app) bool { return a.settings.CloudAutoSync || a.settings.autoSyncChoice() != "off" }) {
		t.Fatal("re-pairing turned auto sync back on against the listener's choice")
	}
}

func TestAutoSyncLegacySettingsMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	cases := []struct {
		name   string
		raw    string
		choice string
		auto   bool
	}{
		{"never-chosen", `{}`, "", false},
		{"legacy-off-implicit", `{"volume":0.8}`, "", false},
		{"legacy-on", `{"cloudAutoSync":true}`, "on", true},
		{"explicit-off", `{"cloudAutoSyncChoice":"off"}`, "off", false},
		{"explicit-on", `{"cloudAutoSync":true,"cloudAutoSyncChoice":"on"}`, "on", true},
	}
	for _, c := range cases {
		if err := os.WriteFile(path, []byte(c.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		s := loadSettingsFrom(path)
		if got := s.autoSyncChoice(); got != c.choice || s.CloudAutoSync != c.auto {
			t.Fatalf("%s: got auto=%v choice=%q, want auto=%v choice=%q", c.name, s.CloudAutoSync, got, c.auto, c.choice)
		}
	}
	// Only the never-chosen install gets the default-on rule on its first bind.
	s := loadSettingsFrom(path)
	s.setAutoSyncChoice(false)
	if s.autoSyncChoice() != "off" || s.CloudAutoSync {
		t.Fatal("setAutoSyncChoice(false) must record an explicit off")
	}
	s.setAutoSyncChoice(true)
	if s.autoSyncChoice() != "on" || !s.CloudAutoSync {
		t.Fatal("setAutoSyncChoice(true) must record an explicit on")
	}
}

func TestAutoSyncRestartRestoresDeviceAndPulls(t *testing.T) {
	origInterval := autoSyncPollInterval
	autoSyncPollInterval = 60 * time.Millisecond
	defer func() { autoSyncPollInterval = origInterval }()

	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)

	// A adds a liked song and syncs it to the cloud.
	dbA, _ := round2DB(t)
	round2Like(t, dbA, round2bTrack("from-A-restart"))
	repairSync(t, dbA, devA)

	// B was paired and confirmed before the restart; credentials and the
	// explicit/default choice are on disk, nothing is in memory.
	dirB := t.TempDir()
	settingsFile := filepath.Join(dirB, "settings.json")
	sB := loadSettingsFrom(settingsFile)
	sB.setAutoSyncChoice(true)
	sB.CloudBoundLibraries = []string{devB.Library}
	if err := sB.save(); err != nil {
		t.Fatal(err)
	}
	if err := saveProtectedDevice(dirB, devB); err != nil {
		t.Fatal(err)
	}

	a := newTestApp()
	a.pl.SetVolume(0)
	a.settings = loadSettingsFrom(settingsFile)
	a.privateCloud.dataDirOverride = dirB
	var mu sync.Mutex
	a.privateCloud.postOverride = func(fn func()) {
		mu.Lock()
		fn()
		mu.Unlock()
	}
	got := make(chan struct{}, 1)
	a.startLibrary(filepath.Join(dirB, "library.sqlite"), func(fn func()) {
		mu.Lock()
		fn()
		found := false
		for _, tr := range a.localLikes() {
			if tr.SourceKey == "from-A-restart" {
				found = true
			}
		}
		mu.Unlock()
		if found {
			select {
			case got <- struct{}{}:
			default:
			}
		}
	})
	defer func() {
		a.privateCloud.cancelPending()
		a.flushLibrary()
	}()

	// No click on "读取授权" and no manual sync: the restart restores the
	// device and the poll pulls A's change.
	a.autoRestoreCloudDevice()
	if a.privateCloud.device.Token != devB.Token || a.privateCloud.pendingBind {
		t.Fatal("confirmed device was not restored for automatic pull")
	}
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("restart did not automatically pull the peer change")
	}
	if a.settings.CloudSyncHistory || a.settings.CloudSyncProgress || a.settings.CloudSyncQueue || a.settings.CloudSyncLyricOffset {
		t.Fatal("restart must not turn on optional sync ranges")
	}
}

// switchProxy forwards to the real loopback server until taken offline.
type switchProxy struct {
	mu      sync.Mutex
	offline atomic.Bool
	target  *url.URL
	srv     *httptest.Server
}

func newSwitchProxy(t *testing.T, rawBase string) *switchProxy {
	t.Helper()
	u, err := url.Parse(rawBase)
	if err != nil {
		t.Fatal(err)
	}
	p := &switchProxy{target: u}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.offline.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		req := r.Clone(r.Context())
		req.URL.Scheme = p.target.Scheme
		req.URL.Host = p.target.Host
		req.Host = p.target.Host
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		for k, vv := range res.Header {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(res.StatusCode)
		_, _ = io.Copy(w, res.Body)
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func TestAutoSyncOfflineEditRecoversAndRevocationStops(t *testing.T) {
	origInterval, origDebounce := autoSyncPollInterval, autoSyncDebounce
	origDelays, origLong := autoSyncRetryDelays, autoSyncLongRetryInterval
	autoSyncPollInterval = 50 * time.Millisecond
	autoSyncDebounce = 25 * time.Millisecond
	autoSyncRetryDelays = []time.Duration{20 * time.Millisecond, 20 * time.Millisecond}
	autoSyncLongRetryInterval = 40 * time.Millisecond
	defer func() {
		autoSyncPollInterval, autoSyncDebounce = origInterval, origDebounce
		autoSyncRetryDelays, autoSyncLongRetryInterval = origDelays, origLong
	}()

	srv, devA := round2Cloud(t)
	proxy := newSwitchProxy(t, devA.Base)
	var hits atomic.Int32
	counterSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer counterSrv.Close()
	dev := devA
	dev.Base = counterSrv.URL

	dir := t.TempDir()
	s := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	s.setAutoSyncChoice(true)
	s.CloudBoundLibraries = []string{dev.Library}
	h := newAutoSyncHarness(t, dir, s, dev, false)
	h.a.scheduleAutoSyncPoll()

	// Initial automatic pull succeeds.
	h.wait("first auto poll", func(a *app) bool { return !a.privateCloud.lastSuccess.IsZero() })

	// Offline: an edit is kept locally and keeps failing, past the quick
	// retry list, into the long slow retry.
	proxy.offline.Store(true)
	h.read(func(a *app) bool {
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("offline-edit")}})
		return true
	})
	h.wait("quick retries exhausted, long retry keeps going", func(a *app) bool {
		return a.privateCloud.autoSyncFailures >= len(autoSyncRetryDelays)+1
	})
	if serverHasLiked(t, devA, "offline-edit") {
		t.Fatal("edit reached the server while offline")
	}
	// Network returns: the long retry recovers with no user action.
	proxy.offline.Store(false)
	waitUntil(t, "offline edit uploaded after reconnect", 6*time.Second, func() bool {
		return serverHasLiked(t, devA, "offline-edit")
	})

	// Revocation stops automatic sync instead of retrying.
	devs, err := srv.Devices()
	if err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.a.privateCloud.lastError = ""
	h.mu.Unlock()
	for _, hash := range devs {
		if err := srv.Revoke(hash); err != nil {
			t.Fatal(err)
		}
	}
	h.wait("revoked poll reports unauthorized", func(a *app) bool {
		return strings.Contains(a.privateCloud.lastError, "授权") && !a.privateCloud.busy
	})
	// After the unauthorized failure no timer may appear, and a local edit
	// must send no request at all, however long we watch.
	h.mu.Lock()
	beforePoll, beforeTimer := h.a.privateCloud.autoPullTimer, h.a.privateCloud.autoSyncTimer
	h.mu.Unlock()
	beforeHits := hits.Load()
	h.read(func(a *app) bool {
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("after-revoke-edit")}})
		return true
	})
	time.Sleep(300 * time.Millisecond)
	h.mu.Lock()
	afterPoll, afterTimer, afterError := h.a.privateCloud.autoPullTimer, h.a.privateCloud.autoSyncTimer, h.a.privateCloud.lastError
	h.mu.Unlock()
	if afterPoll != beforePoll || afterTimer != beforeTimer {
		t.Fatalf("revoked device scheduled another retry: error=%q", afterError)
	}
	if got := hits.Load() - beforeHits; got != 0 {
		t.Fatalf("revoked device sent %d requests after a local edit", got)
	}
	if serverHasLiked(t, devA, "after-revoke-edit") {
		t.Fatal("local edit reached the server while revoked")
	}
}
