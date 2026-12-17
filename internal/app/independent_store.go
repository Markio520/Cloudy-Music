package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"slices"

	_ "modernc.org/sqlite"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Two built-in lists live alongside the listener's playlists, whose IDs
// SQLite assigns from 1. A song can be in each list only once.
const (
	likedCollection  int64 = -1
	recentCollection int64 = -2
)

const librarySchema = `
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=1500;
CREATE TABLE IF NOT EXISTS playlists (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS entries (
  seq INTEGER PRIMARY KEY,
  playlist INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
  track_key TEXT NOT NULL,
  track BLOB NOT NULL,
  UNIQUE(playlist, track_key)
);
CREATE INDEX IF NOT EXISTS playlist_order ON entries(playlist, seq);
INSERT OR IGNORE INTO playlists(id,name) VALUES(-1,'我喜欢的音乐'),(-2,'最近播放');`

type libraryCommand struct {
	device privatecloud.Device
	kind   string
	id     int64
	name   string
	tracks []model.Track
}

// libraryRows returns all lists at startup, or just the changed list on a
// write. The UI keeps the old slices until a transaction has committed.
func libraryRows(tx *sql.Tx, id int64) ([]model.Playlist, error) {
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

// transactLibrary applies one gesture, including all songs of a new list,
// atomically. Toggles read the database so two fast presses cancel out even
// when the main thread hasn't yet seen the first update.
func transactLibrary(db *sql.DB, c libraryCommand) ([]model.Playlist, error) {
	if c.kind == "sync" {
		return syncLibrary(db, c.device)
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id := c.id
	if c.kind == "load" {
		return libraryRows(tx, 0)
	}
	if c.kind == "create" {
		r, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", c.name)
		if err != nil {
			return nil, err
		}
		id, err = r.LastInsertId()
		if err != nil {
			return nil, err
		}
	}
	switch c.kind {
	case "rename":
		_, err = tx.Exec("UPDATE playlists SET name=? WHERE id=? AND id>0", c.name, id)
	case "delete":
		_, err = tx.Exec("DELETE FROM playlists WHERE id=? AND id>0", id)
	case "like", "play", "remove", "add", "create":
		for i := range c.tracks {
			t := c.tracks[i]
			key := historyKey(&t)
			if c.kind == "like" || c.kind == "remove" || c.kind == "play" {
				n, err := deleteLibraryIdentities(tx, id, &t)
				if err != nil {
					return nil, err
				}
				if c.kind == "remove" || c.kind == "like" && n > 0 {
					continue
				}
			}
			if c.kind == "add" || c.kind == "create" || c.kind == "like" {
				exists, err := libraryIdentityExists(tx, id, &t)
				if err != nil {
					return nil, err
				}
				if exists {
					continue
				}
			}
			b, err := json.Marshal(persistentTrack(t))
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?) ON CONFLICT DO NOTHING", id, key, b); err != nil {
				return nil, err
			}
		}
		if c.kind == "play" {
			_, err = tx.Exec("DELETE FROM entries WHERE seq IN (SELECT seq FROM entries WHERE playlist=? ORDER BY seq DESC LIMIT -1 OFFSET ?)", id, historyLimit)
		}
	default:
		return nil, errors.New("unknown library operation")
	}
	if err != nil {
		return nil, err
	}
	// Starting music is the common write. Send just the new track back
	// instead of decoding hundreds of songs and their lyrics on each play.
	if c.kind == "play" {
		return nil, tx.Commit()
	}
	lists, err := libraryRows(tx, id)
	if err != nil {
		return nil, err
	}
	if len(lists) == 0 && c.kind != "delete" {
		return nil, sql.ErrNoRows
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return lists, nil
}

// A single writer reads and commits in gesture order, never blocking a
// frame on SQLite. Closing commands drains any pending writes before quit.
func runLibrary(path string, commands <-chan libraryCommand, done chan<- struct{}, deliver func(libraryCommand, []model.Playlist, error)) {
	defer close(done)
	db, err := sql.Open("sqlite", path)
	if err == nil {
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err = libraryVersion(db); err == nil {
			_, err = db.Exec(librarySchema)
		}
		if err == nil {
			_, err = migrateLibrary(db, path)
		}
	}
	if err != nil {
		deliver(libraryCommand{kind: "load"}, nil, err)
		return
	}
	for c := range commands {
		lists, err := transactLibrary(db, c)
		deliver(c, lists, err)
		if c.kind == "load" && err != nil {
			return
		}
	}
}
