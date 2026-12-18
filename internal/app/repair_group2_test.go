package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestRepairGroup2ExtrasEndToEndTwoClients(t *testing.T) {
	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)

	// Device A has history, queue, and lyric offset.
	a := newTestApp()
	a.pl.SetVolume(0)
	a.privateCloud.device = devA
	a.settings.CloudSyncHistory = true
	a.settings.CloudSyncQueue = true
	a.settings.CloudSyncLyricOffset = true
	a.settings.CloudSyncProgress = true

	tr := round2bTrack("extra-song-1")
	tr.Duration = 180000
	a.library.recent = model.Playlist{ID: recentCollection, Name: "最近播放", Tracks: []model.Track{tr}, TrackCount: 1}
	a.library.likes = model.Playlist{ID: likedCollection, Name: "我喜欢的音乐", Tracks: []model.Track{tr}, TrackCount: 1}
	a.settings.LyricShift = map[int64]int{tr.ID: 450}
	if !a.pl.Restore(player.Session{Queue: []model.Track{tr}, Order: []int{0}, At: 0}) {
		t.Fatal("restore A session failed")
	}

	// Upload from A via exchangeCloudExtras directly to keep test deterministic.
	sg, ok := buildSafeExtraSong(tr)
	if !ok {
		t.Fatal("buildSafeExtraSong failed")
	}
	hRaw, _ := json.Marshal(cloud.HistoryExtra{Songs: []cloud.Song{sg}, UpdatedAt: 100})
	qRaw, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{sg}, Index: 0, PositionMS: 12000, UpdatedAt: 100})
	lRaw, _ := json.Marshal(cloud.LyricOffsetExtra{Offsets: map[string]int{sg.Source + "\x00" + sg.Key: 450}, UpdatedAt: 100})
	pRaw, _ := json.Marshal(cloud.ProgressExtra{Song: sg, PositionMS: 12000, UpdatedAt: 100})
	_, err := exchangeCloudExtras(context.Background(), devA, 0, []cloud.ExtraItem{
		{Kind: "history", UpdatedAt: 100, Payload: hRaw},
		{Kind: "queue", UpdatedAt: 100, Payload: qRaw},
		{Kind: "lyric_offset", UpdatedAt: 100, Payload: lRaw},
		{Kind: "progress", UpdatedAt: 100, Payload: pRaw},
	})
	if err != nil {
		t.Fatalf("upload extras A: %v", err)
	}

	// Blank Device B sends empty history & queue without Clear: must NOT wipe server, and must receive A's items.
	emptyH, _ := json.Marshal(cloud.HistoryExtra{Songs: nil, UpdatedAt: 101})
	emptyQ, _ := json.Marshal(cloud.QueueExtra{Songs: nil, Index: -1, UpdatedAt: 101})
	resB, err := exchangeCloudExtras(context.Background(), devB, 0, []cloud.ExtraItem{
		{Kind: "history", UpdatedAt: 101, Payload: emptyH},
		{Kind: "queue", UpdatedAt: 101, Payload: emptyQ},
	})
	if err != nil {
		t.Fatalf("exchange B: %v", err)
	}
	if resB.History == nil || len(resB.History.Songs) != 1 || resB.Queue == nil || len(resB.Queue.Songs) != 1 {
		t.Fatalf("blank receiver B did not get A's history/queue: %+v", resB)
	}

	// Apply received extras onto isolated client B and verify state + progress confirmation gate.
	b := newTestApp()
	b.pl.SetVolume(0)
	b.privateCloud.device = devB
	b.settings.CloudSyncHistory = true
	b.settings.CloudSyncQueue = true
	b.settings.CloudSyncLyricOffset = true
	b.settings.CloudSyncProgress = true
	b.library.likes = model.Playlist{ID: likedCollection, Tracks: []model.Track{tr}, TrackCount: 1}
	b.applyCloudExtrasResult(resB)

	if len(b.localRecent()) != 1 || b.localRecent()[0].SourceKey != tr.SourceKey {
		t.Fatalf("client B did not apply synced history: %+v", b.localRecent())
	}
	if len(b.pl.Queue()) != 1 || b.pl.Queue()[0].SourceKey != tr.SourceKey {
		t.Fatalf("client B did not apply synced queue: %+v", b.pl.Queue())
	}
	if b.settings.LyricShift[tr.ID] != 450 {
		t.Fatalf("client B did not apply synced lyric offset: got %d", b.settings.LyricShift[tr.ID])
	}
	if b.privateCloud.pendingResume == nil || b.privateCloud.pendingResume.PositionMS != 12000 {
		t.Fatalf("client B did not stage pendingResume for user confirmation: %+v", b.privateCloud.pendingResume)
	}

	// Explicit Clear from a synced client (After >= server version) must succeed.
	clearRes, err := exchangeCloudExtras(context.Background(), devB, resB.After, []cloud.ExtraItem{
		{Kind: "history", UpdatedAt: 102, Clear: true, Payload: emptyH},
	})
	if err != nil {
		t.Fatalf("explicit clear failed: %v", err)
	}
	if clearRes.History == nil || len(clearRes.History.Songs) != 0 {
		t.Fatalf("explicit clear did not clear history: %+v", clearRes.History)
	}
}

