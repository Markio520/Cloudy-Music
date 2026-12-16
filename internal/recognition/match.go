package recognition

import (
	"github.com/Markio520/Cloudy-Music/internal/netease"
	"time"
)

// Result is a catalog track and where the captured clip starts in it, if known.
type Result struct {
	Track   netease.Track
	Start   *time.Duration
	HeardAt time.Time // when the clip began to sound, if it was heard just now
}

// Position is where the song is at now, if it has gone on playing since it
// was heard; where it was heard once it would have ended.
func (r Result) Position(now time.Time) (time.Duration, bool) {
	if r.Start == nil {
		return 0, false
	}
	at := *r.Start
	if !r.HeardAt.IsZero() && now.After(r.HeardAt) {
		if on := at + now.Sub(r.HeardAt); r.Track.Duration <= 0 || on < r.Track.Length() {
			return on, true
		}
	}
	return at, true
}
