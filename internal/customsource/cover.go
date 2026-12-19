package customsource

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// CoverFor resolves a fresh cover URL for a track whose persisted cover is a
// stable reference. It asks the same source that owns the track, searching by
// its title and first artist, and returns the cover of the result with the
// same source-local key. The returned URL may be short-lived: use it without
// printing or storing it.
func (m *Manager) CoverFor(ctx context.Context, sourceID, key, title, artist string) (string, error) {
	if m == nil || sourceID == "" || key == "" {
		return "", errors.New("no cover source")
	}
	for _, s := range m.sources {
		if !supports(s, CapCover|CapSearch) || s.ID() != sourceID || !m.available(sourceID) {
			continue
		}
		if provider, ok := s.(*lxSource); ok {
			if raw, err := provider.Cover(ctx, key); err == nil {
				return raw, nil
			}
		}
		queries := []string{strings.TrimSpace(title + " " + artist), strings.TrimSpace(title)}
		for _, q := range queries {
			if q == "" || ctx.Err() != nil {
				continue
			}
			tracks, err := s.Search(ctx, q)
			if err != nil {
				continue
			}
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
