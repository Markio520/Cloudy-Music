package download

import (
	"os"
	"path/filepath"
	"slices"
	"time"
)

// TrimHistory keeps at most maxLen most-recent entries in history.
func TrimHistory[T any](history []T, maxLen int) []T {
	if maxLen <= 0 {
		return history[:0]
	}
	if n := len(history) - maxLen; n > 0 {
		history = append(history[:0], history[n:]...)
	}
	return history
}

// TrimMap evicts entries from m until len(m) <= limit, dropping oldest entries
// first according to seen(k) while skipping any entry where keep(k, v) is true.
func TrimMap[K comparable, V any](m map[K]V, limit int, seen func(K) time.Time, keep func(K, V) bool) {
	if len(m) <= limit {
		return
	}
	type entry struct {
		k K
		t time.Time
	}
	var drop []entry
	for k, v := range m {
		if keep == nil || !keep(k, v) {
			drop = append(drop, entry{k: k, t: seen(k)})
		}
	}
	// Oldest first; zero time (never shown) counts as oldest.
	slices.SortFunc(drop, func(x, y entry) int { return x.t.Compare(y.t) })
	for _, e := range drop {
		if len(m) <= limit {
			break
		}
		delete(m, e.k)
	}
}

// TrimDir trims regular files inside dir (non-recursively) by removing the
// oldest files (by modification time) until the total size of remaining files
// is at most maxBytes. Files for which keep(path) returns true are preserved.
// A missing directory is treated as empty and returns (0, 0, nil).
func TrimDir(dir string, maxBytes int64, keep func(path string) bool) (removed int, freedBytes int64, err error) {
	if maxBytes < 0 {
		maxBytes = 0
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	type fileEntry struct {
		path    string
		size    int64
		modTime time.Time
		kept    bool
	}
	var files []fileEntry
	var total int64
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		info, statErr := de.Info()
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		p := filepath.Join(dir, de.Name())
		sz := info.Size()
		total += sz
		files = append(files, fileEntry{
			path:    p,
			size:    sz,
			modTime: info.ModTime(),
			kept:    keep != nil && keep(p),
		})
	}
	if total <= maxBytes {
		return 0, 0, nil
	}
	slices.SortFunc(files, func(a, b fileEntry) int {
		if c := a.modTime.Compare(b.modTime); c != 0 {
			return c
		}
		if a.path < b.path {
			return -1
		}
		if a.path > b.path {
			return 1
		}
		return 0
	})
	for _, f := range files {
		if total <= maxBytes {
			break
		}
		if f.kept {
			continue
		}
		if rmErr := os.Remove(f.path); rmErr != nil && !os.IsNotExist(rmErr) {
			return removed, freedBytes, rmErr
		}
		total -= f.size
		freedBytes += f.size
		removed++
	}
	return removed, freedBytes, nil
}
