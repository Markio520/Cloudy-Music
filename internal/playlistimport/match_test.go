package playlistimport

import "testing"

func TestScoreCandidateRejectsDifferentArtistAndVersion(t *testing.T) {
	entry := Entry{Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000}

	// Same name, different artist must be rejected.
	if _, ok := ScoreCandidate(entry, MatchCandidate{
		SourceID: "s1", SourceKey: "1", Title: "晴天", Artists: []string{"翻唱歌手"}, DurationMS: 269000,
	}); ok {
		t.Fatal("expected different artist to be rejected")
	}

	// Different versions (live, cover, instrumental) must be rejected against original.
	for _, title := range []string{"晴天 (Live)", "晴天 (Cover)", "晴天 (伴奏)", "晴天 (Instrumental)"} {
		if _, ok := ScoreCandidate(entry, MatchCandidate{
			SourceID: "s1", SourceKey: "2", Title: title, Artists: []string{"周杰伦"}, DurationMS: 269000,
		}); ok {
			t.Fatalf("expected version %q to be rejected against original", title)
		}
	}

	// Duration outside 2000ms slack must be rejected.
	if _, ok := ScoreCandidate(entry, MatchCandidate{
		SourceID: "s1", SourceKey: "3", Title: "晴天", Artists: []string{"周杰伦"}, DurationMS: 272000,
	}); ok {
		t.Fatal("expected >2s duration delta to be rejected")
	}

	// Matching title, artist, album, duration scores 50+20+10+20 = 100.
	score, ok := ScoreCandidate(entry, MatchCandidate{
		SourceID: "s1", SourceKey: "4", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 270500,
	})
	if !ok || score != 100 {
		t.Fatalf("ScoreCandidate = (%d, %v), want (100, true)", score, ok)
	}
}

func TestClassifyOrderDedupAndStrongEvidence(t *testing.T) {
	entry := Entry{Title: "晴天", Artists: []string{"周杰伦"}, DurationMS: 269000}
	order := map[string]int{"src-b": 0, "src-a": 1}

	cands := []MatchCandidate{
		{SourceID: "src-a", SourceKey: "1", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000, Playable: true},
		{SourceID: "src-b", SourceKey: "2", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000, Playable: true},
		// Duplicate SourceID+SourceKey should be deduplicated.
		{SourceID: "src-b", SourceKey: "2", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000, Playable: true},
	}

	status, got := Classify(entry, cands, order)
	if status != StatusMatched {
		t.Fatalf("status = %q, want %q", status, StatusMatched)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2 (deduped)", len(got))
	}
	// Tied score: src-b ranks ahead of src-a per source order, not lexicographical order.
	src, key, playable := Chosen(status, got)
	if src != "src-b" || key != "2" || !playable {
		t.Fatalf("Chosen = (%q, %q, %v), want (src-b, 2, true)", src, key, playable)
	}

	// Missing artist on entry -> weak evidence -> pending (never auto-matched).
	noArtist := Entry{Title: "晴天"}
	stPending, _ := Classify(noArtist, cands[:1], order)
	if stPending != StatusPending {
		t.Fatalf("missing artist status = %q, want %q", stPending, StatusPending)
	}

	// Multiple distinct recordings (different albums) -> pending.
	multi := []MatchCandidate{
		{SourceID: "src-a", SourceKey: "1", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000},
		{SourceID: "src-b", SourceKey: "2", Title: "晴天", Artists: []string{"周杰伦"}, Album: "精选集", DurationMS: 269000},
	}
	if st, _ := Classify(entry, multi, order); st != StatusPending {
		t.Fatalf("multiple recordings status = %q, want %q", st, StatusPending)
	}

	// Exact source+key match beats everything and returns StatusMatched.
	withSource := Entry{Title: "晴天", Artists: []string{"周杰伦"}, SourceID: "src-a", SourceKey: "1"}
	stExact, exactCands := Classify(withSource, multi, order)
	if stExact != StatusMatched || exactCands[0].SourceID != "src-a" || exactCands[0].Score != 1000 {
		t.Fatalf("exact source match = (%q, %+v)", stExact, exactCands)
	}
}

func TestQueryText(t *testing.T) {
	if got := QueryText(Entry{Title: " 晴天 ", Artists: []string{" 周杰伦 "}}); got != "晴天 周杰伦" {
		t.Fatalf("QueryText = %q", got)
	}
	if got := QueryText(Entry{Title: " 晴天 "}); got != "晴天" {
		t.Fatalf("QueryText(no artist) = %q", got)
	}
}
