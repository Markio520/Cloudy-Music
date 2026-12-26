//go:build linux && !android

package app

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"github.com/Markio520/Cloudy-Music/internal/local"
)

// A single pollable descriptor covers the library tree. Watch directories
// before walking their children, including trees moved into the library.
func watchFolder(dir string, changed, lost func()) func() {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil
	}
	f := os.NewFile(uintptr(fd), "library-inotify")
	raw, err := f.SyscallConn()
	if err != nil {
		f.Close()
		return nil
	}
	dirs := make(map[int]string)
	const mask = unix.IN_CREATE | unix.IN_CLOSE_WRITE | unix.IN_MOVED_FROM | unix.IN_MOVED_TO |
		unix.IN_DELETE | unix.IN_DELETE_SELF | unix.IN_MOVE_SELF | unix.IN_ONLYDIR | unix.IN_DONT_FOLLOW
	add := func(path string) error {
		return filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				if name != root && os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if !d.IsDir() {
				return nil
			}
			var wd int
			var watchErr error
			// Control pins the descriptor while stop may be closing it.
			if err := raw.Control(func(fd uintptr) {
				wd, watchErr = unix.InotifyAddWatch(int(fd), name, mask)
			}); err != nil {
				return err
			}
			if watchErr == nil {
				dirs[wd] = name
			} else if name != root && os.IsNotExist(watchErr) {
				return filepath.SkipDir
			}
			return watchErr
		})
	}
	if err := add(root); err != nil || len(dirs) == 0 {
		f.Close()
		return nil
	}
	remove := func(path string) {
		for wd, name := range dirs {
			if name == path || strings.HasPrefix(name, path+"/") {
				delete(dirs, wd)
				raw.Control(func(fd uintptr) { unix.InotifyRmWatch(int(fd), uint32(wd)) })
			}
		}
	}
	var stopped atomic.Bool
	go func() {
		defer func() {
			f.Close()
			if !stopped.Load() {
				lost()
				changed() // rescan and re-arm after overflow or a lost mount
			}
		}()
		var buf [32 << 10]byte
		for {
			n, err := f.Read(buf[:])
			if err != nil || stopped.Load() {
				return
			}
			dirty := false
			for data := buf[:n]; len(data) >= unix.SizeofInotifyEvent; {
				wd := int(int32(binary.NativeEndian.Uint32(data)))
				flags := binary.NativeEndian.Uint32(data[4:])
				end := unix.SizeofInotifyEvent + int(binary.NativeEndian.Uint32(data[12:]))
				if flags&unix.IN_Q_OVERFLOW != 0 || end < unix.SizeofInotifyEvent || end > len(data) {
					return
				}
				name := string(bytes.TrimRight(data[unix.SizeofInotifyEvent:end], "\x00"))
				data = data[end:]
				parent, ok := dirs[wd]
				if !ok {
					continue
				}
				if flags&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_UNMOUNT|unix.IN_IGNORED) != 0 {
					if parent == root || flags&unix.IN_UNMOUNT != 0 {
						return
					}
					if flags&unix.IN_IGNORED != 0 {
						delete(dirs, wd)
					}
					continue
				}
				if flags&unix.IN_ISDIR != 0 {
					path := filepath.Join(parent, name)
					if flags&(unix.IN_MOVED_FROM|unix.IN_DELETE) != 0 {
						remove(path)
					} else if flags&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 && add(path) != nil {
						return
					}
					dirty = true
				} else if local.Playable(filepath.Ext(name)) {
					dirty = true
				}
			}
			if dirty && !stopped.Load() {
				changed()
			}
		}
	}()
	return sync.OnceFunc(func() {
		stopped.Store(true)
		f.Close() // wakes a blocked Read
	})
}
