package customsource

import (
	"context"
	"errors"
	"strconv"
)

// RecheckDownload refreshes catalogue consent for exactly the saved keys.
// A new search hit, even with the same title, can never replace a saved key.
func (m *Manager) RecheckDownload(ctx context.Context, t Track) (Track, error) {
	if m == nil || !t.Downloadable || t.Title == "" || t.SourceID == "" || t.Key == "" {
		return Track{}, errors.New("missing download identity")
	}
	candidates := t.Candidates
	if len(candidates) == 0 {
		candidates = []Candidate{{SourceID: t.SourceID, Key: t.Key, Downloadable: true}}
	}
	t.Candidates = nil
	all, stop := context.WithTimeout(ctx, m.total)
	defer stop()
	for _, s := range m.sources {
		if !supports(s, CapSearch|CapDownload|CapResolve) {
			continue
		}
		if t.PinnedSource != "" && s.ID() != t.PinnedSource || t.PinnedSource == "" && m.disableFailover && t.SourceID != s.ID() {
			continue
		}
		for _, c := range candidates {
			if !c.Downloadable || c.SourceID != s.ID() || c.Key == "" {
				continue
			}
			sub, cancel := context.WithTimeout(all, m.deadline(s))
			if m.waitSearch(sub, s) == nil {
				hits, err := s.Search(sub, t.Title)
				if err == nil && sub.Err() == nil {
					for _, tr := range hits {
						if tr.Key == "" && tr.ID > 0 {
							tr.Key = strconv.FormatInt(tr.ID, 10)
						}
						if !tr.Preview && tr.Key == c.Key && tr.Downloadable && normalized(tr.Title) == normalized(t.Title) {
							c.Codec, c.Bitrate, c.Attribution = tr.Codec, tr.Bitrate, tr.Attribution
							t.Candidates = append(t.Candidates, c)
							break
						}
					}
				}
			}
			cancel()
			break
		}
	}
	if len(t.Candidates) == 0 {
		return Track{}, errors.New("catalogue no longer permits download")
	}
	return t, ctx.Err()
}
