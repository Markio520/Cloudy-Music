package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

type fmState struct {
	queue       []model.Track
	index       int
	seen        map[string]bool
	active      bool
	playerQueue []model.Track
	exhausted   bool
	searching   bool
	cancel      context.CancelFunc
	gen         int
	lastQueryAt time.Time
	lastLibRev  int
	lastSrcRev  int
	lastDislike int
}

func (f *fmState) cancelSearch() {
	f.gen++
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
	f.searching = false
}

func (f *fmState) sourcesChanged() {
	f.cancelSearch()
	f.lastQueryAt = time.Time{}
	// A local-only queue can keep following the player. Detach a mixed
	// queue rather than following the player's next remote selection.
	for _, track := range f.playerQueue {
		if track.LocalPath == "" {
			f.active, f.playerQueue = false, nil
			break
		}
	}
	if f.index >= 0 && f.index < len(f.queue) && f.queue[f.index].LocalPath != "" {
		f.queue = []model.Track{f.queue[f.index]}
	} else {
		f.queue = nil
	}
	f.index, f.exhausted = 0, false
}

func (a *app) fmPlayQueueFromIndex() {
	if a.fm.index < 0 || a.fm.index >= len(a.fm.queue) {
		return
	}
	tracks := slices.Clone(a.fm.queue[a.fm.index:])
	a.fm.active = true
	a.fm.playerQueue = slices.Clone(tracks)
	a.playList(tracks, false)
}

func (a *app) fmPlayerFollowing() bool {
	if !a.fm.active || len(a.fm.playerQueue) == 0 {
		return false
	}
	pq := a.pl.Queue()
	if len(pq) != len(a.fm.playerQueue) {
		a.fm.active = false
		a.fm.playerQueue = nil
		return false
	}
	for i := range pq {
		if !pq[i].SameRecording(&a.fm.playerQueue[i]) {
			a.fm.active = false
			a.fm.playerQueue = nil
			return false
		}
	}
	return true
}

func (a *app) fmMarkSeen(t model.Track) {
	if a.fm.seen == nil {
		a.fm.seen = make(map[string]bool)
	}
	for _, k := range t.IdentityKeys() {
		a.fm.seen[k] = true
	}
	a.fm.seen[trackRecKey(&t)] = true
}

func (a *app) fmCandidates(seedOffset int) []model.Track {
	all := make([][]model.Track, 0, 3+len(a.localPlaylists()))
	all = append(all, a.lib.tracks, a.downloadTracks(), a.catalog.tracks)
	for _, pl := range a.localPlaylists() {
		all = append(all, pl.Tracks)
	}
	var enabled map[string]bool
	if a.pl.CustomSources.Load() != nil {
		enabled = a.activeRecommendSources()
	} else {
		enabled = map[string]bool{}
	}
	tracks, _ := rankRecommendations(recommendOptions{
		Day:             dailySeed(recommendNow()) + 17 + seedOffset,
		Likes:           a.localLikes(),
		Recent:          a.localRecent(),
		Groups:          all,
		EnabledSources:  enabled,
		StrictLossless:  a.sources.config.StrictLossless,
		DislikedTracks:  a.settings.DislikedTracks,
		DislikedArtists: a.settings.DislikedArtists,
		ExcludeKeys:     a.fm.seen,
		Limit:           40,
	})
	return tracks
}

func (a *app) fmSyncWithPlayer() {
	f := &a.fm
	if f.exhausted || len(f.queue) == 0 || !a.fmPlayerFollowing() {
		return
	}
	cur := a.pl.Current()
	if cur == nil {
		return
	}
	if f.index >= 0 && f.index < len(f.queue) && f.queue[f.index].SameRecording(cur) {
		return
	}
	for i := f.index + 1; i < len(f.queue); i++ {
		if f.queue[i].SameRecording(cur) {
			for j := f.index; j < i; j++ {
				a.fmMarkSeen(f.queue[j])
			}
			f.index = i
			return
		}
	}
}

