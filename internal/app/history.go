package app

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/history"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// What the listener played in Cloudy on this computer is kept in
// history.json in the user data directory, the latest first, each song
// once, as the 最近播放 page lists it. A song counts once it is heard for
// a while, or to its end: one skipped past is not played.

// playedSong is a song played, and when it was last.
type playedSong = history.PlayedSong

// historyLimit is how many songs are kept, and historyAfter how long one
// is heard before it counts.
const (
	historyLimit = history.Limit
	historyAfter = history.Threshold
)

// historyPath is where the songs played are kept; tests replace it.
var historyPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "history.json"), nil
}

// historyKey tells songs apart by their stable identity: the source identity
// plus its source-local track key for a source track; a local file by path;
// an old numeric id keeps its old Key for compatibility.
func historyKey(t *model.Track) string { return history.Key(t) }

// addPlayed puts t at the head of played, taking it out from further down,
// and keeps the list to historyLimit.
func addPlayed(played []playedSong, t model.Track, at time.Time) []playedSong {
	return history.AddPlayed(played, t, at)
}

// loadHistory reads the songs played, once.
func (a *app) loadHistory() {
	r := &a.recent
	if r.loaded {
		return
	}
	r.loaded = true
	path, err := historyPath()
	if err != nil {
		return
	}
	if played, err := history.LoadPlayed(path); err == nil {
		r.played = played
	}
}

// remember adds a song the listener moved on from, or heard to its end, to
// the songs played, if they heard enough of it.
func (a *app) remember(t model.Track, played time.Duration, ended bool) {
	if !history.ShouldRemember(played, ended) {
		return
	}
	a.loadHistory()
	a.recent.played = addPlayed(a.recent.played, t, time.Now())
	a.saveHistory()
	a.redraw()
}

// clearHistory forgets the songs played.
func (a *app) clearHistory() {
	a.recent.played, a.recent.loaded = nil, true
	a.saveHistory()
}

// historyWriter keeps the file to the latest list written: writes run off
// the main thread, and one begun later never loses to one begun before.
var historyWriter history.AsyncWriter

// saveHistory writes the songs played, off the main thread.
func (a *app) saveHistory() {
	path, err := historyPath()
	if err != nil {
		return
	}
	historyWriter.Save(path, persistentPlayed(a.recent.played))
}

// recentSongs are the songs the 最近播放 page lists: the one playing,
// though it has not counted yet, then those played.
func (a *app) recentSongs() []model.Track {
	a.loadHistory()
	return history.RecentTracks(a.pl.Current(), a.recent.played)
}
