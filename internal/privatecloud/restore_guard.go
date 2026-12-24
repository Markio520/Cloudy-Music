//go:build !android

package privatecloud

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Restoring an older backup makes the change history shorter. As it grows
// again it reuses sequence numbers that devices saw with different content, so
// a cursor alone cannot tell a device that is up to date from one that would
// silently miss changes. The guard remembers the reused range per space and
// accepts a cursor inside it only when it was handed to that device after the
// restore. It lives beside the database, whose application_id names the file.
type restoreGuard struct {
	mu   sync.Mutex
	path string

	Epoch    int32                    `json:"epoch"`
	Previous int32                    `json:"previous"` // epoch of the replaced database
	Windows  map[string]restoreWindow `json:"windows"`  // by owner
	Issued   map[string][]int64       `json:"issued"`   // by device hash
	// Known limits the check to these devices. It is set only when there was no
	// previous database to read the lost range from.
	Known map[string]bool `json:"known,omitempty"`
}

// restoreWindow covers the ambiguous cursors Floor < cursor <= Head.
type restoreWindow struct{ Floor, Head int64 }

// How far devices may have been ahead of a backup restored into an empty
// directory, where the real position is unknown.
const restoreUnknownSpan = 10000

const maxIssuedCursors = 512

func restoreGuardPath(dir string, epoch int32) string {
	return filepath.Join(dir, fmt.Sprintf("restore-guard-%08x.json", uint32(epoch)))
}

// readRestoreGuard returns nil when the database was never restored here.
func readRestoreGuard(dir string, epoch int32) (*restoreGuard, error) {
	if epoch == 0 {
		return nil, nil
	}
	path := restoreGuardPath(dir, epoch)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	g := &restoreGuard{path: path}
	if err != nil || json.Unmarshal(raw, g) != nil || g.Epoch != epoch {
		return nil, fmt.Errorf("恢复保护记录 %s 无法读取", filepath.Base(path))
	}
	return g, nil
}

func loadRestoreGuard(db *sql.DB, dir string) (*restoreGuard, error) {
	var epoch int32
	if err := db.QueryRow("PRAGMA application_id").Scan(&epoch); err != nil {
		return nil, err
	}
	return readRestoreGuard(dir, epoch)
}

func (g *restoreGuard) save() error {
	raw, err := json.Marshal(g)
	if err != nil {
		return err
	}
	return writeFileAtomic(g.path, raw)
}

func (g *restoreGuard) ambiguous(owner string, cursor int64) bool {
	w, ok := g.Windows[owner]
	return ok && cursor > w.Floor && cursor <= w.Head
}

// allows reports whether a device's cursor belongs to the restored history.
func (g *restoreGuard) allows(owner, hash string, cursor int64) bool {
	if g == nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.ambiguous(owner, cursor) || g.Known != nil && !g.Known[hash] || slices.Contains(g.Issued[hash], cursor)
}

// issue records a cursor before it is sent, so the device can come back with it.
func (g *restoreGuard) issue(owner, hash string, cursor int64) error {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.ambiguous(owner, cursor) || slices.Contains(g.Issued[hash], cursor) {
		return nil
	}
	if g.Issued == nil {
		g.Issued = make(map[string][]int64)
	}
	// Old entries only matter while a device repeats an interrupted sync.
	list := append(g.Issued[hash], cursor)
	g.Issued[hash] = list[max(0, len(list)-maxIssuedCursors):]
	return g.save()
}

// restoreMerge compares a staged restore ("main") with the database it is
// about to replace ("newer", absent when hasPrior is false).
type restoreMerge struct {
	db                  *sql.DB
	mainMulti, newMulti bool
	hasPrior            bool
}

func (m restoreMerge) multi(schema string) bool {
	return schema == "main" && m.mainMulti || schema == "newer" && m.newMulti
}

