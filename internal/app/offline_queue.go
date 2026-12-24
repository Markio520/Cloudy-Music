package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// The UI owns the queue. Only the final publish and a user cancellation
// compete for the gate. A late callback must still own its slot.
type independentDownloadState map[string]*offlineJob
type offlineJob struct {
	track              model.Track
	dir, token, failed string
	done, size         atomic.Int64
	order              int
	cancel             context.CancelFunc
	gate               sync.Mutex
	published, discard bool
	stopped            chan struct{}
	recheck            bool
	path, from         string // the file published, and the source it came from
}

func (j *offlineJob) stop(discard bool) bool {
	j.gate.Lock()
	defer j.gate.Unlock()
	if j.published {
		return false
	}
	j.discard = discard
	if j.cancel != nil {
		j.cancel()
	}
	return true
}
func (d independentDownloadState) cancelAll() {
	for _, j := range d {
		j.stop(false)
	}
}
func (a *app) shutdownOffline() {
	a.offline.cancelAll()
	for k, j := range a.offline {
		if j.stopped != nil {
			<-j.stopped
		}
		if j.published {
			a.addOrigin(j)
			delete(a.offline, k)
		}
	}
	if a.offline != nil {
		a.saveOffline()
	}
}

func offlineKey(t model.Track) string { return "offline:" + t.IdentityKey() }
func digest(s string) string          { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func (a *app) offlinePath() string {
	if a.settings.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings.path), "offline-queue.json")
}

type offlineRecord struct {
	Source, Key, Pin, Title, Album, FolderHash, Token string
	Artists                                           []string
	Duration                                          int64
	Candidates                                        []customsource.Candidate
	Failed                                            bool
}

func validOfflineKey(s string) bool {
	return s != "" && !strings.Contains(s, "://") && !strings.ContainsAny(s, "\x00\r\n?#")
}
func (r offlineRecord) valid() bool {
	b, err := hex.DecodeString(r.Token)
	if err != nil || len(b) != 16 || !validOfflineKey(r.Source) || !validOfflineKey(r.Key) || r.Pin != "" && !validOfflineKey(r.Pin) {
		return false
	}
	for _, c := range r.Candidates {
		if !validOfflineKey(c.SourceID) || !validOfflineKey(c.Key) {
			return false
		}
	}
	return true
}

// offlineTrack is t without the candidates whose identity the queue cannot
// keep, and whether what is left can still be downloaded. One odd entry of a
// source must not hold back the rest of a batch.
func offlineTrack(t model.Track) (model.Track, bool) {
	if k, ok := t.Key(); ok && (!validOfflineKey(k.SourceID) || !validOfflineKey(k.Key)) {
		return t, false
	}
	if t.PinnedSource != "" && !validOfflineKey(t.PinnedSource) {
		return t, false
	}
	if len(t.Candidates) == 0 {
		return t, true
	}
	kept := make([]customsource.Candidate, 0, len(t.Candidates))
	for _, c := range t.Candidates {
		if validOfflineKey(c.SourceID) && validOfflineKey(c.Key) {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return t, false
	}
	t.Candidates = kept
	return t, canDownloadTrack(t)
}
func (d independentDownloadState) ordered() []*offlineJob {
	list := make([]*offlineJob, 0, len(d))
	for _, j := range d {
		list = append(list, j)
	}
	slices.SortFunc(list, func(a, b *offlineJob) int { return a.order - b.order })
	return list
}
func (a *app) saveOffline() bool {
	path := a.offlinePath()
	if path == "" {
		return true
	}
	records := []offlineRecord{}
	for _, j := range a.offline.ordered() {
		t := j.track
		if _, ok := t.Key(); !ok {
			continue
		}
		r := offlineRecord{Source: t.SourceID, Key: t.SourceKey, Title: t.Name, Pin: t.PinnedSource, Album: t.Album.Name, Duration: t.Duration, Token: j.token, FolderHash: digest(downloadPathKey(j.dir)), Failed: j.failed != ""}
		for _, v := range t.Artists {
			r.Artists = append(r.Artists, v.Name)
		}
		for _, c := range t.Candidates {
			if c.Downloadable {
				r.Candidates = append(r.Candidates, customsource.Candidate{SourceID: c.SourceID, Key: c.Key, Downloadable: true})
			}
		}
		if !r.valid() {
			a.say("download", "无法保存音源标识")
			return false
		}
		records = append(records, r)
	}
	data, err := json.Marshal(records)
	if err != nil || len(data) > 8<<20 || writeFileAtomic(path, data, 0600) != nil {
		a.say("download", "下载队列保存失败，请检查配置目录")
		return false
	}
	return true
}

func (a *app) restoreOffline() {
	path := a.offlinePath()
	if path == "" || a.offline != nil {
		return
	}
	var records []offlineRecord
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil || fi.Size() > 8<<20 {
		a.say("download", "无法读取下载队列")
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &records) != nil {
		a.say("download", "下载队列格式错误")
		return
	}
	a.offline = make(independentDownloadState)
	dir := a.downloadFolder()
	tokens := map[string]bool{}
	for i, r := range records {
		if !r.valid() || tokens[r.Token] {
			continue
		}
		tokens[r.Token] = true
		t := model.Track{ID: customsource.GlobalID(r.Source, r.Key), SourceID: r.Source, SourceKey: r.Key, Name: r.Title, Duration: r.Duration, PinnedSource: r.Pin, Candidates: r.Candidates, Downloadable: true}
		t.Album.Name = r.Album
		for _, name := range r.Artists {
			t.Artists = append(t.Artists, model.Artist{Name: name})
		}
		j := &offlineJob{track: t, dir: dir, order: i, token: r.Token, recheck: true}
		if r.Failed {
			j.failed = "请检查音源后重试"
		}
		if r.FolderHash != digest(downloadPathKey(dir)) {
			j.failed = "目录已变更，重试将保存至当前目录"
		}
		// Saved just as the app was killed, it is not downloaded again.
		if canDownloadTrack(t) && a.checkedOriginFile(t) == "" {
			a.offline[offlineKey(t)] = j
		}
	}
	a.pumpOffline()
}

func (a *app) downloadIndependent(t model.Track) {
	if !canDownloadTrack(t) {
		a.say("download", "这首歌不可下载")
		return
	}
	if a.checkedOriginFile(t) != "" {
		a.say("download", "这首歌已经下载过了")
		return
	}
	if a.pl.CustomSources.Load() == nil {
		a.say("download", "请先启用音源")
		return
	}
	key := offlineKey(t)
	if old := a.offline[key]; old != nil {
		if old.track.PinnedSource == t.PinnedSource && old.failed != "" {
			a.retryOffline(key)
			return
		}
		if old.track.PinnedSource == t.PinnedSource {
			a.say("download", "这首歌正在下载")
			return
		}
		if !a.removeOffline(key) {
			return
		}
	}
	if a.enqueueOffline([]model.Track{t}) > 0 {
		a.say("download", "已加入下载队列："+t.Name)
	}
}

// enqueueOffline publishes the whole batch before any of its workers start.
// Existing jobs, including their partial files, survive a failed write.
func (a *app) enqueueOffline(tracks []model.Track) int {
	if a.pl.CustomSources.Load() == nil {
		a.say("download", "请先启用音源")
		return 0
	}
	if a.offline == nil {
		a.offline = make(independentDownloadState)
	}
	n := 0
	for _, j := range a.offline {
		n = max(n, j.order+1)
	}
	dir := a.downloadFolder()
	added := make([]string, 0, len(tracks))
	odd := 0
	for _, t := range tracks {
		key := offlineKey(t)
		if a.offline[key] != nil {
			continue
		}
		t, ok := offlineTrack(t)
		if !ok {
			odd++
			continue
		}
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			a.say("download", "无法创建下载任务")
			continue
		}
		a.offline[key] = &offlineJob{track: t, token: hex.EncodeToString(token[:]), dir: dir, order: n}
		added = append(added, key)
		n++
	}
	if odd > 0 {
		a.say("download", fmt.Sprintf("%d 首歌的音源标识异常，无法下载", odd))
	}
	if len(added) == 0 {
		return 0
	}
	if !a.saveOffline() {
		for _, key := range added {
			delete(a.offline, key)
		}
		return 0
	}
	a.pumpOffline()
	return len(added)
}

