package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// restartExtras 用存盘的设置和当前队列起一个新进程的 app。
func restartExtras(t *testing.T, a *app) *app {
	t.Helper()
	b := syncTestApp(t)
	b.settings = loadSettingsFrom(a.settings.path)
	b.privateCloud.device = a.privateCloud.device
	if s, ok := a.pl.Session(); ok {
		b.pl.Restore(s)
	}
	return b
}

// SYNC-06：没传完就退出，重启后云端旧内容不能盖掉本机的队列和歌词偏移。
func TestExtrasEditedOfflineSurviveRestart(t *testing.T) {
	srv, dev := round2Cloud(t)
	a, peer := syncTestApp(t), syncTestApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.privateCloud.device, peer.privateCloud.device = dev, round2bPair(t, srv)
	for _, x := range []*app{a, peer} {
		x.settings.CloudSyncQueue, x.settings.CloudSyncLyricOffset = true, true
	}
	a.pl.Restore(player.Session{Queue: []model.Track{syncTestTrack("old")}, Order: []int{0}})
	a.settings.CloudLyricOffsets = map[string]int{"demo\x00old": 100}
	a.markCloudExtraDirty("queue")
	a.markCloudExtraDirty("lyric_offset")
	runSyncExtras(t, a)
	runSyncExtras(t, a)

	// 改了队列和偏移，还没上传就退出。
	a.addAllToQueue([]model.Track{syncTestTrack("new")})
	a.settings.CloudLyricOffsets["demo\x00old"] = 900
	a.markCloudExtraDirty("lyric_offset")

	b := restartExtras(t, a)
	runSyncExtras(t, b)
	runSyncExtras(t, b)
	if q := b.pl.Queue(); len(q) != 2 || q[1].SourceKey != "new" || b.settings.CloudLyricOffsets["demo\x00old"] != 900 {
		t.Fatalf("the cloud's old content won: queue=%d offsets=%v", len(q), b.settings.CloudLyricOffsets)
	}
	runSyncExtras(t, peer)
	if q := peer.pl.Queue(); len(q) != 2 || peer.settings.CloudLyricOffsets["demo\x00old"] != 900 {
		t.Fatalf("the edit never reached the peer: queue=%d offsets=%v", len(q), peer.settings.CloudLyricOffsets)
	}

	// 本机没有改动时，重启后照常收下对方的新内容。
	peer.addAllToQueue([]model.Track{syncTestTrack("from-peer")})
	runSyncExtras(t, peer)
	c := restartExtras(t, b)
	runSyncExtras(t, c)
	if q := c.pl.Queue(); len(q) != 3 {
		t.Fatalf("a restart stopped taking the peer's queue: %d", len(q))
	}

	// 换到另一个曲库，旧记录不沿用。
	_, other := round2Cloud(t)
	d := restartExtras(t, c)
	d.privateCloud.device = other
	d.syncCloudExtras(false)
	if s := &d.privateCloud; s.extraLibrary != other.Library || s.extraAfter["queue"] != 0 {
		t.Fatalf("another library continued from the old one: %+v", s.extraAfter)
	}
}

// 服务端恢复了旧备份、版本比本机记录的旧时，不能一直失败，本机内容也不丢。
func TestExtrasFollowServerPutBack(t *testing.T) {
	_, dev := round2Cloud(t)
	a := syncTestApp(t)
	a.privateCloud.device = dev
	a.settings.CloudSyncQueue = true
	a.pl.Restore(player.Session{Queue: []model.Track{syncTestTrack("mine")}, Order: []int{0}})
	a.markCloudExtraDirty("queue")
	runSyncExtras(t, a)
	a.privateCloud.extraAfter["queue"] = 1000
	a.addAllToQueue([]model.Track{syncTestTrack("edit")})
	runSyncExtras(t, a)
	runSyncExtras(t, a)
	if s := &a.privateCloud; len(s.extraErrors) != 0 || s.extraDirty["queue"] || len(a.pl.Queue()) != 2 {
		t.Fatalf("errors=%v dirty=%v queue=%d", s.extraErrors, s.extraDirty, len(a.pl.Queue()))
	}
}

