package download

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
)

// JobKey identifies a job item as a zero-size type so that a JobQueue works
// as its zero value.
type JobKey[T any] interface {
	Key(T) string
}

// FailedJob records a job item that failed along with its failure reason.
type FailedJob[T any] struct {
	Item   T
	Reason string
}

// Removal outcomes returned by JobQueue.Remove.
const (
	NotQueued = iota
	WasRunning
	WasWaiting
	WasFailed
)

// JobQueue holds single-worker ordered jobs (downloads, uploads, etc.),
// deduplicated by key, with cancellation, progress reporting, failure tracking,
// retry, and persistence helpers.
//
// Like UI/event-loop state, JobQueue methods are intended to be called from
// one owning goroutine; Run launches work in a background goroutine and marshals
// progress/completion back via progressPost and post.
type JobQueue[T any, K JobKey[T]] struct {
	Waiting  []T
	Running  *T
	Done     int64
	Size     int64
	Failed   []FailedJob[T]
	Restored bool

	cancel context.CancelFunc
	gen    int
}

// Key returns the deduplication key of it.
func (q *JobQueue[T, K]) Key(it T) string {
	var k K
	return k.Key(it)
}

// Current returns the currently running job, if any.
func (q *JobQueue[T, K]) Current() (T, bool) {
	if q.Running == nil {
		var zero T
		return zero, false
	}
	return *q.Running, true
}

// Count returns the number of running and waiting jobs (excluding failed jobs).
func (q *JobQueue[T, K]) Count() int {
	n := len(q.Waiting)
	if q.Running != nil {
		n++
	}
	return n
}

// Pending reports whether key is currently running or waiting.
func (q *JobQueue[T, K]) Pending(key string) bool {
	if q.Running != nil && q.Key(*q.Running) == key {
		return true
	}
	for _, it := range q.Waiting {
		if q.Key(it) == key {
			return true
		}
	}
	return false
}

// Add enqueues it unless its key is already pending. Re-adding a previously
// failed key clears its failure record so it is not listed twice.
func (q *JobQueue[T, K]) Add(it T) bool {
	key := q.Key(it)
	if q.Pending(key) {
		return false
	}
	q.DropFailed(key)
	q.Waiting = append(q.Waiting, it)
	return true
}

// Next pops the first waiting job when no job is running.
func (q *JobQueue[T, K]) Next() (T, bool) {
	if q.Running != nil || len(q.Waiting) == 0 {
		var zero T
		return zero, false
	}
	var zero T
	it := q.Waiting[0]
	q.Waiting[0] = zero
	q.Waiting = q.Waiting[1:]
	if len(q.Waiting) == 0 {
		q.Waiting = nil
	}
	return it, true
}

// Run starts it as the active job in a background goroutine with a cancellable
// context. Stale progress or completion callbacks after Stop are dropped.
func (q *JobQueue[T, K]) Run(it T, post, progressPost func(func()), work func(ctx context.Context, progress func(done, size int64)) func()) {
	if q.cancel != nil {
		q.cancel()
	}
	q.Running = &it
	q.Done, q.Size = 0, 0
	q.gen++
	gen := q.gen
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	go func() {
		end := work(ctx, func(done, size int64) {
			progressPost(func() {
				if gen == q.gen && q.Running != nil {
					q.Done, q.Size = done, size
				}
			})
		})
		post(func() {
			if gen == q.gen {
				end()
			}
		})
	}()
}

// Finish clears and returns the currently running job, canceling its context.
func (q *JobQueue[T, K]) Finish() T {
	var it T
	if q.Running != nil {
		it = *q.Running
	}
	if q.cancel != nil {
		q.cancel()
	}
	q.Running, q.cancel = nil, nil
	return it
}

// Stop cancels the running job, if any, and invalidates its pending callbacks.
func (q *JobQueue[T, K]) Stop() bool {
	if q.Running == nil {
		return false
	}
	if q.cancel != nil {
		q.cancel()
	}
	q.gen++
	q.Running, q.cancel = nil, nil
	return true
}

// Fail records it as failed with reason, replacing any earlier failure for the same key.
func (q *JobQueue[T, K]) Fail(it T, reason string) {
	key := q.Key(it)
	for i, f := range q.Failed {
		if q.Key(f.Item) == key {
			q.Failed[i] = FailedJob[T]{Item: it, Reason: reason}
			return
		}
	}
	q.Failed = append(q.Failed, FailedJob[T]{Item: it, Reason: reason})
}

// DropFailed removes failed records matching keys, or all failed records when keys is empty.
func (q *JobQueue[T, K]) DropFailed(keys ...string) {
	want := keySet(keys)
	kept := q.Failed[:0]
	for _, f := range q.Failed {
		if len(keys) > 0 && !want[q.Key(f.Item)] {
			kept = append(kept, f)
		}
	}
	clear(q.Failed[len(kept):])
	q.Failed = kept
}