func (a *app) fmEnsure() {
	f := &a.fm
	a.fmSyncWithPlayer()
	dislikes := len(a.settings.DislikedTracks) + len(a.settings.DislikedArtists)
	dislikeChanged := f.lastDislike != dislikes
	stale := f.lastLibRev != a.library.revision || f.lastSrcRev != a.sources.runtimeRev || dislikeChanged
	if f.queue == nil && !f.exhausted {
		stale = true
	}
	if !stale && f.index < len(f.queue) {
		return
	}
	// Preserve the currently displayed/playing FM track when only library/source
	// metadata changed (e.g., user liked the current track) and it isn't disliked.
	var keepCurrent *model.Track
	if !dislikeChanged && f.index >= 0 && f.index < len(f.queue) {
		cand := f.queue[f.index]
		if !slices.Contains(a.settings.DislikedTracks, trackRecKey(&cand)) {
			keepCurrent = &cand
		}
	}
	f.lastLibRev = a.library.revision
	f.lastSrcRev = a.sources.runtimeRev
	f.lastDislike = dislikes
	next := a.fmCandidates(f.gen)
	if keepCurrent != nil {
		filtered := make([]model.Track, 0, len(next)+1)
		filtered = append(filtered, *keepCurrent)
		for _, tr := range next {
			if !tr.SameRecording(keepCurrent) {
				filtered = append(filtered, tr)
			}
		}
		next = filtered
	}
	f.queue = next
	f.index = 0
	f.exhausted = len(next) == 0
	if f.exhausted {
		a.fmFetchLikedCatalogIfNeeded()
	}
}

// fmFetchLikedCatalogIfNeeded performs a single bounded, rate-limited search
// across user-enabled search-capable sources for the top liked artist when
// local candidates are exhausted. Never downloads full audio in background.
func (a *app) fmFetchLikedCatalogIfNeeded() {
	f := &a.fm
	if f.searching || time.Since(f.lastQueryAt) < 30*time.Second {
		return
	}
	m := a.pl.CustomSources.Load()
	likes := a.localLikes()
	if m == nil || len(likes) == 0 {
		return
	}
	var artistQuery string
	for _, tr := range likes {
		if len(tr.Artists) > 0 && strings.TrimSpace(tr.Artists[0].Name) != "" && tr.Artists[0].Name != "未知歌手" {
			artistQuery = strings.TrimSpace(tr.Artists[0].Name)
			break
		}
	}
	if artistQuery == "" {
		return
	}
	f.searching = true
	f.lastQueryAt = time.Now()
	f.gen++
	gen := f.gen
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	f.cancel = cancel
	go func() {
		defer cancel()
		found, err := m.SearchPlayable(ctx, artistQuery, player.ProbeSourceAudio, nil)
		var tracks []model.Track
		if err == nil {
			tracks = catalogSongs(found)
		}
		a.post(func() { a.finishFMSearch(gen, m, tracks) })
	}()
}

func (a *app) finishFMSearch(gen int, m *customsource.Manager, tracks []model.Track) {
	f := &a.fm
	if f.gen != gen {
		return
	}
	f.searching, f.cancel = false, nil
	if m != a.pl.CustomSources.Load() || len(tracks) == 0 {
		return
	}
	// Merge into catalog cache (deduplicated) and refresh FM without touching disk downloads.
	seen := make(map[string]bool, len(a.catalog.tracks))
	for i := range a.catalog.tracks {
		markIdentity(seen, &a.catalog.tracks[i])
	}
	added := false
	for _, tr := range tracks {
		if !identitySeen(seen, &tr) {
			markIdentity(seen, &tr)
			a.catalog.tracks = append(a.catalog.tracks, tr)
			added = true
		}
	}
	if added {
		f.exhausted = false
		f.lastLibRev = -1
		a.fmEnsure()
	}
}

func (a *app) fmCurrent() *model.Track {
	a.fmEnsure()
	if a.fm.exhausted || a.fm.index < 0 || a.fm.index >= len(a.fm.queue) {
		return nil
	}
	return &a.fm.queue[a.fm.index]
}

func (a *app) fmPlayCurrent() {
	cur := a.fmCurrent()
	if cur == nil {
		return
	}
	if a.fmPlayerFollowing() {
		if playing := a.pl.Current(); playing != nil && playing.SameRecording(cur) {
			a.pl.TogglePlay()
			return
		}
	}
	a.fmMarkSeen(*cur)
	a.fmPlayQueueFromIndex()
}

