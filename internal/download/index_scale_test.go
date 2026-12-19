package download

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func makeIndexItems(n int) []Item {
	items := make([]Item, n)
	for i := range items {
		items[i] = Item{Track: testTrack(), Path: fmt.Sprintf("D:/Library/曲库/album-%04d/Audio-%06d.flac", i/10, i), Size: 200000, At: time.Unix(1, 0).UTC(), Numbered: true, Keyed: true, Grouped: true}
	}
	return items
}

func TestIndexLateFailurePreservesPreviousFile(t *testing.T) {
	dir := t.TempDir()
	store := Store{Path: filepath.Join(dir, "local-music.json")}
	initial := makeIndexItems(2)
	if err := store.Save(initial); err != nil {
		t.Fatal(err)
	}
	items := makeIndexItems(5000)
	items[len(items)-1].At = time.Date(10001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := store.Save(items); err == nil {
		t.Fatal("accepted invalid timestamp")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("incomplete index left behind", err)
	}
	loaded, err := store.Load()
	if err != nil || len(loaded) != 2 || loaded[1].Path != initial[1].Path {
		t.Fatal("previous index changed", err)
	}
	for _, empty := range [][]Item{nil, {}} {
		if err := store.Save(empty); err != nil {
			t.Fatal(err)
		}
		loaded, err = store.Load()
		if err != nil || len(loaded) != 0 {
			t.Fatal("invalid empty index", err)
		}
	}
}

func BenchmarkIndexSave5000(b *testing.B) {
	store := Store{Path: filepath.Join(b.TempDir(), "local-music.json")}
	items := makeIndexItems(5000)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := store.Save(items); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	loaded, err := store.Load()
	if err != nil || len(loaded) != len(items) {
		b.Fatal(err, len(loaded))
	}
	for i := range loaded {
		if loaded[i].Path != items[i].Path || loaded[i].Track.Name != items[i].Track.Name {
			b.Fatal("round trip mismatch")
		}
	}
	info, err := os.Stat(store.Path)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(info.Size()), "file-bytes")
}

type limitedIndexWriter int

func (w *limitedIndexWriter) Write(b []byte) (int, error) {
	n := min(len(b), int(*w))
	*w -= limitedIndexWriter(n)
	if n < len(b) {
		return n, syscall.ENOSPC
	}
	return n, nil
}

func TestIndexWriteFailures(t *testing.T) {
	for _, tc := range []struct{ count, budget int }{{0, 0}, {1, 10}, {5000, 70000}} {
		w := limitedIndexWriter(tc.budget)
		if err := writeIndex(&w, makeIndexItems(tc.count)); !errors.Is(err, syscall.ENOSPC) {
			t.Fatalf("lost write failure, count %d, error %v", tc.count, err)
		}
	}
}

func BenchmarkIndexLoad5000(b *testing.B) {
	store := Store{Path: filepath.Join(b.TempDir(), "library.json")}
	items := makeIndexItems(5000)
	if err := store.Save(items); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		loaded, err := store.Load()
		if err != nil || len(loaded) != len(items) {
			b.Fatal(err, len(loaded))
		}
		for i := range loaded {
			if loaded[i].Path != items[i].Path || loaded[i].Track.Name != items[i].Track.Name {
				b.Fatal("round trip mismatch")
			}
		}
	}
}

func TestStreamingIndexCompatibility(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "index.json")}
	for _, bad := range []string{"", "[", "[null", "null true", "[] []", "null\n!", "42", "{}", "[{},]", "[null,42]"} {
		if err := os.WriteFile(s.Path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Load(); err == nil || got != nil {
			t.Fatalf("accepted invalid %q", bad)
		}
	}
	if err := os.WriteFile(s.Path, []byte(`[
 {"path":"", "track":{"name":"bad"}},
 {"path":"曲目.flac","track":{"name":"音乐"},"ignored":true},
 null, {}
 ]`), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Load()
	if err != nil || len(rows) != 1 || rows[0].Path != "曲目.flac" || rows[0].Track.Name != "音乐" {
		t.Fatal(rows, err)
	}
}
