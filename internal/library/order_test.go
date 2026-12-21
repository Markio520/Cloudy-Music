package library

import (
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestMoveIDs(t *testing.T) {
	tests := []struct {
		name   string
		ids    []int64
		moving []int64
		before int64
		want   []int64
		ok     bool
	}{
		{
			name:   "single drag forward",
			ids:    []int64{1, 2, 3, 4, 5},
			moving: []int64{1},
			before: 4,
			want:   []int64{2, 3, 1, 4, 5},
			ok:     true,
		},
		{
			name:   "single drag backward",
			ids:    []int64{1, 2, 3, 4, 5},
			moving: []int64{4},
			before: 2,
			want:   []int64{1, 4, 2, 3, 5},
			ok:     true,
		},
		{
			name:   "multi drag preserves relative order",
			ids:    []int64{1, 2, 3, 4, 5},
			moving: []int64{3, 1}, // intentionally reversed in input
			before: 5,
			want:   []int64{2, 4, 1, 3, 5},
			ok:     true,
		},
		{
			name:   "move single to end",
			ids:    []int64{1, 2, 3, 4},
			moving: []int64{2},
			before: model.AtEnd,
			want:   []int64{1, 3, 4, 2},
			ok:     true,
		},
		{
			name:   "move multi to end",
			ids:    []int64{1, 2, 3, 4, 5},
			moving: []int64{4, 2},
			before: model.AtEnd,
			want:   []int64{1, 3, 5, 2, 4},
			ok:     true,
		},
		{
			name:   "duplicate IDs in moving slice",
			ids:    []int64{1, 2, 3, 4},
			moving: []int64{2, 2, 2},
			before: 4,
			want:   []int64{1, 3, 2, 4},
			ok:     true,
		},
		{
			name:   "invalid target missing",
			ids:    []int64{1, 2, 3},
			moving: []int64{1},
			before: 99,
			ok:     false,
		},
		{
			name:   "invalid target inside moving set",
			ids:    []int64{1, 2, 3},
			moving: []int64{1, 2},
			before: 2,
			ok:     false,
		},
		{
			name:   "empty list at end",
			ids:    nil,
			moving: []int64{1},
			before: model.AtEnd,
			want:   nil,
			ok:     true,
		},
		{
			name:   "empty list invalid target",
			ids:    nil,
			moving: []int64{1},
			before: 1,
			ok:     false,
		},
		{
			name:   "no-op move",
			ids:    []int64{1, 2, 3},
			moving: []int64{1},
			before: 2,
			want:   []int64{1, 2, 3},
			ok:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := MoveIDs(tc.ids, tc.moving, tc.before)
			if ok != tc.ok {
				t.Fatalf("MoveIDs ok=%v, want %v (got=%v)", ok, tc.ok, got)
			}
			if ok && !slices.Equal(got, tc.want) {
				t.Fatalf("MoveIDs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReorderTracks(t *testing.T) {
	t.Run("nil or empty playlist", func(t *testing.T) {
		if ReorderTracks(nil, []int64{1}, model.AtEnd) {
			t.Fatal("nil playlist should not reorder")
		}
		empty := &model.Playlist{}
		if ReorderTracks(empty, []int64{1}, model.AtEnd) {
			t.Fatal("empty playlist should not reorder")
		}
	})

	t.Run("duplicate track IDs refused", func(t *testing.T) {
		pl := &model.Playlist{
			Tracks: []model.Track{{ID: 1, Name: "A"}, {ID: 1, Name: "B"}, {ID: 2, Name: "C"}},
		}
		if ReorderTracks(pl, []int64{1}, model.AtEnd) {
			t.Fatal("reordered ambiguous duplicate IDs")
		}
		if pl.Tracks[0].Name != "A" || pl.Tracks[1].Name != "B" {
			t.Fatalf("playlist mutated on ambiguous IDs: %+v", pl.Tracks)
		}
	})

	t.Run("no-op move returns false", func(t *testing.T) {
		pl := &model.Playlist{
			Tracks: []model.Track{{ID: 1}, {ID: 2}, {ID: 3}},
		}
		if ReorderTracks(pl, []int64{1}, 2) {
			t.Fatal("no-op move returned true")
		}
	})

	t.Run("invalid target returns false", func(t *testing.T) {
		pl := &model.Playlist{
			Tracks: []model.Track{{ID: 1}, {ID: 2}, {ID: 3}},
		}
		if ReorderTracks(pl, []int64{1}, 999) {
			t.Fatal("invalid target returned true")
		}
	})

	t.Run("reorders and allocates new slice", func(t *testing.T) {
		orig := []model.Track{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}, {ID: 3, Name: "C"}, {ID: 4, Name: "D"}}
		pl := &model.Playlist{Tracks: orig}
		if !ReorderTracks(pl, []int64{3, 1}, model.AtEnd) {
			t.Fatal("expected reorder to succeed")
		}
		got := []int64{pl.Tracks[0].ID, pl.Tracks[1].ID, pl.Tracks[2].ID, pl.Tracks[3].ID}
		if !slices.Equal(got, []int64{2, 4, 1, 3}) {
			t.Fatalf("got %v, want [2 4 1 3]", got)
		}
		// Original slice must remain intact for concurrent player readers.
		if orig[0].ID != 1 || orig[1].ID != 2 || orig[2].ID != 3 || orig[3].ID != 4 {
			t.Fatalf("original slice mutated: %+v", orig)
		}
	})
}

func TestListedIn(t *testing.T) {
	tracks := []model.Track{{ID: 1}, {ID: 3}}
	if !ListedIn(tracks, []int64{1, 2, 3}) {
		t.Error("expected subsequence match")
	}
	if ListedIn(tracks, []int64{3, 2, 1}) {
		t.Error("reversed order should not match")
	}
	if ListedIn(tracks, []int64{1, 2}) {
		t.Error("missing track should not match")
	}
	if !ListedIn(nil, []int64{1, 2}) {
		t.Error("empty tracks should match any order")
	}
}

func TestHasDuplicatePlaylistName(t *testing.T) {
	lists := []model.Playlist{
		{ID: 1, Name: " Commute "},
		{ID: 2, Name: "Focus"},
	}
	if !HasDuplicatePlaylistName(lists, "commute", 0) {
		t.Fatal("expected case-insensitive trimmed duplicate")
	}
	if HasDuplicatePlaylistName(lists, "commute", 1) {
		t.Fatal("excluded playlist ID should not count as duplicate")
	}
	if HasDuplicatePlaylistName(lists, "   ", 0) {
		t.Fatal("blank name should not be duplicate")
	}
	if HasDuplicatePlaylistName(lists, "Workout", 0) {
		t.Fatal("unique name should not be duplicate")
	}
}

func TestPickerCandidates(t *testing.T) {
	existing := &model.Playlist{
		Tracks: []model.Track{
			{ID: 1, Name: "Song 1", SourceID: "srcA", SourceKey: "k1"},
		},
	}
	g1 := []model.Track{
		{ID: 10, Name: "Song 1 alt", SourceID: "srcB", SourceKey: "k1b", Candidates: []customsource.Candidate{{SourceID: "srcA", Key: "k1"}}},
		{ID: 2, Name: "Song 2", SourceID: "srcA", SourceKey: "k2"},
	}
	g2 := []model.Track{
		{ID: 20, Name: "Song 2 dup", SourceID: "srcA", SourceKey: "k2"},
		{ID: 3, Name: "Song 3", SourceID: "srcA", SourceKey: "k3"},
	}
	got := PickerCandidates(existing, g1, g2)
	if len(got) != 2 || got[0].SourceKey != "k2" || got[1].SourceKey != "k3" {
		t.Fatalf("unexpected candidates: %+v", got)
	}
}
