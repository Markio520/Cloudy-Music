package core

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// Only signed, declarative sources run here. The Windows LX script engine is
// not part of this library, and packages cannot carry scripts.

// packSpec is an installed package as the device keeps it: the signed bytes,
// verified again here, and the children that are on, in the listener's order.
// Nothing the device could edit decides what a source may do.
type packSpec struct {
	Raw      string   `json:"raw"`
	Children []string `json:"children"`
}

type sourceChildDTO struct {
	ID string `json:"id"`
	// SourceID is the sourceId of the songs this child finds.
	SourceID    string   `json:"sourceId"`
	Name        string   `json:"name"`
	Origin      string   `json:"origin"`
	Permissions []string `json:"permissions"`
	Codecs      []string `json:"codecs"`
}

type sourcePreviewDTO struct {
	ID           string           `json:"id"`
	Version      string           `json:"version"`
	Format       int              `json:"format"`
	Origin       string           `json:"origin"`
	Permissions  []string         `json:"permissions"`
	Fingerprint  string           `json:"fingerprint"`
	Subscription string           `json:"subscription,omitempty"`
	Raw          string           `json:"raw"`
	Sources      []sourceChildDTO `json:"sources"`
}

func buildPreviewDTO(p sourcepack.Preview) sourcePreviewDTO {
	out := sourcePreviewDTO{
		ID: p.ID, Version: p.Version, Format: p.Format, Origin: p.Origin, Permissions: p.Permissions,
		Fingerprint: p.Fingerprint, Subscription: p.Subscription, Raw: string(p.Raw()),
	}
	for _, c := range p.Sources {
		out.Sources = append(out.Sources, sourceChildDTO{
			ID: c.ID, SourceID: customsource.Describe(c.Source).ID, Name: c.Source.Name,
			Origin: c.Origin, Permissions: c.Permissions, Codecs: c.Codecs,
		})
	}
	// A package of several sources has no origin or permissions of its own.
	if len(p.Sources) > 0 && out.Origin == "" {
		out.Origin, out.Permissions = p.Sources[0].Origin, p.Sources[0].Permissions
	}
	return out
}

func handleSourcePreviewURL(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("订阅地址参数解析失败")
	}
	p, err := sourcepack.Fetch(ctx, strings.TrimSpace(req.URL))
	if err != nil {
		return nil, err
	}
	return buildPreviewDTO(p), nil
}

func handleSourcePreviewBytes(raw []byte) (any, error) {
	var req struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("音源包内容解析失败")
	}
	p, err := sourcepack.Parse([]byte(req.Content))
	if err != nil {
		return nil, err
	}
	return buildPreviewDTO(p), nil
}

// sourceSet is one selection of packages, verified, with a manager for each
// quality. They share what is known of the sources' health.
type sourceSet struct {
	key            [sha256.Size]byte
	lossless, high *customsource.Manager
	cfg, highCfg   customsource.Config
}

func (s *sourceSet) manager(quality string) *customsource.Manager {
	if quality == "high" {
		return s.high
	}
	return s.lossless
}

// playback is the manager for one playback address: without the sources that
// gave an address which did not play, and without failover where the listener
// switched it off.
func (s *sourceSet) playback(quality string, noFailover bool, exclude []string) (*customsource.Manager, error) {
	if !noFailover && len(exclude) == 0 {
		return s.manager(quality), nil
	}
	cfg := s.cfg
	if quality == "high" {
		cfg = s.highCfg
	}
	cfg.DisableFailover = noFailover
	m, err := s.manager(quality).WithOptions(cfg)
	if err != nil {
		return nil, err
	}
	m.Drop(exclude)
	return m, nil
}

// sourceSetCache keeps the last few selections, so that cooldowns outlive one
// call. Installing, updating or switching a package makes a new selection,
// which starts with a clean record.
type sourceSetCache struct {
	mu   sync.Mutex
	sets []*sourceSet // the latest used last
}

const maxSourceSets = 4

var sourceSets sourceSetCache

func (c *sourceSetCache) open(packs []packSpec) (*sourceSet, error) {
	wire, err := json.Marshal(packs)
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256(wire)
	c.mu.Lock()
	defer c.mu.Unlock()
	if i := slices.IndexFunc(c.sets, func(s *sourceSet) bool { return s.key == key }); i >= 0 {
		set := c.sets[i]
		c.sets = append(slices.Delete(c.sets, i, i+1), set)
		return set, nil
	}
	set, err := newSourceSet(packs)
	if err != nil {
		return nil, err
	}
	set.key = key
	if len(c.sets) == maxSourceSets {
		c.sets = slices.Delete(c.sets, 0, 1)
	}
	c.sets = append(c.sets, set)
	return set, nil
}

func (c *sourceSetCache) forgive() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.sets {
		s.lossless.Forgive()
		s.high.Forgive()
	}
}

func newSourceSet(packs []packSpec) (*sourceSet, error) {
	cfg := customsource.DefaultConfig()
	cfg.TimeoutMS = 8000
	cfg.TotalTimeoutMS = 14000
	var refused error
	for _, pack := range packs {
		p, err := sourcepack.Parse([]byte(pack.Raw))
		if err != nil {
			// One package this version cannot use leaves the others working.
			refused = err
			continue
		}
		for _, id := range pack.Children {
			if i := slices.IndexFunc(p.Sources, func(c sourcepack.Child) bool { return c.ID == id }); i >= 0 {
				source := p.Sources[i].Source
				source.Enabled = true
				cfg.Sources = append(cfg.Sources, source)
			}
		}
	}
	if len(cfg.Sources) == 0 {
		if refused != nil {
			return nil, refused
		}
		return nil, &codedError{"no_sources", "请先在设置中导入并启用音源"}
	}
	lossless, err := customsource.New(cfg, nil)
	if err != nil {
		return nil, err
	}
	// The same as the desktop's high quality mode.
	losslessCfg := cfg
	cfg.PreferHiRes, cfg.PreferLossy = false, true
	cfg.MinKbps, cfg.MinAACKbps = 320, 256
	high, err := lossless.WithOptions(cfg)
	if err != nil {
		return nil, err
	}
	return &sourceSet{lossless: lossless, high: high, cfg: losslessCfg, highCfg: cfg}, nil
}

