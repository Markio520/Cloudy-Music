package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func TestCloudQueueConfirmationIncludesZero(t *testing.T) {
	a := syncTestApp(t)
	track := syncTestTrack("cue-only")
	a.library.likes.Tracks = []model.Track{track}
	a.pl.Cue([]model.Track{track})
	a.pl.Hold(4200 * time.Millisecond) // Fixture only, with no stream or output.
	for _, ms := range []int64{0, 6800} {
		if !a.confirmRemoteResume(cloud.ProgressExtra{Song: syncclient.ShareSong(track), PositionMS: ms}) || a.pl.Position().Milliseconds() != ms {
			t.Errorf("confirmed position %d, got %v", ms, a.pl.Position())
		}
	}
}

func TestCloudOnlineQueueKeepsPauseUntilConfirmed(t *testing.T) {
	a := syncTestApp(t)
	a.settings.CloudSyncQueue, a.settings.CloudSyncProgress = true, true
	current := syncTestTrack("exact")
	if !a.pl.Restore(player.Session{Queue: []model.Track{current}, Order: []int{0}, Position: 4200}) {
		t.Fatal("seed paused session")
	}
	a.privateCloud.pendingResume = &cloud.ProgressExtra{Song: syncclient.ShareSong(syncTestTrack("old"))}
	song := syncclient.ShareSong(current)
	song.Title = "updated display title"
	for i, ms := range []int64{6800, 0, 4200} {
		a.applyCloudExtrasResult(extrasSyncResult{
			After:    int64(i + 1),
			Queue:    &cloud.QueueExtra{Songs: []cloud.Song{song, song}, Index: 1, PositionMS: ms},
			Progress: &cloud.ProgressExtra{Song: song, PositionMS: ms},
		})
		if s, ok := a.pl.Session(); !ok || len(s.Queue) != 2 || s.At != 1 || s.Position != 4200 || a.pl.Playing() {
			t.Errorf("received position %d altered the local pause or selection", ms)
		}
		p := a.privateCloud.pendingResume
		if ms == 4200 {
			if p != nil {
				t.Error("identical position did not clear stale offer")
			}
		} else if p == nil || p.Song != song || p.PositionMS != ms {
			t.Errorf("missing confirmation for %d", ms)
		}
	}
}

func TestCloudOnlineQueueRequiresExactIdentity(t *testing.T) {
	for _, which := range []string{"different source", "different key", "device placeholder", "own reply"} {
		t.Run(which, func(t *testing.T) {
			a := syncTestApp(t)
			a.settings.CloudSyncQueue, a.settings.CloudSyncProgress = true, true
			tr := syncTestTrack("one")
			if which == "device placeholder" {
				tr.SourceID = "device-file"
			}
			song := syncclient.ShareSong(tr)
			switch which {
			case "different source":
				song.Source = "another"
			case "different key":
				song.Key = "another"
			}
			if !a.pl.Restore(player.Session{Queue: []model.Track{tr}, Order: []int{0}, Position: 4200}) {
				t.Fatal("seed paused session")
			}
			res := extrasSyncResult{After: 1, Queue: &cloud.QueueExtra{Songs: []cloud.Song{song}, Index: 0}, Progress: &cloud.ProgressExtra{Song: song, PositionMS: 6800}}
			if which == "own reply" {
				res.Origin = map[string]syncclient.ExtraOrigin{"queue": {Own: true}, "progress": {Own: true}}
			}
			a.applyCloudExtrasResult(res)
			s, ok := a.pl.Session()
			if !ok || a.pl.Playing() {
				t.Fatal("lost paused session")
			}
			switch which {
			case "own reply":
				if s.Position != 4200 || a.privateCloud.pendingResume != nil {
					t.Fatal("own reply was treated as a remote change")
				}
			case "device placeholder":
				if s.Position != 4200 || !strings.Contains(a.toast, "本机") {
					t.Fatal("placeholder treated as a resolved device file")
				}
			default:
				if s.Position != 0 || a.privateCloud.pendingResume == nil || a.privateCloud.pendingResume.Song != song {
					t.Fatal("position borrowed from a namesake")
				}
			}
		})
	}
}

