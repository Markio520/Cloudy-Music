package customsource

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"
)

type cover2bSource struct {
	id       string
	tracks   []Track
	origin   string
	searches int
	resolves int
}

func (s *cover2bSource) Name() string { return s.id }
func (s *cover2bSource) ID() string   { return s.id }
func (s *cover2bSource) Search(context.Context, string) ([]Track, error) {
	s.searches++
	return s.tracks, nil
}
func (s *cover2bSource) Resolve(context.Context, Track) (Result, error) {
	s.resolves++
	return Result{URL: s.id}, nil
}
func (s *cover2bSource) Check(context.Context) error { return nil }
func (s *cover2bSource) sameOrigin(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || u.Host != s.origin {
		return nil
	}
	return u
}

// merge 必须在两个分支都记下实际供图的来源和曲目键。
func TestCoverSourceRecordedOnMergeRound2B(t *testing.T) {
	a := Track{Key: "10", Title: "Moon", Artists: []string{"Lee"}, DurationMS: 70000}
	b := Track{Key: "77", Title: "Moon", Artists: []string{"Lee"}, DurationMS: 70000, CoverURL: "http://b.example/a?signature=SECRET"}
	m := Manager{sources: []Source{&cover2bSource{id: "a"}, &cover2bSource{id: "b"}}}
	got := m.merge([][]Track{{a}, {b}})
	if len(got) != 1 || len(got[0].Candidates) != 2 {
		t.Fatalf("merge: %+v", got)
	}
	if got[0].CoverSourceID != "b" || got[0].CoverKey != "77" || got[0].SourceID != "a" {
		t.Fatalf("cover source: %+v", got[0])
	}
	// 首个来源自己带封面时，那条路径也要设置。
	first := a
	first.CoverURL = "http://a.example/x?signature=SECRET"
	got2 := m.merge([][]Track{{first}, {}})
	if len(got2) != 1 || got2[0].CoverSourceID != "a" || got2[0].CoverKey != "10" {
		t.Fatalf("first branch cover source: %+v", got2)
	}
	// 远端 JSON 不能写这两个宿主字段。
	raw, _ := json.Marshal(Track{Title: "x"})
	if strings.Contains(string(raw), "coverSourceId") || strings.Contains(string(raw), "coverKey") {
		t.Fatalf("host cover fields leaked to JSON: %s", raw)
	}
}

// 重新解析只能问指定来源；返回的封面地址还须同源。
func TestCoverForOnlyNamedSameOriginRound2B(t *testing.T) {
	a := &cover2bSource{id: "a", origin: "good.example",
		tracks: []Track{{Key: "1", CoverURL: "http://evil.example/x.jpg"}}}
	b := &cover2bSource{id: "b", origin: "b.example", tracks: []Track{{Key: "1", CoverURL: "http://b.example/x.jpg"}}}
	m := &Manager{sources: []Source{a, b}, timeout: time.Second, total: time.Second}
	if _, err := m.CoverFor(t.Context(), "a", "1", "title", "artist"); err == nil {
		t.Fatal("cross-origin cover was accepted")
	}
	if a.searches == 0 || b.searches != 0 {
		t.Fatalf("searched wrong sources: a=%d b=%d", a.searches, b.searches)
	}
	a.tracks[0].CoverURL = "http://good.example/x.jpg"
	got, err := m.CoverFor(t.Context(), "a", "1", "title", "artist")
	if err != nil || got != "http://good.example/x.jpg" {
		t.Fatalf("same-origin cover: %q %v", got, err)
	}
	if b.searches != 0 {
		t.Fatal("CoverFor broadcast to another source")
	}
	if _, err := m.CoverFor(t.Context(), "a", "1", "title", "artist"); err != nil {
		t.Fatalf("second lookup: %v", err)
	}
}

// SearchPlayable 的 publish 会把主源换成可播放的候选；供图来源不能被改掉。
func TestSearchPlayableKeepsCoverSourceRound2B(t *testing.T) {
	withCover := Track{Key: "10", Title: "Moon", Artists: []string{"Lee"}, DurationMS: 70000,
		CoverURL: "http://a.example/x.jpg?signature=SECRET"}
	noCover := Track{Key: "77", Title: "Moon", Artists: []string{"Lee"}, DurationMS: 70000}
	a := &cover2bSource{id: "a", tracks: []Track{withCover}}
	b := &cover2bSource{id: "b", tracks: []Track{noCover}}
	m := &Manager{sources: []Source{a, b}, timeout: time.Second, total: time.Second}
	open := func(_ context.Context, r Result) (int64, error) {
		if r.URL == "a" {
			return 0, context.DeadlineExceeded
		}
		return 320000, nil
	}
	got, err := m.SearchPlayable(t.Context(), "Moon", open, nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("search playable: %v %+v", err, got)
	}
	if got[0].SourceID != "b" || got[0].CoverSourceID != "a" || got[0].CoverKey != "10" {
		t.Fatalf("primary swap lost the cover source: %+v", got[0])
	}
}

// 没有封面不影响搜索播放结果的发布。
func TestSearchPlayableWithoutCoverRound2B(t *testing.T) {
	a := &cover2bSource{id: "a", tracks: []Track{{Key: "1", Title: "NoCover", Artists: []string{"Lee"}, DurationMS: 1000}}}
	m := &Manager{sources: []Source{a}, timeout: time.Second, total: time.Second}
	got, err := m.SearchPlayable(t.Context(), "NoCover", func(context.Context, Result) (int64, error) { return 1000, nil }, nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("cover-less playable: %v %+v", err, got)
	}
	if got[0].CoverURL != "" || got[0].CoverSourceID != "" {
		t.Fatalf("unexpected cover fields: %+v", got[0])
	}
}
