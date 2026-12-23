package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/player"
	"github.com/egoist/mygo/ui"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 同号异源或异键的录音以前会互相占用下载任务。
func TestOfflineQueueCollision(t *testing.T) {
	a := testDownloadApp(t)
	release := make(chan struct{})
	defer close(release)
	a.pl.CustomSources.Store(offlineManager(t, func(http.ResponseWriter, *http.Request) { <-release }))
	for _, pair := range [][2]string{{"first", "a"}, {"second", "a"}, {"first", "b"}, {"first", "a"}} {
		a.downloadIndependent(model.Track{ID: 9, Name: "same", SourceID: pair[0], SourceKey: pair[1], Downloadable: true})
	}
	defer a.offline.cancelAll()
	if len(a.offline) != 3 {
		t.Fatalf("got %d independent tasks, want 3", len(a.offline))
	}
}

func TestPlaylistBatchLegacySaveRollback(t *testing.T) {
	a := testDownloadApp(t)
	block := filepath.Join(t.TempDir(), "block")
	if err := os.WriteFile(block, nil, 0600); err != nil {
		t.Fatal(err)
	}
	a.settings.path = filepath.Join(block, "settings.json")
	q := &a.dl.queue
	q.add(model.Track{ID: 1, Downloadable: true})
	tr := model.Track{ID: 2, Downloadable: true}
	q.fail(tr, "retry")
	a.downloadAll([]model.Track{tr, tr})
	if q.Running != nil || len(q.Waiting) != 1 || q.Waiting[0].ID != 1 || len(q.Failed) != 1 || q.Failed[0].Item.ID != 2 || !strings.Contains(a.toast, "保存失败") {
		t.Fatalf("lost existing jobs after write failure: %+v %q", q, a.toast)
	}
}