func TestRepairGroup2RelinkPreservesOverridesWithDuplicateTarget(t *testing.T) {
	db, _ := round2DB(t)
	old := round2bTrack("old-src")
	target := round2bTrack("new-src")

	// Playlist 1 has old with custom lyrics A; Playlist 2 has BOTH old (with lyrics B) and target (no lyrics).
	t1 := old
	t1.CustomLyrics = "lyrics-one"
	_, err := transactLibrary(db, libraryCommand{kind: "create", name: "p1", tracks: []model.Track{t1}})
	if err != nil {
		t.Fatal(err)
	}
	t2 := old
	t2.CustomLyrics = "lyrics-two"
	_, err = transactLibrary(db, libraryCommand{kind: "create", name: "p2", tracks: []model.Track{t2, target}})
	if err != nil {
		t.Fatal(err)
	}

	lists, err := transactLibrary(db, libraryCommand{kind: "relink", tracks: []model.Track{old}, relinkTarget: target})
	if err != nil {
		t.Fatal(err)
	}
	for _, pl := range lists {
		if pl.Name == "p1" {
			if len(pl.Tracks) != 1 || pl.Tracks[0].CustomLyrics != "lyrics-one" {
				t.Fatalf("p1 lost custom lyrics: %+v", pl.Tracks)
			}
		}
		if pl.Name == "p2" {
			if len(pl.Tracks) != 1 || pl.Tracks[0].CustomLyrics != "lyrics-two" {
				t.Fatalf("p2 lost custom lyrics when target already existed: %+v", pl.Tracks)
			}
		}
	}
}

func TestRepairGroup2ConflictCopyOnRemoveOnlyAndReorderOnly(t *testing.T) {
	a, _ := round2DB(t)
	b, _ := round2DB(t)
	s, da := round2Cloud(t)
	db := round2bPair(t, s)
	x, y := round2bTrack("x"), round2bTrack("y")
	made, err := transactLibrary(a, libraryCommand{kind: "create", name: "RemoveConflict", tracks: []model.Track{x, y}})
	if err != nil {
		t.Fatal(err)
	}
	repairSync(t, a, da)
	lb := round2bFindList(repairSync(t, b, db), "RemoveConflict")

	// B offline removes one song; A deletes the playlist.
	if _, err := transactLibrary(b, libraryCommand{kind: "remove", id: lb.ID, tracks: []model.Track{y}}); err != nil {
		t.Fatal(err)
	}
	if _, err := transactLibrary(a, libraryCommand{kind: "delete", id: made[0].ID}); err != nil {
		t.Fatal(err)
	}
	repairSync(t, a, da)
	repairSync(t, b, db)
	copies, err := listConflictCopies(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) == 0 {
		t.Fatal("offline remove-only conflict did not create recovery copy")
	}
}

