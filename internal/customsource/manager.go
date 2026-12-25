package customsource

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Manager is an immutable source snapshot. mu protects recent results and
// cooldowns of songs; health has a lock of its own, for it can be shared.
type Manager struct {
	searchGen       uint64
	recent          []Track
	limits          map[string]time.Duration
	minKbps         int
	minAACKbps      int
	rejectUnknown   bool
	preferLossy     bool
	health          *healthBook
	sources         []Source
	preferHiRes     bool
	disableFailover bool
	timeout, total  time.Duration
	logf            func(string, ...any)
	backoffBase     time.Duration

	mu     sync.Mutex
	failed map[int64]time.Time
	// missing are those of failed that no source has: see ErrNoAudio.
	missing map[int64]bool
}

func parentCanceled(ctx context.Context) bool {
	return ctx != nil && errors.Is(ctx.Err(), context.Canceled)
}

// Check probes each service independently, without disclosing a track.
func (m *Manager) Check(ctx context.Context, report func(string, error)) error {
	var first error
	for _, source := range m.sources {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !supports(source, CapCheck) {
			err := errors.New("source does not support checks")
			if report != nil {
				report(source.Name(), err)
			}
			if first == nil {
				first = err
			}
			continue
		}
		attempt, cancel := context.WithTimeout(ctx, m.deadline(source))
		epoch := m.beginHealth(source.ID())
		err := m.guarded(func() error { return source.Check(attempt) })
		if attempt.Err() != nil {
			err = attempt.Err()
		}
		cancel()
		if err == nil {
			m.recordSuccess(source.ID(), epoch)
		} else if !parentCanceled(ctx) {
			m.record(source.ID(), err)
		}
		if report != nil {
			report(source.Name(), err)
		}
		if first == nil {
			first = err
		}
	}
	return first
}

// Try tries each service until open accepts the audio. The attempt's
// deadline covers resolving and opening, then the stream lives on its own.
func (m *Manager) Try(ctx context.Context, track Track, open func(context.Context, Result) error) error {
	return m.try(ctx, track, false, open)
}

// TryDownload requires an opt-in both in the catalogue and from the
// individual service returning the file. A failed save must not block playback.
func (m *Manager) TryDownload(ctx context.Context, track Track, open func(context.Context, Result) error) error {
	if !track.Downloadable {
		return errDownloadDenied
	}
	return m.try(ctx, track, true, open)
}

