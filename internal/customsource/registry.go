package customsource

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

type Capability uint32

const (
	CapSearch Capability = 1 << iota
	CapResolve
	CapCheck
	CapCover
	CapDownload
	CapLyrics
	CapDetails
	CapAlbum
	CapArtist
)

type Descriptor struct {
	ID, Name, Type, Icon, Version, Description string
	Codecs, Regions, Languages                 []string
	NeedsAccount, NeedsKey                     bool
	Capabilities                               Capability
	TimeoutMS, IntervalMS                      int
}
type Described interface{ Descriptor() Descriptor }
type DetailsProvider interface {
	Details(context.Context, string) (Track, error)
}
type LyricsProvider interface {
	Lyrics(context.Context, Track) (string, error)
}
type CoverProvider interface {
	Cover(context.Context, string) (string, error)
}
type AlbumProvider interface {
	Album(context.Context, string) ([]Track, error)
}
type ArtistProvider interface {
	Artist(context.Context, string) ([]Track, error)
}

type factory func(SourceConfig) (Source, error)

var adapters = map[string]factory{
	"http":      func(c SourceConfig) (Source, error) { return newHTTPSource(c) },
	"mapped":    newMapped,
	"lx":        newLX,
	"webdav":    newPrivateSource,
	"jellyfin":  newPrivateSource,
	"navidrome": newPrivateSource,
	"openlist":  newPrivateSource,
}

func registeredSource(c SourceConfig) (Source, error) {
	if c.HasScriptData() && c.Type != "lx" {
		return nil, errors.New("scripts require explicit LX import")
	}
	if c.TimeoutMS < 0 || c.TimeoutMS > 60000 {
		return nil, errors.New("invalid source timeout")
	}
	f := adapters[c.Type]
	if f == nil {
		return nil, errors.New("unknown source type")
	}
	s, err := f(c)
	if err == nil && c.Pack != nil {
		s = &packSource{s, *c.Pack}
	}
	return s, err
}

func Describe(c SourceConfig) Descriptor {
	s, err := registeredSource(c)
	if err != nil {
		return Descriptor{}
	}
	d := Descriptor{Icon: c.Icon, Description: c.Description, Version: "1", Capabilities: CapSearch | CapResolve | CapCheck, Codecs: []string{"FLAC", "WAV", "MP3"}}
	if c.Type == "http" {
		d.Capabilities |= CapCover | CapLyrics | CapDownload
	}
	if c.Mapping != nil && c.Type == "mapped" {
		f := c.Mapping.Search.Fields
		if f["lyrics"] != "" {
			d.Capabilities |= CapLyrics
		}
		if f["coverUrl"] != "" {
			d.Capabilities |= CapCover
		}
		if f["downloadable"] != "" && c.Mapping.Resolve.Fields["downloadable"] != "" {
			d.Capabilities |= CapDownload
		}
		d.NeedsKey = c.Mapping.Bearer
	}
	if p, ok := s.(Described); ok {
		d = p.Descriptor()
	}
	d.ID, d.Name, d.Type = s.ID(), s.Name(), c.Type
	if c.TimeoutMS > 0 {
		d.TimeoutMS = c.TimeoutMS
	}
	return d
}

func (m *Manager) Name(id string) string {
	if m != nil {
		for _, s := range m.sources {
			if s.ID() == id {
				return s.Name()
			}
		}
	}
	return ""
}
func (m *Manager) deadline(s Source) time.Duration {
	if t := m.limits[s.ID()]; t > 0 {
		return t
	}
	return m.timeout
}

type health struct {
	failures    int
	epoch       uint64
	until, next time.Time
}

// healthBook holds what is known of each source. Managers built from the same
// sources with different options share one, see WithOptions.
type healthBook struct {
	mu      sync.Mutex
	sources map[string]health
}

func (m *Manager) book() *healthBook {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.health == nil {
		m.health = &healthBook{sources: map[string]health{}}
	}
	return m.health
}

// WithOptions returns a manager of the same sources with cfg's quality and
// time limits instead of m's. Both see the same cooldowns.
func (m *Manager) WithOptions(cfg Config) (*Manager, error) {
	out, err := newManager(cfg, m.logf)
	if err != nil {
		return nil, err
	}
	out.sources, out.limits, out.health = m.sources, m.limits, m.book()
	return out, nil
}

// Drop leaves the named sources out of m. Only for a manager of its own, as
// WithOptions returns it.
func (m *Manager) Drop(ids []string) {
	m.sources = slices.DeleteFunc(slices.Clone(m.sources), func(s Source) bool { return slices.Contains(ids, s.ID()) })
}

// SourceStatus is one source as the listener's list shows it.
type SourceStatus struct {
	ID, Name string
	// Until is when a source that keeps failing is asked again; zero when it
	// is available.
	Until time.Time
}

// Status lists the sources in order.
func (m *Manager) Status() []SourceStatus {
	if m == nil {
		return nil
	}
	book := m.book()
	book.mu.Lock()
	defer book.mu.Unlock()
	out := make([]SourceStatus, 0, len(m.sources))
	for _, s := range m.sources {
		st := SourceStatus{ID: s.ID(), Name: s.Name()}
		if until := book.sources[s.ID()].until; time.Now().Before(until) {
			st.Until = until
		}
		out = append(out, st)
	}
	return out
}

