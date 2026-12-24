package player

import (
	"context"
	"errors"
	"io"
	"net"
	"time"
)

// retryLoad keeps the listener's selection loading until a temporary outage
// clears. A new selection or Pause invalidates even an already posted timer.
func (p *Player) retryLoad(skipped, direction int, err error) bool {
	if !p.playing || p.Independent {
		return false
	}
	wait, ok := retryWait(err, p.retries)
	if !ok {
		return false
	}
	gen := p.gen
	p.loading, p.err = true, ""
	p.retryTimer = time.AfterFunc(wait, func() {
		p.post(func() {
			if gen != p.gen || !p.playing {
				return
			}
			p.retryTimer = nil
			p.loadAttempt(p.at, skipped, true, p.pending, direction, p.retries+1)
		})
	})
	p.sync()
	return true
}

// songRetries is how many times a song the service answers for without an
// address is asked for again before it is skipped.
const songRetries = 3

// skipLimit is how many songs in a row are skipped in independent mode, so a
// folder moved away or a dead service does not run through the whole queue.
const skipLimit = 5

// songError is a failure of one song alone, which the queue goes on past.
type songError struct{ text string }

func (e *songError) Error() string        { return e.text }
func (e *songError) Is(target error) bool { return target == ErrUnavailable }

// goesPast reports whether the song failing to open with err, after skipped
// others, is skipped for the next in direction.
func (p *Player) goesPast(err error, skipped, direction int) bool {
	if !unplayable(err) || skipped+1 >= len(p.order) {
		return false
	}
	if !p.Independent {
		return true
	}
	return p.playing && p.repeat != RepeatOne && skipped < skipLimit && !(direction > 0 && p.stopsAtQueueEnd())
}

// unplayable reports whether err means this song cannot be played, so the
// player goes on to the next, rather than an outage stopping it.
func unplayable(err error) bool {
	var format *UnsupportedError
	if errors.Is(err, ErrUnavailable) || errors.As(err, &format) {
		return true
	}
	var api *StreamError
	return errors.As(err, &api) && api.Song
}

func retryWait(err error, retries int) (time.Duration, bool) {
	var format *UnsupportedError
	if errors.Is(err, context.Canceled) || errors.Is(err, ErrUnavailable) || errors.As(err, &format) {
		return 0, false
	}
	var network net.Error
	temporary := errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF)
	var api *StreamError
	if errors.As(err, &api) {
		// A response code or a missing address alone cannot establish a
		// permanent failure: the next request can return a playable URL.
		temporary = true
		// But a song answered for again and again without an address is
		// one the account cannot play: give up and move on.
		if api.Song && retries >= songRetries {
			return 0, false
		}
	}
	var status *streamHTTPError
	if errors.As(err, &status) {
		temporary = status.code == 408 || status.code == 429 || status.code >= 500
		// A signed CDN URL can expire; reopening asks for a fresh one.
		if !temporary && status.code != 403 {
			return 0, false
		}
	}
	// Unknown decode failures get a few fresh copies, rather than keeping
	// a permanently broken audio file in a tight reconnect loop.
	if !temporary && retries >= 3 {
		return 0, false
	}
	return 500 * time.Millisecond * time.Duration(1<<min(retries, 4)), true
}
