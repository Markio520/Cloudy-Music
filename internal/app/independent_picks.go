package app

import (
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/recommend"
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
	return recommend.DailySeed(t)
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

type recommendOptions = recommend.DailyInput

type recommendMetrics = recommend.DailyMetrics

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
	return recommend.NormText(s)
}

func trackVersionTag(t *model.Track) string {
	return recommend.TrackVersionTag(t)
}

func trackTitleCore(t *model.Track) string {
	return recommend.TrackTitleCore(t)
}

func trackArtistsNorm(t *model.Track) []string {
	return recommend.TrackArtistsNorm(t)
}

func isPlayableCandidate(s *model.Track, enabled map[string]bool, strictLossless bool) bool {
	return recommend.IsPlayableCandidate(s, enabled, strictLossless)
}

func trackRecKey(s *model.Track) string {
	return recommend.TrackRecKey(s)
}

func rankLocalSongsWithOptions(opts recommendOptions) []model.Track {
	return recommend.RankDailyTracks(opts)
}

func rankRecommendations(opts recommendOptions) ([]model.Track, recommendMetrics) {
	return recommend.RankDaily(opts)
}
