// Package atomicfile publishes completed files without a copy fallback.
package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// WriteFile writes data to path atomically via a unique sibling temporary file
// created in the destination directory: CreateTemp -> Write -> Chmod -> Sync ->
// Close -> Replace.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".atomic-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if perm != 0 {
		if err := f.Chmod(perm); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := Replace(tmp, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Replace renames a closed temporary file over a sibling destination. On Windows a file open elsewhere,
// being read, cannot be replaced until it is let go, so for half a second
// it tries again, waiting longer each time (#320).
func Replace(from, to string) error {
	err := os.Rename(from, to)
	for wait := time.Millisecond; err != nil && renameBusy(err) && wait < 512*time.Millisecond; wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

// renameBusy is whether a rename failed only for another handle on the file:
// access denied, sharing/lock violation, or user-mapped file on Windows.
func renameBusy(err error) bool {
	const (
		sharingViolation = syscall.Errno(32)   // ERROR_SHARING_VIOLATION
		lockViolation    = syscall.Errno(33)   // ERROR_LOCK_VIOLATION
		userMappedFile   = syscall.Errno(1224) // ERROR_USER_MAPPED_FILE
	)
	return runtime.GOOS == "windows" && (errors.Is(err, fs.ErrPermission) ||
		errors.Is(err, sharingViolation) ||
		errors.Is(err, lockViolation) ||
		errors.Is(err, userMappedFile))
}
