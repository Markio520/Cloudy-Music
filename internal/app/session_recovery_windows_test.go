package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A locked session file can make the first asynchronous clear after
// restore fail. Shutdown must retry after the reader releases its handle.
func TestSessionLockedFirstClearOnQuit(t *testing.T) {
	path := isolateSessionPath(t)
	old := resumePath
	resumePath = func() (string, error) { return filepath.Join(filepath.Dir(path), "resume.json"), nil }
	t.Cleanup(func() { resumePath = old })
	a := newTestApp()
	a.pl.Cue([]model.Track{{ID: -71, Name: "synthetic", LocalPath: filepath.Join(filepath.Dir(path), "track.wav"), Duration: 90000}})
	a.pl.Seek(47 * time.Second)
	a.saveSession()
	b := newTestApp()
	b.restoreSession()
	if b.sessionIO != nil || b.savedSession == "" || b.pl.Position() != 47*time.Second || b.pl.Playing() {
		t.Fatal("expected paused, restored session before first write")
	}
	lock, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	b.pl.Clear()
	b.enqueueSessionSave()
	saved, _ := b.writer().Wait()
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != b.savedSession || saved != b.savedSession {
		t.Fatal("failed clear lost the previously saved state", err)
	}
	b.flushSession()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("session survived clear", err)
	}
	c := newTestApp()
	c.restoreSession()
	if len(c.pl.Queue()) != 0 || c.pl.Current() != nil {
		t.Fatal("old queue returned on restart")
	}
}
