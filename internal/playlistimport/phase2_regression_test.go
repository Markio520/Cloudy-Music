package playlistimport

import (
	"testing"
	"unicode/utf8"
)

func TestClassifyMergesDurationBoundaryAndMissingMetadata(t *testing.T) {
	entry := Entry{Title: "晴天", Artists: []string{"周杰伦"}, DurationMS: 240000}
	order := map[string]int{"src-a": 0, "src-b": 1}

	// 239999ms and 240001ms are 2ms apart across the 2000ms bucket boundary;
	// they represent the same recording and must auto-match.
	boundaryCands := []MatchCandidate{
		{SourceID: "src-a", SourceKey: "1", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 239999, Playable: true},
		{SourceID: "src-b", SourceKey: "2", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 240001, Playable: true},
	}
	if st, got := Classify(entry, boundaryCands, order); st != StatusMatched || len(got) != 2 {
		t.Fatalf("boundary Classify = (%q, len=%d), want (%q, 2)", st, len(got), StatusMatched)
	}

	// Secondary source missing album and duration must merge with primary source's recording.
	partialMeta := []MatchCandidate{
		{SourceID: "src-a", SourceKey: "1", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 240000, Playable: true},
		{SourceID: "src-b", SourceKey: "2", Title: "晴天", Artists: []string{"周杰伦"}, Album: "", DurationMS: 0, Playable: true},
	}
	if st, got := Classify(entry, partialMeta, order); st != StatusMatched || len(got) != 2 {
		t.Fatalf("partial-meta Classify = (%q, len=%d), want (%q, 2)", st, len(got), StatusMatched)
	}

	// Conflicting duration > 2000ms between two candidates (when entry has no duration) must stay pending.
	noDurEntry := Entry{Title: "晴天", Artists: []string{"周杰伦"}}
	conflictDur := []MatchCandidate{
		{SourceID: "src-a", SourceKey: "1", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 240000},
		{SourceID: "src-b", SourceKey: "2", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 245000},
	}
	if st, _ := Classify(noDurEntry, conflictDur, order); st != StatusPending {
		t.Fatalf("conflicting duration Classify = %q, want %q", st, StatusPending)
	}
}

func TestBaseTitleMultibyteDelimiters(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"晴天 (Live)", "晴天"},
		{"晴天（Live）", "晴天"},
		{"晴天【伴奏】", "晴天"},
		{"晴天 [Cover]", "晴天"},
		{"晴天（普通副标题）", "晴天（普通副标题）"},
	}
	for _, tc := range cases {
		got := BaseTitle(tc.in)
		if !utf8.ValidString(got) || got != tc.want {
			t.Fatalf("BaseTitle(%q) = %q (valid=%v), want %q", tc.in, got, utf8.ValidString(got), tc.want)
		}
	}
}
