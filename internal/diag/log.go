// Package diag maintains the optional, rotating library log.
package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const diagMax = 2 << 20

var diag struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

// Start opens the log in the application data directory.
func Start(dir string) {
	name := "library.log"
	diag.mu.Lock()
	defer diag.mu.Unlock()
	if diag.f != nil {
		return
	}
	os.MkdirAll(dir, 0o700)
	diag.path = filepath.Join(dir, name)
	diagOpen()
}

// diagOpen opens the log to add to it. The caller holds diag.mu.
func diagOpen() {
	f, err := os.OpenFile(diag.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		diag.f = nil
		return
	}
	diag.f = f
	diag.size = 0
	if st, err := f.Stat(); err == nil {
		diag.size = st.Size()
	}
}

// Note adds a line to the log, if it is open.
func Note(format string, args ...any) {
	diag.mu.Lock()
	defer diag.mu.Unlock()
	if diag.f == nil {
		return
	}
	line := time.Now().Format("2006-01-02 15:04:05.000 ") + fmt.Sprintf(format, args...)
	line = strings.ReplaceAll(line, "\n", " ") + "\n"
	n, _ := diag.f.WriteString(line)
	diag.size += int64(n)
	if diag.size > diagMax {
		diag.f.Close()
		// Windows renames onto no file that exists.
		os.Remove(diag.path + ".1")
		os.Rename(diag.path, diag.path+".1")
		diagOpen()
	}
}
