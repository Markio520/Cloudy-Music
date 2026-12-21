package app

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// Where each playlist was left (#145): a playlist played, then left for
// other songs, offers to go on from the song it was left at, and from
// where in it, as its page's play button says 继续播放. The places are kept
// in resume.json in the user data directory. The current queue's playlist
// source belongs to session.json, where it is saved together with the queue.

// listSpot is where a playlist was left.
type listSpot = player.ListSpot

// resumeState is what the app knows of where playlists were left.
type resumeState struct {
	spots  map[int64]listSpot // by playlist
	from   int64              // the playlist the queue plays, or 0
	songs  map[int64]bool     // that playlist's songs, by ID
	gen    int                // the player's queue generation from was found for
	saved  string             // resume.json as last kept
	loaded bool
}

// resumeSource identifies the playlist and its original songs, excluding
// other tracks added to the queue later.
type resumeSource = player.ResumeSource

// resumeFile is resume.json.
type resumeFile = player.ResumeFile

// resumeKeep is how many playlists' places are kept, the latest left, and
// resumeFor how long.
const (
	resumeKeep = player.ResumeKeep
	resumeFor  = player.ResumeFor
)

var resumePath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "resume.json"), nil
}

// loadResume reads the places kept, once.
func (a *app) loadResume() {
	r := &a.resume
	if r.loaded {
		return
	}
	r.loaded = true
	r.spots = map[int64]listSpot{}
	path, err := resumePath()
	if err != nil {
		return
	}
	spots, raw, err := player.LoadResumeFile(path)
	if err != nil {
		return
	}
	r.spots = spots
	r.saved = raw
}

// saveResume keeps the places, if they changed, the oldest dropped.
func (a *app) saveResume() {
	r := &a.resume
	if !r.loaded {
		return
	}
	path, err := resumePath()
	if err != nil {
		return
	}
	if saved, wrote, err := player.SaveResumeFile(path, r.spots, r.saved, time.Now()); err == nil && wrote {
		r.saved = saved
	}
}

// pruneSpots drops the places too old to go back to, and those beyond the
// latest resumeKeep.
func pruneSpots(spots map[int64]listSpot, now time.Time) {
	player.PruneSpots(spots, now)
}

// followResume hears that playback changed: it finds which playlist a new
// queue plays, and notes where in it playback is.
func (a *app) followResume() {
	r := &a.resume
	if a.pl.Current() == nil {
		r.from, r.songs = 0, nil
		return
	}
	if gen := a.pl.RadioGeneration(); gen != r.gen {
		r.gen = gen
		a.findResumeList()
	}
	a.noteSpot()
}

// findResumeList finds the playlist the queue is, played on its page: or
// the one it was, a song played now put in it, or none.
func (a *app) findResumeList() {
	r := &a.resume
	if a.pl.Radio() != "" {
		r.from, r.songs = 0, nil
		return
	}
	if a.route.page == pagePlaylist {
		pl := a.localPlaylist(a.route.id)
		sameSong := func(x, y model.Track) bool { return x.ID == y.ID }
		if pl != nil && slices.EqualFunc(a.pl.Queue(), pl.Tracks, sameSong) {
			r.from, r.songs = pl.ID, songIDs(pl.Tracks)
			return
		}
	}
	if r.from != 0 && !queueHolds(a.pl.Queue(), r.songs) {
		r.from, r.songs = 0, nil
	}
}

// queueHolds reports whether all of songs are in the queue still.
func queueHolds(queue []model.Track, songs map[int64]bool) bool {
	return player.QueueHolds(queue, songs)
}

func songIDs(tracks []model.Track) map[int64]bool {
	return player.SongIDs(tracks)
}

// noteSpot notes where the playlist the queue plays is, if a song of it
// plays: a song played now in its midst says nothing of where it is.
func (a *app) noteSpot() {
	r := &a.resume
	cur := a.pl.Current()
	if r.from == 0 || r.gen != a.pl.RadioGeneration() || cur == nil || !r.songs[cur.ID] {
		return
	}
	a.loadResume()
	r.spots[r.from] = listSpot{Song: cur.ID, At: a.pl.Position().Milliseconds(), When: time.Now().Unix()}
}

// resumeAt is where pl goes on from, if it was left: the song, as where
// it is in pl's songs, and how far into it. A playlist that plays, or was
// left at its start or its end, has none.
func (a *app) resumeAt(pl *model.Playlist) (int, time.Duration, bool) {
	if pl == nil || a.resume.from == pl.ID {
		return 0, 0, false
	}
	a.loadResume()
	s, ok := a.resume.spots[pl.ID]
	if !ok || time.Since(time.Unix(s.When, 0)) > resumeFor {
		return 0, 0, false
	}
	return spotIn(pl.Tracks, s)
}

// spotIn finds s in tracks: a song nearly over goes on with the next that
// plays, and none is left at the first song's start.
func spotIn(tracks []model.Track, s listSpot) (int, time.Duration, bool) {
	return player.SpotIn(tracks, s)
}

// resumeList plays pl from where it was left, as the mode is.
func (a *app) resumeList(pl *model.Playlist, i int, at time.Duration) {
	a.pl.PlayQueueAt(pl.Tracks, i, at)
}