// owned returns the owner filter for one schema. Single-user databases belong
// to the administrator and have no owner column.
func (m restoreMerge) owned(schema, alias, owner string) (string, []any) {
	if m.multi(schema) {
		return alias + "owner=?", []any{owner}
	}
	return "1", nil
}

func (m restoreMerge) has(schema, table string) (bool, error) {
	var ok bool
	err := m.db.QueryRow("SELECT EXISTS(SELECT 1 FROM "+schema+".sqlite_master WHERE type='table' AND name=?)", table).Scan(&ok)
	return ok, err
}

func (m restoreMerge) max(schema, table, column, owner string) (n int64, err error) {
	where, args := m.owned(schema, "", owner)
	err = m.db.QueryRow("SELECT COALESCE(MAX("+column+"),0) FROM "+schema+"."+table+" WHERE "+where, args...).Scan(&n)
	return
}

// sharedPrefix returns the last sequence number up to which both histories match.
func (m restoreMerge) sharedPrefix(owner string, head, newerHead int64) (int64, error) {
	a, args := m.owned("main", "a.", owner)
	b, more := m.owned("newer", "b.", owner)
	var diverged sql.NullInt64
	err := m.db.QueryRow("SELECT MIN(a.seq) FROM main.changes a JOIN newer.changes b ON b.seq=a.seq WHERE a.id<>b.id AND "+a+" AND "+b, append(args, more...)...).Scan(&diverged)
	if err != nil {
		return 0, err
	}
	if diverged.Valid {
		return diverged.Int64 - 1, nil
	}
	return min(head, newerHead), nil
}

// raiseVersions moves restored order and playback records above every version
// devices may already hold. These tables store current state only, so a higher
// version is enough to make each device read the restored record again.
func (m restoreMerge) raiseVersions(table, columns, owner string) error {
	for _, schema := range []string{"main", "newer"} {
		if schema == "newer" && !m.hasPrior {
			continue
		}
		if ok, err := m.has(schema, table); err != nil || !ok {
			return err
		}
	}
	own, err := m.max("main", table, "version", owner)
	if err != nil {
		return err
	}
	shift := int64(1) << 32
	if m.hasPrior {
		if shift, err = m.max("newer", table, "version", owner); err != nil {
			return err
		}
	}
	if own > 0 {
		where, args := m.owned("main", "", owner)
		_, err = m.db.Exec("UPDATE main."+table+" SET version=version+? WHERE "+where, append([]any{shift}, args...)...)
		return err
	}
	if !m.hasPrior {
		return nil
	}
	// The backup has nothing to raise. Keep the current records, otherwise the
	// version would restart from zero.
	into, from, args := columns, columns, []any(nil)
	if m.mainMulti {
		into, from, args = "owner,"+columns, "?,"+columns, []any{owner}
	}
	where, more := m.owned("newer", "", owner)
	_, err = m.db.Exec("INSERT INTO main."+table+"("+into+") SELECT "+from+" FROM newer."+table+" WHERE "+where, append(args, more...)...)
	return err
}

