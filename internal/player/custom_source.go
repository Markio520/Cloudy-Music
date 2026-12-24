package player

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// A failed request may include a signed URL. Keep its type for retryWait
// without showing the server's address or response text to the listener.
type customStreamError struct{ cause error }

func (e *customStreamError) Error() string { return "自定义音源连接中断" }
func (e *customStreamError) Unwrap() error { return e.cause }

func (d *download) logHost() string {
	if d.client != nil {
		return "custom"
	}
	return urlHost(d.url)
}

// CanFallback leaves local files, podcasts and private cloud uploads out of
// the metadata sent to a resolver. It never changes a song's privileges.
func (p *Player) CanFallback(t model.Track) bool {
	return p.CustomSources.Load() != nil && t.ID > 0 && t.ProgramID == 0 &&
		t.LocalPath == "" && (t.Privilege == nil || !t.Privilege.Cs)
}

// Leave eight seconds of a normal twenty-second load for the other sources
// even if the address service stalls. A preload has a longer deadline.
func (p *Player) playbackURL(ctx context.Context, t model.Track, level string) (*model.Stream, error) {
	if deadline, ok := ctx.Deadline(); ok && p.CanFallback(t) && time.Until(deadline) > 8*time.Second {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-8*time.Second))
		defer cancel()
	}
	return source.resolve(ctx, t.ID, level)
}

func (p *Player) openFallback(ctx context.Context, t model.Track, level string, original error) (*model.Stream, stream, error) {
	m := p.CustomSources.Load()
	if m == nil || !p.CanFallback(t) || errors.Is(original, context.Canceled) {
		return nil, nil, original
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	info, s, err := resolveAudio(ctx, m, sourceTrack(t, level))
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		// Keep the player's distinction between a temporary outage and a
		// song to skip, regardless of what the last custom source answered.
		return nil, nil, original
	}
	return info, s, nil
}

// CheckCustomSource probes the same resolver and first audio frame as playback,
// without attaching an audio output or saving anything in the song cache.
func CheckCustomSource(ctx context.Context, m *customsource.Manager, q customsource.Track) (string, error) {
	info, s, err := resolveAudio(ctx, m, q)
	if err != nil {
		return "", err
	}
	defer s.Close()
	return info.SourceQuality, nil
}

// ProbeSourceAudio checks the same stream and quality rules as playback,
// but reads only the beginning, in memory and without opening an audio device.
func ProbeSourceAudio(ctx context.Context, r customsource.Result) (int64, error) {
	client := r.Client
	if client == nil {
		client = customsource.AudioClient()
	}
	dl := startTransfer(r.URL, r.Size, nil, nil, nil, client, 1<<20)
	defer dl.Close()
	stop := context.AfterFunc(ctx, dl.cancel)
	defer stop()
	_, s, err := openCandidate(dl, r.DurationMS, r)
	if err != nil {
		return 0, err
	}
	defer s.Close()
	var samples [512]float32
	n, err := s.Read(samples[:])
	if n < s.Channels() || err != nil && err != io.EOF {
		return 0, errQuality
	}
	return s.Len() * 1000 / int64(s.SampleRate()), ctx.Err()
}

