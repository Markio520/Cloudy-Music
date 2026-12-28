package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Markio520/Cloudy-Music/internal/local"
)

// watchFolder calls changed, on a goroutine of its own, each time relevant
// audio files or directories in dir or below it are added, removed, renamed
// or written. Clearly non-audio temporary/system files are ignored.
// It returns what stops it, or nil when dir cannot be watched. lost is called
// once, on that goroutine, if watching ends unasked, as when the drive or
// the share dir is on goes away.
func watchFolder(dir string, changed, lost func()) (stop func()) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil
	}
	h, err := windows.CreateFile(path, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil
	}
	got, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil
	}
	quit, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(got)
		windows.CloseHandle(h)
		return nil
	}
	const mask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
	ready := make(chan bool, 1)
	var mu sync.Mutex
	closed := false
	go func() {
		first, stopped := true, false
		defer func() {
			if !first && !stopped {
				lost()
			}
		}()
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			closed = true
			windows.CloseHandle(got)
			windows.CloseHandle(quit)
			windows.CloseHandle(h)
		}()
		// ReadDirectoryChangesW retains both addresses after the syscall
		// returns. A goroutine stack can move while the read is pending.
		// Keep one pinned request until completion or cancellation is drained.
		buf := make([]byte, 16<<10)
		var ov windows.Overlapped
		var pending runtime.Pinner
		pending.Pin(&buf[0])
		pending.Pin(&ov)
		defer pending.Unpin()
		for {
			ov = windows.Overlapped{HEvent: got}
			if err := windows.ReadDirectoryChanges(h, &buf[0], uint32(len(buf)), true, mask, nil, &ov, 0); err != nil {
				if first {
					ready <- false
				}
				return
			}
			if first {
				ready <- true
				first = false
			}
			ev, err := windows.WaitForMultipleObjects([]windows.Handle{got, quit}, false, windows.INFINITE)
			if err != nil || ev != windows.WAIT_OBJECT_0 {
				stopped = err == nil
				// Stopped: the read is cancelled, and waited for, before
				// its buffer and handle go.
				windows.CancelIoEx(h, &ov)
				var n uint32
				windows.GetOverlappedResult(h, &ov, &n, true)
				return
			}
			var n uint32
			if err := windows.GetOverlappedResult(h, &ov, &n, false); err != nil {
				if err == windows.ERROR_NOTIFY_ENUM_DIR {
					changed()
					continue
				}
				// The handle may belong to a disconnected drive. Reopen it
				// through the normal lost-watch path instead of spinning.
				return
			}
			// n == 0 signals buffer overflow on Windows: conservatively rescan.
			if n == 0 || watchNotifyRelevant(dir, buf[:min(int(n), len(buf))]) {
				changed()
			}
		}
	}()
	// Wait for the first async request to be armed, not for an event.
	if !<-ready {
		return nil
	}
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if !closed {
			windows.SetEvent(quit)
			closed = true
		}
	}
}

// watchNotifyRelevant parses FILE_NOTIFY_INFORMATION entries from buf and
// reports whether any entry might affect the audio library.
func watchNotifyRelevant(dir string, buf []byte) bool {
	const headerSize = int(unsafe.Offsetof(windows.FileNotifyInformation{}.FileName))
	if len(buf) < headerSize {
		return true
	}
	for off := 0; off+headerSize <= len(buf); {
		info := (*windows.FileNotifyInformation)(unsafe.Pointer(&buf[off]))
		nameBytes := int(info.FileNameLength)
		if nameBytes < 0 || off+headerSize+nameBytes > len(buf) {
			return true
		}
		var name string
		if nameBytes >= 2 {
			u16 := unsafe.Slice(&info.FileName, nameBytes/2)
			name = windows.UTF16ToString(u16)
		}
		if watchPathRelevant(dir, name) {
			return true
		}
		if info.NextEntryOffset == 0 {
			break
		}
		next := off + int(info.NextEntryOffset)
		if next <= off {
			break
		}
		off = next
	}
	return false
}

// watchIgnoredExts lists clearly non-audio temporary, metadata and sidecar
// file extensions that should not trigger full library rescans.
var watchIgnoredExts = map[string]bool{
	".tmp": true, ".temp": true, ".part": true, ".partial": true,
	".crdownload": true, ".download": true, ".swp": true, ".swo": true,
	".bak": true, ".old": true, ".log": true, ".ini": true,
	".db": true, ".db-wal": true, ".db-shm": true, ".db-journal": true,
	".sqlite": true, ".sqlite-wal": true, ".sqlite-shm": true,
	".txt": true, ".md": true, ".nfo": true, ".pdf": true,
	".json": true, ".xml": true, ".yaml": true, ".yml": true, ".toml": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".bmp": true,
	".webp": true, ".ico": true, ".svg": true,
	".lrc": true, ".srt": true, ".ass": true, ".cue": true, ".m3u": true, ".m3u8": true,
	".zip": true, ".rar": true, ".7z": true, ".exe": true, ".dll": true, ".lnk": true,
}

// watchPathRelevant reports whether a relative change name under dir can
// affect scanned audio tracks. Audio extensions and extensionless/directory
// entries are conservatively passed through; known non-audio temp files are
// ignored.
func watchPathRelevant(dir, name string) bool {
	if name == "" {
		return true
	}
	base := filepath.Base(name)
	lowBase := strings.ToLower(base)
	if lowBase == "desktop.ini" || lowBase == "thumbs.db" || lowBase == ".ds_store" ||
		strings.HasPrefix(base, "~$") || strings.HasSuffix(base, "~") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(base))
	if ext == "" || local.Playable(ext) {
		return true
	}
	if watchIgnoredExts[ext] {
		return false
	}
	// Unknown extension (e.g. a dotted album folder name like "Vol.2"):
	// ignore only if it is confirmed to be an existing regular non-audio file.
	if dir != "" {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && !st.IsDir() {
			return false
		}
	}
	return true
}
