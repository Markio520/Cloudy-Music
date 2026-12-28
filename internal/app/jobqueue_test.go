package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func dlRunning(a *app) (model.Track, bool) { return a.dl.queue.current() }

func dlWaiting(a *app) []int64 {
	var ids []int64
	for _, tr := range a.dl.queue.Waiting {
		ids = append(ids, tr.ID)
	}
	return ids
}

func dlFailed(a *app) map[int64]string {
	out := map[int64]string{}
	for _, f := range a.dl.queue.Failed {
		out[f.Item.ID] = f.Reason
	}
	return out
}

// Each instance waits for cancellation independently. A MyGo tester may
// start long-lived raster workers, so its lifetime is not the queue's.
func pendingDownloadApp(t *testing.T) *app {
	t.Helper()
	a := testDownloadApp(t)
	a.dl.fetch = func(ctx context.Context, tr model.Track, level, dir string, _ download.Layout, progress download.Progress) (download.Item, error) {
		<-ctx.Done()
		return download.Item{}, ctx.Err()
	}
	t.Cleanup(a.dl.queue.reset)
	return a
}

// queueDownloadApp keeps its queue in an isolated file.
func queueDownloadApp(t *testing.T) *app {
	t.Helper()
	a := pendingDownloadApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	return a
}

func qsong(id int64, name string) model.Track {
	return model.Track{ID: id, Name: name, Duration: 200000}
}

func TestDownloadQueueBindsFetcherAtDispatch(t *testing.T) {
	started := make(chan string, 2)
	done := make(chan struct{}, 2)
	worker := func(label string) downloadFetcher {
		return func(ctx context.Context, _ model.Track, _, _ string, _ download.Layout, _ download.Progress) (download.Item, error) {
			started <- label
			<-ctx.Done()
			done <- struct{}{}
			return download.Item{}, ctx.Err()
		}
	}
	first, second := queueDownloadApp(t), queueDownloadApp(t)
	first.dl.fetch, second.dl.fetch = worker("first"), worker("second")
	first.startDownload(qsong(1, "one"))
	second.startDownload(qsong(1, "one"))
	// Changing a future job's fetcher cannot redirect an already dispatched job.
	first.dl.fetch, second.dl.fetch = worker("late"), worker("late")
	seen := make(map[string]bool)
	timeout := time.After(3 * time.Second)
	for range 2 {
		select {
		case label := <-started:
			seen[label] = true
		case <-timeout:
			t.Fatal("queued worker did not start")
		}
	}
	if !seen["first"] || !seen["second"] {
		t.Fatalf("wrong fetchers: %v", seen)
	}
	first.dl.queue.reset()
	second.dl.queue.reset()
	for range 2 {
		select {
		case <-done:
		case <-timeout:
			t.Fatal("queued worker was not cancelled")
		}
	}
}

func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Songs download one at a time in order; one that fails is kept with why,
// the next starts, and trying again queues it at the end.
func TestDownloadQueueFailAndRetry(t *testing.T) {
	a := queueDownloadApp(t)
	for _, tr := range []model.Track{qsong(1, "一"), qsong(2, "二"), qsong(3, "三")} {
		a.startDownload(tr)
	}
	if tr, ok := dlRunning(a); !ok || tr.ID != 1 || !sameIDs(dlWaiting(a), []int64{2, 3}) {
		t.Fatalf("running %v %v, waiting %v", tr.ID, ok, dlWaiting(a))
	}
	a.finishDownload(download.Item{}, errors.New("断网了"))
	if dlFailed(a)[1] != "断网了" || a.toast != "下载失败：断网了" {
		t.Fatalf("failed %v, toast %q", dlFailed(a), a.toast)
	}
	if tr, _ := dlRunning(a); tr.ID != 2 || !sameIDs(dlWaiting(a), []int64{3}) {
		t.Fatalf("next not started: running %d waiting %v", tr.ID, dlWaiting(a))
	}
	a.finishDownload(download.Item{}, model.ErrUnavailable)
	if dlFailed(a)[2] != "没有下载权限" {
		t.Fatalf("failed %v", dlFailed(a))
	}

	a.retryDownloads(1)
	if len(dlFailed(a)) != 1 || !sameIDs(dlWaiting(a), []int64{1}) || a.toast != "重新下载 1 首" {
		t.Fatalf("retry one: failed %v waiting %v toast %q", dlFailed(a), dlWaiting(a), a.toast)
	}
	a.retryDownloads()
	if len(dlFailed(a)) != 0 || !sameIDs(dlWaiting(a), []int64{1, 2}) {
		t.Fatalf("retry all: failed %v waiting %v", dlFailed(a), dlWaiting(a))
	}

	// Asked for again, a song that failed is queued, not listed twice.
	a.finishDownload(download.Item{}, errors.New("x")) // 3 fails, 1 starts
	a.startDownload(qsong(3, "三"))
	if _, failed := dlFailed(a)[3]; failed || !sameIDs(dlWaiting(a), []int64{2, 3}) {
		t.Fatalf("asked again: failed %v waiting %v", dlFailed(a), dlWaiting(a))
	}
	a.clearDownloadQueue()
}

