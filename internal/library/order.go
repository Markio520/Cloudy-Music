package library

import (
	"slices"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// MoveIDs inserts the selected IDs before a remaining row or at the end
// (model.AtEnd), preserving the relative order of both moving and remaining IDs.
func MoveIDs(ids, moving []int64, before int64) ([]int64, bool) {
	move := make(map[int64]bool, len(moving))
	for _, id := range moving {
		move[id] = true
	}
	var rest, put []int64
	for _, id := range ids {
		if move[id] {
			put = append(put, id)
		} else {
			rest = append(rest, id)
		}
	}
	at := len(rest)
	if before != model.AtEnd {
		at = slices.Index(rest, before)
		if at < 0 {
			return nil, false
		}
	}
	return slices.Insert(rest, at, put...), true
}

// ReorderTracks moves songs in pl, as listed, and reports whether that
// changed their order. Its list is a new slice so callers holding the old
// slice (such as the player) are not mutated.
func ReorderTracks(pl *model.Playlist, songs []int64, before int64) bool {
	if pl == nil || len(pl.Tracks) == 0 {
		return false
	}
	ids := make([]int64, len(pl.Tracks))
	at := make(map[int64]int, len(ids))
	for i := range pl.Tracks {
		ids[i] = pl.Tracks[i].ID
		if _, exists := at[ids[i]]; exists {
			return false
		}
		at[ids[i]] = i
	}
	order, ok := MoveIDs(ids, songs, before)
	if !ok || slices.Equal(order, ids) {
		return false
	}
	tracks := make([]model.Track, len(order))
	for i, id := range order {
		tracks[i] = pl.Tracks[at[id]]
	}
	pl.Tracks = tracks
	return true
}

// MoveRows moves rows of a list of n before a row that stays, or n for the
// end, both groups keeping their order. Its result says which row each place
// now holds; false means nothing would move. Unlike IDs, rows tell the copies
// of a repeated song apart.
func MoveRows(n int, rows []int, before int) ([]int, bool) {
	move := make([]bool, n)
	for _, row := range rows {
		if row < 0 || row >= n {
			return nil, false
		}
		move[row] = true
	}
	if before < 0 || before > n || before < n && move[before] {
		return nil, false
	}
	order := make([]int, 0, n)
	put := func(from, to int, moving bool) {
		for i := from; i < to; i++ {
			if move[i] == moving {
				order = append(order, i)
			}
		}
	}
	put(0, before, false)
	put(0, n, true)
	put(before, n, false)
	for i, row := range order {
		if row != i {
			return order, true
		}
	}
	return nil, false
}

// RowsIdentified reports whether every row says which song it is, without
// which a stored list cannot be checked against the one on screen.
func RowsIdentified(tracks []model.Track) bool {
	for i := range tracks {
		t := &tracks[i]
		if _, ok := t.Key(); !ok && t.LocalPath == "" && t.ID == 0 && t.ProgramID == 0 {
			return false
		}
	}
	return true
}

// SameRows reports whether two lists have the same rows in the same order:
// the songs, and what the listener set on each copy. Titles, covers and other
// refreshed metadata may differ.
func SameRows(a, b []model.Track) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := &a[i], &b[i]
		if x.IdentityKey() != y.IdentityKey() || x.CustomLyrics != y.CustomLyrics ||
			x.PinnedSource != y.PinnedSource || x.LocalPath != y.LocalPath {
			return false
		}
	}
	return true
}

// ListedIn reports whether tracks appear in order as a subsequence, ignoring
// any IDs in order that are not listed in tracks.
func ListedIn(tracks []model.Track, order []int64) bool {
	i := 0
	for _, id := range order {
		if i < len(tracks) && tracks[i].ID == id {
			i++
		}
	}
	return i == len(tracks)
}

// HasDuplicatePlaylistName reports whether any playlist other than excludeID
// already has the same trimmed name (case-insensitive).
func HasDuplicatePlaylistName(playlists []model.Playlist, name string, excludeID int64) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	for _, pl := range playlists {
		if pl.ID == excludeID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(pl.Name), trimmed) {
			return true
		}
	}
	return false
}

// PickerCandidates collects tracks from groups that are not already in existing,
// deduplicating across source candidates by stable track identity.
func PickerCandidates(existing *model.Playlist, groups ...[]model.Track) []model.Track {
	seen := make(map[string]bool)
	if existing != nil {
		for i := range existing.Tracks {
			MarkIdentity(seen, &existing.Tracks[i])
			seen[existing.Tracks[i].IdentityKey()] = true
		}
	}
	// Grow a list of references, then copy each selected track just once.
	var selected []*model.Track
	for _, group := range groups {
		for i := range group {
			tr := &group[i]
			k := tr.IdentityKey()
			if seen[k] || IdentitySeen(seen, tr) {
				continue
			}
			seen[k] = true
			selected = append(selected, tr)
		}
	}
	if len(selected) == 0 {
		return nil
	}
	out := make([]model.Track, len(selected))
	for i, tr := range selected {
		out[i] = *tr
	}
	return out
}
