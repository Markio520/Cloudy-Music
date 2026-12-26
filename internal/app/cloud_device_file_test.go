package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func TestCloudDeviceFileResumeExactKey(t *testing.T) {
	a := syncTestApp(t)
	file := func(id int64) model.Track {
		path := filepath.Join(t.TempDir(), "同名.wav")
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		return model.Track{ID: id, LocalPath: path, Name: "同名", Duration: 10000}
	}
	wrong, original := file(1), file(2)
	song := syncclient.ShareSong(original)
	a.library.likes.Tracks = []model.Track{{SourceID: song.Source, SourceKey: song.Key, Name: song.Title}, wrong}
	a.library.lists = []model.Playlist{{ID: 7, Tracks: []model.Track{original}}}
	a.confirmRemoteResume(cloud.ProgressExtra{Song: song, PositionMS: 6800})
	if tr := a.pl.Current(); tr == nil || tr.LocalPath != original.LocalPath || tr.ID != original.ID {
		t.Fatal("a same-title file or a cloud placeholder displaced the exact local recording")
	}
}

func TestCloudDeviceFileMissingKeepsSession(t *testing.T) {
	a := syncTestApp(t)
	old := model.Track{ID: 9, SourceID: "demo", SourceKey: "old", Name: "同名", Duration: 10000}
	if !a.pl.Restore(player.Session{Queue: []model.Track{old}, Order: []int{0}, At: 0, Position: 3100}) {
		t.Fatal("seed session")
	}
	missing := model.Track{ID: 3, LocalPath: filepath.Join(t.TempDir(), "absent.wav"), Name: old.Name}
	a.library.likes.Tracks = []model.Track{missing}
	check := func() {
		t.Helper()
		s, ok := a.pl.Session()
		if !ok || len(s.Queue) != 1 || s.Queue[0].ID != old.ID || s.Position != 3100 || a.pl.Playing() {
			t.Fatal("missing file replaced paused playback")
		}
		if !strings.Contains(a.toast, "本机") || strings.Contains(a.toast, missing.LocalPath) {
			t.Fatal("expected a local-file notice without path")
		}
		a.toast = ""
	}
	for _, song := range []cloud.Song{syncclient.ShareSong(missing), {Source: "device-file", Key: "other-device", Title: old.Name}} {
		a.applyRemoteQueue(cloud.QueueExtra{Songs: []cloud.Song{syncclient.ShareSong(old), song}, Index: 1})
		check()
		a.confirmRemoteResume(cloud.ProgressExtra{Song: song, PositionMS: 6800})
		check()
	}
}

func TestCloudDeviceFileQueueWaitsForConfirmation(t *testing.T) {
	a := syncTestApp(t)
	tr := model.Track{ID: 51, Name: "Queue only", LocalPath: filepath.Join(t.TempDir(), "queue.wav"), Duration: 10000}
	if err := os.WriteFile(tr.LocalPath, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if !a.pl.Restore(player.Session{Queue: []model.Track{tr}, Order: []int{0}, At: 0, Position: 3400}) {
		t.Fatal("seed queue")
	}
	song := syncclient.ShareSong(tr)
	a.applyRemoteQueue(cloud.QueueExtra{Songs: []cloud.Song{song, song}, Index: 1, PositionMS: 6800})
	s, ok := a.pl.Session()
	if !ok || s.At != 1 || len(s.Queue) != 2 || s.Queue[0].LocalPath != tr.LocalPath || s.Queue[1].LocalPath != tr.LocalPath || s.Position != 3400 || a.pl.Playing() {
		t.Fatal("remote queue must keep both entries and preserve the local pause position")
	}
}
