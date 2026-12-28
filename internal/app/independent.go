package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// Run sets independent before creating any window. Old view fixtures can
// still exercise the original behavior without touching real profiles.
var independent bool

// Custom services use a separate, explicitly configured transport. Block
// implicit network clients, including any left in shared legacy views.
type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("此版本只连接已配置的音源")
}

func disableImplicitNetwork() { http.DefaultTransport = offlineTransport{} }

func (a *app) fetchIndependentCover(raw string, limit int64) ([]byte, error) {
	return a.pl.FetchSourceCover(context.Background(), raw, limit)
}

type independentCatalog struct {
	original                                   *model.Track
	filter                                     string
	initialized                                bool
	tracks, matches                            []model.Track
	listing, searching                         catalogRequest
	last                                       *model.Track
	wasPlaying                                 bool
	results                                    []model.Track
	localSearch                                customsource.CatalogSearch[model.Track]
	cachedRemote, cachedFiles, cachedDownloads *model.Track
	cachedQuery, cachedFilter                  string
	sizes                                      [3]int
	post                                       func(func())
}

type catalogRequest struct {
	originals map[[2]string]bool
	gen       int
	cancel    context.CancelFunc
	query     string
	scope     string
	failed    bool
	rejected  map[[2]string]bool
}

// Release old library snapshots even when their page is not visible.
func (c *independentCatalog) dropMerged() {
	c.localSearch = customsource.CatalogSearch[model.Track]{}
	c.cachedFiles, c.cachedDownloads, c.cachedRemote = nil, nil, nil
	c.results, c.original = nil, nil
}

func (r *catalogRequest) clear() {
	r.gen++
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel = nil
	r.failed = false
	r.rejected = nil
	r.originals = nil
	r.query = ""
	r.scope = ""
}

// Invalidate old requests and preloads before starting the first request
// for the new source set. Restoring a saved queue must wait for config.
func (a *app) sourcesChanged() {
	a.sources.runtimeRev++
	a.fm.sourcesChanged()
	for _, j := range a.offline {
		if j.stop(false) && j.cancel == nil && j.failed == "" {
			j.failed = "音源已变更，请重试"
		}
	}
	if len(a.offline) > 0 {
		a.saveOffline()
	}
	cat := &a.catalog
	cat.filter = ""
	cat.listing.clear()
	cat.searching.clear()
	cat.tracks, cat.matches = nil, nil
	cat.dropMerged()
	if a.win == nil {
		return
	}
	if !cat.initialized {
		cat.initialized = true
		a.restoreSession()
		a.restoreOffline()
	} else {
		a.pl.SourcesChanged()
	}
	a.queryCatalog("")
	if a.route.page == pageSearch {
		a.queryCatalog(a.route.query)
	}
	if a.hasLoopbackBridgeSource() {
		if a.settings.BridgeAutoStart && a.settings.BridgeSHA256 != "" {
			a.maybeAutoStartBridge()
		} else if a.settings.BridgeAutoPrompt {
			a.checkBridgeStatus()
		}
	}
}

func (a *app) noteIndependentPlay() {
	if t := a.pl.Current(); t != nil && a.pl.Err() != "" && !a.pl.Ready() && t.LocalPath == "" && a.catalog.searching.query != "" {
		req := &a.catalog.searching
		if req.reject(*t) {
			a.catalog.matches = req.remaining(a.catalog.matches)
		}
	}
	playing := a.pl.Ready() && a.pl.Playing()
	if a.catalog.wasPlaying && !playing {
		a.applyPendingRemoteQueueIfIdle()
		if a.settings.CloudSyncProgress && a.privateCloud.canUpload() {
			a.syncCloudExtras(true)
		}
	}
	a.catalog.wasPlaying = playing
	if !playing {
		a.applyPendingRemoteQueueIfIdle()
		return
	}
	t := a.pl.Current()
	if t != nil && a.catalog.last != t {
		a.catalog.last = t
		a.recordLocalPlay(*t)
		if a.settings.CloudSyncProgress && a.privateCloud.canUpload() {
			a.syncCloudExtras(true)
		}
	}
}

// A signed URL can stop working between a successful probe and a click.
// Drop only those candidates for this search, including in later replies.
func (r *catalogRequest) reject(song model.Track) bool {
	if r.rejected == nil {
		r.rejected = make(map[[2]string]bool)
	}
	before := len(r.rejected)
	for _, c := range song.Candidates {
		if song.PinnedSource == "" || c.SourceID == song.PinnedSource {
			r.rejected[[2]string{c.SourceID, c.Key}] = true
		}
	}
	return len(r.rejected) > before
}

