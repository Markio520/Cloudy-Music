package customsource

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

const (
	searchLimit = 200
	searchBytes = 4 << 20
)

func (s *httpSource) Search(ctx context.Context, query string) ([]Track, error) {
	var response struct {
		// A fixed array bounds allocations even if a server ignores limit.
		Tracks *[searchLimit]Track `json:"tracks"`
	}
	if err := post(ctx, s.search, map[string]any{"query": query, "limit": searchLimit}, &response, searchBytes); err != nil {
		return nil, err
	}
	if response.Tracks == nil {
		return nil, errors.New("expected a tracks array")
	}
	var tracks []Track
	for _, tr := range response.Tracks {
		tr.Title = strings.TrimSpace(tr.Title)
		if tr.Preview || tr.ID <= 0 || tr.Title == "" || tr.DurationMS < 0 || tr.DurationMS > 24*60*60*1000 {
			continue
		}
		if tr.CoverURL != "" && s.sameOrigin(tr.CoverURL) == nil {
			tr.CoverURL = ""
		}
		// Only the listener's settings may choose a requested quality.
		tr.Quality = ""
		tr.Key = strconv.FormatInt(tr.ID, 10)
		tr.Attribution = ""
		tr.SourceID = s.ID()
		tracks = append(tracks, tr)
	}
	return tracks, nil
}

// GlobalID is a positive surrogate for existing queue and SQLite keys.
// SourceID and Key are always persisted as the authoritative pair.
func GlobalID(source, key string) int64 {
	sum := sha256.Sum256([]byte(source + "\x00" + key))
	return int64(binary.BigEndian.Uint64(sum[:])&((1<<62)-1)) | 1<<62
}

func normalized(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(norm.NFKC.String(s))), " ")
}

// sameArtists reports whether both credit the same performers: the same names
// in any order, each folded as a name is. One name fewer, one name more or a
// different name is a different recording's credit, and stays apart.
func sameArtists(a, b []string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	folded := func(names []string) ([]string, bool) {
		out := make([]string, 0, len(names))
		for _, name := range names {
			f := normalized(name)
			if f == "" {
				return nil, false
			}
			out = append(out, f)
		}
		slices.Sort(out)
		return out, true
	}
	left, ok := folded(a)
	if !ok {
		return false
	}
	right, ok := folded(b)
	if !ok {
		return false
	}
	return slices.Equal(left, right)
}

// withinSlack reports whether two durations are as close as one recording
// reported by two catalogues gets: the two seconds search.go has always used.
func withinSlack(a, b int64) bool {
	d := a - b
	return d >= -2000 && d <= 2000
}

// recordingDurationFits reports whether b's duration fits the recording a
// names: within the slack of a's own duration, or of any candidate the group
// already holds. A side that did not say is no judgement, as before.
//
// The candidates are what makes this right: a group keeps the duration of the
// first source that named the recording, and a second source may report it a
// few hundred milliseconds longer. Judging that second source by the group's
// duration alone would reject a candidate the two-second rule accepts.
func recordingDurationFits(a *Track, b Track) bool {
	if b.DurationMS <= 0 {
		return true
	}
	if a.DurationMS <= 0 && len(a.Candidates) == 0 {
		return true
	}
	if a.DurationMS > 0 && withinSlack(a.DurationMS, b.DurationMS) {
		return true
	}
	for _, c := range a.Candidates {
		if c.DurationMS <= 0 {
			// This member never said how long it plays: nothing to judge by.
			return true
		}
		if withinSlack(c.DurationMS, b.DurationMS) {
			return true
		}
	}
	return false
}

func matching(a, b Track) bool {
	if a.SourceID == b.SourceID {
		return false
	}
	if len(a.Artists) == 0 || len(b.Artists) == 0 {
		return false
	}
	if !recordingDurationFits(&a, b) {
		return false
	}
	return normalized(a.Title) == normalized(b.Title) &&
		sameArtists(a.Artists, b.Artists) &&
		(a.Album == "" || b.Album == "" || normalized(a.Album) == normalized(b.Album))
}

