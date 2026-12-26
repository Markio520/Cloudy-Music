package customsource

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

// TrackKey returns the composite cross-source identity pair (SourceID, Key),
// ensuring tracks from different sources that happen to share the same numeric
// ID never collide.
func TrackKey(sourceID, key string) [2]string {
	return [2]string{sourceID, key}
}

// LosslessPath reports whether path has a lossless audio extension (.flac or .wav).
func LosslessPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac", ".wav":
		return true
	}
	return false
}

// SearchCredits extracts the set of (SourceID, Key) pairs marked Original in a
// search snapshot.
func SearchCredits(found []Track) map[[2]string]bool {
	var credits map[[2]string]bool
	for _, t := range found {
		if t.Original && t.SourceID != "" && t.Key != "" {
			if credits == nil {
				credits = make(map[[2]string]bool)
			}
			credits[TrackKey(t.SourceID, t.Key)] = true
		}
	}
	return credits
}

// MergeTracksWithDedup merges multiple track lists while protecting against
// cross-source same-numeric-ID collisions: deduplication keys strictly on
// (SourceID, Key) rather than raw numeric ID.
func MergeTracksWithDedup(lists ...[]Track) []Track {
	var out []Track
	seen := make(map[[2]string]bool)
	for _, list := range lists {
		for _, t := range list {
			k := TrackKey(t.SourceID, t.Key)
			if t.SourceID != "" && t.Key != "" {
				if seen[k] {
					continue
				}
				seen[k] = true
			}
			out = append(out, t)
		}
	}
	return out
}

// SearchGuard tracks stale-generation cancellation, scope, failure state, and
// per-search rejected candidates for progressive catalog/search requests.
type SearchGuard struct {
	Originals map[[2]string]bool
	Gen       int
	Cancel    context.CancelFunc
	Query     string
	Scope     string
	Failed    bool
	Rejected  map[[2]string]bool
}

// Clear increments the generation, cancels any in-flight request, and resets
// per-request state.
func (g *SearchGuard) Clear() {
	g.Gen++
	if g.Cancel != nil {
		g.Cancel()
	}
	g.Cancel = nil
	g.Failed = false
	g.Rejected = nil
	g.Originals = nil
	g.Query = ""
	g.Scope = ""
}

// Begin resets previous state, starts a new cancellable context for (query, scope),
// and returns the context and generation token.
func (g *SearchGuard) Begin(parent context.Context, query, scope string) (context.Context, int) {
	if parent == nil {
		parent = context.Background()
	}
	g.Clear()
	g.Query = query
	g.Scope = scope
	ctx, cancel := context.WithCancel(parent)
	g.Cancel = cancel
	return ctx, g.Gen
}

// IsActive reports whether gen still matches the current in-flight request.
func (g *SearchGuard) IsActive(gen int) bool {
	return g.Gen == gen && g.Cancel != nil
}

// IsCurrent reports whether gen matches the latest request generation.
func (g *SearchGuard) IsCurrent(gen int) bool {
	return g.Gen == gen
}

// Finish marks a request generation complete if it is still current, clearing
// Cancel and recording whether err was a non-cancellation failure. Returns
// false if gen is stale.
func (g *SearchGuard) Finish(gen int, err error) bool {
	if g.Gen != gen {
		return false
	}
	g.Cancel = nil
	g.Failed = err != nil && !errors.Is(err, context.Canceled)
	return true
}

// RejectCandidates marks failed candidates as rejected for the current search
// (restricted to pinnedSource when non-empty). Returns true if any new
// candidate was added to the rejected set.
func (g *SearchGuard) RejectCandidates(candidates []Candidate, pinnedSource string) bool {
	if g.Rejected == nil {
		g.Rejected = make(map[[2]string]bool)
	}
	before := len(g.Rejected)
	for _, c := range candidates {
		if pinnedSource == "" || c.SourceID == pinnedSource {
			g.Rejected[TrackKey(c.SourceID, c.Key)] = true
		}
	}
	return len(g.Rejected) > before
}

// IsRejected reports whether (sourceID, key) has been rejected in this search.
func (g *SearchGuard) IsRejected(sourceID, key string) bool {
	return g.Rejected[TrackKey(sourceID, key)]
}

// MergeLocalAndRemote combines lossless local items (deduplicated by path and
// optionally filtered by query) with remote results. When query is non-empty,
// local matches are pinned before remote items so progressive remote replies
// never shift local items downward; when query is empty, remote items appear
// first followed by local items.
func MergeLocalAndRemote[T any](
	query string,
	localSlices [][]T,
	remote []T,
	getPath func(T) string,
	matchText func(T) string,
) (merged []T, localCount int) {
	var index CatalogSearch[T]
	return index.Merge(query, localSlices, remote, getPath, matchText)
}

// CatalogSearch reuses folded text for immutable library and download
// snapshots. Reset it when either input changes. No remote results or
// query-specific selections survive a call.
type CatalogSearch[T any] struct {
	rows []catalogRow[T]
}

type catalogRow[T any] struct {
	item *T
	path string
	text string
}

func (index *CatalogSearch[T]) Merge(query string, localSlices [][]T, remote []T,
	getPath func(T) string, matchText func(T) string) ([]T, int) {
	needle := strings.ToLower(strings.TrimSpace(query))
	total := 0
	for _, items := range localSlices {
		total += len(items)
	}
	// The unfiltered library needs no text index or extra selection pass.
	if needle == "" {
		result := make([]T, len(remote), len(remote)+total)
		copy(result, remote)
		seen := make(map[string]bool, total)
		for _, items := range localSlices {
			for _, item := range items {
				p := getPath(item)
				if !LosslessPath(p) || seen[p] {
					continue
				}
				seen[p] = true
				result = append(result, item)
			}
		}
		return result, len(result) - len(remote)
	}
	if index.rows == nil {
		index.rows = make([]catalogRow[T], 0, total)
		for _, items := range localSlices {
			for i := range items {
				path := getPath(items[i])
				if LosslessPath(path) {
					index.rows = append(index.rows, catalogRow[T]{&items[i], path, strings.ToLower(matchText(items[i]))})
				}
			}
		}
	}
	// Deduplicate after matching: two records of a file may have different
	// metadata. Copy only the matching tracks, with exact result capacity.
	var hits []*T
	seen := make(map[string]bool)
	for _, row := range index.rows {
		if strings.Contains(row.text, needle) && !seen[row.path] {
			seen[row.path] = true
			hits = append(hits, row.item)
		}
	}
	result := make([]T, len(hits)+len(remote))
	for i, item := range hits {
		result[i] = *item
	}
	copy(result[len(hits):], remote)
	return result, len(hits)
}

// BuildFilteredQueue builds a playback queue from items matching include,
// remapping selectedIndex to its new index in the filtered queue (or -1 if
// selectedIndex is out of bounds or excluded).
func BuildFilteredQueue[T any](items []T, selectedIndex int, include func(T) bool) (queue []T, startIndex int) {
	startIndex = -1
	queue = make([]T, 0, len(items))
	for i, item := range items {
		if include != nil && !include(item) {
			continue
		}
		if i == selectedIndex {
			startIndex = len(queue)
		}
		queue = append(queue, item)
	}
	return queue, startIndex
}