func (r *catalogRequest) remaining(songs []model.Track) []model.Track {
	if len(r.rejected) == 0 {
		return songs
	}
	out := make([]model.Track, 0, len(songs))
	for _, song := range songs {
		candidates := song.Candidates
		song.Candidates = nil
		song.Downloadable = false
		for _, c := range candidates {
			if !r.rejected[[2]string{c.SourceID, c.Key}] {
				song.Candidates = append(song.Candidates, c)
				song.Downloadable = song.Downloadable || c.Downloadable
			}
		}
		if len(song.Candidates) > 0 {
			song.SourceID, song.SourceKey = song.Candidates[0].SourceID, song.Candidates[0].Key
			out = append(out, song)
		}
	}
	return out
}

func independentPage(page pageKind) bool {
	switch page {
	case pageHome, pageDaily, pageFM, pagePlaylist, pageLocal, pageRecent, pageDownloads, pageSearch:
		return true
	}
	return false
}

func (a *app) loadIndependent(r route) {
	if r.page != pageSearch {
		a.catalog.searching.clear()
	}
	switch r.page {
	case pageSearch:
		if len(a.settings.LocalFolders) > 0 && (a.catalog.filter == "" || a.catalog.filter == "local") {
			a.loadLibrary(false)
		}
		a.queryCatalog(r.query)
	case pageLocal:
		a.loadLibrary(false)
	case pageDownloads:
		a.loadDownloads(false)
	}
}

// independentLookup is also used by the automation worker.
func (a *app) independentLookup(ctx context.Context, query string) ([]model.Track, error) {
	return lookupSource(ctx, a.pl.CustomSources.Load(), query)
}

func lookupSource(ctx context.Context, m *customsource.Manager, query string) ([]model.Track, error) {
	results, err := m.SearchPlayable(ctx, query, player.ProbeSourceAudio, nil)
	if err != nil {
		return nil, err
	}
	return catalogSongs(results), nil
}
func catalogSongs(results []customsource.Track) []model.Track {
	tracks := make([]model.Track, 0, len(results))
	for _, v := range results {
		tracks = append(tracks, model.FromSourceTrack(v))
	}
	return tracks
}

// Keep credits with this search snapshot. Background lookups also update
// Manager.Recent, so that cache cannot describe the visible search.
func searchCredits(found []customsource.Track) map[[2]string]bool {
	return customsource.SearchCredits(found)
}

func (a *app) catalogPost(fn func()) {
	if a.catalog.post != nil {
		a.catalog.post(fn)
		return
	}
	a.post(fn)
}

func sameTrackSnapshot(a, b []model.Track) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := &a[i], &b[i]
		if x.ID != y.ID || x.SourceID != y.SourceID || x.SourceKey != y.SourceKey ||
			x.PinnedSource != y.PinnedSource || x.LocalPath != y.LocalPath ||
			x.Downloadable != y.Downloadable || len(x.Candidates) != len(y.Candidates) {
			return false
		}
		for j := range x.Candidates {
			if x.Candidates[j].SourceID != y.Candidates[j].SourceID ||
				x.Candidates[j].Key != y.Candidates[j].Key ||
				x.Candidates[j].Downloadable != y.Candidates[j].Downloadable {
				return false
			}
		}
	}
	return true
}

