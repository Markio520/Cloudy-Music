package playlistimport

import (
	"slices"
	"strconv"
	"strings"
)

// LibraryTrack 是曲库里的一首歌。Path 是文件名或相对路径，可空。
type LibraryTrack struct {
	SourceID   string
	SourceKey  string
	Title      string
	Artists    []string
	Album      string
	DurationMS int64
	Path       string
}

// LibraryMatch 是一条导入条目在曲库里的结果。Tracks 是曲库下标，最好的在前；
// StatusPending 表示有候选但证据不足。Reading 是采用的读法：0 为条目本身，
// n 为第 n 个 Alternates。
type LibraryMatch struct {
	Status  string `json:"status"`
	Tracks  []int  `json:"tracks,omitempty"`
	Reading int    `json:"reading,omitempty"`
}

type trackRef struct{ source, key string }

// LibraryIndex 是按来源键、文件名和歌名建的曲库索引，建好后只读。
type LibraryIndex struct {
	tracks  []LibraryTrack
	byKey   map[trackRef]int
	byFile  map[string][]int
	byTitle map[string][]int
}

// NewLibraryIndex 建立索引。
func NewLibraryIndex(tracks []LibraryTrack) *LibraryIndex {
	x := &LibraryIndex{
		tracks: tracks, byKey: map[trackRef]int{},
		byFile: map[string][]int{}, byTitle: map[string][]int{},
	}
	for i, t := range tracks {
		if t.SourceID != "" && t.SourceKey != "" {
			ref := trackRef{t.SourceID, t.SourceKey}
			if _, seen := x.byKey[ref]; !seen {
				x.byKey[ref] = i
			}
		}
		if k := Fold(PathStem(t.Path)); k != "" {
			x.byFile[k] = append(x.byFile[k], i)
		}
		if k := TitleKey(t.Title); k != "" {
			x.byTitle[k] = append(x.byTitle[k], i)
		}
	}
	return x
}

// Match 依次按来源键、文件名、歌名（含其他读法）找一条条目。
func (x *LibraryIndex) Match(e Entry) LibraryMatch {
	if i, ok := x.byKey[trackRef{e.SourceID, e.SourceKey}]; ok {
		return LibraryMatch{Status: StatusMatched, Tracks: []int{i}}
	}
	if i, ok := x.matchFile(e); ok {
		return LibraryMatch{Status: StatusMatched, Tracks: []int{i}}
	}
	best, bestRank := LibraryMatch{Status: StatusUnmatched}, 0
	for n := 0; n <= len(e.Alternates); n++ {
		reading := e
		if n > 0 {
			reading.Title, reading.Artists = e.Alternates[n-1].Title, e.Alternates[n-1].Artists
		}
		m, score := x.matchTitle(reading)
		rank := score
		if m.Status == StatusMatched {
			rank += 10000
		}
		if m.Status != StatusUnmatched && rank > bestRank {
			m.Reading = n
			best, bestRank = m, rank
		}
	}
	return best
}

// matchFile 按文件名找。同名文件不止一个时看上级目录，还分不出就不猜；
// 两边都有时长而对不上的不算。
func (x *LibraryIndex) matchFile(e Entry) (int, bool) {
	parts := PathParts(e.Path)
	stem := Fold(PathStem(e.Path))
	if stem == "" {
		return 0, false
	}
	best, bestDepth, tied := -1, -1, false
	for _, i := range x.byFile[stem] {
		t := x.tracks[i]
		if e.DurationMS > 0 && t.DurationMS > 0 && !durationsClose(e.DurationMS, t.DurationMS) {
			continue
		}
		depth := sharedFolders(parts, PathParts(t.Path))
		switch {
		case depth > bestDepth:
			best, bestDepth, tied = i, depth, false
		case depth == bestDepth:
			tied = true
		}
	}
	if best < 0 || tied {
		return 0, false
	}
	// “01.mp3”“track 3.mp3” 到处都是，只有目录也对上才算。
	if bestDepth == 0 && genericFileName(stem) {
		return 0, false
	}
	return best, true
}

func durationsClose(a, b int64) bool {
	return a-b <= MatchDurationSlackMS && b-a <= MatchDurationSlackMS
}

func sharedFolders(a, b []string) int {
	n := 0
	for i, j := len(a)-2, len(b)-2; i >= 0 && j >= 0 && Fold(a[i]) == Fold(b[j]); i, j = i-1, j-1 {
		n++
	}
	return n
}

func genericFileName(stem string) bool {
	rest := strings.Trim(stem, "0123456789 ._-()[]")
	return slices.Contains([]string{"", "track", "audio", "audiotrack", "音轨", "曲目", "未知", "unknown"}, rest)
}

// matchTitle 按歌名找候选，再用和桌面相同的打分与分类。
func (x *LibraryIndex) matchTitle(e Entry) (LibraryMatch, int) {
	var candidates, sameAlbum []MatchCandidate
	for _, i := range x.byTitle[TitleKey(e.Title)] {
		t := x.tracks[i]
		c := MatchCandidate{
			SourceID: t.SourceID, SourceKey: strconv.Itoa(i),
			Title: t.Title, Artists: t.Artists, Album: t.Album, DurationMS: t.DurationMS,
		}
		if c.SourceID == "" {
			c.SourceID = "library"
		}
		if _, ok := ScoreCandidate(e, c); !ok {
			continue
		}
		candidates = append(candidates, c)
		if e.Album != "" && matchFold(e.Album) == matchFold(t.Album) {
			sameAlbum = append(sameAlbum, c)
		}
	}
	// 写了专辑又正好有这张专辑的，不和别的版本一起算「多个录音」。
	if len(sameAlbum) > 0 {
		candidates = sameAlbum
	}
	status, found := Classify(e, candidates, nil)
	m := LibraryMatch{Status: status}
	if len(found) == 0 {
		return m, 0
	}
	// 同分时按曲库里的先后，不按来源名排。
	slices.SortStableFunc(found, func(a, b MatchCandidate) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		return candidateIndex(a) - candidateIndex(b)
	})
	for _, c := range found {
		m.Tracks = append(m.Tracks, candidateIndex(c))
	}
	return m, found[0].Score
}

func candidateIndex(c MatchCandidate) int {
	i, _ := strconv.Atoi(c.SourceKey)
	return i
}
