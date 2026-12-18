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
	cooling := false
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
			if !m.available(s.ID()) {
				// Refreshing consent is still an upstream request; respect the
				// source's cooldown instead of hitting a rate-limited service.
				cooling = true
				break
			}
			sub, cancel := context.WithTimeout(all, m.deadline(s))
			epoch := m.beginHealth(s.ID())
			err := m.waitSearch(sub, s)
			if errors.Is(err, errSourceCooling) || (err == nil && !m.available(s.ID())) {
				// Cooled while this request waited for its throttle slot.
				cooling = true
				cancel()
				break
			}
			if err == nil {
				var hits []Track
				hits, err = s.Search(sub, t.Title)
				if err == nil && sub.Err() != nil {
					err = sub.Err()
				}
				if err == nil {
					m.recordSuccess(s.ID(), epoch)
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
			if err != nil && !parentCanceled(ctx) && sourceFailure(err) {
				m.record(s.ID(), err)
			}
			cancel()
			break
		}
	}
	if len(t.Candidates) == 0 {
		if cooling && ctx.Err() == nil {
			return Track{}, errors.New("sources temporarily unavailable")
		}
		return Track{}, errors.New("catalogue no longer permits download")
	}
	return t, ctx.Err()
}
