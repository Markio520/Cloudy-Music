package app

import (
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/library"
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
	return library.ReorderTracks(pl, songs, before)
}

// listedIn reports whether tracks are in order, songs of it that are not
// listed aside.
func listedIn(tracks []model.Track, order []int64) bool {
	return library.ListedIn(tracks, order)
}

// moveIDs inserts the selected IDs before a remaining row or at the end.
func moveIDs(ids, moving []int64, before int64) ([]int64, bool) {
	return library.MoveIDs(ids, moving, before)
}
