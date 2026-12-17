package app

import (
	"slices"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// orderable returns the playlist the page shows if the songs listed can be
// dragged to another place in it: the listener's own, all of it, in its own
// order.
func (a *app) orderable(tracks []model.Track) *model.Playlist {
	if a.route.page != pagePlaylist || !a.ordering(a.route.id) || len(tracks) < 2 {
		return nil
	}
	v := &a.plView
	if v.sort != 0 || v.album != "" || strings.TrimSpace(v.query) != "" {
		return nil
	}
	pl := a.localPlaylist(a.route.id)
	if pl == nil || len(pl.Tracks) != len(tracks) {
		return nil
	}
	return pl
}

// reorderTracks moves songs in pl, as listed, and reports whether that
// changed their order. Its list is a new one: the player may be playing the
// old.
func reorderTracks(pl *model.Playlist, songs []int64, before int64) bool {
	ids := make([]int64, len(pl.Tracks))
	at := make(map[int64]int, len(ids))
	for i := range pl.Tracks {
		ids[i] = pl.Tracks[i].ID
		if _, exists := at[ids[i]]; exists {
			return false
		}
		at[ids[i]] = i
	}
	order, ok := moveIDs(ids, songs, before)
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

// listedIn reports whether tracks are in order, songs of it that are not
// listed aside.
func listedIn(tracks []model.Track, order []int64) bool {
	i := 0
	for _, id := range order {
		if i < len(tracks) && tracks[i].ID == id {
			i++
		}
	}
	return i == len(tracks)
}

// moveIDs inserts the selected IDs before a remaining row or at the end.
func moveIDs(ids, moving []int64, before int64) ([]int64, bool) {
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
