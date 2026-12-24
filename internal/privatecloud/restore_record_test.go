//go:build !android

package privatecloud

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// guardedLab restores a backup: a is stopped at 3, b is up to date at 3.
func guardedLab(t *testing.T) (l *restoreLab, a, b Device, record string) {
	l = &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a, b = pairAdmin(t, l.s), pairAdmin(t, l.s)
	push(t, a, 0, create("一"))
	snap := l.backup()
	push(t, a, 1, create("二"), create("三"))
	l.restore(snap, &a, &b)
	push(t, b, 0, create("新二"), create("新三"))
	push(t, b, 3)
	l.refused(a, 3)
	return l, a, b, l.s.guard.path
}

// R3-SRV-06: a damaged record names the way out, a lost one stops devices
// instead of letting them skip changes, and putting it back restores them.
func TestLostRestoreRecord(t *testing.T) {
	l, a, b, record := guardedLab(t)
	snap := l.backup()
	l.s.Close()
	good, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	_, startErr := Start(l.dir, "127.0.0.1:0", "")
	_, restoreErr := RestoreServerBackup(l.dir, snap, false)
	for _, err := range []error{startErr, restoreErr} {
		if err == nil || !strings.Contains(err.Error(), filepath.Base(record)) || !strings.Contains(err.Error(), "同名文件") || !strings.Contains(err.Error(), "移出数据目录") {
			t.Fatal("no way out:", err)
		}
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	info, err := RestoreServerBackup(l.dir, snap, false)
	if err != nil || info.MissingRecord != filepath.Base(record) {
		t.Fatal("preview does not mention the lost record", info.MissingRecord, err)
	}
	l.start(&a, &b)
	if l.s.MissingRestoreRecord() != filepath.Base(record) {
		t.Fatal("not reported")
	}
	l.refused(a, 3)
	l.refused(b, 3)
	// New devices work, also after another start.
	c := pairAdmin(t, l.s)
	at := push(t, c, 0)
	l.s.Close()
	l.start(&a, &b, &c)
	push(t, c, at)
	l.refused(a, 3)
	if l.s.MissingRestoreRecord() == "" {
		t.Fatal("forgotten after a restart")
	}
	l.s.Close()
	if err := os.WriteFile(record, good, 0600); err != nil {
		t.Fatal(err)
	}
	l.start(&a, &b)
	if l.s.MissingRestoreRecord() != "" {
		t.Fatal("still reported")
	}
	push(t, b, 3)
	l.refused(a, 3)
}

// The record belongs to the backup when that moves to another machine.
func TestRestoreRecordMovesWithTheBackup(t *testing.T) {
	l, a, b, record := guardedLab(t)
	snap := l.backup()
	good, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []bool{true, false} {
		dir := t.TempDir()
		if kept {
			if err := os.WriteFile(filepath.Join(dir, filepath.Base(record)), good, 0600); err != nil {
				t.Fatal(err)
			}
		}
		info, err := RestoreServerBackup(dir, snap, true)
		if err != nil || (info.MissingRecord == "") != kept {
			t.Fatal(kept, info.MissingRecord, err)
		}
		next := &restoreLab{t: t, dir: dir}
		next.start(&a, &b)
		next.refused(a, 3)
		if kept {
			push(t, b, 3)
		} else {
			next.refused(b, 3)
		}
		next.s.Close()
	}
}

// R3-SRV-04: a version without records hands out positions that nobody can
// vouch for later. Stopping is right, but the log has to say why.
func TestDowngradeStopsAreLogged(t *testing.T) {
	l, _, b, record := guardedLab(t)
	l.s.guard = nil // what an older version does
	push(t, b, 3, create("新四"))
	l.s.Close()
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	// Make the reused range reach further than the older version got.
	raw = []byte(strings.Replace(string(raw), `"Head":3`, `"Head":9`, 1))
	if err := os.WriteFile(record, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := StartWithOptions(Options{Dir: l.dir, Addr: "127.0.0.1:0", EnableLogs: true})
	if err != nil {
		t.Fatal(err)
	}
	l.s, b.Base = s, s.Base
	l.refused(b, 4)
	l.refused(b, 4)
	push(t, b, 3)
	s.Close()
	text, err := os.ReadFile(filepath.Join(l.dir, "logs", "cloudyd.log"))
	if err != nil || strings.Count(string(text), "WARN device stopped") != 1 {
		t.Fatal(string(text), err)
	}
}