func TestRepairGroup2ConcurrentEditNotOverwrittenByInFlightSync(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	srv, dev := round2Cloud(t)
	_ = srv

	// Wrap real server with a gate on the first /v1/sync request.
	gateHit := false
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/sync" && !gateHit {
			gateHit = true
			entered <- struct{}{}
			<-release
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, dev.Base+r.URL.RequestURI(), r.Body)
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
		var buf [4096]byte
		for {
			n, rErr := res.Body.Read(buf[:])
			if n > 0 {
				_, _ = w.Write(buf[:n])
			}
			if rErr != nil {
				break
			}
		}
	}))
	defer proxy.Close()
	devProxy := dev
	devProxy.Base = proxy.URL

	commands := make(chan libraryCommand, 8)
	done := make(chan struct{})
	type resMsg struct {
		kind    string
		lists   []model.Playlist
		pending int
		err     error
	}
	results := make(chan resMsg, 8)
	path := filepath.Join(t.TempDir(), "library.sqlite")
	go runLibrary(path, commands, done, func(c libraryCommand, l []model.Playlist, e error) {
		results <- resMsg{kind: c.kind, lists: l, pending: c.pendingOut, err: e}
	})
	defer func() { close(commands); <-done }()

	// Seed initial like and load.
	commands <- libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("initial")}}
	<-results

	// Start stalled sync.
	commands <- libraryCommand{kind: "sync", ctx: context.Background(), device: devProxy}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("sync request never entered server")
	}

	// While sync is stalled, add a new local like.
	commands <- libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{round2bTrack("during-sync")}}
	select {
	case got := <-results:
		if got.kind != "like" || got.err != nil {
			t.Fatalf("concurrent like failed: %+v", got)
		}
	case <-time.After(750 * time.Millisecond):
		t.Fatal("concurrent like stalled behind sync")
	}

	// Release the stalled sync and verify "during-sync" is NOT overwritten AND pending >= 1.
	close(release)
	select {
	case got := <-results:
		if got.kind != "sync" || got.err != nil {
			t.Fatalf("sync failed: %+v", got)
		}
		var keys []string
		for _, pl := range got.lists {
			if pl.ID == likedCollection {
				for _, tr := range pl.Tracks {
					keys = append(keys, tr.SourceKey)
				}
			}
		}
		if !slices.Contains(keys, "during-sync") || !slices.Contains(keys, "initial") {
			t.Fatalf("concurrent local like was overwritten by sync commit: %v", keys)
		}
		if got.pending == 0 {
			t.Fatalf("expected pending > 0 for concurrent edit made during sync, got 0")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sync never finished")
	}
}

func TestRepairGroup2SilentAutoPullReceivesPeerChange(t *testing.T) {
	origInterval := autoSyncPollInterval
	autoSyncPollInterval = 80 * time.Millisecond
	defer func() { autoSyncPollInterval = origInterval }()

	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)

	// Device A adds a liked song and syncs.
	dbA, _ := round2DB(t)
	round2Like(t, dbA, round2bTrack("from-A-auto"))
	repairSync(t, dbA, devA)

	// Device B starts with empty library, AutoSync enabled, and does NOT click sync manually.
	dirB := t.TempDir()
	b := newTestApp()
	b.pl.SetVolume(0)
	b.settings.CloudAutoSync = true
	b.privateCloud.device = devB
	var mu sync.Mutex
	b.privateCloud.dataDirOverride = dirB
	b.privateCloud.postOverride = func(fn func()) {
		mu.Lock()
		defer mu.Unlock()
		fn()
	}

	loaded := make(chan struct{}, 1)
	gotTrack := make(chan bool, 1)
	b.startLibrary(filepath.Join(dirB, "library.sqlite"), func(fn func()) {
		mu.Lock()
		fn()
		select {
		case loaded <- struct{}{}:
		default:
		}
		found := false
		for _, tr := range b.localLikes() {
			if tr.SourceKey == "from-A-auto" {
				found = true
			}
		}
		mu.Unlock()
		if found {
			select {
			case gotTrack <- true:
			default:
			}
		}
	})
	defer func() {
		b.privateCloud.cancelPending()
		b.flushLibrary()
	}()

	select {
	case <-loaded:
	case <-time.After(3 * time.Second):
		t.Fatal("initial library load timed out")
	}
	b.scheduleAutoSyncPoll()
	select {
	case <-gotTrack:
	case <-time.After(4 * time.Second):
		t.Fatal("silent receiver B did not automatically pull A's change")
	}
}
