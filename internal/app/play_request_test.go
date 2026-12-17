package app

import (
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// missing is a song of the listener's whose file is gone: it queues as any
// other, and nothing is asked of the network.
func missing(t *testing.T, id int64) model.Track {
	return model.Track{ID: id, LocalPath: filepath.Join(t.TempDir(), "missing.wav")}
}

func playsNow(a *app) int64 {
	if cur := a.pl.Current(); cur != nil {
		return cur.ID
	}
	return 0
}

// Applying a late local library snapshot cannot replace a later playback choice.
func TestLatePlaylistKeepsLaterChoice(t *testing.T) {
	a := newTestApp()
	late := model.Playlist{ID: 7, Tracks: []model.Track{missing(t, -10)}}
	a.pl.Cue([]model.Track{missing(t, -20), missing(t, -30)})
	a.applyLibraryWrite(libraryCommand{kind: "load"}, []model.Playlist{late})
	if playsNow(a) != -20 || len(a.pl.Queue()) != 2 || a.localPlaylist(7) == nil {
		t.Fatal("late library read replaced playback or lost the playlist")
	}
}
