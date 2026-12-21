// Package history manages local play history (history.json), per-account
// listening ledgers (weekly JSON partitions and NDJSON helpers), and
// listening report aggregation without any desktop UI framework dependency.
package history

import (
	"os"
	"path/filepath"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
)

// writeFileAtomic writes b to path through a sibling temporary file, renamed
// over path once complete so partial writes never replace an intact file.
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	part := path + ".part"
	if err := os.WriteFile(part, b, perm); err != nil {
		os.Remove(part)
		return err
	}
	if err := atomicfile.Replace(part, path); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}
