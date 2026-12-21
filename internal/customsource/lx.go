package customsource

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/lxhost"
	"github.com/Markio520/Cloudy-Music/internal/lxwire"
)

type lxSource struct {
	name, id string
	base     lxwire.Job
	mu       sync.Mutex
	selected *lxSelection
}
type lxSelection struct {
	name     string
	Actions  []string
	Qualitys []string
}

var errLXData = errors.New("脚本未返回兼容的音乐数据")

// Pure validation only. Disabled entries and permission previews never start
// a worker. The origin is a separate user decision, not a script command.
func newLX(c SourceConfig) (Source, error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return nil, errors.New("脚本需要 Windows x64")
	}
	if c.Pack != nil || c.Mapping != nil || c.SearchEndpoint != "" || c.HealthEndpoint != "" || len(c.Script) > lxwire.MaxScript || strings.TrimSpace(c.Script) == "" || !utf8.ValidString(c.Script) || strings.ContainsRune(c.Script, 0) || !lxText(c.Name, 192) || lxhost.ValidateOrigin(c.Endpoint) != nil {
		return nil, lxhost.ErrPolicy
	}
	hash := sha256.Sum256([]byte("cloudy-lx-v1\x00" + c.Endpoint + "\x00" + c.Script))
	return &lxSource{name: c.Name, id: fmt.Sprintf("%x", hash[:16]), base: lxwire.Job{Origin: c.Endpoint, Script: c.Script}}, nil
}
func lxText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && len(s) <= max && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) < 0
}
func (s *lxSource) Name() string { return s.name }
func (s *lxSource) ID() string   { return s.id }
func (s *lxSource) Descriptor() Descriptor {
	return Descriptor{ID: s.id, Name: s.name, Type: "lx", Version: "1", Codecs: []string{"FLAC", "WAV", "MP3"}, Capabilities: CapSearch | CapResolve | CapCheck | CapCover | CapLyrics}
}
func (s *lxSource) sameOrigin(raw string) *url.URL {
	if !lxhost.Allowed(s.base.Origin, raw) {
		return nil
	}
	u, _ := url.Parse(raw)
	return u
}