func TestOfflineQueueBatchCountsPersistedJobs(t *testing.T) {
	a := testDownloadApp(t)
	a.quitting = true // keep workers from consuming the jobs
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tr := model.Track{ID: 9, SourceID: "first", SourceKey: "a", Downloadable: true}
	tracks := []model.Track{tr, tr}
	tr.SourceKey = "b"
	tracks = append(tracks, tr)
	a.downloadAll(tracks)
	if len(a.offline) != 0 || !strings.Contains(a.toast, "启用音源") {
		t.Fatalf("disabled sources: queue %d, toast %q", len(a.offline), a.toast)
	}
	a.pl.CustomSources.Store(offlineManager(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected download") }))
	a.downloadAll(tracks)
	if len(a.offline) != 2 || a.toast != "已加入 2 首下载，跳过 1 首" {
		t.Fatalf("duplicate: queue %d, toast %q", len(a.offline), a.toast)
	}
	var records []offlineRecord
	data, err := os.ReadFile(a.offlinePath())
	if err != nil || json.Unmarshal(data, &records) != nil || len(records) != 2 || records[0].Key != "a" || records[1].Key != "b" {
		t.Fatalf("persisted order: %v, %v", records, err)
	}
	a.settings.path = filepath.Join(a.offlinePath(), "blocked.json")
	tr.SourceKey = "c"
	a.downloadAll([]model.Track{tr})
	if len(a.offline) != 2 || a.offline[offlineKey(tr)] != nil || !strings.Contains(a.toast, "保存失败") {
		t.Fatalf("write error: queue %d, toast %q", len(a.offline), a.toast)
	}
}

// A truncated response can only be joined to a byte-exact range of the same entity.
func TestOfflineResume(t *testing.T) {
	for _, mode := range []string{"resume", "etag", "bad range", "no range", "tampered", "weak", "catalogue", "resolver"} {
		t.Run(mode, func(t *testing.T) {
			data := offlineWAV(44100)
			const cut = 16384
			var hits, ranges, resolves atomic.Int32
			var source string
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/search":
					fmt.Fprintf(w, `{"tracks":[{"id":17,"title":"track","downloadable":%t}]}`, mode != "catalogue")
				case "/resolve":
					n := resolves.Add(1)
					json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/audio?secret=ephemeral", Size: int64(len(data)), Downloadable: n == 1 || mode != "resolver"})
				case "/audio":
					n := hits.Add(1)
					tag := `"v1"`
					if mode == "weak" {
						tag = "W/" + tag
					}
					body := bytes.Clone(data)
					if n > 1 && mode == "etag" {
						tag = `"v2"`
						body[99] = 88
					}
					w.Header().Set("ETag", tag)
					if n == 1 {
						w.Header().Set("Content-Length", fmt.Sprint(len(body)))
						w.Write(body[:cut])
						return
					}
					if v := r.Header.Get("Range"); v != "" {
						ranges.Add(1)
						if v != "bytes=16384-" {
							t.Errorf("wrong range %s", v)
						}
						if mode != "no range" {
							start := cut
							if mode == "bad range" {
								start++
							}
							w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(body)-1, len(body)))
							w.Header().Set("Content-Length", fmt.Sprint(len(body)-cut))
							w.WriteHeader(206)
							w.Write(body[cut:])
							return
						}
					}
					w.Write(body)
				default:
					t.Error("unexpected path")
				}
			})
			m := offlineManager(t, handler)
			hitsList, err := m.Search(t.Context(), "track")
			if err != nil || len(hitsList) != 1 {
				t.Fatal(err)
			}
			source = hitsList[0].SourceID
			tr := model.Track{ID: 123, Name: "track", SourceID: source, SourceKey: "17", PinnedSource: source, Downloadable: true, CustomLyrics: "do-not-save"}
			tr.Album.PicURL = "http://private/test"
			dir := t.TempDir()
			a := testDownloadApp(t)
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.settings.DownloadFolder = dir
			j := &offlineJob{track: tr, token: strings.Repeat("a", 32), dir: dir}
			a.offline = independentDownloadState{offlineKey(tr): j}
			if !a.saveOffline() {
				t.Fatal("queue save")
			}
			if err := j.run(t.Context(), m, func(int64, int64) {}); err == nil {
				t.Fatal("truncated download succeeded")
			}
			if mode == "tampered" {
				if err := os.WriteFile(j.partial(), make([]byte, cut), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, path := range []string{a.offlinePath(), j.partial() + ".json"} {
				b, err := os.ReadFile(path)
				if err != nil && !(mode == "weak" && path != a.offlinePath()) {
					t.Fatal(err)
				}
				for _, v := range []string{"http:", "secret", "ephemeral", "do-not-save", "private", "123,"} {
					if bytes.Contains(b, []byte(v)) {
						t.Fatal("leaked transient data")
					}
				}
			}
			b := testDownloadApp(t)
			b.settings = a.settings
			b.pl.CustomSources.Store(m)
			b.restoreOffline()
			restored := b.offline[offlineKey(tr)]
			if restored == nil || restored.track.PinnedSource != source || restored.track.ID == 123 {
				t.Fatal("lost identity")
			}
			<-restored.stopped
			if mode == "catalogue" || mode == "resolver" {
				if restored.published || hits.Load() != 1 || mode == "catalogue" && resolves.Load() != 1 {
					t.Fatal("permission lost but requested media")
				}
				return
			}
			wantRange := mode != "weak" && mode != "tampered"
			if (ranges.Load() == 1) != wantRange {
				t.Fatalf("range count %d", ranges.Load())
			}
			if mode == "resume" && hits.Load() != 2 {
				t.Fatal("redownloaded a valid prefix")
			}
			if mode == "etag" {
				data[99] = 88
			}
			out, _ := os.ReadDir(dir)
			if !restored.published || len(out) != 1 || filepath.Ext(out[0].Name()) != ".wav" {
				t.Fatalf("unexpected publication %v / %v", restored.published, out)
			}
			got, err := os.ReadFile(filepath.Join(dir, out[0].Name()))
			if err != nil || !bytes.Equal(got, data) {
				t.Fatal("different bytes")
			}
		})
	}
}

// Cancel and retry act on stable identities even when the global IDs collide.
func TestOfflineSelectedRetry(t *testing.T) {
	a := testDownloadApp(t)
	a.dl.view.reset()
	a.offline = make(independentDownloadState)
	for i, s := range []string{"a", "b", "c"} {
		tr := model.Track{SourceID: s, SourceKey: "same", Name: "same", ID: 77, Downloadable: true}
		j := &offlineJob{track: tr, dir: a.downloadFolder(), order: i, failed: "断线"}
		j.done.Store(int64(i + 1))
		j.size.Store(9)
		a.offline[offlineKey(tr)] = j
	}
	rows := a.downloadQueueEntries()
	if len(rows) != 3 || rows[1].done != 2 || rows[0].done != 1 {
		t.Fatal("mixed progress")
	}
	a.dl.view.toggle(rows[0].key)
	a.cancelSelectedDownloads()
	a.retryOffline(rows[1].key)
	if len(a.offline) != 2 || a.offline[rows[0].key] != nil || !a.offline[rows[1].key].recheck || a.offline[rows[2].key].recheck {
		t.Fatal("mixed cancel/retry")
	}
}

