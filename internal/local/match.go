package local

import (
	"strings"
	"unicode"
)

// MatchSlackMS is how far apart a local file and a catalog track may run in
// milliseconds and still be treated as the same recording: a live take or
// remix of the same name typically runs longer or shorter than this.
const MatchSlackMS int64 = 2000

// MatchCandidate is a local file a track might match, along with its duration.
type MatchCandidate struct {
	Path       string
	DurationMS int64
}

// MatchIndex maps catalog tracks to local files, first by explicit numeric ID
// and optionally (when preferLocal is enabled) by folded title, first artist,
// and duration within MatchSlackMS.
//
// Once built, a MatchIndex is read-only and safe to query from any goroutine.
type MatchIndex struct {
	ids    map[int64]string
	byName map[string][]MatchCandidate
	songs  map[string][]MatchCandidate
}

// NewMatchIndex constructs an empty MatchIndex. When preferLocal is true,
// AddByName records untagged/unlinked local files for fuzzy title+artist+duration
// matching.
func NewMatchIndex(preferLocal bool) *MatchIndex {
	idx := &MatchIndex{ids: map[int64]string{}}
	if preferLocal {
		idx.byName = map[string][]MatchCandidate{}
	}
	return idx
}

// AddByID records the first non-empty file path for a positive catalog ID.
func (idx *MatchIndex) AddByID(id int64, path string) {
	if idx == nil || id <= 0 || path == "" {
		return
	}
	if idx.ids[id] == "" {
		idx.ids[id] = path
	}
}

// AddByName records a local file without a positive catalog ID for name-based
// matching when the index was created with preferLocal enabled.
func (idx *MatchIndex) AddByName(id int64, title, firstArtist string, durationMS int64, path string) {
	if idx == nil || idx.byName == nil || id > 0 || path == "" {
		return
	}
	if key := MatchKey(title, firstArtist); key != "" {
		idx.byName[key] = append(idx.byName[key], MatchCandidate{
			Path:       path,
			DurationMS: durationMS,
		})
	}
}

// Lookup finds the local file path matching the given track metadata, or "" if
// none matches. Explicit ID matches take precedence over name+duration matches.
func (idx *MatchIndex) Lookup(id int64, title, firstArtist string, durationMS int64) string {
	if idx == nil {
		return ""
	}
	if path := idx.ids[id]; path != "" {
		return path
	}
	if idx.byName == nil || durationMS <= 0 {
		return ""
	}
	for _, c := range idx.byName[MatchKey(title, firstArtist)] {
		if c.DurationMS > 0 && max(c.DurationMS-durationMS, durationMS-c.DurationMS) <= MatchSlackMS {
			return c.Path
		}
	}
	return ""
}

// AddSong records a file under its title and all of its artists, for LookupSong.
func (idx *MatchIndex) AddSong(title, artists string, durationMS int64, path string) {
	key := songKey(title, artists)
	if key == "" || durationMS <= 0 || path == "" {
		return
	}
	for _, c := range idx.songs[key] {
		if c.Path == path {
			return
		}
	}
	if idx.songs == nil {
		idx.songs = map[string][]MatchCandidate{}
	}
	idx.songs[key] = append(idx.songs[key], MatchCandidate{Path: path, DurationMS: durationMS})
}

// LookupSong finds the file here of a song another device has as a file of its
// own. With more than one that could be it, it returns "" rather than guess.
func (idx *MatchIndex) LookupSong(title, artists string, durationMS int64) string {
	if idx == nil || durationMS <= 0 {
		return ""
	}
	found := ""
	for _, c := range idx.songs[songKey(title, artists)] {
		if max(c.DurationMS-durationMS, durationMS-c.DurationMS) > MatchSlackMS {
			continue
		}
		if found != "" {
			return ""
		}
		found = c.Path
	}
	return found
}

// songKey leaves out what separates artists: devices write it differently.
func songKey(title, artists string) string {
	return MatchKey(title, strings.Map(func(r rune) rune {
		if strings.ContainsRune("/、,;&，；＆", r) {
			return -1
		}
		return r
	}, artists))
}

// MatchKey builds a normalized lookup key from a song's title and first artist:
// case-folded, full-width converted to half-width, and whitespace stripped.
// Returns "" if either side is empty or the artist is the placeholder "未知歌手".
func MatchKey(title, firstArtist string) string {
	ft, fa := Fold(title), Fold(firstArtist)
	if ft == "" || fa == "" || fa == Fold("未知歌手") {
		return ""
	}
	return ft + "\x00" + fa
}

// Fold normalizes a track or artist name for local file matching.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '　':
			continue
		case r >= '！' && r <= '～':
			r -= 0xfee0 // full-width to half-width
		case unicode.IsSpace(r):
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