// Retry re-queues failed jobs matching keys (or all failed jobs when keys is
// empty) and returns how many were added to Waiting.
func (q *JobQueue[T, K]) Retry(keys ...string) int {
	want := keySet(keys)
	pending := make(map[string]bool, len(q.Waiting)+1)
	if q.Running != nil {
		pending[q.Key(*q.Running)] = true
	}
	for _, it := range q.Waiting {
		pending[q.Key(it)] = true
	}
	kept := q.Failed[:0]
	n := 0
	for _, f := range q.Failed {
		k := q.Key(f.Item)
		if len(keys) > 0 && !want[k] {
			kept = append(kept, f)
			continue
		}
		if !pending[k] {
			pending[k] = true
			q.Waiting = append(q.Waiting, f.Item)
			n++
		}
	}
	clear(q.Failed[len(kept):])
	q.Failed = kept
	return n
}

// Unqueue removes key from Waiting.
func (q *JobQueue[T, K]) Unqueue(key string) (T, bool) {
	for i, it := range q.Waiting {
		if q.Key(it) == key {
			copy(q.Waiting[i:], q.Waiting[i+1:])
			clear(q.Waiting[len(q.Waiting)-1:])
			q.Waiting = q.Waiting[:len(q.Waiting)-1]
			return it, true
		}
	}
	var zero T
	return zero, false
}

// Remove removes key from Waiting or Failed, or reports WasRunning without
// stopping the active job so the caller can stop it explicitly.
func (q *JobQueue[T, K]) Remove(key string) (T, int) {
	if q.Running != nil && q.Key(*q.Running) == key {
		return *q.Running, WasRunning
	}
	if it, ok := q.Unqueue(key); ok {
		return it, WasWaiting
	}
	for _, f := range q.Failed {
		if q.Key(f.Item) == key {
			q.DropFailed(key)
			return f.Item, WasFailed
		}
	}
	var zero T
	return zero, NotQueued
}

// Clear drops all waiting and failed jobs and reports whether a job is running.
func (q *JobQueue[T, K]) Clear() bool {
	q.Waiting, q.Failed = nil, nil
	return q.Running != nil
}

// Drop removes all keys in chosen from Waiting and Failed, returning how many
// were removed and whether the running job was also in chosen.
func (q *JobQueue[T, K]) Drop(chosen map[string]bool) (n int, running bool) {
	waiting := q.Waiting[:0]
	for _, it := range q.Waiting {
		if chosen[q.Key(it)] {
			n++
		} else {
			waiting = append(waiting, it)
		}
	}
	clear(q.Waiting[len(waiting):])
	q.Waiting = waiting
	failed := q.Failed[:0]
	for _, f := range q.Failed {
		if chosen[q.Key(f.Item)] {
			n++
		} else {
			failed = append(failed, f)
		}
	}
	clear(q.Failed[len(failed):])
	q.Failed = failed
	return n, q.Running != nil && chosen[q.Key(*q.Running)]
}

// Kept returns the ordered queue snapshot for persistence: the running job
// first (so it will be retried on next launch), followed by waiting jobs.
func (q *JobQueue[T, K]) Kept() []T {
	var out []T
	if q.Running != nil {
		out = append(out, *q.Running)
	}
	return append(out, q.Waiting...)
}

// Restore loads persisted pending items and failed jobs in O(N), skipping duplicates.
func (q *JobQueue[T, K]) Restore(items []T, failed []FailedJob[T]) {
	pending := make(map[string]bool, len(q.Waiting)+len(items)+1)
	if q.Running != nil {
		pending[q.Key(*q.Running)] = true
	}
	for _, it := range q.Waiting {
		pending[q.Key(it)] = true
	}
	addedKeys := make(map[string]bool, len(items))
	for _, it := range items {
		k := q.Key(it)
		if pending[k] {
			continue
		}
		pending[k] = true
		addedKeys[k] = true
		q.Waiting = append(q.Waiting, it)
	}
	q.Failed = nil
	if len(failed) > 0 {
		idx := make(map[string]int, len(failed))
		out := make([]FailedJob[T], 0, len(failed))
		for _, f := range failed {
			k := q.Key(f.Item)
			if addedKeys[k] {
				continue
			}
			if pos, ok := idx[k]; ok {
				out[pos] = f
			} else {
				idx[k] = len(out)
				out = append(out, f)
			}
		}
		q.Failed = out
	}
}

// Reset stops any running job and clears all waiting, failed, and restored state.
func (q *JobQueue[T, K]) Reset() {
	q.Stop()
	q.Waiting, q.Failed = nil, nil
	q.Restored = false
}

func keySet(keys []string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// QueueFile is the JSON serialization format for persisted queues.
type QueueFile[T, F any] struct {
	Queue  []T `json:"queue"`
	Failed []F `json:"failed,omitempty"`
}

// SaveQueueFile atomically writes a queue snapshot to path, or removes path
// when both queue and failed are empty.
func SaveQueueFile[T, F any](path string, queue []T, failed []F) error {
	if path == "" {
		return nil
	}
	if len(queue) == 0 && len(failed) == 0 {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	b, err := json.Marshal(QueueFile[T, F]{Queue: queue, Failed: failed})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return atomicfile.WriteFile(path, b, 0o600)
}

// ReadQueueFile reads and decodes a persisted queue file at path.
func ReadQueueFile[T, F any](path string) (QueueFile[T, F], bool) {
	var q QueueFile[T, F]
	if path == "" {
		return q, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return q, false
	}
	return q, json.Unmarshal(b, &q) == nil
}
