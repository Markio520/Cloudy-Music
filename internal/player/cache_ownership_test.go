package player

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCachePreservesForeignAudio(t *testing.T) {
	for _, op := range []string{"clear", "move", "limit"} {
		t.Run(op, func(t *testing.T) {
			dir := t.TempDir()
			c := NewCache(dir, 1<<20)
			keep := []string{"recording.wav", "recording.json", "album.flac", "draft.part", "4-live.mp3", "04-lossless.flac", "song-hires.wav"}
			past := time.Now().Add(-2 * time.Hour)
			for _, name := range append(keep, "4-hires.flac", "4-hires.json") {
				p := filepath.Join(dir, name)
				if err := os.WriteFile(p, []byte("mine"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(p, past, past); err != nil {
					t.Fatal(err)
				}
			}
			switch op {
			case "clear":
				c.Clear()
			case "move":
				c.SetDir(t.TempDir())
			case "limit":
				c.SetLimit(0)
			}
			for _, name := range keep {
				if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != "mine" {
					t.Errorf("changed %s", name)
				}
			}
			for _, name := range []string{"4-hires.flac", "4-hires.json"} {
				if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Errorf("kept %s", name)
				}
			}
		})
	}
}

func TestCacheMoveLeavesNonDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "songs")
	if err := os.WriteFile(path, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	NewCache(path, 1024).SetDir(t.TempDir())
	if b, err := os.ReadFile(path); err != nil || string(b) != "mine" {
		t.Fatal("cache path was a separate file", err)
	}
}

func TestCachePartialCleanupUsesLiteralDirectory(t *testing.T) {
	root := t.TempDir()
	dir, sibling := filepath.Join(root, "[a]"), filepath.Join(root, "a")
	past := time.Now().Add(-2 * time.Hour)
	for _, folder := range []string{dir, sibling} {
		if err := os.Mkdir(folder, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"cloudy-music-cache-123.part", "cloudy-music-cache-note.part", "123.part"} {
			path := filepath.Join(folder, name)
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, past, past); err != nil {
				t.Fatal(err)
			}
		}
	}
	dropParts(dir, time.Hour)
	for _, folder := range []string{dir, sibling} {
		files, err := os.ReadDir(folder)
		if err != nil || folder == dir && len(files) != 2 || folder == sibling && len(files) != 3 {
			t.Fatal("unexpected cleanup", folder, files, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "cloudy-music-cache-123.part")); !os.IsNotExist(err) {
		t.Fatal("owned spool stayed")
	}
}
