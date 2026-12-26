//go:build darwin && !ios

package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDarwinLibraryWatch(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "专辑 #1")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	ready := make(chan func(), 1)
	changed, lost := make(chan struct{}, 1), make(chan struct{}, 1)
	go func() {
		ready <- watchFolder(dir, func() {
			select {
			case changed <- struct{}{}:
			default:
			}
		}, func() { lost <- struct{}{} })
	}()
	stop := <-ready
	if stop == nil {
		t.Fatal("FSEvents registration failed")
	}
	defer stop()
	if err := os.WriteFile(filepath.Join(sub, "曲目.flac"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("missing recursive update")
	}
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(dir+"-moved", dir); err != nil {
			t.Error(err)
		}
	})
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Fatal("missing root loss notification")
	}
	stop()
}
