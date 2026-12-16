package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/netease"
)

// The catalog, local scan and downloads each publish fresh slices when
// changed. Keep the results between frames, until one of those changes or
// the listener edits a playlist, likes or plays something.
type localPicks struct {
	day    int
	source [3]*netease.Track
	sizes  [3]int
	tracks []netease.Track
}

func (a *app) localRecommendations() []netease.Track {
	sources := [3][]netease.Track{a.lib.tracks, a.downloadTracks(), a.catalog.tracks}
	key := localPicks{day: time.Now().YearDay()}
	for i, s := range sources {
		if len(s) > 0 {
			key.source[i], key.sizes[i] = &s[0], len(s)
		}
	}
	prev := &a.library.picks
	if key.day == prev.day && key.source == prev.source && key.sizes == prev.sizes {
		return prev.tracks
	}
	all := sources[:]
	for _, pl := range a.localPlaylists() {
		all = append(all, pl.Tracks)
	}
	key.tracks = rankLocalSongs(key.day, a.localLikes(), a.localRecent(), all)
	*prev = key
	return key.tracks
}

// Prefer unheard recordings by artists the listener returns to. A daily
// rotation breaks ties without sending any of the history to a service.
func rankLocalSongs(day int, likes, recent []netease.Track, groups [][]netease.Track) []netease.Track {
	affinity := map[string]int{}
	known := map[string]bool{}
	artist := func(t *netease.Track) string {
		if len(t.Artists) == 0 {
			return ""
		}
		return strings.ToLower(strings.TrimSpace(t.Artists[0].Name))
	}
	for i, list := range [][]netease.Track{likes, recent} {
		for j := range list {
			s := &list[j]
			known[historyKey(s)] = true
			if name := artist(s); name != "" && name != "未知歌手" {
				if i == 0 {
					affinity[name] += 3
				} else {
					affinity[name]++
				}
			}
		}
	}
	type pick struct {
		t     *netease.Track
		score int
		tie   uint64
	}
	seen := map[string]bool{}
	var picks []pick
	for _, songs := range append(groups, likes, recent) {
		for i := range songs {
			s := &songs[i]
			if s.LocalPath != "" && !losslessPath(s.LocalPath) {
				continue
			}
			key := historyKey(s)
			if seen[key] {
				continue
			}
			seen[key] = true
			score := min(affinity[artist(s)], 20)
			if !known[key] {
				score += 4
			}
			// Mix a different daily seed into a stable song identity.
			hash := uint64(day)
			for i := 0; i < len(key); i++ {
				hash = (hash ^ uint64(key[i])) * 1099511628211
			}
			picks = append(picks, pick{s, score, hash})
		}
	}
	slices.SortFunc(picks, func(a, b pick) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.tie, b.tie))
	})
	out := make([]netease.Track, 0, min(30, len(picks)))
	for _, p := range picks[:cap(out)] {
		out = append(out, *p.t)
	}
	return out
}
