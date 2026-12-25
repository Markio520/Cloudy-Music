package customsource

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
)

// errSourcePanic marks a source whose adapter crashed on what it was sent.
// It counts against that source like any other failure of its own.
var errSourcePanic = errors.New("source failed on its own reply")

// guarded runs f and turns a panic into an error, so that one source's reply
// can never take the player down. A goroutine must do all its work on a
// source's data inside guarded and report the error through its usual
// channel: recovering anywhere else would leave its reader waiting.
func (m *Manager) guarded(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if m.logf != nil {
				m.logf("[customsource] recovered: %v\n%s", r, debug.Stack())
			}
			err = fmt.Errorf("%w", errSourcePanic)
		}
	}()
	return f()
}

func (m *Manager) search(ctx context.Context, s Source, query string) (tracks []Track, err error) {
	err = m.guarded(func() (err error) {
		tracks, err = s.Search(ctx, query)
		return err
	})
	if err != nil {
		tracks = nil
	}
	return tracks, err
}

func (m *Manager) resolve(ctx context.Context, s Source, q Track) (r Result, err error) {
	err = m.guarded(func() (err error) {
		r, err = s.Resolve(ctx, q)
		return err
	})
	return r, err
}
