package customsource

import (
	"context"
	"errors"
	"time"
)

func matchingDuration(ms, want int64) bool {
	return ms > 0 && ms <= 86400000 && (want == 0 || (ms >= want-2000 && ms <= want+2000))
}

// SearchPlayable publishes only recordings and source choices whose first
// audio frame was decoded. Catalogue-only clients can still call Search.
// Probe failures must not cool down unrelated songs or trigger more searches.
func (m *Manager) SearchPlayable(ctx context.Context, query string, open func(context.Context, Result) (int64, error), progress func([]Track)) ([]Track, error) {
	return m.SearchPlayableFor(ctx, "", query, open, progress)
}

// SearchPlayableFor scopes search and audio probing strictly to sourceID when
// non-empty, ensuring no queries or resolve/audio probes ever touch other sources.
func (m *Manager) SearchPlayableFor(ctx context.Context, sourceID, query string, open func(context.Context, Result) (int64, error), progress func([]Track)) ([]Track, error) {
	if m == nil || len(m.sources) == 0 {
		return nil, errors.New("no enabled sources")
	}
	sources := map[string]Source{}
	for _, s := range m.sources {
		if sourceID != "" && s.ID() != sourceID {
			continue
		}
		sources[s.ID()] = s
	}
	if sourceID != "" && len(sources) == 0 {
		return nil, errNoSource
	}
	gen := m.beginSearch()
	all, cancel := context.WithTimeout(ctx, m.total)
	defer cancel()
	updates := make(chan []Track)
	finished := make(chan error, 1)
	go func() {
		finished <- m.guarded(func() error {
			_, err := m.SearchProgressFor(all, sourceID, query, func(tracks []Track) {
				select {
				case updates <- tracks:
				case <-all.Done():
				}
			})
			return err
		})
	}()

	// A later reply may add a duration to an untagged recording. Check that
	// stricter constraint too, without probing unchanged candidates again.
	type ref struct {
		source, key string
		duration    int64
	}
	type result struct {
		ref
		ms            int64
		err           error
		recordFailure bool
		epoch         uint64
	}
	const parallel = 4
	checked := map[ref]int64{}
	busy := map[string]bool{}
	done := make(chan result, parallel)
	var ranked, visible []Track
	publish := func() {
		visible = nil
		for _, t := range ranked {
			candidates := t.Candidates
			t.Candidates = nil
			t.Downloadable = false
			for _, c := range candidates {
				if sourceID != "" && c.SourceID != sourceID {
					continue
				}
				if m.disableFailover && c.SourceID != t.SourceID {
					continue
				}
				if ms := checked[ref{c.SourceID, c.Key, t.DurationMS}]; ms > 0 {
					if t.DurationMS == 0 && len(t.Candidates) > 0 {
						first := t.Candidates[0]
						if !matchingDuration(ms, checked[ref{first.SourceID, first.Key, 0}]) {
							continue
						}
					}
					t.Candidates = append(t.Candidates, c)
					t.Downloadable = t.Downloadable || c.Downloadable
				}
			}
			if len(t.Candidates) == 0 {
				continue
			}
			first := t.Candidates[0]
			if t.DurationMS == 0 {
				t.DurationMS = checked[ref{first.SourceID, first.Key, 0}]
			}
			// 这里只换音频主源；CoverSourceID/CoverKey（实际供图来源）保持不变。
			t.SourceID, t.Key, t.Codec, t.Bitrate, t.Attribution = first.SourceID, first.Key, first.Codec, first.Bitrate, first.Attribution
			visible = append(visible, t)
		}
		m.mu.Lock()
		for _, t := range visible {
			delete(m.failed, t.cooldownID())
		}
		m.mu.Unlock()
		if progress != nil && ctx.Err() == nil {
			progress(visible)
		}
	}
	for all.Err() == nil {
		// Prefer the best-ranked songs and keep at most one request per service
		// in flight, so one slow provider cannot occupy all the workers.
		for _, t := range ranked {
			if len(busy) >= parallel {
				break
			}
			for _, c := range t.Candidates {
				if sourceID != "" && c.SourceID != sourceID {
					continue
				}
				id := ref{c.SourceID, c.Key, t.DurationMS}
				if _, seen := checked[id]; seen || !supports(sources[c.SourceID], CapResolve) || busy[c.SourceID] || !m.available(c.SourceID) || m.disableFailover && c.SourceID != t.SourceID {
					continue
				}
				checked[id] = 0
				busy[c.SourceID] = true
				go func() {
					s := sources[c.SourceID]
					attempt, stop := context.WithTimeout(all, min(m.deadline(s), 6*time.Second))
					defer stop()
					epoch := m.beginHealth(c.SourceID)
					q := m.candidateQuery(t, c, false)
					r, err := m.resolve(attempt, s, q)
					name := r.SourceName
					if name == "" {
						name = s.Name()
					}
					m.applyQuality(&r, name)
					if r.DurationMS == 0 {
						r.DurationMS = t.DurationMS
					}
					var ms int64
					openFailed := false
					// The opener verifies decoded duration against r.DurationMS. Check resolver metadata against the catalogue first.
					if err == nil && !r.Preview && (r.DurationMS == 0 || matchingDuration(r.DurationMS, t.DurationMS)) && attempt.Err() == nil {
						err = m.guarded(func() (err error) {
							ms, err = open(attempt, r)
							return err
						})
						if err != nil {
							openFailed = true
						}
					}
					if err == nil && ms <= 0 {
						err = errors.New("audio validation failed")
						openFailed = true
					}
					recordFailure := !openFailed && sourceFailure(err)
					if err != nil || attempt.Err() != nil {
						if attempt.Err() != nil {
							err = attempt.Err()
							recordFailure = sourceFailure(err)
						}
						ms = 0
					}
					done <- result{id, ms, err, recordFailure, epoch}
				}()
				if len(busy) >= parallel {
					break
				}
			}
		}
		if finished == nil && len(busy) == 0 {
			break
		}
		select {
		case <-all.Done():
		case err := <-finished:
			if err != nil && all.Err() == nil {
				return nil, err
			}
			finished = nil
		case ranked = <-updates:
			publish()
		case r := <-done:
			delete(busy, r.source)
			if r.ms > 0 {
				checked[r.ref] = r.ms
				m.recordSuccess(r.source, r.epoch)
				publish()
			} else if r.recordFailure && !parentCanceled(ctx) {
				m.record(r.source, r.err)
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(visible) == 0 && all.Err() != nil {
		return nil, all.Err()
	}
	m.mu.Lock()
	if gen == m.searchGen {
		m.recent = visible
	}
	m.mu.Unlock()
	return visible, nil
}
