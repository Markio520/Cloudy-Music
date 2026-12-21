package library

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Rows returns all playlists (when id == 0) or a single playlist in tx.
// Built-in collections (id < 0) are returned newest-first.
func Rows(tx *sql.Tx, id int64) ([]model.Playlist, error) {
	query := "SELECT p.id,p.name,e.track FROM playlists p LEFT JOIN entries e ON p.id=e.playlist"
	var args []any
	if id != 0 {
		query += " WHERE p.id=?"
		args = append(args, id)
	}
	rows, err := tx.Query(query+" ORDER BY p.id DESC,e.seq ASC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lists []model.Playlist
	for rows.Next() {
		var listID int64
		var name string
		var data []byte
		if err := rows.Scan(&listID, &name, &data); err != nil {
			return nil, err
		}
		if len(lists) == 0 || lists[len(lists)-1].ID != listID {
			lists = append(lists, model.Playlist{ID: listID, Name: name})
		}
		if data != nil {
			var t model.Track
			if err := json.Unmarshal(data, &t); err != nil {
				return nil, err
			}
			pl := &lists[len(lists)-1]
			pl.Tracks = append(pl.Tracks, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range lists {
		pl := &lists[i]
		if pl.ID < 0 {
			slices.Reverse(pl.Tracks)
		}
		pl.TrackCount = len(pl.Tracks)
		if pl.TrackCount > 0 {
			pl.CoverURL = pl.Tracks[0].Album.PicURL
		}
	}
	return lists, nil
}

// AllRows reads a consistent snapshot of all playlists from db in a read-only
// transaction.
func AllRows(db *sql.DB) ([]model.Playlist, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return Rows(tx, 0)
}

// IsImportedPlaylist reports whether playlist has a row in playlist_import.
func IsImportedPlaylist(tx *sql.Tx, playlist int64) (bool, error) {
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM playlist_import WHERE playlist=?", playlist).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// CreatePlaylist inserts a new user playlist and returns its assigned ID.
func CreatePlaylist(tx *sql.Tx, name string) (int64, error) {
	r, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", name)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// RenamePlaylist renames a user playlist (id > 0).
func RenamePlaylist(tx *sql.Tx, id int64, name string) error {
	_, err := tx.Exec("UPDATE playlists SET name=? WHERE id=? AND id>0", name, id)
	return err
}

// DeletePlaylist deletes a user playlist (id > 0); its entries cascade-delete.
func DeletePlaylist(tx *sql.Tx, id int64) error {
	_, err := tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", id)
	return err
}

// ReorderPlaylist replaces all entries of playlist id with tracks in the given
// display order (reversed on disk for built-in collections where id < 0).
func ReorderPlaylist(tx *sql.Tx, id int64, tracks []model.Track) error {
	if _, err := tx.Exec("DELETE FROM entries WHERE playlist=?", id); err != nil {
		return err
	}
	imported := 0
	if yes, err := IsImportedPlaylist(tx, id); err != nil {
		return err
	} else if yes {
		imported = 1
	}
	hasImported, err := TableHasColumn(tx, "entries", "imported")
	if err != nil {
		return err
	}
	order := slices.Clone(tracks)
	if id < 0 {
		slices.Reverse(order)
	}
	for i := range order {
		t := order[i]
		b, err := json.Marshal(PersistentTrack(t))
		if err != nil {
			return err
		}
		if hasImported {
			_, err = tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", id, t.IdentityKey(), b, imported)
		} else {
			_, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, t.IdentityKey(), b)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// RelinkTrack rewrites every entry matching oldTrack across all playlists to
// target while preserving per-row user overrides and avoiding duplicates.
func RelinkTrack(tx *sql.Tx, oldTrack, target model.Track) error {
	newTrack := PersistentTrack(target)
	rows, err := tx.Query("SELECT seq,playlist,track FROM entries")
	if err != nil {
		return err
	}
	type rowEdit struct {
		seq      int64
		playlist int64
		cur      model.Track
	}
	var edits []rowEdit
	for rows.Next() {
		var seq, pid int64
		var raw []byte
		if sErr := rows.Scan(&seq, &pid, &raw); sErr != nil {
			rows.Close()
			return sErr
		}
		var cur model.Track
		if json.Unmarshal(raw, &cur) == nil && cur.SameRecording(&oldTrack) {
			edits = append(edits, rowEdit{seq: seq, playlist: pid, cur: cur})
		}
	}
	if rErr := rows.Err(); rErr != nil {
		rows.Close()
		return rErr
	}
	rows.Close()
	newKey := newTrack.IdentityKey()
	for _, ed := range edits {
		merged := MergeRelinkTrack(ed.cur, newTrack)
		var dupSeq int64
		var dupRaw []byte
		dupErr := tx.QueryRow("SELECT seq,track FROM entries WHERE playlist=? AND track_key=? AND seq<>?", ed.playlist, newKey, ed.seq).Scan(&dupSeq, &dupRaw)
		if dupErr == nil {
			var dupTrack model.Track
			if json.Unmarshal(dupRaw, &dupTrack) == nil {
				preserved := MergeRelinkTrack(ed.cur, dupTrack)
				if pb, mErr := json.Marshal(preserved); mErr == nil {
					if _, err = tx.Exec("UPDATE entries SET track=? WHERE seq=?", pb, dupSeq); err != nil {
						return err
					}
				}
			}
			_, err = tx.Exec("DELETE FROM entries WHERE seq=?", ed.seq)
		} else if errors.Is(dupErr, sql.ErrNoRows) {
			b, mErr := json.Marshal(merged)
			if mErr != nil {
				return mErr
			}
			_, err = tx.Exec("UPDATE entries SET track_key=?, track=? WHERE seq=?", newKey, b, ed.seq)
		} else {
			return dupErr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// MergeRecent inserts remote history entries into RecentCollection without
// duplicating existing recordings and prunes entries past historyLimit.
func MergeRecent(tx *sql.Tx, tracks []model.Track, historyLimit int) error {
	if historyLimit <= 0 {
		historyLimit = DefaultHistoryLimit
	}
	for i := len(tracks) - 1; i >= 0; i-- {
		t := tracks[i]
		exists, err := IdentityExists(tx, RecentCollection, &t)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		b, err := json.Marshal(PersistentTrack(t))
		if err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", RecentCollection, t.IdentityKey(), b); err != nil {
			return err
		}
	}
	_, err := tx.Exec("DELETE FROM entries WHERE seq IN (SELECT seq FROM entries WHERE playlist=? ORDER BY seq DESC LIMIT -1 OFFSET ?)", RecentCollection, historyLimit)
	return err
}

// ClearRecent deletes all entries from RecentCollection.
func ClearRecent(tx *sql.Tx) error {
	_, err := tx.Exec("DELETE FROM entries WHERE playlist=?", RecentCollection)
	return err
}

// ApplyTrackMutation applies one of "like", "play", "remove", "add", or
// "create" track mutations to playlist id inside tx.
func ApplyTrackMutation(tx *sql.Tx, kind string, id int64, tracks []model.Track, historyLimit int) error {
	if historyLimit <= 0 {
		historyLimit = DefaultHistoryLimit
	}
	for i := range tracks {
		t := tracks[i]
		key := t.IdentityKey()
		if kind == "like" || kind == "remove" || kind == "play" {
			n, err := DeleteIdentities(tx, id, &t)
			if err != nil {
				return err
			}
			if kind == "remove" || (kind == "like" && n > 0) {
				continue
			}
		}
		if kind == "add" || kind == "create" || kind == "like" {
			exists, err := IdentityExists(tx, id, &t)
			if err != nil {
				return err
			}
			if exists {
				continue
			}
		}
		b, err := json.Marshal(PersistentTrack(t))
		if err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, key, b); err != nil {
			return err
		}
	}
	if kind == "play" {
		_, err := tx.Exec("DELETE FROM entries WHERE seq IN (SELECT seq FROM entries WHERE playlist=? ORDER BY seq DESC LIMIT -1 OFFSET ?)", id, historyLimit)
		return err
	}
	return nil
}

// DismissConflictCopy removes a stored conflict copy by ID.
func DismissConflictCopy(db *sql.DB, conflictID string) error {
	_, err := db.Exec("DELETE FROM conflict_copies WHERE id=?", conflictID)
	return err
}

// BackupOptions configures optional validation and retention hooks for Backup.
type BackupOptions struct {
	// Validate, if non-nil, inspects the staged snapshot file before promoting it
	// into the backups directory. If nil, IntegrityCheck and Version are run.
	Validate func(tmpPath string) error
	// Prune, if non-nil, is called with dir after the backup file is promoted.
	Prune func(dir string)
}

// Backup takes a consistent SQLite snapshot of dir/library.sqlite into
// dir/backups/library-<timestamp>.sqlite using VACUUM INTO, rejecting
// snapshots that still contain temporary signed cover URLs or fail validation.
func Backup(dir string, opts *BackupOptions) (string, error) {
	target := filepath.Join(dir, "backups")
	if err := os.MkdirAll(target, 0700); err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "library.sqlite"))
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		return "", err
	}
	path := filepath.Join(target, "library-"+time.Now().Format("20060102-150405.000000000")+".sqlite")
	if _, err := Version(db); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return "", err
	}
	defer os.Remove(stage)
	tmp := filepath.Join(stage, "library.sqlite")
	defer os.Remove(tmp)
	if _, err = db.Exec("VACUUM INTO ?", tmp); err != nil {
		return "", err
	}
	snapshot, err := sql.Open("sqlite", tmp)
	if err != nil {
		return "", err
	}
	dirty, err := HasTemporaryCovers(snapshot)
	if err == nil && (opts == nil || opts.Validate == nil) {
		err = IntegrityCheck(snapshot)
	}
	closeErr := snapshot.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if dirty {
		return "", fmt.Errorf("曲库封面尚未完成清理，已取消备份")
	}
	if opts != nil && opts.Validate != nil {
		if err := opts.Validate(tmp); err != nil {
			return "", err
		}
	}
	if err = os.Rename(tmp, path); err != nil {
		return "", err
	}
	if opts != nil && opts.Prune != nil {
		opts.Prune(dir)
	}
	return path, nil
}

// RestoreSnapshot validates backupPath and atomically replaces the playlists
// and entries in db with the contents of the backup snapshot.
func RestoreSnapshot(db *sql.DB, backupPath string) error {
	src, err := sql.Open("sqlite", backupPath+"?mode=ro")
	if err != nil {
		return err
	}
	defer src.Close()
	src.SetMaxOpenConns(1)
	if err := IntegrityCheck(src); err != nil {
		return err
	}
	if _, err := Version(src); err != nil {
		return err
	}
	lists, err := AllRows(src)
	if err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM entries"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM playlists WHERE id > 0"); err != nil {
		return err
	}
	for _, pl := range lists {
		if pl.ID > 0 {
			if _, err := tx.Exec("INSERT INTO playlists(id, name) VALUES(?, ?)", pl.ID, pl.Name); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec("INSERT OR IGNORE INTO playlists(id, name) VALUES(?, ?)", pl.ID, pl.Name); err != nil {
				return err
			}
		}
		if err := ReorderPlaylist(tx, pl.ID, pl.Tracks); err != nil {
			return err
		}
	}
	return tx.Commit()
}
