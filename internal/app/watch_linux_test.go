//go:build linux && !android

package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLinuxLibraryWatch(t *testing.T) {
	base := t.TempDir()
	dir, incoming := filepath.Join(base, "曲库 #1"), filepath.Join(base, "incoming")
	for _, path := range []string{filepath.Join(dir, "disc"), filepath.Join(incoming, "sub")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	changes := make(chan struct{}, 8)
	lost := make(chan struct{}, 1)
	stop := watchFolder(dir, func() {
		select {
		case changes <- struct{}{}:
		default:
		}
	}, func() { lost <- struct{}{} })
	if stop == nil {
		t.Fatal("inotify registration failed")
	}
	t.Cleanup(stop)
	write := func(path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	await := func() {
		t.Helper()
		select {
		case <-changes:
		case <-lost:
			t.Fatal("watch unexpectedly lost")
		case <-time.After(3 * time.Second):
			t.Fatal("missing library update")
		}
	}
	write(filepath.Join(dir, "disc", "song.tmp"))
	select {
	case <-changes:
		t.Fatal("temporary file caused rescan")
	case <-time.After(100 * time.Millisecond):
	}
	write(filepath.Join(dir, "disc", "song.FLAC"))
	await()
	album := filepath.Join(dir, "Vol.2")
	if err := os.Rename(incoming, album); err != nil {
		t.Fatal(err)
	}
	await()
	write(filepath.Join(album, "sub", "中文.wav"))
	await()
	stop()
	stop()
	select {
	case <-lost:
		t.Fatal("normal stop reported as lost")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLinuxLibraryWatchRootLost(t *testing.T) {
	dir := t.TempDir()
	lost := make(chan struct{}, 1)
	stop := watchFolder(dir, func() {}, func() { lost <- struct{}{} })
	if stop == nil {
		t.Fatal("inotify registration failed")
	}
	defer stop()
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lost:
	case <-time.After(3 * time.Second):
		t.Fatal("removed root not reported")
	}
	if watchFolder(dir, func() {}, func() {}) != nil {
		t.Fatal("armed watch on missing root")
	}
}
