package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/serverbundle"
)

func TestServerExportAndLaunchRejectLinks(t *testing.T) {
	for _, name := range []string{serverProgram, "cloudyd.exe", serverbundle.Manifest} {
		t.Run(name, func(t *testing.T) {
			dir := syntheticDeployment(t)
			path := filepath.Join(dir, name)
			copy := filepath.Join(t.TempDir(), "same-bytes")
			if e := os.Rename(path, copy); e != nil {
				t.Fatal(e)
			}
			if e := os.Link(copy, path); e != nil {
				t.Fatal(e)
			}
			assertBundleRejected(t, dir)
		})
	}
}

func TestServerExportPinsVerifiedFiles(t *testing.T) {
	dir := syntheticDeployment(t)
	err := serverbundle.WithVerified(dir, func() error {
		for _, name := range serverbundle.FileNames() {
			path := filepath.Join(dir, name)
			if f, e := os.OpenFile(path, os.O_WRONLY, 0); e == nil {
				f.Close()
				t.Fatal("write permitted", name)
			}
			if e := os.Rename(path, path+".old"); e == nil {
				t.Fatal("rename permitted", name)
			}
		}
		if e := os.Rename(dir, dir+".old"); e == nil {
			t.Fatal("directory replacement permitted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, serverProgram)); err != nil {
		t.Fatal("handle leak", err)
	}
}

func init() { runExportedServer = runExportedWindowsServer }

func runExportedWindowsServer(t *testing.T, out string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	data := filepath.Join(t.TempDir(), "独立 云数据")
	cmd := exec.CommandContext(ctx, filepath.Join(out, "cloudyd.exe"), "-dir", data, "-listen", "127.0.0.1:0")
	cmd.Dir = out
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := serverbundle.WithVerified(out, cmd.Start); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { defer close(done); done <- cmd.Wait() }()
	defer func() { cancel(); <-done }()
	for {
		status, ok, err := cloud.CallLocalStatus(data)
		if ok && err == nil {
			if status.Library == "" || status.Devices != 0 || status.Revision != 0 || status.AdminAddr != "" {
				t.Fatal("unexpected server state")
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("exported server startup timed out")
		case err := <-done:
			t.Fatal("unexpected server exit", err)
		case <-time.After(75 * time.Millisecond):
		}
	}
	if ok, err := cloud.CallLocalShutdown(data); !ok || err != nil {
		t.Fatal("shutdown failed", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	t.Log("exported Windows service started on isolated loopback with empty library, no admin listener, and clean shutdown")
}
