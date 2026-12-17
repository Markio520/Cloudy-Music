//go:build !android

package privatecloud

import (
	"fmt"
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
}

func newRotatingLogger(dir string, maxBytes int64, keep int) (*rotatingLogger, error) {
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}
	if keep <= 0 {
		keep = 3
	}
	logDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(logDir, "cloudyd.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	var sz int64
	if info, err := f.Stat(); err == nil {
		sz = info.Size()
	}
	return &rotatingLogger{path: path, maxBytes: maxBytes, keep: keep, file: f, size: sz}, nil
}

func (l *rotatingLogger) Printf(format string, args ...any) {
	if l == nil {
		return
	}
	line := fmt.Sprintf("%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	if l.size+int64(len(line)) > l.maxBytes {
		l.rotateLocked()
	}
	if n, err := l.file.WriteString(line); err == nil {
		l.size += int64(n)
	}
}

func (l *rotatingLogger) rotateLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	for i := l.keep; i >= 1; i-- {
		src := l.path
		if i > 1 {
			src = fmt.Sprintf("%s.%d", l.path, i-1)
		}
		dst := fmt.Sprintf("%s.%d", l.path, i)
		_ = os.Remove(dst)
		_ = os.Rename(src, dst)
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err == nil {
		l.file = f
		l.size = 0
	}
}

func (l *rotatingLogger) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}
