package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	"github.com/Markio520/Cloudy-Music/internal/recommend"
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

func (f *fmState) core() recommend.FMState {
	return recommend.FMState{
		Queue:       f.queue,
		Index:       f.index,
		Seen:        f.seen,
		Active:      f.active,
		PlayerQueue: f.playerQueue,
		Exhausted:   f.exhausted,
		Searching:   f.searching,
		Err:         f.err,
		Cancel:      f.cancel,
		Gen:         f.gen,
		LastQueryAt: f.lastQueryAt,
		LastLibRev:  f.lastLibRev,
		LastSrcRev:  f.lastSrcRev,
		LastDislike: f.lastDislike,
	}
}

func (f *fmState) syncFrom(s recommend.FMState) {
	f.queue = s.Queue
	f.index = s.Index
	f.seen = s.Seen
	f.active = s.Active
	f.playerQueue = s.PlayerQueue
	f.exhausted = s.Exhausted
	f.searching = s.Searching
	f.err = s.Err
	f.cancel = s.Cancel
	f.gen = s.Gen
	f.lastQueryAt = s.LastQueryAt
	f.lastLibRev = s.LastLibRev
	f.lastSrcRev = s.LastSrcRev
	f.lastDislike = s.LastDislike
}

func (f *fmState) withCore(fn func(*recommend.FMState)) {
	s := f.core()
	fn(&s)
	f.syncFrom(s)
}

func (f *fmState) cancelSearch() {
	f.withCore(func(s *recommend.FMState) {
		s.CancelSearch()
	})
}

func (f *fmState) sourcesChanged() {
	f.withCore(func(s *recommend.FMState) {
		s.SourcesChanged()
	})
}

func (a *app) fmPlayQueueFromIndex() {
	var tracks []model.Track
	a.fm.withCore(func(s *recommend.FMState) {
		tracks = s.StartFollowing()
	})
	if len(tracks) == 0 {
		return
	}
	a.playList(tracks, false)
}

func (a *app) fmPlayerFollowing() bool {
	var following bool
	a.fm.withCore(func(s *recommend.FMState) {
		following = s.IsFollowing(a.pl.Queue())
	})
	return following
}

func (a *app) fmMarkSeen(t model.Track) {
	a.fm.withCore(func(s *recommend.FMState) {
		s.MarkSeen(t)
	})
}

func (a *app) fmDailyInput() recommend.DailyInput {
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
	return recommend.DailyInput{
		Day:             dailySeed(recommendNow()),
		Likes:           a.localLikes(),
		Recent:          a.localRecent(),
		Groups:          all,
		EnabledSources:  enabled,
		StrictLossless:  a.sources.config.StrictLossless,
		DislikedTracks:  a.settings.DislikedTracks,
		DislikedArtists: a.settings.DislikedArtists,
		Limit:           40,
	}
}

func (a *app) fmEnsureInput() recommend.FMEnsureInput {
	return recommend.FMEnsureInput{
		BuildDaily:     a.fmDailyInput,
		DislikeCount:   len(a.settings.DislikedTracks) + len(a.settings.DislikedArtists),
		HasDislikeInfo: true,
		DislikedTracks: a.settings.DislikedTracks,
		LibRev:         a.library.revision,
		SrcRev:         a.sources.runtimeRev,
		PlayerQueue:    a.pl.Queue(),
		PlayerCurrent:  a.pl.Current(),
	}
}

func (a *app) fmCandidates(seedOffset int) []model.Track {
	s := a.fm.core()
	return s.Candidates(a.fmDailyInput(), seedOffset)
}

func (a *app) fmSyncWithPlayer() {
	a.fm.withCore(func(s *recommend.FMState) {
		s.SyncWithPlayer(a.pl.Queue(), a.pl.Current())
	})
}

func (a *app) fmEnsure() {
	var needSearch bool
	a.fm.withCore(func(s *recommend.FMState) {
		needSearch = s.Ensure(a.fmEnsureInput())
	})
	if needSearch {
		a.fmFetchLikedCatalogIfNeeded()
	}
}

