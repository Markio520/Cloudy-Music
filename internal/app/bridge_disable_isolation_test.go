package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Disabling the local bridge component only clears the component settings and
// stops the managed process: local files, a direct HTTP source and the paired
// private cloud library stay exactly as they were.
func TestBridgeDisabledLeavesLocalFilesDirectHTTPAndPrivateLibraryAlone(t *testing.T) {
	_, dev := round2Cloud(t)
	h := newBridgeComponentHarness(t, dev)
	a := h.a

	local := filepath.Join(t.TempDir(), "kept.wav")
	if err := os.WriteFile(local, []byte("RIFF-local"), 0o600); err != nil {
		t.Fatal(err)
	}
	liked := model.Track{ID: 71, Name: "Kept Local", LocalPath: local, SourceID: "local", SourceKey: local}
	listed := model.Playlist{ID: 72, Name: "Kept List", Tracks: []model.Track{liked}}
	h.with(func(a *app) {
		a.library.likes = model.Playlist{ID: likedCollection, Name: "我喜欢的音乐", Tracks: []model.Track{liked}}
		a.library.lists = []model.Playlist{listed}
		a.sources.config = customsource.Config{Enabled: true, Sources: []customsource.SourceConfig{{
			Type: "http", Name: "Direct HTTP", Enabled: true, Endpoint: "http://127.0.0.1:19999/resolve",
		}}}
		a.settings.CloudAutoSync = true
		a.settings.CloudAutoSyncChoice = "on"
		a.settings.CloudBoundLibraries = []string{dev.Library}
		a.settings.BridgePath = filepath.Join(a.privateCloud.dataDirOverride, "bridge", "components", "cloudy-sources-bridge-1.3.0-windows-amd64.exe")
		a.settings.BridgeSHA256 = "abc"
		a.settings.BridgeComponentVersion = "1.3.0"
		a.settings.BridgeAutoStart = true
		a.privateCloud.pendingBind = false
	})
	if !a.privateCloud.canUpload() {
		t.Fatal("test setup: the private cloud should be uploadable before disabling the bridge")
	}

	h.with(func(a *app) { a.disableBridgeComponent() })

	h.with(func(a *app) {
		if a.bridge.comp.message != "已停用桥接组件" {
			t.Fatalf("disable message: %q", a.bridge.comp.message)
		}
		if a.settings.BridgePath != "" || a.settings.BridgeSHA256 != "" || a.settings.BridgeComponentVersion != "" || a.settings.BridgeAutoStart {
			t.Fatalf("bridge settings not cleared: %+v", a.settings)
		}
		// Local files and playlists are untouched.
		if len(a.localLikes()) != 1 || a.localLikes()[0].Name != "Kept Local" || a.localLikes()[0].LocalPath != local {
			t.Fatalf("likes changed: %+v", a.localLikes())
		}
		if len(a.localPlaylists()) != 1 || a.localPlaylists()[0].Name != "Kept List" || len(a.localPlaylists()[0].Tracks) != 1 {
			t.Fatalf("playlists changed: %+v", a.localPlaylists())
		}
		if _, err := os.Stat(local); err != nil {
			t.Fatalf("local file touched: %v", err)
		}
		// The direct HTTP source is still configured and enabled.
		cfg := a.sources.runtimeConfig()
		if len(cfg.Sources) != 1 || cfg.Sources[0].Name != "Direct HTTP" || !cfg.Sources[0].Enabled {
			t.Fatalf("direct HTTP source changed: %+v", cfg.Sources)
		}
		// The private cloud binding and auto sync are untouched.
		if a.privateCloud.device.Token != dev.Token || a.privateCloud.device.Library != dev.Library || !a.privateCloud.canUpload() {
			t.Fatalf("private cloud binding changed: %+v", a.privateCloud.device)
		}
		if !a.settings.CloudAutoSync || a.settings.autoSyncChoice() != "on" || len(a.settings.CloudBoundLibraries) != 1 {
			t.Fatalf("auto sync choice changed: %v %q %v", a.settings.CloudAutoSync, a.settings.autoSyncChoice(), a.settings.CloudBoundLibraries)
		}
	})
}
