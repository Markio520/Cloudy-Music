package app

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// The catalog, local scan, downloads, library revision and source revision
// invalidate cached daily picks whenever preferences or availability change.
type localPicks struct {
	day       int
	libRev    int
	sourceRev int
	dislikes  int
	source    [3]*model.Track
	sizes     [3]int
	tracks    []model.Track
}

var recommendNow = time.Now

func dailySeed(t time.Time) int {
	return t.Year()*1000 + t.YearDay()
}

func (a *app) activeRecommendSources() map[string]bool {
	m := make(map[string]bool)
	cfg := a.sources.runtimeConfig()
	if !cfg.Enabled {
		return m
	}
	for _, spec := range cfg.Sources {
		if spec.Enabled {
			if id := customsource.Describe(spec).ID; id != "" {
				m[id] = true
			}
		}
	}
	return m
}

func (a *app) localRecommendations() []model.Track {
	sources := [3][]model.Track{a.lib.tracks, a.downloadTracks(), a.catalog.tracks}
	now := recommendNow()
	key := localPicks{
		day:       dailySeed(now),
		libRev:    a.library.revision,
		sourceRev: a.sources.runtimeRev,
		dislikes:  len(a.settings.DislikedTracks) + len(a.settings.DislikedArtists),
	}
	for i, s := range sources {
		if len(s) > 0 {
			key.source[i], key.sizes[i] = &s[0], len(s)
		}
	}
	prev := &a.library.picks
	if prev.tracks != nil &&
		key.day == prev.day &&
		key.libRev == prev.libRev &&
		key.sourceRev == prev.sourceRev &&
		key.dislikes == prev.dislikes &&
		key.source == prev.source &&
		key.sizes == prev.sizes {
		return prev.tracks
	}
	all := make([][]model.Track, 0, 3+len(a.localPlaylists()))
	all = append(all, sources[:]...)
	for _, pl := range a.localPlaylists() {
		all = append(all, pl.Tracks)
	}
	var enabled map[string]bool
	if a.pl.CustomSources.Load() != nil {
		enabled = a.activeRecommendSources()
	} else {
		// No manager loaded yet -> no remote sources are enabled.
		enabled = map[string]bool{}
	}
	key.tracks = rankLocalSongsWithOptions(recommendOptions{
		Day:             key.day,
		Likes:           a.localLikes(),
		Recent:          a.localRecent(),
		Groups:          all,
		EnabledSources:  enabled,
		StrictLossless:  a.sources.config.StrictLossless,
		DislikedTracks:  a.settings.DislikedTracks,
		DislikedArtists: a.settings.DislikedArtists,
		Limit:           30,
	})
	*prev = key
	return key.tracks
}

type recommendOptions struct {
	Day             int
	Likes           []model.Track
	Recent          []model.Track
	Groups          [][]model.Track
	EnabledSources  map[string]bool // nil = accept all remote sources (used by pure ranking tests)
	StrictLossless  bool
	DislikedTracks  []string
	DislikedArtists []string
	ExcludeKeys     map[string]bool // short-term FM session history
	Limit           int
}

type recommendMetrics struct {
	TotalCandidates int
	Deduped         int
	UniqueArtists   int
	ColdStart       bool
}

// rankLocalSongs preserves the legacy signature used by daily_test.go while
// running the likes-first recommendation engine.
func rankLocalSongs(day int, likes, recent []model.Track, groups [][]model.Track) []model.Track {
	return rankLocalSongsWithOptions(recommendOptions{
		Day:            day,
		Likes:          likes,
		Recent:         recent,
		Groups:         groups,
		StrictLossless: true,
		Limit:          30,
	})
}

func normText(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsSpace(r) || r == '·' || r == '-' || r == '_' {
			continue
		}
		if r >= '！' && r <= '～' {
			r -= 0xfee0
		}
		b.WriteRune(r)
	}
	return b.String()
}

