package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useDiagLog opens the log in a directory of the test's, and closes it
// after.
func useDiagLog(t *testing.T) string {
	dir := t.TempDir()
	Start(dir)
	t.Cleanup(func() {
		diag.mu.Lock()
		diag.f.Close()
		diag.f, diag.path, diag.size = nil, "", 0
		diag.mu.Unlock()
	})
	return filepath.Join(dir, "library.log")
}

// Past its size, the log moves aside and starts again, keeping one before.
func TestDiagLogRotates(t *testing.T) {
	path := useDiagLog(t)
	line := strings.Repeat("x", 1000)
	for range diagMax/1000 + 10 {
		Note("%s", line)
	}
	old, err := os.Stat(path + ".1")
	if err != nil {
		t.Fatal(err)
	}
	cur, _ := os.Stat(path)
	if old.Size() <= diagMax || cur.Size() >= diagMax {
		t.Errorf("sizes after rotating: %d and %d", old.Size(), cur.Size())
	}
}
