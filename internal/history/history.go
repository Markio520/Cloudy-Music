package history

import (
	"encoding/json"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// PlayedSong is a song played on this device, and when it was last played.
type PlayedSong struct {
	Track model.Track `json:"track"`
	At    int64       `json:"at"` // Unix milliseconds
}

// Limit is how many songs are kept in history.json, and Threshold is how long
// a song must be heard before it counts (unless played to its end).
const (
	Limit     = 500
	Threshold = 10 * time.Second
)

// Key returns the stable identity key for a track in history.
func Key(t *model.Track) string { return t.IdentityKey() }

// ShouldRemember reports whether a playback of duration played (or ended)
// meets the threshold to be recorded in play history.
func ShouldRemember(played time.Duration, ended bool) bool {
	return ended || played >= Threshold
}

// AddPlayed inserts t at the head of played, removes any earlier duplicate
// recording, and caps the list at Limit.
func AddPlayed(played []PlayedSong, t model.Track, at time.Time) []PlayedSong {
	out := make([]PlayedSong, 0, min(len(played)+1, Limit))
	out = append(out, PlayedSong{Track: t, At: at.UnixMilli()})
	for _, p := range played {
		if len(out) == Limit {
			break
		}
		if !p.Track.SameRecording(&t) {
			out = append(out, p)
		}
	}
	return out
}

// RecentTracks builds the recently-played track list: current (if non-nil)
// first, followed by played entries excluding any duplicate of current.
func RecentTracks(current *model.Track, played []PlayedSong) []model.Track {
	out := make([]model.Track, 0, len(played)+1)
	if current != nil {
		out = append(out, *current)
	}
	for i := range played {
		if current != nil && played[i].Track.SameRecording(current) {
			continue
		}
		out = append(out, played[i].Track)
	}
	return out
}

// LoadPlayed reads history.json from path.
func LoadPlayed(path string) ([]PlayedSong, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var played []PlayedSong
	if err := json.Unmarshal(b, &played); err != nil {
		return nil, err
	}
	return played, nil
}

// SavePlayed marshals played and writes it atomically to path.
func SavePlayed(path string, played []PlayedSong) error {
	b, err := json.Marshal(played)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, b, 0o600)
}

// AsyncWriter serializes background history.json writes so an older write
// never overwrites a newer one.
type AsyncWriter struct {
	mu   sync.Mutex
	last int64
	gen  atomic.Int64
	wg   sync.WaitGroup
}

// Save marshals played synchronously and writes it to path on a background
// goroutine, skipping writes superseded by a later Save call.
func (w *AsyncWriter) Save(path string, played []PlayedSong) {
	b, err := json.Marshal(played)
	if err != nil {
		return
	}
	gen := w.gen.Add(1)
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.mu.Lock()
		defer w.mu.Unlock()
		if gen <= w.last {
			return
		}
		if writeFileAtomic(path, b, 0o600) == nil {
			w.last = gen
		}
	}()
}

// Wait blocks until all pending background writes have completed.
func (w *AsyncWriter) Wait() {
	w.wg.Wait()
}
