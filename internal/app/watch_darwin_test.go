//go:build darwin && !ios

package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestMacFileHintLifecycle(t *testing.T) {
	hint := mygo.FileEvent{Op: mygo.FileHint, Path: "曲库 #1"}
	root := mygo.FileEvent{Op: mygo.FileRemove, Path: "."}
	for _, tc := range []struct {
		name   string
		events []mygo.FileEvent
		err    error
		cancel bool
		want   string
	}{
		{"rename", []mygo.FileEvent{hint, root, root}, nil, false, "CLC"},
		{"unmounted", nil, io.EOF, false, "CLC"},
		{"denied", nil, os.ErrPermission, false, "CLC"},
		{"superseded", []mygo.FileEvent{root}, io.EOF, true, "C"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var got string
			calls := 0
			next := func(context.Context) ([]mygo.FileEvent, error) {
				calls++
				switch calls {
				case 1:
					return nil, nil
				case 2:
					return []mygo.FileEvent{hint, hint}, nil
				case 3:
					if tc.cancel {
						cancel()
					}
					return tc.events, tc.err
				default:
					t.Fatal("read after end of subscription")
					return nil, io.EOF
				}
			}
			consumeMacFileHints(ctx, next, func() { got += "C" }, func() { got += "L" })
			if got != tc.want || calls != 3 {
				t.Fatalf("callbacks %q, reads %d", got, calls)
			}
		})
	}
}

func TestDarwinLibraryWatch(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "专辑 #1")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	ready := make(chan func(), 1)
	changed, lost := make(chan struct{}, 1), make(chan struct{}, 1)
	go func() {
		ready <- watchFolder(dir, func() {
			select {
			case changed <- struct{}{}:
			default:
			}
		}, func() { lost <- struct{}{} })
	}()
	stop := <-ready
	if stop == nil {
		t.Fatal("FSEvents registration failed")
	}
	defer stop()
	if err := os.WriteFile(filepath.Join(sub, "曲目.flac"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("missing recursive update")
	}
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(dir+"-moved", dir); err != nil {
			t.Error(err)
		}
	})
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Fatal("missing root loss notification")
	}
	stop()
}