func (a *app) fmNext() {
	cur := a.fmCurrent()
	if cur == nil {
		return
	}
	a.fmMarkSeen(*cur)
	a.fm.index++
	if a.fm.index >= len(a.fm.queue) {
		a.fm.lastLibRev = -1
		a.fmEnsure()
	}
	if next := a.fmCurrent(); next != nil {
		a.fmPlayQueueFromIndex()
	}
}

func (a *app) fmDislikeCurrent() {
	cur := a.fmCurrent()
	if cur == nil {
		return
	}
	a.fmMarkSeen(*cur)
	rk := trackRecKey(cur)
	if !slices.Contains(a.settings.DislikedTracks, rk) {
		a.settings.DislikedTracks = append(a.settings.DislikedTracks, rk)
		if len(a.settings.DislikedTracks) > 500 {
			a.settings.DislikedTracks = a.settings.DislikedTracks[len(a.settings.DislikedTracks)-500:]
		}
	}
	a.settings.save()
	a.library.picks = localPicks{}
	a.say("fm", "已跳过并减少此类推荐")
	// Force re-rank excluding the disliked track; index 0 is already the next candidate.
	a.fm.lastDislike = -1
	a.fmEnsure()
	if next := a.fmCurrent(); next != nil {
		a.fmPlayQueueFromIndex()
	}
}

func (a *app) fmLessArtistCurrent() {
	cur := a.fmCurrent()
	if cur == nil {
		return
	}
	a.fmMarkSeen(*cur)
	if len(cur.Artists) > 0 {
		name := normText(cur.Artists[0].Name)
		if name != "" && !slices.Contains(a.settings.DislikedArtists, name) {
			a.settings.DislikedArtists = append(a.settings.DislikedArtists, name)
		}
	}
	a.settings.save()
	a.library.picks = localPicks{}
	a.say("fm", "后续将减少该歌手的推荐")
	// Force re-rank excluding the current track and deprioritizing the artist;
	// index 0 is already the next candidate.
	a.fm.lastDislike = -1
	a.fm.lastLibRev = -1
	a.fmEnsure()
	if next := a.fmCurrent(); next != nil {
		a.fmPlayQueueFromIndex()
	}
}

func (a *app) fmResetSession() {
	a.fm.seen = make(map[string]bool)
	a.fm.active = false
	a.fm.playerQueue = nil
	a.fm.exhausted = false
	a.fm.cancelSearch()
	a.fm.lastLibRev = -1
	a.fmEnsure()
	a.say("fm", "已重置本次私人 FM 推荐")
}

