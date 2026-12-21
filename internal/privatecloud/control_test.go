//go:build !android

package privatecloud

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalControlInProcessBackupAndAuth(t *testing.T) {
	dir := t.TempDir()
	srv, err := StartWithOptions(Options{
		Dir:                dir,
		Addr:               "127.0.0.1:0",
		BackupKeep:         5,
		EnableLocalControl: true,
	})
	if err != nil {
		t.Fatalf("StartWithOptions: %v", err)
	}
	defer srv.Close()

	// Pair one device so devices/status/revoke can be verified over local control.
	link, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(context.Background(), link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Exchange(context.Background(), Batch{
		After: 0,
		Changes: []Change{{
			ID:   ID(),
			Kind: "add",
			List: "likes",
			Song: Song{Source: "s", Key: "k1", Title: "Song 1"},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	// Unauthenticated request to local control endpoint must be rejected with 401.
	desc, ok := readControlDescriptor(dir)
	if !ok {
		t.Fatal("missing control.json")
	}
	req, _ := http.NewRequest(http.MethodPost, "http://"+desc.Addr+"/control/backup", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without control token, got %d", res.StatusCode)
	}

	// Authenticated in-process backup via local control channel.
	snapPath, handled, err := CallLocalBackup(dir, 5)
	if err != nil || !handled || snapPath == "" {
		t.Fatalf("CallLocalBackup: path=%q handled=%t err=%v", snapPath, handled, err)
	}
	info, err := VerifyBackup(snapPath)
	if err != nil || info.Changes != 1 || info.Devices != 1 {
		t.Fatalf("VerifyBackup failed: info=%+v err=%v", info, err)
	}

	// Status & devices over local control.
	st, handled, err := CallLocalStatus(dir)
	if err != nil || !handled || st.Devices != 1 || st.Backups < 1 {
		t.Fatalf("CallLocalStatus: st=%+v handled=%t err=%v", st, handled, err)
	}
	devs, handled, err := CallLocalDevices(dir)
	if err != nil || !handled || len(devs) != 1 {
		t.Fatalf("CallLocalDevices: devs=%v handled=%t err=%v", devs, handled, err)
	}

	// Revoke via local control and verify device is rejected.
	if handled, err := CallLocalRevoke(dir, devs[0]); err != nil || !handled {
		t.Fatalf("CallLocalRevoke: handled=%t err=%v", handled, err)
	}
	if _, err := dev.Exchange(context.Background(), Batch{After: 0}); err == nil {
		t.Fatal("revoked device still accepted")
	}

	// Graceful shutdown signal over local control.
	if handled, err := CallLocalShutdown(dir); err != nil || !handled {
		t.Fatalf("CallLocalShutdown: handled=%t err=%v", handled, err)
	}
	select {
	case <-srv.ShutdownCh():
	case <-time.After(2 * time.Second):
		t.Fatal("ShutdownCh was not closed after CallLocalShutdown")
	}

	// After Close(), control.json is removed and CallLocalBackup reports offline (handled=false).
	srv.Close()
	if _, err := os.Stat(filepath.Join(dir, controlFileName)); !os.IsNotExist(err) {
		t.Fatalf("control.json not removed on Close: %v", err)
	}
	if _, handled, err := CallLocalBackup(dir, 5); handled || err != nil {
		t.Fatalf("expected offline fallback after Close, got handled=%t err=%v", handled, err)
	}
}

func TestAdminDefaultOffAndLoopbackOnly(t *testing.T) {
	dir := t.TempDir()
	srv, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	if srv.admin != nil {
		srv.Close()
		t.Fatal("admin server must be disabled by default")
	}
	srv.Close()

	// Non-loopback admin listen must be rejected.
	_, err = StartWithOptions(Options{
		Dir:               t.TempDir(),
		Addr:              "127.0.0.1:0",
		AdminAddr:         "0.0.0.0:19764",
		AdminPasswordHash: HashAdminPassword("secret"),
	})
	if err == nil {
		t.Fatal("non-loopback admin listen address was accepted")
	}
}

func TestLocalControlShutdownAcknowledged(t *testing.T) {
	for range 10 {
		dir := t.TempDir()
		srv, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			select {
			case <-srv.ShutdownCh():
			case <-time.After(3 * time.Second):
			}
			srv.Close()
		}()
		ok, err := CallLocalShutdown(dir)
		<-done
		if err != nil || !ok {
			t.Fatal("unacknowledged shutdown", err)
		}
	}
}

func TestShutdownOrderingReleasesLockBeforeRemovingControlFile(t *testing.T) {
	dir := t.TempDir()
	srv, err := StartWithOptions(Options{
		Dir:                dir,
		Addr:               "127.0.0.1:0",
		BackupInterval:     15 * time.Millisecond,
		BackupKeep:         3,
		EnableLocalControl: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctrlPath := filepath.Join(dir, controlFileName)
	if _, err := os.Stat(ctrlPath); err != nil {
		srv.Close()
		t.Fatalf("missing control.json: %v", err)
	}
	// Let at least one background backup tick overlap or run.
	time.Sleep(40 * time.Millisecond)

	// Wait concurrently for control.json to vanish, then immediately start a new server on the same dir.
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		srv.Close()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ctrlPath); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("control.json not removed before timeout")
		}
		time.Sleep(time.Millisecond)
	}
	// Because control.json is only removed AFTER s.dirLock, s.db, and listeners are closed,
	// starting a replacement Server immediately must succeed without lock contention.
	srv2, err := StartWithOptions(Options{
		Dir:                dir,
		Addr:               "127.0.0.1:0",
		EnableLocalControl: true,
	})
	if err != nil {
		t.Fatalf("restart immediately after control.json removal failed: %v", err)
	}
	srv2.Close()
	<-closed
}

func TestCallLocalBackupLargeResponseAndStatusLineAndEscapedError(t *testing.T) {
	const tok = "test-control-token"
	// Case 1: Path response larger than old 2048 B buffer (fits in 8192 B).
	longPath := `C:\` + strings.Repeat("a", 2500) + `\backup.sqlite`
	tsOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Cloudy-Control-Token") != tok {
			w.WriteHeader(401)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"path": longPath})
	}))
	defer tsOK.Close()

	dir1 := t.TempDir()
	rawDesc, _ := json.Marshal(controlDescriptor{Addr: strings.TrimPrefix(tsOK.URL, "http://"), Token: tok, PID: os.Getpid()})
	if err := os.WriteFile(filepath.Join(dir1, controlFileName), rawDesc, 0600); err != nil {
		t.Fatal(err)
	}
	gotPath, handled, err := CallLocalBackup(dir1, 5)
	if err != nil || !handled || gotPath != longPath {
		t.Fatalf("CallLocalBackup long path: pathLen=%d handled=%t err=%v", len(gotPath), handled, err)
	}

	// Case 2: Non-200 status with misleading " 200 " inside a header + escaped JSON error string.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var reqBuf [1024]byte
		_, _ = conn.Read(reqBuf[:])
		body := `{"error":"disk \"full\" at C:\\data\u0026bak"}`
		_, _ = conn.Write([]byte("HTTP/1.0 500 Internal Server Error\r\nX-Fake: status 200 ok\r\nContent-Type: application/json\r\n\r\n" + body))
	}()

	dir2 := t.TempDir()
	rawDesc2, _ := json.Marshal(controlDescriptor{Addr: ln.Addr().String(), Token: tok, PID: os.Getpid()})
	if err := os.WriteFile(filepath.Join(dir2, controlFileName), rawDesc2, 0600); err != nil {
		t.Fatal(err)
	}
	_, handled, err = CallLocalBackup(dir2, 5)
	if !handled || err == nil || err.Error() != `disk "full" at C:\data&bak` {
		t.Fatalf("expected unescaped error on non-200 status line, got handled=%t err=%v", handled, err)
	}
}
