package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestIsolatedCloudDiscoveryDoesNotReadHostOverride(t *testing.T) {
	base, profile := t.TempDir(), t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	t.Setenv("CLOUDY_MCP_PROFILE", profile)
	root := filepath.Join(base, "Cloudy Server")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "location.json"), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(profile, "Cloudy Server", "data")
	if got, ok := defaultCloudServerDir(); !ok || got != want {
		t.Fatalf("discovery escaped the isolated profile: %s %t", got, ok)
	}
	if s := probeLocalCloudServer(); s.online || s.dir != "" {
		t.Fatal("a fresh profile found a host service")
	}
	t.Setenv("CLOUDY_MCP_PROFILE", "relative")
	if _, ok := defaultCloudServerDir(); ok {
		t.Fatal("invalid isolated path fell back to the host")
	}
}

func TestLocalPreviewCannotSelectOrdinaryMember(t *testing.T) {
	users := []cloud.User{{ID: "regular"}, {ID: "old", Admin: true, Disabled: true}}
	if id := localAdminID(users); id != "" {
		t.Fatalf("offered a different account: %s", id)
	}
	if id := localAdminID(append(users, cloud.User{ID: "admin", Admin: true})); id != "admin" {
		t.Fatal(id)
	}
}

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
