package app

import (
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Independent playback finds repeated lyrics without querying NetEase for a source's song ID.
func TestIndependentPlaybackChorus(t *testing.T) {
	before := independent
	independent = true
	defer func() { independent = before }()

	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.pl.SetLyrics(chorusLyrics())
	segs, _ := a.choruses(time.Unix(10, 0))
	if len(segs) != 3 {
		t.Fatalf("got %d lyric segments", len(segs))
	}
}

// Adding a local playlist used to silently skip its files and only queue online tracks.
func TestIndependentPlaybackQueue(t *testing.T) {
	before := independent
	independent = true
	defer func() { independent = before }()

	a := newTestApp()
	a.pl.Cue([]model.Track{{ID: 7}})
	a.library.lists = []model.Playlist{{ID: 11, Tracks: []model.Track{
		{ID: -1, LocalPath: "local.flac"}, {ID: 8}, {ID: 7},
	}}}
	a.queuePlaylist(11)
	q := a.pl.Queue()
	if len(q) != 3 || q[1].LocalPath != "local.flac" || q[2].ID != 8 || a.pl.Current().ID != 7 {
		t.Fatalf("unexpected queue after adding local playlist: %+v", q)
	}
}
