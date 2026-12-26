package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestWalkAudioFilesStopsBetweenEntries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	for _, file := range []string{"A.wav", "B.flac", "C.txt"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	err := WalkAudioFiles(ctx, dir, nil, func(path string, d fs.DirEntry) {
		n++
		if info, err := d.Info(); err != nil || info.Size() != 4 || filepath.Base(path) != d.Name() {
			t.Fatalf("wrong directory entry: %v %v", d, err)
		}
		cancel()
	})
	if n != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("visited %d files after cancellation: %v", n, err)
	}
}
