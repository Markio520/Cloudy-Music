package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalMusicCredentialsProtected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom-sources.json")
	login := libraryLogin{Type: "webdav", Endpoint: "https://example.invalid/dav", Username: "listener", Password: "test-only-local-music-password"}
	if err := writeLibraryLogins(path, []libraryLogin{login}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(loginFile(path))
	if err != nil || bytes.Contains(raw, []byte(login.Password)) {
		t.Fatal("credential storage failed")
	}
	restored, err := readLibraryLogins(path)
	if err != nil || len(restored) != 1 || restored[0] != login {
		t.Fatal("credential round trip")
	}
	t.Setenv(loginEnv, "[]")
	if err := setLogins(restored, "[]"); err != nil {
		t.Fatal(err)
	}
	for _, v := range childEnvironment() {
		if strings.HasPrefix(v, loginEnv+"=") {
			t.Fatal("credentials inherited by child")
		}
	}
}
