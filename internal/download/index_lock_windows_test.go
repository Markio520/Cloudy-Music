//go:build windows

package download

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// A reader can permit in-place writes while blocking replacement. An index
// must never fall back to truncating the file that reader has open.
func TestIndexSaveLockedReplacement(t *testing.T) {
	dir := t.TempDir()
	store := Store{Path: filepath.Join(dir, "local-music.json")}
	if err := store.Save(makeIndexItems(3)); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	next := makeIndexItems(1)
	next[0].Path = "replacement.flac"
	checkDirectory := func() {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != filepath.Base(store.Path) {
			t.Errorf("unexpected index directory contents: %v", entries)
		}
	}
	path, err := windows.UTF16PtrFromString(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	func() {
		h, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := windows.CloseHandle(h); err != nil {
				t.Fatal(err)
			}
		}()
		if err := store.Save(next); err == nil {
			t.Error("Save succeeded while the existing index denied delete sharing")
		}
		got, err := os.ReadFile(store.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, got) {
			t.Errorf("locked index changed: before=%d bytes after=%d bytes", len(before), len(got))
		}
		checkDirectory()
	}()
	if err := store.Save(next); err != nil {
		t.Fatalf("retry after releasing the handle: %v", err)
	}
	checkDirectory()
	got, err := store.Load()
	if err != nil || len(got) != 1 || got[0].Path != next[0].Path || got[0].Track.Name != next[0].Track.Name {
		t.Fatalf("replacement was not committed after unlock: rows=%d error=%v", len(got), err)
	}
}
