package app

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestRepairExtrasIdleNoOverwriteAllKinds(t *testing.T) {
	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)
	ctx := context.Background()

	mkSong := func(key string) cloud.Song {
		tr := round2bTrack(key)
		tr.Duration = 180000
		s, ok := buildSafeExtraSong(tr)
		if !ok {
			t.Fatal("buildSafeExtraSong failed")
		}
		return s
	}

	sOld := mkSong("old-all")
	sNew := mkSong("new-all")

	// A publishes v1 for all 4 kinds.
	hOld, _ := json.Marshal(cloud.HistoryExtra{Songs: []cloud.Song{sOld}, UpdatedAt: 100})
	qOld, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{sOld}, Index: 0, UpdatedAt: 100})
	lOld, _ := json.Marshal(cloud.LyricOffsetExtra{Offsets: map[string]int{sOld.Source + "\x00" + sOld.Key: 250}, UpdatedAt: 100})
	pOld, _ := json.Marshal(cloud.ProgressExtra{Song: sOld, PositionMS: 10000, UpdatedAt: 100})
	r1, err := exchangeCloudExtras(ctx, devA, 0, []cloud.ExtraItem{
		{Kind: "history", Payload: hOld},
		{Kind: "queue", Payload: qOld},
		{Kind: "lyric_offset", Payload: lOld},
		{Kind: "progress", Payload: pOld},
	})
	if err != nil {
		t.Fatalf("publish v1: %v", err)
	}

	// B pulls v1 and applies it locally.
	b := newTestApp()
	b.pl.SetVolume(0)
	b.privateCloud.device = devB
	b.settings.CloudSyncHistory = true
	b.settings.CloudSyncQueue = true
	b.settings.CloudSyncLyricOffset = true
	b.settings.CloudSyncProgress = true
	var mu sync.Mutex
	doneB := make(chan struct{}, 4)
	b.privateCloud.postOverride = func(fn func()) {
		mu.Lock()
		fn()
		mu.Unlock()
		select {
		case doneB <- struct{}{}:
		default:
		}
	}

	b.syncCloudExtras(false)
	select {
	case <-doneB:
	case <-time.After(3 * time.Second):
		t.Fatal("B initial pull timed out")
	}

	// A publishes v2 for all 4 kinds.
	hNew, _ := json.Marshal(cloud.HistoryExtra{Songs: []cloud.Song{sNew}, UpdatedAt: 200})
	qNew, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{sNew}, Index: 0, UpdatedAt: 200})
	lNew, _ := json.Marshal(cloud.LyricOffsetExtra{Offsets: map[string]int{sNew.Source + "\x00" + sNew.Key: -300}, UpdatedAt: 200})
	pNew, _ := json.Marshal(cloud.ProgressExtra{Song: sNew, PositionMS: 45000, UpdatedAt: 200})
	r2, err := exchangeCloudExtras(ctx, devA, r1.After, []cloud.ExtraItem{
		{Kind: "history", Payload: hNew},
		{Kind: "queue", Payload: qNew},
		{Kind: "lyric_offset", Payload: lNew},
		{Kind: "progress", Payload: pNew},
	})
	if err != nil {
		t.Fatalf("publish v2: %v", err)
	}

	// Idle B syncs again without editing: must NOT overwrite server AND must pull v2!
	b.syncCloudExtras(false)
	select {
	case <-doneB:
	case <-time.After(3 * time.Second):
		t.Fatal("B second sync timed out")
	}

	// Verify server still holds v2 (no spurious v3 echo bump!).
	got, err := exchangeCloudExtras(ctx, devA, 0, nil)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.After != r2.After {
		t.Fatalf("idle B bumped server extras version from %d to %d", r2.After, got.After)
	}
	if got.History == nil || len(got.History.Songs) != 1 || got.History.Songs[0].Key != "new-all" {
		t.Fatalf("server history overwritten: %+v", got.History)
	}
	if got.Queue == nil || len(got.Queue.Songs) != 1 || got.Queue.Songs[0].Key != "new-all" {
		t.Fatalf("server queue overwritten: %+v", got.Queue)
	}
	if got.LyricOffset == nil || got.LyricOffset.Offsets[sNew.Source+"\x00"+sNew.Key] != -300 {
		t.Fatalf("server lyric_offset overwritten: %+v", got.LyricOffset)
	}
	if got.Progress == nil || got.Progress.Song.Key != "new-all" {
		t.Fatalf("server progress overwritten: %+v", got.Progress)
	}

	// Verify B received and applied v2 locally.
	mu.Lock()
	defer mu.Unlock()
	if len(b.pl.Queue()) != 1 || b.pl.Queue()[0].SourceKey != "new-all" {
		t.Fatalf("B did not apply v2 queue: %+v", b.pl.Queue())
	}
	if len(b.localRecent()) != 1 || b.localRecent()[0].SourceKey != "new-all" {
		t.Fatalf("B did not apply v2 history: %+v", b.localRecent())
	}
	if b.settings.CloudLyricOffsets[sNew.Source+"\x00"+sNew.Key] != -300 {
		t.Fatalf("B did not apply v2 lyric_offset: %+v", b.settings.CloudLyricOffsets)
	}
}

