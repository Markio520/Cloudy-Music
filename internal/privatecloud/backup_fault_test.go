//go:build !android

package privatecloud

import (
	"bytes"
	"database/sql"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

func TestBackupFaultSQLiteFull(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	s := faultServer(t, f.dir)
	// SQLite's own page cap produces SQLITE_FULL without exhausting host disk.
	var pages int
	if e := s.db.QueryRow("PRAGMA page_count").Scan(&pages); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("PRAGMA max_page_count=" + strconv.Itoa(pages)); e != nil {
		t.Fatal(e)
	}
	_, e := s.db.Exec("INSERT INTO profiles(owner,data) VALUES('admin',zeroblob(1048576))")
	var full *sqlite.Error
	if !errors.As(e, &full) || full.Code() != sqlitelib.SQLITE_FULL {
		t.Fatal("expected SQLITE_FULL", e)
	}
	var rows int
	if e = s.db.QueryRow("SELECT count(*) FROM profiles").Scan(&rows); e != nil || rows != 0 {
		t.Fatal("partial write left behind", e)
	}
	s.Close()
	f.check(t, 2)
}

func TestBackupFaultLiveDatabase(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	path := filepath.Join(f.dir, "server.sqlite")
	bad := []byte("synthetic unreadable local database")
	if e := os.WriteFile(path, bad, 0600); e != nil {
		t.Fatal(e)
	}
	for _, confirm := range []bool{false, true} {
		if _, e := RestoreServerBackup(f.dir, f.snapshot, confirm); e == nil {
			t.Fatal("treated damaged current library as a clean deployment")
		}
		if data, e := os.ReadFile(path); e != nil || !bytes.Equal(bad, data) {
			t.Fatal("overwrote damaged database")
		}
	}
}

func TestBackupFaultRetentionClockRollback(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	future := time.Now().Add(time.Hour)
	if e := os.Chtimes(f.snapshot, future, future); e != nil {
		t.Fatal(e)
	}
	s := faultServer(t, f.dir)
	path, e := s.BackupWithRetention(1)
	if e != nil {
		t.Fatal(e)
	}
	info, e := VerifyBackup(path)
	if e != nil || info.Revision != 2 || info.Devices != 1 {
		t.Fatal("retention lost the latest backup containing revocation", e)
	}
}

func TestBackupFaultLegacyColumns(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	for _, broken := range []string{"invite", "playlist_orders", "order_ops", "extras"} {
		t.Run(broken, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.sqlite")
			db, e := openServerDB(path)
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			if _, e = db.Exec(legacySchema, f.current.Library); e != nil {
				t.Fatal(e)
			}
			if _, e = db.Exec("DROP TABLE " + broken + "; CREATE TABLE " + broken + "(hash TEXT)"); e != nil {
				t.Fatal(e)
			}
			db.Close()
			if _, e = RestoreServerBackup(f.dir, path, true); e == nil {
				t.Fatal("damaged legacy table accepted")
			}
			f.check(t, 2)
		})
	}
}

func TestBackupFaultAdminMismatch(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	s := faultServer(t, f.dir)
	if _, e := s.db.Exec("UPDATE users SET library=? WHERE id='admin'", ID()); e != nil {
		t.Fatal(e)
	}
	if _, e := s.BackupWithRetention(1); e == nil {
		t.Fatal("hot backup accepted mismatched admin")
	}
	if _, e := VerifyBackup(f.snapshot); e != nil {
		t.Fatal("previous backup removed", e)
	}
}

func TestBackupReadOnlySpecialPathChars(t *testing.T) {
	t.Parallel()
	srcDir := t.TempDir()
	s, err := Start(srcDir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := s.Invite()
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	if _, err := dev.Exchange(t.Context(), Batch{Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "hash-pct"}}}); err != nil {
		s.Close()
		t.Fatal(err)
	}
	snap, err := s.BackupWithRetention(0)
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(snap)
	if err != nil {
		t.Fatal(err)
	}
	specialDir := filepath.Join(t.TempDir(), "dir#1%20%zz")
	if err := os.MkdirAll(specialDir, 0700); err != nil {
		t.Fatal(err)
	}
	specialPath := filepath.Join(specialDir, "backup#1%25.sqlite")
	if err := os.WriteFile(specialPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := VerifyBackup(specialPath)
	if err != nil || info.Changes != 1 {
		t.Fatalf("VerifyBackup on special path failed: info=%+v err=%v", info, err)
	}
	dstDir := filepath.Join(t.TempDir(), "restore#2%20")
	if err := os.MkdirAll(dstDir, 0700); err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreServerBackup(dstDir, specialPath, true)
	if err != nil || restored.Library != info.Library {
		t.Fatalf("RestoreServerBackup from special path failed: info=%+v err=%v", restored, err)
	}
}

