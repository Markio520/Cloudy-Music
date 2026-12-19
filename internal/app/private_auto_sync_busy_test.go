package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// countProxy forwards to the real loopback server and counts every request by
// path, so a test proves a revoked device sends nothing by looking at what
// actually reached the server, not at which timers exist.
type countProxy struct {
	srv    *httptest.Server
	mu     sync.Mutex
	counts map[string]int
}

func newCountProxy(t *testing.T, rawBase string) *countProxy {
	t.Helper()
	inner := newSwitchProxy(t, rawBase)
	p := &countProxy{counts: make(map[string]int)}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.counts[r.URL.Path]++
		p.mu.Unlock()
		inner.srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *countProxy) total() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, v := range p.counts {
		n += v
	}
	return n
}

func (p *countProxy) syncs() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.counts["/v1/sync"]
}

// TestAutoSyncBusyDownloadKeepsQueuedUpload is the audit's busy-download case
// made a native test: a package download holds busy while the poll timer fires
// and a favourite is edited locally; when the download ends (here with a 503)
// the queued edit must go out and polling must continue, with no user action.
func TestAutoSyncBusyDownloadKeepsQueuedUpload(t *testing.T) {
	origInterval, origDebounce := autoSyncPollInterval, autoSyncDebounce
	autoSyncPollInterval, autoSyncDebounce = 80*time.Millisecond, 30*time.Millisecond
	defer func() { autoSyncPollInterval, autoSyncDebounce = origInterval, origDebounce }()

	_, dev := round2Cloud(t)
	real := dev
	proxy := newSwitchProxy(t, dev.Base)
	release := make(chan struct{})
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/packages") {
			<-release
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer p.Close()
	dev.Base = p.URL

	s := defaultSettings()
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, t.TempDir(), s, dev, false)
	h.read(func(a *app) bool {
		a.scheduleAutoSyncPoll()
		a.downloadCloudPackage("sample")
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("busy")}})
		return true
	})
	time.Sleep(300 * time.Millisecond)
	close(release)
	h.wait("download completed", func(a *app) bool { return !a.privateCloud.busy })
	h.wait("queued favourite uploaded after the download", func(a *app) bool {
		return !a.privateCloud.autoSyncQueued && !a.privateCloud.lastSuccess.IsZero()
	})
	if !serverHasLiked(t, real, "busy") {
		t.Fatal("favorite missing after busy download ended")
	}
	h.read(func(a *app) bool {
		if !a.settings.CloudAutoSync {
			t.Error("auto sync must stay on")
		}
		if a.privateCloud.autoSyncQueued {
			t.Error("queued flag must be consumed")
		}
		return true
	})
}

// TestAutoSyncBusyListKeepsQueuedUpload is the same for a list operation that
// runs through cloudJob (the settings "获取列表" button): a busy job whose
// reply is a failure still resumes polling and uploads the edit made meanwhile.
func TestAutoSyncBusyListKeepsQueuedUpload(t *testing.T) {
	origInterval, origDebounce := autoSyncPollInterval, autoSyncDebounce
	autoSyncPollInterval, autoSyncDebounce = 80*time.Millisecond, 30*time.Millisecond
	defer func() { autoSyncPollInterval, autoSyncDebounce = origInterval, origDebounce }()

	_, dev := round2Cloud(t)
	real := dev
	proxy := newSwitchProxy(t, dev.Base)
	release := make(chan struct{})
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/package-info") {
			<-release
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer p.Close()
	dev.Base = p.URL

	s := defaultSettings()
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, t.TempDir(), s, dev, false)
	h.read(func(a *app) bool {
		a.cloudJob(func(ctx context.Context, n *privateCloudState) error { return a.listCloudPackages(ctx, n) })
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("busy-list")}})
		return true
	})
	time.Sleep(300 * time.Millisecond)
	close(release)
	h.wait("list job finished", func(a *app) bool { return !a.privateCloud.busy })
	h.wait("queued favourite uploaded after the list job", func(a *app) bool {
		return !a.privateCloud.autoSyncQueued && !a.privateCloud.lastSuccess.IsZero()
	})
	if !serverHasLiked(t, real, "busy-list") {
		t.Fatal("favorite missing after busy list ended")
	}
}

