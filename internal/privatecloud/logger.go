//go:build !android

package privatecloud

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// rotatingLogger writes bounded, sanitized operational logs without retaining
// pairing invites, Bearer tokens, or sensitive request payloads.
type rotatingLogger struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	keep     int
	file     *os.File
	size     int64
	stderr   io.Writer
}

func newRotatingLogger(dir string, maxBytes int64, keep int, toFile, toStderr bool) (*rotatingLogger, error) {
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}
	if keep <= 0 {
		keep = 3
	}
	l := &rotatingLogger{maxBytes: maxBytes, keep: keep}
	if toStderr {
		l.stderr = os.Stderr
	}
	if toFile {
		logDir := filepath.Join(dir, "logs")
		if err := os.MkdirAll(logDir, 0700); err != nil {
			if !toStderr {
				return nil, err
			}
		} else {
			path := filepath.Join(logDir, "cloudyd.log")
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
			if err != nil {
				if !toStderr {
					return nil, err
				}
			} else {
				var sz int64
				if info, err := f.Stat(); err == nil {
					sz = info.Size()
				}
				l.path = path
				l.file = f
				l.size = sz
			}
		}
	}
	return l, nil
}

func (l *rotatingLogger) Printf(format string, args ...any) {
	if l == nil {
		return
	}
	line := fmt.Sprintf("%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil && l.path != "" {
		l.reopenLocked() // the last rotation could not
	}
	if l.file != nil {
		if l.size+int64(len(line)) > l.maxBytes {
			l.rotateLocked()
		}
		if l.file != nil {
			if n, err := l.file.WriteString(line); err == nil {
				l.size += int64(n)
			}
		}
	}
	if l.stderr != nil {
		_, _ = io.WriteString(l.stderr, line)
	}
}

func (l *rotatingLogger) rotateLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	var err error
	for i := l.keep; i >= 1; i-- {
		src := l.path
		if i > 1 {
			src = fmt.Sprintf("%s.%d", l.path, i-1)
		}
		dst := fmt.Sprintf("%s.%d", l.path, i)
		_ = os.Remove(dst)
		err = os.Rename(src, dst)
	}
	// The last rename moved the current log. If that failed (on Windows another
	// program may hold the file), keep appending instead of truncating it.
	mode := os.O_TRUNC
	if err != nil {
		mode = os.O_APPEND
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|mode, 0600)
	if err == nil {
		l.file = f
		l.size = 0
	}
}

func (l *rotatingLogger) reopenLocked() {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return
	}
	l.file, l.size = f, 0
	if info, err := f.Stat(); err == nil {
		l.size = info.Size()
	}
}

func (l *rotatingLogger) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.path = ""
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}