func (a *app) pumpOffline() {
	if a.quitting {
		return
	}
	active := 0
	for _, j := range a.offline {
		if j.cancel != nil {
			active++
		}
	}
	for _, j := range a.offline.ordered() {
		if active >= 3 {
			return
		}
		if j.failed != "" || j.cancel != nil {
			continue
		}
		m := a.pl.CustomSources.Load()
		if m == nil {
			j.failed = "请先启用音源"
			continue
		}
		active++
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		j.cancel = cancel
		j.stopped = make(chan struct{})
		key := offlineKey(j.track)
		// Quit drains transfers on the main thread. A progress callback must
		// never wait for that thread (postQuiet uses RunOnMain synchronously).
		go func() {
			defer cancel()
			err := j.run(ctx, m, func(n, size int64) {
				j.size.Store(size)
				j.done.Store(n)
			})
			close(j.stopped)
			a.post(func() { a.offlineDone(key, j, err) })
		}()
	}
}

// offlineDone takes in how the transfer of j ended.
func (a *app) offlineDone(key string, j *offlineJob, err error) {
	if a.quitting || a.offline[key] != j {
		return
	}
	j.cancel = nil
	if err != nil {
		j.failed = err.Error()
		if errors.Is(err, context.Canceled) {
			j.failed = "音源或目录已变更，请重试"
		} else if errors.Is(err, context.DeadlineExceeded) {
			j.failed = "下载超时，请重试"
		}
		a.say("download", "下载失败："+j.failed)
	} else {
		kept := a.addOrigin(j)
		a.finishIndependentDownload(j.track, j.dir, nil)
		if !kept {
			a.say("download", "已下载："+j.track.Name+"，但下载记录没有保存")
		}
	}
	a.saveOffline()
	a.pumpOffline()
}

func (a *app) removeOffline(key string) bool {
	j := a.offline[key]
	if j == nil || !j.stop(true) {
		return false
	}
	delete(a.offline, key)
	delete(a.dl.view.selected, key)
	cleanup := func() {
		j.clean()
		if j.token != "" {
			os.Remove(j.partial() + ".work")
		}
	}
	if j.stopped != nil {
		go func() { <-j.stopped; cleanup() }()
	} else {
		cleanup()
	}
	return true
}
func (a *app) retryOffline(key string) {
	for k, j := range a.offline {
		if (key == "" || key == k) && j.failed != "" {
			dir := a.downloadFolder()
			if downloadPathKey(dir) != downloadPathKey(j.dir) {
				j.clean()
			}
			a.offline[k] = &offlineJob{track: j.track, dir: dir, token: j.token, order: j.order, recheck: true}
		}
	}
	if a.saveOffline() {
		a.pumpOffline()
	}
}