// sourceTrack is a song as the device keeps it: Track and the other sources
// that have the same recording.
type sourceTrack struct {
	customsource.Track
	Candidates []customsource.Candidate `json:"candidates,omitempty"`
}

func (t sourceTrack) track() customsource.Track {
	t.Track.Candidates = t.Candidates
	return t.Track
}

type trackRequest struct {
	Track sourceTrack `json:"track"`
	Packs []packSpec  `json:"packs"`
}

func openTrackRequest(raw []byte) (customsource.Track, *sourceSet, error) {
	var req trackRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return customsource.Track{}, nil, errors.New("歌曲或音源参数解析失败")
	}
	set, err := sourceSets.open(req.Packs)
	return req.Track.track(), set, err
}

// sourceError says in the listener's words what a source could not do.
func sourceError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, customsource.ErrCooling):
		return &codedError{"source_unavailable", "音源暂时不可用，请稍后再试"}
	case errors.Is(err, customsource.ErrNoAudio):
		return &codedError{"not_found", "音源里没有能播放的这首歌"}
	}
	return &codedError{"source_failed", "音源没有正常响应，请稍后再试"}
}

func handleSourceSearch(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Query string     `json:"query"`
		Packs []packSpec `json:"packs"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("搜索参数解析失败")
	}
	set, err := sourceSets.open(req.Packs)
	if err != nil {
		return nil, err
	}
	found, err := set.lossless.Search(ctx, strings.TrimSpace(req.Query))
	if err != nil {
		return nil, sourceError(err)
	}
	tracks := make([]sourceTrack, len(found))
	for i, t := range found {
		tracks[i] = sourceTrack{t, t.Candidates}
	}
	return map[string]any{"tracks": tracks}, nil
}

// accept takes the first address a source gives and keeps it in out.
func accept(out *customsource.Result) func(context.Context, customsource.Result) error {
	return func(_ context.Context, r customsource.Result) error {
		if strings.TrimSpace(r.URL) == "" {
			return errors.New("missing address")
		}
		*out = r
		return nil
	}
}

func streamReply(r customsource.Result) map[string]any {
	return map[string]any{
		"url":          r.URL,
		"format":       r.Format,
		"size":         r.Size,
		"durationMs":   r.DurationMS,
		"sourceName":   r.SourceName,
		"sourceId":     r.SourceID,
		"downloadable": r.Downloadable,
	}
}

func handleSourceResolve(ctx context.Context, raw []byte) (any, error) {
	track, set, err := openTrackRequest(raw)
	if err != nil {
		return nil, err
	}
	var opts struct {
		NoFailover bool     `json:"noFailover"`
		Exclude    []string `json:"exclude"`
	}
	if err := json.Unmarshal(raw, &opts); err != nil {
		return nil, errors.New("歌曲或音源参数解析失败")
	}
	manager, err := set.playback(track.Quality, opts.NoFailover, opts.Exclude)
	if err != nil {
		return nil, err
	}
	var r customsource.Result
	if err := manager.Try(ctx, track, accept(&r)); err != nil {
		return nil, sourceError(err)
	}
	return streamReply(r), nil
}

// handleSourceResolveDownload never looks for the song elsewhere: what is
// saved is the recording the listener picked, where its source allows it.
func handleSourceResolveDownload(ctx context.Context, raw []byte) (any, error) {
	track, set, err := openTrackRequest(raw)
	if err != nil {
		return nil, err
	}
	var r customsource.Result
	if err := set.manager(track.Quality).TryDownload(ctx, track, accept(&r)); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		switch customsource.DownloadProblemOf(err) {
		case customsource.DownloadDenied:
			return nil, &codedError{"download_denied", "音源不允许下载这首歌"}
		case customsource.DownloadUnavailable:
			return nil, &codedError{"source_unavailable", "音源暂时不可用，请稍后再试"}
		}
		return nil, &codedError{"not_found", "音源里没有可下载的文件"}
	}
	return streamReply(r), nil
}

func handleSourceLyrics(ctx context.Context, raw []byte) (any, error) {
	track, set, err := openTrackRequest(raw)
	if err != nil {
		return nil, err
	}
	lrc := set.lossless.Lyrics(ctx, track)
	if lrc == "" {
		// Sources may send them with the search result instead; a search
		// keeps those only where the package allows lyrics.
		lrc = track.Lyrics
	}
	return map[string]string{"lrc": lrc}, nil
}

func handleSourceStatus(raw []byte) (any, error) {
	var req struct {
		Packs []packSpec `json:"packs"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("音源参数解析失败")
	}
	set, err := sourceSets.open(req.Packs)
	if err != nil {
		return nil, err
	}
	type statusDTO struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		// RetryAt is when a failing source is asked again, in Unix
		// milliseconds; 0 when it is available.
		RetryAt int64 `json:"retryAt"`
	}
	out := []statusDTO{}
	for _, s := range set.lossless.Status() {
		dto := statusDTO{ID: s.ID, Name: s.Name}
		if !s.Until.IsZero() {
			dto.RetryAt = s.Until.UnixMilli()
		}
		out = append(out, dto)
	}
	return map[string]any{"sources": out}, nil
}
