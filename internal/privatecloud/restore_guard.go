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
	// stale is set when devices kept by the restore may be ahead of it.
	stale bool

	Epoch    int32                    `json:"epoch"`
	Previous int32                    `json:"previous"` // epoch of the replaced database
	Windows  map[string]restoreWindow `json:"windows"`  // by owner
	Issued   map[string][]int64       `json:"issued"`   // by device hash
	// Known limits the check to these devices. It is set only when there was no
	// previous database to read the lost range from.
	Known map[string]bool `json:"known,omitempty"`
	// Rebuilt marks a stand-in for a lost record, see rebuildRestoreGuard.
	Rebuilt bool `json:"rebuilt,omitempty"`
}

// restoreWindow covers the ambiguous cursors Floor < cursor <= Head.
type restoreWindow struct{ Floor, Head int64 }

// join returns the smallest window covering both.
func (w restoreWindow) join(o restoreWindow) restoreWindow {
	if o.Head <= o.Floor {
		return w
	}
	if w.Head <= w.Floor {
		return o
	}
	return restoreWindow{min(w.Floor, o.Floor), max(w.Head, o.Head)}
}

// How far devices may have been ahead of a backup restored into an empty
// directory, where the real position is unknown.
const restoreUnknownSpan = 10000

const maxIssuedCursors = 512

func restoreGuardName(epoch int32) string {
	return fmt.Sprintf("restore-guard-%08x.json", uint32(epoch))
}

func restoreGuardPath(dir string, epoch int32) string {
	return filepath.Join(dir, restoreGuardName(epoch))
}

// readRestoreGuard returns nil when the database was never restored, or when
// its record is lost. Only the first has epoch 0.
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
	if err != nil {
		return nil, fmt.Errorf("无法读取恢复保护记录 %s，请检查文件权限后重试: %w", filepath.Base(path), err)
	}
	if json.Unmarshal(raw, g) != nil || g.Epoch != epoch {
		return nil, fmt.Errorf("恢复保护记录 %s 已损坏。请停止服务，用备份里的同名文件替换它；找不回时把它移出数据目录再重试，之后已配对的设备会停止同步，本机歌单不受影响", filepath.Base(path))
	}
	return g, nil
}

// rebuildRestoreGuard stands in for a lost record. Nobody knows any more which
// cursors belong to a lost history, so every position is checked: devices stop
// until the original file is put back, but none of them misses changes.
func rebuildRestoreGuard(dir string, epoch int32, heads map[string]int64) *restoreGuard {
	g := &restoreGuard{path: restoreGuardPath(dir, epoch), Epoch: epoch, Windows: make(map[string]restoreWindow, len(heads)), Rebuilt: true}
	for owner, head := range heads {
		g.Windows[owner] = restoreWindow{0, head + restoreUnknownSpan}
	}
	return g
}

// missingRestoreGuard names the record that a database needs but dir lacks.
func missingRestoreGuard(dir, database string) (string, error) {
	db, err := sql.Open("sqlite", snapshotDSN(database))
	if err != nil {
		return "", err
	}
	defer db.Close()
	var epoch int32
	if err = db.QueryRow("PRAGMA application_id").Scan(&epoch); err != nil || epoch == 0 {
		return "", err
	}
	if g, err := readRestoreGuard(dir, epoch); err != nil || g != nil && !g.Rebuilt {
		return "", err
	}
	return restoreGuardName(epoch), nil
}

