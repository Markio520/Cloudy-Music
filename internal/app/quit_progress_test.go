package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestQuitProgressDeadline(t *testing.T) {
	received := make(chan cloud.ExtrasBatch, 1)
	cancelled := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch cloud.ExtrasBatch
		if r.URL.Path != "/v1/extras" || json.NewDecoder(r.Body).Decode(&batch) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- batch
		// Accept the upload, but never send a response before the deadline.
		select {
		case <-r.Context().Done():
			cancelled <- struct{}{}
		case <-time.After(3 * time.Second):
			w.WriteHeader(http.StatusGatewayTimeout)
		}
	}))
	defer srv.Close()

	a := newTestApp()
	a.settings.CloudSyncProgress, a.settings.CloudSyncQueue = true, true
	a.pl.Cue([]model.Track{syncTestTrack("last-song")})
	a.pl.Hold(12 * time.Second)
	a.markCloudExtraDirty("queue")
	s := &a.privateCloud
	s.device = cloud.Device{Base: srv.URL, Token: cloud.ID(), Library: cloud.ID()}
	s.extraAfter = map[string]int64{"progress": 37, "queue": 2}
	old, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.extrasCancel = cancel
	var posted atomic.Bool
	s.postOverride = func(func()) { posted.Store(true) }

	start := time.Now()
	a.flushCloudProgressOnQuit(300 * time.Millisecond)
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("exit blocked for %v", elapsed)
	}
	if old.Err() == nil {
		t.Fatal("previous sync still running")
	}
	select {
	case batch := <-received:
		if batch.After != 37 || len(batch.Items) != 1 || batch.Items[0].Kind != "progress" {
			t.Fatalf("unexpected exit upload: %+v", batch)
		}
		var progress cloud.ProgressExtra
		if err := json.Unmarshal(batch.Items[0].Payload, &progress); err != nil || progress.Song.Key != "last-song" || progress.PositionMS != 12000 {
			t.Fatalf("unexpected progress: %+v, %v", progress, err)
		}
	case <-time.After(time.Second):
		t.Fatal("no progress request reached the server")
	}
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("exit left a live HTTP request")
	}
	if posted.Load() {
		t.Fatal("exit sync posted to the closing window")
	}
}

func TestQuitProgressHonorsOptOutAndAuthorization(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = json.NewEncoder(w).Encode(cloud.ExtrasBatch{After: 1})
	}))
	defer srv.Close()
	a := newTestApp()
	a.pl.Cue([]model.Track{syncTestTrack("private-song")})
	s := &a.privateCloud
	s.device = cloud.Device{Base: srv.URL, Token: cloud.ID(), Library: cloud.ID()}
	a.settings.CloudSyncProgress = false
	a.flushCloudProgressOnQuit(time.Second)
	a.settings.CloudSyncProgress = true
	for _, field := range []*bool{&s.pendingBind, &s.libraryMismatch, &s.revoked} {
		*field = true
		a.flushCloudProgressOnQuit(time.Second)
		*field = false
	}
	if requests.Load() != 0 {
		t.Fatal("unauthorized progress upload on exit")
	}

	// Identical progress must not overwrite a newer device's position.
	_, hash := a.pendingCloudProgress(1)
	if hash == "" {
		t.Fatal("expected an uploadable track")
	}
	s.extraSyncedHash = map[string]string{"progress": hash}
	a.flushCloudProgressOnQuit(time.Second)
	if requests.Load() != 0 {
		t.Fatal("resent unchanged progress")
	}
	a.pl.Hold(5 * time.Second)
	a.flushCloudProgressOnQuit(time.Second)
	if requests.Load() != 1 {
		t.Fatalf("expected one changed progress upload, got %d", requests.Load())
	}
}
