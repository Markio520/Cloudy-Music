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
	err         string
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
	f.err = ""
	f.lastQueryAt = time.Now()
	f.gen++
	gen := f.gen
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	f.cancel = cancel
	go func() {
		defer cancel()
		found, err := m.SearchPlayable(ctx, artistQuery, player.ProbeSourceAudio, nil)
		var tracks []model.Track
		var errMsg string
		if err == nil {
			tracks = catalogSongs(found)
		} else if ctx.Err() != context.Canceled {
			errMsg = "暂时无法从已启用的音源获取更多歌曲，请检查网络或音源配置"
		}
		a.post(func() { a.finishFMSearchResult(gen, m, tracks, errMsg) })
	}()
}

func (a *app) finishFMSearch(gen int, m *customsource.Manager, tracks []model.Track) {
	a.finishFMSearchResult(gen, m, tracks, "")
}

func (a *app) finishFMSearchResult(gen int, m *customsource.Manager, tracks []model.Track, errMsg string) {
	f := &a.fm
	if f.gen != gen {
		return
	}
	f.searching, f.cancel = false, nil
	if m != a.pl.CustomSources.Load() {
		return
	}
	if errMsg != "" {
		f.err = errMsg
		return
	}
	f.err = ""
	if len(tracks) == 0 {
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

func (a *app) fmJumpTo(idx int) {
	if a.fm.exhausted || idx < 0 || idx >= len(a.fm.queue) {
		return
	}
	for j := a.fm.index; j < idx; j++ {
		if j >= 0 && j < len(a.fm.queue) {
			a.fmMarkSeen(a.fm.queue[j])
		}
	}
	a.fm.index = idx
	a.fmMarkSeen(a.fm.queue[idx])
	a.fmPlayQueueFromIndex()
}

func (a *app) fmDislikeCurrent() {
	cur := a.fmCurrent()
	if cur == nil {
		return
	}
	a.fmMarkSeen(*cur)
	rk := trackRecKey(cur)
	added := false
	if !slices.Contains(a.settings.DislikedTracks, rk) {
		a.settings.DislikedTracks = append(a.settings.DislikedTracks, rk)
		added = true
		if len(a.settings.DislikedTracks) > 500 {
			a.settings.DislikedTracks = a.settings.DislikedTracks[len(a.settings.DislikedTracks)-500:]
		}
	}
	a.settings.save()
	a.library.picks = localPicks{}
	if added {
		a.offerUndo("已跳过并减少此类推荐", func() {
			a.settings.DislikedTracks = slices.DeleteFunc(a.settings.DislikedTracks, func(s string) bool { return s == rk })
			a.settings.save()
			a.library.picks = localPicks{}
			a.fm.lastDislike = -1
			a.fmEnsure()
		})
	} else {
		a.say("fm", "已跳过并减少此类推荐")
	}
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
	var addedNorm, artistLabel string
	if len(cur.Artists) > 0 {
		artistLabel = strings.TrimSpace(cur.Artists[0].Name)
		name := normText(artistLabel)
		if name != "" && !slices.Contains(a.settings.DislikedArtists, name) {
			a.settings.DislikedArtists = append(a.settings.DislikedArtists, name)
			addedNorm = name
		}
	}
	a.settings.save()
	a.library.picks = localPicks{}
	if addedNorm != "" {
		msg := "后续将少听这位歌手"
		if artistLabel != "" {
			msg = "后续将少听「" + artistLabel + "」"
		}
		a.offerUndo(msg, func() {
			a.settings.DislikedArtists = slices.DeleteFunc(a.settings.DislikedArtists, func(s string) bool { return s == addedNorm })
			a.settings.save()
			a.library.picks = localPicks{}
			a.fm.lastDislike = -1
			a.fm.lastLibRev = -1
			a.fmEnsure()
		})
	} else {
		a.say("fm", "后续将少听这位歌手")
	}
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
	a.fm.err = ""
	a.fm.cancelSearch()
	a.fm.lastLibRev = -1
	a.fmEnsure()
	a.say("fm", "已重置本次私人 FM 推荐")
}

func (a *app) fmRetry() {
	a.fm.err = ""
	a.fm.exhausted = false
	a.fm.lastQueryAt = time.Time{}
	a.fm.lastLibRev = -1
	a.fmEnsure()
}

func (a *app) fmPage(c *ui.Context) {
	a.fmEnsure()
	p := a.pal
	top, bottom := a.insets(c)
	cur := a.fmCurrent()

	ui.Scroll(c.Key("fm-scroll")).Fill().Padding(top+14, pagePad, bottom+20, pagePad).Children(func() {
		ui.Column(c).Gap(16).Children(func() {
			ui.Text(c.Key("fm-head"), "私人 FM").FontSize(30).FontWeight(700).LetterSpacing(-0.6)

			if cur == nil || a.fm.exhausted {
				card := ui.Column(c.Key("fm-empty")).Padding(28, 24).Radius(20).Gap(10).Background(p.hover).Border(0.5, p.hairline)
				card.Children(func() {
					loading := a.fm.searching || a.sources.loading || (a.catalog.listing.cancel != nil && len(a.fm.seen) == 0)
					failed := !loading && a.fm.err != ""
					trulyExhausted := !loading && !failed && a.fm.exhausted && len(a.fm.seen) > 0

					switch {
					case loading:
						ui.Text(c, "正在为你挑选歌曲…").FontSize(15).FontWeight(600)
						ui.Text(c, "请稍候，正在整理可用曲库").FontSize(13).TextColor(p.muted)
					case failed:
						ui.Text(c, "暂时无法获取推荐歌曲").FontSize(15).FontWeight(600)
						ui.Text(c, a.fm.err).FontSize(13).TextColor(p.muted)
						ui.Row(c).Gap(10).Margin(6, 0, 0, 0).Wrap().Children(func() {
							if pillButton(c.Key("fm-retry"), iconReload, "重试", p.accent, p.onAccent).Clicked() {
								a.fmRetry()
							}
							if b := a.wordPill(c.Key("fm-sources"), iconHeadset, "管理音源", true); b.Clicked() {
								a.manageSources(b)
							}
						})
					case trulyExhausted:
						ui.Text(c, "本轮已听完").FontSize(15).FontWeight(600)
						ui.Text(c, "当前可推荐的歌曲已全部听完，可以重置后重新开始，或补充更多曲库").FontSize(13).TextColor(p.muted)
						ui.Row(c).Gap(10).Margin(6, 0, 0, 0).Wrap().Children(func() {
							if pillButton(c.Key("fm-reset"), iconReload, "重置本次已听", p.accent, p.onAccent).Clicked() {
								a.fmResetSession()
							}
							if a.wordPill(c.Key("fm-folder"), iconFolder, "添加文件夹", true).Clicked() {
								a.pickLibraryFolder()
							}
							if b := a.wordPill(c.Key("fm-sources"), iconHeadset, "管理音源", true); b.Clicked() {
								a.manageSources(b)
							}
						})
					default:
						ui.Text(c, "还没有可播放的歌曲").FontSize(15).FontWeight(600)
						ui.Text(c, "添加本地无损文件夹或导入音源后，私人 FM 会根据你的口味持续推荐").FontSize(13).TextColor(p.muted)
						ui.Row(c).Gap(10).Margin(6, 0, 0, 0).Wrap().Children(func() {
							if pillButton(c.Key("fm-folder"), iconFolder, "添加文件夹", p.accent, p.onAccent).Clicked() {
								a.pickLibraryFolder()
							}
							if b := a.wordPill(c.Key("fm-import"), iconHeadset, "导入音源", true); b.Clicked() {
								a.manageSources(b)
								a.sources.listOpen = true
								a.openImportChoice()
							}
						})
					}
				})
				return
			}

			playingThis := a.pl.Current() != nil && a.pl.Current().SameRecording(cur) && a.pl.Playing()
			liked := a.isLiked(cur)

			hero := ui.Row(c.Key("fm-card")).Padding(22, 24).Radius(20).Gap(22).AlignItems(ui.Center).
				Background(p.hover).Border(0.5, p.hairline)
			hero.Children(func() {
				artBox := ui.Box(c.Key("fm-art")).Size(140, 140).Radius(14).Shrink(0).Shadow(0, 10, 24, -8, p.cardShade)
				var bmp *ui.Bitmap
				var in float32
				if cur.Album.PicURL != "" {
					bmp = a.coverBitmap(artBox, true, cur.Album.PicURL, 300, 96)
					in = artIn(artBox, bmp)
				}
				artBox.Children(func() {
					if in < 1 {
						a.drawDefaultCover(c, cur, 140, 14, 1-in)
					}
					if bmp != nil {
						artImage(c, bmp, 14, in)
					}
				})
				ui.Column(c.Key("fm-meta")).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
					ui.Text(c, cur.Name).FontSize(22).FontWeight(700).LetterSpacing(-0.3).MaxLines(2)
					meta := cur.ArtistNames()
					if cur.Album.Name != "" {
						if meta != "" {
							meta += " · "
						}
						meta += cur.Album.Name
					}
					ui.Text(c, meta).FontSize(13.5).TextColor(p.muted).SingleLine()

					ui.Row(c.Key("fm-controls")).Gap(8).Margin(8, 0, 0, 0).AlignItems(ui.Center).Wrap().Children(func() {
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
						if len(cur.Artists) > 0 && a.wordPill(c.Key("fm-less-artist"), iconMinusCircle, "少听这位歌手", true).Clicked() {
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
				ui.Text(c, "即将播放").FontSize(15).FontWeight(700).Margin(10, 0, 0, 0)
				ui.Column(c.Key("fm-upcoming")).Gap(6).Children(func() {
					for i, tr := range upcoming {
						if i >= 4 {
							break
						}
						t := tr
						targetIdx := a.fm.index + 1 + i
						row := actionBase(c.Key(fmt.Sprintf("fm-up-%d", i))).Height(54).Padding(0, 14).Gap(12).Radius(14).
							AlignItems(ui.Center).Label(t.Name)
						bg := p.hover.Alpha(0.45)
						if row.Hovered() {
							bg = p.hover
						}
						row.Background(row.AnimateColor("bg", bg, motionHover))
						a.pressPose(row, 0.99)
						row.Children(func() {
							a.trackCover(c, &t, 96, 38, 8).Shrink(0)
							ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, t.Name).FontSize(13.5).FontWeight(600).SingleLine()
								sub := t.ArtistNames()
								if t.Album.Name != "" {
									if sub != "" {
										sub += " · "
									}
									sub += t.Album.Name
								}
								ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine()
							})
							if row.Hovered() {
								ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.accent).Shrink(0)
							}
							if d := t.Length(); d > 0 {
								ui.Text(c, clock(d)).FontSize(12).FontFeatures("tnum").TextColor(p.faint).Shrink(0)
							}
						})
						if row.Clicked() {
							a.fmJumpTo(targetIdx)
						}
					}
				})
			}
		})
	})
}

var _ = customsource.SourceConfig{}
