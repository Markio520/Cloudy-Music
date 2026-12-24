//go:build !android

package privatecloud

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// CORE-02: a sender that never finishes its body, known or unknown, must not
// keep other devices from syncing.
func TestSlowBodyDoesNotBlockSync(t *testing.T) {
	s := startPlain(t, Options{MaxSyncWorkers: 1})
	d := pairAdmin(t, s)
	for _, token := range []string{ID(), d.Token} {
		r, w := io.Pipe()
		ctx, cancel := context.WithCancel(t.Context())
		req, _ := http.NewRequestWithContext(ctx, "POST", s.Base+"/v1/sync", r)
		req.ContentLength = 1000
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		done := make(chan struct{})
		go func() {
			defer close(done)
			if res, err := http.DefaultClient.Do(req); err == nil {
				res.Body.Close()
			}
		}()
		go w.Write([]byte(`{"After":`))
		time.Sleep(300 * time.Millisecond)
		fast, stop := context.WithTimeout(t.Context(), 4*time.Second)
		if _, err := d.Exchange(fast, Batch{}); err != nil {
			t.Errorf("sync blocked by an unfinished request: %v", err)
		}
		stop()
		cancel()
		w.Close()
		<-done
	}
	if res := rawPost(t, s, "/v1/sync", d.Token, `{"x":"`+strings.Repeat("a", 2<<20)+`"}`); res.StatusCode != 400 {
		t.Fatal("oversized body", res.StatusCode)
	}
	if res := rawPost(t, s, "/v1/sync", ID(), `{}`); res.StatusCode != 401 {
		t.Fatal("unknown device", res.StatusCode)
	}
}

// CORE-02/CORE-15: a busy server answers in time, and a download does not
// block lists.
func TestBusyWorkersAnswer503(t *testing.T) {
	s := startPlain(t, Options{MaxSyncWorkers: 1, MaxPackageWorkers: 1})
	d := pairAdmin(t, s)
	s.pkgSem <- struct{}{}
	if _, err := d.PackageInfos(t.Context()); err != nil {
		t.Fatalf("list waits for a download: %v", err)
	}
	if _, err := d.Packages(t.Context()); err != nil {
		t.Fatalf("list waits for a download: %v", err)
	}
	<-s.pkgSem
	s.syncSem <- struct{}{}
	start := time.Now()
	res := rawPost(t, s, "/v1/sync", d.Token, `{}`)
	if res.StatusCode != 503 || res.Header.Get("Retry-After") == "" || time.Since(start) > 10*time.Second {
		t.Fatal("busy reply", res.StatusCode, time.Since(start))
	}
	<-s.syncSem
	push(t, d, 0, create("之后正常"))
}

// CORE-09/CORE-10: a cursor ahead of the server is a conflict, while other
// failures are recorded once without revealing content.
func TestSyncErrorsAreDistinctAndLogged(t *testing.T) {
	s := startPlain(t, Options{EnableLogs: true})
	d := pairAdmin(t, s)
	if _, err := d.Exchange(t.Context(), Batch{After: 5}); !errors.Is(err, ErrCursorRollback) {
		t.Fatalf("cursor ahead of server: %v", err)
	}
	if _, _, err := d.ExchangeOrder(t.Context(), OrderBatch{After: 5}); !errors.Is(err, ErrCursorRollback) {
		t.Fatalf("order cursor ahead of server: %v", err)
	}
	if _, _, err := d.ExchangeExtras(t.Context(), ExtrasBatch{After: 5}); !errors.Is(err, ErrCursorRollback) {
		t.Fatalf("extras cursor ahead of server: %v", err)
	}
	if _, err := s.db.Exec("ALTER TABLE changes RENAME TO changes_gone"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := d.Exchange(t.Context(), Batch{Changes: []Change{create("不得写入日志的名称")}}); err == nil {
			t.Fatal("broken database accepted")
		}
	}
	raw, err := os.ReadFile(filepath.Join(s.dir, "logs", "cloudyd.log"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), "status=500"); n != 1 {
		t.Fatalf("want one record of repeated failures, got %d: %s", n, raw)
	}
	if strings.Contains(string(raw), "不得写入日志") || strings.Contains(string(raw), d.Token) || !strings.Contains(string(raw), "no such table") {
		t.Fatalf("log content: %s", raw)
	}
}

// CORE-04: the schedule survives restarts.
func TestBackupScheduleCountsFromNewestSnapshot(t *testing.T) {
	s := startPlain(t, Options{})
	const day = 24 * time.Hour
	if got := s.nextBackupDelay(day); got != backupStartDelay {
		t.Fatal("no snapshot yet", got)
	}
	path, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ age, low, high time.Duration }{
		{0, 23 * time.Hour, day},
		{20 * time.Hour, 3 * time.Hour, 4*time.Hour + time.Minute},
		{3 * day, backupStartDelay, backupStartDelay},
		{-5 * day, day, day},
	} {
		at := time.Now().Add(-c.age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		if got := s.nextBackupDelay(day); got < c.low || got > c.high {
			t.Errorf("age %s: next in %s", c.age, got)
		}
	}
}

