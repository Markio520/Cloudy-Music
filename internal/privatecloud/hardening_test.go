//go:build !android

package privatecloud

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAdmitSyncConcurrentBufferCap(t *testing.T) {
	s := startPlain(t, Options{MaxSyncWorkers: 2})
	d := pairAdmin(t, s)

	// Fill all syncReadSem slots with slow uploads that never finish their body.
	slots := cap(s.syncReadSem)
	if slots != 2 {
		t.Fatalf("expected syncReadSem cap=2, got %d", slots)
	}
	cancels := make([]context.CancelFunc, 0, slots)
	writers := make([]*io.PipeWriter, 0, slots)
	doneCh := make(chan struct{}, slots)

	for range slots {
		pr, pw := io.Pipe()
		ctx, cancel := context.WithCancel(t.Context())
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Base+"/v1/sync", pr)
		if err != nil {
			t.Fatal(err)
		}
		req.ContentLength = 1024
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+d.Token)
		cancels = append(cancels, cancel)
		writers = append(writers, pw)
		go func() {
			defer func() { doneCh <- struct{}{} }()
			if res, err := http.DefaultClient.Do(req); err == nil {
				res.Body.Close()
			}
		}()
		_, _ = pw.Write([]byte(`{"After":`))
	}
	defer func() {
		for _, c := range cancels {
			c()
		}
		for _, w := range writers {
			_ = w.Close()
		}
		for range slots {
			<-doneCh
		}
	}()

	// Wait until all syncReadSem slots are occupied.
	deadline := time.Now().Add(2 * time.Second)
	for len(s.syncReadSem) < slots && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(s.syncReadSem) != slots {
		t.Fatalf("expected %d occupied syncReadSem slots, got %d", slots, len(s.syncReadSem))
	}

	// Next request must fail fast (when its context expires) with 503 Retry-After
	// without reading/buffering its body.
	bodyRead := false
	reqCtx, reqCancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer reqCancel()
	req := httptest.NewRequest(http.MethodPost, "/v1/sync", io.NopCloser(readerFunc(func(p []byte) (int, error) {
		bodyRead = true
		return 0, io.EOF
	}))).WithContext(reqCtx)
	req.Header.Set("Authorization", "Bearer "+d.Token)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when syncReadSem is full, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 503")
	}
	if bodyRead {
		t.Fatal("expected request body NOT to be read when syncReadSem is full")
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestHealthzNonBlockingDuringActiveBackup(t *testing.T) {
	s := startPlain(t, Options{})
	d := pairAdmin(t, s)
	push(t, d, 0, create("热备健康检查歌单"))

	enteredCopy := make(chan struct{})
	releaseCopy := make(chan struct{})
	backupDone := make(chan error, 1)

	go func() {
		_, err := s.backupWithRetentionMode(3, func(dst io.Writer, src io.Reader, buf []byte) (int64, error) {
			close(enteredCopy)
			<-releaseCopy
			return io.CopyBuffer(dst, src, buf)
		}, false)
		backupDone <- err
	}()

	select {
	case <-enteredCopy:
	case <-time.After(3 * time.Second):
		t.Fatal("backup did not enter copy phase in time")
	}

	// While backup holds s.dbRW.Lock(), /healthz must answer immediately without blocking.
	start := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Base+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		close(releaseCopy)
		t.Fatalf("/healthz blocked or failed during active backup: %v", err)
	}
	defer res.Body.Close()
	elapsed := time.Since(start)
	if res.StatusCode != http.StatusOK {
		close(releaseCopy)
		t.Fatalf("expected 200 OK during backup, got %d", res.StatusCode)
	}
	var payload map[string]string
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		close(releaseCopy)
		t.Fatal(err)
	}
	if payload["status"] != "ok" || payload["backup"] != "active" {
		close(releaseCopy)
		t.Fatalf("unexpected /healthz payload during backup: %+v", payload)
	}
	if elapsed > 300*time.Millisecond {
		close(releaseCopy)
		t.Fatalf("/healthz took too long during backup: %v", elapsed)
	}

	close(releaseCopy)
	if err := <-backupDone; err != nil {
		t.Fatalf("backup failed: %v", err)
	}
	if s.backupActive.Load() {
		t.Fatal("backupActive remained true after backup finished")
	}
}

