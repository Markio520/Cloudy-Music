package app

import (
	"context"

	"github.com/Markio520/Cloudy-Music/internal/download"
)

// jobQueue holds jobs of one kind, the songs downloading or going up to the
// cloud drive. It runs one at a time, in the order they were asked for,
// keeps those that failed with why, to try again, and is kept across
// launches. Like all of the app's state it is used on the main thread only:
// the job itself runs in a goroutine and hands its progress and its end
// back through post.
//
// K tells two jobs for the same song apart from the others: a song is
// queued once, and the window's rows are chosen by it.
type jobQueue[T any, K jobKey[T]] struct {
	waiting  []T
	running  *T
	done     int64 // how much of the running job is done, of size
	size     int64
	failed   []failedJob[T]
	restored bool // the queue left at the last quit was picked up

	core download.JobQueue[T, appJobKey[T, K]]
}

// jobKey names a job's song, as a zero-size type so that a jobQueue works
// as it is declared.
type jobKey[T any] interface {
	key(T) string
}

type appJobKey[T any, K jobKey[T]] struct{}

func (appJobKey[T, K]) Key(it T) string {
	var k K
	return k.key(it)
}

// failedJob is a job that failed, and why.
type failedJob[T any] struct {
	item   T
	reason string
}

func (q *jobQueue[T, K]) pushCore() {
	q.core.Waiting = q.waiting
	q.core.Running = q.running
	q.core.Done = q.done
	q.core.Size = q.size
	q.core.Restored = q.restored
	if len(q.failed) == 0 {
		q.core.Failed = nil
	} else {
		f := make([]download.FailedJob[T], len(q.failed))
		for i, it := range q.failed {
			f[i] = download.FailedJob[T]{Item: it.item, Reason: it.reason}
		}
		q.core.Failed = f
	}
}

func (q *jobQueue[T, K]) pullCore() {
	q.waiting = q.core.Waiting
	q.running = q.core.Running
	q.done = q.core.Done
	q.size = q.core.Size
	q.restored = q.core.Restored
	if len(q.core.Failed) == 0 {
		q.failed = nil
	} else {
		f := make([]failedJob[T], len(q.core.Failed))
		for i, it := range q.core.Failed {
			f[i] = failedJob[T]{item: it.Item, reason: it.Reason}
		}
		q.failed = f
	}
}

func (q *jobQueue[T, K]) key(it T) string {
	return q.core.Key(it)
}

// current is the job running, if one is.
func (q *jobQueue[T, K]) current() (T, bool) {
	q.pushCore()
	return q.core.Current()
}

// count is the jobs running and waiting, not those that failed.
func (q *jobQueue[T, K]) count() int {
	q.pushCore()
	return q.core.Count()
}

// pending tells whether the song of key is running or waiting.
func (q *jobQueue[T, K]) pending(key string) bool {
	q.pushCore()
	return q.core.Pending(key)
}

// add queues it, unless its song is queued already. Asked again, a song
// that failed is tried again, not listed twice.
func (q *jobQueue[T, K]) add(it T) bool {
	q.pushCore()
	ok := q.core.Add(it)
	q.pullCore()
	return ok
}

// next takes the first job waiting, while none runs.
func (q *jobQueue[T, K]) next() (T, bool) {
	q.pushCore()
	it, ok := q.core.Next()
	q.pullCore()
	return it, ok
}

// run runs it as the job. work runs in a goroutine, with a context that
// stop cancels, and reports its progress; the func it returns runs on the
// main thread as it ends, unless the job was stopped meanwhile. Its
// progress comes back through progressPost, which need not redraw what
// does not show it.
func (q *jobQueue[T, K]) run(it T, post, progressPost func(func()), work func(ctx context.Context, progress func(done, size int64)) func()) {
	q.pushCore()
	q.core.Run(it, post, func(fn func()) {
		progressPost(func() {
			fn()
			q.done, q.size = q.core.Done, q.core.Size
		})
	}, work)
	q.pullCore()
}

