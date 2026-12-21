package app

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sync"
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
type playbackSession struct {
	player.Session
	Playlist *resumeSource `json:"playlist,omitempty"`
}

type sessionWriteJob struct {
	hasResume     bool
	resumePath    string
	resumeSpots   map[int64]listSpot
	hasSession    bool
	removeSession bool
	sessionPath   string
	snapshot      playbackSession
}

// sessionWriter serializes periodic session.json and resume.json writes on a
// single background goroutine, coalescing superseded snapshots so the main UI
// thread never blocks on JSON marshaling or atomic disk writes.
type sessionWriter struct {
	mu          sync.Mutex
	cond        *sync.Cond
	running     bool
	pending     *sessionWriteJob
	lastSession string
	lastResume  string
}

func (w *sessionWriter) ensureCond() {
	if w.cond == nil {
		w.cond = sync.NewCond(&w.mu)
	}
}

func (w *sessionWriter) seed(session, resume string) {
	w.mu.Lock()
	w.lastSession = session
	w.lastResume = resume
	w.mu.Unlock()
}

func (w *sessionWriter) hasSavedSession(mainSaved string) bool {
	if mainSaved != "" {
		return true
	}
	w.mu.Lock()
	has := w.lastSession != "" || (w.pending != nil && w.pending.hasSession)
	w.mu.Unlock()
	return has
}

func (w *sessionWriter) enqueue(job sessionWriteJob) {
	w.mu.Lock()
	w.ensureCond()
	if w.pending != nil {
		if !job.hasResume && w.pending.hasResume {
			job.hasResume = true
			job.resumePath = w.pending.resumePath
			job.resumeSpots = w.pending.resumeSpots
		}
		if !job.hasSession && !job.removeSession && (w.pending.hasSession || w.pending.removeSession) {
			job.hasSession = w.pending.hasSession
			job.removeSession = w.pending.removeSession
			job.sessionPath = w.pending.sessionPath
			job.snapshot = w.pending.snapshot
		}
	}
	copyJob := job
	w.pending = &copyJob
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()
	go w.drain()
}

func (w *sessionWriter) drain() {
	for {
		w.mu.Lock()
		job := w.pending
		if job == nil {
			w.running = false
			if w.cond != nil {
				w.cond.Broadcast()
			}
			w.mu.Unlock()
			return
		}
		w.pending = nil
		lastSession, lastResume := w.lastSession, w.lastResume
		w.mu.Unlock()

		nextResume := lastResume
		if job.hasResume && job.resumePath != "" {
			if b, err := json.Marshal(resumeFile{Spots: job.resumeSpots}); err == nil && string(b) != lastResume {
				if writeFileAtomic(job.resumePath, b, 0o600) == nil {
					nextResume = string(b)
				}
			}
		}

		nextSession := lastSession
		switch {
		case job.removeSession:
			if lastSession != "" && job.sessionPath != "" {
				if err := os.Remove(job.sessionPath); err == nil || os.IsNotExist(err) {
					nextSession = ""
				}
			}
		case job.hasSession && job.sessionPath != "":
			if b, err := json.Marshal(job.snapshot); err == nil && string(b) != lastSession {
				if writeFileAtomic(job.sessionPath, b, 0o600) == nil {
					nextSession = string(b)
				}
			}
		}

		w.mu.Lock()
		w.lastResume = nextResume
		w.lastSession = nextSession
		w.mu.Unlock()
	}
}

func (w *sessionWriter) wait() (lastSession, lastResume string) {
	w.mu.Lock()
	w.ensureCond()
	for w.running {
		w.cond.Wait()
	}
	lastSession, lastResume = w.lastSession, w.lastResume
	w.mu.Unlock()
	return lastSession, lastResume
}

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
			job.hasResume = true
			job.resumePath = path
			job.resumeSpots = maps.Clone(r.spots)
		}
	}
	s, ok := a.pl.Session()
	if !ok {
		if len(a.pl.Queue()) == 0 && a.writer().hasSavedSession(a.savedSession) {
			if path, err := sessionPath(); err == nil {
				job.removeSession = true
				job.sessionPath = path
			}
		}
	} else if path, err := sessionPath(); err == nil {
		snapshot := playbackSession{Session: s}
		snapshot.Session.Queue = persistentTracks(s.Queue)
		if r := &a.resume; s.Radio == "" && r.from > 0 && r.gen == a.pl.RadioGeneration() {
			snapshot.Playlist = &resumeSource{ID: r.from, Songs: maps.Clone(r.songs)}
		}
		job.hasSession = true
		job.sessionPath = path
		job.snapshot = snapshot
	}
	if !job.hasResume && !job.hasSession && !job.removeSession {
		return
	}
	a.writer().enqueue(job)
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
			if err := os.Remove(path); err == nil || os.IsNotExist(err) {
				a.savedSession = ""
				if a.sessionIO != nil {
					a.sessionIO.seed(a.savedSession, a.resume.saved)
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
	b, err := json.Marshal(snapshot)
	if err != nil || string(b) == a.savedSession {
		return
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	if writeFileAtomic(path, b, 0o600) == nil {
		a.savedSession = string(b)
		if a.sessionIO != nil {
			a.sessionIO.seed(a.savedSession, a.resume.saved)
		}
	}
}

// flushSession waits for any in-flight background session write to finish and
// then synchronously flushes the latest playback state to disk (used on quit).
func (a *app) flushSession() {
	if a.sessionIO != nil {
		lastSession, lastResume := a.sessionIO.wait()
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
const sessionEvery = 30 * time.Second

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
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s playbackSession
	if json.Unmarshal(b, &s) != nil {
		return
	}
	a.savedSession = string(b)
	if a.sessionIO != nil {
		a.sessionIO.seed(a.savedSession, a.resume.saved)
	}
	if !a.pl.Restore(s.Session) {
		return
	}
	a.loadResume()
	if a.sessionIO != nil {
		a.sessionIO.seed(a.savedSession, a.resume.saved)
	}
	r := &a.resume
	r.from, r.songs, r.gen = 0, nil, a.pl.RadioGeneration()
	if p := s.Playlist; s.Radio == "" && p != nil && p.ID > 0 && len(p.Songs) > 0 {
		r.from, r.songs = p.ID, p.Songs
	}
}
