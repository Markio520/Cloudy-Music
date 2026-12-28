package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestOpenedFilesStopCancelsActiveBatchAndDrops(t *testing.T) {
	o := newOpenedFiles()
	defer o.stop()
	dir := t.TempDir()
	path := filepath.Join(dir, "example.wav")
	if err := os.WriteFile(path, offlineWAV(44100), 0600); err != nil {
		t.Fatal(err)
	}
	reading := make(chan struct{})
	done := make(chan struct{})
	o.start(func(paths []string) {
		defer close(done)
		close(reading)
		<-o.ctx.Done()
		if songs, other := droppedTracksContext(o.ctx, paths, ""); len(songs) != 0 || other != 0 {
			t.Error("published canceled batch")
		}
	})
	o.add(dir)
	select {
	case <-reading:
	case <-time.After(3 * time.Second):
		t.Fatal("batch never started")
	}
	o.add(path)
	o.stop()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not cancel active batch")
	}
	if tracks, skipped := droppedTracksContext(o.ctx, []string{dir, path}, ""); tracks != nil || skipped != 0 {
		t.Fatal("accepted drop after stop")
	}
}

func TestDroppedTracksContextOrderAndSuccessLimit(t *testing.T) {
	dir, art := t.TempDir(), t.TempDir()
	first, second := filepath.Join(dir, "a.wav"), filepath.Join(dir, "B.WAV")
	for _, path := range []string{second, first} {
		if err := os.WriteFile(path, offlineWAV(100), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Reuse two short fixtures to exercise the count without a large library.
	paths := []string{filepath.Join(dir, "missing.wav"), second, dir}
	for range mostDropped {
		paths = append(paths, first)
	}
	paths = append(paths, filepath.Join(dir, "after-limit.wav"))
	tracks, skipped := droppedTracksContext(t.Context(), paths, art)
	if len(tracks) != mostDropped || skipped != 1 || tracks[0].LocalPath != second || tracks[1].LocalPath != first || tracks[2].LocalPath != second {
		t.Fatalf("wrong order or limit: %d songs, %d skipped", len(tracks), skipped)
	}
}

func TestDroppedFilesAfterQuitCannotRestartPlayerOrOpenImport(t *testing.T) {
	a := &app{quitting: true, toast: "closing"}
	a.dropSource("fixture.cloudysource")
	a.playDropped(nil, 1)
	a.playDropped([]model.Track{{Name: "late"}}, 0)
	if a.toast != "closing" || a.settingsView.open || a.sources.loading {
		t.Fatal("a queued drop changed the closing window")
	}
}
