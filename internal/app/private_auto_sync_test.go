package app

import (
	"bytes"
	"context"
	"encoding/json"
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
	t      *testing.T
	a      *app
	dir    string
	mu     sync.Mutex
	closed bool
}

// In the window, user actions and posted callbacks run on the same thread.
// Serialize both here, including the initial writes that install timers.
func (h *autoSyncHarness) post(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.closed {
		fn()
	}
}

func (h *autoSyncHarness) startSync() {
	h.post(func() { h.a.startLibrarySync(h.dir, false) })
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
	h := &autoSyncHarness{t: t, a: a, dir: dir}
	a.privateCloud.postOverride = h.post
	a.startLibrary(filepath.Join(dir, "library.sqlite"), h.post)
	t.Cleanup(h.close)
	// Wait for the initial load to commit before a test starts a sync, the
	// same order a listener's clicks have after the window has drawn.
	h.wait("initial library load", func(a *app) bool { return a.library.commands != nil && a.library.revision > 0 })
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
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	h.a.privateCloud.cancelPending()
	h.mu.Unlock()
	// The library writer may be waiting to post its final callback. Let it
	// observe closed without holding the mutex while we wait for it.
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

	// The listener confirms the first bind (the UI's "备份并同步").
	h.startSync()
	h.wait("first bind sync", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	h.mu.Lock()
	if auto := h.a.settings.CloudAutoSync; !auto || h.a.settings.autoSyncChoice() != "on" {
		h.mu.Unlock()
		t.Fatalf("first bind should turn auto sync on by default: %+v", auto)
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
	h.startSync()
	h.wait("first bind sync", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	h.mu.Lock()
	if auto, choice := h.a.settings.CloudAutoSync, h.a.settings.autoSyncChoice(); auto || choice != "off" {
		h.mu.Unlock()
		t.Fatalf("manual off was overridden: auto=%v choice=%q", auto, choice)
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
	h2.startSync()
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
	h := &autoSyncHarness{t: t, a: a, dir: dirB}
	a.privateCloud.postOverride = h.post
	got := make(chan struct{}, 1)
	a.startLibrary(filepath.Join(dirB, "library.sqlite"), func(fn func()) {
		h.post(func() {
			fn()
			for _, tr := range a.localLikes() {
				if tr.SourceKey == "from-A-restart" {
					select {
					case got <- struct{}{}:
					default:
					}
					break
				}
			}
		})
	})
	defer h.close()

	// No click on "恢复上次连接" and no manual sync: the restart restores the
	// device and the poll pulls A's change.
	if !h.read(func(a *app) bool {
		a.autoRestoreCloudDevice()
		return a.privateCloud.device.Token == devB.Token && !a.privateCloud.pendingBind
	}) {
		t.Fatal("confirmed device was not restored for automatic pull")
	}
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("restart did not automatically pull the peer change")
	}
	if h.read(func(a *app) bool {
		return a.settings.CloudSyncHistory || a.settings.CloudSyncProgress || a.settings.CloudSyncQueue || a.settings.CloudSyncLyricOffset
	}) {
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
	defer h.close()
	h.post(h.a.scheduleAutoSyncPoll)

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

// Regression: 30s idle auto-poll must NOT trigger VACUUM INTO / prune manual backups,
// must NOT pop "已同步" toast, must NOT rewrite UI slices (revision unchanged),
// and must reuse incremental extras cursor instead of repeatedly requesting After: 0.
func TestAutoSyncIdlePollPreservesManualBackupsAndAvoidsSpam(t *testing.T) {
	origInterval := autoSyncPollInterval
	autoSyncPollInterval = 40 * time.Millisecond
	defer func() { autoSyncPollInterval = origInterval }()

	_, devA := round2Cloud(t)
	proxy := newSwitchProxy(t, devA.Base)
	var extrasZero atomic.Int32
	var extrasNonZero atomic.Int32
	var syncHits atomic.Int32
	inspectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sync") {
			syncHits.Add(1)
		}
		if strings.HasSuffix(r.URL.Path, "/extras") {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			var req struct {
				After int64 `json:"after"`
			}
			if json.Unmarshal(body, &req) == nil {
				if req.After == 0 {
					extrasZero.Add(1)
				} else {
					extrasNonZero.Add(1)
				}
			}
		}
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer inspectSrv.Close()

	dev := devA
	dev.Base = inspectSrv.URL
	dir := t.TempDir()
	s := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, dir, s, dev, true)
	defer h.close()

	// Confirm initial bind first.
	h.startSync()
	h.wait("initial bind", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	// Seed a non-zero extras sequence on the server so subsequent incremental cursors have after > 0.
	rawPayload, _ := json.Marshal(cloud.HistoryExtra{UpdatedAt: time.Now().Unix()})
	_, _, _ = devA.ExchangeExtras(t.Context(), cloud.ExtrasBatch{Items: []cloud.ExtraItem{{Kind: "history", UpdatedAt: time.Now().Unix(), Payload: rawPayload}}})
	// Run one sync to advance pi_cursor_after > 0.
	h.startSync()
	h.wait("cursor sync", func(a *app) bool { return !a.privateCloud.busy })

	// Create 10 manual backups to ensure idle polls never delete or crowd them out.
	backupDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatal(err)
	}
	// Clear any initial bind backups first and plant 10 deterministic manual backups.
	existing, _ := filepath.Glob(filepath.Join(backupDir, "*.sqlite"))
	for _, f := range existing {
		_ = os.Remove(f)
	}
	for i := 1; i <= 10; i++ {
		p := filepath.Join(backupDir, fmt.Sprintf("library-20260101-0000%02d.sqlite", i))
		if err := os.WriteFile(p, []byte("manual-backup"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	h.mu.Lock()
	h.a.toast = ""
	revBefore := h.a.library.revision
	h.mu.Unlock()
	zeroBefore := extrasZero.Load()
	syncBefore := syncHits.Load()

	// Wait for at least 4 idle auto-polls to complete.
	waitUntil(t, "at least 4 idle polls", 5*time.Second, func() bool {
		return syncHits.Load()-syncBefore >= 4
	})
	h.wait("idle poll settled", func(a *app) bool { return !a.privateCloud.busy })

	// 1. All 10 manual backups must survive untouched, and 0 autosync backups created.
	manualLeft, _ := filepath.Glob(filepath.Join(backupDir, "library-*.sqlite"))
	if len(manualLeft) != 10 {
		t.Fatalf("idle poll altered manual backups: got %d, want 10 (%v)", len(manualLeft), manualLeft)
	}
	autoCreated, _ := filepath.Glob(filepath.Join(backupDir, "autosync-*.sqlite"))
	if len(autoCreated) != 0 {
		t.Fatalf("idle poll created unexpected autosync backups: %v", autoCreated)
	}
	// 2. No "已同步" toast and no UI library slice rewrite.
	h.mu.Lock()
	toastAfter := h.a.toast
	revAfter := h.a.library.revision
	h.mu.Unlock()
	if strings.Contains(toastAfter, "已同步") {
		t.Fatalf("idle poll spammed sync toast: %q", toastAfter)
	}
	if revAfter != revBefore {
		t.Fatalf("idle poll rewrote UI library slices: revision %d -> %d", revBefore, revAfter)
	}
	// 3. No repeated After: 0 full extras pull during idle polls.
	if got := extrasZero.Load() - zeroBefore; got != 0 {
		t.Fatalf("idle poll sent %d full After=0 /v1/extras requests", got)
	}
	if extrasNonZero.Load() == 0 {
		t.Fatal("expected incremental /v1/extras requests with after > 0")
	}

	// 4. afterCloudBusy must NOT override retry backoff when autoSyncFailures > 0.
	h.mu.Lock()
	h.a.privateCloud.stopAutoTimers()
	h.a.privateCloud.autoSyncFailures = 3
	h.a.afterCloudBusy()
	pullScheduled := h.a.privateCloud.autoPullTimer != nil
	h.a.privateCloud.autoSyncFailures = 0
	h.mu.Unlock()
	if pullScheduled {
		t.Fatal("afterCloudBusy broke retry backoff by scheduling 30s autoPullTimer")
	}

	// 5. Remote lyric offsets authoritative cleanup removes zeroed/dropped keys.
	aOff := newTestApp()
	aOff.settings = defaultSettings()
	aOff.settings.CloudSyncLyricOffset = true
	tr1 := round2bTrack("song-1")
	tr2 := round2bTrack("song-2")
	aOff.library.likes.Tracks = []model.Track{tr1, tr2}
	sg1, _ := buildSafeExtraSong(tr1)
	sg2, _ := buildSafeExtraSong(tr2)
	k1 := sg1.Source + "\x00" + sg1.Key
	k2 := sg2.Source + "\x00" + sg2.Key
	aOff.settings.CloudLyricOffsets = map[string]int{k1: 500, k2: -300}
	aOff.settings.LyricShift = map[int64]int{tr1.ID: 500, tr2.ID: -300}
	// Peer reset tr1 to 0 (removed from map), kept tr2 at -200.
	aOff.applyCloudExtrasResult(extrasSyncResult{
		Supported:   true,
		After:       2,
		LyricOffset: &cloud.LyricOffsetExtra{Offsets: map[string]int{k2: -200}},
	})
	if _, ok := aOff.settings.CloudLyricOffsets[k1]; ok {
		t.Fatalf("stale lyric offset key %q not cleaned up", k1)
	}
	if _, ok := aOff.settings.LyricShift[tr1.ID]; ok {
		t.Fatalf("stale local LyricShift for tr1 not cleaned up")
	}
	if aOff.settings.LyricShift[tr2.ID] != -200 {
		t.Fatalf("expected tr2 offset -200, got %d", aOff.settings.LyricShift[tr2.ID])
	}
}