func TestRestoreVersion0WithoutInviteTable(t *testing.T) {
	t.Parallel()
	snapPath := filepath.Join(t.TempDir(), "legacy-no-invite.sqlite")
	db, err := sql.Open("sqlite", snapPath)
	if err != nil {
		t.Fatal(err)
	}
	lib := ID()
	_, err = db.Exec(`
		CREATE TABLE library(id TEXT PRIMARY KEY);
		INSERT INTO library VALUES(?);
		CREATE TABLE devices(hash TEXT PRIMARY KEY);
		CREATE TABLE changes(seq INTEGER PRIMARY KEY, id TEXT UNIQUE, data BLOB);
	`, lib)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := VerifyBackup(snapPath)
	if err != nil || info.SchemaVersion != 0 || info.Library != lib {
		t.Fatalf("VerifyBackup v0 without invite failed: info=%+v err=%v", info, err)
	}
	dst := t.TempDir()
	if _, err := RestoreServerBackup(dst, snapPath, true); err != nil {
		t.Fatalf("RestoreServerBackup v0 without invite failed: %v", err)
	}
	srv, err := Start(dst, "127.0.0.1:0", "")
	if err != nil {
		t.Fatalf("Start restored v0 server failed: %v", err)
	}
	defer srv.Close()
	if srv.Library != lib {
		t.Fatalf("restored library mismatch: got %s want %s", srv.Library, lib)
	}
}

type faultFixture struct {
	dir, snapshot    string
	current, revoked Device
}

func faultServer(t *testing.T, dir string) *Server {
	t.Helper()
	s, e := Start(dir, "127.0.0.1:0", "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s
}

// Snapshot at revision one with both devices. The live directory advances
// once and revokes one device, so both data loss and grant revival are visible.
func newFaultFixture(t *testing.T) faultFixture {
	t.Helper()
	dir := t.TempDir()
	s := faultServer(t, dir)
	pair := func() Device {
		link, e := s.Invite()
		if e != nil {
			t.Fatal(e)
		}
		d, e := Pair(t.Context(), link)
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	f := faultFixture{dir: dir, current: pair(), revoked: pair()}
	for i := range 2 {
		out, e := f.current.Exchange(t.Context(), Batch{After: int64(i), Changes: []Change{{ID: ID(), List: ID(), Kind: "create", Name: "合成数据"}}})
		if e != nil || out.After != int64(i+1) {
			t.Fatal("synthetic sync failed", e)
		}
		if i == 0 {
			f.snapshot, e = s.Backup()
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if e := s.Revoke(digest(f.revoked.Token)); e != nil {
		t.Fatal(e)
	}
	s.Close()
	return f
}
func (f faultFixture) check(t *testing.T, revision int64) {
	t.Helper()
	s := faultServer(t, f.dir)
	defer s.Close()
	f.current.Base, f.revoked.Base = s.Base, s.Base
	got, e := f.current.Exchange(t.Context(), Batch{})
	if e != nil || got.After != revision || s.Library != f.current.Library {
		t.Fatal("unexpected revision or library after restart", got.After, e)
	}
	if _, e = f.revoked.Exchange(t.Context(), Batch{}); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("revoked device accepted after restart")
	}
}

func TestBackupFaultDiskFull(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	s := faultServer(t, f.dir)
	path, e := s.backupWithRetention(1, func(dst io.Writer, src io.Reader, _ []byte) (int64, error) {
		n, e := io.CopyN(dst, src, 4096)
		if e != nil {
			return n, e
		}
		return n, syscall.ENOSPC
	})
	if !errors.Is(e, syscall.ENOSPC) || path != "" {
		t.Fatal("expected injected failure after first page", e)
	}
	s.Close()
	list, e := ListBackups(f.dir)
	if e != nil || len(list) != 1 || list[0].Path != f.snapshot {
		t.Fatal("failed snapshot pruned a valid backup", e)
	}
	if _, e = VerifyBackup(f.snapshot); e != nil {
		t.Fatal(e)
	}
	f.check(t, 2)
	for _, stage := range []string{"before-backup", "before-replace"} {
		t.Run(stage, func(t *testing.T) {
			_, e := restoreServerBackup(f.dir, f.snapshot, true, func(src, dest string) error {
				if (filepath.Base(dest) == "server.sqlite") == (stage == "before-replace") {
					return syscall.ENOSPC
				}
				return publishSnapshot(src, dest)
			})
			if !errors.Is(e, syscall.ENOSPC) {
				t.Fatal("expected ENOSPC", e)
			}
			f.check(t, 2)
			for _, pattern := range []string{".restore-*", "*.partial*", ".backup-*.tmp*"} {
				if names, e := filepath.Glob(filepath.Join(f.dir, pattern)); e != nil || len(names) != 0 {
					t.Fatal("partial snapshot retained", names, e)
				}
			}
		})
	}
	if _, e = RestoreServerBackup(f.dir, f.snapshot, true); e != nil {
		t.Fatal(e)
	}
	f.check(t, 1)
}

func TestBackupFaultIncomplete(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	src, e := os.ReadFile(f.snapshot)
	if e != nil {
		t.Fatal(e)
	}
	for name, sqlText := range map[string]string{"truncated": "", "missing_identity": "DROP TABLE server_identity", "missing_invitation_limit": "DELETE FROM attempts", "missing_changes_column": "ALTER TABLE changes RENAME COLUMN data TO obsolete", "broken_sequence": "UPDATE changes SET seq=3", "orphan_device": "UPDATE devices SET owner='invalid'"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "broken.sqlite")
			data := src
			if sqlText == "" {
				data = data[:len(src)/2]
			}
			if e := os.WriteFile(path, data, 0600); e != nil {
				t.Fatal(e)
			}
			if sqlText != "" {
				db, e := sql.Open("sqlite", path)
				if e != nil {
					t.Fatal(e)
				}
				_, e = db.Exec(sqlText)
				db.Close()
				if e != nil {
					t.Fatal(e)
				}
			}
			if _, e := VerifyBackup(path); e == nil {
				t.Fatal("damaged snapshot verified")
			}
			if _, e := RestoreServerBackup(f.dir, path, true); e == nil {
				t.Fatal("damaged snapshot restored")
			}
			f.check(t, 2)
		})
	}
}

