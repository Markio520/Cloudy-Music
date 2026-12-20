package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestLocalServerPreviewUsesDiscoveredAddress(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	dir := filepath.Join(root, "Cloudy Server", "data")
	srv, err := cloud.StartWithOptions(cloud.Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open = true
	a.settingsView.tab = settingsHome
	a.privateCloud.dataDirOverride = t.TempDir()
	a.privateCloud.requestLocalPreview = true
	replies := make(chan func(), 4)
	a.privateCloud.postOverride = func(fn func()) { replies <- fn }
	a.ensureLocalServerChecked()
	for range 2 {
		select {
		case fn := <-replies:
			fn()
		case <-time.After(6 * time.Second):
			t.Fatal("local discovery or pairing timed out")
		}
	}
	s := &a.privateCloud
	if !s.pendingBind || s.canUpload() || s.device.Base != srv.Base || s.device.Library != srv.Library || s.restore == nil {
		t.Fatal("wrong preview or premature upload", s.lastError)
	}
	if _, err := os.Stat(filepath.Join(s.dataDirOverride, protectedDeviceFile)); !os.IsNotExist(err) {
		t.Fatal("preview persisted device authorization")
	}
}
