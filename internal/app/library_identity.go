package app

import (
	"database/sql"
	"encoding/json"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// libraryIdentityMatches reports whether the stored track is the same
// recording as t by the shared source-identity rule (primary or candidate
// source key in common). It never compares a title alone.
func libraryIdentityMatches(stored *model.Track, t *model.Track) bool {
	return stored.SameRecording(t)
}

// libraryEntrySeqs returns the seqs of the playlist's entries that are the
// same recording as t. It reads the stored track because an entry written
// before a source was switched keeps its old track_key: only the stored
// candidate list still knows the other source identity.
func libraryEntrySeqs(tx *sql.Tx, playlist int64, t *model.Track) ([]int64, error) {
	rows, err := tx.Query("SELECT seq, track_key, track FROM entries WHERE playlist=?", playlist)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var seqs []int64
	for rows.Next() {
		var seq int64
		var key string
		var raw []byte
		if err := rows.Scan(&seq, &key, &raw); err != nil {
			return nil, err
		}
		var stored model.Track
		if json.Unmarshal(raw, &stored) == nil {
			if libraryIdentityMatches(&stored, t) {
				seqs = append(seqs, seq)
			}
			continue
		}
		for _, k := range t.IdentityKeys() {
			if k == key {
				seqs = append(seqs, seq)
				break
			}
		}
	}
	return seqs, rows.Err()
}

// libraryIdentityExists reports whether the playlist already has any of t's
// stable source identities. Entries keep the key they were written with;
// another candidate of the same recording must still match.
func libraryIdentityExists(tx *sql.Tx, playlist int64, t *model.Track) (bool, error) {
	seqs, err := libraryEntrySeqs(tx, playlist, t)
	if err != nil {
		return false, err
	}
	return len(seqs) > 0, nil
}

// deleteLibraryIdentities removes every entry of the playlist whose stored
// recording is the same as t and returns how many went.
func deleteLibraryIdentities(tx *sql.Tx, playlist int64, t *model.Track) (int64, error) {
	seqs, err := libraryEntrySeqs(tx, playlist, t)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, seq := range seqs {
		r, err := tx.Exec("DELETE FROM entries WHERE seq=?", seq)
		if err != nil {
			return total, err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
