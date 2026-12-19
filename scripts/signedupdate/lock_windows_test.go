package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func init() {
	lockUpgradePath = func(t *testing.T, path string) func() {
		t.Helper()
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		// Share reads so integrity verification and delta reconstruction can
		// still succeed. Deny writes and directory replacement until released.
		h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := windows.CloseHandle(h); err != nil {
				t.Error(err)
			}
		}
	}
}

// Exercise the two kinds of failure injection without running an installer.
func TestUpgradeLockFixture(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "fonts")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "cloudyd.exe")
	if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, dir} {
		dst := path + ".moved"
		func() {
			defer lockUpgradePath(t, path)()
			if err := os.Rename(path, dst); err == nil {
				t.Fatal("lock allowed replacement")
			}
		}()
		if err := os.Rename(path, dst); err != nil {
			t.Fatal(err)
		}
	}
}