func (a *app) queryCatalog(query string) {
	c := &a.catalog
	req, results := &c.listing, &c.tracks
	if query != "" {
		req, results = &c.searching, &c.matches
	}
	scope := c.filter
	if query == "" {
		scope = ""
	}
	prevScope := req.scope
	req.clear()
	req.query = query
	req.scope = scope
	if query != "" || scope == "local" || scope != prevScope {
		*results = nil
	}
	if scope == "local" {
		return
	}
	m := a.pl.CustomSources.Load()
	if m == nil || (a.win == nil && c.post == nil) {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	req.cancel = cancel
	gen := req.gen
	go func() {
		defer cancel()
		progress := func(part []customsource.Track) {
			songs := catalogSongs(part)
			credits := searchCredits(part)
			a.catalogPost(func() {
				if req.gen == gen && req.cancel != nil {
					req.originals = credits
					next := req.remaining(songs)
					if !sameTrackSnapshot(*results, next) {
						*results = next
					}
				}
			})
		}
		var found []customsource.Track
		var err error
		if query == "" {
			found, err = m.SearchProgressFor(ctx, scope, query, progress)
		} else {
			found, err = m.SearchPlayableFor(ctx, scope, query, player.ProbeSourceAudio, progress)
		}
		tracks := catalogSongs(found)
		credits := searchCredits(found)
		a.catalogPost(func() {
			if req.gen != gen {
				return
			}
			req.cancel = nil
			req.failed = err != nil && !errors.Is(err, context.Canceled)
			if err == nil && m.Partial() {
				a.say("sources", "有目录读取失败，搜索结果可能不全")
			}
			if err == nil {
				req.originals = credits
				next := req.remaining(tracks)
				if !sameTrackSnapshot(*results, next) {
					*results = next
				}
			}
		})
	}()
}

func losslessPath(path string) bool {
	return customsource.LosslessPath(path)
}

func firstTrack(tracks []model.Track) *model.Track {
	if len(tracks) == 0 {
		return nil
	}
	return &tracks[0]
}

// The three inputs are immutable snapshots. Merge when a scan or request
// finishes, not every frame, and match local metadata without sending it.
func (a *app) catalogTracks(query string) []model.Track {
	c := &a.catalog
	remote := c.tracks
	filterKey := ""
	if query != "" {
		remote = c.matches
		if c.filter == "local" {
			remote = nil
			filterKey = "local"
		}
	}
	files, downloads := a.lib.tracks, a.downloadTracks()
	sizes := [3]int{len(remote), len(files), len(downloads)}
	if c.results != nil && c.cachedRemote == firstTrack(remote) && c.cachedFiles == firstTrack(files) && c.cachedDownloads == firstTrack(downloads) && c.cachedQuery == query && c.cachedFilter == filterKey && c.sizes == sizes {
		return c.results
	}
	if c.cachedFiles != firstTrack(files) || c.cachedDownloads != firstTrack(downloads) ||
		c.sizes[1] != len(files) || c.sizes[2] != len(downloads) {
		c.localSearch = customsource.CatalogSearch[model.Track]{}
	}
	c.cachedRemote, c.cachedFiles, c.cachedDownloads = firstTrack(remote), firstTrack(files), firstTrack(downloads)
	c.cachedQuery, c.cachedFilter, c.sizes = query, filterKey, sizes
	c.original = nil
	result, localCount := c.localSearch.Merge(
		query,
		[][]model.Track{files, downloads},
		remote,
		func(t model.Track) string { return t.LocalPath },
		func(t model.Track) string { return t.Name + " " + t.ArtistNames() + " " + t.Album.Name },
	)
	if strings.TrimSpace(query) != "" {
		c.original = originalFirst(result[localCount:])
	}
	c.results = result
	return result
}

func (a *app) listMenu(id int64) [][]menuAction {
	actions := a.localListActions(id)
	if len(actions) < 2 {
		return nil
	}
	var top []menuAction
	if pl := a.localPlaylist(id); pl != nil && len(pl.Tracks) > 1 {
		order := menuAction{label: "调整顺序", icon: iconReorder, do: func() { a.startOrder(pl) }}
		if !library.RowsIdentified(pl.Tracks) {
			order.locked = library.ErrRowsUnidentified.Error()
		}
		top = append(top, order)
	}
	top = append(top, actions[0])
	groups := [][]menuAction{top}
	if pl := a.localPlaylist(id); pl != nil && pl.Imported {
		// 已导入歌单的管理入口（重启后也能进入状态页补匹配/锁定/改选）。
		groups = append(groups, []menuAction{{label: "管理导入…", icon: iconDownload, do: func() { a.openPlaylistImportManage(id) }}})
	}
	return append(groups, actions[1:])
}

func (a *app) independentSongActions(song model.Track) [][]menuAction {
	return a.songGroups(song, 0)
}

func (a *app) songGroups(song model.Track, pid int64) [][]menuAction {
	play := a.nextActions(song)
	label, heart := "喜欢", iconHeart
	if a.isLiked(&song) {
		label, heart = "取消喜欢", iconHeartFill
	}
	play = append(play, menuAction{label: label, icon: heart, do: func() { a.toggleLike(&song) }})
	lists := a.playlistActions(&song, pid)
	extra := []menuAction{{label: "复制歌名", icon: iconCopy, do: func() { copyText(song.Name) }}}
	if artists := song.ArtistNames(); artists != "" {
		extra[0].alternate = &menuAction{label: "复制歌名和歌手", do: func() { copyText(song.Name + " - " + artists) }}
	}
	if song.LocalPath != "" {
		extra = append(extra, menuAction{label: "在文件夹中显示", icon: iconFolder, do: func() { mygo.Shell.ShowItemInFolder(song.LocalPath) }})
	} else if path := a.checkedOriginFile(song); path != "" {
		extra = append(extra, menuAction{label: "在文件夹中显示", icon: iconFolder, do: func() { a.showDownloaded(path) }})
	} else if canDownloadTrack(song) {
		extra = append(extra, menuAction{label: "下载到本机", icon: iconDownload, do: func() { a.downloadIndependent(song) }})
	}
	if a.trackSourceMissing(song) {
		extra = append(extra,
			menuAction{label: "重新关联本地文件…", icon: iconFolder, do: func() { a.relinkTrackFile(song) }},
			menuAction{label: "搜索可用音源", icon: iconSearch, do: func() { a.search(song.Name) }},
		)
	}
	extra = append(extra, menuAction{label: "下载歌词", icon: iconLyrics, do: func() { a.openLyricDownload(song) }})
	if song.Album.PicURL != "" {
		extra = append(extra, a.coverAction(&song))
	}
	groups := [][]menuAction{append(play, lists[0]), extra}
	if len(song.Candidates) > 1 {
		var sources []menuAction
		activeSource := song.PinnedSource
		if activeSource == "" {
			activeSource = song.SourceID
		}
		for _, candidate := range song.Candidates {
			candidate := candidate
			if name := a.pl.CustomSources.Load().Name(candidate.SourceID); name != "" {
				sources = append(sources, menuAction{
					icon:    iconHeadset,
					label:   "用 " + name + " 播放",
					checked: candidate.SourceID == activeSource,
					do: func() {
						t := song
						t.PinnedSource = candidate.SourceID
						if j := a.offline[offlineKey(t)]; j != nil && j.track.PinnedSource != t.PinnedSource {
							a.removeOffline(offlineKey(t))
							a.saveOffline()
						}
						a.markCloudExtraDirty("queue")
						a.pl.PlayNow(t)
					},
				})
			}
		}
		if len(sources) > 0 {
			groups = append(groups, sources)
		}
	}
	if acts := a.ownLyricsActions(song); len(acts) > 0 {
		groups = append(groups, acts)
	}
	if len(lists) > 1 {
		groups = append(groups, lists[1:])
	}
	return groups
}

func (a *app) trackSourceMissing(song model.Track) bool {
	if song.LocalPath != "" {
		return false
	}
	if song.SourceID == "" && song.SourceKey == "" {
		return false
	}
	if song.SourceID == "device-file" || song.SourceID == "local" || song.SourceID == "legacy-id" || song.SourceID == "" {
		return a.fileOfOtherDevice(song) == ""
	}
	m := a.pl.CustomSources.Load()
	return m == nil || m.Name(song.SourceID) == ""
}

// relinkFile reads the file at path as a song to relink to, once it is known
// to play: relinking replaces the song's source in every playlist.
func relinkFile(path string, artDir string) (model.Track, error) {
	s, err := local.Read(path)
	if err != nil {
		return model.Track{}, errors.New("无法读取所选音频文件")
	}
	track := downloadFileTrack(*s, artDir)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := player.CheckLosslessFileContext(ctx, path, track.Duration); err != nil {
		if ctx.Err() != nil {
			err = errors.New("检查文件超时")
		}
		return model.Track{}, fmt.Errorf("没有关联：%w", err)
	}
	return track, nil
}

func (a *app) relinkTrackFile(song model.Track) {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  "选择本地音频文件",
			Filters: []mygo.FileFilter{{
				Name:       "音频文件",
				Extensions: []string{"flac", "wav"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		updated, err := relinkFile(path, a.libraryArt())
		if err != nil {
			a.post(func() { a.say("library", err.Error()) })
			return
		}
		a.post(func() {
			a.changeLibrary(libraryCommand{kind: "relink", tracks: []model.Track{song}, relinkTarget: updated})
		})
	}()
}
