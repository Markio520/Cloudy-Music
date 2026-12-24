package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// One track with an identity the queue cannot keep must not hold back the
// rest of the batch, nor one odd candidate its track.
func TestOfflineBatchSkipsOddIdentity(t *testing.T) {
	a := testDownloadApp(t)
	a.quitting = true // keep workers from consuming the jobs
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.pl.CustomSources.Store(offlineManager(t, func(http.ResponseWriter, *http.Request) {}))
	track := func(key string, more ...string) model.Track {
		tr := model.Track{ID: 9, Name: key, SourceID: "s", SourceKey: key, Downloadable: true}
		for _, k := range more {
			tr.Candidates = append(tr.Candidates, customsource.Candidate{SourceID: "s", Key: k, Downloadable: true})
		}
		return tr
	}
	n := a.enqueueOffline([]model.Track{track("good"), track("bad?id=1"), track("mixed", "mixed", "x#y"), track("none", "a?b")})
	if n != 2 || len(a.offline) != 2 {
		t.Fatalf("queued %d, jobs %d, toast %q", n, len(a.offline), a.toast)
	}
	if !strings.Contains(a.toast, "2 首") {
		t.Fatalf("toast %q", a.toast)
	}
	data, err := os.ReadFile(a.offlinePath())
	if err != nil {
		t.Fatal(err)
	}
	var records []offlineRecord
	if err := json.Unmarshal(data, &records); err != nil || len(records) != 2 {
		t.Fatalf("saved %d: %v", len(records), err)
	}
	for _, r := range records {
		if !r.valid() || r.Key == "mixed" && len(r.Candidates) != 1 {
			t.Fatalf("saved %+v", r)
		}
	}
}

// A server that keeps the connection open without sending anything gives its
// place in the queue up, and what arrived can be continued.
func TestOfflineStalledServer(t *testing.T) {
	old := offlineStall
	offlineStall = 100 * time.Millisecond
	t.Cleanup(func() { offlineStall = old })
	data := offlineWAV(44100)
	const cut = 16384
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	m := offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/resolve" {
			json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/audio", Size: int64(len(data)), Downloadable: true})
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Write(data[:cut])
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	j := &offlineJob{track: model.Track{ID: 7, Name: "stalled", Downloadable: true}, dir: t.TempDir(), token: strings.Repeat("b", 32)}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := j.run(ctx, m, func(int64, int64) {})
	if err == nil || ctx.Err() != nil {
		t.Fatalf("stall was not noticed: %v", err)
	}
	if cp := j.checkpoint(t.Context()); cp.Offset != cut {
		t.Fatalf("kept %d bytes, want %d", cp.Offset, cut)
	}
}

// A bridge that gets ready and crashes soon after is restarted twice, not
// for ever; one that ran for long starts counting again.
func TestBridgeCrashAfterReadyIsBounded(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.BridgeAutoStart, a.settings.BridgePath, a.settings.BridgeSHA256 = true, "bridge.exe", "00"
	old := bridgeRecoveryDelay
	bridgeRecoveryDelay = time.Hour // this test plays the restarts itself
	t.Cleanup(func() { bridgeRecoveryDelay = old })
	b := &a.bridge
	a.managedBridgeReady("1", "1")
	for i := range bridgeMaxRecoveries {
		a.managedBridgeExited()
		if !b.recovering {
			t.Fatalf("exit %d was not recovered: %q", i+1, b.detail)
		}
		a.managedBridgeReady("1", "1")
	}
	a.managedBridgeExited()
	if b.recovering || !strings.Contains(b.detail, "自动恢复已停止") {
		t.Fatalf("still restarting: %v %q", b.recovering, b.detail)
	}
	a.managedBridgeReady("1", "1")
	b.recoveries = bridgeMaxRecoveries
	b.readyAt = time.Now().Add(-bridgeStableRun)
	a.managedBridgeExited()
	if !b.recovering || b.recoveries != 1 {
		t.Fatalf("exit after a long run: recovering %v, recoveries %d", b.recovering, b.recoveries)
	}
}

// An update whose download stops moving ends with an error, to be retried;
// one that is unpacking takes the time it needs.
func TestUpdateInstallStall(t *testing.T) {
	const stall = 80 * time.Millisecond
	var got int64
	err := installWatched(stall, func(n, _ int64) { got = n }, func(ctx context.Context, progress func(int64, int64)) error {
		progress(5, 10)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return nil
		}
	})
	if !errors.Is(err, context.Canceled) || got != 5 {
		t.Fatalf("stalled download: %v, progress %d", err, got)
	}
	err = installWatched(stall, func(int64, int64) {}, func(ctx context.Context, progress func(int64, int64)) error {
		progress(5, 10)
		progress(10, 10)
		time.Sleep(3 * stall)
		return ctx.Err()
	})
	if err != nil {
		t.Fatalf("interrupted while installing: %v", err)
	}
}

// A watcher whose drive went away leaves its place to a new one.
func TestLostLibraryWatchIsForgotten(t *testing.T) {
	a := newTestApp()
	stops := 0
	a.lib.watchers = map[string]func(){"gone": func() { stops++ }, "kept": func() { t.Error("stopped another watcher") }}
	a.dropLibraryWatch("gone")
	a.dropLibraryWatch("gone")
	if stops != 1 || a.lib.watchers["gone"] != nil || a.lib.watchers["kept"] == nil {
		t.Fatalf("stops %d, watchers %d", stops, len(a.lib.watchers))
	}
}
