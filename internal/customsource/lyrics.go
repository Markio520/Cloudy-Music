package customsource

import (
	"context"
	"strings"
	"time"
)

// Lyrics uses only the enabled candidates for this recording. Never look
// up a global queue ID, a local file or another artist's same-named song.
func (m *Manager) Lyrics(ctx context.Context, track Track) string {
	if m == nil {
		return ""
	}
	candidates := track.Candidates
	if len(candidates) == 0 {
		candidates = []Candidate{{SourceID: track.SourceID, Key: track.Key}}
	}
	for _, c := range candidates {
		if ctx.Err() != nil {
			break
		}
		if c.Key == "" || track.PinnedSource != "" && c.SourceID != track.PinnedSource {
			continue
		}
		for _, s := range m.sources {
			p, ok := s.(LyricsProvider)
			if !ok || !supports(s, CapLyrics) || s.ID() != c.SourceID {
				continue
			}
			sub, stop := context.WithTimeout(ctx, min(m.deadline(s), 4*time.Second))
			var text string
			err := m.guarded(func() (err error) {
				text, err = p.Lyrics(sub, Track{Key: c.Key, Title: track.Title, Artists: track.Artists, DurationMS: track.DurationMS})
				return err
			})
			valid := err == nil && sub.Err() == nil && strings.TrimSpace(text) != ""
			stop()
			if valid {
				return text
			}
			break
		}
	}
	return ""
}
