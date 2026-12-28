package player

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// SessionEvery is how long after playback changes, and how often while playing,
// the session is persisted.
const SessionEvery = 30 * time.Second

// ResumeKeep is the maximum number of playlist resume spots retained, and
// ResumeFor is how long a spot remains valid before pruning.
const (
	ResumeKeep = 200
	ResumeFor  = 60 * 24 * time.Hour
)

// ListSpot records where a playlist was left.
type ListSpot struct {
	Song int64 `json:"song"` // the song playing
	At   int64 `json:"at"`   // position in milliseconds
	When int64 `json:"when"` // Unix seconds
}

// ResumeSource identifies the playlist that originated the current queue and
// its original track IDs, excluding one-off tracks inserted later.
type ResumeSource struct {
	ID    int64          `json:"id"`
	Songs map[int64]bool `json:"songs"`
}

// ResumeFile is the JSON schema of resume.json.
// Legacy files may contain a top-level "from" field which is intentionally
// ignored because it cannot identify which queue was restored.
type ResumeFile struct {
	Spots map[int64]ListSpot `json:"spots"`
}

// PlaybackSession keeps the player's queue/mode/position together with its
// originating playlist source in session.json.
type PlaybackSession struct {
	Session
	Playlist *ResumeSource `json:"playlist,omitempty"`
}

// SessionWriteJob describes a coalesced snapshot of resume.json and/or
// session.json to write (or remove) asynchronously.
type SessionWriteJob struct {
	HasResume     bool
	ResumePath    string
	ResumeSpots   map[int64]ListSpot
	HasSession    bool
	RemoveSession bool
	SessionPath   string
	Snapshot      PlaybackSession
}

// SessionWriter serializes periodic session.json and resume.json writes on a
// single background goroutine, coalescing superseded snapshots so callers
// never block on JSON marshaling or atomic disk I/O.
type SessionWriter struct {
	mu             sync.Mutex
	cond           *sync.Cond
	running        bool
	writingSession bool
	pending        *SessionWriteJob
	lastSession    string
	lastResume     string
}

func (w *SessionWriter) ensureCond() {
	if w.cond == nil {
		w.cond = sync.NewCond(&w.mu)
	}
}

// Seed initializes the last-written JSON strings (e.g. after restoring or
// performing a synchronous write) so identical snapshots are skipped.
func (w *SessionWriter) Seed(session, resume string) {
	w.mu.Lock()
	w.lastSession = session
	w.lastResume = resume
	w.mu.Unlock()
}

// HasSavedSession reports whether a session is known to be saved on disk or
// queued for writing.
func (w *SessionWriter) HasSavedSession(mainSaved string) bool {
	if mainSaved != "" {
		return true
	}
	w.mu.Lock()
	has := w.lastSession != "" || w.writingSession || (w.pending != nil && w.pending.HasSession)
	w.mu.Unlock()
	return has
}

