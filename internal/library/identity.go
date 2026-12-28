package library

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// publicCoverParams are query parameter names that describe a public image
// (size, format and the like) rather than granting access to it.
var publicCoverParams = map[string]bool{
	"w": true, "h": true, "width": true, "height": true, "size": true,
	"quality": true, "q": true, "format": true, "fm": true, "param": true,
	"x-oss-process": true,
}

// coverSecretWords are query parameter substrings that indicate short-lived auth.
var coverSecretWords = []string{"sign", "sig", "token", "auth", "expire", "credential", "secret", "access", "key", "policy"}

func looksLikeHTTPURL(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func publicCoverValue(name, v string) bool {
	if v == "" {
		return true
	}
	if len(v) > 64 {
		return false
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-.,/:*", r) {
			return false
		}
	}
	switch name {
	case "w", "h", "width", "height", "quality", "q":
		for _, r := range v {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// TemporaryCoverURL reports whether raw is a cover URL whose query grants
// short-lived access instead of naming a public image. A URL with user info
// is always private. Unknown query parameters count as grants unless they
// are a known public sizing parameter.
func TemporaryCoverURL(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return looksLikeHTTPURL(raw)
	}
	if (u.Scheme != "http" && u.Scheme != "https") && !(u.Scheme == "" && u.Host != "") {
		return false
	}
	if u.User != nil {
		return true
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return true
	}
	for name, values := range q {
		lower := strings.ToLower(name)
		for _, word := range coverSecretWords {
			if strings.Contains(lower, word) {
				return true
			}
		}
		if !publicCoverParams[lower] {
			return true
		}
		for _, v := range values {
			if !publicCoverValue(lower, v) {
				return true
			}
		}
	}
	return false
}

// PersistentTrack returns a copy of t safe to write to disk: a short-lived
// cover URL becomes a stable cover reference naming the source and local
// track key, from which the enabled source can resolve a fresh URL again.
func PersistentTrack(t model.Track) model.Track {
	if !TemporaryCoverURL(t.Album.PicURL) {
		return t
	}
	sourceID, sourceKey := t.SourceID, t.SourceKey
	if t.Album.CoverSourceID != "" && t.Album.CoverKey != "" {
		sourceID, sourceKey = t.Album.CoverSourceID, t.Album.CoverKey
	}
	if sourceID == "" || sourceKey == "" {
		t.Album.PicURL = ""
		return t
	}
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	t.Album.PicURL = model.EncodeCoverRef(model.CoverRef{
		SourceID: sourceID, SourceKey: sourceKey, Title: t.Name, Artist: artist,
	})
	return t
}

// IdentitySeen reports whether any stable identity of t is in seen and, if
// not, adds all of them.
func IdentitySeen(seen map[string]bool, t *model.Track) bool {
	keys := t.IdentityKeys()
	for _, k := range keys {
		if seen[k] {
			return true
		}
	}
	for _, k := range keys {
		seen[k] = true
	}
	return false
}

// MarkIdentity adds all stable identity keys of t to seen.
func MarkIdentity(seen map[string]bool, t *model.Track) {
	for _, k := range t.IdentityKeys() {
		seen[k] = true
	}
}

// IdentityMatches reports whether the stored track is the same recording as t
// by the shared source-identity rule (primary or candidate source key in
// common). It never compares a title alone.
func IdentityMatches(stored *model.Track, t *model.Track) bool {
	return stored.SameRecording(t)
}

// EntrySeqs returns the seqs of the playlist's entries that are the same
// recording as t. It reads the stored track because an entry written before a
// source was switched keeps its old track_key: only the stored candidate list
// still knows the other source identity.
func EntrySeqs(tx *sql.Tx, playlist int64, t *model.Track) ([]int64, error) {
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
			if IdentityMatches(&stored, t) {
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

// IdentityExists reports whether the playlist already has any of t's stable
// source identities.
func IdentityExists(tx *sql.Tx, playlist int64, t *model.Track) (bool, error) {
	seqs, err := EntrySeqs(tx, playlist, t)
	if err != nil {
		return false, err
	}
	return len(seqs) > 0, nil
}

// DeleteIdentities removes every entry of the playlist whose stored recording
// is the same as t and returns how many rows were removed.
func DeleteIdentities(tx *sql.Tx, playlist int64, t *model.Track) (int64, error) {
	seqs, err := EntrySeqs(tx, playlist, t)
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

// MergeRelinkTrack keeps per-row user overrides (custom lyrics, local path,
// and valid pinned source) when relinking an entry to a new target recording.
func MergeRelinkTrack(existing, target model.Track) model.Track {
	merged := PersistentTrack(target)
	if merged.CustomLyrics == "" && existing.CustomLyrics != "" {
		merged.CustomLyrics = existing.CustomLyrics
	}
	if merged.LocalPath == "" && existing.LocalPath != "" {
		merged.LocalPath = existing.LocalPath
	}
	if existing.PinnedSource != "" && merged.PinnedSource == "" {
		if merged.SourceID == existing.PinnedSource {
			merged.PinnedSource = existing.PinnedSource
		} else {
			for _, cand := range merged.Candidates {
				if cand.SourceID == existing.PinnedSource {
					merged.PinnedSource = existing.PinnedSource
					break
				}
			}
		}
	}
	return merged
}