// guardRestoredSync prepares a staged restore for devices that synced after the
// backup was taken. pre is the snapshot of the replaced database, if any. The
// returned guard is saved under a new epoch that only the staged file carries.
func guardRestoredSync(dir, stage, pre string, version int) (*restoreGuard, error) {
	db, err := sql.Open("sqlite", stage)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	m := restoreMerge{db: db, mainMulti: version == 2, hasPrior: pre != ""}
	g := &restoreGuard{Epoch: rand.Int32N(1<<31-1) + 1, Windows: make(map[string]restoreWindow), Issued: make(map[string][]int64)}
	g.path = restoreGuardPath(dir, g.Epoch)
	var source int32
	if err = db.QueryRow("PRAGMA main.application_id").Scan(&source); err != nil {
		return nil, err
	}
	var prior, original *restoreGuard
	if m.hasPrior {
		if _, err = db.Exec("ATTACH DATABASE ? AS newer", pre); err != nil {
			return nil, err
		}
		var current int
		if err = db.QueryRow("PRAGMA newer.user_version").Scan(&current); err != nil {
			return nil, err
		}
		m.newMulti = current == 2
		if err = db.QueryRow("PRAGMA newer.application_id").Scan(&g.Previous); err != nil {
			return nil, err
		}
		if prior, err = readRestoreGuard(dir, g.Previous); err != nil {
			return nil, err
		}
		if original, err = readRestoreGuard(dir, source); err != nil {
			return nil, err
		}
	}
	devices, err := restoredDevices(db, m.mainMulti)
	if err != nil {
		return nil, err
	}
	owners, err := restoredOwners(db, m.mainMulti)
	if err != nil {
		return nil, err
	}
	// Copied records must not trip the restored space's own quota.
	quotas, err := m.has("main", "user_storage")
	if err != nil {
		return nil, err
	}
	if quotas {
		if _, err = db.Exec("UPDATE main.user_storage SET quota=-quota"); err != nil {
			return nil, err
		}
	}
	for _, owner := range owners {
		if err = m.raiseVersions("playlist_orders", "list,version,updated_at,data", owner); err != nil {
			return nil, err
		}
		if err = m.raiseVersions("extras", "kind,version,updated_at,device_hash,data", owner); err != nil {
			return nil, err
		}
		head, err := m.max("main", "changes", "seq", owner)
		if err != nil {
			return nil, err
		}
		if !m.hasPrior {
			if len(devices) > 0 {
				g.Windows[owner] = restoreWindow{head, head + restoreUnknownSpan}
			}
			continue
		}
		newerHead, err := m.max("newer", "changes", "seq", owner)
		if err != nil {
			return nil, err
		}
		shared, err := m.sharedPrefix(owner, head, newerHead)
		if err != nil {
			return nil, err
		}
		w, proof, valid := restoreWindow{shared, newerHead}, prior, shared
		if prior != nil {
			if old, ok := prior.Windows[owner]; ok {
				if shared == newerHead && source == prior.Previous && head >= old.Head {
					// Undoing a restore before anything new was synced brings
					// back the history that the devices already have.
					w, proof, valid = restoreWindow{}, original, head
					if original != nil {
						w = original.Windows[owner]
					}
				} else {
					w = restoreWindow{min(old.Floor, w.Floor), max(old.Head, w.Head)}
				}
			}
		}
		if w.Head <= w.Floor {
			continue
		}
		g.Windows[owner] = w
		if proof == nil {
			continue
		}
		for hash, cursors := range proof.Issued {
			if devices[hash] != owner {
				continue
			}
			for _, c := range cursors {
				if c <= valid {
					g.Issued[hash] = append(g.Issued[hash], c)
				}
			}
		}
	}
	if quotas {
		if _, err = db.Exec("UPDATE main.user_storage SET quota=-quota"); err != nil {
			return nil, err
		}
	}
	if !m.hasPrior {
		g.Known = make(map[string]bool, len(devices))
		for hash := range devices {
			g.Known[hash] = true
		}
	}
	if _, err = db.Exec(fmt.Sprintf("PRAGMA main.application_id=%d", g.Epoch)); err != nil {
		return nil, err
	}
	if err = db.Close(); err != nil {
		return nil, err
	}
	return g, g.save()
}

func restoredOwners(db *sql.DB, multi bool) ([]string, error) {
	if !multi {
		return []string{"admin"}, nil
	}
	rows, err := db.Query("SELECT id FROM main.users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// restoredDevices maps the device hashes kept by the restore to their owner.
func restoredDevices(db *sql.DB, multi bool) (map[string]string, error) {
	query := "SELECT hash,'admin' FROM main.devices"
	if multi {
		query = "SELECT token_hash,owner FROM main.devices"
	}
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var hash, owner string
		if err = rows.Scan(&hash, &owner); err != nil {
			return nil, err
		}
		out[hash] = owner
	}
	return out, rows.Err()
}
