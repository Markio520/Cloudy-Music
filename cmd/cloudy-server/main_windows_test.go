package main

import (
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The background entry point is also used at sign-in. Never touch the Run key
// or use an installed profile during this regression.
func TestBackgroundEntry(t *testing.T) {
	app := os.Getenv("CLOUDY_SERVER_TEST_MANAGER")
	if app == "" {
		t.Skip("set CLOUDY_SERVER_TEST_MANAGER to the built manager")
	}
	dir := filepath.Join(t.TempDir(), "开机启动 测试")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	if e = os.WriteFile(filepath.Join(dir, "manager.json"), fmt.Appendf(nil, `{"Port":"%d"}`, port), 0600); e != nil {
		t.Fatal(e)
	}
	var first string
	defer func() {
		if ok, e := privatecloud.CallLocalShutdown(dir); !ok || e != nil {
			t.Error("shutdown", e)
			return
		}
		for range 100 {
			if _, e = os.Stat(filepath.Join(dir, "control.json")); os.IsNotExist(e) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Error("daemon still active")
	}()
	for range 2 {
		cmd := exec.CommandContext(t.Context(), app, "-background", "-dir", dir)
		if e = cmd.Run(); e != nil {
			t.Fatal(e)
		}
		st, ok, e := privatecloud.CallLocalStatus(dir)
		if !ok || e != nil || st.Library == "" || st.AdminAddr != "" {
			t.Fatal("background service unavailable or unexpected web listener", e)
		}
		if first != "" && first != st.Library {
			t.Fatal("library changed")
		}
		first = st.Library
	}
}
