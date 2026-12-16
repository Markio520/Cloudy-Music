package model

import "strconv"

// SourceKey is a track's stable identity inside a source: the source's
// stable identifier (音源身份) plus the source's own track key (音源内部曲目键).
// It is the basis of persistent and cross-device identity; a queue's Track.ID
// is only a temporary in-memory number and must not be used to tell songs
// apart.
type SourceKey struct {
	SourceID string
	Key      string
}

// String returns a canonical, unambiguous text form of the source identity.
// The length prefixes keep any source or key characters from colliding with
// a different pair.
func (k SourceKey) String() string {
	return "src:" + strconv.Itoa(len(k.SourceID)) + ":" + k.SourceID + ":" + k.Key
}

// Key returns the track's stable source key. ok is false for a track that
// has no source identity yet (a local file, for example).
func (t *Track) Key() (SourceKey, bool) {
	if t.SourceID == "" || t.SourceKey == "" {
		return SourceKey{}, false
	}
	return SourceKey{SourceID: t.SourceID, Key: t.SourceKey}, true
}

// IdentityKey is the track's primary stable identity for local persistence:
// source identity when it has one, the local file path for a file, and the
// old numeric form for legacy ids that predate sources.
func (t *Track) IdentityKey() string {
	if k, ok := t.Key(); ok {
		return k.String()
	}
	if t.ID == 0 && t.ProgramID == 0 {
		return "file:" + t.LocalPath
	}
	return strconv.FormatInt(t.ID, 10) + "/" + strconv.FormatInt(t.ProgramID, 10)
}

// IdentityKeys returns every stable source identity this track is known by:
// its primary (SourceID, SourceKey) and each matched candidate's pair. The
// aggregation manager only puts candidates in this list after deciding they
// are the same recording, so a shared entry means the same recording without
// comparing titles. Adding, removing or reordering candidates cannot make a
// favourite lose its identity as long as any candidate remains in common.
func (t *Track) IdentityKeys() []string {
	var out []string
	seen := map[string]bool{}
	add := func(source, key string) {
		if source == "" || key == "" {
			return
		}
		s := (SourceKey{SourceID: source, Key: key}).String()
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(t.SourceID, t.SourceKey)
	for _, c := range t.Candidates {
		add(c.SourceID, c.Key)
	}
	if len(out) == 0 {
		out = append(out, t.IdentityKey())
	}
	return out
}

// SameRecording reports whether two tracks are already known to be the same
// recording: some source identity (primary or candidate) is common to both.
// It never compares titles, so homonyms by other artists, live versions and
// remixes stay apart unless the aggregator has matched their candidates.
func (t *Track) SameRecording(other *Track) bool {
	if other == nil {
		return false
	}
	for _, a := range t.IdentityKeys() {
		for _, b := range other.IdentityKeys() {
			if a == b {
				return true
			}
		}
	}
	return false
}
