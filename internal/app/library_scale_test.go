package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Use separate names, never link a tracked file or personal library.
// Each group fits below NTFS's per-file hard link limit.
func BenchmarkLibrary5000(b *testing.B) {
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