// One song taken out: the one downloading is cancelled and the next
// starts, one waiting leaves the queue, one that failed is forgotten.
func TestDownloadQueueRemove(t *testing.T) {
	a := queueDownloadApp(t)
	for _, tr := range []model.Track{qsong(1, "一"), qsong(2, "二"), qsong(3, "三"), qsong(4, "四")} {
		a.startDownload(tr)
	}
	a.finishDownload(download.Item{}, errors.New("x")) // 1 fails, 2 starts
	a.removeDownload(3)
	if !sameIDs(dlWaiting(a), []int64{4}) || a.toast != "已从下载队列移除：三" {
		t.Fatalf("waiting %v toast %q", dlWaiting(a), a.toast)
	}
	a.removeDownload(2)
	if tr, _ := dlRunning(a); tr.ID != 4 || a.toast != "已取消下载" {
		t.Fatalf("running %d toast %q", tr.ID, a.toast)
	}
	a.removeDownload(1)
	if len(dlFailed(a)) != 0 {
		t.Fatalf("failed %v", dlFailed(a))
	}
	a.clearDownloadQueue()
	if _, ok := dlRunning(a); ok || len(dlWaiting(a)) != 0 || a.toast != "已清空下载队列" {
		t.Fatalf("not cleared: waiting %v toast %q", dlWaiting(a), a.toast)
	}
}

// The queue kept across launches is a file the earlier versions wrote too:
// the song downloading first, then those waiting, and those that failed
// with why. The next launch reads it and starts again.
func TestDownloadQueueFile(t *testing.T) {
	a := queueDownloadApp(t)
	a.startDownload(qsong(1, "一"))
	a.startDownload(qsong(2, "二"))
	a.startDownload(qsong(3, "三"))
	a.finishDownload(download.Item{}, errors.New("坏了")) // 1 fails, 2 starts

	b, err := os.ReadFile(a.downloadQueuePath())
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Queue  []struct{ ID int64 } `json:"queue"`
		Failed []struct {
			Track  struct{ ID int64 } `json:"track"`
			Reason string             `json:"reason"`
		} `json:"failed"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Queue) != 2 || file.Queue[0].ID != 2 || file.Queue[1].ID != 3 ||
		len(file.Failed) != 1 || file.Failed[0].Track.ID != 1 || file.Failed[0].Reason != "坏了" {
		t.Fatalf("kept %s", b)
	}
	a.clearDownloadQueue()

	old := `{"queue":[{"id":7,"name":"七"},{"id":8,"name":"八"}],"failed":[{"track":{"id":9,"name":"九"},"reason":"没有下载权限"}]}`
	c := queueDownloadApp(t)
	if err := os.WriteFile(c.downloadQueuePath(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c.restoreDownloadQueue()
	if tr, ok := dlRunning(c); !ok || tr.ID != 7 || !sameIDs(dlWaiting(c), []int64{8}) || dlFailed(c)[9] != "没有下载权限" {
		t.Fatalf("restored running %d waiting %v failed %v", tr.ID, dlWaiting(c), dlFailed(c))
	}
	if c.toast != "继续下载上次没完成的歌曲" {
		t.Fatalf("toast %q", c.toast)
	}
	c.restoreDownloadQueue()
	if !sameIDs(dlWaiting(c), []int64{8}) {
		t.Fatalf("restored twice: %v", dlWaiting(c))
	}
	c.clearDownloadQueue()
}

var (
	benchQueueCount   int
	benchQueueCurrent model.Track
	benchQueueOK      bool
	benchQueuePending bool
)

func makeBenchQueue(failedN int) jobQueue[model.Track, songKey] {
	var q jobQueue[model.Track, songKey]
	q.Failed = make([]failedJob[model.Track], failedN)
	for i := range q.Failed {
		q.Failed[i] = failedJob[model.Track]{Item: model.Track{ID: int64(10000 + i)}, Reason: "err"}
	}
	run := model.Track{ID: 1}
	q.Running = &run
	q.Waiting = []model.Track{{ID: 2}, {ID: 3}}
	return q
}

func BenchmarkJobQueueCount(b *testing.B) {
	for _, n := range []int{0, 100, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			q := makeBenchQueue(n)
			b.ReportAllocs()
			for b.Loop() {
				benchQueueCount = q.count()
			}
		})
	}
}

func BenchmarkJobQueueCurrent(b *testing.B) {
	for _, n := range []int{0, 100, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			q := makeBenchQueue(n)
			b.ReportAllocs()
			for b.Loop() {
				benchQueueCurrent, benchQueueOK = q.current()
			}
		})
	}
}

func BenchmarkJobQueuePending(b *testing.B) {
	for _, n := range []int{0, 100, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			q := makeBenchQueue(n)
			b.ReportAllocs()
			for b.Loop() {
				benchQueuePending = q.pending("3")
			}
		})
	}
}

// Read-only queries on jobQueue must not copy or allocate for the failed list.
func TestJobQueueReadOnlyZeroAllocs(t *testing.T) {
	q := makeBenchQueue(1000)
	if got := testing.AllocsPerRun(100, func() { benchQueueCount = q.count() }); got != 0 {
		t.Fatalf("count() allocated %.1f allocs/op, want 0", got)
	}
	if got := testing.AllocsPerRun(100, func() { benchQueueCurrent, benchQueueOK = q.current() }); got != 0 {
		t.Fatalf("current() allocated %.1f allocs/op, want 0", got)
	}
	if got := testing.AllocsPerRun(100, func() { benchQueuePending = q.pending("3") }); got != 0 {
		t.Fatalf("pending() allocated %.1f allocs/op, want 0", got)
	}
}
