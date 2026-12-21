package atomicfile

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"
)

func TestWriteFileCreatesAndReplacesWithoutTempResidue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	if err := WriteFile(path, []byte("first"), 0o600); err != nil {
		t.Fatalf("first WriteFile: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first" {
		t.Fatalf("got %q, want first", got)
	}

	if err := WriteFile(path, []byte("second-version"), 0o600); err != nil {
		t.Fatalf("second WriteFile: %v", err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "second-version" {
		t.Fatalf("got %q, want second-version", got)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("unexpected temp residue: %v", entries)
	}
}

func TestWriteFileConcurrentWritersDoNotCollide(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "concurrent.dat")

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			payload := bytes.Repeat([]byte{byte('a' + i)}, 4096)
			if err := WriteFile(path, payload, 0o600); err != nil {
				errs <- fmt.Errorf("writer %d: %w", i, err)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4096 {
		t.Fatalf("corrupted length %d", len(got))
	}
	for _, b := range got {
		if b != got[0] {
			t.Fatal("torn write detected across concurrent writers")
		}
	}
}

func TestRenameBusyWindowsErrors(t *testing.T) {
	want := runtime.GOOS == "windows"
	for _, err := range []error{
		fs.ErrPermission,
		syscall.Errno(32),
		syscall.Errno(33),
		syscall.Errno(1224),
	} {
		if got := renameBusy(err); got != want {
			t.Errorf("renameBusy(%v) = %v, want %v", err, got, want)
		}
	}
	if renameBusy(fs.ErrNotExist) {
		t.Error("renameBusy(ErrNotExist) must be false")
	}
}
