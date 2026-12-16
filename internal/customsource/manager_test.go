package customsource

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type resolver func(context.Context, Track) (Result, error)

func (r resolver) ID() string                                           { return "test" }
func (r resolver) Name() string                                         { return "test" }
func (r resolver) Search(context.Context, string) ([]Track, error)      { return nil, nil }
func (r resolver) Check(context.Context) error                          { return nil }
func (r resolver) Resolve(ctx context.Context, t Track) (Result, error) { return r(ctx, t) }

// The per-source deadline covers opening the stream too, and the total
// deadline can expire in a later source before its own timeout.
func TestTryLimitsResolveAndOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		slow := resolver(func(ctx context.Context, tr Track) (Result, error) {
			calls++
			if calls == 1 {
				return Result{}, nil
			}
			<-ctx.Done()
			return Result{}, ctx.Err()
		})
		m := Manager{sources: []Source{slow, slow, slow}, timeout: 5 * time.Second, total: 8 * time.Second}
		start := time.Now()
		err := m.Try(t.Context(), Track{ID: 1}, func(ctx context.Context, _ Result) error {
			<-ctx.Done()
			return ctx.Err()
		})
		if !errors.Is(err, context.DeadlineExceeded) || calls != 2 || time.Since(start) != 8*time.Second {
			t.Fatalf("err %v after %v in %d calls", err, time.Since(start), calls)
		}
	})
}

// Failed audio must fall through to the next source without leaking URL
// signatures, while cancelling a selection must stop all further requests.
func TestTryOpensInOrderAndStopsOnCancel(t *testing.T) {
	var logs strings.Builder
	calls := 0
	s := resolver(func(ctx context.Context, tr Track) (Result, error) {
		calls++
		return Result{URL: fmt.Sprintf("private%d", calls)}, nil
	})
	m := Manager{sources: []Source{s, s, s}, timeout: time.Second, total: time.Minute, logf: func(msg string, args ...any) { fmt.Fprintf(&logs, msg, args...) }}
	tr := Track{ID: 1}
	ctx, cancel := context.WithCancel(t.Context())
	err := m.Try(ctx, tr, func(ctx context.Context, r Result) error {
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("canceled: err=%v calls=%d", err, calls)
	}
	err = m.Try(t.Context(), tr, func(ctx context.Context, r Result) error {
		if r.URL == "private3" {
			return nil
		}
		return errors.New(r.URL)
	})
	if err != nil || calls != 3 || strings.Contains(logs.String(), "private") {
		t.Fatalf("err=%v calls=%d logs=%s", err, calls, logs.String())
	}
}

// During retries only the failed song is cooled down, and the record expires.
func TestCooldownBySong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		s := resolver(func(ctx context.Context, tr Track) (Result, error) {
			calls++
			return Result{}, errors.New("unavailable")
		})
		m := Manager{sources: []Source{s}, timeout: time.Second, total: time.Minute}
		try := func(id int64, want int) {
			t.Helper()
			if m.Try(t.Context(), Track{ID: id}, nil) == nil || calls != want {
				t.Fatalf("song %d: %d calls, want %d", id, calls, want)
			}
		}
		try(1, 1)
		try(1, 1)
		try(2, 2)
		time.Sleep(11 * time.Second)
		try(1, 3)
	})
}
