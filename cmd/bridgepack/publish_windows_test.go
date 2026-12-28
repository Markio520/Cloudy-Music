package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestPublicationDuringWindowsSharingViolation(t *testing.T) {
	for _, same := range []bool{true, false} {
		name := "same"
		if !same {
			name = "different"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "fixture")
			if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
				t.Fatal(err)
			}
			p, err := windows.UTF16PtrFromString(path)
			if err != nil {
				t.Fatal(err)
			}
			h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
			if err != nil {
				t.Fatal(err)
			}
			closed := make(chan error, 1)
			time.AfterFunc(15*time.Millisecond, func() { closed <- windows.CloseHandle(h) })
			want := "first"
			if !same {
				want = "other"
			}
			err = publish(path, []byte(want))
			if closeErr := <-closed; closeErr != nil {
				t.Fatal(closeErr)
			}
			if (err == nil) != same || errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
				t.Errorf("same=%t result=%v", same, err)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != "first" {
				t.Fatalf("changed target: %q %v", got, err)
			}
		})
	}
}