func TestCloudOnlineQueueLegacyEchoAfterSeek(t *testing.T) {
	// Older servers can echo the uploaded payload without an origin flag.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch cloud.ExtrasBatch
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil || len(batch.Items) != 2 {
			t.Error("expected progress and queue", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for i := range batch.Items {
			batch.After++
			batch.Items[i].Version = batch.After
		}
		json.NewEncoder(w).Encode(batch)
	}))
	defer srv.Close()
	a := syncTestApp(t)
	a.privateCloud.device = cloud.Device{Base: srv.URL, Token: cloud.ID(), Library: cloud.ID()}
	a.settings.CloudSyncQueue, a.settings.CloudSyncProgress = true, true
	queue := []model.Track{syncTestTrack("first"), syncTestTrack("second")}
	if !a.pl.Restore(player.Session{Queue: queue, Order: []int{1, 0}, Shuffle: true, Position: 4200}) {
		t.Fatal("seed paused session")
	}
	a.markCloudExtraDirty("progress")
	a.markCloudExtraDirty("queue")
	replies := make(chan func(), 1)
	a.privateCloud.postOverride = func(f func()) { replies <- f }
	a.syncCloudExtras(false)
	reply := takeCloudReply(t, replies)
	a.pl.Seek(6800 * time.Millisecond)
	reply()
	s, ok := a.pl.Session()
	if !ok || !s.Shuffle || s.Position != 6800 || a.pl.Playing() || a.privateCloud.pendingResume != nil || a.privateCloud.extraAfter["queue"] != 2 {
		t.Fatal("legacy acknowledgement replaced local order or offered the previous position")
	}
}

func TestCloudQueueLostReplyThenFurtherEdit(t *testing.T) {
	srv, dev := round2Cloud(t)
	peer := round2bPair(t, srv)
	a := syncTestApp(t)
	a.privateCloud.device = dev
	a.settings.CloudSyncQueue = true
	if !a.pl.Restore(player.Session{Queue: []model.Track{syncTestTrack("first")}, Order: []int{0}, Position: 4200}) {
		t.Fatal("seed paused session")
	}
	a.markCloudExtraDirty("queue")
	// The server committed, but the client never applied the callback.
	replied := make(chan struct{}, 1)
	a.privateCloud.postOverride = func(func()) { replied <- struct{}{} }
	a.syncCloudExtras(false)
	select {
	case <-replied:
	case <-time.After(4 * time.Second):
		t.Fatal("missing callback")
	}
	original, err := syncclient.ExchangeExtras(t.Context(), peer, 0, nil)
	if err != nil || original.Queue == nil || len(original.Queue.Songs) != 1 {
		t.Fatal("missing first commit")
	}
	a.addAllToQueue([]model.Track{syncTestTrack("second")})
	runSyncExtras(t, a)
	if !a.privateCloud.extraDirty["queue"] || len(a.pl.Queue()) != 2 {
		t.Error("stale acknowledgement consumed later edit")
	}
	runSyncExtras(t, a)
	runSyncExtras(t, a)
	res, err := syncclient.ExchangeExtras(t.Context(), peer, 0, nil)
	if err != nil || res.After != original.After+1 || res.Queue == nil || len(res.Queue.Songs) != 2 || res.Queue.Songs[1].Key != "second" || a.privateCloud.extraDirty["queue"] {
		t.Error("newer queue did not commit exactly once")
	}
}

func TestCloudQueueWindowPreservesSelection(t *testing.T) {
	for _, tc := range []struct {
		name                           string
		size, at, wantCount, wantIndex int
	}{
		{"shuffle", 4, 0, 4, 0},
		{"filtered", 5, 3, 4, 2},
		{"middle", 1200, 640, 500, 249},
		{"tail", 1200, 1199, 500, 499},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, dev := round2Cloud(t)
			a := syncTestApp(t)
			a.privateCloud.device = dev
			a.settings.CloudSyncQueue = true
			queue, order := make([]model.Track, tc.size), make([]int, tc.size)
			for i := range queue {
				queue[i] = syncTestTrack(fmt.Sprintf("song-%d", i))
				order[i] = tc.size - 1 - i
			}
			if tc.name == "filtered" {
				queue[order[0]].SourceKey = "/device/local"
				queue[order[1]] = queue[order[3]]
			}
			if !a.pl.Restore(player.Session{Queue: queue, Order: order, At: tc.at, Shuffle: true, Position: 4200}) {
				t.Fatal("seed paused queue")
			}
			want := queue[order[tc.at]].SourceKey
			a.markCloudExtraDirty("queue")
			runSyncExtras(t, a)
			peer, err := syncclient.ExchangeExtras(t.Context(), round2bPair(t, srv), 0, nil)
			if err != nil || peer.Queue == nil {
				t.Fatalf("no remote queue: %v, %v", err, a.privateCloud.extraErrors)
			}
			q := peer.Queue
			if len(q.Songs) != tc.wantCount || q.Index != tc.wantIndex || q.Songs[q.Index].Key != want || q.PositionMS != 4200 {
				t.Errorf("remote count=%d index=%d selected=%q position=%d, want %d/%d/%q/4200", len(q.Songs), q.Index, q.Songs[q.Index].Key, q.PositionMS, tc.wantCount, tc.wantIndex, want)
			}
			if s, ok := a.pl.Session(); !ok || !s.Shuffle || s.At != tc.at || s.Position != 4200 || len(s.Queue) != tc.size || a.pl.Current().SourceKey != want || a.pl.Playing() {
				t.Error("upload echo replaced local paused queue")
			}
		})
	}
}

