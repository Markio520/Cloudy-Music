//go:build !android

package privatecloud

import (
	"errors"
	"testing"
)

type restoreLab struct {
	t   *testing.T
	dir string
	s   *Server
}

func (l *restoreLab) start(devices ...*Device) {
	l.t.Helper()
	s, err := Start(l.dir, "127.0.0.1:0", "")
	if err != nil {
		l.t.Fatal(err)
	}
	l.s = s
	l.t.Cleanup(func() { s.Close() })
	for _, d := range devices {
		d.Base = s.Base
	}
}

func (l *restoreLab) backup() string {
	l.t.Helper()
	path, err := l.s.Backup()
	if err != nil {
		l.t.Fatal(err)
	}
	return path
}

func (l *restoreLab) restore(path string, devices ...*Device) BackupInfo {
	l.t.Helper()
	l.s.Close()
	info, err := RestoreServerBackup(l.dir, path, true)
	if err != nil {
		l.t.Fatal(err)
	}
	l.start(devices...)
	return info
}

func (l *restoreLab) refused(d Device, after int64) {
	l.t.Helper()
	if _, err := d.Exchange(l.t.Context(), Batch{After: after}); !errors.Is(err, ErrCursorRollback) {
		l.t.Fatalf("cursor %d accepted: %v", after, err)
	}
}

// CORE-01: after a restore, new changes reuse sequence numbers. A device whose
// cursor belongs to the lost history must be told instead of skipping them.
func TestRestoreRefusesCursorsFromLostHistory(t *testing.T) {
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a, b := pairAdmin(t, l.s), pairAdmin(t, l.s)
	push(t, a, 0, create("一"), create("二"))
	snap := l.backup()
	push(t, a, 2, create("三"), create("四"))
	push(t, b, 0) // b is now at 4
	info := l.restore(snap, &a, &b)
	if !info.StaleDevices {
		t.Fatal("restore did not warn")
	}
	// c only knows the restored history and moves it past b's cursor.
	c := pairAdmin(t, l.s)
	at := push(t, c, 0)
	at = push(t, c, at, create("新三"))
	at = push(t, c, at, create("新四"))
	at = push(t, c, at, create("新五"))
	l.refused(b, 4)
	l.refused(b, 3)
	// b may start over from any shared position, and then carry on.
	if got := push(t, b, 2); got != at {
		t.Fatal("b after starting over", got)
	}
	push(t, b, at, create("新六"))
	// Positions handed out after the restore survive a server restart.
	l.s.Close()
	l.start(&a, &b, &c)
	push(t, c, at)
	push(t, c, 4)
	l.refused(a, 4)
	if fp := push(t, b, 6); fp != 6 {
		t.Fatal(fp)
	}
}

func TestRestoreUndoAndRepeat(t *testing.T) {
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a, b := pairAdmin(t, l.s), pairAdmin(t, l.s)
	push(t, a, 0, create("一"))
	first := l.backup()
	push(t, a, 1, create("二"))
	second := l.backup()
	push(t, a, 2, create("三"))
	latest := l.backup()
	// Undoing a mistaken restore right away brings everybody back.
	if info := l.restore(first, &a); !info.StaleDevices {
		t.Fatal("no warning")
	}
	if info := l.restore(latest, &a); info.StaleDevices {
		t.Fatal("undo must not strand devices")
	}
	push(t, a, 3)
	// Restoring a newer backup afterwards does not forget the lost range.
	l.restore(first, &a, &b)
	l.restore(second, &a, &b)
	l.refused(a, 3)
	push(t, b, push(t, b, 0), create("新三"))
	l.refused(a, 3)
	push(t, a, 1)
	// Undo after new changes leaves the diverged devices guarded.
	l.restore(latest, &a, &b)
	l.refused(b, 3)
	push(t, a, 1)
}

func TestRestoreIntoEmptyDirectoryGuardsKnownDevices(t *testing.T) {
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a := pairAdmin(t, l.s)
	push(t, a, 0, create("一"))
	snap := l.backup()
	push(t, a, 1, create("二"))
	l.s.Close()
	fresh := &restoreLab{t: t, dir: t.TempDir()}
	fresh.start()
	fresh.dir = t.TempDir()
	fresh.restore(snap, &a)
	c := pairAdmin(t, fresh.s)
	push(t, c, push(t, c, 0), create("新二"))
	fresh.refused(a, 2)
	if got := push(t, a, 1); got != 2 {
		t.Fatal(got)
	}
	push(t, a, 2)
	push(t, c, 2)
}

// Order and playback records only have a version; devices must read them again.
func TestRestoreRaisesOrderVersions(t *testing.T) {
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a := pairAdmin(t, l.s)
	songs := []OrderSong{{Source: "s", Key: "1"}, {Source: "s", Key: "2"}}
	order := func(d Device, after int64, update ...OrderSong) OrderBatch {
		t.Helper()
		in := OrderBatch{After: after}
		if update != nil {
			in.Updates = []OrderUpdate{{ID: ID(), List: "likes", BaseVersion: after, Songs: update}}
		}
		out, _, err := d.ExchangeOrder(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	empty := l.backup()
	order(a, 0, songs[0], songs[1])
	snap := l.backup()
	at := order(a, 1, songs[1], songs[0]).After
	// Quotas must not stop a restore.
	if err := l.s.SetUserQuota("admin", 1); err != nil {
		t.Fatal(err)
	}
	l.restore(snap, &a)
	out := order(a, at)
	if len(out.Records) != 1 || out.After <= at || out.Records[0].Songs[0].Key != "1" {
		t.Fatalf("restored order not delivered: %+v", out)
	}
	l.restore(empty, &a)
	if next := order(a, out.After); next.After < out.After {
		t.Fatalf("version went backwards: %+v", next)
	}
	if _, err := VerifyBackup(l.backup()); err != nil {
		t.Fatal(err)
	}
}