// Pin all actions to a single declared directory. Never resolve an opaque
// song id in a different directory merely because that one supports a codec.
func (s *lxSource) inspect(ctx context.Context) (*lxSelection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selected != nil {
		return s.selected, nil
	}
	job := s.base
	job.Action = "init"
	raw, err := lxhost.Run(ctx, job)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if token, e := dec.Token(); e != nil || token != json.Delim('{') {
		return nil, errLXData
	}
	for dec.More() {
		key, e := dec.Token()
		name, _ := key.(string)
		var item lxSelection
		if e != nil || dec.Decode(&item) != nil {
			return nil, errLXData
		}
		if lxText(name, 128) && slices.Contains(item.Actions, "search") && slices.Contains(item.Actions, "musicUrl") {
			item.name = name
			s.selected = &item
			return &item, nil
		}
	}
	return nil, errors.New("此脚本没有同时支持搜索和播放的目录")
}
func (s *lxSource) Check(ctx context.Context) error {
	_, err := s.inspect(ctx)
	return err
}
func (s *lxSource) invoke(ctx context.Context, action, key, query, quality string) (json.RawMessage, error) {
	sel, err := s.inspect(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(sel.Actions, action) {
		return nil, errLXData
	}
	job := s.base
	job.Action, job.Source, job.ID, job.Keyword = action, sel.name, key, query
	if action == "musicUrl" {
		preferences := []string{"flac", "flac24bit", "wav"}
		if quality == "hires" {
			preferences = []string{"flac24bit", "flac", "wav"}
		}
		if quality == "high" {
			preferences = []string{"320k", "192k", "128k", "flac", "wav"}
		}
		for _, q := range preferences {
			if slices.Contains(sel.Qualitys, q) {
				job.Quality = q
				break
			}
		}
		if len(sel.Qualitys) > 0 && job.Quality == "" {
			return nil, errors.New("脚本不支持所选音质")
		}
	}
	return lxhost.Run(ctx, job)
}
func (s *lxSource) Search(ctx context.Context, query string) ([]Track, error) {
	raw, err := s.invoke(ctx, "search", "", query, "")
	if err != nil {
		return nil, err
	}
	// Decode a narrow subset instead of letting script-supplied fields set
	// source identity, permission flags, a download address or provider locks.
	var rows [searchLimit]struct {
		ID                                                               json.RawMessage
		Key, Title, Name, Artist, Singer, Album, Codec, CoverURL, Lyrics string
		Artists                                                          []string
		DurationMS                                                       int64
		Bitrate                                                          int
		Preview                                                          bool
	}
	if json.Unmarshal(raw, &rows) != nil {
		return nil, errLXData
	}
	var out []Track
	for _, r := range rows {
		if r.Preview || r.DurationMS < 0 || r.DurationMS > 86400000 || len(r.Artists) > 32 {
			continue
		}
		key := r.Key
		if key == "" {
			var n json.Number
			if json.Unmarshal(r.ID, &key) != nil && json.Unmarshal(r.ID, &n) == nil {
				key = n.String()
			}
		}
		if !lxText(key, 512) || strings.ContainsAny(key, "/:?#\\") {
			continue
		}
		title := strings.TrimSpace(r.Title)
		if title == "" {
			title = strings.TrimSpace(r.Name)
		}
		if !lxText(title, 1024) {
			continue
		}
		if len(r.Artists) == 0 {
			artist := r.Artist
			if artist == "" {
				artist = r.Singer
			}
			if artist != "" {
				r.Artists = []string{artist}
			}
		}
		if slices.ContainsFunc(r.Artists, func(a string) bool { return !lxText(a, 512) }) {
			continue
		}
		if !lxText(r.Album, 1024) {
			r.Album = ""
		}
		if s.sameOrigin(r.CoverURL) == nil {
			r.CoverURL = ""
		}
		if len(r.Lyrics) > 128<<10 {
			r.Lyrics = ""
		}
		if len(r.Codec) > 12 {
			r.Codec = ""
		}
		out = append(out, Track{ID: GlobalID(s.id, key), Key: key, SourceID: s.id, Title: title, Artists: r.Artists, Album: r.Album, DurationMS: r.DurationMS, Codec: r.Codec, Bitrate: r.Bitrate, CoverURL: r.CoverURL, Lyrics: r.Lyrics})
	}
	return out, nil
}
func (s *lxSource) Resolve(ctx context.Context, q Track) (Result, error) {
	raw, err := s.invoke(ctx, "musicUrl", q.Key, "", q.Quality)
	if err != nil {
		return Result{}, err
	}
	var r Result
	if json.Unmarshal(raw, &r.URL) != nil && json.Unmarshal(raw, &r) != nil {
		return Result{}, errLXData
	}
	if r.Preview || s.sameOrigin(r.URL) == nil || r.Size < 0 || r.DurationMS < 0 || r.DurationMS > 86400000 {
		return Result{}, errLXData
	}
	if d := r.DurationMS - q.DurationMS; r.DurationMS > 0 && q.DurationMS > 0 && (d < -2000 || d > 2000) {
		return Result{}, errors.New("duration mismatch")
	}
	r.Format = strings.ToLower(r.Format)
	if r.Format != "" && r.Format != "flac" && r.Format != "wav" && !(q.Quality == "high" && slices.Contains([]string{"mp3", "aac", "m4a"}, r.Format)) {
		return Result{}, errLXData
	}
	r.Downloadable = false
	r.Client = lxhost.Client(s.base.Origin)
	return r, nil
}
func (s *lxSource) Lyrics(ctx context.Context, q Track) (string, error) {
	raw, err := s.invoke(ctx, "lyric", q.Key, "", "")
	if err != nil {
		return "", err
	}
	var value struct{ Lyric string }
	if json.Unmarshal(raw, &value.Lyric) != nil && json.Unmarshal(raw, &value) != nil || len(value.Lyric) > 128<<10 {
		return "", errLXData
	}
	return value.Lyric, nil
}
func (s *lxSource) Cover(ctx context.Context, key string) (string, error) {
	raw, err := s.invoke(ctx, "pic", key, "", "")
	if err != nil {
		return "", err
	}
	var addr string
	if json.Unmarshal(raw, &addr) != nil || s.sameOrigin(addr) == nil {
		return "", errLXData
	}
	return addr, nil
}

// CoverClient keeps DNS checks on refresh and on media fetches after search.
func (m *Manager) CoverClient(raw string) *http.Client {
	if m != nil {
		for _, source := range m.sources {
			if s, ok := source.(*lxSource); ok && s.sameOrigin(raw) != nil {
				return lxhost.Client(s.base.Origin)
			}
		}
	}
	return AudioClient()
}