func TestReadStateFingerprintStreamingAndDeviceNames(t *testing.T) {
	s := startPlain(t, Options{})
	d := pairAdmin(t, s)
	hash := tokenHash(d.Token)

	if err := s.RenameDevice(hash, "初始设备名"); err != nil {
		t.Fatal(err)
	}
	bak1, err := s.BackupWithRetention(3)
	if err != nil {
		t.Fatal(err)
	}

	s.dbRW.RLock()
	fp1, err := readStateFingerprint(s.db, "main")
	s.dbRW.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	if fp1.DeviceNamesCount != 1 || len(fp1.DeviceNamesDigest) != 64 {
		t.Fatalf("expected streaming sha256 digest for device_names, got count=%d digest=%q", fp1.DeviceNamesCount, fp1.DeviceNamesDigest)
	}
	if len(fp1.UsersDigest) != 64 || len(fp1.DevicesDigest) != 64 {
		t.Fatalf("expected streaming sha256 digests, got users=%q devices=%q", fp1.UsersDigest, fp1.DevicesDigest)
	}

	// Renaming the device must change DeviceNamesDigest and cause snapshot mismatch against bak1.
	if err := s.RenameDevice(hash, "更新后设备名"); err != nil {
		t.Fatal(err)
	}
	s.dbRW.RLock()
	fp2, err := readStateFingerprint(s.db, "main")
	s.dbRW.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	if fp2.DeviceNamesDigest == fp1.DeviceNamesDigest {
		t.Fatal("DeviceNamesDigest did not change after RenameDevice")
	}
	if err := verifyBackupSnapshot(bak1, fp2); err == nil {
		t.Fatal("expected verifyBackupSnapshot to detect stale device_names")
	}
}

func TestFaultLogAndAdminSubmittedCapsAndTimeouts(t *testing.T) {
	// 1. faultLog cap + 1-minute eviction.
	var fl faultLog
	now := time.Now()
	for i := range faultLogMaxEntries {
		if !fl.allow(strings.Repeat("x", 1)+string(rune('a'+i%26))+ID()[:8], now) {
			t.Fatalf("entry %d should be allowed", i)
		}
	}
	if fl.allow("/overflow", now) {
		t.Fatal("expected faultLog to reject entry beyond hard cap")
	}
	// After 1 minute, stale entries are evicted and new ones are accepted.
	if !fl.allow("/after-evict", now.Add(time.Minute+time.Second)) {
		t.Fatal("expected faultLog to evict expired entries")
	}
	if len(fl.last) != 1 {
		t.Fatalf("expected 1 entry after eviction, got %d", len(fl.last))
	}

	// 2. adminServer.firstSubmit validates validID and enforces cap.
	dir := t.TempDir()
	pass := ID()
	s, err := StartWithOptions(Options{
		Dir:               dir,
		Addr:              "127.0.0.1:0",
		AdminAddr:         "127.0.0.1:0",
		AdminPasswordHash: HashAdminPassword(pass),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if s.http.ReadHeaderTimeout <= 0 {
		t.Fatal("Server.http.ReadHeaderTimeout not set")
	}
	if s.admin.httpSrv.ReadHeaderTimeout <= 0 {
		t.Fatal("adminServer.httpSrv.ReadHeaderTimeout not set")
	}

	makeFormReq := func(once string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/admin/space", bytes.NewBufferString(url.Values{"once": {once}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_ = r.ParseForm()
		return r
	}
	if s.admin.firstSubmit(makeFormReq("not-a-valid-id")) {
		t.Fatal("expected firstSubmit to reject invalid once token")
	}
	for range maxAdminSubmitted + 10 {
		if !s.admin.firstSubmit(makeFormReq(ID())) {
			t.Fatal("valid fresh once token rejected")
		}
	}
	s.admin.mu.Lock()
	n := len(s.admin.submitted)
	s.admin.mu.Unlock()
	if n > maxAdminSubmitted {
		t.Fatalf("admin.submitted exceeded cap: got %d > %d", n, maxAdminSubmitted)
	}
}
