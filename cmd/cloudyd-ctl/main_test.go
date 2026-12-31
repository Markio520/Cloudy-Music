package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExtractAndUnescapeJSON(t *testing.T) {
	if got := unescapeJSON(`D:\\云#%\u0026备份\\a.sqlite`); got != `D:\云#%&备份\a.sqlite` {
		t.Fatalf("escaped backup path: %q", got)
	}
	raw := `{"path":"C:\\Users\\test\\backup-20261218.sqlite","ok":true}`
	got := unescapeJSON(extractJSONString(raw, `"path":"`))
	want := `C:\Users\test\backup-20261218.sqlite`
	if got != want {
		t.Fatalf("want %q, got %q", want, got)
	}
	ctrl := `{"addr":"127.0.0.1:54321","token":"abcdef123456","pid":1234}`
	if a := extractJSONString(ctrl, `"addr":"`); a != "127.0.0.1:54321" {
		t.Fatalf("bad addr: %q", a)
	}
	if tok := extractJSONString(ctrl, `"token":"`); tok != "abcdef123456" {
		t.Fatalf("bad token: %q", tok)
	}
}

func TestPostControlLargeResponseNoChunking(t *testing.T) {
	const token = "test-control-token"
	// > 4 KiB payload exceeds net/http's 2 KiB auto-flush threshold where HTTP/1.1 switches to chunked encoding.
	want := `{"devices":["` + strings.Repeat("a", 6000) + `"]}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 1 || r.ProtoMinor != 0 {
			w.WriteHeader(http.StatusHTTPVersionNotSupported)
			return
		}
		if r.Header.Get("X-Cloudy-Control-Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(want))
	}))
	defer ts.Close()

	addr := strings.TrimPrefix(ts.URL, "http://")
	got, err := postControl(addr, token, "/control/devices", "")
	if err != nil {
		t.Fatalf("postControl failed: %v", err)
	}
	if got != want {
		t.Fatalf("response mismatch (len=%d want=%d): prefix=%q", len(got), len(want), got[:min(40, len(got))])
	}
}

func TestCtlValidHex64WaitRemovalAndStatusLine(t *testing.T) {
	if !validHex64(strings.Repeat("0123456789abcdef", 4)) {
		t.Fatal("valid 64-hex rejected")
	}
	for _, bad := range []string{"", "short", strings.Repeat("A", 64), strings.Repeat("z", 64)} {
		if validHex64(bad) {
			t.Fatalf("invalid 64-hex accepted: %q", bad)
		}
	}
	dir := t.TempDir()
	ctrl := filepath.Join(dir, controlFileName)
	if err := os.WriteFile(ctrl, []byte(`{"addr":"127.0.0.1:1","token":"t","pid":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if waitControlRemoval(dir, 80*time.Millisecond) {
		t.Fatal("expected timeout false when control.json remains")
	}
	_ = os.Remove(ctrl)
	if !waitControlRemoval(dir, 200*time.Millisecond) {
		t.Fatal("expected true when control.json is absent")
	}

	// Non-200 status line must fail even if a response header contains " 200 ".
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
		var buf [1024]byte
		_, _ = conn.Read(buf[:])
		_, _ = conn.Write([]byte("HTTP/1.0 500 Error\r\nX-Fake: 200 ok\r\n\r\n{\"error\":\"boom\"}"))
	}()
	if _, err := postControl(ln.Addr().String(), "tok", "/control/status", ""); err == nil || err.Error() != "boom" {
		t.Fatalf("expected boom error on non-200 status line, got %v", err)
	}
}

func TestCtlRenameDevice(t *testing.T) {
	const token = "ctl-rename-token"
	hash := strings.Repeat("b", 64)
	var gotPath, gotBody string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Cloudy-Control-Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotPath = r.URL.Path
		var buf [4096]byte
		n, _ := r.Body.Read(buf[:])
		gotBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts.Close()

	dir := t.TempDir()
	addr := strings.TrimPrefix(ts.URL, "http://")
	if err := os.WriteFile(filepath.Join(dir, controlFileName), []byte(`{"addr":"`+addr+`","token":"`+token+`","pid":1}`), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr strings.Builder
	// Validation failures return exit code 2.
	for _, badArgs := range [][]string{
		{"-dir", dir, "-rename-device", "short", "-device-name", "客厅"},
		{"-dir", dir, "-rename-device", hash},
		{"-dir", dir, "-device-name", "缺少哈希"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := runCtl(badArgs, &stdout, &stderr); code != 2 {
			t.Fatalf("args %v: expected exit 2, got %d (stderr=%q)", badArgs, code, stderr.String())
		}
	}

	// Valid rename with special JSON characters.
	stdout.Reset()
	stderr.Reset()
	code := runCtl([]string{"-dir", dir, "-rename-device", hash, "-device-name", `书房 "A"\PC`}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runCtl rename-device failed: code=%d stderr=%q", code, stderr.String())
	}
	if gotPath != "/control/rename-device" {
		t.Fatalf("unexpected endpoint %q", gotPath)
	}
	wantBody := `{"hash":"` + hash + `","name":"书房 \"A\"\\PC"}`
	if gotBody != wantBody {
		t.Fatalf("body=%q, want %q", gotBody, wantBody)
	}
	if !strings.Contains(stdout.String(), "设备名称已更新") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}
