package customsource

import (
	"context"
	"errors"
	"testing"
)

func TestMergeTracksWithDedupPreservesCrossSourceSameNumericID(t *testing.T) {
	a := []Track{
		{ID: 1001, SourceID: "src-a", Key: "1001", Title: "Song A"},
		{ID: 1002, SourceID: "src-a", Key: "1002", Title: "Song A2"},
	}
	b := []Track{
		{ID: 1001, SourceID: "src-b", Key: "1001", Title: "Song B (same numeric ID)"},
		{ID: 1001, SourceID: "src-a", Key: "1001", Title: "Song A duplicate"},
	}

	merged := MergeTracksWithDedup(a, b)
	if len(merged) != 3 {
		t.Fatalf("len(merged) = %d, want 3 (cross-source same ID must not collapse)", len(merged))
	}
	if merged[0].SourceID != "src-a" || merged[1].SourceID != "src-a" || merged[2].SourceID != "src-b" {
		t.Fatalf("unexpected merged order: %+v", merged)
	}
}

func TestSearchGuardStaleGenerationAndRejection(t *testing.T) {
	var g SearchGuard
	ctx1, gen1 := g.Begin(context.Background(), "hello", "")
	if !g.IsActive(gen1) || !g.IsCurrent(gen1) {
		t.Fatal("gen1 should be active")
	}

	ctx2, gen2 := g.Begin(context.Background(), "world", "src-a")
	if ctx1.Err() == nil {
		t.Fatal("starting gen2 should cancel gen1 context")
	}
	if g.IsActive(gen1) || g.IsCurrent(gen1) {
		t.Fatal("gen1 should be stale after gen2 starts")
	}
	if !g.IsActive(gen2) || ctx2.Err() != nil {
		t.Fatal("gen2 should be active")
	}

	// Stale finish must be ignored.
	if g.Finish(gen1, errors.New("boom")) {
		t.Fatal("stale Finish should return false")
	}
	if g.Failed {
		t.Fatal("stale Finish should not mark Failed")
	}

	// Rejecting candidates with pinnedSource only rejects that source.
	cands := []Candidate{
		{SourceID: "src-a", Key: "1"},
		{SourceID: "src-b", Key: "1"},
	}
	if !g.RejectCandidates(cands, "src-a") {
		t.Fatal("expected RejectCandidates to add src-a")
	}
	if !g.IsRejected("src-a", "1") || g.IsRejected("src-b", "1") {
		t.Fatal("pinnedSource rejection leaked to other source")
	}

	if !g.Finish(gen2, context.Canceled) {
		t.Fatal("current Finish should return true")
	}
	if g.Failed {
		t.Fatal("context.Canceled should not mark Failed=true")
	}
}

func TestMergeLocalAndRemoteOrderingAndFilter(t *testing.T) {
	type item struct {
		name string
		path string
	}
	local1 := []item{
		{name: "Alpha Lossless", path: "/music/alpha.flac"},
		{name: "Alpha MP3", path: "/music/alpha.mp3"}, // non-lossless skipped
	}
	local2 := []item{
		{name: "Alpha Dup", path: "/music/alpha.flac"}, // duplicate path skipped
		{name: "Beta WAV", path: "/music/beta.wav"},
	}
	remote := []item{{name: "Remote Alpha"}}

	// With query: local lossless matches pinned above remote.
	merged, localCount := MergeLocalAndRemote(
		"alpha",
		[][]item{local1, local2},
		remote,
		func(x item) string { return x.path },
		func(x item) string { return x.name },
	)
	if localCount != 1 || len(merged) != 2 || merged[0].name != "Alpha Lossless" || merged[1].name != "Remote Alpha" {
		t.Fatalf("with query: merged=%+v localCount=%d", merged, localCount)
	}

	// Empty query: remote first, then all lossless local items.
	mergedEmpty, localCountEmpty := MergeLocalAndRemote(
		"",
		[][]item{local1, local2},
		remote,
		func(x item) string { return x.path },
		func(x item) string { return x.name },
	)
	if localCountEmpty != 2 || len(mergedEmpty) != 3 || mergedEmpty[0].name != "Remote Alpha" {
		t.Fatalf("empty query: merged=%+v localCount=%d", mergedEmpty, localCountEmpty)
	}
}

func TestBuildFilteredQueue(t *testing.T) {
	items := []string{"a", "b-skip", "c", "d"}
	q, idx := BuildFilteredQueue(items, 2, func(s string) bool { return s != "b-skip" })
	if len(q) != 3 || idx != 1 || q[idx] != "c" {
		t.Fatalf("BuildFilteredQueue = (%v, %d), want ([a c d], 1)", q, idx)
	}
	_, excludedIdx := BuildFilteredQueue(items, 1, func(s string) bool { return s != "b-skip" })
	if excludedIdx != -1 {
		t.Fatalf("excluded selectedIndex = %d, want -1", excludedIdx)
	}
}
