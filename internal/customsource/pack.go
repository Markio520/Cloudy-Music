package customsource

import (
	"context"
	"errors"
	"net/url"
)

// The signed subset is authoritative even when an adapter returns extra data.
type packSource struct {
	Source
	desc Descriptor
}

func (s *packSource) ID() string               { return s.desc.ID }
func (s *packSource) Descriptor() Descriptor   { return s.desc }
func (s *packSource) allows(c Capability) bool { return s.desc.Capabilities&c != 0 }
func (s *packSource) sameOrigin(raw string) *url.URL {
	if check, ok := s.Source.(interface{ sameOrigin(string) *url.URL }); ok && s.allows(CapCover) {
		return check.sameOrigin(raw)
	}
	return nil
}
func (s *packSource) Check(ctx context.Context) error {
	if !s.allows(CapCheck) {
		return errors.New("未授权连接测试")
	}
	return s.Source.Check(ctx)
}
func (s *packSource) Search(ctx context.Context, q string) ([]Track, error) {
	if !s.allows(CapSearch) {
		return nil, errors.New("未授权搜索")
	}
	tracks, err := s.Source.Search(ctx, q)
	for i := range tracks {
		tr := &tracks[i]
		tr.SourceID = s.ID()
		if !s.allows(CapLyrics) {
			tr.Lyrics = ""
		}
		if !s.allows(CapCover) {
			tr.CoverURL = ""
		}
		if !s.allows(CapDownload) {
			tr.Downloadable = false
		}
	}
	return tracks, err
}
func (s *packSource) Resolve(ctx context.Context, tr Track) (Result, error) {
	if !s.allows(CapResolve) {
		return Result{}, errors.New("未授权解析")
	}
	r, err := s.Source.Resolve(ctx, tr)
	if !s.allows(CapDownload) {
		r.Downloadable = false
	}
	return r, err
}
