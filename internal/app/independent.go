package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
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

// Images use the configured origin unchanged, including any URL signature.
// Check the dimensions before giving bytes to the image cache and GPU.
func (a *app) fetchIndependentCover(raw string, limit int64) ([]byte, error) {
	if ref, ok := model.DecodeCoverRef(raw); ok {
		m := a.pl.CustomSources.Load()
		if m == nil {
			return nil, errors.New("未启用此封面来源")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		fresh, err := m.CoverFor(ctx, ref.SourceID, ref.SourceKey, ref.Title, ref.Artist)
		if err != nil {
			return nil, errors.New("封面不可用")
		}
		raw = fresh
	}
	if !a.pl.CustomSources.Load().AllowsURL(raw) {
		return nil, errors.New("未启用此封面来源")
	}
	if limit <= 0 || limit > 8<<20 {
		limit = 8 << 20
	}
	client := customsource.AudioClient()
	client.Timeout = 8 * time.Second
	resp, err := client.Get(raw)
	if err != nil {
		return nil, errors.New("封面加载失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return nil, errors.New("封面不可用")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("封面读取失败")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 24<<20 {
		return nil, errors.New("封面格式或尺寸不受支持")
	}
	return b, nil
}

type independentCatalog struct {
	filter                                     string
	initialized                                bool
	tracks, matches                            []model.Track
	listing, searching                         catalogRequest
	last                                       *model.Track
	results                                    []model.Track
	cachedRemote, cachedFiles, cachedDownloads *model.Track
	cachedQuery                                string
	sizes                                      [3]int
}

type catalogRequest struct {
	gen      int
	cancel   context.CancelFunc
	query    string
	failed   bool
	rejected map[[2]string]bool
}

func (r *catalogRequest) clear() {
	r.gen++
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel = nil
	r.failed = false
	r.rejected = nil
	r.query = ""
}

// Invalidate old requests and preloads before starting the first request
// for the new source set. Restoring a saved queue must wait for config.
func (a *app) sourcesChanged() {
	if a.win == nil {
		return
	}
	cat := &a.catalog
	cat.filter = ""
	cat.listing.clear()
	cat.searching.clear()
	cat.tracks, cat.matches, cat.results = nil, nil, nil
	if !cat.initialized {
		cat.initialized = true
		a.restoreSession()
	} else {
		a.pl.SourcesChanged()
	}
	a.queryCatalog("")
	if a.route.page == pageSearch {
		a.queryCatalog(a.route.query)
	}
}

func (a *app) noteIndependentPlay() {
	if t := a.pl.Current(); t != nil && a.pl.Err() != "" && !a.pl.Ready() && t.LocalPath == "" && a.catalog.searching.query != "" {
		req := &a.catalog.searching
		if req.reject(*t) {
			a.catalog.matches = req.remaining(a.catalog.matches)
		}
	}
	if !a.pl.Ready() || !a.pl.Playing() {
		return
	}
	t := a.pl.Current()
	if t != nil && a.catalog.last != t {
		a.catalog.last = t
		a.recordLocalPlay(*t)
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
	case pageHome, pageDaily, pagePlaylist, pageLocal, pageRecent, pageDownloads, pageSearch:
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

func (a *app) queryCatalog(query string) {
	c := &a.catalog
	req, results := &c.listing, &c.tracks
	if query != "" {
		req, results = &c.searching, &c.matches
		c.matches = nil
	}
	req.clear()
	req.query = query
	m := a.pl.CustomSources.Load()
	if m == nil || a.win == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	req.cancel = cancel
	gen := req.gen
	go func() {
		defer cancel()
		progress := func(part []customsource.Track) {
			songs := catalogSongs(part)
			a.post(func() {
				if req.gen == gen && req.cancel != nil {
					*results = req.remaining(songs)
				}
			})
		}
		var found []customsource.Track
		var err error
		if query == "" {
			found, err = m.SearchProgress(ctx, query, progress)
		} else {
			found, err = m.SearchPlayable(ctx, query, player.ProbeSourceAudio, progress)
		}
		tracks := catalogSongs(found)
		a.post(func() {
			if req.gen != gen {
				return
			}
			req.cancel = nil
			req.failed = err != nil
			if err == nil {
				*results = req.remaining(tracks)
			}
		})
	}()
}

func losslessPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac", ".wav":
		return true
	}
	return false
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
	if query != "" {
		remote = c.matches
	}
	files, downloads := a.lib.tracks, a.downloadTracks()
	sizes := [3]int{len(remote), len(files), len(downloads)}
	if c.results != nil && c.cachedRemote == firstTrack(remote) && c.cachedFiles == firstTrack(files) && c.cachedDownloads == firstTrack(downloads) && c.cachedQuery == query && c.sizes == sizes {
		return c.results
	}
	c.cachedRemote, c.cachedFiles, c.cachedDownloads = firstTrack(remote), firstTrack(files), firstTrack(downloads)
	c.cachedQuery, c.sizes = query, sizes
	result := make([]model.Track, 0, len(remote)+len(files)+len(downloads))
	result = append(result, remote...)
	needle := strings.ToLower(strings.TrimSpace(query))
	seen := make(map[string]bool)
	for _, items := range [][]model.Track{files, downloads} {
		for _, t := range items {
			if !losslessPath(t.LocalPath) || seen[t.LocalPath] {
				continue
			}
			if needle != "" && !strings.Contains(strings.ToLower(t.Name+" "+t.ArtistNames()+" "+t.Album.Name), needle) {
				continue
			}
			seen[t.LocalPath] = true
			result = append(result, t)
		}
	}
	c.results = result
	return result
}

func (a *app) listMenu(id int64) [][]menuAction {
	actions := a.localListActions(id)
	if len(actions) < 2 {
		return nil
	}
	return [][]menuAction{actions[:1], actions[1:]}
}

func (a *app) independentSongActions(song model.Track) [][]menuAction {
	play := a.nextActions(song)
	label, heart := "喜欢", iconHeart
	if a.isLiked(&song) {
		label, heart = "取消喜欢", iconHeartFill
	}
	play = append(play, menuAction{label: label, icon: heart, do: func() { a.toggleLike(&song) }})
	play = append(play, a.independentQualityAction())
	lists := a.localPlaylistActions(song)
	extra := []menuAction{{label: "复制歌名和歌手", icon: iconCopy, do: func() { copyText(song.Name + " - " + song.ArtistNames()) }}}
	if song.LocalPath != "" {
		extra = append(extra, menuAction{label: "在文件夹中显示", icon: iconFolder, do: func() { mygo.Shell.ShowItemInFolder(song.LocalPath) }})
	} else if song.Downloadable {
		extra = append(extra, menuAction{label: "下载到本机", icon: iconDownload, do: func() { a.downloadIndependent(song) }})
	}
	groups := [][]menuAction{play, lists[:1], extra}
	if len(song.Candidates) > 1 {
		var sources []menuAction
		for _, candidate := range song.Candidates {
			if name := a.pl.CustomSources.Load().Name(candidate.SourceID); name != "" {
				sources = append(sources, menuAction{icon: iconHeadset, label: "用 " + name + " 播放", do: func() { t := song; t.PinnedSource = candidate.SourceID; a.pl.PlayNow(t) }})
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
