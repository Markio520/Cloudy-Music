// Package recommend implements Cloudy Music's shared, UI-independent
// daily recommendation ranking engine and Private FM business state machine.
package recommend

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// DailyInput holds all explicit inputs required to rank daily recommendations.
// It has no UI, app, or filesystem dependencies.
type DailyInput struct {
	// Day is the deterministic daily seed (e.g. from DailySeed).
	// When Day is 0 and Now is non-zero, DailySeed(Now) is used.
	Day             int
	Now             time.Time
	Likes           []model.Track
	Recent          []model.Track
	Groups          [][]model.Track
	EnabledSources  map[string]bool // nil accepts all remote sources
	StrictLossless  bool
	DislikedTracks  []string
	DislikedArtists []string
	ExcludeKeys     map[string]bool // short-term FM session history
	Limit           int
}

// DailyOptions is an alias for DailyInput for callers preferring options naming.
type DailyOptions = DailyInput

// DailyMetrics summarizes the ranking pass for diagnostics and tests.
type DailyMetrics struct {
	TotalCandidates int
	Deduped         int
	UniqueArtists   int
	ColdStart       bool
}

// DailySeed returns a deterministic integer seed for the calendar date of t.
func DailySeed(t time.Time) int {
	return t.Year()*1000 + t.YearDay()
}

// LosslessPath reports whether path has a lossless local audio extension.
func LosslessPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac", ".wav", ".aif", ".aiff", ".aifc", ".dsf", ".dff":
		return true
	}
	return false
}