// TestAutoSyncBusyOperationStillPullsPeerChange proves the poll keeps going
// after an operation held busy with no local edit: another device's change
// arrives with no user action.
func TestAutoSyncBusyOperationStillPullsPeerChange(t *testing.T) {
	origInterval, origDebounce := autoSyncPollInterval, autoSyncDebounce
	autoSyncPollInterval, autoSyncDebounce = 60*time.Millisecond, 25*time.Millisecond
	defer func() { autoSyncPollInterval, autoSyncDebounce = origInterval, origDebounce }()

	srv, dev := round2Cloud(t)
	devB := round2bPair(t, srv)
	dbB, _ := round2DB(t)
	round2Like(t, dbB, round2bTrack("peer-change"))
	repairSync(t, dbB, devB)

	proxy := newSwitchProxy(t, dev.Base)
	release := make(chan struct{})
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/packages") {
			<-release
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer p.Close()
	dev.Base = p.URL

	s := defaultSettings()
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, t.TempDir(), s, dev, false)
	h.read(func(a *app) bool {
		a.scheduleAutoSyncPoll()
		a.downloadCloudPackage("sample")
		return true
	})
	time.Sleep(250 * time.Millisecond)
	close(release)
	h.wait("download finished", func(a *app) bool { return !a.privateCloud.busy })
	h.wait("peer change pulled after the busy download", func(a *app) bool {
		for _, tr := range a.localLikes() {
			if tr.SourceKey == "peer-change" {
				return true
			}
		}
		return false
	})
}

// TestAutoSyncOffDropsQueuedUpload keeps the manual-off promise while busy:
// turning auto sync off discards the queued upload and the timers, and the
// edit stays local.
func TestAutoSyncOffDropsQueuedUpload(t *testing.T) {
	origInterval, origDebounce := autoSyncPollInterval, autoSyncDebounce
	autoSyncPollInterval, autoSyncDebounce = 60*time.Millisecond, 25*time.Millisecond
	defer func() { autoSyncPollInterval, autoSyncDebounce = origInterval, origDebounce }()

	_, dev := round2Cloud(t)
	real := dev
	proxy := newSwitchProxy(t, dev.Base)
	release := make(chan struct{})
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/packages") {
			<-release
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer p.Close()
	dev.Base = p.URL

	s := defaultSettings()
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, t.TempDir(), s, dev, false)
	h.read(func(a *app) bool {
		a.scheduleAutoSyncPoll()
		a.downloadCloudPackage("sample")
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("off-while-busy")}})
		return true
	})
	time.Sleep(200 * time.Millisecond)
	h.read(func(a *app) bool {
		a.settings.setAutoSyncChoice(false)
		a.privateCloud.stopAutoTimers()
		return true
	})
	close(release)
	h.wait("download finished", func(a *app) bool { return !a.privateCloud.busy })
	time.Sleep(400 * time.Millisecond)
	if serverHasLiked(t, real, "off-while-busy") {
		t.Fatal("edit uploaded while auto sync is off")
	}
	h.read(func(a *app) bool {
		if a.privateCloud.autoSyncQueued || a.privateCloud.autoSyncTimer != nil || a.privateCloud.autoPullTimer != nil {
			t.Error("manual off must drop the queued upload and timers")
		}
		return true
	})
}

// TestAutoSyncCancelDropsStaleCallbacks proves switching device / cancelling
// pending work discards the old callbacks: the queued upload and timers of the
// previous device do not run after cancelPending.
func TestAutoSyncCancelDropsStaleCallbacks(t *testing.T) {
	origInterval, origDebounce := autoSyncPollInterval, autoSyncDebounce
	autoSyncPollInterval, autoSyncDebounce = 60*time.Millisecond, 25*time.Millisecond
	defer func() { autoSyncPollInterval, autoSyncDebounce = origInterval, origDebounce }()

	_, dev := round2Cloud(t)
	real := dev
	proxy := newSwitchProxy(t, dev.Base)
	release := make(chan struct{})
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/packages") {
			<-release
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer p.Close()
	dev.Base = p.URL

	s := defaultSettings()
	s.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, t.TempDir(), s, dev, false)
	h.read(func(a *app) bool {
		a.scheduleAutoSyncPoll()
		a.downloadCloudPackage("sample")
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("stale-callback")}})
		return true
	})
	time.Sleep(150 * time.Millisecond)
	h.read(func(a *app) bool {
		a.privateCloud.cancelPending()
		return true
	})
	close(release)
	time.Sleep(400 * time.Millisecond)
	if serverHasLiked(t, real, "stale-callback") {
		t.Fatal("queued upload from the cancelled generation reached the server")
	}
	h.read(func(a *app) bool {
		if a.privateCloud.busy || a.privateCloud.autoSyncQueued || a.privateCloud.autoSyncTimer != nil || a.privateCloud.autoPullTimer != nil {
			t.Error("cancelPending must clear busy, the queued upload and timers")
		}
		return true
	})
}

