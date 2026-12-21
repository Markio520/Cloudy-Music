package download

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

type strKey struct{}

func (strKey) Key(s string) string { return s }

func TestJobQueueLifecycleAndDeduplication(t *testing.T) {
	var q JobQueue[string, strKey]

	if !q.Add("a") || !q.Add("b") || q.Add("a") {
		t.Fatal("Add should accept unique keys and reject duplicate pending key")
	}
	if q.Count() != 2 || !q.Pending("a") || !q.Pending("b") {
		t.Fatalf("unexpected count/pending: %d", q.Count())
	}

	next, ok := q.Next()
	if !ok || next != "a" {
		t.Fatalf("Next() = (%q, %v), want (a, true)", next, ok)
	}

	// Simulate Run + progress + Finish with synchronous post hooks.
	doneCh := make(chan struct{})
	syncPost := func(fn func()) { fn() }
	q.Run(next, func(fn func()) {
		fn()
		close(doneCh)
	}, syncPost, func(ctx context.Context, progress func(done, size int64)) func() {
		progress(50, 100)
		return func() {
			if q.Done != 50 || q.Size != 100 {
				t.Errorf("progress = %d/%d, want 50/100", q.Done, q.Size)
			}
			got := q.Finish()
			if got != "a" {
				t.Errorf("Finish() = %q, want a", got)
			}
		}
	})
	<-doneCh

	if _, running := q.Current(); running {
		t.Fatal("expected no running job after Finish")
	}
	if q.Count() != 1 {
		t.Fatalf("Count() = %d, want 1", q.Count())
	}
}

func TestJobQueueStopDropsStaleCallbacksAndFailRetry(t *testing.T) {
	var q JobQueue[string, strKey]
	q.Add("x")
	it, _ := q.Next()

	started := make(chan struct{})
	release := make(chan struct{})
	postRan := false
	q.Run(it, func(fn func()) {
		fn()
	}, func(fn func()) {
		fn()
	}, func(ctx context.Context, progress func(done, size int64)) func() {
		close(started)
		<-ctx.Done()
		<-release
		progress(99, 100)
		return func() {
			postRan = true
		}
	})
	<-started

	if !q.Stop() {
		t.Fatal("Stop() should return true for running job")
	}
	close(release)
	if postRan {
		t.Fatal("stale completion callback should be dropped after Stop")
	}

	q.Fail("x", "network")
	if _, state := q.Remove("x"); state != WasFailed {
		t.Fatalf("Remove(failed) = %d, want WasFailed", state)
	}
	q.Fail("y", "timeout")
	if n := q.Retry("y"); n != 1 || len(q.Failed) != 0 || !q.Pending("y") {
		t.Fatalf("Retry(y) = %d, failed=%v, pending=%v", n, q.Failed, q.Pending("y"))
	}
}

func TestSaveAndReadQueueFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	if err := SaveQueueFile(path, []string{"a", "b"}, []string{"f1"}); err != nil {
		t.Fatalf("SaveQueueFile failed: %v", err)
	}
	got, ok := ReadQueueFile[string, string](path)
	if !ok || len(got.Queue) != 2 || len(got.Failed) != 1 || got.Queue[0] != "a" || got.Failed[0] != "f1" {
		t.Fatalf("ReadQueueFile = (%+v, %v)", got, ok)
	}
	// Saving empty queue removes the file.
	if err := SaveQueueFile[string, string](path, nil, nil); err != nil {
		t.Fatalf("SaveQueueFile(empty) failed: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected queue file to be removed when empty, stat err=%v", err)
	}
}
