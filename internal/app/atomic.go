package app

import (
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
)

// writeFileAtomic writes b to path through a file beside it, flushed to disk
// and renamed over path once it is whole, so a crash or a power cut halfway
// through leaves the old file, never half of the new one.
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	part := path + ".part"
	err := writeFileSync(part, b, perm)
	if err == nil {
		err = atomicfile.Replace(part, path)
	}
	if err != nil {
		os.Remove(part)
	}
	return err
}

// writeFileSync is os.WriteFile, returning once the bytes are on the disk:
// renamed before that, a power cut could leave an empty file under the name.
func writeFileSync(path string, b []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// settingsWriter keeps settings.json off the main thread: replacing a file
// another program holds open retries for up to half a second on Windows.
// Only the latest contents are written when several saves pile up.
type settingsWriter struct {
	file    sync.Mutex // held around a write, so an old one never lands last
	mu      sync.Mutex
	pending []byte
	busy    bool
	failed  func(error) // told, off the main thread, of a write that failed
}

func (w *settingsWriter) take() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	b := w.pending
	w.pending = nil
	if b == nil {
		w.busy = false
	}
	return b
}

func (w *settingsWriter) enqueue(path string, b []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = b
	if w.busy {
		return
	}
	w.busy = true
	go func() {
		for {
			w.file.Lock()
			b := w.take()
			if b != nil {
				if err := writeFileAtomic(path, b, 0o600); err != nil {
					log.Println("settings:", err)
					if w.failed != nil {
						w.failed(err)
					}
				}
			}
			w.file.Unlock()
			if b == nil {
				return
			}
		}
	}()
}

// write replaces anything still waiting and returns once b is on disk.
func (w *settingsWriter) write(path string, b []byte) error {
	w.file.Lock()
	defer w.file.Unlock()
	w.mu.Lock()
	w.pending = nil
	w.mu.Unlock()
	return writeFileAtomic(path, b, 0o600)
}