// TestAutoSyncRevokedStopsEveryAutomaticRequest is the audit's revoked-edit
// case made a native test with request counting: after the server refuses the
// device, a local favourite, a playlist import and a timer that was already
// running send nothing; a restart does not restore the refused authorization;
// a new pairing and its confirmation resume per the listener's choice.
func TestAutoSyncRevokedStopsEveryAutomaticRequest(t *testing.T) {
	origInterval, origDebounce := autoSyncPollInterval, autoSyncDebounce
	origDelays, origLong := autoSyncRetryDelays, autoSyncLongRetryInterval
	autoSyncPollInterval, autoSyncDebounce = 50*time.Millisecond, 25*time.Millisecond
	autoSyncRetryDelays = []time.Duration{20 * time.Millisecond, 20 * time.Millisecond}
	autoSyncLongRetryInterval = 40 * time.Millisecond
	defer func() {
		autoSyncPollInterval, autoSyncDebounce = origInterval, origDebounce
		autoSyncRetryDelays, autoSyncLongRetryInterval = origDelays, origLong
	}()

	srv, dev := round2Cloud(t)
	proxy := newCountProxy(t, dev.Base)
	dev.Base = proxy.srv.URL

	dir := t.TempDir()
	settingsFile := filepath.Join(dir, "settings.json")
	s := loadSettingsFrom(settingsFile)
	s.setAutoSyncChoice(true)
	s.CloudBoundLibraries = []string{dev.Library}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	h := newAutoSyncHarness(t, dir, s, dev, false)
	h.a.scheduleAutoSyncPoll()
	h.wait("initial automatic sync", func(a *app) bool { return !a.privateCloud.lastSuccess.IsZero() })

	// Revoke every device on the server, then let the app find out through a
	// manual sync (the UI's "重试").
	devs, err := srv.Devices()
	if err != nil {
		t.Fatal(err)
	}
	for _, hash := range devs {
		if err := srv.Revoke(hash); err != nil {
			t.Fatal(err)
		}
	}
	// A debounce timer was already running before the revocation was known.
	h.read(func(a *app) bool {
		a.settings.setAutoSyncChoice(true)
		a.triggerAutoSyncDebounced()
		return true
	})
	h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
	h.wait("revocation reported", func(a *app) bool {
		return strings.Contains(a.privateCloud.lastError, "授权") && !a.privateCloud.busy && a.privateCloud.revoked
	})
	// The revoked state is remembered and the timers are gone.
	h.read(func(a *app) bool {
		if a.privateCloud.autoSyncTimer != nil || a.privateCloud.autoPullTimer != nil || a.privateCloud.autoSyncQueued {
			t.Error("revocation must stop timers and queued work")
		}
		if !a.settings.CloudAutoSync || a.settings.autoSyncChoice() != "on" {
			t.Error("revocation must keep the listener's auto sync switch")
		}
		return true
	})
	time.Sleep(120 * time.Millisecond)
	before := proxy.total()

	// Local edits: a favourite and an imported playlist. Neither may upload.
	h.read(func(a *app) bool {
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("revoked-edit")}})
		return true
	})
	csv := filepath.Join(dir, "revoked-import.csv")
	if err := os.WriteFile(csv, []byte("title,artist\nRevoked Song,Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	importErr := h.a.automationPlaylistImport(automationRequest{Action: "playlist_import_file", Args: map[string]any{"path": csv, "auto_match": false}})
	h.mu.Unlock()
	if importErr != nil {
		t.Fatalf("import while revoked: %v", importErr)
	}
	// Give the debounce, poll and retry intervals several turns to fire.
	time.Sleep(700 * time.Millisecond)
	if got := proxy.total() - before; got != 0 {
		t.Fatalf("revoked device sent %d requests after local edits (syncs=%d)", got, proxy.syncs())
	}
	if serverHasLiked(t, dev, "revoked-edit") {
		t.Fatal("local favourite reached the server while revoked")
	}
	// The edits are still local.
	h.read(func(a *app) bool {
		found := false
		for _, tr := range a.localLikes() {
			if tr.SourceKey == "revoked-edit" {
				found = true
			}
		}
		if !found {
			t.Error("local favourite must be kept while revoked")
		}
		return true
	})
	h.close()

	// Restart: the known-refused authorization is not restored automatically.
	reloaded := loadSettingsFrom(settingsFile)
	if !reloaded.CloudAutoSync || !slicesContains(reloaded.CloudRevokedLibraries, dev.Library) {
		t.Fatalf("revocation was not persisted: %+v", reloaded.CloudRevokedLibraries)
	}
	before = proxy.total()
	a2 := newTestApp()
	a2.pl.SetVolume(0)
	a2.settings = reloaded
	a2.privateCloud.dataDirOverride = dir
	a2.autoRestoreCloudDevice()
	if a2.privateCloud.device.Token != "" {
		t.Fatal("restart restored a device whose authorization was refused")
	}
	if a2.privateCloud.autoPullTimer != nil || a2.privateCloud.autoSyncTimer != nil {
		t.Fatal("restart scheduled automatic sync for a revoked device")
	}
	time.Sleep(300 * time.Millisecond)
	if got := proxy.total() - before; got != 0 {
		t.Fatalf("restart sent %d requests for a revoked device", got)
	}

	// Pairing again and confirming the bind clears the mark and resumes per
	// the listener's choice.
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dir2 := t.TempDir()
	s2 := defaultSettings()
	s2.setAutoSyncChoice(true)
	s2.CloudBoundLibraries = []string{dev.Library}
	s2.CloudRevokedLibraries = []string{dev.Library}
	h2 := newAutoSyncHarness(t, dir2, s2, cloud.Device{}, false)
	h2.read(func(a *app) bool {
		if err := a.privateCloud.pair(ctx, dir2, inv); err != nil {
			t.Errorf("pair: %v", err)
		}
		return true
	})
	if h2.read(func(a *app) bool { return a.privateCloud.device.Token == "" || !a.privateCloud.pendingBind }) {
		t.Fatal("pairing did not set a pending bind")
	}
	h2.a.startLibrarySync(dir2, false)
	h2.wait("re-pair bind confirmed", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	h2.read(func(a *app) bool {
		if a.privateCloud.revoked {
			t.Error("re-pairing must clear the revoked state")
		}
		if slicesContains(a.settings.CloudRevokedLibraries, dev.Library) {
			t.Error("re-pairing must clear the persisted revocation")
		}
		if !a.settings.CloudAutoSync {
			t.Error("re-pairing must resume auto sync per the listener's choice")
		}
		if a.privateCloud.autoPullTimer == nil {
			t.Error("re-pairing must schedule the poll again")
		}
		return true
	})
	h2.read(func(a *app) bool {
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("after-repair")}})
		return true
	})
	newDev := h2.read2(func(a *app) cloud.Device { return a.privateCloud.device })
	waitUntil(t, "favourite uploaded after re-pairing", 6*time.Second, func() bool {
		return serverHasLiked(t, newDev, "after-repair")
	})
	h2.close()
}