// Cancellation before the publish gate or during verification must leave no final file.
func TestOfflineCancelBeforePublish(t *testing.T) {
	dir := t.TempDir()
	data := offlineWAV(44100)
	m := offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/resolve" {
			json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/audio", Downloadable: true})
			return
		}
		w.Write(data)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	j := &offlineJob{track: model.Track{ID: 1, Downloadable: true}, dir: dir, cancel: cancel}
	err := j.run(ctx, m, func(n, total int64) {
		if n == int64(len(data)) {
			j.stop(true)
		}
	})
	files, _ := os.ReadDir(dir)
	if err != context.Canceled || len(files) != 0 || player.CheckLosslessFileContext(ctx, "missing", 0) != context.Canceled {
		t.Fatal("cancellation ignored")
	}
}

// An abrupt exit cannot run the HTTP error handler. A second process must already have a safe checkpoint.
func TestOfflineLiveCheckpoint(t *testing.T) {
	data := offlineWAV(1500000)
	const cut = 5 << 20
	m := offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/resolve" {
			json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/media", Size: int64(len(data)), Downloadable: true})
			return
		}
		w.Header().Set("ETag", `"immutable"`)
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		w.Write(data[:cut])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	j := &offlineJob{dir: t.TempDir(), track: model.Track{ID: 9, Downloadable: true}, token: strings.Repeat("f", 32)}
	ctx, cancel := context.WithCancel(t.Context())
	j.cancel = cancel
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- j.run(ctx, m, func(int64, int64) {}) }()
	var offset int64
	for range 500 {
		if cp := j.checkpoint(t.Context()); cp.Offset > 0 {
			offset = cp.Offset
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	j.stop(true)
	if err := <-done; err != context.Canceled || offset < 1<<20 || offset > cut {
		t.Fatalf("checkpoint=%d, cancellation=%v", offset, err)
	}
	files, err := os.ReadDir(j.dir)
	if err != nil || len(files) != 0 {
		t.Fatal("discarded transfer left scratch files")
	}
}

// Click a failed job in a colliding queue without touching the active one.
func TestOfflineWindow(t *testing.T) {
	a := testDownloadApp(t)
	a.offline = make(independentDownloadState)
	for i, title := range []string{"相同编号的录音 · 一段用于检查窄窗口截断的很长很长很长很长很长的歌名", "等待重试", "待处理"} {
		tr := model.Track{ID: 7, SourceID: "studio", SourceKey: fmt.Sprint(i), Name: title, Artists: []model.Artist{{Name: "测试歌手"}}}
		j := &offlineJob{track: tr, order: i, dir: a.downloadFolder()}
		if i == 0 {
			j.cancel = func() { t.Error("canceled the wrong job") }
			j.done.Store(1 << 20)
			j.size.Store(2 << 20)
		}
		if i == 1 {
			j.failed = "下载中断，请重试"
		}
		a.offline[offlineKey(tr)] = j
	}
	// Three active transfers keep the fourth pending even after the failed row is removed.
	for i := 3; i <= 4; i++ {
		tr := model.Track{ID: 7, Name: fmt.Sprintf("同号录音 %d", i), SourceID: "studio", SourceKey: fmt.Sprint(i)}
		a.offline[offlineKey(tr)] = &offlineJob{track: tr, order: i, cancel: func() { t.Error("canceled an unrelated job") }}
	}
	a.openDownloadQueue()
	tt := ui.NewTester(a.view, 1100, 760)
	settle(tt)
	saveFixFrame(t, tt, "offline-light.png")
	tt.SetDark(true)
	settle(tt)
	saveFixFrame(t, tt, "offline-dark.png")
	if err := tt.Click("等待重试"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("取消所选下载"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.dl.view.confirmClear {
		t.Fatal("missing confirmation")
	}
	if err := tt.Click("确认取消下载"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if rows := a.downloadQueueEntries(); len(rows) != 4 || !rows[0].active || rows[1].pos != 1 || rows[1].title != "待处理" {
		t.Fatal("wrong task removed")
	}
}
