package main

import (
	"errors"

	"golang.org/x/sys/windows"
)

func sharingViolation(err error) bool { return errors.Is(err, windows.ERROR_SHARING_VIOLATION) }

// Unlike os.Rename, MoveFile never replaces an existing destination.
func publishNew(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFile(src, dst)
}
