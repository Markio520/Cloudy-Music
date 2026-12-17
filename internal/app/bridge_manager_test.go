package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
