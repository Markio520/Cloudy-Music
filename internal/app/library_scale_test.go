package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Use separate names, never link a tracked file or personal library.
// Each group fits below NTFS's per-file hard link limit.
func makeScaleLibrary(b *testing.B) (string, string) {
	data, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.flac"))
	if err != nil {
		b.Fatal(err)
	}
	root, art := b.TempDir(), b.TempDir()
	for album := range 20 {
		dir := filepath.Join(root, fmt.Sprintf("专辑 %02d", album))
		if err := os.Mkdir(dir, 0700); err != nil {
			b.Fatal(err)
		}
		master := filepath.Join(dir, "000.flac")
		if err := os.WriteFile(master, data, 0600); err != nil {
			b.Fatal(err)
		}
		for i := 1; i < 250; i++ {
			if err := os.Link(master, filepath.Join(dir, fmt.Sprintf("%03d.flac", i))); err != nil {
				b.Fatal(err)
			}
		}
	}
	return root, art
}

func BenchmarkLibrary5000(b *testing.B) {
	root, art := makeScaleLibrary(b)
	dirs := []string{root, filepath.Join(root, "专辑 01")}
	start := time.Now()
	items, err := scanLibrary(dirs, nil, art, nil)
	if err != nil || len(items) != 5000 {
		b.Fatalf("first scan %d %v", len(items), err)
	}
	seen := map[string]bool{}
	for i := range items {
		if seen[items[i].Path] {
			b.Fatal("duplicated nested path")
		}
		seen[items[i].Path] = true
		items[i].Track.Name = "cached"
	}
	b.Logf("first scan 5000 unique paths, elapsed %v", time.Since(start))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		again, err := scanLibrary(dirs, items, art, nil)
		if err != nil || len(again) != 5000 {
			b.Fatalf("rescan %d %v", len(again), err)
		}
		for j := range again {
			if again[j].Track.Name != "cached" || again[j].Path != items[j].Path {
				b.Fatal("unexpected refresh or ordering change")
			}
		}
	}
}

func BenchmarkDownloads5000(b *testing.B) {
	root, art := makeScaleLibrary(b)
	items, err := scanDownloadFolder(root, nil, art, nil)
	if err != nil || len(items) != 5000 {
		b.Fatalf("first scan %d %v", len(items), err)
	}
	for i := range items {
		items[i].Track.Name = "cached"
		items[i].Track.Artists = []model.Artist{{Name: "演唱者"}}
		items[i].Track.Album.Name = "专辑"
		items[i].Track.Duration = 10000
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		again, err := scanDownloadFolder(root, items, art, nil)
		if err != nil || len(again) != len(items) {
			b.Fatalf("rescan %d %v", len(again), err)
		}
		for j := range again {
			if again[j].Path != items[j].Path || again[j].Track.Name != "cached" {
				b.Fatal("unexpected refresh or ordering change")
			}
		}
	}
}

func TestDownloadScanSameTimestampReplacement(t *testing.T) {
	dir, art := t.TempDir(), t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.flac"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "新歌曲.flac")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	items, err := scanDownloadFolder(dir, nil, art, nil)
	if err != nil || len(items) != 1 {
		t.Fatal(err, len(items))
	}
	original := items[0].ModTime
	items[0].Track.Name = "obsolete"
	items[0].Track.Duration = 10000
	items[0].Track.Artists = []model.Artist{{Name: "旧歌手"}}
	items[0].Track.Album.Name = "旧专辑"
	items[0].Matched = true
	if err = os.WriteFile(path, append(data, 0), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(path, original, original); err != nil {
		t.Fatal(err)
	}
	again, err := scanDownloadFolder(dir, items, art, nil)
	if err != nil || len(again) != 1 {
		t.Fatal(err, len(again))
	}
	if again[0].Size != int64(len(data)+1) || again[0].Track.Name == "obsolete" || again[0].Matched {
		t.Fatal("retained stale match or wrong size after same-timestamp replacement")
	}
	if !items[0].Matched || items[0].Track.Name != "obsolete" || items[0].Size != int64(len(data)) {
		t.Fatal("mutated caller index")
	}
}