func (m *Manager) merge(replies [][]Track) []Track {
	var out []Track
	seen := map[[2]string]bool{}
	titles := map[string][]int{}
	for i, tracks := range replies {
		for _, t := range tracks {
			src := m.sources[i]
			if t.Preview || !supports(src, CapSearch) {
				continue
			}
			if !supports(src, CapCover) {
				t.CoverURL = ""
			}
			if !supports(src, CapLyrics) {
				t.Lyrics = ""
			}
			if !supports(src, CapDownload) {
				t.Downloadable = false
			}
			t.SourceID = src.ID()
			if t.Key == "" && t.ID > 0 {
				t.Key = strconv.FormatInt(t.ID, 10)
			}
			if t.Key == "" || t.Title == "" || strings.Contains(t.Key, "://") || strings.ContainsAny(t.Key, "\x00") {
				continue
			}
			ref := [2]string{t.SourceID, t.Key}
			if seen[ref] {
				continue
			}
			seen[ref] = true
			// Each candidate keeps its own source's duration: the aggregate's
			// duration is the first source's, and judging another source by it
			// would reject a take the two-second rule accepts.
			c := t.asCandidate(t.SourceID)
			t.Candidates = []Candidate{c}
			t.ID = GlobalID(t.SourceID, t.Key)
			if t.CoverURL != "" {
				t.CoverSourceID = t.SourceID
				t.CoverKey = t.Key
			}
			title := normalized(t.Title)
			merged := false
			for _, j := range titles[title] {
				a := &out[j]
				if !matching(*a, t) {
					continue
				}
				duplicate := false
				for _, v := range a.Candidates {
					if v.SourceID == t.SourceID {
						duplicate = true
					}
				}
				if duplicate {
					continue
				}
				a.Candidates = append(a.Candidates, c)
				a.ID = min(a.ID, t.ID)
				a.Downloadable = a.Downloadable || t.Downloadable
				a.Original = a.Original || t.Original
				if strings.TrimSpace(a.Lyrics) == "" {
					a.Lyrics = t.Lyrics
				}
				if a.DurationMS == 0 && t.DurationMS > 0 {
					a.DurationMS = t.DurationMS
				}
				if a.CoverURL == "" && t.CoverURL != "" {
					a.CoverURL = t.CoverURL
					a.CoverSourceID = t.SourceID
					a.CoverKey = t.Key
				}
				if a.Album == "" && t.Album != "" {
					a.Album = t.Album
				}
				merged = true
				break
			}
			if !merged && len(out) < 1000 {
				titles[title] = append(titles[title], len(out))
				out = append(out, t)
			}
		}
	}
	return out
}

func (m *Manager) Search(ctx context.Context, q string) ([]Track, error) {
	if m == nil {
		return nil, errors.New("no enabled sources")
	}
	gen := m.beginSearch()
	tracks, err := m.SearchProgress(ctx, q, nil)
	if m != nil && err == nil {
		m.mu.Lock()
		if gen == m.searchGen {
			m.recent = tracks
		}
		m.mu.Unlock()
	}
	return tracks, err
}

func (m *Manager) beginSearch() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.searchGen++
	return m.searchGen
}

// Recent finds a global ID without sending an internal hash to a remote API.
func (m *Manager) Recent(id int64) (Track, bool) {
	if m != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, t := range m.recent {
			if t.ID == id {
				return t, true
			}
		}
	}
	return Track{}, false
}

