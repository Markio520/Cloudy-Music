package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func syncTestTrack(k string) model.Track {
	tr := round2bTrack(k)
	tr.Name = k
	tr.Duration = 180000
	return tr
}

func syncTestApp(t *testing.T) *app {
	t.Helper()
	a := editTestApp()
	a.pl.SetVolume(0)
	a.pl.Independent = true
	path := filepath.Join(t.TempDir(), "session.json")
	old := sessionPath
	sessionPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { sessionPath = old })
	return a
}

func runSyncExtras(t *testing.T, a *app) {
	t.Helper()
	done := make(chan func(), 1)
	a.privateCloud.postOverride = func(fn func()) { done <- fn }
	a.syncCloudExtras(false)
	select {
	case fn := <-done:
		fn()
	case <-time.After(4 * time.Second):
		t.Fatal("syncCloudExtras timed out")
	}
}

func TestQueueRealUserActionsAndSilentPeerProtection(t *testing.T) {
	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)
	ctx := context.Background()

	a := syncTestApp(t)
	a.privateCloud.device = devA
	a.settings.CloudSyncQueue = true

	b := syncTestApp(t)
	b.privateCloud.device = devB
	b.settings.CloudSyncQueue = true

	// Seed peer B with one song via playList (real user action), then pause B so it is idle to receive remote updates.
	t1 := syncTestTrack("song-one")
	t2 := syncTestTrack("song-two")
	t3 := syncTestTrack("song-three")
	b.playList([]model.Track{t1}, false)
	if b.pl.Playing() {
		b.pl.TogglePlay()
	}
	runSyncExtras(t, b)

	// Silent device A with startup-restored old local track must NOT overwrite server!
	oldLocal := syncTestTrack("old-local")
	a.pl.Restore(player.Session{Queue: []model.Track{oldLocal}, Order: []int{0}, At: 0})
	runSyncExtras(t, a)
	if q := a.pl.Queue(); len(q) != 1 || q[0].SourceKey != t1.SourceKey {
		t.Fatalf("device A should have pulled remote song-one, got %+v", q)
	}

	// 1. Real addAllToQueue on A -> syncs to B.
	a.addAllToQueue([]model.Track{t2})
	if len(a.pl.Queue()) != 2 {
		t.Fatalf("expected 2 tracks after addAllToQueue, got %d", len(a.pl.Queue()))
	}
	runSyncExtras(t, a)
	runSyncExtras(t, b)
	if len(b.pl.Queue()) != 2 {
		t.Fatalf("peer B did not receive addAllToQueue: got %d", len(b.pl.Queue()))
	}

	// 2. Real playNext on A -> syncs 3 tracks to B.
	a.playNext([]model.Track{t3})
	if len(a.pl.Queue()) != 3 {
		t.Fatalf("expected 3 tracks after playNext, got %d", len(a.pl.Queue()))
	}
	runSyncExtras(t, a)
	runSyncExtras(t, b)
	if len(b.pl.Queue()) != 3 {
		t.Fatalf("peer B did not receive playNext: got %d", len(b.pl.Queue()))
	}

	// 3. Real remove from queue via queueTakeOut + settleQueueTakeOut -> syncs 2 tracks to B.
	a.queueTakeOut = append(a.queueTakeOut, queueSlot{key: player.QueueIdentity(&t2), index: 1})
	a.settleQueueTakeOut()
	if len(a.pl.Queue()) != 2 {
		t.Fatalf("expected 2 tracks after remove, got %d", len(a.pl.Queue()))
	}
	runSyncExtras(t, a)
	runSyncExtras(t, b)
	if len(b.pl.Queue()) != 2 {
		t.Fatalf("peer B did not receive queue remove: got %d", len(b.pl.Queue()))
	}

	// 4. Real UI clear ("播放队列" -> "停止并清空队列") -> propagates explicit clear to B.
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	for _, label := range []string{"播放队列", "停止并清空队列", "确认清空"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		tt.Advance(time.Second)
	}
	if len(a.pl.Queue()) != 0 {
		t.Fatalf("expected empty queue after UI clear, got %d", len(a.pl.Queue()))
	}
	runSyncExtras(t, a)
	got, err := exchangeCloudExtras(ctx, devB, 0, nil)
	if err != nil || got.Queue == nil || len(got.Queue.Songs) != 0 {
		t.Fatalf("peer did not see explicit UI clear: got=%+v err=%v", got.Queue, err)
	}
	runSyncExtras(t, b)
	if len(b.pl.Queue()) != 0 {
		t.Fatalf("peer B local queue not cleared: got %d", len(b.pl.Queue()))
	}
}

