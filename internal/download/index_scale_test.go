package download

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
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

func BenchmarkIndexLoad5000(b *testing.B)   { benchmarkIndexLoad(b, 5000) }
func BenchmarkIndexLoad100000(b *testing.B) { benchmarkIndexLoad(b, 100000) }

func benchmarkIndexLoad(b *testing.B, n int) {
	store := Store{Path: filepath.Join(b.TempDir(), "library.json")}
	items := makeIndexItems(n)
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

func TestIndexReserveHint(t *testing.T) {
	const offset = indexLoadSample * 500
	for _, tc := range []struct {
		size, offset int64
		want         int
	}{
		{0, 0, 0}, {-1, offset, 0}, {offset, offset, 0}, {offset - 1, offset, 0},
		{math.MaxInt64, -1, 0}, {math.MaxInt64, 0, 0}, {math.MaxInt64, indexLoadSample - 1, 0},
		{offset + 1, offset, indexLoadSample + 1}, {offset + 500, offset, indexLoadSample + 1},
		{offset + 501, offset, indexLoadSample + 2}, {500 * 50000, offset, 50000},
		{math.MaxInt64, indexLoadSample, 100000}, {math.MaxInt64, math.MaxInt64 - 1, indexLoadSample + 1},
	} {
		if got := indexReserveHint(tc.size, tc.offset); got != tc.want {
			t.Errorf("size=%d offset=%d: got %d want %d", tc.size, tc.offset, got, tc.want)
		}
	}
}

func TestIndexReserveAfterValidPrefix(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "index.json")}
	prefix := makeIndexItems(indexLoadSample)
	if err := store.Save(prefix); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(n int) []Item {
		t.Helper()
		rows, err := store.Load()
		if err != nil || len(rows) != n {
			t.Fatalf("got %d rows, want %d: %v", len(rows), n, err)
		}
		return rows
	}
	if got := cap(check(indexLoadSample)); got != indexLoadSample {
		t.Fatalf("extra reserve at end: %d", got)
	}
	// A large tail of whitespace must not trigger the second reservation
	// just because the decoder has processed enough syntactically valid rows.
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(store.Path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const row = `{"path":"a.flac","track":{"name":"A"}}`
	write("[" + strings.Repeat(row+",", indexLoadSample-1) + strings.Repeat("null,{},", indexLoadSample) + "null]" + strings.Repeat(" ", 4<<20))
	if got := cap(check(indexLoadSample - 1)); got != indexLoadSample {
		t.Fatalf("invalid rows triggered reserve: %d", got)
	}
	start := string(raw[:len(raw)-1])
	write(start + ",null,{}," + row + "]" + strings.Repeat(" ", 1<<20))
	rows := check(indexLoadSample + 1)
	if cap(rows) <= indexLoadSample+1 || cap(rows) > maxIndexReserve {
		t.Fatalf("bad reservation: %d", cap(rows))
	}
	for i, tr := range prefix {
		if rows[i].Path != tr.Path || rows[i].Track.Name != tr.Track.Name {
			t.Fatalf("lost item %d", i)
		}
	}
	if rows[indexLoadSample].Path != "a.flac" || rows[indexLoadSample].Track.Name != "A" {
		t.Fatal("wrong final entry")
	}
	for _, tail := range []string{"," + row, "," + row + "] null", ",42]"} {
		write(start + tail)
		if got, err := store.Load(); err == nil || got != nil {
			t.Fatal("accepted late corruption")
		}
	}
}
