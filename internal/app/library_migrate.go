package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// librarySchemaVersion is the version of the persisted library identity
// scheme, kept in SQLite's PRAGMA user_version. Version 2 changed track_key
// from "id/program" numbers to stable source identities (sourceId + key).
const librarySchemaVersion = 2

// migrateLibrary moves a version 0 (pre-source-identity) library to the
// stable identity scheme. It starts with a full SQLite backup so a failed
// migration can be rolled back by replacing the file; the change itself is
// one transaction and touches no metadata, order or track blob.
// It returns the backup path ("" when there was nothing to migrate).
func migrateLibrary(db *sql.DB, path string) (string, error) {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return "", err
	}
	if version >= librarySchemaVersion {
		return "", nil
	}
	if version != 0 {
		return "", fmt.Errorf("不支持的本地音乐库版本 %d", version)
	}
	var entries0 int
	if err := db.QueryRow("SELECT COUNT(*) FROM entries").Scan(&entries0); err != nil {
		return "", err
	}
	if entries0 == 0 {
		_, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", librarySchemaVersion))
		return "", err
	}
	backup := path + ".v1-backup-" + time.Now().Format("20060102-150405.000000000") + ".sqlite"
	if _, err := db.Exec("VACUUM INTO ?", backup); err != nil {
		return "", fmt.Errorf("备份本地音乐库失败: %w", err)
	}
	tx, err := db.Begin()
	if err != nil {
		return backup, err
	}
	defer tx.Rollback()

	type entry struct {
		seq       int64
		playlist  int64
		key       string
		trackData []byte
	}
	rows, err := tx.Query("SELECT seq, playlist, track_key, track FROM entries ORDER BY seq")
	if err != nil {
		return backup, err
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.seq, &e.playlist, &e.key, &e.trackData); err != nil {
			rows.Close()
			return backup, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return backup, err
	}
	rows.Close()

	// Updates can add a conflict on (playlist, track_key). Work out for
	// each changed row whether another row already holds its new key.
	for i := range entries {
		e := &entries[i]
		var t model.Track
		if json.Unmarshal(e.trackData, &t) != nil {
			continue // corrupt legacy metadata is left alone, not erased
		}
		newKey := t.IdentityKey()
		if newKey == e.key {
			continue
		}
		var otherSeq int64
		err := tx.QueryRow("SELECT seq FROM entries WHERE playlist=? AND track_key=? AND seq<>? LIMIT 1", e.playlist, newKey, e.seq).Scan(&otherSeq)
		if err == nil {
			// The same recording is already in this list under its stable
			// key: drop the later duplicate, preserving the earlier order.
			if otherSeq < e.seq {
				if _, err := tx.Exec("DELETE FROM entries WHERE seq=?", e.seq); err != nil {
					return backup, err
				}
			} else {
				if _, err := tx.Exec("DELETE FROM entries WHERE seq=?", otherSeq); err != nil {
					return backup, err
				}
				if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", newKey, e.seq); err != nil {
					return backup, err
				}
			}
			continue
		}
		if err != sql.ErrNoRows {
			return backup, err
		}
		if _, err := tx.Exec("UPDATE entries SET track_key=? WHERE seq=?", newKey, e.seq); err != nil {
			return backup, err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", librarySchemaVersion)); err != nil {
		return backup, err
	}
	if err := tx.Commit(); err != nil {
		return backup, err
	}
	return backup, nil
}
