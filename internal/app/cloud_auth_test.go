package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func revokeOnlyDevice(t *testing.T, srv *cloud.Server) {
	t.Helper()
	ids, err := srv.Devices()
	if err != nil || len(ids) != 1 {
		t.Fatal("expected one paired device")
	}
	if err := srv.Revoke(ids[0]); err != nil {
		t.Fatal(err)
	}
}

func takeCloudReply(t *testing.T, q <-chan func()) func() {
	t.Helper()
	select {
	case f := <-q:
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("missing cloud response")
		return nil
	}
}

// A held extras denial cannot stop a new binding, its real upload or its restart.
func TestCloudAuthLateExtrasAndRestart(t *testing.T) {
	srv, old := round2Cloud(t)
	revokeOnlyDevice(t, srv)
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	cfg := loadSettingsFrom(file)
	cfg.setAutoSyncChoice(true)
	cfg.CloudSyncHistory = true
	h := newAutoSyncHarness(t, dir, cfg, old, false)
	q := make(chan func(), 1)
	s := &h.a.privateCloud
	post := s.postOverride
	s.postOverride = func(f func()) { q <- f }
	h.a.syncCloudExtras(false)
	late := takeCloudReply(t, q)
	s.postOverride = post
	h.a.markCloudRevoked()
	link, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.a.automationCloudAction(automationRequest{Action: "cloud_pair", Args: map[string]any{"invite": link}}); err != nil {
		t.Fatal(err)
	}
	next := s.device
	if next.Library != old.Library || next.Token == old.Token || s.canUpload() || !slices.Contains(loadSettingsFrom(file).CloudRevokedLibraries, old.Library) {
		t.Fatal("pairing must wait for confirmation before clearing the refusal")
	}
	h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
	h.wait("new bind", func(a *app) bool { return s.canUpload() && !s.busy })
	h.read(func(a *app) bool {
		late()
		if !s.canUpload() || s.revoked {
			t.Error("old denial disabled new device")
		}
		a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("late-auth")}})
		return true
	})
	waitUntil(t, "upload after old denial", 6*time.Second, func() bool { return serverHasLiked(t, next, "late-auth") })
	h.wait("upload committed", func(a *app) bool { return !s.busy })
	h.close()
	restored := newAutoSyncHarness(t, dir, loadSettingsFrom(file), cloud.Device{}, false)
	restored.read(func(a *app) bool {
		a.autoRestoreCloudDevice()
		if a.privateCloud.device != next || !a.privateCloud.canUpload() || a.privateCloud.autoPullTimer == nil || len(a.settings.CloudRevokedLibraries) != 0 {
			t.Error("late denial polluted restart")
		}
		a.startLibrarySync(dir, false)
		return true
	})
	restored.wait("restored device sync", func(a *app) bool { return !a.privateCloud.lastSuccess.IsZero() })
	t.Log("confirmed same-library replacement uploaded a favourite and synced again after restart")
}

// Each guard must independently reject superseded results, including a zero generation.
func TestCloudAuthOwnership(t *testing.T) {
	srv, old := round2Cloud(t)
	revokeOnlyDevice(t, srv)
	next := round2bPair(t, srv)
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	setTestBridgeKey(t, pub)
	for _, which := range []string{"token", "generation", "sequence", "bridge"} {
		t.Run(which, func(t *testing.T) {
			a := newTestApp()
			a.settings = loadSettingsFrom(filepath.Join(t.TempDir(), "settings.json"))
			a.settings.CloudSyncHistory = true
			s := &a.privateCloud
			s.device = old
			q := make(chan func(), 1)
			s.postOverride = func(f func()) { q <- f }
			a.bridge.post = s.postOverride
			if which == "bridge" {
				a.listBridgeComponents()
			} else {
				a.syncCloudExtras(false)
			}
			f := takeCloudReply(t, q)
			switch which {
			case "token", "bridge":
				s.device = next
			case "generation":
				s.cancelPending()
			case "sequence":
				s.resetExtrasState()
			}
			f()
			if s.revoked || len(a.settings.CloudRevokedLibraries) > 0 || a.bridge.comp.listing || a.bridge.comp.lastListErr != "" {
				t.Fatal("stale refusal applied to current connection")
			}
		})
	}
}

