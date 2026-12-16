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

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

type Store struct{ Dir string }
type Entry struct {
	Preview
	Enabled, CanRollback bool
	PreviousSource       customsource.SourceConfig
}
type record struct {
	Latest, Previous    []byte
	Subscription        string
	Enabled, RolledBack bool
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
	var entries []Entry
	for _, r := range rows {
		p, err := verify(r.active(), r.Subscription)
		if err != nil {
			return nil, err
		}
		entry := Entry{Preview: p, Enabled: r.Enabled, CanRollback: !r.RolledBack && len(r.Previous) > 0}
		if len(r.Previous) > 0 {
			other := r.Previous
			if r.RolledBack {
				other = r.Latest
			}
			alternate, err := verify(other, r.Subscription)
			if err != nil || alternate.ID != p.ID || alternate.Fingerprint != p.Fingerprint || alternate.Origin != p.Origin {
				return nil, errors.New("音源包历史版本校验失败")
			}
			entry.PreviousSource = alternate.Source
		}
		entries = append(entries, entry)
	}
	return entries, nil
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
	return s.change(id, func(r *record, _ Preview) error { r.Enabled = on; return nil })
}
func (s Store) Rollback(id string) error {
	return s.change(id, func(r *record, p Preview) error {
		old, err := verify(r.Previous, r.Subscription)
		if r.RolledBack || err != nil || old.ID != id || old.Fingerprint != p.Fingerprint || old.Origin != p.Origin || compare(old.Version, p.Version) >= 0 {
			return errors.New("没有可回滚版本")
		}
		r.RolledBack = true
		return nil
	})
}

func (s Store) Install(p Preview, confirmedFingerprint string) error {
	return s.install(p, confirmedFingerprint, nil)
}

func (s Store) install(p Preview, confirmed string, expected *Preview) error {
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
	found := false
	for i, r := range rows {
		active, err := verify(r.active(), r.Subscription)
		if err != nil {
			return err
		}
		if active.ID != p.ID {
			for _, raw := range [][]byte{r.Latest, r.Previous} {
				if len(raw) == 0 {
					continue
				}
				other, err := verify(raw, r.Subscription)
				if err != nil {
					return err
				}
				if other.Source.Endpoint == p.Source.Endpoint {
					return errors.New("解析地址已被其他包使用")
				}
			}
			continue
		}
		found = true
		if expected != nil && (!bytes.Equal(active.raw, expected.raw) || active.Subscription != expected.Subscription) {
			return errors.New("订阅已变化，请重新刷新")
		}
		if active.Fingerprint != p.Fingerprint || active.Origin != p.Origin {
			return errors.New("更新的签名公钥或来源已变化")
		}
		if p.Subscription != "" && r.Subscription != "" && r.Subscription != p.Subscription {
			return errors.New("订阅地址已变化")
		}
		latest, err := verify(r.Latest, r.Subscription)
		if err != nil {
			return err
		}
		if compare(p.Version, latest.Version) <= 0 {
			if bytes.Equal(r.Latest, p.raw) {
				if p.Subscription != "" {
					rows[i].Subscription = p.Subscription
				}
				rows[i].RolledBack = false
				continue
			}
			return errors.New("版本未高于已安装的最高版本")
		}
		rows[i].Previous = r.active()
		rows[i].Latest = p.raw
		rows[i].RolledBack = false
		if p.Subscription != "" {
			rows[i].Subscription = p.Subscription
		}
	}
	if !found {
		if expected != nil {
			return missing
		}
		if p.Fingerprint != confirmed {
			return errors.New("请核对发布者完整 SHA-256 公钥指纹")
		}
		rows = append(rows, record{Latest: p.raw, Subscription: p.Subscription})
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
		return s.install(p, "", &e.Preview)
	}
	return missing
}
