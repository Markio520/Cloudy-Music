package app

import (
	"maps"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/player"
)

// Where playback was left is kept in session.json in the user data
// directory: on quitting, and every little while as it plays, in case the
// app does not get to quit.

var sessionPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

// playbackSession keeps the queue and its playlist source in the same file.
type playbackSession = player.PlaybackSession

type sessionWriteJob = player.SessionWriteJob

// sessionWriter serializes periodic session.json and resume.json writes on a
// single background goroutine, coalescing superseded snapshots so the main UI
// thread never blocks on JSON marshaling or atomic disk writes.
type sessionWriter = player.SessionWriter

// saveSession keeps where playback is, if it moved on since last kept,
// and drops the kept file once the queue is emptied.
func (a *app) saveSession() {
	a.followResume()
	if a.win == nil {
		a.saveSessionSync()
		return
	}
	a.enqueueSessionSave()
}

func (a *app) writer() *sessionWriter {
	if a.sessionIO == nil {
		a.sessionIO = &sessionWriter{}
		// Restore can finish before the first asynchronous write. Keep the
		// on-disk state so a failed clear is retried during shutdown.
		a.sessionIO.Seed(a.savedSession, a.resume.saved)
	}
	return a.sessionIO
}

// enqueueSessionSave snapshots resume and playback state on the main thread
// and offloads JSON marshaling and atomic disk I/O to the serialized worker.
func (a *app) enqueueSessionSave() {
	var job sessionWriteJob
	if r := &a.resume; r.loaded {
		pruneSpots(r.spots, time.Now())
		if path, err := resumePath(); err == nil {
			job.HasResume = true
			job.ResumePath = path
			job.ResumeSpots = maps.Clone(r.spots)
		}
	}
	s, ok := a.pl.Session()
	if !ok {
		if len(a.pl.Queue()) == 0 && a.writer().HasSavedSession(a.savedSession) {
			if path, err := sessionPath(); err == nil {
				job.RemoveSession = true
				job.SessionPath = path
			}
		}
	} else if path, err := sessionPath(); err == nil {
		snapshot := playbackSession{Session: s}
		snapshot.Session.Queue = persistentTracks(s.Queue)
		if r := &a.resume; s.Radio == "" && r.from > 0 && r.gen == a.pl.RadioGeneration() {
			snapshot.Playlist = &resumeSource{ID: r.from, Songs: maps.Clone(r.songs)}
		}
		job.HasSession = true
		job.SessionPath = path
		job.Snapshot = snapshot
	}
	if !job.HasResume && !job.HasSession && !job.RemoveSession {
		return
	}
	a.writer().Enqueue(job)
}

// saveSessionSync synchronously persists resume.json and session.json.
func (a *app) saveSessionSync() {
	a.saveResume()
	s, ok := a.pl.Session()
	if !ok {
		if len(a.pl.Queue()) == 0 && a.savedSession != "" {
			path, err := sessionPath()
			if err != nil {
				return
			}
			if player.RemovePlaybackSession(path) == nil {
				a.savedSession = ""
				if a.sessionIO != nil {
					a.sessionIO.Seed(a.savedSession, a.resume.saved)
				}
			}
		}
		return
	}
	snapshot := playbackSession{Session: s}
	snapshot.Session.Queue = persistentTracks(s.Queue)
	if r := &a.resume; s.Radio == "" && r.from > 0 && r.gen == a.pl.RadioGeneration() {
		snapshot.Playlist = &resumeSource{ID: r.from, Songs: r.songs}
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	if saved, wrote, err := player.SavePlaybackSession(path, snapshot, a.savedSession); err == nil && wrote {
		a.savedSession = saved
		if a.sessionIO != nil {
			a.sessionIO.Seed(a.savedSession, a.resume.saved)
		}
	}
}

// flushSession waits for any in-flight background session write to finish and
// then synchronously flushes the latest playback state to disk (used on quit).
func (a *app) flushSession() {
	if a.sessionIO != nil {
		lastSession, lastResume := a.sessionIO.Wait()
		if lastSession != "" || a.savedSession != "" {
			a.savedSession = lastSession
		}
		if a.resume.loaded && lastResume != "" {
			a.resume.saved = lastResume
		}
	}
	a.followResume()
	a.saveSessionSync()
}

// sessionEvery is how long after playback changed, and how often as it
// plays, the session is kept.
const sessionEvery = player.SessionEvery

// keepSession saves the session a while after playback changed, and every
// while again as it plays. Paused, nothing is due, and the app sleeps.
func (a *app) keepSession() {
	if len(a.pl.Queue()) == 0 {
		a.saveSession()
		return
	}
	if a.sessionDue {
		return
	}
	a.sessionDue = true
	sessionAfter(sessionEvery, func() {
		a.sessionDue = false
		a.saveSession()
		if a.pl.Playing() {
			a.keepSession()
		}
	})
}

// sessionAfter runs fn on the main thread after d, without redrawing a
// window as Update would.
var sessionAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// restoreSession picks up playback where it was left, paused, once the
// listener's session is back: the songs they may play depend on it.
func (a *app) restoreSession() {
	if a.restored {
		return
	}
	a.restored = true
	path, err := sessionPath()
	if err != nil {
		return
	}
	s, raw, err := player.LoadPlaybackSession(path)
	if err != nil {
		return
	}
	a.savedSession = raw
	if a.sessionIO != nil {
		a.sessionIO.Seed(a.savedSession, a.resume.saved)
	}
	if !a.pl.Restore(s.Session) {
		return
	}
	a.loadResume()
	if a.sessionIO != nil {
		a.sessionIO.Seed(a.savedSession, a.resume.saved)
	}
	r := &a.resume
	r.from, r.songs, r.gen = 0, nil, a.pl.RadioGeneration()
	if p := s.Playlist; s.Radio == "" && p != nil && p.ID > 0 && len(p.Songs) > 0 {
		r.from, r.songs = p.ID, p.Songs
	}
}