// Bridge listing and binary download must both stop polling and preserve local edits.
func TestCloudAuthBridgeDenial(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	setTestBridgeKey(t, pub)
	for _, op := range []string{"list", "download", "bridge_list", "bridge_install", "packages_list", "package_install"} {
		t.Run(op, func(t *testing.T) {
			srv, d := round2Cloud(t)
			p := newCountProxy(t, d.Base)
			d.Base = p.srv.URL
			dir := t.TempDir()
			cfg := loadSettingsFrom(filepath.Join(dir, "settings.json"))
			cfg.setAutoSyncChoice(true)
			h := newAutoSyncHarness(t, dir, cfg, d, false)
			a := h.a
			a.bridge.post = a.privateCloud.postOverride
			var sha string
			if op == "download" || op == "bridge_install" {
				bin := fakeComponentBinary(1, bridgecomponent.MinBinary)
				preview := stageComponent(t, srv, signedComponentManifest(t, priv, "1.2.0", runtime.GOOS, runtime.GOARCH, "1.0.0", bin, ""), bin)
				sha = preview.SHA256
				if err := a.automationBridgeList(); err != nil {
					t.Fatal(err)
				}
				a.requestBridgeComponentInstall(preview)
			}
			revokeOnlyDevice(t, srv)
			h.read(func(a *app) bool {
				a.scheduleAutoSyncPoll()
				a.triggerAutoSyncDebounced()
				switch op {
				case "list":
					a.listBridgeComponents()
				case "download":
					a.confirmBridgeComponentInstall()
				default:
					err := a.automationCloudAction(automationRequest{Action: op, Args: map[string]any{"sha256": sha, "id": "test"}})
					if !errors.Is(err, cloud.ErrUnauthorized) {
						t.Errorf("expected device refusal, got %v", err)
					}
				}
				return true
			})
			h.wait("bridge reply", func(a *app) bool { return !a.bridge.comp.listing && !a.bridge.comp.downloading })
			before := p.total()
			h.read(func(a *app) bool {
				a.changeLibrary(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("kept")}})
				return true
			})
			h.wait("local edit", func(a *app) bool { return len(a.localLikes()) == 1 })
			h.read(func(a *app) bool {
				s := &a.privateCloud
				if !s.revoked || s.canUpload() || s.autoSyncTimer != nil || s.autoPullTimer != nil || s.autoSyncQueued || !a.settings.CloudAutoSync || !slices.Contains(loadSettingsFrom(cfg.path).CloudRevokedLibraries, d.Library) || p.total() != before {
					t.Error("denial did not persist, disable automatic work or preserve choice")
				}
				return true
			})
		})
	}
}

// Manual reload must remember a preview refusal and never re-enable that credential.
func TestCloudAuthManualReload(t *testing.T) {
	srv, d := round2Cloud(t)
	revokeOnlyDevice(t, srv)
	p := newCountProxy(t, d.Base)
	d.Base = p.srv.URL
	dir := t.TempDir()
	if err := saveProtectedDevice(dir, d); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		a := newTestApp()
		a.settings = loadSettingsFrom(filepath.Join(dir, "settings.json"))
		a.settings.CloudBoundLibraries = []string{d.Library}
		a.settings.setAutoSyncChoice(true)
		q := make(chan func(), 1)
		a.privateCloud.postOverride = func(f func()) { q <- f }
		a.loadCloudDevice(dir)
		takeCloudReply(t, q)()
		s := &a.privateCloud
		if s.device != d || !s.revoked || s.canUpload() || s.autoPullTimer != nil || !slices.Contains(loadSettingsFrom(a.settings.path).CloudRevokedLibraries, d.Library) || p.syncs() != 1 {
			t.Fatal("manual reload lost a known refusal or repeated a request")
		}
	}
}

// An expired invite, a transport failure and an untrusted signer leave the current device usable.
func TestCloudAuthUnaffected(t *testing.T) {
	srv, d := round2Cloud(t)
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	setTestBridgeKey(t, pub)
	p := newSwitchProxy(t, d.Base)
	d.Base = p.srv.URL
	h := newBridgeComponentHarness(t, d)
	a := h.a
	link, _ := srv.Invite()
	_ = round2bPair(t, srv)
	if err := a.automationCloudAction(automationRequest{Action: "cloud_pair", Args: map[string]any{"invite": link}}); !errors.Is(err, cloud.ErrUnauthorized) {
		t.Fatalf("expected expired invitation, got %v", err)
	}
	p.offline.Store(true)
	h.list()
	if a.bridge.comp.lastListErr == "" {
		t.Fatal("missing network failure")
	}
	p.offline.Store(false)
	bin := fakeComponentBinary(3, bridgecomponent.MinBinary)
	stageComponent(t, srv, signedComponentManifest(t, other, "1.2.0", runtime.GOOS, runtime.GOARCH, "1.0.0", bin, ""), bin)
	h.list()
	if a.bridge.comp.rejected != 1 || a.privateCloud.device != d || !a.privateCloud.canUpload() || len(a.settings.CloudRevokedLibraries) > 0 {
		t.Fatal("non-device error revoked valid credential")
	}
	if _, err := d.Exchange(t.Context(), cloud.Batch{}); err != nil {
		t.Fatal(err)
	}
}

// A manifest refusal after the main exchange must not be reported as legacy fallback.
func TestCloudAuthManifest(t *testing.T) {
	_, d := round2Cloud(t)
	p := newSwitchProxy(t, d.Base)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/extras" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		p.srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	d.Base = server.URL
	dir := t.TempDir()
	cfg := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	cfg.setAutoSyncChoice(true)
	h := newAutoSyncHarness(t, dir, cfg, d, true)
	h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
	h.wait("manifest", func(a *app) bool { return !a.privateCloud.busy })
	if !h.a.privateCloud.revoked || !h.a.privateCloud.pendingBind || h.a.privateCloud.autoPullTimer != nil || h.a.playlistImport.syncNotice != "" {
		t.Fatal("denied manifest enabled automatic sync or legacy fallback")
	}
}
