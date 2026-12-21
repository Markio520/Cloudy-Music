package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

func TestRound5BridgeProbeStatesAndBinaryValidation(t *testing.T) {
	// 1. Stopped port reports bridgeStopped.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	ln.Close()

	st, _, _, _ := probeBridgeHealth(t.Context(), closedAddr)
	if st != bridgeStopped {
		t.Fatalf("expected bridgeStopped, got %v", st)
	}

	// 2. Non-bridge HTTP service on the port reports bridgeWrongService.
	wrong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("other service"))
	}))
	defer wrong.Close()
	wrongAddr := strings.TrimPrefix(wrong.URL, "http://")
	st, _, _, detail := probeBridgeHealth(t.Context(), wrongAddr)
	if st != bridgeWrongService || !strings.Contains(detail, "占用") {
		t.Fatalf("expected bridgeWrongService with conflict detail, got st=%v detail=%q", st, detail)
	}

	// 3. Valid bridge response identifies component, version, and protocol.
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Cloudy-Bridge", "cloudy-sources-bridge")
		w.Header().Set("X-Cloudy-Bridge-Version", "1.2.0")
		w.Header().Set("X-Cloudy-Bridge-Protocol", "http-v1")
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path == "/bridge-info" {
			_, _ = w.Write([]byte(`{"component":"cloudy-sources-bridge","version":"1.2.0","protocol":"http-v1"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer good.Close()
	goodAddr := strings.TrimPrefix(good.URL, "http://")
	st, ver, proto, _ := probeBridgeHealth(t.Context(), goodAddr)
	if st != bridgeRunningExternal || ver != "1.2.0" || proto != "http-v1" {
		t.Fatalf("expected verified external bridge, got st=%v ver=%q proto=%q", st, ver, proto)
	}

	// 4. Non-loopback bridge address is rejected.
	st, _, _, _ = probeBridgeHealth(t.Context(), "192.0.2.1:18100")
	if st != bridgeError {
		t.Fatalf("expected bridgeError for non-loopback address, got %v", st)
	}

	// 5. Binary verification checks regular file & computes stable SHA-256.
	if _, err := verifyBridgeBinary(t.TempDir()); err == nil {
		t.Fatal("expected directory to be rejected by verifyBridgeBinary")
	}
	bin := filepath.Join(t.TempDir(), "bridge.exe")
	if err := os.WriteFile(bin, []byte("MZ-dummy-bridge"), 0600); err != nil {
		t.Fatal(err)
	}
	h1, err := verifyBridgeBinary(bin)
	if err != nil || len(h1) != 64 {
		t.Fatalf("verifyBridgeBinary failed: h=%q err=%v", h1, err)
	}
	h2, err := verifyBridgeBinary(bin)
	if err != nil || h1 != h2 {
		t.Fatalf("inconsistent hash: %q vs %q", h1, h2)
	}
}

func TestRound5StopManagedBridgeDoesNotKillExternal(t *testing.T) {
	a := newTestApp()
	// External bridge (proc == nil) must never be killed.
	a.bridge.status = bridgeRunningExternal
	a.stopManagedBridge()
	if a.bridge.proc != nil && (a.bridge.proc.cmd != nil || a.bridge.proc.pid != 0) {
		t.Fatal("unexpected managed state")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_ = ctx
}

func TestManagedBridgeExitRecovery(t *testing.T) {
	a := newTestApp()
	a.bridge.status = bridgeRunningManaged
	a.bridge.gen = 7
	posts := make(chan func(), 1)
	a.bridge.post = func(fn func()) { posts <- fn }
	p := a.bridge.ensureProc()
	cmd := exec.Command("cmd", "/c", "exit 0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	p.mu.Lock()
	p.cmd, p.pid, p.done = cmd, cmd.Process.Pid, done
	p.run++
	run, pid := p.run, p.pid
	p.mu.Unlock()
	// A status probe bumps gen without replacing the managed process; the
	// exit must still be reported.
	a.bridge.gen++
	a.watchManagedBridge(a.bridge.gen-1, p, run, pid, done)
	fn := wait(t, posts, "bridge exit")
	fn()
	if a.bridge.status != bridgeStopped || !strings.Contains(a.bridge.detail, "退出") {
		t.Fatalf("status=%v detail=%q", a.bridge.status, a.bridge.detail)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != nil || p.pid != 0 || p.done != nil {
		t.Fatalf("stale process handle: cmd=%v pid=%d done=%v", p.cmd, p.pid, p.done)
	}
}

func TestStopManagedBridgeAfterExit(t *testing.T) {
	a := newTestApp()
	a.bridge.status = bridgeRunningManaged
	p := a.bridge.ensureProc()
	cmd := exec.Command("cmd", "/c", "exit 0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	<-done
	p.mu.Lock()
	p.cmd, p.pid, p.done = cmd, cmd.Process.Pid, done
	p.run++
	p.mu.Unlock()
	a.stopManagedBridge()
	if a.bridge.status != bridgeStopped {
		t.Fatalf("status=%v", a.bridge.status)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != nil || p.pid != 0 || p.done != nil {
		t.Fatalf("process handle not cleared: cmd=%v pid=%d done=%v", p.cmd, p.pid, p.done)
	}
}

func TestBridgeCappedBufferStopFlagsAndProtocolRecheck(t *testing.T) {
	// 1. cappedBuffer bounds memory strictly at 8 KiB under concurrent writes.
	cb := newCappedBuffer(8 << 10)
	var wg sync.WaitGroup
	chunk := []byte(strings.Repeat("x", 1024))
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 32 {
				_, _ = cb.Write(chunk)
			}
		}()
	}
	wg.Wait()
	if cb.Len() != 8<<10 {
		t.Fatalf("expected cappedBuffer Len=%d, got %d", 8<<10, cb.Len())
	}

	// 2. stopManagedBridge cancels opCancel and resets checking/starting.
	a := newTestApp()
	ctx, cancel := context.WithCancel(context.Background())
	a.bridge.opCancel = cancel
	a.bridge.checking = true
	a.bridge.starting = true
	a.stopManagedBridge()
	if a.bridge.checking || a.bridge.starting {
		t.Fatalf("stopManagedBridge did not reset checking=%v starting=%v", a.bridge.checking, a.bridge.starting)
	}
	if ctx.Err() == nil {
		t.Fatal("stopManagedBridge did not cancel opCancel")
	}

	// 3. probeBridgeHealth re-checks protocol version returned by /bridge-info.
	badInfoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.Header().Set("X-Cloudy-Bridge", "cloudy-sources-bridge")
			w.Header().Set("X-Cloudy-Bridge-Version", "2.0.0")
			w.WriteHeader(http.StatusNoContent)
		case "/bridge-info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"component":"cloudy-sources-bridge","version":"2.0.0","protocol":"http-v2"}`))
		}
	}))
	defer badInfoSrv.Close()
	addr := strings.TrimPrefix(badInfoSrv.URL, "http://")
	st, _, proto, _ := probeBridgeHealth(t.Context(), addr)
	if st != bridgeWrongService || proto != "http-v2" {
		t.Fatalf("expected bridgeWrongService for /bridge-info http-v2, got st=%v proto=%q", st, proto)
	}

	// 4. bridgeTargetAddr prioritizes enabled loopback source over disabled source.
	a.sources.config = customsource.Config{
		Enabled: true,
		Sources: []customsource.SourceConfig{
			{Name: "disabled", Enabled: false, Endpoint: "http://127.0.0.1:18101/resolve"},
			{Name: "enabled", Enabled: true, Endpoint: "http://127.0.0.1:18102/resolve"},
		},
	}
	if got := a.bridgeTargetAddr(); got != "127.0.0.1:18102" {
		t.Fatalf("expected enabled bridge addr 127.0.0.1:18102, got %q", got)
	}

	// 5. bridgeComponentFileName appends .exe ONLY for Windows.
	if got := bridgeComponentFileName(bridgecomponent.Preview{Manifest: bridgecomponent.Manifest{Component: "cloudy-sources-bridge", Version: "1.0.0", OS: "linux", Arch: "amd64"}}); strings.HasSuffix(got, ".exe") {
		t.Fatalf("non-Windows bridge filename must not end with .exe: %q", got)
	}
	if got := bridgeComponentFileName(bridgecomponent.Preview{Manifest: bridgecomponent.Manifest{Component: "cloudy-sources-bridge", Version: "1.0.0", OS: "windows", Arch: "amd64"}}); !strings.HasSuffix(got, ".exe") {
		t.Fatalf("Windows bridge filename must end with .exe: %q", got)
	}
}