func resolveAudio(ctx context.Context, m *customsource.Manager, q customsource.Track) (*model.Stream, stream, error) {
	var info *model.Stream
	var s stream
	err := m.Try(ctx, q, func(attempt context.Context, result customsource.Result) error {
		// Never install a fallback under the original ID's cache key. The
		// download owns this spool and removes it after the last reader.
		part, _ := os.CreateTemp("", streamSpools)
		client := result.Client
		if client == nil {
			client = customsource.AudioClient()
		}
		dl := startDownloadWithClient(result.URL, result.Size, part, nil, nil, client)
		stop := context.AfterFunc(attempt, dl.cancel)
		var err error
		info, s, err = openCandidate(dl, cmp.Or(result.DurationMS, q.DurationMS), result)
		if err == nil {
			var samples [512]float32
			n, readErr := s.Read(samples[:])
			if n < s.Channels() || readErr != nil && readErr != io.EOF || s.SetPosition(0) != nil {
				err = errQuality
			}
		}
		if err == nil {
			info.SourceName = result.SourceName
		}
		// A successful stream outlives the lookup, until the player closes it.
		if !stop() || attempt.Err() != nil {
			if aerr := attempt.Err(); aerr != nil {
				err = aerr
			} else if err == nil {
				err = context.Canceled
			}
		}
		if err != nil {
			err = openFailure(dl, err)
			if s != nil {
				s.Close()
			} else {
				dl.Close()
			}
			info, s = nil, nil
		}
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	if info == nil || s == nil {
		return nil, nil, errQuality
	}
	return info, s, nil
}

// openFailure tells a connection that failed from audio that is not there or
// does not do, which the error of a decoder cut short cannot.
func openFailure(dl *download, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	cause := dl.errSnapshot()
	var status *streamHTTPError
	switch {
	case cause == nil:
		return errQuality
	case errors.As(cause, &status) && (status.code == http.StatusNotFound || status.code == http.StatusGone):
		return errQuality
	}
	return io.ErrUnexpectedEOF
}

var errQuality = errors.New("custom source: unsupported quality or duration mismatch")

func openLossless(dl *download, durationMS int64) (*model.Stream, stream, error) {
	return openSourceAudio(dl, durationMS, 0)
}

func openSourceAudio(dl *download, durationMS int64, minKbps int) (*model.Stream, stream, error) {
	return openCandidate(dl, durationMS, customsource.Result{MinKbps: minKbps})
}

func openCandidate(dl *download, durationMS int64, r customsource.Result) (*model.Stream, stream, error) {
	minKbps, minDurationMS := r.MinKbps, r.MinDurationMS
	off := id3Size(dl)
	if !dl.waitAt(off, 12) {
		return nil, nil, io.ErrUnexpectedEOF
	}
	head := dl.peek(off, 12)
	if len(head) < 12 {
		return nil, nil, io.ErrUnexpectedEOF
	}
	kind := "flac"
	if string(head[:4]) != "fLaC" {
		if minKbps > 0 && frameSize(head) > 0 {
			info, s, err := openSourceMP3WithMinDur(dl, off, durationMS, minKbps, minDurationMS)
			if err == nil && s.(*mp3Stream).minKbps == 0 {
				if r.RejectUnknown {
					s.Close()
					return nil, nil, errQuality
				}
				info.SourceQuality = "MP3 · 码率未知"
			}
			return info, s, err
		}
		other := otherFormat(head)
		if minKbps > 0 && (other == "AAC (M4A)" || other == "AAC") {
			return openSourceAAC(dl, durationMS, minDurationMS, other, r)
		}
		if other != "WAV" {
			return nil, nil, errQuality
		}
		kind = "wav"
	}
	s, err := openStream(dl, durationMS)
	if err != nil {
		return nil, nil, err
	}
	format, ok := s.(formatOf)
	if !ok {
		return nil, nil, errQuality
	}
	rate, bits := format.format()
	if rate < 44100 || bits < 16 || s.Len() <= 0 {
		return nil, nil, errQuality
	}
	actual := s.Len() * 1000 / int64(rate)
	if (minDurationMS > 0 && actual < minDurationMS) || !matchesDuration(actual, durationMS) {
		return nil, nil, errQuality
	}
	// Check the first frame as well as the container, leaving the playback
	// decoder at the beginning, even for a stream with no Content-Length.
	switch v := s.(type) {
	case *flacStream:
		if at, ok := v.frameAt(v.start); !ok || at != 0 {
			return nil, nil, errQuality
		}
	case *wavStream:
		if v.truncated || v.length%int64(v.align) != 0 {
			return nil, nil, errQuality
		}
		if !dl.waitAt(v.start, int64(v.align)) {
			return nil, nil, io.ErrUnexpectedEOF
		}
	default:
		return nil, nil, errQuality
	}
	level := "lossless"
	if bits >= 24 && rate > 48000 {
		level = "hires"
	}
	quality := fmt.Sprintf("%s %d bit / %d Hz", strings.ToUpper(kind), bits, rate)
	return &model.Stream{Size: dl.totalSize(), Type: kind, Level: level, SourceQuality: quality}, s, nil
}

func openSourceAAC(dl *download, durationMS, minDurationMS int64, label string, r customsource.Result) (*model.Stream, stream, error) {
	s, err := openStream(dl, durationMS)
	if err != nil {
		return nil, nil, err
	}
	rate := s.SampleRate()
	if rate < 44100 || s.Len() <= 0 {
		s.Close()
		return nil, nil, errQuality
	}
	actual := s.Len() * 1000 / int64(rate)
	if (minDurationMS > 0 && actual < minDurationMS) || !matchesDuration(actual, durationMS) {
		s.Close()
		return nil, nil, errQuality
	}
	encoded, ok := s.(interface{ aacBitrate() (int, bool) })
	if !ok {
		s.Close()
		return nil, nil, errQuality
	}
	kbps, aac := encoded.aacBitrate()
	if !aac || r.MinAACKbps > 1 && kbps < r.MinAACKbps || r.RejectUnknown && kbps == 0 {
		s.Close()
		return nil, nil, errQuality
	}
	if r.SourceName != "" {
		if kbps == 0 {
			label += " · 码率未知"
		} else {
			label += fmt.Sprintf(" %d kbps", kbps)
		}
	}
	return &model.Stream{Size: dl.totalSize(), Type: "m4a", Level: "standard", SourceQuality: label}, s, nil
}

func matchesDuration(actual, expected int64) bool {
	if expected <= 0 {
		return true
	}
	// Reject 30s / 60s VIP trial clips when the track is a full-length song.
	if expected > 90000 && actual <= 65000 {
		return false
	}
	tol := int64(2000)
	if expected >= 60000 {
		tol = 8000
	}
	return actual-expected <= tol && expected-actual <= tol
}

func sourceTrack(t model.Track, level string) customsource.Track {
	q := customsource.Track{
		ID: t.ID, Title: t.Name, Album: t.Album.Name, DurationMS: t.Duration, Quality: level, SourceID: t.SourceID,
		Key: t.SourceKey, Candidates: t.Candidates, PinnedSource: t.PinnedSource,
	}
	for _, a := range t.Artists {
		q.Artists = append(q.Artists, a.Name)
	}
	return q
}