// Forgive forgets every failure, for when the fault was this device's own
// connection and that is back.
func (m *Manager) Forgive() {
	book := m.book()
	book.mu.Lock()
	for id, h := range book.sources {
		h.failures, h.until = 0, time.Time{}
		book.sources[id] = h
	}
	book.mu.Unlock()
	m.mu.Lock()
	clear(m.failed)
	clear(m.missing)
	m.mu.Unlock()
}

const (
	defaultBackoffBase     = 15 * time.Second
	maxBackoff             = 10 * time.Minute
	healthFailureThreshold = 3
)

func (m *Manager) failureDelay(failures int, err error) time.Duration {
	if failures < 1 {
		failures = 1
	}
	base := m.backoffBase
	if base <= 0 {
		base = defaultBackoffBase
	}
	delay := base
	for i := 1; i < failures && delay < maxBackoff; i++ {
		delay *= 2
	}
	delay = min(delay, maxBackoff)
	var se *statusError
	if errors.As(err, &se) && se.RetryAfter > delay {
		delay = se.RetryAfter
	}
	return delay
}

func (m *Manager) record(id string, err error) {
	// A local cooldown skip is not an upstream failure: recording it would
	// extend the very cooldown that caused it.
	if err != nil && (errors.Is(err, context.Canceled) || errors.Is(err, ErrCooling)) {
		return
	}
	book := m.book()
	book.mu.Lock()
	defer book.mu.Unlock()
	h := book.sources[id]
	if err == nil {
		h.failures = 0
		h.until = time.Time{}
	} else {
		h.failures++
		h.epoch++
		var se *statusError
		immediate := errors.Is(err, context.DeadlineExceeded) || errors.As(err, &se) && (se.Code == 429 || se.Code >= 500)
		attempt := h.failures - healthFailureThreshold + 1
		if immediate {
			attempt = h.failures
		}
		if attempt >= 1 {
			next := time.Now().Add(m.failureDelay(attempt, err))
			if next.After(h.until) {
				h.until = next
			}
		}
	}
	book.sources[id] = h
}

// beginHealth snapshots the source's failure generation before a request.
// A late success may only clear the health record if no newer failure was
// recorded while the request was in flight.
func (m *Manager) beginHealth(id string) uint64 {
	book := m.book()
	book.mu.Lock()
	defer book.mu.Unlock()
	return book.sources[id].epoch
}

func (m *Manager) recordSuccess(id string, epoch uint64) {
	book := m.book()
	book.mu.Lock()
	defer book.mu.Unlock()
	h := book.sources[id]
	if h.epoch != epoch {
		return
	}
	h.failures = 0
	h.until = time.Time{}
	book.sources[id] = h
}

// sourceFailure separates service-wide failures (rate limit, server error,
// timeout, transport) from per-track invalid audio or resolver responses.
// A bad recording must never cool down every other song on the same source.
func sourceFailure(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, ErrCooling) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var se *statusError
	if errors.As(err, &se) {
		return se.Code == 429 || se.Code >= 500
	}
	switch err.Error() {
	case "audio validation failed",
		"download save failed",
		"preview unavailable",
		"duration mismatch",
		"missing or invalid same-origin audio URL",
		"expected FLAC or WAV",
		"invalid size or duration",
		"source did not authorize download",
		"track is unavailable for download",
		"invalid mapped audio or preview",
		"library file not found":
		return false
	}
	return true
}

func (m *Manager) available(id string) bool {
	book := m.book()
	book.mu.Lock()
	defer book.mu.Unlock()
	return !time.Now().Before(book.sources[id].until)
}

// ErrCooling means nothing was asked because the source keeps failing and is
// left alone for a while, or was cooled while a request waited for its search
// slot. It is a local skip, never an upstream failure.
var ErrCooling = errors.New("sources temporarily unavailable")

func (m *Manager) waitSearch(ctx context.Context, s Source) error {
	interval := 150 * time.Millisecond
	if d, ok := s.(Described); ok && d.Descriptor().IntervalMS > 0 {
		interval = time.Duration(d.Descriptor().IntervalMS) * time.Millisecond
	}
	book := m.book()
	for {
		book.mu.Lock()
		h := book.sources[s.ID()]
		wait := time.Until(h.next)
		if wait <= 0 {
			// The slot is granted now: re-check the cooldown in the same lock so
			// a 429 recorded while this request waited is never bypassed.
			if time.Now().Before(h.until) {
				book.mu.Unlock()
				return ErrCooling
			}
			h.next = time.Now().Add(interval)
			book.sources[s.ID()] = h
		}
		book.mu.Unlock()
		if wait <= 0 {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}
func (m *Manager) score(c Candidate) int {
	switch strings.ToLower(c.Codec) {
	case "flac", "wav", "hires":
		if m.preferLossy {
			return 1
		}
		return 1000
	case "mp3", "aac", "opus":
		return min(999, max(2, c.Bitrate))
	}
	return 0
}