// Keep explicit original credits even if a different catalogue supplied
// the playable release. Never promote a different title on credit alone.
func (m *Manager) ranked(replies [][]Track, q string) []Track {
	tracks := m.merge(replies)
	if q != "" {
		needle := normalized(q)
		originals := map[string]bool{}
		for _, t := range tracks {
			if t.Original && len(t.Artists) > 0 {
				title, _, _ := strings.Cut(normalized(t.Title), "-《")
				if title == needle || strings.HasPrefix(title, needle+" (") {
					originals[normalized(t.Artists[0])] = true
				}
			}
		}
		rank := func(t Track) int {
			title := normalized(t.Title)
			if title == needle || strings.HasPrefix(title, needle+"-《") {
				if t.Original {
					return 0
				}
				if len(t.Artists) > 0 && originals[normalized(t.Artists[0])] {
					return 1
				}
				return 2
			}
			if strings.Contains(title, needle) {
				return 3
			}
			return 4
		}
		slices.SortStableFunc(tracks, func(a, b Track) int { return rank(a) - rank(b) })
	}
	return tracks
}

// SearchProgress publishes immutable snapshots in priority order as replies arrive.
func (m *Manager) SearchProgress(ctx context.Context, q string, progress func([]Track)) ([]Track, error) {
	return m.SearchProgressFor(ctx, "", q, progress)
}

// SearchProgressFor searches all enabled sources when sourceID is empty, or
// strictly only the specified sourceID when non-empty so single-source searches
// never send queries to any other service.
func (m *Manager) SearchProgressFor(ctx context.Context, sourceID, q string, progress func([]Track)) ([]Track, error) {
	if m == nil || len(m.sources) == 0 {
		return nil, errors.New("no enabled sources")
	}
	all, cancel := context.WithTimeout(ctx, m.total)
	defer cancel()
	type reply struct {
		i   int
		t   []Track
		err error
	}
	ch := make(chan reply, len(m.sources))
	jobs := make(chan int, len(m.sources))
	matched := 0
	searchable := 0
	for i, s := range m.sources {
		if sourceID != "" && s.ID() != sourceID {
			continue
		}
		matched++
		if !supports(s, CapSearch) {
			continue
		}
		searchable++
		if m.available(s.ID()) {
			jobs <- i
		}
	}
	count := len(jobs)
	if sourceID != "" && matched == 0 {
		return nil, errors.New("no matching source enabled")
	}
	if searchable == 0 {
		return nil, errors.New("no searchable sources")
	}
	if count == 0 {
		return nil, errors.New("sources temporarily unavailable")
	}
	close(jobs)
	for range min(4, count) {
		go func() {
			for i := range jobs {
				if all.Err() != nil {
					return
				}
				s := m.sources[i]
				if !m.available(s.ID()) {
					// The source may have been cooled while this request was
					// queued; report it as unavailable without hitting upstream.
					ch <- reply{i, nil, errors.New("sources temporarily unavailable")}
					continue
				}
				sub, stop := context.WithTimeout(all, m.deadline(s))
				epoch := m.beginHealth(s.ID())
				err := m.waitSearch(sub, s)
				var tracks []Track
				if err == nil {
					if !m.available(s.ID()) {
						// A concurrent request may have cooled the source while
						// this worker waited for its throttle slot; never issue
						// an upstream request during cooldown.
						stop()
						ch <- reply{i, nil, errors.New("sources temporarily unavailable")}
						continue
					}
					tracks, err = s.Search(sub, strings.TrimSpace(q))
				}
				if sub.Err() != nil {
					err = sub.Err()
				}
				stop()
				if err == nil {
					m.recordSuccess(s.ID(), epoch)
				} else if !parentCanceled(ctx) {
					m.record(s.ID(), err)
				}
				ch <- reply{i, tracks, err}
			}
		}()
	}
	replies := make([][]Track, len(m.sources))
	var last error
	var ok bool
	for range count {
		select {
		case <-all.Done():
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if ok {
				return m.ranked(replies, q), nil
			}
			return nil, all.Err()
		case r := <-ch:
			if r.err != nil {
				last = r.err
				if m.logf != nil {
					m.logf("[customsource] source=%d search failed", r.i+1)
				}
				continue
			}
			ok = true
			replies[r.i] = r.t
			if progress != nil && ctx.Err() == nil {
				progress(m.ranked(replies, q))
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !ok {
		return nil, last
	}
	return m.ranked(replies, q), nil
}