func TestQueueInFlightReplyDoesNotOverwriteNewerLocalEdit(t *testing.T) {
	srv, devA := round2Cloud(t)
	devPeer := round2bPair(t, srv)
	ctx := context.Background()

	t1 := syncTestTrack("base-song")
	t2 := syncTestTrack("inflight-added")
	s1, _ := buildSafeExtraSong(t1)
	raw, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{s1}, Index: 0})
	if _, err := exchangeCloudExtras(ctx, devPeer, 0, []cloud.ExtraItem{{Kind: "queue", Payload: raw}}); err != nil {
		t.Fatal(err)
	}

	a := syncTestApp(t)
	a.privateCloud.device = devA
	a.settings.CloudSyncQueue = true
	runSyncExtras(t, a)
	if len(a.pl.Queue()) != 1 {
		t.Fatalf("expected 1 track after initial sync, got %d", len(a.pl.Queue()))
	}

	// Start a sync, capture its UI callback before running it.
	pending := make(chan func(), 1)
	a.privateCloud.postOverride = func(fn func()) { pending <- fn }
	a.syncCloudExtras(false)
	var staleCallback func()
	select {
	case staleCallback = <-pending:
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for in-flight sync")
	}

	// User performs a real addAllToQueue BEFORE the stale reply is delivered on UI thread.
	a.addAllToQueue([]model.Track{t2})
	if len(a.pl.Queue()) != 2 {
		t.Fatalf("expected 2 local tracks, got %d", len(a.pl.Queue()))
	}

	// Now deliver the stale reply: it MUST NOT wipe the newer local edit or clear extraDirty["queue"].
	staleCallback()
	if len(a.pl.Queue()) != 2 {
		t.Fatalf("stale reply overwrote newer local edit: len=%d", len(a.pl.Queue()))
	}
	if !a.privateCloud.extraDirty["queue"] {
		t.Fatal("stale reply cleared extraDirty for newer local edit")
	}

	// Next sync uploads the 2-track queue to peer.
	runSyncExtras(t, a)
	got, err := exchangeCloudExtras(ctx, devPeer, 0, nil)
	if err != nil || got.Queue == nil || len(got.Queue.Songs) != 2 {
		t.Fatalf("peer did not receive newer edit after stale reply: got=%+v err=%v", got.Queue, err)
	}
}

