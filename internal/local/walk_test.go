package local

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCanceledPathsAndMetadataReads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.WAV")
	writeFile(t, path, wavOf())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := contextReaderAt{ctx, bytes.NewReader([]byte("RIFF"))}
	var data [2]byte
	if _, err := reader.ReadAt(data[:], 0); err != nil || string(data[:]) != "RI" {
		t.Fatal("failed first read", err)
	}
	cancel()
	if n, err := reader.ReadAt(data[:], 2); n != 0 || !errors.Is(err, context.Canceled) || string(data[:]) != "RI" {
		t.Fatalf("read after cancellation: %d %q %v", n, data, err)
	}
	if paths, err := PathsContext(ctx, dir, nil); paths != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled listing published paths", paths, err)
	}
	if song, err := ReadContext(ctx, path); song != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled read published a song", song, err)
	}
}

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
