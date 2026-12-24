package customsource

import (
	"context"
	"errors"
	"strings"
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
	if err != nil && (errors.Is(err, context.Canceled) || errors.Is(err, errSourceCooling)) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.health == nil {
		m.health = map[string]health{}
	}
	h := m.health[id]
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
	m.health[id] = h
}

// beginHealth snapshots the source's failure generation before a request.
// A late success may only clear the health record if no newer failure was
// recorded while the request was in flight.
func (m *Manager) beginHealth(id string) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.health[id].epoch
}

func (m *Manager) recordSuccess(id string, epoch uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := m.health[id]
	if h.epoch != epoch {
		return
	}
	if m.health == nil {
		m.health = map[string]health{}
	}
	h.failures = 0
	h.until = time.Time{}
	m.health[id] = h
}

// sourceFailure separates service-wide failures (rate limit, server error,
// timeout, transport) from per-track invalid audio or resolver responses.
// A bad recording must never cool down every other song on the same source.
func sourceFailure(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, errSourceCooling) {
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
	m.mu.Lock()
	defer m.mu.Unlock()
	return !time.Now().Before(m.health[id].until)
}

// errSourceCooling means the source was cooled while a request waited for its
// search slot. It is a local skip, never an upstream failure.
var errSourceCooling = errors.New("sources temporarily unavailable")

func (m *Manager) waitSearch(ctx context.Context, s Source) error {
	interval := 150 * time.Millisecond
	if d, ok := s.(Described); ok && d.Descriptor().IntervalMS > 0 {
		interval = time.Duration(d.Descriptor().IntervalMS) * time.Millisecond
	}
	for {
		m.mu.Lock()
		if m.health == nil {
			m.health = map[string]health{}
		}
		h := m.health[s.ID()]
		wait := time.Until(h.next)
		if wait <= 0 {
			// The slot is granted now: re-check the cooldown in the same lock so
			// a 429 recorded while this request waited is never bypassed.
			if time.Now().Before(h.until) {
				m.mu.Unlock()
				return errSourceCooling
			}
			h.next = time.Now().Add(interval)
			m.health[s.ID()] = h
		}
		m.mu.Unlock()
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