func trackVersionTag(t *model.Track) string {
	text := strings.ToLower(t.Name + " " + strings.Join(t.Alias, " "))
	switch {
	case strings.Contains(text, "live") || strings.Contains(text, "现场") || strings.Contains(text, "演唱会"):
		return "live"
	case strings.Contains(text, "cover") || strings.Contains(text, "翻唱"):
		return "cover"
	case strings.Contains(text, "remix") || strings.Contains(text, "dj") || strings.Contains(text, "重混"):
		return "remix"
	case strings.Contains(text, "acoustic") || strings.Contains(text, "unplugged") || strings.Contains(text, "不插电"):
		return "acoustic"
	case strings.Contains(text, "instrumental") || strings.Contains(text, "伴奏"):
		return "inst"
	default:
		return "original"
	}
}

func trackTitleCore(t *model.Track) string {
	name := strings.TrimSpace(t.Name)
	for _, sep := range []string{"(", "（"} {
		if i := strings.Index(name, sep); i > 0 {
			tail := strings.ToLower(name[i:])
			if strings.Contains(tail, "live") || strings.Contains(tail, "现场") || strings.Contains(tail, "cover") || strings.Contains(tail, "翻唱") || strings.Contains(tail, "remix") || strings.Contains(tail, "伴奏") {
				name = strings.TrimSpace(name[:i])
			}
		}
	}
	return normText(name)
}

func trackArtistsNorm(t *model.Track) []string {
	var out []string
	for _, ar := range t.Artists {
		n := normText(ar.Name)
		if n != "" && n != normText("未知歌手") {
			out = append(out, n)
		}
	}
	return out
}

