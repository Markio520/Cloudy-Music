package sourcepack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const maxRestoreBackups = 5

var (
	lastRestoreSeq int64
	saveStore      = func(s Store, rows []record) error { return s.save(rows) }
)

// Layout deliberately carries no URLs, subscription state or executable trust.
type Layout struct {
	ID, Fingerprint string
	Children        []Switch
	// Off turns off every source of the package, also those Children leaves out.
	Off bool
}
type Switch struct {
	ID      string
	Enabled bool
}

// RestoreLayout applies only the intersection of previously authorized sources.
// A remote backup may turn a source off, but can never authorize or enable it.
func (s Store) RestoreLayout(layout []Layout) error {
	return s.restoreLayout(layout, nil)
}

// RestoreMissing inserts exactly one reviewed signed package, ordered by
// profile priority. A raced installation must never become an update.
// Reordering does not change switches on any pre-existing package.
func (s Store) RestoreMissing(layout []Layout, preview Preview) error {
	return s.restoreLayout(layout, &preview)
}

func (s Store) restoreLayout(layout []Layout, add *Preview) error {
	storeMu.Lock()
	defer storeMu.Unlock()
	rows, err := s.load()
	if err != nil {
		return err
	}
	if add != nil {
		verified, err := verify(add.raw, "")
		if err != nil || add.Subscription != "" || add.ID != verified.ID || add.Fingerprint != verified.Fingerprint {
			return errors.New("音源包签名或标识无效")
		}
		i := slices.IndexFunc(layout, func(item Layout) bool { return item.ID == verified.ID })
		if i < 0 || layout[i].Fingerprint != verified.Fingerprint {
			return errors.New("发布者与恢复预览不一致")
		}
		rows = append(rows, record{Latest: verified.raw})
	}
	entries, err := snapshot(rows)
	if err != nil {
		return err
	}
	var ordered []record
	used := make(map[int]bool)
	for _, item := range layout {
		i := slices.IndexFunc(entries, func(e Entry) bool { return e.ID == item.ID && e.Fingerprint == item.Fingerprint })
		if i < 0 || used[i] {
			continue
		}
		used[i] = true
		r := rows[i]
		if add != nil && add.ID != item.ID {
			ordered = append(ordered, r)
			continue
		}
		r.Order = nil
		for _, child := range item.Children {
			if slices.Contains(r.Order, child.ID) || !slices.ContainsFunc(entries[i].Sources, func(c Child) bool { return c.ID == child.ID }) {
				continue
			}
			r.Order = append(r.Order, child.ID)
			if !child.Enabled {
				r.set(child.ID, false)
			}
		}
		for _, c := range entries[i].Sources {
			if !slices.Contains(r.Order, c.ID) {
				r.Order = append(r.Order, c.ID)
			}
			if item.Off {
				r.set(c.ID, false)
			}
		}
		ordered = append(ordered, r)
	}
	if len(ordered) == 0 {
		return errors.New("没有可匹配的已安装音源包")
	}
	for i, row := range rows {
		if !used[i] {
			ordered = append(ordered, row)
		}
	}
	if _, err = snapshot(ordered); err != nil {
		return err
	}
	// Keep a local pre-restore copy. Never export this file to the server.
	if err = os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	data, err := os.ReadFile(s.path())
	if add != nil && errors.Is(err, os.ErrNotExist) {
		data, err = []byte("[]"), nil
	}
	if err != nil {
		return err
	}
	seq := time.Now().UnixNano()
	if seq <= lastRestoreSeq {
		seq = lastRestoreSeq + 1
	}
	lastRestoreSeq = seq
	file, err := os.CreateTemp(s.Dir, fmt.Sprintf(".before-restore-%020d-*.json", seq))
	if err != nil {
		return err
	}
	backupPath := file.Name()
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(backupPath)
		return err
	}
	if err = saveStore(s, ordered); err != nil {
		_ = os.Remove(backupPath)
		return err
	}
	pruneRestoreBackups(s.Dir, backupPath, maxRestoreBackups)
	return nil
}

func pruneRestoreBackups(dir, keepPath string, limit int) {
	if limit <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	keepName := filepath.Base(keepPath)
	type backup struct {
		name    string
		modTime time.Time
	}
	var list []backup
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, ".before-restore-") || !strings.HasSuffix(name, ".json") || name == keepName {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		list = append(list, backup{name: name, modTime: info.ModTime()})
	}
	keepOthers := limit - 1
	if len(list) <= keepOthers {
		return
	}
	slices.SortFunc(list, func(a, b backup) int {
		if c := b.modTime.Compare(a.modTime); c != 0 {
			return c
		}
		return strings.Compare(b.name, a.name)
	})
	for _, old := range list[keepOthers:] {
		_ = os.Remove(filepath.Join(dir, old.name))
	}
}
