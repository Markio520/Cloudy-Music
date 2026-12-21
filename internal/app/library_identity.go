package app

import (
	"database/sql"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// libraryIdentityMatches reports whether the stored track is the same
// recording as t by the shared source-identity rule (primary or candidate
// source key in common). It never compares a title alone.
func libraryIdentityMatches(stored *model.Track, t *model.Track) bool {
	return library.IdentityMatches(stored, t)
}

// libraryEntrySeqs returns the seqs of the playlist's entries that are the
// same recording as t.
func libraryEntrySeqs(tx *sql.Tx, playlist int64, t *model.Track) ([]int64, error) {
	return library.EntrySeqs(tx, playlist, t)
}

// libraryIdentityExists reports whether the playlist already has any of t's
// stable source identities.
func libraryIdentityExists(tx *sql.Tx, playlist int64, t *model.Track) (bool, error) {
	return library.IdentityExists(tx, playlist, t)
}

// deleteLibraryIdentities removes every entry of the playlist whose stored
// recording is the same as t and returns how many went.
func deleteLibraryIdentities(tx *sql.Tx, playlist int64, t *model.Track) (int64, error) {
	return library.DeleteIdentities(tx, playlist, t)
}