func (h *autoSyncHarness) read2(fn func(a *app) cloud.Device) cloud.Device {
	h.mu.Lock()
	defer h.mu.Unlock()
	return fn(h.a)
}

func slicesContains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// TestAutoSyncRevokedStopsExtrasAndPolling covers the poll and extras paths
// after a revocation learned from an extras exchange.
func TestAutoSyncRevokedPollStopsAfterUnauthorized(t *testing.T) {
	origInterval := autoSyncPollInterval
	autoSyncPollInterval = 50 * time.Millisecond
	defer func() { autoSyncPollInterval = origInterval }()

	srv, dev := round2Cloud(t)
	proxy := newCountProxy(t, dev.Base)
	dev.Base = proxy.srv.URL

	dir := t.TempDir()
	s := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	s.setAutoSyncChoice(true)
	s.CloudBoundLibraries = []string{dev.Library}
	h := newAutoSyncHarness(t, dir, s, dev, false)
	h.a.scheduleAutoSyncPoll()
	h.wait("initial sync", func(a *app) bool { return !a.privateCloud.lastSuccess.IsZero() })

	devs, err := srv.Devices()
	if err != nil {
		t.Fatal(err)
	}
	for _, hash := range devs {
		if err := srv.Revoke(hash); err != nil {
			t.Fatal(err)
		}
	}
	h.wait("poll notices the revocation", func(a *app) bool {
		return a.privateCloud.revoked && !a.privateCloud.busy
	})
	time.Sleep(120 * time.Millisecond)
	before := proxy.total()
	time.Sleep(400 * time.Millisecond)
	if got := proxy.total() - before; got != 0 {
		t.Fatalf("revoked device kept polling: %d requests", got)
	}
}
