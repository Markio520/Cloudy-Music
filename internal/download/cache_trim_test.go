package download

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrimMapLRUAndKeep(t *testing.T) {
	now := time.Now()
	seen := map[string]time.Time{
		"oldest": now.Add(-3 * time.Minute),
		"pinned": now.Add(-4 * time.Minute),
		"mid":    now.Add(-2 * time.Minute),
		"newest": now.Add(-1 * time.Minute),
	}
	m := map[string]int{"oldest": 1, "pinned": 2, "mid": 3, "newest": 4}

	TrimMap(m, 2, func(k string) time.Time { return seen[k] }, func(k string, _ int) bool {
		return k == "pinned"
	})
	if len(m) != 2 {
		t.Fatalf("len(m) = %d, want 2", len(m))
	}
	if _, ok := m["pinned"]; !ok {
		t.Fatal("pinned entry should be kept")
	}
	if _, ok := m["newest"]; !ok {
		t.Fatal("newest entry should be kept")
	}
	if _, ok := m["oldest"]; ok {
		t.Fatal("oldest entry should be evicted")
	}
}

func TestTrimHistory(t *testing.T) {
	got := TrimHistory([]int{1, 2, 3, 4, 5}, 3)
	if len(got) != 3 || got[0] != 3 || got[2] != 5 {
		t.Fatalf("TrimHistory = %v, want [3 4 5]", got)
	}
}

func TestTrimDirLRUEviction(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()

	write := func(name string, size int, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
		return p
	}

	pPinned := write("pinned.bin", 100, 5*time.Minute)
	pOld := write("old.bin", 100, 4*time.Minute)
	pMid := write("mid.bin", 100, 2*time.Minute)
	pNew := write("new.bin", 100, 1*time.Minute)

	removed, freed, err := TrimDir(dir, 200, func(path string) bool {
		return path == pPinned
	})
	if err != nil {
		t.Fatalf("TrimDir failed: %v", err)
	}
	if removed != 2 || freed != 200 {
		t.Fatalf("TrimDir = (removed=%d, freed=%d), want (2, 200)", removed, freed)
	}
	if _, err := os.Stat(pPinned); err != nil {
		t.Fatal("pinned file should remain")
	}
	if _, err := os.Stat(pNew); err != nil {
		t.Fatal("newest file should remain")
	}
	if _, err := os.Stat(pOld); !os.IsNotExist(err) {
		t.Fatal("old file should be removed")
	}
	if _, err := os.Stat(pMid); !os.IsNotExist(err) {
		t.Fatal("mid file should be removed")
	}

	// Missing directory should be a no-op.
	r, f, err := TrimDir(filepath.Join(dir, "does-not-exist"), 100, nil)
	if err != nil || r != 0 || f != 0 {
		t.Fatalf("TrimDir(missing) = (%d, %d, %v), want (0, 0, nil)", r, f, err)
	}
}