// SYNC-10：一项超限不连累其他项，状态里说得出是哪一项。
func TestOversizedExtraDoesNotHoldBackOthers(t *testing.T) {
	srv, dev := round2Cloud(t)
	a, peer := syncTestApp(t), syncTestApp(t)
	a.privateCloud.device, peer.privateCloud.device = dev, round2bPair(t, srv)
	a.settings.CloudSyncQueue, a.settings.CloudSyncLyricOffset = true, true
	peer.settings.CloudSyncLyricOffset = true
	var queue []model.Track
	var order []int
	for i := range 500 {
		tr := syncTestTrack(fmt.Sprintf("%d-%s", i, strings.Repeat("k", 200)))
		tr.Name = strings.Repeat("歌", 160)
		tr.Album.Name = strings.Repeat("辑", 160)
		queue, order = append(queue, tr), append(order, i)
	}
	a.pl.Restore(player.Session{Queue: queue, Order: order})
	a.settings.CloudLyricOffsets = map[string]int{"demo\x00x": 300}
	a.markCloudExtraDirty("queue")
	a.markCloudExtraDirty("lyric_offset")
	runSyncExtras(t, a)
	runSyncExtras(t, peer)
	if peer.settings.CloudLyricOffsets["demo\x00x"] != 300 {
		t.Fatal("lyric offsets were held back by the queue")
	}
	title, detail, _ := a.cloudSyncStatus()
	if !strings.Contains(title, "播放队列") || strings.Contains(title, "歌词偏移") || detail == "" || !a.privateCloud.extraDirty["queue"] {
		t.Fatalf("status %q %q", title, detail)
	}
	a.pl.Restore(player.Session{Queue: queue[:1], Order: []int{0}})
	a.markCloudExtraDirty("queue")
	runSyncExtras(t, a)
	if title, _, _ := a.cloudSyncStatus(); strings.Contains(title, "播放队列") {
		t.Fatalf("still told after it was synced: %q", title)
	}
}

// SYNC-11：云端合并来的历史排在刚听过的后面，满额时不挤掉本机记录。
func TestMergedHistoryGoesBehindLocal(t *testing.T) {
	h := newAsyncLibHarness(t)
	for _, k := range []string{"earlier", "just-heard"} {
		h.commands <- libraryCommand{kind: "play", id: recentCollection, tracks: []model.Track{syncTestTrack(k)}}
		if r := h.wait(t, 5*time.Second); r.err != nil {
			t.Fatal(r.err)
		}
	}
	h.commands <- libraryCommand{kind: "merge_recent", id: recentCollection, tracks: []model.Track{syncTestTrack("remote"), syncTestTrack("earlier")}}
	r := h.wait(t, 5*time.Second)
	if r.err != nil || len(r.lists) == 0 {
		t.Fatalf("merge: %+v", r)
	}
	var got []string
	for _, tr := range r.lists[0].Tracks {
		got = append(got, tr.SourceKey)
	}
	if strings.Join(got, ",") != "just-heard,earlier,remote" {
		t.Fatalf("history order %v", got)
	}
}

// SYNC-09：播放不重算待传数，收藏才重算。
func TestPlayDoesNotRecountPending(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	commands, done, results := make(chan libraryCommand, 4), make(chan struct{}), make(chan libraryCommand, 16)
	go runLibrary(path, commands, done, func(c libraryCommand, _ []model.Playlist, err error) {
		if err != nil {
			t.Error(err)
		}
		results <- c
	})
	defer func() { close(commands); <-done }()
	send := func(c libraryCommand) int {
		commands <- c
		for {
			select {
			case r := <-results:
				if r.kind == c.kind {
					return r.pendingOut
				}
			case <-time.After(20 * time.Second):
				t.Fatalf("no result of %s", c.kind)
			}
		}
	}
	send(libraryCommand{kind: "load"})
	db, err := library.Open(path)
	repairCheck(t, err)
	defer db.Close()
	// 先同步一次，待传数才有意义。
	_, dev := round2Cloud(t)
	send(libraryCommand{kind: "sync", device: dev, ctx: t.Context()})
	first := send(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{syncTestTrack("one")}})
	raw, _ := json.Marshal(syncTestTrack("two"))
	tr := syncTestTrack("two")
	_, err = db.Exec("INSERT INTO entries(playlist,track_key,track) VALUES(?,?,?)", likedCollection, tr.IdentityKey(), raw)
	repairCheck(t, err)
	if n := send(libraryCommand{kind: "play", id: recentCollection, tracks: []model.Track{syncTestTrack("three")}}); n != first {
		t.Fatalf("playing a song recounted: %d, then %d", first, n)
	}
	if n := send(libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{syncTestTrack("four")}}); n != first+2 {
		t.Fatalf("a like did not recount: %d, then %d", first, n)
	}
}

// SYNC-12：重启后凭据读不出来要说明；从没连过则不提示。
func TestUnreadableDeviceCredentialIsTold(t *testing.T) {
	for _, saved := range []bool{false, true} {
		dir := t.TempDir()
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.setAutoSyncChoice(true)
		a.privateCloud.dataDirOverride = dir
		if saved {
			repairCheck(t, os.WriteFile(filepath.Join(dir, syncclient.LegacyDeviceFile), []byte(`{"broken`), 0o600))
		}
		a.autoRestoreCloudDevice()
		if told := strings.Contains(a.privateCloud.lastError, "重新连接"); told != saved || a.privateCloud.device.Token != "" {
			t.Fatalf("saved=%v error=%q", saved, a.privateCloud.lastError)
		}
	}
}

// PLAY-11：端口被不回应的程序占着，提示占用而不是“未运行”。
func TestBridgePortHeldBySilentService(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer srv.Close()
	defer close(stop)
	u, err := url.Parse(srv.URL)
	repairCheck(t, err)
	st, _, _, detail := probeBridgeHealth(t.Context(), u.Host)
	if st != bridgeWrongService || !strings.Contains(detail, "占用") {
		t.Fatalf("status %v %q", st, detail)
	}
}
