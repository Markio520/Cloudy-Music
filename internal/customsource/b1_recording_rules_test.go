package customsource

import (
	"context"
	"testing"
	"time"
)

// B1 复核（D-01）：聚合组只留首个候选的时长。组内另一条候选自己的时长
// 落在两秒容差内时，不得被组代表的时长误拒。
func TestCandidateKeepsItsOwnDuration(t *testing.T) {
	a := Track{SourceID: "a", Key: "1", Title: "One", Artists: []string{"A"}, Album: "X", DurationMS: 102500}
	b := Track{SourceID: "b", Key: "2", Title: "One", Artists: []string{"A"}, Album: "X", DurationMS: 101000}
	if !matching(a, b) {
		t.Fatal("the two sources name one recording within the two-second slack")
	}
	m := Manager{sources: []Source{
		searchFixture{recordingSource{"a", nil}, nil},
		searchFixture{recordingSource{"b", nil}, nil},
	}}
	merged := m.merge([][]Track{{a}, {b}})
	if len(merged) != 1 || len(merged[0].Candidates) != 2 {
		t.Fatalf("expected one recording with two candidates, got %+v", merged)
	}
	for _, c := range merged[0].Candidates {
		if c.DurationMS == 0 {
			t.Fatalf("candidate %s kept no duration of its own: %+v", c.SourceID, merged[0].Candidates)
		}
	}
	// The aggregate keeps the first source's duration; the second candidate
	// must still be judgeable by its own.
	target := Track{Title: "One", Artists: []string{"A"}, Album: "X", DurationMS: 100000}
	group := merged[0]
	if !recordingDurationFits(&group, target) {
		t.Fatal("the group refused a target the first candidate is within slack of")
	}
	for _, c := range group.Candidates {
		if c.SourceID == "b" && !withinSlack(candidateDuration(&group, c), target.DurationMS) {
			t.Fatalf("candidate b's own duration should sit within slack: %d vs %d", c.DurationMS, target.DurationMS)
		}
	}
	// A target further than the slack from every candidate is still refused.
	if recordingDurationFits(&group, Track{DurationMS: 400000}) {
		t.Fatal("a target four minutes off was accepted")
	}
}

// A group whose first source said nothing about the duration still lets a
// candidate that did say be judged by its own.
func TestRecordingDurationUsesCandidateWhenAggregateSilent(t *testing.T) {
	group := Track{SourceID: "a", Key: "1", Title: "One", Artists: []string{"A"},
		DurationMS: 0, Candidates: []Candidate{{SourceID: "a", Key: "1"}}}
	if !recordingDurationFits(&group, Track{DurationMS: 180000}) {
		t.Fatal("an unknown duration must not judge")
	}
	group.Candidates = []Candidate{{SourceID: "a", Key: "1", DurationMS: 180000}}
	if !recordingDurationFits(&group, Track{DurationMS: 181500}) {
		t.Fatal("candidate duration within slack refused")
	}
	if recordingDurationFits(&group, Track{DurationMS: 240000}) {
		t.Fatal("candidate duration far outside slack accepted")
	}
}

// B1 复核（D-02）：回退搜索不得因为时长为 0 就提前丢掉候选；能不能判时长
// 由 matching 自己决定，和验收口径一致。
func TestFallbackKeepsCandidateWithoutDuration(t *testing.T) {
	if !matching(Track{SourceID: "a", Title: "One", Artists: []string{"A"}},
		Track{SourceID: "b", Title: "One", Artists: []string{"A"}}) {
		t.Fatal("two sources that both omit the duration name one recording")
	}
	base := Track{SourceID: "gone", Title: "One", Artists: []string{"A"}}
	cand := Track{SourceID: "b", Title: "One", Artists: []string{"A"}}
	if !matching(base, cand) {
		t.Fatal("matching must accept unknown durations on both sides")
	}
}

func TestFallbackAcceptsUnknownDurationCandidate(t *testing.T) {
	m := Manager{timeout: time.Second, total: time.Second}
	var calls int
	m.sources = append(m.sources, searchFixture{recordingSource{"s", func(context.Context, Track) (Result, error) {
		calls++
		return Result{}, nil
	}}, []Track{{Title: "One", Key: "3", Artists: []string{"A"}}}})
	err := m.Try(t.Context(), Track{SourceID: "gone", Key: "2", Title: "One", Artists: []string{"A"}},
		func(context.Context, Result) error { return nil })
	if err != nil || calls != 1 {
		t.Fatalf("fallback dropped an unknown-duration candidate: calls=%d err=%v", calls, err)
	}
}

// B1 复核（D-03）：同一组歌手不同顺序、名字带空白，仍是同一批歌手；少一位、
// 多一位或换人仍必须拒绝。
func TestSameArtistsIgnoresOrderAndSpace(t *testing.T) {
	cases := []struct {
		name string
		a, b []string
		want bool
	}{
		{"order", []string{"A", "B"}, []string{"B", "A"}, true},
		{"space", []string{"A ", " B"}, []string{"A", "B"}, true},
		{"width", []string{"Ａ", "B"}, []string{"a", "b"}, true},
		{"fewer", []string{"A", "B"}, []string{"A"}, false},
		{"more", []string{"A"}, []string{"A", "B"}, false},
		{"other", []string{"A", "B"}, []string{"A", "C"}, false},
		{"empty-name", []string{"A", "  "}, []string{"A", ""}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameArtists(tc.a, tc.b); got != tc.want {
				t.Fatalf("sameArtists(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
	// The recording rule still needs the same performers: a duet is not a solo.
	if matching(Track{SourceID: "a", Title: "One", Artists: []string{"A", "B"}},
		Track{SourceID: "b", Title: "One", Artists: []string{"A"}}) {
		t.Fatal("a duet was merged with a solo")
	}
	if !matching(Track{SourceID: "a", Title: "One", Artists: []string{"A", "B"}},
		Track{SourceID: "b", Title: "One", Artists: []string{"B", "A"}}) {
		t.Fatal("the same two performers in another order are one credit")
	}
}

// The two-second slack and every other condition stay as they were: this is
// not a loosening. Live takes, covers and remixes are still refused.
func TestRecordingRulesStillStrict(t *testing.T) {
	base := Track{SourceID: "a", Key: "1", Title: "One", Artists: []string{"A"}, Album: "X", DurationMS: 180000}
	for _, other := range []Track{
		{SourceID: "b", Key: "2", Title: "One (Live)", Artists: []string{"A"}, Album: "X", DurationMS: 180000},
		{SourceID: "b", Key: "3", Title: "One", Artists: []string{"A"}, Album: "Live", DurationMS: 180000},
		{SourceID: "b", Key: "4", Title: "One", Artists: []string{"Z"}, Album: "X", DurationMS: 180000},
		{SourceID: "b", Key: "5", Title: "One", Artists: []string{"A"}, Album: "X", DurationMS: 185000},
		{SourceID: "b", Key: "6", Title: "Two", Artists: []string{"A"}, Album: "X", DurationMS: 180000},
	} {
		if matching(base, other) {
			t.Fatalf("accepted %+v", other)
		}
	}
	if !matching(base, Track{SourceID: "b", Key: "7", Title: "One", Artists: []string{"A"}, Album: "X", DurationMS: 181500}) {
		t.Fatal("refused a recording 1.5s off")
	}
}
