package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A file created immediately on return must not fall between enumeration
// and the first Windows directory notification.
func TestLibraryWatchArmedBeforeReturn(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 3; i++ {
		events := make(chan struct{}, 1)
		stop := watchFolder(dir, func() {
			select {
			case events <- struct{}{}:
			default:
			}
		})
		if stop == nil {
			t.Fatal("watch registration failed")
		}
		t.Cleanup(stop)
		if err := os.WriteFile(filepath.Join(dir, string(rune('A'+i))+".flac"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		select {
		case <-events:
		case <-time.After(3 * time.Second):
			t.Fatal("missed first event")
		}
		stop()
		stop()
	}
}
