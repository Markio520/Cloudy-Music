package customsource

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

func coverQueries(title, artist string) []string {
	t := strings.TrimSpace(title)
	a := strings.TrimSpace(artist)
	var out []string
	if q := strings.TrimSpace(t + " " + a); q != "" {
		out = append(out, q)
	}
	if t != "" && (len(out) == 0 || out[0] != t) {
		out = append(out, t)
	}
	return out
}

func (m *Manager) coverContext(ctx context.Context, s Source) (context.Context, context.CancelFunc) {
	if d := m.deadline(s); d > 0 {
		return context.WithTimeout(ctx, d)
	}
	return ctx, func() {}
}

// CoverFor resolves a fresh cover URL for a track whose persisted cover is a
// stable reference. It asks the same source that owns the track, searching by
// its title and first artist, and returns the cover of the result with the
// same source-local key. The returned URL may be short-lived: use it without
// printing or storing it.
func (m *Manager) CoverFor(ctx context.Context, sourceID, key, title, artist string) (string, error) {
	if m == nil || sourceID == "" || key == "" {
		return "", errors.New("no cover source")
	}
	queries := coverQueries(title, artist)
	for _, s := range m.sources {
		if !supports(s, CapCover|CapSearch) || s.ID() != sourceID || !m.available(sourceID) {
			continue
		}
		if provider, ok := s.(*lxSource); ok {
			sub, cancel := m.coverContext(ctx, s)
			raw, err := provider.Cover(sub, key)
			cancel()
			if err == nil {
				return raw, nil
			}
		}
		for _, q := range queries {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if !m.available(sourceID) {
				break
			}
			sub, cancel := m.coverContext(ctx, s)
			epoch := m.beginHealth(sourceID)
			err := m.waitSearch(sub, s)
			if errors.Is(err, errSourceCooling) || (err == nil && !m.available(sourceID)) {
				cancel()
				break
			}
			var tracks []Track
			if err == nil {
				tracks, err = s.Search(sub, q)
				if err == nil && sub.Err() != nil {
					err = sub.Err()
				}
			}
			cancel()
			if err != nil {
				if !parentCanceled(ctx) && sourceFailure(err) {
					m.record(sourceID, err)
				}
				continue
			}
			m.recordSuccess(sourceID, epoch)
			for _, tr := range tracks {
				if tr.Key != key || tr.CoverURL == "" {
					continue
				}
				// 只有该来源同源的封面才可用，不接受其他主机的地址。
				if checker, ok := s.(interface{ sameOrigin(string) *url.URL }); !ok || checker.sameOrigin(tr.CoverURL) == nil {
					continue
				}
				return tr.CoverURL, nil
			}
		}
	}
	return "", errors.New("cover unavailable")
}