// fmFetchLikedCatalogIfNeeded performs a single bounded, rate-limited search
// across user-enabled search-capable sources for the top liked artist when
// local candidates are exhausted. Never downloads full audio in background.
func (a *app) fmFetchLikedCatalogIfNeeded() {
	s := a.fm.core()
	if !s.CanStartSearch(time.Now(), 30*time.Second) {
		return
	}
	m := a.pl.CustomSources.Load()
	likes := a.localLikes()
	if m == nil || len(likes) == 0 {
		return
	}
	artistQuery := recommend.PickSearchArtist(likes)
	if artistQuery == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	var gen int
	a.fm.withCore(func(st *recommend.FMState) {
		gen = st.BeginSearch(time.Now(), cancel)
	})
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
	if a.fm.gen != gen {
		return
	}
	var accepted bool
	a.fm.withCore(func(s *recommend.FMState) {
		if m != a.pl.CustomSources.Load() {
			s.Searching = false
			s.Cancel = nil
			return
		}
		accepted = s.FinishSearch(gen, errMsg)
	})
	if !accepted || errMsg != "" || len(tracks) == 0 {
		return
	}
	// Merge into catalog cache (deduplicated) and refresh FM without touching disk downloads.
	merged, added := recommend.MergeCatalogTracks(a.catalog.tracks, tracks)
	if added {
		a.catalog.tracks = merged
		a.fm.exhausted = false
		a.fm.lastLibRev = -1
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
	if a.fmCurrent() == nil {
		return
	}
	var toggle bool
	var tracks []model.Track
	a.fm.withCore(func(s *recommend.FMState) {
		toggle, tracks = s.PlayCurrent(a.pl.Queue(), a.pl.Current())
	})
	if toggle {
		a.pl.TogglePlay()
		return
	}
	if len(tracks) > 0 {
		a.playList(tracks, false)
	}
}

func (a *app) fmNext() {
	if a.fmCurrent() == nil {
		return
	}
	var tracks []model.Track
	var needSearch bool
	a.fm.withCore(func(s *recommend.FMState) {
		tracks, needSearch = s.Next(a.fmEnsureInput())
	})
	if needSearch {
		a.fmFetchLikedCatalogIfNeeded()
	}
	if len(tracks) > 0 {
		a.playList(tracks, false)
	}
}

func (a *app) fmJumpTo(idx int) {
	var tracks []model.Track
	a.fm.withCore(func(s *recommend.FMState) {
		tracks = s.JumpTo(idx)
	})
	if len(tracks) > 0 {
		a.playList(tracks, false)
	}
}

func (a *app) fmDislikeCurrent() {
	if a.fmCurrent() == nil {
		return
	}
	var rk string
	var added bool
	a.fm.withCore(func(s *recommend.FMState) {
		a.settings.DislikedTracks, rk, added = s.DislikeCurrent(a.settings.DislikedTracks, 500)
	})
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
	a.fmEnsure()
	if next := a.fmCurrent(); next != nil {
		a.fmPlayQueueFromIndex()
	}
}

func (a *app) fmLessArtistCurrent() {
	if a.fmCurrent() == nil {
		return
	}
	var addedNorm, artistLabel string
	var added bool
	a.fm.withCore(func(s *recommend.FMState) {
		a.settings.DislikedArtists, addedNorm, artistLabel, added = s.LessArtistCurrent(a.settings.DislikedArtists)
	})
	a.settings.save()
	a.library.picks = localPicks{}
	if added && addedNorm != "" {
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
	a.fmEnsure()
	if next := a.fmCurrent(); next != nil {
		a.fmPlayQueueFromIndex()
	}
}

func (a *app) fmResetSession() {
	a.fm.withCore(func(s *recommend.FMState) {
		s.ResetSession()
	})
	a.fmEnsure()
	a.say("fm", "已重置本次私人 FM 推荐")
}

func (a *app) fmRetry() {
	a.fm.withCore(func(s *recommend.FMState) {
		s.Retry()
	})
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

			// Nothing to play at all: the empty state, as every other page's.
			if st := a.fm.core(); cur == nil && st.Status(a.sources.loading, a.catalog.listing.cancel != nil) == recommend.FMStatusEmpty {
				_, h := c.Size()
				ui.Column(c.Key("fm-none")).Height(max(320, h-260)).Children(func() {
					a.emptyState(c, iconRadio, "还没有可播放的歌曲", "", func() {
						if pillButton(c.Key("fm-folder"), iconFolder, "添加文件夹", p.accent, p.onAccent).Clicked() {
							a.pickLibraryFolder()
						}
						if b := pillButton(c.Key("fm-import"), iconHeadset, "导入音源", a.chip(), p.text); b.Clicked() {
							a.manageSources(b)
							a.sources.listOpen = true
							a.openImportChoice()
						}
					})
				})
				return
			}

			if cur == nil || a.fm.exhausted {
				card := ui.Column(c.Key("fm-empty")).Padding(28, 24).Radius(20).Gap(10).Background(p.hover).Border(0.5, p.hairline)
				card.Children(func() {
					st := a.fm.core()
					status := st.Status(a.sources.loading, a.catalog.listing.cancel != nil)

					switch status {
					case recommend.FMStatusLoading:
						ui.Text(c, "正在为你挑选歌曲…").FontSize(15).FontWeight(600)
						ui.Text(c, "请稍候，正在整理可用曲库").FontSize(13).TextColor(p.muted)
					case recommend.FMStatusError:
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
					case recommend.FMStatusExhausted:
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
						ui.Spacer(c)
						if pillIcon(c.Key("fm-like"), likeIcon, likeLabel, a.chip(), p.text).Clicked() {
							a.toggleLike(cur)
						}
						if pillIcon(c.Key("fm-dislike"), iconX, "不感兴趣", a.chip(), p.text).Clicked() {
							a.fmDislikeCurrent()
						}
						if len(cur.Artists) > 0 && pillIcon(c.Key("fm-less-artist"), iconMinusCircle, "少听这位歌手", a.chip(), p.text).Clicked() {
							a.fmLessArtistCurrent()
						}
					})
				})
			})

			st := a.fm.core()
			upcoming := st.Upcoming(4)
			if len(upcoming) > 0 {
				ui.Text(c, "即将播放").FontSize(15).FontWeight(700).Margin(10, 0, 0, 0)
				ui.Column(c.Key("fm-upcoming")).Gap(2).Children(func() {
					for i, tr := range upcoming {
						t := tr
						targetIdx := a.fm.index + 1 + i
						row := actionBase(c.Key(fmt.Sprintf("fm-up-%d", i))).Height(54).Padding(0, 14).Gap(12).Radius(14).
							AlignItems(ui.Center).Label(t.Name)
						bg := ui.Transparent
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
