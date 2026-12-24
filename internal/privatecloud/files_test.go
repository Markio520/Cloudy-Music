//go:build !android

package privatecloud

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// R3-SRV-07: a database whose mode cannot be changed is reported, not refused.
func TestFixedFileModeDoesNotStopTheServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	s := startPlain(t, Options{})
	dir := s.dir
	push(t, pairAdmin(t, s), 0, create("一"))
	s.Close()
	db := filepath.Join(dir, "server.sqlite")
	if err := os.Chmod(db, 0666); err != nil {
		t.Fatal(err)
	}
	real := chmodPrivate
	t.Cleanup(func() { chmodPrivate = real })
	chmodPrivate = func(*os.File, os.FileMode) error { return fs.ErrPermission }
	s = startPlain(t, Options{Dir: dir, EnableLogs: true})
	path, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := RestoreServerBackup(dir, path, true); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "logs", "cloudyd.log")
	if text, err := os.ReadFile(log); err != nil || strings.Count(string(text), "WARN server.sqlite") != 1 {
		t.Fatal(string(text), err)
	}
	// Where the mode can be changed it still is.
	chmodPrivate = real
	if err := os.Chmod(db, 0666); err != nil {
		t.Fatal(err)
	}
	startPlain(t, Options{Dir: dir})
	if info, err := os.Stat(db); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode(), err)
	}
}

// R3-SRV-08: a download waits for the one before it instead of failing with a
// bare status code.
func TestDownloadsWaitForEachOther(t *testing.T) {
	s := startPlain(t, Options{MaxPackageWorkers: 1})
	d := pairAdmin(t, s)
	for name, get := range map[string]func(context.Context) error{
		"component": func(ctx context.Context) error {
			_, err := d.BridgeBinary(ctx, strings.Repeat("a", 64))
			return err
		},
		"package": func(ctx context.Context) error { _, err := d.Package(ctx, "missing"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			s.pkgSem <- struct{}{}
			time.AfterFunc(workerWait+time.Second, func() { <-s.pkgSem })
			if err := get(t.Context()); err == nil || errors.Is(err, ErrWorkersBusy) || strings.Contains(err.Error(), "503") {
				t.Fatal("gave up early:", err)
			}
		})
	}
	// It does not wait past the caller's own limit.
	s.pkgSem <- struct{}{}
	defer func() { <-s.pkgSem }()
	ctx, cancel := context.WithTimeout(t.Context(), workerWait+2*busyRetryWait)
	defer cancel()
	if _, err := d.Package(ctx, "missing"); !errors.Is(err, ErrWorkersBusy) || errors.Is(err, ErrAccountBusy) || ctx.Err() != nil {
		t.Fatal(err, ctx.Err())
	}
}

// A gateway that cannot reach the server is not worth waiting for.
func TestGatewayErrorIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer gateway.Close()
	d := Device{Base: gateway.URL, Token: ID(), Library: ID()}
	_, packageErr := d.Package(t.Context(), "missing")
	_, bridgeErr := d.BridgeBinary(t.Context(), strings.Repeat("a", 64))
	if packageErr == nil || errors.Is(packageErr, ErrWorkersBusy) || bridgeErr == nil || errors.Is(bridgeErr, ErrWorkersBusy) || calls.Load() != 2 {
		t.Fatal(packageErr, bridgeErr, calls.Load())
	}
}

func TestListRestorePoints(t *testing.T) {
	dir := t.TempDir()
	for i, name := range []string{"backup-1.sqlite", "pre-restore-1.sqlite", "pre-restore-2.sqlite", "pre-restore-3.sqlite", "pre-restore-4.sqlite", "pre-restore-5.sqlite.partial"} {
		path := filepath.Join(dir, name)
		at := time.Now().Add(time.Duration(i-10) * time.Hour)
		if err := errors.Join(os.WriteFile(path, nil, 0600), os.Chtimes(path, at, at)); err != nil {
			t.Fatal(err)
		}
	}
	list, err := ListRestorePoints(dir)
	if err != nil || len(list) != 3 || filepath.Base(list[0].Path) != "pre-restore-4.sqlite" || filepath.Base(list[2].Path) != "pre-restore-2.sqlite" {
		t.Fatal(list, err)
	}
	if list, err = ListBackups(dir); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
}