func TestPerKindEnableLaterReenableAndDisabledInFlight(t *testing.T) {
	srv, devA := round2Cloud(t)
	devPeer := round2bPair(t, srv)
	ctx := context.Background()

	t1 := syncTestTrack("remote-one")
	t2 := syncTestTrack("remote-two")
	s1, _ := buildSafeExtraSong(t1)
	s2, _ := buildSafeExtraSong(t2)

	hRaw, _ := json.Marshal(cloud.HistoryExtra{Songs: []cloud.Song{s1}})
	qRaw, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{s1}, Index: 0})
	pRaw, _ := json.Marshal(cloud.ProgressExtra{Song: s1, PositionMS: 45000})
	lRaw, _ := json.Marshal(cloud.LyricOffsetExtra{Offsets: map[string]int{s1.Source + "\x00" + s1.Key: 350}})

	if _, err := exchangeCloudExtras(ctx, devPeer, 0, []cloud.ExtraItem{
		{Kind: "history", Payload: hRaw},
		{Kind: "queue", Payload: qRaw},
		{Kind: "progress", Payload: pRaw},
		{Kind: "lyric_offset", Payload: lRaw},
	}); err != nil {
		t.Fatal(err)
	}

	a := syncTestApp(t)
	a.privateCloud.device = devA
	// Start with ONLY history enabled.
	a.settings.CloudSyncHistory = true
	a.settings.CloudSyncQueue = false
	a.settings.CloudSyncProgress = false
	a.settings.CloudSyncLyricOffset = false
	runSyncExtras(t, a)

	if len(a.localRecent()) != 1 {
		t.Fatalf("expected 1 history item, got %d", len(a.localRecent()))
	}
	if len(a.pl.Queue()) != 0 || a.privateCloud.pendingResume != nil || len(a.settings.CloudLyricOffsets) != 0 {
		t.Fatal("disabled extra kinds should not have been applied")
	}

	// Put stale local queue data before enabling queue: enabling later must pull remote, not push stale local.
	staleLocal := syncTestTrack("stale-local")
	a.pl.Restore(player.Session{Queue: []model.Track{staleLocal}, Order: []int{0}, At: 0})

	// Now enable queue, progress, and lyric_offset later.
	a.settings.CloudSyncQueue = true
	a.settings.CloudSyncProgress = true
	a.settings.CloudSyncLyricOffset = true
	runSyncExtras(t, a)

	if q := a.pl.Queue(); len(q) != 1 || q[0].SourceKey != s1.Key {
		t.Fatalf("enable-later queue did not pull remote state: got %+v", q)
	}
	// Progress must require user confirmation via pendingResume (not auto-jump).
	if a.privateCloud.pendingResume == nil || a.privateCloud.pendingResume.PositionMS != 45000 {
		t.Fatalf("enable-later progress missing pendingResume confirmation: %+v", a.privateCloud.pendingResume)
	}
	if a.settings.CloudLyricOffsets[s1.Source+"\x00"+s1.Key] != 350 {
		t.Fatalf("enable-later lyric_offset missing: %+v", a.settings.CloudLyricOffsets)
	}

	// Disable queue while a sync is in flight after peer updates queue to [s1, s2].
	qRaw2, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{s1, s2}, Index: 1})
	curPeer, err := exchangeCloudExtras(ctx, devPeer, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exchangeCloudExtras(ctx, devPeer, curPeer.After, []cloud.ExtraItem{{Kind: "queue", Payload: qRaw2}}); err != nil {
		t.Fatal(err)
	}

	pending := make(chan func(), 1)
	a.privateCloud.postOverride = func(fn func()) { pending <- fn }
	a.syncCloudExtras(false)
	var delayedCb func()
	select {
	case delayedCb = <-pending:
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for delayed sync")
	}
	// User turns OFF queue sync before delayed response arrives.
	a.settings.CloudSyncQueue = false
	a.onCloudExtraToggle("queue", false)
	delayedCb()
	if len(a.pl.Queue()) != 1 {
		t.Fatalf("delayed response applied queue after toggle was turned off: len=%d", len(a.pl.Queue()))
	}

	// Re-enable queue sync: must pull the 2-song remote queue!
	a.settings.CloudSyncQueue = true
	runSyncExtras(t, a)
	if len(a.pl.Queue()) != 2 {
		t.Fatalf("re-enabled queue sync missed remote update: len=%d", len(a.pl.Queue()))
	}

	// Simulate library switch (resetExtrasState) and verify fresh pull still works cleanly.
	a.privateCloud.resetExtrasState()
	a.pl.Clear()
	runSyncExtras(t, a)
	if len(a.pl.Queue()) != 2 {
		t.Fatalf("after library switch reset, fresh pull failed: len=%d", len(a.pl.Queue()))
	}
}

// Catching up history must preserve deferred queue edits unless the peer actually changed the queue.
func TestQueueCatchUpRespectsItemVersion(t *testing.T) {
	for _, op := range []string{"append", "clear", "newer-peer"} {
		t.Run(op, func(t *testing.T) {
			srv, dev := round2Cloud(t)
			a, peer := syncTestApp(t), syncTestApp(t)
			a.privateCloud.device, peer.privateCloud.device = dev, round2bPair(t, srv)
			a.settings.CloudSyncQueue, peer.settings.CloudSyncQueue = true, true
			peer.pl.Restore(player.Session{Queue: []model.Track{syncTestTrack("base")}, Order: []int{0}, At: 0})
			runSyncExtras(t, peer)
			runSyncExtras(t, a)
			if len(a.pl.Queue()) != 1 {
				t.Fatal("missing base queue")
			}
			want := "local"
			if op == "clear" {
				a.pl.Clear()
				a.markCloudExtraDirty("queue")
			} else {
				a.addAllToQueue([]model.Track{syncTestTrack(want)})
			}
			if op == "newer-peer" {
				want = "peer"
				peer.addAllToQueue([]model.Track{syncTestTrack(want)})
				runSyncExtras(t, peer)
			}
			a.settings.CloudSyncHistory = true
			runSyncExtras(t, a)
			if a.privateCloud.extraDirty["queue"] != (op != "newer-peer") {
				t.Fatal("incorrect pending edit after catch-up")
			}
			runSyncExtras(t, a)
			runSyncExtras(t, peer)
			for _, client := range []*app{a, peer} {
				q := client.pl.Queue()
				if op == "clear" {
					if len(q) != 0 {
						t.Fatal("clear was reverted")
					}
				} else if len(q) != 2 || q[1].SourceKey != syncTestTrack(want).SourceKey {
					t.Fatalf("queue did not converge on %s", want)
				}
			}
		})
	}
}
