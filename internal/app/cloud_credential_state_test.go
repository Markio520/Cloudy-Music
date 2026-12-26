package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func TestLocalDisconnectRequiresCredentialRemoval(t *testing.T) {
	a := newTestApp()
	s := &a.privateCloud
	d := cloud.Device{Base: "http://127.0.0.1:8080", Library: "example", Token: "synthetic-token"}
	s.device = d
	dir := t.TempDir()
	blocked := filepath.Join(dir, syncclient.ProtectedDeviceFile)
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocked, "fixture")
	if err := os.WriteFile(path, []byte("busy"), 0600); err != nil {
		t.Fatal(err)
	}
	a.disconnectLocalDevice(dir)
	if s.device != d || !strings.Contains(s.lastError, "连接已保留") {
		t.Fatal("disconnect hid an authorization that would return on restart")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a.disconnectLocalDevice(dir)
	if s.device.Token != "" || s.lastError != "" || s.gen == 0 {
		t.Fatal("successful retry did not invalidate the previous connection")
	}
}

func TestDelayedCredentialLoadRequiresSameLibraryAndOptIn(t *testing.T) {
	a := newTestApp()
	d := cloud.Device{Base: "http://127.0.0.1:8080", Library: "example", Token: "synthetic-token"}
	a.settings.CloudBoundLibraries = []string{d.Library}
	a.settings.setAutoSyncChoice(false)
	a.resumeCloudDevice(d, true, nil)
	if a.privateCloud.device.Token != "" {
		t.Fatal("connected after opt-out")
	}
	a.settings.setAutoSyncChoice(true)
	a.library.scopeLibrary = "different"
	a.resumeCloudDevice(d, true, nil)
	if a.privateCloud.device.Token != "" {
		t.Fatal("connected a different library")
	}
	a.library.scopeLibrary = d.Library
	a.resumeCloudDevice(d, false, syncclient.ErrKeyringUnavailable)
	if a.privateCloud.device.Token != "" || !strings.Contains(a.privateCloud.lastError, "密钥环") {
		t.Fatal("locked keyring must not auto-connect or suggest pairing again")
	}
}
