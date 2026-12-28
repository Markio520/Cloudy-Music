package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/cover"
)

func TestArtworkPoolPreservesForeignFiles(t *testing.T) {
	for _, mode := range []string{"prune", "move", "clear"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			d := &artDisk{dir: dir, limit: 1 << 20, size: -1}
			url := "https://fixture.invalid/cover"
			d.write(url, testPNG(t))
			cache := d.path(dir, url)
			bucket := filepath.Dir(cache)
			other := []string{filepath.Join(dir, "notes.part"), filepath.Join(dir, "recording.wav"),
				filepath.Join(bucket, "demo.flac"), filepath.Join(bucket, "draft.part"),
				filepath.Join(bucket, "nested", filepath.Base(cache)), filepath.Join(bucket, strings.Repeat("0", 40))}
			past := time.Now().Add(-time.Hour)
			for _, path := range other {
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("mine"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, past, past); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "prune":
				d.SetLimit(0)
			case "move":
				d.SetDir(t.TempDir())
			case "clear":
				d.Clear()
			}
			if _, err := os.Stat(cache); !os.IsNotExist(err) {
				t.Fatal("kept cache entry", err)
			}
			for _, path := range other {
				if b, err := os.ReadFile(path); err != nil || string(b) != "mine" {
					t.Errorf("changed %s", path)
				}
			}
		})
	}
}

func TestArtworkPoolCorruptEntryRetriesProvider(t *testing.T) {
	d := &artDisk{dir: t.TempDir(), limit: 1 << 20, size: -1}
	url := "https://fixture.invalid/recovery"
	d.write(url, []byte("damaged"))
	prev := cover.Remote
	defer func() { cover.Remote = prev }()
	calls := 0
	pic := testPNG(t)
	cover.Remote = func(key string, _ int64) ([]byte, error) {
		if key != url {
			t.Fatal("unexpected request", key)
		}
		calls++
		return pic, nil
	}
	for range 2 {
		if _, err := loadArtVia(d, url, false); err != nil {
			t.Fatal(err)
		}
	}
	if b, ok := d.read(url); !ok || !bytes.Equal(b, pic) || calls != 1 {
		t.Fatal("cache not repaired", calls)
	}
}