func (a *app) fmPage(c *ui.Context) {
	a.fmEnsure()
	p := a.pal
	top, bottom := a.insets(c)
	cur := a.fmCurrent()
	likesN := len(a.localLikes())
	sub := "优先根据「我喜欢的音乐」在本机生成"
	if likesN == 0 {
		sub = "暂无收藏 · 先从本机曲库为你探索"
	}

	ui.Scroll(c.Key("fm-scroll")).Fill().Padding(top+14, pagePad, bottom+20, pagePad).Children(func() {
		ui.Column(c).Gap(16).Children(func() {
			ui.Column(c.Key("fm-head")).Gap(6).Children(func() {
				ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(p.accent)
				ui.Text(c, "私人 FM").FontSize(30).FontWeight(700).LetterSpacing(-0.6)
				if likesN == 0 {
					ui.Text(c, "点击歌曲旁的爱心收藏喜欢的歌后，私人 FM 会优先围绕你的偏好看齐。").FontSize(12.5).TextColor(p.muted)
				}
			})

			if cur == nil || a.fm.exhausted {
				card := ui.Column(c.Key("fm-empty")).Padding(28, 24).Radius(20).Gap(12).Background(p.hover).Border(0.5, p.hairline)
				card.Children(func() {
					title := "当前可播候选已听完"
					body := "你可以重置本次已听记录，或添加更多本地文件夹与已授权音源。"
					if a.fm.searching {
						title = "正在从已授权音源查找更多相关歌曲…"
					}
					ui.Text(c, title).FontSize(16).FontWeight(700)
					ui.Text(c, body).FontSize(13).TextColor(p.muted)
					ui.Row(c).Gap(10).Wrap().Children(func() {
						if pillButton(c.Key("fm-reset"), iconReload, "重置本次已听", p.accent, p.onAccent).Clicked() {
							a.fmResetSession()
						}
						if b := a.wordPill(c.Key("fm-sources"), iconHeadset, "管理音源", true); b.Clicked() {
							a.manageSources(b)
						}
						if a.wordPill(c.Key("fm-folder"), iconFolder, "添加文件夹", true).Clicked() {
							a.pickLibraryFolder()
						}
					})
				})
				return
			}

			playingThis := a.pl.Current() != nil && a.pl.Current().SameRecording(cur) && a.pl.Playing()
			liked := a.isLiked(cur)

			hero := ui.Row(c.Key("fm-card")).Padding(22, 24).Radius(20).Gap(22).AlignItems(ui.Center).
				Background(p.hover).Border(0.5, p.hairline)
			hero.Children(func() {
				ui.Box(c.Key("fm-art")).Size(136, 136).Radius(14).Shrink(0).Children(func() {
					if cur.Album.PicURL != "" {
						a.coverFill(c, cur.Album.PicURL, 300, 14)
					} else {
						ui.Box(c).Fill().Draw(func(pt *ui.Painter, r ui.Rect) {
							drawRecord(pt, r, nil, 0)
						})
					}
				})
				ui.Column(c.Key("fm-meta")).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
					if cur.Reason != "" {
						ui.Row(c).Children(func() {
							ui.Text(c, cur.Reason).FontSize(11).FontWeight(600).TextColor(p.accent).
								Padding(3, 9).Radius(999).Background(p.accent.Alpha(0.12)).SingleLine()
						})
					}
					ui.Text(c, cur.Name).FontSize(22).FontWeight(700).LetterSpacing(-0.3).MaxLines(2)
					meta := cur.ArtistNames()
					if cur.Album.Name != "" {
						meta += " · " + cur.Album.Name
					}
					ui.Text(c, meta).FontSize(13.5).TextColor(p.muted).SingleLine()

					ui.Row(c.Key("fm-controls")).Gap(10).Margin(8, 0, 0, 0).AlignItems(ui.Center).Wrap().Children(func() {
						playIcon, playLabel := iconPlay, "播放"
						if playingThis {
							playIcon, playLabel = iconPause, "暂停"
						}
						if pillButton(c.Key("fm-play"), playIcon, playLabel, p.accent, p.onAccent).Clicked() {
							a.fmPlayCurrent()
						}
						if a.wordPill(c.Key("fm-next"), iconNext, "下一首", true).Clicked() {
							a.fmNext()
						}
						likeIcon, likeLabel := iconHeart, "喜欢"
						if liked {
							likeIcon, likeLabel = iconHeartFill, "取消喜欢"
						}
						if a.wordPill(c.Key("fm-like"), likeIcon, likeLabel, true).Clicked() {
							a.toggleLike(cur)
						}
						if a.wordPill(c.Key("fm-dislike"), iconX, "不感兴趣", true).Clicked() {
							a.fmDislikeCurrent()
						}
						if len(cur.Artists) > 0 && a.wordPill(c.Key("fm-less-artist"), iconTrash, "减少类似推荐", true).Clicked() {
							a.fmLessArtistCurrent()
						}
					})
				})
			})

			var upcoming []model.Track
			if !a.fm.exhausted && a.fm.index >= 0 && a.fm.index+1 < len(a.fm.queue) {
				upcoming = a.fm.queue[a.fm.index+1:]
			}
			if len(upcoming) > 0 {
				ui.Text(c, fmt.Sprintf("即将播放（剩余 %d 首）", len(upcoming))).FontSize(15).FontWeight(700).Margin(10, 0, 0, 0)
				for i, tr := range upcoming {
					if i >= 4 {
						break
					}
					t := tr
					row := ui.Row(c.Key(fmt.Sprintf("fm-up-%d", i))).Height(54).Padding(0, 14).Gap(12).Radius(14).
						AlignItems(ui.Center).Background(p.hover.Alpha(0.5))
					row.Children(func() {
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, t.Name).FontSize(13.5).FontWeight(600).SingleLine()
							ui.Text(c, t.ArtistNames()).FontSize(12).TextColor(p.muted).SingleLine()
						})
						if t.Reason != "" {
							ui.Text(c, t.Reason).FontSize(10.5).FontWeight(600).TextColor(p.accent).
								Padding(2, 7).Radius(999).Background(p.accent.Alpha(0.1)).SingleLine()
						}
					})
				}
			}
		})
	})
}

var _ = customsource.SourceConfig{}
