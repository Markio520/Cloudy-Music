package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type asyncLibResult struct {
	kind    string
	lists   []model.Playlist
	pending int
	err     error
}

type asyncLibHarness struct {
	commands chan libraryCommand
	done     chan struct{}
	results  chan asyncLibResult
}

// newAsyncLibHarness 起一个真实的 runLibrary 写入协程（与 app 相同路径）。
func newAsyncLibHarness(t *testing.T) *asyncLibHarness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "library.sqlite")
	h := &asyncLibHarness{
		commands: make(chan libraryCommand, 16),
		done:     make(chan struct{}),
		results:  make(chan asyncLibResult, 64),
	}
	go runLibrary(path, h.commands, h.done, func(c libraryCommand, l []model.Playlist, e error) {
		h.results <- asyncLibResult{kind: c.kind, lists: l, pending: c.pendingOut, err: e}
	})
	t.Cleanup(func() {
		close(h.commands)
		<-h.done
	})
	h.commands <- libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("initial")}}
	if r := h.wait(t, 2*time.Second); r.kind != "like" || r.err != nil {
		t.Fatalf("seed like: %+v", r)
	}
	return h
}

func (h *asyncLibHarness) wait(t *testing.T, d time.Duration) asyncLibResult {
	t.Helper()
	select {
	case r := <-h.results:
		return r
	case <-time.After(d):
		t.Fatal("no library result")
		return asyncLibResult{}
	}
}

// extrasGate 把 /v1/extras 的第一次请求拦住，供同步进行中做并发写库的观察。
type extrasGate struct {
	entered chan struct{}
	release chan struct{}
	hits    atomic.Int32
}

// gateExtras 用一个转发代理包住 round2Cloud 的真服务端，第一次 /v1/extras
// 进来就停住（模拟慢网）。
func gateExtras(t *testing.T) (*httptest.Server, cloud.Device, *extrasGate) {
	t.Helper()
	g := &extrasGate{entered: make(chan struct{}, 1), release: make(chan struct{})}
	srv, dev := round2Cloud(t)
	target := dev.Base
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/extras" && g.hits.Add(1) == 1 {
			select {
			case g.entered <- struct{}{}:
			default:
			}
			select {
			case <-g.release:
			case <-t.Context().Done():
				// An early assertion failure must not strand the proxy on Close.
				return
			}
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, target+r.URL.RequestURI(), r.Body)
		req.Header = r.Header.Clone()
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		defer res.Body.Close()
		for k, vs := range res.Header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(res.StatusCode)
		buf := make([]byte, 4096)
		for {
			n, e := res.Body.Read(buf)
			if n > 0 {
				_, _ = w.Write(buf[:n])
			}
			if e != nil {
				break
			}
		}
	}))
	t.Cleanup(front.Close)
	dev.Base = front.URL
	_ = srv
	return front, dev, g
}

func TestPlaylistImportSyncWriterNotBlockedByExtras(t *testing.T) {
	_, dev, g := gateExtras(t)
	h := newAsyncLibHarness(t)

	h.commands <- libraryCommand{kind: "sync", ctx: context.Background(), device: dev}
	select {
	case <-g.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("sync request never entered /v1/extras")
	}

	// 网络卡住时，“喜欢”写入必须在 750ms 内完成（与审计探针同预算）。
	h.commands <- libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("during-sync")}}
	select {
	case got := <-h.results:
		if got.kind != "like" || got.err != nil {
			t.Fatalf("concurrent like failed: %+v", got)
		}
	case <-time.After(750 * time.Millisecond):
		t.Fatal("concurrent like stalled behind sync")
	}
	close(g.release)
	// 等回 sync 的交付（extras 完成后的那次）。
	for {
		r := h.wait(t, 3*time.Second)
		if r.kind == "sync" {
			if r.err != nil {
				t.Fatalf("sync err: %v", r.err)
			}
			break
		}
	}
}

func TestPlaylistImportSyncExtrasTimeoutDoesNotBlockWrites(t *testing.T) {
	_, dev, g := gateExtras(t)
	h := newAsyncLibHarness(t)
	// Cancel once /v1/extras is actually in flight so slow CI runners cannot
	// expire the context before the core /v1/sync phase finishes.
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	h.commands <- libraryCommand{kind: "sync", ctx: ctx, device: dev}
	select {
	case <-g.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("sync never entered extras gate")
	}
	cancel(context.DeadlineExceeded)
	// 超时后 sync 应交付（err nil），并且本地写不卡。
	var gotSync bool
	deadline := time.After(5 * time.Second)
	for !gotSync {
		select {
		case r := <-h.results:
			if r.kind == "sync" {
				gotSync = true
				if r.err != nil {
					t.Fatalf("timed-out extras must not fail the sync: %v", r.err)
				}
			}
		case <-deadline:
			t.Fatal("sync did not finish after extras timeout")
		}
	}
	h.commands <- libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("after-timeout")}}
	if r := h.wait(t, 2*time.Second); r.kind != "like" || r.err != nil {
		t.Fatalf("like after timeout: %+v", r)
	}
	close(g.release)
}

func TestPlaylistImportSyncExtrasCancelAndSwitch(t *testing.T) {
	_, dev, g := gateExtras(t)
	h := newAsyncLibHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	h.commands <- libraryCommand{kind: "sync", ctx: ctx, device: dev}
	select {
	case <-g.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("sync never entered extras gate")
	}
	cancel()
	for {
		r := h.wait(t, 3*time.Second)
		if r.kind == "sync" {
			if r.err != nil {
				t.Fatalf("cancelled extras must not fail the sync: %v", r.err)
			}
			break
		}
	}
	// 取消后可以马上做下一次同步，写入也正常。
	h.commands <- libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("after-cancel")}}
	if r := h.wait(t, 2*time.Second); r.kind != "like" || r.err != nil {
		t.Fatalf("like after cancel: %+v", r)
	}
	close(g.release)
}