// CORE-03: without an explicit number the running server's own setting counts.
func TestLocalBackupUsesServerRetention(t *testing.T) {
	s := startPlain(t, Options{BackupKeep: 3, EnableLocalControl: true})
	count := func() int {
		list, err := ListBackups(s.dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	for range 5 {
		if _, ok, err := CallLocalBackup(s.dir, -1); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if n := count(); n != 3 {
		t.Fatal("server setting ignored, kept", n)
	}
	if _, _, err := CallLocalBackup(s.dir, 0); err != nil || count() != 4 {
		t.Fatal("explicit 0 must keep everything", err, count())
	}
	if _, _, err := CallLocalBackup(s.dir, 2); err != nil || count() != 2 {
		t.Fatal("explicit number", err, count())
	}
}

// CORE-11/CORE-12/CORE-13.
func TestSnapshotFilesAreCleanAndPrivate(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	stale := []string{".backup-20260101-000000-abcdef.sqlite.tmp", "space-20260101-000000-abcdef.sqlite.tmp", "pre-restore-20260101-000000-abcdef.sqlite.partial", ".restore-0011aabb.sqlite", ".restore-0011aabb.sqlite-journal"}
	keep := []string{"pre-restore-20260101-000000-abcdef.sqlite", "space-20260101-000000-abcdef.sqlite", "我的.sqlite.tmp"}
	for _, name := range append(append([]string{}, stale...), keep...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := startPlain(t, Options{Dir: dir})
	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Error("left behind", name)
		}
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error("removed", name)
		}
	}
	d := pairAdmin(t, s)
	push(t, d, 0, create("一"))
	var snap string
	for range 3 {
		var err error
		if snap, err = s.BackupWithRetention(1); err != nil {
			t.Fatal(err)
		}
		if _, err = VerifyBackup(snap); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if _, err := RestoreServerBackup(dir, snap, true); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "-wal") || strings.HasSuffix(e.Name(), "-shm") {
			t.Error("leftover", e.Name())
		}
		info, _ := e.Info()
		if runtime.GOOS != "windows" && strings.Contains(e.Name(), ".sqlite") && info.Mode().Perm() != 0600 {
			t.Errorf("%s has mode %o", e.Name(), info.Mode().Perm())
		}
	}
	// A snapshot on read-only media can still be checked.
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		ro := t.TempDir()
		raw, _ := os.ReadFile(snap)
		file := filepath.Join(ro, "copy.sqlite")
		if err := os.WriteFile(file, raw, 0400); err != nil {
			t.Fatal(err)
		}
		os.Chmod(ro, 0500)
		defer os.Chmod(ro, 0700)
		if _, err := VerifyBackup(file); err != nil {
			t.Fatal("read-only snapshot", err)
		}
	}
}

// CORE-07: one person's export must not replace a server with several members.
func TestPersonalBackupCannotReplaceServer(t *testing.T) {
	dir := t.TempDir()
	s := startPlain(t, Options{Dir: dir})
	push(t, pairAdmin(t, s), 0, create("管理员歌单"))
	own, err := s.BackupUser("admin")
	if err != nil {
		t.Fatal(err)
	}
	full, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	addMember(t, s, "member", MemberInviteOptions{})
	s.Close()
	before, _ := os.ReadFile(filepath.Join(dir, "server.sqlite"))
	for _, confirm := range []bool{false, true} {
		if _, err := RestoreServerBackup(dir, own, confirm); err == nil || !strings.Contains(err.Error(), "空目录") {
			t.Fatalf("confirm=%v: %v", confirm, err)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "server.sqlite")); !bytes.Equal(before, after) {
		t.Fatal("database changed")
	}
	if info, err := RestoreServerBackup(dir, full, false); err != nil || info.CurrentUsers != 2 || info.Users != 1 {
		t.Fatal("preview of a full backup", info, err)
	}
	if _, err := RestoreServerBackup(t.TempDir(), own, true); err != nil {
		t.Fatal("personal backup into an empty directory", err)
	}
}

// CORE-16: a log that cannot be renamed is continued, not emptied.
func TestLogRotationKeepsLogWhenRenameFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	if err := os.WriteFile(path, []byte("重要记录\n"), 0600); err != nil {
		t.Fatal(err)
	}
	l := &rotatingLogger{path: path, keep: 1}
	// A non-empty directory in the way makes the rename fail on any system.
	if err := os.MkdirAll(filepath.Join(path+".1", "busy"), 0700); err != nil {
		t.Fatal(err)
	}
	l.rotateLocked()
	defer l.Close()
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "重要记录") {
		t.Fatal("log emptied")
	}
	if _, err := l.file.WriteString("新记录\n"); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "重要记录\n新记录\n" {
		t.Fatalf("%q", raw)
	}
}
