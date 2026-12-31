//go:build !android

package privatecloud

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

// A SQLite quick_check or integrity_check cannot tell whether the sync
// protocol can replay a row. verifyBackupPayloads runs during untrusted
// external backup verification (VerifyBackup / RestoreServerBackup) and
// explicit manual backup checks; scheduled online hot backups use lightweight
// quick_check + schema + streaming fingerprint verification to avoid peak
// map allocations.
func verifyBackupPayloads(db *sql.DB, schema, table string, multiUser bool) error {
	var key string
	var limit int
	switch table {
	case "changes":
		key, limit = "d.id", 64<<10 // fields are bounded, including JSON escaping
	case "playlist_orders":
		// An order request may expand when its songs are re-encoded on write.
		key, limit = "d.list", 6*(2<<20)
	case "extras":
		key, limit = "d.kind", 256<<10
	case "profiles":
		key, limit = "d.owner", 1<<20
	default:
		return nil
	}
	// The identifiers here are compile-time schema names, never user input.
	// Limit the bytes returned by SQLite before allocating a Go buffer. A
	// missing owner is an error, not a row to skip in an inner join.
	owner := "1"
	if multiUser {
		owner = "EXISTS(SELECT 1 FROM " + schema + ".users u WHERE u.id=d.owner)"
	} else if table == "profiles" {
		owner = "d.owner='admin'"
	}
	rows, e := db.Query("SELECT "+owner+", substr("+key+",1,65), CASE WHEN length(CAST(d.data AS BLOB)) BETWEEN 1 AND ? THEN d.data END FROM "+schema+"."+table+" d", limit)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var known bool
		var id string
		var data sql.RawBytes
		if e = rows.Scan(&known, &id, &data); e != nil || !known || len(data) == 0 || !utf8.Valid(data) || !validBackupPayload(table, id, data) {
			// Never include JSON or raw parser errors (private playlist/song data).
			return fmt.Errorf("备份中的 %s 记录不完整或无法同步，已中止操作", table)
		}
	}
	return rows.Err()
}

func validBackupPayload(table, id string, data []byte) bool {
	switch table {
	case "changes":
		var op Change
		if json.Unmarshal(data, &op) != nil || op.ID != id {
			return false
		}
		_, ok := replayChange(op)
		return ok
	case "playlist_orders":
		return validBackupOrder(id, data)
	case "extras":
		return ValidateExtra(ExtraItem{Kind: id, Payload: data}) == nil
	case "profiles":
		var p *Profile
		return json.Unmarshal(data, &p) == nil && p != nil && p.Validate() == nil
	}
	return false
}

// Decode incrementally: a malformed order containing many tiny or null
// values must not force the allocation of an unbounded []OrderSong.
func validBackupOrder(list string, data []byte) bool {
	if list != "likes" && !validID(list) {
		return false
	}
	// A nil song slice is the legitimate empty-order representation.
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return true
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, e := dec.Token(); e != nil || tok != json.Delim('[') {
		return false
	}
	seen := make(map[OrderSong]bool)
	for dec.More() {
		var song OrderSong
		if len(seen) >= 50000 || dec.Decode(&song) != nil || validSongKey(song.Source, song.Key) != nil || seen[song] {
			return false
		}
		seen[song] = true
	}
	if tok, e := dec.Token(); e != nil || tok != json.Delim(']') {
		return false
	}
	_, e := dec.Token()
	return e == io.EOF
}