// Enqueue schedules job for background persistence, coalescing with any
// not-yet-started pending job.
func (w *SessionWriter) Enqueue(job SessionWriteJob) {
	if job.HasSession {
		// Tracks have been filtered for persistence by the caller, but
		// queue edits can still mutate the live play order in place.
		job.Snapshot.Order = slices.Clone(job.Snapshot.Order)
	}
	w.mu.Lock()
	w.ensureCond()
	if w.pending != nil {
		if !job.HasResume && w.pending.HasResume {
			job.HasResume = true
			job.ResumePath = w.pending.ResumePath
			job.ResumeSpots = w.pending.ResumeSpots
		}
		if !job.HasSession && !job.RemoveSession && (w.pending.HasSession || w.pending.RemoveSession) {
			job.HasSession = w.pending.HasSession
			job.RemoveSession = w.pending.RemoveSession
			job.SessionPath = w.pending.SessionPath
			job.Snapshot = w.pending.Snapshot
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

func (w *SessionWriter) drain() {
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
		w.writingSession = job.HasSession
		lastSession, lastResume := w.lastSession, w.lastResume
		w.mu.Unlock()

		nextResume := lastResume
		if job.HasResume && job.ResumePath != "" {
			if b, err := json.Marshal(ResumeFile{Spots: job.ResumeSpots}); err == nil && string(b) != lastResume {
				if writeSessionFileAtomic(job.ResumePath, b, 0o600) == nil {
					nextResume = string(b)
				}
			}
		}

		nextSession := lastSession
		switch {
		case job.RemoveSession:
			if job.SessionPath != "" {
				if err := os.Remove(job.SessionPath); err == nil || os.IsNotExist(err) {
					nextSession = ""
				}
			}
		case job.HasSession && job.SessionPath != "":
			if b, err := json.Marshal(job.Snapshot); err == nil && string(b) != lastSession {
				if writeSessionFileAtomic(job.SessionPath, b, 0o600) == nil {
					nextSession = string(b)
				}
			}
		}

		w.mu.Lock()
		w.lastResume = nextResume
		w.lastSession = nextSession
		w.writingSession = false
		w.mu.Unlock()
	}
}

// Wait blocks until all queued background writes finish and returns the last
// persisted session and resume JSON strings.
func (w *SessionWriter) Wait() (lastSession, lastResume string) {
	w.mu.Lock()
	w.ensureCond()
	for w.running {
		w.cond.Wait()
	}
	lastSession, lastResume = w.lastSession, w.lastResume
	w.mu.Unlock()
	return lastSession, lastResume
}

// LoadPlaybackSession reads and decodes a PlaybackSession from path, returning
// both the decoded value and the raw JSON bytes as a string.
func LoadPlaybackSession(path string) (PlaybackSession, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return PlaybackSession{}, "", err
	}
	var s PlaybackSession
	if err := json.Unmarshal(b, &s); err != nil {
		return PlaybackSession{}, "", err
	}
	return s, string(b), nil
}

// SavePlaybackSession atomically writes snapshot to path if its JSON differs
// from lastSaved. It returns the resulting saved JSON string and whether a
// write occurred.
func SavePlaybackSession(path string, snapshot PlaybackSession, lastSaved string) (string, bool, error) {
	b, err := json.Marshal(snapshot)
	if err != nil {
		return lastSaved, false, err
	}
	if string(b) == lastSaved {
		return lastSaved, false, nil
	}
	if err := writeSessionFileAtomic(path, b, 0o600); err != nil {
		return lastSaved, false, err
	}
	return string(b), true, nil
}

// RemovePlaybackSession deletes path, treating a missing file as success.
func RemovePlaybackSession(path string) error {
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// LoadResumeFile reads resume.json from path, returning a non-nil spots map
// and the raw JSON string. Any legacy "from" field is ignored.
func LoadResumeFile(path string) (map[int64]ListSpot, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return map[int64]ListSpot{}, "", err
	}
	var f ResumeFile
	if err := json.Unmarshal(b, &f); err != nil {
		return map[int64]ListSpot{}, "", err
	}
	if f.Spots == nil {
		f.Spots = map[int64]ListSpot{}
	}
	return f.Spots, string(b), nil
}

// SaveResumeFile prunes spots as of now and atomically writes resume.json to
// path if the serialized JSON differs from lastSaved.
func SaveResumeFile(path string, spots map[int64]ListSpot, lastSaved string, now time.Time) (string, bool, error) {
	PruneSpots(spots, now)
	b, err := json.Marshal(ResumeFile{Spots: spots})
	if err != nil {
		return lastSaved, false, err
	}
	if string(b) == lastSaved {
		return lastSaved, false, nil
	}
	if err := writeSessionFileAtomic(path, b, 0o600); err != nil {
		return lastSaved, false, err
	}
	return string(b), true, nil
}

// PruneSpots removes resume spots older than ResumeFor and trims the map to at
// most ResumeKeep most recent entries.
func PruneSpots(spots map[int64]ListSpot, now time.Time) {
	type kept struct {
		id   int64
		when int64
	}
	var all []kept
	for id, s := range spots {
		if now.Sub(time.Unix(s.When, 0)) > ResumeFor {
			delete(spots, id)
			continue
		}
		all = append(all, kept{id, s.When})
	}
	if len(all) <= ResumeKeep {
		return
	}
	slices.SortFunc(all, func(x, y kept) int {
		switch {
		case y.when < x.when:
			return -1
		case y.when > x.when:
			return 1
		}
		return 0
	})
	for _, k := range all[ResumeKeep:] {
		delete(spots, k.id)
	}
}

// QueueHolds reports whether every track ID in songs is still present in queue.
func QueueHolds(queue []model.Track, songs map[int64]bool) bool {
	found := 0
	seen := map[int64]bool{}
	for i := range queue {
		id := queue[i].ID
		if songs[id] && !seen[id] {
			seen[id] = true
			found++
		}
	}
	return found > 0 && found == len(songs)
}

// SongIDs returns the set of non-zero track IDs in tracks.
func SongIDs(tracks []model.Track) map[int64]bool {
	ids := make(map[int64]bool, len(tracks))
	for i := range tracks {
		if tracks[i].ID != 0 {
			ids[tracks[i].ID] = true
		}
	}
	return ids
}

// SpotIn locates s within tracks. A track within 8 seconds of its end advances
// to the next playable track; positions under 3 seconds snap to 0; spots near
// the start of the first playable track (< 10 seconds) do not offer resume.
func SpotIn(tracks []model.Track, s ListSpot) (int, time.Duration, bool) {
	if s.At < 0 || s.At > math.MaxInt64/int64(time.Millisecond) {
		return 0, 0, false
	}
	i := slices.IndexFunc(tracks, func(t model.Track) bool { return t.ID == s.Song })
	if i < 0 {
		return 0, 0, false
	}
	at := time.Duration(s.At) * time.Millisecond
	if n := tracks[i].Length(); n > 0 && at > n-8*time.Second {
		i, at = i+1, 0
		for i < len(tracks) && !tracks[i].Playable() {
			i++
		}
		if i >= len(tracks) {
			return 0, 0, false
		}
	}
	if at < 3*time.Second {
		at = 0
	}
	if i == firstPlayableTrack(tracks) && at < 10*time.Second {
		return 0, 0, false
	}
	if !tracks[i].Playable() {
		return 0, 0, false
	}
	return i, at, true
}

func firstPlayableTrack(tracks []model.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}

func writeSessionFileAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync() // on disk before it takes the old one's place
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = atomicfile.Replace(part, path)
	}
	if err != nil {
		os.Remove(part)
	}
	return err
}