func loadRestoreGuard(db *sql.DB, dir string) (*restoreGuard, error) {
	var epoch int32
	if err := db.QueryRow("PRAGMA application_id").Scan(&epoch); err != nil {
		return nil, err
	}
	g, err := readRestoreGuard(dir, epoch)
	if g != nil || err != nil || epoch == 0 {
		return g, err
	}
	heads := make(map[string]int64)
	rows, err := db.Query("SELECT u.id,COALESCE((SELECT MAX(seq) FROM changes WHERE owner=u.id),0) FROM users u")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var owner string
		var head int64
		if err = rows.Scan(&owner, &head); err != nil {
			return nil, err
		}
		heads[owner] = head
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	g = rebuildRestoreGuard(dir, epoch, heads)
	return g, g.save()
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

// keepIssued copies the cursors that still fit after another restore.
func (g *restoreGuard) keepIssued(from *restoreGuard, owner string, devices map[string]string, valid func(int64) bool) {
	if from == nil {
		return
	}
	for hash, cursors := range from.Issued {
		if devices[hash] != owner {
			continue
		}
		for _, c := range cursors {
			if valid(c) && !slices.Contains(g.Issued[hash], c) {
				g.Issued[hash] = append(g.Issued[hash], c)
			}
		}
	}
}

// restoreMerge compares a staged restore ("main") with the database it is
// about to replace ("newer", absent when hasPrior is false).
type restoreMerge struct {
	db                  *sql.DB
	mainMulti, newMulti bool
	hasPrior            bool
	newerOwners         []string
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
	// Where the replaced database does not have the owner, an earlier restore
	// dropped the versions in use.
	shift := int64(1) << 32
	if slices.Contains(m.newerOwners, owner) {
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
		if m.newerOwners, err = restoredOwners(db, "newer", m.newMulti); err != nil {
			return nil, err
		}
	}
	if original, err = readRestoreGuard(dir, source); err != nil {
		return nil, err
	}
	devices, err := restoredDevices(db, m.mainMulti)
	if err != nil {
		return nil, err
	}
	owners, err := restoredOwners(db, "main", m.mainMulti)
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
				w := restoreWindow{head, head + restoreUnknownSpan}
				if original != nil {
					w = w.join(original.Windows[owner])
				} else if source != 0 {
					w.Floor = 0
				}
				g.Windows[owner] = w
				g.keepIssued(original, owner, devices, func(c int64) bool { return c <= head })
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
		// Every position that is wrong for the current history is in the
		// window of its record. The restore adds the part being dropped now.
		w := restoreWindow{shared, newerHead}
		old := restoreWindow{}
		if prior != nil {
			old = prior.Windows[owner]
		} else if g.Previous != 0 {
			old = restoreWindow{0, newerHead + restoreUnknownSpan}
		}
		// Going back to the history that the current one replaced makes its
		// positions valid again, as far as this backup reaches.
		back := prior != nil && !prior.Rebuilt && source == prior.Previous && (source == 0 || original != nil)
		if back && old.Head > old.Floor {
			old = restoreWindow{head, old.Head}
			if original != nil {
				w = w.join(original.Windows[owner])
			}
		}
		if w = w.join(old); w.Head <= w.Floor {
			continue
		}
		g.Windows[owner] = w
		g.keepIssued(prior, owner, devices, func(c int64) bool { return c <= shared })
		if back {
			// The same number may since have been handed out for another change.
			g.keepIssued(original, owner, devices, func(c int64) bool { return c <= head && (c <= shared || c > newerHead) })
		}
	}
	g.stale = len(g.Windows) > 0
	if err = m.keepAbsentWindows(g, prior, original, owners); err != nil {
		return nil, err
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

// keepAbsentWindows remembers how far members got who are missing from the
// staged backup. Restoring a newer one later can bring them back.
func (m restoreMerge) keepAbsentWindows(g, prior, original *restoreGuard, staged []string) error {
	if !m.hasPrior {
		return nil
	}
	absent := make(map[string]restoreWindow)
	for _, owner := range m.newerOwners {
		head, err := m.max("newer", "changes", "seq", owner)
		if err != nil {
			return err
		}
		if prior == nil && g.Previous != 0 {
			head += restoreUnknownSpan
		}
		absent[owner] = restoreWindow{0, head}
	}
	for _, from := range []*restoreGuard{prior, original} {
		if from == nil {
			continue
		}
		for owner, w := range from.Windows {
			absent[owner] = absent[owner].join(w)
		}
	}
	for owner, w := range absent {
		if w.Head > w.Floor && !slices.Contains(staged, owner) {
			g.Windows[owner] = w
		}
	}
	return nil
}

func restoredOwners(db *sql.DB, schema string, multi bool) ([]string, error) {
	if !multi {
		return []string{"admin"}, nil
	}
	rows, err := db.Query("SELECT id FROM " + schema + ".users")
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
