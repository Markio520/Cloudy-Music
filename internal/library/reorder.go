package library

import (
	"database/sql"
	"errors"
	"slices"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// ErrPlaylistChanged means the displayed rows no longer describe the stored list.
var ErrPlaylistChanged = errors.New("歌单已更新，请重新调整顺序")

// ErrRowsUnidentified means a row does not say which song it is.
var ErrRowsUnidentified = errors.New("歌单里有无法识别的歌曲，暂时不能调整顺序")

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

// ReorderPlaylistRows puts the row displayed at rows[i] at place i. Rows only
// trade their numbers: what each one stores stays as it is, and the import
// entry linked to a row goes with it, repeated songs included. The stored
// list must still be the original one displayed.
func ReorderPlaylistRows(tx *sql.Tx, id int64, original []model.Track, rows []int) error {
	lists, err := Rows(tx, id)
	if err != nil {
		return err
	}
	if len(lists) != 1 || lists[0].ID != id || len(rows) != len(original) || !SameRows(lists[0].Tracks, original) {
		return ErrPlaylistChanged
	}
	if !RowsIdentified(original) {
		return ErrRowsUnidentified
	}
	stored, err := storedRows(tx, id)
	if err != nil {
		return err
	}
	if len(stored) != len(rows) {
		return ErrPlaylistChanged
	}
	if id < 0 {
		slices.Reverse(stored) // newest first, as Rows lists it
	}
	moved := make(map[int64]int64, len(rows))
	seen := make([]bool, len(rows))
	first, last := len(rows), -1 // all that move are from first to last
	for i, row := range rows {
		if row < 0 || row >= len(rows) || seen[row] {
			return ErrPlaylistChanged
		}
		seen[row] = true
		if row != i {
			moved[stored[row].seq] = stored[i].seq
			first, last = min(first, i), i
		}
	}
	if last < 0 {
		return nil
	}
	links, err := tx.Query("SELECT pos,entry_seq FROM playlist_import_entries WHERE playlist=?", id)
	if err != nil {
		return err
	}
	defer links.Close()
	linked := map[int64]int64{}
	for links.Next() {
		var pos, seq int64
		if err := links.Scan(&pos, &seq); err != nil {
			return err
		}
		if to, ok := moved[seq]; ok {
			linked[pos] = to
		}
	}
	if err := links.Err(); err != nil {
		return err
	}
	// Written once each, in the order of their numbers: changing the numbers in
	// place writes every row twice, as a new number may still be taken.
	lo, hi := stored[first].seq, stored[last].seq
	if _, err := tx.Exec("DELETE FROM entries WHERE playlist=? AND seq BETWEEN ? AND ?", id, min(lo, hi), max(lo, hi)); err != nil {
		return err
	}
	put, err := tx.Prepare("INSERT INTO entries(seq,playlist,track_key,track,imported) VALUES(?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer put.Close()
	for n := first; n <= last; n++ {
		i := n
		if id < 0 {
			i = first + last - n
		}
		r := stored[rows[i]]
		if _, err := put.Exec(stored[i].seq, id, r.key, r.track, r.imported); err != nil {
			return err
		}
	}
	link, err := tx.Prepare("UPDATE playlist_import_entries SET entry_seq=? WHERE playlist=? AND pos=?")
	if err != nil {
		return err
	}
	defer link.Close()
	for pos, to := range linked {
		if _, err := link.Exec(to, id, pos); err != nil {
			return err
		}
	}
	return nil
}

// RemovedRow is a row RemovePlaylistRows took out, as it was stored, and the
// place of the import entry linked to it, 0 for none.
type RemovedRow struct {
	storedRow
	Pos int
}

// RemovePlaylistRows takes the rows of original at rows out of the playlist
// and leaves every other row as it is, further copies of the same songs
// included. The import entries of those rows count as removed. The stored
// list must still be the original one displayed.
func RemovePlaylistRows(tx *sql.Tx, id int64, original []model.Track, rows []int) ([]RemovedRow, error) {
	lists, err := Rows(tx, id)
	if err != nil {
		return nil, err
	}
	if id <= 0 || len(lists) != 1 || lists[0].ID != id || !SameRows(lists[0].Tracks, original) {
		return nil, ErrPlaylistChanged
	}
	if !RowsIdentified(original) {
		return nil, ErrRowsUnidentified
	}
	stored, err := storedRows(tx, id)
	if err != nil {
		return nil, err
	}
	if len(stored) != len(original) {
		return nil, ErrPlaylistChanged
	}
	links, err := importLinks(tx, id)
	if err != nil {
		return nil, err
	}
	var out []RemovedRow
	for _, row := range rows {
		if row < 0 || row >= len(stored) {
			return nil, ErrPlaylistChanged
		}
		gone := RemovedRow{storedRow: stored[row]}
		for pos, seq := range links {
			if seq == gone.seq {
				gone.Pos = int(pos)
			}
		}
		if _, err := tx.Exec("DELETE FROM entries WHERE seq=?", gone.seq); err != nil {
			return nil, err
		}
		if _, err := tx.Exec("UPDATE playlist_import_entries SET entry_seq=0 WHERE playlist=? AND entry_seq=?", id, gone.seq); err != nil {
			return nil, err
		}
		out = append(out, gone)
	}
	return out, nil
}

// RestorePlaylistRow puts back a row RemovePlaylistRows took out of
// original, where RestoreRemoved would, with its import entry. Rows after it
// are numbered again and keep their entries. It does nothing if the list has
// as many copies of the song as it had.
func RestorePlaylistRow(tx *sql.Tx, id int64, original []model.Track, row int, gone RemovedRow) error {
	lists, err := Rows(tx, id)
	if err != nil {
		return err
	}
	if len(lists) == 0 || id <= 0 || row < 0 || row >= len(original) {
		return sql.ErrNoRows
	}
	current := lists[0].Tracks
	copies := func(list []model.Track) (n int) {
		for i := range list {
			if list[i].SameRecording(&original[row]) {
				n++
			}
		}
		return n
	}
	if copies(current) >= copies(original) {
		return nil
	}
	stored, err := storedRows(tx, id)
	if err != nil {
		return err
	}
	if len(stored) != len(current) {
		return ErrPlaylistChanged
	}
	links, err := importLinks(tx, id)
	if err != nil {
		return err
	}
	put := restoreAt(current, original, row)
	if put < len(stored) {
		if _, err := tx.Exec("DELETE FROM entries WHERE playlist=? AND seq>=?", id, stored[put].seq); err != nil {
			return err
		}
	}
	moved := map[int64]int64{}
	for i, r := range append([]storedRow{gone.storedRow}, stored[put:]...) {
		res, err := tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,?)", id, r.key, r.track, r.imported)
		if err != nil {
			return err
		}
		seq, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if i > 0 {
			moved[r.seq] = seq
		} else if _, err := tx.Exec("UPDATE playlist_import_entries SET entry_seq=? WHERE playlist=? AND pos=? AND entry_seq=0", seq, id, gone.Pos); err != nil {
			return err
		}
	}
	for pos, was := range links {
		if seq, ok := moved[was]; ok {
			if _, err := tx.Exec("UPDATE playlist_import_entries SET entry_seq=? WHERE playlist=? AND pos=?", seq, id, pos); err != nil {
				return err
			}
		}
	}
	return nil
}

// importLinks is the row each import entry of the playlist is linked to, by
// the entry's place.
func importLinks(tx *sql.Tx, id int64) (map[int64]int64, error) {
	rows, err := tx.Query("SELECT pos,entry_seq FROM playlist_import_entries WHERE playlist=? AND entry_seq<>0", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var pos, seq int64
		if err := rows.Scan(&pos, &seq); err != nil {
			return nil, err
		}
		out[pos] = seq
	}
	return out, rows.Err()
}

// storedRow is a row of entries as it is.
type storedRow struct {
	seq      int64
	key      string
	track    []byte
	imported int
}

func storedRows(tx *sql.Tx, id int64) ([]storedRow, error) {
	rows, err := tx.Query("SELECT seq,track_key,track,imported FROM entries WHERE playlist=? ORDER BY seq", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedRow
	for rows.Next() {
		var r storedRow
		if err := rows.Scan(&r.seq, &r.key, &r.track, &r.imported); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