func isPlayableCandidate(s *model.Track, enabled map[string]bool, strictLossless bool) bool {
	if s.LocalPath != "" {
		if strictLossless {
			return losslessPath(s.LocalPath)
		}
		return local.Playable(filepath.Ext(s.LocalPath))
	}
	if enabled == nil {
		return true
	}
	if s.SourceID == "device-file" || s.SourceID == "legacy-id" {
		return false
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

func trackRecKey(s *model.Track) string {
	title := trackTitleCore(s)
	if title == "" {
		return "id:" + historyKey(s)
	}
	primary := ""
	if len(s.Artists) > 0 {
		primary = normText(s.Artists[0].Name)
	}
	return title + "\x00" + primary + "\x00" + trackVersionTag(s)
}

func rankLocalSongsWithOptions(opts recommendOptions) []model.Track {
	tracks, _ := rankRecommendations(opts)
	return tracks
}

func rankRecommendations(opts recommendOptions) ([]model.Track, recommendMetrics) {
	if opts.Limit <= 0 {
		opts.Limit = 30
	}
	likedKeys := make(map[string]bool)
	likedArtistWeight := make(map[string]int)
	likedArtistCount := make(map[string]int)
	likedArtistLabel := make(map[string]string)
	likedAlbumWeight := make(map[string]int)
	likedAlbumTitle := make(map[string]string)
	likedDurations := make(map[string][]int64)

	for i := range opts.Likes {
		s := &opts.Likes[i]
		markIdentity(likedKeys, s)
		likedKeys[trackRecKey(s)] = true
		for idx, ar := range s.Artists {
			norm := normText(ar.Name)
			if norm == "" || norm == normText("未知歌手") {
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
		if alb := normText(s.Album.Name); alb != "" && alb != normText("未知专辑") {
			likedAlbumWeight[alb] = min(likedAlbumWeight[alb]+12, 24)
			if likedAlbumTitle[alb] == "" {
				likedAlbumTitle[alb] = s.Name
			}
		}
		if tagAr := normText(s.Album.TagArtist); tagAr != "" && tagAr != normText("未知歌手") {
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
	for i := range opts.Recent {
		s := &opts.Recent[i]
		if i < 15 {
			markIdentity(recentKeys, s)
			recentKeys[trackRecKey(s)] = true
		}
		rk := trackRecKey(s)
		if recentSeenRec[rk] || identitySeen(recentSeenRec, s) {
			continue
		}
		markIdentity(recentSeenRec, s)
		recentSeenRec[rk] = true
		for _, norm := range trackArtistsNorm(s) {
			recentArtistWeight[norm] = min(recentArtistWeight[norm]+1, 4)
		}
	}

	dislikedTrackSet := make(map[string]bool, len(opts.DislikedTracks))
	for _, k := range opts.DislikedTracks {
		dislikedTrackSet[k] = true
	}
	dislikedArtistSet := make(map[string]bool, len(opts.DislikedArtists))
	for _, a := range opts.DislikedArtists {
		dislikedArtistSet[normText(a)] = true
	}

	hasLikes := len(opts.Likes) > 0
	type pick struct {
		t       model.Track
		primary string
		score   int
		tie     uint64
		already bool
	}
	seenIDs := make(map[string]bool)
	seenRec := make(map[string]bool)
	var picks []pick
	totalRaw := 0

	allGroups := make([][]model.Track, 0, len(opts.Groups)+2)
	allGroups = append(allGroups, opts.Groups...)
	// Only add likes/recent as tail fallback if candidate pool is tiny.
	allGroups = append(allGroups, opts.Recent, opts.Likes)

	for _, songs := range allGroups {
		for i := range songs {
			s := songs[i]
			totalRaw++
			if !isPlayableCandidate(&s, opts.EnabledSources, opts.StrictLossless) {
				continue
			}
			if identitySeen(seenIDs, &s) {
				continue
			}
			rk := trackRecKey(&s)
			if seenRec[rk] {
				continue
			}
			// Check explicit track dislike or session exclusion.
			excluded := false
			for _, k := range s.IdentityKeys() {
				if dislikedTrackSet[k] || opts.ExcludeKeys[k] {
					excluded = true
					break
				}
			}
			if excluded || dislikedTrackSet[rk] || opts.ExcludeKeys[rk] {
				continue
			}
			markIdentity(seenIDs, &s)
			seenRec[rk] = true

			isLiked := identitySeen(likedKeys, &s) || likedKeys[rk]
			isRecent := identitySeen(recentKeys, &s) || recentKeys[rk]

			score := 0
			for _, ar := range s.Artists {
				if dislikedArtistSet[normText(ar.Name)] {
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
				for idx, ar := range s.Artists {
					norm := normText(ar.Name)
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
				}
				albScore := 0
				albRef := ""
				if alb := normText(s.Album.Name); alb != "" {
					if w := likedAlbumWeight[alb]; w > 0 {
						albScore = w
						albRef = likedAlbumTitle[alb]
					}
				}
				recentAux := 0
				for _, norm := range trackArtistsNorm(&s) {
					recentAux = max(recentAux, recentArtistWeight[norm])
				}
				durBonus := 0
				if len(s.Artists) > 0 && s.Duration > 0 {
					norm0 := normText(s.Artists[0].Name)
					for _, ld := range likedDurations[norm0] {
						diff := ld - s.Duration
						if diff < 0 {
							diff = -diff
						}
						if ld > 0 && diff*4 <= ld {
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
			key := historyKey(&s)
			hash := uint64(opts.Day)*0x9e3779b97f4a7c15 ^ 0xcbf29ce484222325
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
			s.Reason = reason
			primary := ""
			if len(s.Artists) > 0 {
				primary = normText(s.Artists[0].Name)
			}
			picks = append(picks, pick{t: s, primary: primary, score: score, tie: hash, already: isLiked})
		}
	}

	slices.SortFunc(picks, func(a, b pick) int {
		return cmp.Or(cmpBool(a.already, b.already), cmp.Compare(b.score, a.score), cmp.Compare(a.tie, b.tie))
	})

	// Apply artist diversity cap first, then interleave so consecutive tracks
	// avoid repeating the same primary artist whenever another artist is available.
	selected := make([]pick, 0, min(opts.Limit, len(picks)))
	artistCount := make(map[string]int)
	var overflow []pick
	perArtistCap := 3
	if opts.Limit > 20 {
		perArtistCap = 4
	}
	for _, p := range picks {
		if len(selected) >= opts.Limit {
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
		if len(selected) >= opts.Limit {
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
		out = append(out, selected[chosen].t)
		lastArtist = selected[chosen].primary
	}

	uniqueArt := make(map[string]bool)
	for i := range out {
		if len(out[i].Artists) > 0 {
			uniqueArt[normText(out[i].Artists[0].Name)] = true
		}
	}
	metrics := recommendMetrics{
		TotalCandidates: totalRaw,
		Deduped:         len(picks),
		UniqueArtists:   len(uniqueArt),
		ColdStart:       !hasLikes,
	}
	return out, metrics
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

func init() {
	_ = cmpBool
}