// finish takes the job that ran off the queue, as it ended.
func (q *jobQueue[T, K]) finish() T {
	q.pushCore()
	it := q.core.Finish()
	q.pullCore()
	return it
}

// stop cancels the job running, if one is, and drops what it would still
// report.
func (q *jobQueue[T, K]) stop() bool {
	q.pushCore()
	ok := q.core.Stop()
	q.pullCore()
	return ok
}

// fail keeps it as failed, for reason, in place of an earlier failure of
// its song.
func (q *jobQueue[T, K]) fail(it T, reason string) {
	q.pushCore()
	q.core.Fail(it, reason)
	q.pullCore()
}

// dropFailed forgets that the songs of keys failed, or all for none.
func (q *jobQueue[T, K]) dropFailed(keys ...string) {
	q.pushCore()
	q.core.DropFailed(keys...)
	q.pullCore()
}

// retry queues again the failed songs of keys, or all of them for none,
// and says how many were queued.
func (q *jobQueue[T, K]) retry(keys ...string) int {
	q.pushCore()
	n := q.core.Retry(keys...)
	q.pullCore()
	return n
}

// unqueue takes the song of key out of those waiting.
func (q *jobQueue[T, K]) unqueue(key string) (T, bool) {
	q.pushCore()
	it, ok := q.core.Unqueue(key)
	q.pullCore()
	return it, ok
}

// How remove found the song it took out.
const (
	notQueued  = download.NotQueued
	wasRunning = download.WasRunning
	wasWaiting = download.WasWaiting
	wasFailed  = download.WasFailed
)

// remove takes the song of key out of those waiting or failed. A running
// one is left for the caller to stop, as it says.
func (q *jobQueue[T, K]) remove(key string) (T, int) {
	q.pushCore()
	it, state := q.core.Remove(key)
	q.pullCore()
	return it, state
}

// clear forgets the songs waiting and failed, and says whether one runs:
// the caller stops it.
func (q *jobQueue[T, K]) clear() bool {
	q.pushCore()
	running := q.core.Clear()
	q.pullCore()
	return running
}

// drop takes the chosen songs out of those waiting and those that failed,
// and says how many, and whether the running one was chosen too: the
// caller stops it.
func (q *jobQueue[T, K]) drop(chosen map[string]bool) (n int, running bool) {
	q.pushCore()
	n, running = q.core.Drop(chosen)
	q.pullCore()
	return n, running
}

// kept is the queue as it is kept across launches: the running job first,
// as it is done again, then those waiting.
func (q *jobQueue[T, K]) kept() []T {
	q.pushCore()
	return q.core.Kept()
}

// restore picks up the jobs and failures kept at the last quit, leaving
// out songs queued since.
func (q *jobQueue[T, K]) restore(items []T, failed []failedJob[T]) {
	q.pushCore()
	df := make([]download.FailedJob[T], len(failed))
	for i, f := range failed {
		df[i] = download.FailedJob[T]{Item: f.item, Reason: f.reason}
	}
	q.core.Restore(items, df)
	q.pullCore()
}

// reset stops the job running and forgets the queue, to pick up another
// one kept.
func (q *jobQueue[T, K]) reset() {
	q.pushCore()
	q.core.Reset()
	q.pullCore()
}

// queueFile is a queue as it is kept across launches: the jobs to do, in
// order, then those that failed, in each queue's own form.
type queueFile[T, F any] = download.QueueFile[T, F]

// saveQueueFile keeps a queue at path, or removes the file once it is
// empty.
func saveQueueFile[T, F any](path string, queue []T, failed []F) {
	_ = download.SaveQueueFile(path, queue, failed)
}

// readQueueFile reads a queue kept at path.
func readQueueFile[T, F any](path string) (queueFile[T, F], bool) {
	return download.ReadQueueFile[T, F](path)
}
