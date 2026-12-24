//go:build !android

package privatecloud

import (
	"errors"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"testing"
)

func (l *restoreLab) window() restoreWindow { return l.s.guard.Windows["admin"] }

// preRestore returns the copy that the last restore made of the replaced data.
func (l *restoreLab) preRestore() string {
	l.t.Helper()
	list, err := filepath.Glob(filepath.Join(l.dir, "pre-restore-*.sqlite"))
	if err != nil || len(list) != 1 {
		l.t.Fatal(list, err)
	}
	return list[0]
}

// R3-SRV-02: picking a newer backup after a too old one must accept the same
// devices as restoring the newer one directly.
func TestRestoreOldThenNewerBackup(t *testing.T) {
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a, b := pairAdmin(t, l.s), pairAdmin(t, l.s)
	push(t, a, 0, create("一"))
	older := l.backup()
	push(t, a, 1, create("二"), create("三"))
	push(t, b, 1) // b stays at 3
	newer := l.backup()
	push(t, a, 3, create("四"))
	l.restore(older, &a, &b)
	l.refused(b, 3)
	l.restore(newer, &a, &b)
	push(t, b, 3)
	l.refused(a, 4)
	if w := l.window(); w != (restoreWindow{3, 4}) {
		t.Fatal(w)
	}
}

// R3-SRV-02: one new change after a mistaken restore must not make the undo
// stop everybody.
func TestRestoreUndoAfterOneChange(t *testing.T) {
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a, b, c := pairAdmin(t, l.s), pairAdmin(t, l.s), pairAdmin(t, l.s)
	push(t, a, 0, create("一"))
	older := l.backup()
	at := int64(1)
	for range 9 {
		at = push(t, a, at, create("新"))
	}
	push(t, b, at)
	l.restore(older, &a, &b, &c)
	push(t, c, 1, create("另一条")) // c is at 2 of the other history
	l.restore(l.preRestore(), &a, &b, &c)
	push(t, a, at)
	push(t, b, at)
	l.refused(c, 2)
	if w := l.window(); w != (restoreWindow{1, 2}) {
		t.Fatal(w)
	}
}

// Undoing the second of two restores brings back what the first one refused,
// and a number handed out on both sides vouches for neither.
func TestRestoreUndoKeepsEarlierRefusals(t *testing.T) {
	l := &restoreLab{t: t, dir: t.TempDir()}
	l.start()
	a, b, c := pairAdmin(t, l.s), pairAdmin(t, l.s), pairAdmin(t, l.s)
	push(t, a, 0, create("一"))
	first := l.backup()
	push(t, a, 1, create("二"), create("三")) // a stays at 3
	push(t, a, 3, create("四"))
	l.restore(first, &a, &b, &c)
	push(t, c, 0, create("新二"), create("新三")) // c is at 3 of the second history
	second := l.backup()
	l.restore(first, &a, &b, &c)
	push(t, c, 0, create("再二"), create("再三")) // and now at 3 of the third
	l.restore(second, &a, &b, &c)
	at := push(t, b, 0)
	push(t, b, at, create("新四"), create("新五"))
	l.refused(c, 3)
	l.refused(a, 3)
	l.refused(a, 4)
}

// Whatever is restored in whatever order, a cursor is accepted only when the
// device knows exactly the history before it.
func TestRestoreNeverAcceptsForeignHistory(t *testing.T) {
	type player struct {
		Device
		at  int64
		ids []string
	}
	for seed := range uint64(8) {
		rnd := rand.New(rand.NewPCG(seed, 1))
		l := &restoreLab{t: t, dir: t.TempDir()}
		l.start()
		var players []*player
		var links []*Device
		for range 6 {
			p := &player{Device: pairAdmin(t, l.s)}
			players, links = append(players, p), append(links, &p.Device)
		}
		backups := []string{l.backup()}
		for step := range 80 {
			switch n := rnd.IntN(10); {
			case n == 0:
				recent := backups[max(0, len(backups)-4):]
				l.restore(recent[rnd.IntN(len(recent))], links...)
				if list, _ := filepath.Glob(filepath.Join(l.dir, "pre-restore-*.sqlite")); rnd.IntN(2) == 0 {
					backups = append(backups, list[rnd.IntN(len(list))])
				}
			case n < 3:
				backups = append(backups, l.backup())
			default:
				p := players[rnd.IntN(len(players))]
				in := Batch{After: p.at}
				for range rnd.IntN(3) {
					in.Changes = append(in.Changes, create("歌单"))
				}
				out, err := p.Exchange(t.Context(), in)
				if errors.Is(err, ErrCursorRollback) {
					if rnd.IntN(6) == 0 {
						p.at, p.ids = 0, nil // set up again
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				var server []string
				rows, err := l.s.db.Query("SELECT id FROM changes WHERE owner='admin' ORDER BY seq")
				if err != nil {
					t.Fatal(err)
				}
				for rows.Next() {
					var id string
					if err := rows.Scan(&id); err != nil {
						t.Fatal(err)
					}
					server = append(server, id)
				}
				rows.Close()
				if !slices.Equal(p.ids, server[:p.at]) {
					t.Fatalf("seed %d step %d: cursor %d of another history accepted, window %+v", seed, step, p.at, l.window())
				}
				if rnd.IntN(5) == 0 {
					continue // the answer got lost
				}
				p.at = out.After
				p.ids = slices.Clone(server[:p.at])
			}
		}
	}
}
