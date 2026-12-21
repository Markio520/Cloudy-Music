// Package history manages local play history (history.json), per-account
// listening ledgers (weekly JSON partitions and NDJSON helpers), and
// listening report aggregation without any desktop UI framework dependency.
package history

import (
	"os"
	"path/filepath"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
)

// writeFileAtomic writes b to path through a unique sibling temporary file,
// synced and atomically renamed over path once complete.
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return atomicfile.WriteFile(path, b, perm)
}
