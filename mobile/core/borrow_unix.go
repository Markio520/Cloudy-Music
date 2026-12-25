//go:build unix

package core

import (
	"errors"
	"os"
	"syscall"
)

// borrowFile opens fd a second time, so that closing ours leaves it open.
func borrowFile(fd int) (*os.File, int64, error) {
	own, err := syscall.Dup(fd)
	if err != nil {
		return nil, 0, err
	}
	f := os.NewFile(uintptr(own), "track")
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("not a regular file")
	}
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}