func TestRepairExtrasExplicitClearPropagatesToPeer(t *testing.T) {
	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)
	ctx := context.Background()

	tr := round2bTrack("clear-me")
	tr.Duration = 120000
	sg, _ := buildSafeExtraSong(tr)

	// A uploads queue and history.
	hRaw, _ := json.Marshal(cloud.HistoryExtra{Songs: []cloud.Song{sg}, UpdatedAt: 100})
	qRaw, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{sg}, Index: 0, UpdatedAt: 100})
	r1, err := exchangeCloudExtras(ctx, devA, 0, []cloud.ExtraItem{
		{Kind: "history", Payload: hRaw},
		{Kind: "queue", Payload: qRaw},
	})
	if err != nil {
		t.Fatal(err)
	}

	// B pulls and applies both.
	b := newTestApp()
	b.pl.SetVolume(0)
	b.privateCloud.device = devB
	b.settings.CloudSyncHistory = true
	b.settings.CloudSyncQueue = true
	b.applyCloudExtrasResult(r1)
	b.privateCloud.extrasAfter = r1.After
	if len(b.pl.Queue()) != 1 || len(b.localRecent()) != 1 {
		t.Fatal("B did not apply initial queue/history")
	}

	// B explicitly clears queue and history locally and marks dirty.
	b.pl.Clear()
	b.library.recent.Tracks = nil
	b.library.recent.TrackCount = 0
	b.markCloudExtraDirty("queue")
	b.markCloudExtraDirty("history")

	done := make(chan struct{}, 2)
	b.privateCloud.postOverride = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}
	b.syncCloudExtras(false)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("B clear sync timed out")
	}

	// A reads back and applies: both queue and history must now be empty!
	got, err := exchangeCloudExtras(ctx, devA, r1.After, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Queue == nil || len(got.Queue.Songs) != 0 || got.History == nil || len(got.History.Songs) != 0 {
		t.Fatalf("explicit clear did not propagate: queue=%+v history=%+v", got.Queue, got.History)
	}
	a := newTestApp()
	a.pl.SetVolume(0)
	a.settings.CloudSyncHistory = true
	a.settings.CloudSyncQueue = true
	a.pl.Restore(player.Session{Queue: []model.Track{tr}, Order: []int{0}, At: 0})
	a.library.recent = model.Playlist{ID: recentCollection, Tracks: []model.Track{tr}, TrackCount: 1}
	a.applyCloudExtrasResult(got)
	if len(a.pl.Queue()) != 0 || len(a.localRecent()) != 0 {
		t.Fatalf("peer A did not apply remote clear: queue=%d recent=%d", len(a.pl.Queue()), len(a.localRecent()))
	}
}

func TestRepairExtrasServerRejectsStaleNonEmptyOverwrite(t *testing.T) {
	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)
	ctx := context.Background()

	s1, _ := buildSafeExtraSong(round2bTrack("v1-song"))
	s2, _ := buildSafeExtraSong(round2bTrack("v2-song"))
	q1, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{s1}, Index: 0, UpdatedAt: 100})
	q2, _ := json.Marshal(cloud.QueueExtra{Songs: []cloud.Song{s2}, Index: 0, UpdatedAt: 200})

	r1, err := exchangeCloudExtras(ctx, devA, 0, []cloud.ExtraItem{{Kind: "queue", Payload: q1}})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := exchangeCloudExtras(ctx, devA, r1.After, []cloud.ExtraItem{{Kind: "queue", Payload: q2}})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate an OLD client B sending stale q1 with After=r1.After (< r2.After).
	// Server OCC must ignore the stale overwrite and return v2-song.
	resB, err := exchangeCloudExtras(ctx, devB, r1.After, []cloud.ExtraItem{{Kind: "queue", Payload: q1}})
	if err != nil {
		t.Fatal(err)
	}
	if resB.Queue == nil || len(resB.Queue.Songs) != 1 || resB.Queue.Songs[0].Key != "v2-song" || resB.After != r2.After {
		t.Fatalf("stale old client overwrote server v2: resB=%+v", resB)
	}
}