// NormText normalizes titles, artists, and album names for matching and dedup:
// folds full-width forms to half-width first, then strips whitespace and
// separators ('·', '-', '_'), and lowercases.
func NormText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\u3000' {
			continue
		}
		if r >= '！' && r <= '～' {
			r -= 0xfee0
		}
		if unicode.IsSpace(r) || r == '·' || r == '-' || r == '_' {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// containsASCIIWord reports whether lowercased text contains word as a standalone
// ASCII alphanumeric token (e.g. "live" matches "Song (Live)" but not "Alive" or "Deliver").
func containsASCIIWord(text, word string) bool {
	for i := 0; i < len(text); {
		j := strings.Index(text[i:], word)
		if j < 0 {
			return false
		}
		start := i + j
		end := start + len(word)
		leftOK := start == 0 || !isASCIIAlphaNum(text[start-1])
		rightOK := end == len(text) || !isASCIIAlphaNum(text[end])
		if leftOK && rightOK {
			return true
		}
		i = start + 1
	}
	return false
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

// TrackVersionTag classifies a track's recording version so distinct versions
// (e.g. Live, Cover, Remix) are preserved while duplicate copies deduplicate.
func TrackVersionTag(t *model.Track) string {
	text := strings.ToLower(t.Name + " " + strings.Join(t.Alias, " "))
	switch {
	case containsASCIIWord(text, "live") || strings.Contains(text, "现场") || strings.Contains(text, "演唱会"):
		return "live"
	case containsASCIIWord(text, "cover") || strings.Contains(text, "翻唱"):
		return "cover"
	case containsASCIIWord(text, "remix") || containsASCIIWord(text, "dj") || strings.Contains(text, "重混"):
		return "remix"
	case containsASCIIWord(text, "acoustic") || containsASCIIWord(text, "unplugged") || strings.Contains(text, "不插电"):
		return "acoustic"
	case containsASCIIWord(text, "instrumental") || strings.Contains(text, "伴奏"):
		return "inst"
	default:
		return "original"
	}
}

// TrackTitleCore strips parenthetical version suffixes and normalizes the title.
func TrackTitleCore(t *model.Track) string {
	name := strings.TrimSpace(t.Name)
	for _, sep := range []string{"(", "（"} {
		if i := strings.Index(name, sep); i > 0 {
			tail := strings.ToLower(name[i:])
			if containsASCIIWord(tail, "live") || strings.Contains(tail, "现场") || containsASCIIWord(tail, "cover") || strings.Contains(tail, "翻唱") || containsASCIIWord(tail, "remix") || strings.Contains(tail, "伴奏") {
				name = strings.TrimSpace(name[:i])
			}
		}
	}
	return NormText(name)
}

// TrackArtistsNorm returns normalized non-unknown artist names for t.
func TrackArtistsNorm(t *model.Track) []string {
	var out []string
	unknown := NormText("未知歌手")
	for _, ar := range t.Artists {
		n := NormText(ar.Name)
		if n != "" && n != unknown {
			out = append(out, n)
		}
	}
	return out
}

// IsPlayableCandidate reports whether s is eligible for recommendation given
// the enabled remote sources and lossless preference.
func IsPlayableCandidate(s *model.Track, enabled map[string]bool, strictLossless bool) bool {
	if s == nil {
		return false
	}
	if s.LocalPath != "" {
		if strictLossless {
			return LosslessPath(s.LocalPath)
		}
		return local.Playable(filepath.Ext(s.LocalPath))
	}
	if s.SourceID == "device-file" || s.SourceID == "legacy-id" {
		return false
	}
	if enabled == nil {
		return true
	}
	if s.PinnedSource != "" && !enabled[s.PinnedSource] {
		return false
	}
	if s.SourceID != "" && enabled[s.SourceID] {
		return true
	}
	for _, c := range s.Candidates {
		if enabled[c.SourceID] {
			return true
		}
	}
	return false
}

func trackRecKeyWithPrimary(s *model.Track, primaryNorm string) string {
	title := TrackTitleCore(s)
	if title == "" {
		return "id:" + s.IdentityKey()
	}
	return title + "\x00" + primaryNorm + "\x00" + TrackVersionTag(s)
}

// TrackRecKey builds a recording-level deduplication key combining normalized
// title core, primary artist, and version tag.
func TrackRecKey(s *model.Track) string {
	primary := ""
	if len(s.Artists) > 0 {
		primary = NormText(s.Artists[0].Name)
	}
	return trackRecKeyWithPrimary(s, primary)
}

// RankDailyTracks returns only the ranked tracks from RankDaily.
func RankDailyTracks(in DailyInput) []model.Track {
	tracks, _ := RankDaily(in)
	return tracks
}

// A title such as "精选" is shared by unrelated albums. An explicit album
// artist keeps guests on the same release, otherwise use the main performer.
type albumKey struct{ title, artist string }

func affinityAlbum(t *model.Track, primary string) albumKey {
	title := NormText(t.Album.Name)
	if title == "" || title == "未知专辑" || title == "unknownalbum" {
		return albumKey{}
	}
	artist := NormText(t.Album.TagArtist)
	if artist == "" || artist == "未知歌手" || artist == "unknownartist" {
		artist = primary
	}
	if artist == "" || artist == "未知歌手" || artist == "unknownartist" {
		return albumKey{}
	}
	return albumKey{title, artist}
}

// RankDaily ranks candidate tracks using likes-first affinity, bounded recent
// history, negative feedback, deterministic daily rotation, recording-level
// deduplication, and artist diversity interleaving.
func RankDaily(in DailyInput) ([]model.Track, DailyMetrics) {
	day := in.Day
	if day == 0 && !in.Now.IsZero() {
		day = DailySeed(in.Now)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 30
	}

	unknownArtist := NormText("未知歌手")

	likedKeys := make(map[string]bool)
	likedArtistWeight := make(map[string]int)
	likedArtistCount := make(map[string]int)
	likedArtistLabel := make(map[string]string)
	likedAlbumWeight := make(map[albumKey]int)
	likedAlbumTitle := make(map[albumKey]string)
	likedDurations := make(map[string][]int64)

	for i := range in.Likes {
		s := &in.Likes[i]
		markIdentity(likedKeys, s)
		likedKeys[TrackRecKey(s)] = true
		for idx, ar := range s.Artists {
			norm := NormText(ar.Name)
			if norm == "" || norm == unknownArtist {
				continue
			}
			if likedArtistLabel[norm] == "" {
				likedArtistLabel[norm] = strings.TrimSpace(ar.Name)
			}
			cnt := likedArtistCount[norm]
			likedArtistCount[norm] = cnt + 1
			step := 14
			if idx > 0 {
				step = 8 // collaborating / featured artist
			} else if cnt == 1 {
				step = 10
			} else if cnt >= 2 {
				step = 6
			}
			likedArtistWeight[norm] = min(likedArtistWeight[norm]+step, 42)
			if s.Duration > 0 {
				likedDurations[norm] = append(likedDurations[norm], s.Duration)
			}
		}
		primary := ""
		if len(s.Artists) > 0 {
			primary = NormText(s.Artists[0].Name)
		}
		if alb := affinityAlbum(s, primary); alb.title != "" {
			likedAlbumWeight[alb] = min(likedAlbumWeight[alb]+12, 24)
			if likedAlbumTitle[alb] == "" {
				likedAlbumTitle[alb] = s.Name
			}
		}
		if tagAr := NormText(s.Album.TagArtist); tagAr != "" && tagAr != unknownArtist {
			if likedArtistLabel[tagAr] == "" {
				likedArtistLabel[tagAr] = strings.TrimSpace(s.Album.TagArtist)
			}
			likedArtistWeight[tagAr] = min(likedArtistWeight[tagAr]+6, 42)
		}
	}

	// Recent plays act strictly as bounded auxiliary signal: deduplicate by recording
	// and cap per-artist total at 4 so repeated plays never outweigh even 1 liked song (+14).
	recentKeys := make(map[string]bool)
	recentArtistWeight := make(map[string]int)
	recentSeenRec := make(map[string]bool)
	for i := range in.Recent {
		s := &in.Recent[i]
		idKeys := s.IdentityKeys()
		rk := TrackRecKey(s)
		if i < 15 {
			markKeys(recentKeys, idKeys)
			recentKeys[rk] = true
		}
		if recentSeenRec[rk] || hasAnyKey(recentSeenRec, idKeys) {
			continue
		}
		markKeys(recentSeenRec, idKeys)
		recentSeenRec[rk] = true
		for _, norm := range TrackArtistsNorm(s) {
			recentArtistWeight[norm] = min(recentArtistWeight[norm]+1, 4)
		}
	}

	dislikedTrackSet := make(map[string]bool, len(in.DislikedTracks))
	for _, k := range in.DislikedTracks {
		dislikedTrackSet[k] = true
	}
	dislikedArtistSet := make(map[string]bool, len(in.DislikedArtists))
	for _, a := range in.DislikedArtists {
		dislikedArtistSet[NormText(a)] = true
	}

	hasLikes := len(in.Likes) > 0
	type pick struct {
		t       *model.Track
		reason  string
		primary string
		score   int
		tie     uint64
		already bool
	}
	seenIDs := make(map[string]bool)
	seenRec := make(map[string]bool)
	var picks []pick
	var normArtists []string
	totalRaw := 0

	allGroups := make([][]model.Track, 0, len(in.Groups)+2)
	allGroups = append(allGroups, in.Groups...)
	// Only add likes/recent as tail fallback if candidate pool is tiny.
	allGroups = append(allGroups, in.Recent, in.Likes)

	for _, songs := range allGroups {
		for i := range songs {
			s := &songs[i]
			totalRaw++
			if !IsPlayableCandidate(s, in.EnabledSources, in.StrictLossless) {
				continue
			}
			idKeys := s.IdentityKeys()
			if hasAnyKey(seenIDs, idKeys) {
				continue
			}
			normArtists = normArtists[:0]
			for _, ar := range s.Artists {
				normArtists = append(normArtists, NormText(ar.Name))
			}
			primary := ""
			if len(normArtists) > 0 {
				primary = normArtists[0]
			}
			rk := trackRecKeyWithPrimary(s, primary)
			if seenRec[rk] {
				continue
			}
			// Check explicit track dislike or session exclusion.
			if hasAnyKey(dislikedTrackSet, idKeys) || hasAnyKey(in.ExcludeKeys, idKeys) || dislikedTrackSet[rk] || in.ExcludeKeys[rk] {
				continue
			}
			markKeys(seenIDs, idKeys)
			seenRec[rk] = true

			isLiked := hasAnyKey(likedKeys, idKeys) || likedKeys[rk]
			isRecent := hasAnyKey(recentKeys, idKeys) || recentKeys[rk]

			score := 0
			for _, norm := range normArtists {
				if dislikedArtistSet[norm] {
					score -= 30
				}
			}
			reason := ""
			if !hasLikes {
				reason = "暂无收藏 · 本机曲库探索"
				if s.LocalPath == "" {
					reason = "暂无收藏 · 曲库探索"
				}
			} else {
				bestArtScore := 0
				bestArtLabel := ""
				bestCo := false
				recentAux := 0
				for idx, norm := range normArtists {
					if w := likedArtistWeight[norm]; w > 0 {
						sc := w
						if idx > 0 {
							sc = max(4, w*3/4)
						}
						if sc > bestArtScore {
							bestArtScore = sc
							bestArtLabel = likedArtistLabel[norm]
							bestCo = idx > 0
						}
					}
					if norm != "" && norm != unknownArtist {
						recentAux = max(recentAux, recentArtistWeight[norm])
					}
				}
				albScore := 0
				albRef := ""
				if alb := affinityAlbum(s, primary); alb.title != "" {
					if w := likedAlbumWeight[alb]; w > 0 {
						albScore = w
						albRef = likedAlbumTitle[alb]
					}
				}
				durBonus := 0
				if primary != "" && s.Duration > 0 {
					for _, ld := range likedDurations[primary] {
						diff := ld - s.Duration
						if diff < 0 {
							diff = -diff
						}
						if ld > 0 && diff <= ld/4 {
							durBonus = 2
							break
						}
					}
				}
				score += bestArtScore + albScore + recentAux + durBonus
				switch {
				case albScore > 0 && albRef != "":
					ref := albRef
					if r := []rune(ref); len(r) > 10 {
						ref = string(r[:9]) + "…"
					}
					reason = "与你喜欢的《" + ref + "》同专辑"
				case bestArtScore > 0 && bestCo:
					reason = "包含喜欢的合作歌手「" + bestArtLabel + "」"
				case bestArtScore > 0:
					reason = "因为你喜欢「" + bestArtLabel + "」"
				case recentAux > 0:
					reason = "与你近期的听歌口味相近"
				default:
					reason = "为你精选 · 发现更多"
				}
			}
			if isRecent && !isLiked {
				score -= 18
			}
			if isLiked {
				score -= 40
			} else if hasLikes {
				score += 5
			}
			key := s.IdentityKey()
			hash := uint64(day)*0x9e3779b97f4a7c15 ^ 0xcbf29ce484222325
			for j := 0; j < len(key); j++ {
				hash = (hash ^ uint64(key[j])) * 1099511628211
			}
			hash ^= hash >> 30
			hash *= 0xbf58476d1ce4e5b9
			hash ^= hash >> 27
			hash *= 0x94d049bb133111eb
			hash ^= hash >> 31
			// Bounded daily rotation jitter so daily picks refresh across days
			// without overriding strong likes or negative-feedback penalties.
			score += int(hash % 7)
			picks = append(picks, pick{t: s, reason: reason, primary: primary, score: score, tie: hash, already: isLiked})
		}
	}

	slices.SortFunc(picks, func(a, b pick) int {
		return cmp.Or(cmpBool(a.already, b.already), cmp.Compare(b.score, a.score), cmp.Compare(a.tie, b.tie))
	})

	// Apply artist diversity cap first, then interleave so consecutive tracks
	// avoid repeating the same primary artist whenever another artist is available.
	selected := make([]pick, 0, min(limit, len(picks)))
	artistCount := make(map[string]int)
	var overflow []pick
	perArtistCap := 3
	if limit > 20 {
		perArtistCap = 4
	}
	for _, p := range picks {
		if len(selected) >= limit {
			break
		}
		if p.primary != "" && artistCount[p.primary] >= perArtistCap {
			overflow = append(overflow, p)
			continue
		}
		if p.primary != "" {
			artistCount[p.primary]++
		}
		selected = append(selected, p)
	}
	for _, p := range overflow {
		if len(selected) >= limit {
			break
		}
		selected = append(selected, p)
	}

	out := make([]model.Track, 0, len(selected))
	used := make([]bool, len(selected))
	lastArtist := ""
	for range len(selected) {
		chosen := -1
		for i, p := range selected {
			if used[i] {
				continue
			}
			if lastArtist == "" || p.primary == "" || p.primary != lastArtist {
				chosen = i
				break
			}
		}
		if chosen < 0 {
			for i := range selected {
				if !used[i] {
					chosen = i
					break
				}
			}
		}
		used[chosen] = true
		t := *selected[chosen].t
		t.Reason = selected[chosen].reason
		out = append(out, t)
		lastArtist = selected[chosen].primary
	}

	uniqueArt := make(map[string]bool)
	for i := range out {
		if len(out[i].Artists) > 0 {
			uniqueArt[NormText(out[i].Artists[0].Name)] = true
		}
	}
	metrics := DailyMetrics{
		TotalCandidates: totalRaw,
		Deduped:         len(picks),
		UniqueArtists:   len(uniqueArt),
		ColdStart:       !hasLikes,
	}
	return out, metrics
}

func hasAnyKey(seen map[string]bool, keys []string) bool {
	if len(seen) == 0 {
		return false
	}
	for _, k := range keys {
		if seen[k] {
			return true
		}
	}
	return false
}

func markKeys(seen map[string]bool, keys []string) {
	for _, k := range keys {
		seen[k] = true
	}
}

func identitySeen(seen map[string]bool, t *model.Track) bool {
	keys := t.IdentityKeys()
	if hasAnyKey(seen, keys) {
		return true
	}
	markKeys(seen, keys)
	return false
}

func markIdentity(seen map[string]bool, t *model.Track) {
	markKeys(seen, t.IdentityKeys())
}

func cmpBool(a, b bool) int {
	if a == b {
		return 0
	}
	if !a {
		return -1
	}
	return 1
}