func TestBackupFaultPinnedWAL(t *testing.T) {
	t.Parallel()
	f := newFaultFixture(t)
	// Keep an external reader on an old revision while a second revocation is
	// committed to the WAL. No service process owns the directory during restore.
	db, e := openServerDB(filepath.Join(f.dir, "server.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRow("SELECT count(*) FROM devices").Scan(&n); e != nil || n != 1 {
		t.Fatal(e)
	}
	writer, e := openServerDB(filepath.Join(f.dir, "server.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer writer.Close()
	if _, e = writer.Exec("DELETE FROM devices"); e != nil {
		t.Fatal(e)
	}
	if _, e = RestoreServerBackup(f.dir, f.snapshot, true); e == nil {
		t.Fatal("restored while WAL reader pinned")
	}
	if stat, e := os.Stat(filepath.Join(f.dir, "server.sqlite-wal")); e != nil || stat.Size() == 0 {
		t.Fatal("discarded pinned WAL", e)
	}
	tx.Rollback()
	db.Close()
	writer.Close()
	s := faultServer(t, f.dir)
	f.current.Base = s.Base
	if _, e = f.current.Exchange(t.Context(), Batch{}); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("lost committed WAL revocation")
	}
	if rev, e := s.UserRevision("admin"); e != nil || rev != 2 {
		t.Fatal("live music lost", e)
	}
}

func TestBackupFaultInterruption(t *testing.T) {
	t.Parallel()
	// Run a child on a parent-created throwaway fixture and exit without
	// defers on either side of the single file replacement.
	if os.Getenv("CLOUDY_BACKUP_TEST_PARENT") == strconv.Itoa(os.Getppid()) {
		dir, e := os.Getwd()
		if e != nil || !strings.Contains(filepath.Base(filepath.Dir(dir)), "TestBackupFaultInterruption") {
			t.Fatal("unexpected helper directory")
		}
		files, e := ListBackups(dir)
		if e != nil || len(files) != 1 {
			t.Fatal("unexpected fixture")
		}
		_, e = restoreServerBackup(dir, files[0].Path, true, func(src, dst string) error {
			final := filepath.Base(dst) == "server.sqlite"
			if final && os.Getenv("CLOUDY_BACKUP_CRASH") == "before" {
				os.Exit(23)
			}
			if err := publishSnapshot(src, dst); err != nil {
				return err
			}
			if final {
				os.Exit(24)
			}
			return nil
		})
		t.Fatal("did not reach injection", e)
	}
	f := newFaultFixture(t)
	for i, when := range []string{"before", "after"} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestBackupFaultInterruption$")
		cmd.Dir = f.dir
		cmd.Env = append(os.Environ(), "CLOUDY_BACKUP_TEST_PARENT="+strconv.Itoa(os.Getpid()), "CLOUDY_BACKUP_CRASH="+when)
		out, e := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(e, &exit) || exit.ExitCode() != 23+i {
			t.Fatalf("unexpected helper exit %v %s", e, out)
		}
		f.check(t, int64(2-i))
		backups, e := filepath.Glob(filepath.Join(f.dir, "pre-restore-*.sqlite"))
		if e != nil || len(backups) != i+1 {
			t.Fatal("missing pre-restore copy")
		}
		for _, b := range backups {
			info, e := VerifyBackup(b)
			if e != nil || info.Revision != 2 || info.Devices != 1 {
				t.Fatal("invalid recovery point", e)
			}
		}
	}
}