func (m *Manager) try(ctx context.Context, track Track, download bool, open func(context.Context, Result) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !download && track.PinnedSource == "" && m.cooling(track.cooldownID()) {
		err := errors.New("recently failed to resolve this track")
		if m.lastMissing(track.cooldownID()) {
			return &noAudioError{err}
		}
		return err
	}
	// A source that could not be asked, or did not answer for itself, leaves
	// open whether the song can be played.
	var unsure atomic.Bool
	resolvers := 0
	// Resolve only known recording candidates. Legacy saved tracks keep their
	// original numeric ID, and manual CLI lookups can still name a mirror ID.
	type attemptSpec struct {
		i int
		c Candidate
	}
	var choices []attemptSpec
	coolingSkipped, refused := false, false
	for i, source := range m.sources {
		id := source.ID()
		if !supports(source, CapResolve) {
			continue
		}
		if download && !supports(source, CapDownload) {
			refused = refused || id == track.SourceID
			continue
		}
		resolvers++
		if track.PinnedSource != "" && track.PinnedSource != id {
			continue
		}
		if track.PinnedSource == "" && m.disableFailover && (track.SourceID != "" && id != track.SourceID || track.SourceID == "" && i != 0) {
			continue
		}
		if !m.available(id) {
			coolingSkipped = true
			unsure.Store(true)
			continue
		}
		if len(track.Candidates) == 0 {
			if track.SourceID != "" && track.SourceID != id {
				continue
			}
			choices = append(choices, attemptSpec{i, track.asCandidate(id)})
		} else {
			for _, c := range track.Candidates {
				if c.SourceID == id && download && !c.Downloadable {
					refused = true
				} else if c.SourceID == id {
					choices = append(choices, attemptSpec{i, c})
					break
				}
			}
		}
	}
	settle := func(err error) error {
		if download || resolvers == 0 || unsure.Load() {
			return err
		}
		return &noAudioError{err}
	}
	if len(choices) == 0 && (download || m.disableFailover || track.PinnedSource != "" || track.Title == "" || len(track.Artists) == 0) {
		if coolingSkipped {
			return ErrCooling
		}
		if download && refused {
			return errDownloadDenied
		}
		return settle(errNoSource)
	}
	slices.SortStableFunc(choices, func(a, b attemptSpec) int { return m.score(b.c) - m.score(a.c) })
	origTitle, origArtists := track.Title, track.Artists
	allowSearchFallback := !download && !m.disableFailover && track.PinnedSource == "" && origTitle != "" && len(origArtists) > 0
	all, stop := context.WithTimeout(ctx, m.total)
	defer stop()
	tried := make(map[string]bool, len(choices))
	blocked := make(map[string]bool, len(choices))
	var last error
	const maxAttempts = 8
	direct := min(len(choices), maxAttempts)
	for _, choice := range choices[:direct] {
		i, c := choice.i, choice.c
		source := m.sources[i]
		id := source.ID()
		// A repeated entry for the same source in one call keeps its retry
		// semantics; an externally recorded cooldown is still honoured.
		repeated := tried[id]
		tried[id] = true
		if all.Err() != nil {
			break
		}
		if blocked[id] {
			continue
		}
		if !repeated && !m.available(id) {
			// Another request may have cooled this source after the candidate
			// list was built; do not touch the upstream while it is cooling.
			coolingSkipped = true
			unsure.Store(true)
			continue
		}
		q := m.candidateQuery(track, c, download)
		attempt, cancel := context.WithTimeout(all, m.deadline(source))
		epoch := m.beginHealth(source.ID())
		r, err := m.resolve(attempt, source, q)
		m.applyQuality(&r, source.Name())
		r.SourceID = id
		openFailed := false
		if err == nil && r.Preview {
			err = errors.New("preview unavailable")
		}
		if err == nil && download && !r.Downloadable {
			err = errSourceDenied
		}
		if err == nil && attempt.Err() == nil {
			// Errors from the stream may include its signed URL.
			if openErr := open(attempt, r); openErr != nil {
				if transportFailure(openErr) {
					unsure.Store(true)
				}
				if download {
					// A failed save is local to this download: it must not
					// cool the source for other songs.
					err = errors.New("download save failed")
				} else {
					err = errors.New("audio validation failed")
				}
				openFailed = true
			} else {
				cancel()
				m.recordSuccess(source.ID(), epoch)
				if m.logf != nil {
					m.logf("[customsource] source=%d opened", i+1)
				}
				return nil
			}
		}
		if attempt.Err() != nil {
			err = attempt.Err()
		}
		cancel()
		// Downloads honour the same upstream cooldown as playback for resolve
		// rejections, timeouts and transport errors. A local save failure is
		// never a source failure.
		if !parentCanceled(ctx) && sourceFailure(err) && (!openFailed || !download && errors.Is(err, context.DeadlineExceeded)) {
			m.record(source.ID(), err)
		}
		if !songFailure(err) {
			unsure.Store(true)
		}
		var se *statusError
		if errors.As(err, &se) && (se.Code == 429 || se.Code >= 500) {
			blocked[source.ID()] = true
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if m.logf != nil {
			m.logf("[customsource] source=%d failed", i+1)
		}
		last = err
	}
	if allowSearchFallback && direct < maxAttempts && all.Err() == nil && ctx.Err() == nil {
		fbErr := m.trySearchFallback(all, track, tried, maxAttempts-direct, open, &unsure)
		if fbErr == nil {
			return nil
		}
		if len(choices) == 0 && coolingSkipped && errors.Is(fbErr, errNoFallbackSources) {
			return ErrCooling
		}
		if last == nil {
			last = fbErr
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !download && track.PinnedSource == "" {
		m.noteFailure(track.cooldownID(), all.Err() == nil && resolvers > 0 && !unsure.Load())
	}
	if all.Err() != nil {
		return all.Err()
	}
	if last == nil {
		if coolingSkipped {
			return ErrCooling
		}
		last = errNoSource
	}
	return settle(last)
}

var (
	errDownloadDenied = errors.New("track is unavailable for download")
	errSourceDenied   = errors.New("source did not authorize download")
	errNoSource       = errors.New("no matching source enabled")
)

// DownloadProblem sorts why TryDownload could not get a song.
type DownloadProblem int

const (
	// DownloadMissing: the source answered and does not have the song.
	DownloadMissing DownloadProblem = iota
	// DownloadDenied: the catalogue or the source does not allow saving it.
	DownloadDenied
	// DownloadUnavailable: the source could not be asked; try again later.
	DownloadUnavailable
)

// DownloadProblemOf classifies an error of TryDownload.
func DownloadProblemOf(err error) DownloadProblem {
	switch {
	case errors.Is(err, errDownloadDenied), errors.Is(err, errSourceDenied):
		return DownloadDenied
	case errors.Is(err, ErrCooling), !songFailure(err) && !errors.Is(err, errNoSource):
		return DownloadUnavailable
	}
	return DownloadMissing
}

// ErrNoAudio matches a failure to play a song that every source answered for:
// none has it in a form that plays. An outage, a source cooling down, or no
// source at all is not one.
var ErrNoAudio = errors.New("no source has this song")

type noAudioError struct{ cause error }

func (e *noAudioError) Error() string        { return e.cause.Error() }
func (e *noAudioError) Unwrap() error        { return e.cause }
func (e *noAudioError) Is(target error) bool { return target == ErrNoAudio }

// songFailure reports whether err is a source's answer about the song itself.
func songFailure(err error) bool {
	var se *statusError
	if errors.As(err, &se) {
		switch se.Code {
		case 401, 403, 407, 408, 429:
			return false
		}
		return se.Code >= 400 && se.Code < 500
	}
	switch err.Error() {
	case "audio validation failed", "preview unavailable", "duration mismatch",
		"missing or invalid same-origin audio URL", "expected FLAC or WAV",
		"invalid size or duration", "invalid mapped audio or preview",
		"library file not found":
		return true
	}
	return false
}

func transportFailure(err error) bool {
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

func (m *Manager) applyQuality(r *Result, name string) {
	r.SourceName, r.MinKbps, r.MinAACKbps, r.RejectUnknown = name, m.minKbps, m.minAACKbps, m.rejectUnknown
}

// Search probes and playback must request the same quality and provider ID.
func (t Track) asCandidate(id string) Candidate {
	return Candidate{SourceID: id, Key: t.Key, Codec: t.Codec, Bitrate: t.Bitrate, DurationMS: t.DurationMS, Downloadable: t.Downloadable, Attribution: t.Attribution}
}

func (m *Manager) candidateQuery(q Track, c Candidate, download bool) Track {
	q.DurationMS = candidateDuration(&q, c)
	q.SourceID, q.Candidates, q.PinnedSource = "", nil, ""
	q.Original = false
	q.CoverURL, q.Lyrics, q.Downloadable = "", "", false
	q.Key, q.Codec, q.Bitrate, q.Attribution = c.Key, c.Codec, c.Bitrate, c.Attribution
	if c.Key != "" {
		q.ID, _ = strconv.ParseInt(c.Key, 10, 64)
	}
	if q.Quality == "" && m.preferHiRes {
		q.Quality = "hires"
	}
	// A download asks for just what the listener chose for the file.
	small := download && q.Quality == "high"
	if q.Quality != "hires" {
		q.Quality = "lossless"
	}
	if small || !download && m.minKbps > 0 && (m.preferLossy || strings.EqualFold(c.Codec, "mp3") || strings.EqualFold(c.Codec, "aac") || strings.EqualFold(c.Codec, "m4a")) {
		q.Quality = "high"
	}
	return q
}

func (t Track) cooldownID() int64 {
	if t.SourceID != "" && t.Key != "" {
		return GlobalID(t.SourceID, t.Key)
	}
	return t.ID
}

// A player's retry of the original API error shouldn't immediately repeat
// every failed custom request. A cancelled selection must be free to retry.
func (m *Manager) cooling(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return time.Now().Before(m.failed[id])
}

// lastMissing reports whether the failure being cooled was ErrNoAudio.
func (m *Manager) lastMissing(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.missing[id]
}

func (m *Manager) noteFailure(id int64, missing bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failed == nil {
		m.failed = make(map[int64]time.Time)
		m.missing = make(map[int64]bool)
	}
	if len(m.failed) >= 128 {
		var oldest int64
		for k, until := range m.failed {
			if m.failed[oldest].IsZero() || until.Before(m.failed[oldest]) {
				oldest = k
			}
		}
		delete(m.failed, oldest)
		delete(m.missing, oldest)
	}
	m.failed[id] = time.Now().Add(10 * time.Second)
	delete(m.missing, id)
	if missing {
		m.missing[id] = true
	}
}

// trySearchFallback searches other enabled sources by title + primary artist
// when all direct candidates for a track failed (e.g. stale queue entry or VIP trial).
var errNoFallbackSources = errors.New("no fallback sources")

func (m *Manager) trySearchFallback(ctx context.Context, base Track, tried map[string]bool, budget int, open func(context.Context, Result) error, unsure *atomic.Bool) error {
	var others []Source
	for _, s := range m.sources {
		if tried[s.ID()] || !supports(s, CapSearch|CapResolve) {
			continue
		}
		if !m.available(s.ID()) {
			unsure.Store(true)
			continue
		}
		others = append(others, s)
		if len(others) == budget {
			break
		}
	}
	if len(others) == 0 {
		return errNoFallbackSources
	}
	query := base.Title + " " + base.Artists[0]
	type found struct {
		src   Source
		track Track
	}
	ch := make(chan found, len(others))
	limit := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, s := range others {
		wg.Add(1)
		go func(src Source) {
			defer wg.Done()
			select {
			case limit <- struct{}{}:
				defer func() { <-limit }()
			case <-ctx.Done():
				return
			}
			if !m.available(src.ID()) {
				unsure.Store(true)
				// The source may have been cooled while this worker waited
				// for a slot; never issue an upstream request during cooldown.
				return
			}
			sctx, cancel := context.WithTimeout(ctx, min(m.deadline(src), 6*time.Second))
			defer cancel()
			epoch := m.beginHealth(src.ID())
			if err := m.waitSearch(sctx, src); err != nil {
				unsure.Store(true)
				if !parentCanceled(ctx) {
					m.record(src.ID(), err)
				}
				return
			}
			if !m.available(src.ID()) {
				// Cooled while this worker waited for its throttle slot.
				unsure.Store(true)
				return
			}
			tracks, err := m.search(sctx, src, query)
			if err != nil {
				unsure.Store(true)
				if !parentCanceled(ctx) {
					m.record(src.ID(), err)
				}
				return
			}
			m.recordSuccess(src.ID(), epoch)
			for _, tr := range tracks {
				tr.SourceID = src.ID()
				// Whether a duration can be judged is matching's call: it
				// compares only when both sides said, as the acceptance rules
				// do. Rejecting a source that did not report one here would
				// drop a candidate the same recording rules accept.
				if tr.Preview || tr.Key == "" || !matching(base, tr) || sctx.Err() != nil {
					continue
				}
				ch <- found{src: src, track: tr}
				return
			}
		}(s)
	}
	go func() {
		wg.Wait()
		close(ch)
	}()

	var last error = errors.New("no fallback match")
	for f := range ch {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !m.available(f.src.ID()) {
			last = ErrCooling
			unsure.Store(true)
			continue
		}
		q := m.candidateQuery(base, f.track.asCandidate(f.src.ID()), false)
		attempt, cancel := context.WithTimeout(ctx, m.deadline(f.src))
		epoch := m.beginHealth(f.src.ID())
		r, err := m.resolve(attempt, f.src, q)
		m.applyQuality(&r, f.src.Name())
		r.SourceID = f.src.ID()
		if err == nil && r.Preview {
			err = errors.New("preview unavailable")
		}
		if err == nil && attempt.Err() == nil {
			openErr := open(attempt, r)
			if openErr == nil {
				cancel()
				m.recordSuccess(f.src.ID(), epoch)
				return nil
			}
			if transportFailure(openErr) {
				unsure.Store(true)
			}
			err = errors.New("audio validation failed")
		}
		if attempt.Err() != nil {
			err = attempt.Err()
		}
		cancel()
		if !parentCanceled(ctx) {
			m.record(f.src.ID(), err)
		}
		if !songFailure(err) {
			unsure.Store(true)
		}
		last = err
	}
	return last
}