func TestCloudQueueInvalidCurrentKeepsPeerAndLocal(t *testing.T) {
	srv, dev := round2Cloud(t)
	a := syncTestApp(t)
	a.privateCloud.device = dev
	a.settings.CloudSyncQueue = true
	if !a.pl.Restore(player.Session{Queue: []model.Track{syncTestTrack("previous")}, Order: []int{0}}) {
		t.Fatal("seed peer")
	}
	runSyncExtras(t, a)
	if !a.pl.Restore(player.Session{Queue: []model.Track{syncTestTrack("/device/local"), syncTestTrack("next")}, Order: []int{0, 1}, Position: 4200}) {
		t.Fatal("seed local")
	}
	a.markCloudExtraDirty("queue")
	runSyncExtras(t, a)
	peer, err := syncclient.ExchangeExtras(t.Context(), round2bPair(t, srv), 0, nil)
	if err != nil || peer.Queue == nil || len(peer.Queue.Songs) != 1 || peer.Queue.Songs[0].Key != "previous" {
		t.Error("invalid selection displaced peer queue")
	}
	if s, ok := a.pl.Session(); !ok || s.Position != 4200 || len(s.Queue) != 2 || a.pl.Playing() || !a.privateCloud.extraDirty["queue"] || a.privateCloud.extraErrors["queue"] == "" {
		t.Error("invalid selection must leave local session and pending edit intact")
	}
}

func TestCloudDeviceFileResumeExactKey(t *testing.T) {
	a := syncTestApp(t)
	file := func(id int64) model.Track {
		path := filepath.Join(t.TempDir(), "同名.wav")
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		return model.Track{ID: id, LocalPath: path, Name: "同名", Duration: 10000}
	}
	wrong, original := file(1), file(2)
	song := syncclient.ShareSong(original)
	a.library.likes.Tracks = []model.Track{{SourceID: song.Source, SourceKey: song.Key, Name: song.Title}, wrong}
	a.library.lists = []model.Playlist{{ID: 7, Tracks: []model.Track{original}}}
	a.confirmRemoteResume(cloud.ProgressExtra{Song: song, PositionMS: 6800})
	if tr := a.pl.Current(); tr == nil || tr.LocalPath != original.LocalPath || tr.ID != original.ID {
		t.Fatal("a same-title file or a cloud placeholder displaced the exact local recording")
	}
}

func TestCloudDeviceFileMissingKeepsSession(t *testing.T) {
	a := syncTestApp(t)
	old := model.Track{ID: 9, SourceID: "demo", SourceKey: "old", Name: "同名", Duration: 10000}
	if !a.pl.Restore(player.Session{Queue: []model.Track{old}, Order: []int{0}, At: 0, Position: 3100}) {
		t.Fatal("seed session")
	}
	missing := model.Track{ID: 3, LocalPath: filepath.Join(t.TempDir(), "absent.wav"), Name: old.Name}
	a.library.likes.Tracks = []model.Track{missing}
	check := func() {
		t.Helper()
		s, ok := a.pl.Session()
		if !ok || len(s.Queue) != 1 || s.Queue[0].ID != old.ID || s.Position != 3100 || a.pl.Playing() {
			t.Fatal("missing file replaced paused playback")
		}
		if !strings.Contains(a.toast, "本机") || strings.Contains(a.toast, missing.LocalPath) {
			t.Fatal("expected a local-file notice without path")
		}
		a.toast = ""
	}
	for _, song := range []cloud.Song{syncclient.ShareSong(missing), {Source: "device-file", Key: "other-device", Title: old.Name}} {
		a.applyRemoteQueue(cloud.QueueExtra{Songs: []cloud.Song{syncclient.ShareSong(old), song}, Index: 1})
		check()
		a.confirmRemoteResume(cloud.ProgressExtra{Song: song, PositionMS: 6800})
		check()
	}
}

func TestCloudDeviceFileQueueWaitsForConfirmation(t *testing.T) {
	a := syncTestApp(t)
	tr := model.Track{ID: 51, Name: "Queue only", LocalPath: filepath.Join(t.TempDir(), "queue.wav"), Duration: 10000}
	if err := os.WriteFile(tr.LocalPath, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if !a.pl.Restore(player.Session{Queue: []model.Track{tr}, Order: []int{0}, At: 0, Position: 3400}) {
		t.Fatal("seed queue")
	}
	song := syncclient.ShareSong(tr)
	a.applyRemoteQueue(cloud.QueueExtra{Songs: []cloud.Song{song, song}, Index: 1, PositionMS: 6800})
	s, ok := a.pl.Session()
	if !ok || s.At != 1 || len(s.Queue) != 2 || s.Queue[0].LocalPath != tr.LocalPath || s.Queue[1].LocalPath != tr.LocalPath || s.Position != 3400 || a.pl.Playing() {
		t.Fatal("remote queue must keep both entries and preserve the local pause position")
	}
}
