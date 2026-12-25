package core

import (
	"context"
	"slices"
	"sync"
)

// callTable maps the ids of running calls to what stops them.
type callTable struct {
	mu      sync.Mutex
	running map[int64]context.CancelFunc
	// early holds ids canceled before their call got here. Ids are never
	// used twice, so one that came too late is only forgotten, never applied.
	early []int64
}

const maxEarlyCancels = 64

var calls = callTable{running: map[int64]context.CancelFunc{}}

// start registers a call and returns what ends its registration.
func (t *callTable) start(id int64, cancel context.CancelFunc) func() {
	if id == 0 {
		return func() {}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := slices.Index(t.early, id); i >= 0 {
		t.early = slices.Delete(t.early, i, i+1)
		cancel()
	}
	t.running[id] = cancel
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.running, id)
	}
}

// Cancel ends the call id, whether it is running or about to.
func Cancel(id int64) {
	calls.mu.Lock()
	defer calls.mu.Unlock()
	if cancel := calls.running[id]; cancel != nil {
		cancel()
		return
	}
	if len(calls.early) == maxEarlyCancels {
		calls.early = slices.Delete(calls.early, 0, 1)
	}
	calls.early = append(calls.early, id)
}
