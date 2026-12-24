//go:build !android

package privatecloud

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdminSecondFactorReset(t *testing.T) {
	dir := t.TempDir()
	digest := HashAdminPassword("pw")
	s := startAuthServer(t, dir, digest)
	b := newBrowser(t, s.admin, "127.0.0.1:1")
	b.login("pw", nil, 303)
	enroll(t, b, "pw")
	// Online: handled by the running server.
	if err := ResetAdminTwoFactor(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.session(); ok {
		t.Fatal("sessions survive reset")
	}
	b.login("pw", nil, 303)
	enroll(t, b, "pw")
	s.Close()
	// Offline.
	if err := ResetAdminTwoFactor(dir); err != nil {
		t.Fatal(err)
	}
	if err := ResetAdminTwoFactor(t.TempDir()); err == nil {
		t.Fatal("wrong directory accepted")
	}
	s = startAuthServer(t, dir, digest)
	defer s.Close()
	b = newBrowser(t, s.admin, "127.0.0.1:1")
	b.login("pw", nil, 303)

	// A damaged state file fails closed and the reset repairs it.
	if err := os.WriteFile(filepath.Join(dir, adminAuthFile), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	b.login("pw", nil, 500)
	if err := ResetAdminTwoFactor(dir); err != nil {
		t.Fatal(err)
	}
	b.login("pw", nil, 303)
}
