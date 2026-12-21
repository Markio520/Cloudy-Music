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
	if t == nil || t.SourceID == "" || t.SourceKey == "" {
		return SourceKey{}, false
	}
	return SourceKey{SourceID: t.SourceID, Key: t.SourceKey}, true
}

// IdentityKey is the track's primary stable identity for local persistence:
// source identity when it has one, the local file path for a local file, and
// the old numeric form for legacy ids that predate sources. An all-empty track
// (no source, no ID/ProgramID, no LocalPath) returns "".
func (t *Track) IdentityKey() string {
	if t == nil {
		return ""
	}
	if k, ok := t.Key(); ok {
		return k.String()
	}
	if t.LocalPath != "" && t.ID <= 0 && t.ProgramID == 0 {
		return "file:" + t.LocalPath
	}
	if t.ID == 0 && t.ProgramID == 0 {
		return ""
	}
	return strconv.FormatInt(t.ID, 10) + "/" + strconv.FormatInt(t.ProgramID, 10)
}

func (t *Track) fallbackIdentityKeys() []string {
	if t == nil {
		return nil
	}
	if t.LocalPath != "" && t.ID <= 0 && t.ProgramID == 0 {
		fileKey := "file:" + t.LocalPath
		if t.ID < 0 {
			return []string{fileKey, strconv.FormatInt(t.ID, 10) + "/0"}
		}
		return []string{fileKey}
	}
	if t.ID == 0 && t.ProgramID == 0 {
		return nil
	}
	return []string{strconv.FormatInt(t.ID, 10) + "/" + strconv.FormatInt(t.ProgramID, 10)}
}

// IdentityKeys returns every stable source identity this track is known by:
// its primary (SourceID, SourceKey) and each matched candidate's pair. The
// aggregation manager only puts candidates in this list after deciding they
// are the same recording, so a shared entry means the same recording without
// comparing titles. Adding, removing or reordering candidates cannot make a
// favourite lose its identity as long as any candidate remains in common.
//
// An all-empty track returns nil so unrelated empty tracks never collide.
// A local file with a negative synthetic ID yields both "file:"+LocalPath and
// its legacy negative numeric key so deduplication succeeds across both forms.
func (t *Track) IdentityKeys() []string {
	if t == nil {
		return nil
	}
	if len(t.Candidates) == 0 {
		if k, ok := t.Key(); ok {
			return []string{k.String()}
		}
		return t.fallbackIdentityKeys()
	}
	out := make([]string, 0, 1+len(t.Candidates))
	seen := make(map[string]struct{}, 1+len(t.Candidates))
	add := func(source, key string) {
		if source == "" || key == "" {
			return
		}
		s := (SourceKey{SourceID: source, Key: key}).String()
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	add(t.SourceID, t.SourceKey)
	for _, c := range t.Candidates {
		add(c.SourceID, c.Key)
	}
	if len(out) == 0 {
		return t.fallbackIdentityKeys()
	}
	return out
}

// SameRecording reports whether two tracks are already known to be the same
// recording: some source identity (primary or candidate) is common to both.
// It never compares titles, so homonyms by other artists, live versions and
// remixes stay apart unless the aggregator has matched their candidates.
func (t *Track) SameRecording(other *Track) bool {
	if t == nil || other == nil {
		return false
	}
	if len(t.Candidates) == 0 && len(other.Candidates) == 0 {
		tk, tok := t.Key()
		ok, ook := other.Key()
		if tok && ook {
			return tk == ok
		}
		if tok || ook {
			return false
		}
		tTwo := t.LocalPath != "" && t.ID < 0 && t.ProgramID == 0
		oTwo := other.LocalPath != "" && other.ID < 0 && other.ProgramID == 0
		if !tTwo && !oTwo {
			a := t.IdentityKey()
			return a != "" && a == other.IdentityKey()
		}
	}
	ak := t.IdentityKeys()
	if len(ak) == 0 {
		return false
	}
	bk := other.IdentityKeys()
	if len(bk) == 0 {
		return false
	}
	for _, a := range ak {
		for _, b := range bk {
			if a == b {
				return true
			}
		}
	}
	return false
}
