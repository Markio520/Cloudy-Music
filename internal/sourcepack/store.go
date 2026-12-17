package sourcepack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

type Store struct{ Dir string }
type Entry struct {
	Preview
	Enabled, CanRollback bool
	PreviousSource       customsource.SourceConfig
	Alternate            []Child
	Auto, RolledBack     bool
	LastSuccess          int64
	highest              Preview
}
type record struct {
	Latest, Previous    []byte
	Subscription        string
	Enabled, RolledBack bool
	Auto                bool            `json:",omitempty"`
	LastSuccess         int64           `json:",omitempty"`
	Order               []string        `json:",omitempty"`
	Switches            map[string]bool `json:",omitempty"`
}

func (r record) active() []byte {
	if r.RolledBack {
		return r.Previous
	}
	return r.Latest
}

var storeMu sync.Mutex

const storeLimit = 32 << 20

func (s Store) path() string { return filepath.Join(s.Dir, "sourcepacks.json") }

func (s Store) load() ([]record, error) {
	if s.Dir == "" {
		return nil, errors.New("缺少音源包目录")
	}
	f, err := os.Open(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, storeLimit+1))
	var rows []record
	if err != nil || len(b) > storeLimit || json.Unmarshal(b, &rows) != nil {
		return nil, errors.New("音源包存储损坏")
	}
	return rows, nil
}

// Replace the entire snapshot, including the rollback slot, in one rename.
func (s Store) save(rows []record) error {
	b, err := json.Marshal(rows)
	if err != nil || len(b) > storeLimit {
		return errors.New("音源包存储超过 32 MiB")
	}
	if err = os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.Dir, ".packs-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.path())
}

func (s Store) List() ([]Entry, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	rows, err := s.load()
	if err != nil {
		return nil, err
	}
	return snapshot(rows)
}

var missing = errors.New("未安装此音源包")

func (s Store) change(id string, edit func(*record, Preview) error) error {
	storeMu.Lock()
	defer storeMu.Unlock()
	rows, err := s.load()
	if err != nil {
		return err
	}
	for i, r := range rows {
		p, err := verify(r.active(), r.Subscription)
		if err != nil {
			return err
		}
		if p.ID != id {
			continue
		}
		if edit == nil {
			return s.save(slices.Delete(rows, i, i+1))
		}
		if err = edit(&rows[i], p); err != nil {
			return err
		}
		return s.save(rows)
	}
	return missing
}

func (s Store) Uninstall(id string) error { return s.change(id, nil) }
func (s Store) SetEnabled(id string, on bool) error {
	return s.change(id, func(r *record, p Preview) error {
		for _, c := range p.Sources {
			r.set(c.ID, on)
		}
		return nil
	})
}
func (s Store) Rollback(id string) error {
	return s.change(id, func(r *record, p Preview) error {
		old, err := verify(r.Previous, r.Subscription)
		if r.RolledBack || err != nil || !samePublisher(old, p) || compare(old.Version, p.Version) >= 0 {
			return errors.New("没有可回滚版本")
		}
		r.RolledBack = true
		return nil
	})
}

func (s Store) Install(p Preview, confirmedFingerprint string) error {
	return s.install(context.Background(), p, confirmedFingerprint, nil, false)
}

// Update commits exactly the preview compared to the entry the user reviewed.
// A vanished subscription is never created by an update.
func (s Store) Update(ctx context.Context, e Entry, p Preview, approve bool) error {
	return s.install(ctx, p, "", &e, approve)
}

func (s Store) install(ctx context.Context, p Preview, confirmed string, expected *Entry, approve bool) error {
	p, err := verify(p.raw, p.Subscription)
	if err != nil {
		return err
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	rows, err := s.load()
	if err != nil {
		return err
	}
	entries, err := snapshot(rows)
	if err != nil {
		return err
	}
	found := false
	for i, e := range entries {
		if e.ID != p.ID {
			if conflict(p.Sources, e.Sources) || conflict(p.Sources, e.Alternate) {
				return errors.New("名称或解析地址已被其他包使用")
			}
			continue
		}
		found = true
		r := &rows[i]
		if expected != nil && (!bytes.Equal(e.raw, expected.raw) || e.Subscription != expected.Subscription || e.Auto != expected.Auto || !bytes.Equal(e.highest.raw, expected.highest.raw)) {
			return errors.New("订阅已变化，请重新刷新")
		}
		if err := e.ValidateUpdate(p); err != nil {
			return err
		}
		if len(p.Changes(e.Preview)) > 0 && !approve {
			return errors.New("请先确认新增的子源、主机或权限")
		}
		if !bytes.Equal(r.Latest, p.raw) {
			r.Previous = r.active()
			r.Latest = p.raw
		}
		r.RolledBack = false
		if p.Subscription != "" {
			r.Subscription = p.Subscription
			r.LastSuccess = time.Now().Unix()
		}
		r.reconcile(e.Sources, p.Sources)
	}
	if !found {
		if expected != nil {
			return missing
		}
		if p.Fingerprint != confirmed {
			return errors.New("请核对发布者完整 SHA-256 公钥指纹")
		}
		r := record{Latest: p.raw, Subscription: p.Subscription}
		if p.Subscription != "" {
			r.LastSuccess = time.Now().Unix()
		}
		rows = append(rows, r)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.save(rows)
}

func (s Store) Refresh(ctx context.Context, id string) error {
	entries, err := s.List()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.ID != id {
			continue
		}
		if e.Subscription == "" {
			return errors.New("此包没有订阅地址")
		}
		p, err := Fetch(ctx, e.Subscription)
		if err != nil {
			return err
		}
		if p.ID != id {
			return errors.New("订阅返回了不同的音源包")
		}
		return s.Update(ctx, e, p, false)
	}
	return missing
}
