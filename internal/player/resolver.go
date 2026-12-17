package player

import (
	"context"
	"fmt"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Numeric IDs alone do not identify a configured library. The zero-value
// resolver stays offline. Independent playback goes through CustomSources.
type sourceResolver struct {
	stream func(context.Context, int64, string) (*model.Stream, error)
	lyrics func(int64) (LyricTexts, error)
}

var source sourceResolver

func (r *sourceResolver) resolve(ctx context.Context, id int64, level string) (*model.Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.stream == nil {
		return nil, ErrUnavailable
	}
	return r.stream(ctx, id, level)
}

// LyricTexts keeps synchronized lyrics and their optional companion tracks.
type LyricTexts struct {
	LRC, Translation, YRC, Roman string
}

// UnavailableLyrics refuses an unscoped ID while allowing file fallback.
func UnavailableLyrics(int64) (LyricTexts, error) { return LyricTexts{}, ErrUnavailable }

var ErrUnavailable = model.ErrUnavailable
var ErrNoCopyright = fmt.Errorf("%w: no copyright", ErrUnavailable)

// StreamError describes an address lookup failure. A song-specific failure
// has a finite retry budget, unlike a service-wide outage.
type StreamError struct {
	Code  int
	Cause error
	Song  bool
}

func (e *StreamError) Error() string {
	if e.Code == 0 || e.Code == 200 {
		return "暂未获取到播放地址"
	}
	return fmt.Sprintf("获取播放地址失败（%d）", e.Code)
}

func (e *StreamError) Unwrap() error { return e.Cause }

// UnsupportedFormatError describes a type reported before decoding starts.
type UnsupportedFormatError struct{ Type string }

func (e *UnsupportedFormatError) Error() string { return "unsupported format " + e.Type }
