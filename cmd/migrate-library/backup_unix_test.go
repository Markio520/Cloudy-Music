//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// R4-SYN-07：备份写到一半时，正式文件名还不能出现。
func TestBackupNameAppearsOnlyWhenComplete(t *testing.T) {
	dir := t.TempDir()
	source, backup := filepath.Join(dir, "source"), filepath.Join(dir, "library.backup.sqlite")
	if err := syscall.Mkfifo(source, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() { done <- saveBackup(source, backup) }()
	w, err := os.OpenFile(source, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("half")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Errorf("half a backup already has its name: %v", err)
	}
	if _, err := w.Write([]byte(" and half")); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(backup); err != nil || string(b) != "half and half" {
		t.Fatalf("%q %v", b, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".migrate-library-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
