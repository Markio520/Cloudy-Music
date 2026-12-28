package library

import (
	"database/sql"
	"errors"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// ErrPlaylistChanged means the displayed rows no longer describe the stored list.
var ErrPlaylistChanged = errors.New("歌单已更新，请重新调整顺序")

// ReorderPlaylistSnapshot accepts only a permutation of the current entries.
// A drag may have started before an earlier edit or sync reached the window.
// Use the latest stored metadata, taking repeated imported rows in order.
func ReorderPlaylistSnapshot(tx *sql.Tx, id int64, original, order []model.Track) error {
	lists, err := Rows(tx, id)
	if err != nil {
		return err
	}
	if len(lists) != 1 || lists[0].ID != id || len(lists[0].Tracks) != len(order) ||
		(original != nil && len(original) != len(order)) {
		return ErrPlaylistChanged
	}
	current := lists[0].Tracks
	// A linked list per key avoids allocating a slice for each unique song.
	head := make(map[string]int, len(current))
	next := make([]int, len(current))
	for i := len(current) - 1; i >= 0; i-- {
		key := current[i].IdentityKey()
		if key == "" || (original != nil && original[i].IdentityKey() != key) {
			return ErrPlaylistChanged
		}
		next[i], head[key] = head[key], i+1
	}
	updated := make([]model.Track, len(order))
	for i := range order {
		key := order[i].IdentityKey()
		at := head[key] - 1
		if at < 0 {
			return ErrPlaylistChanged
		}
		updated[i], head[key] = current[at], next[at]
	}
	return ReorderPlaylist(tx, id, updated)
}
