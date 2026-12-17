package sourcepack

import (
	"bytes"
	"errors"
	"slices"
)

func conflict(a, b []Child) bool {
	for _, c := range a {
		for _, d := range b {
			if overlaps(c, d) {
				return true
			}
		}
	}
	return false
}

func samePublisher(old, next Preview) bool {
	if old.Fingerprint != next.Fingerprint || old.ID != next.ID || old.Format > next.Format {
		return false
	}
	if next.Format == 1 {
		return old.Origin == next.Origin
	}
	for _, c := range old.Sources {
		if c.ID != "legacy" {
			continue
		}
		for _, d := range next.Sources {
			if d.ID == "legacy" {
				return c.Source.Type == d.Source.Type && c.Source.Endpoint == d.Source.Endpoint
			}
		}
		return false
	}
	return true
}

func (e Entry) ValidateUpdate(p Preview) error {
	if !samePublisher(e.highest, p) || !samePublisher(e.Preview, p) {
		return errors.New("签名公钥、包标识、协议或原来源不匹配")
	}
	if p.Subscription != "" && e.Subscription != "" && e.Subscription != p.Subscription {
		return errors.New("订阅地址已变化")
	}
	if compare(p.Version, e.highest.Version) <= 0 && !bytes.Equal(e.highest.raw, p.raw) {
		return errors.New("版本未高于已安装的最高版本")
	}
	return nil
}

func snapshot(rows []record) ([]Entry, error) {
	var entries []Entry
	for _, r := range rows {
		latest, err := verify(r.Latest, r.Subscription)
		if err != nil {
			return nil, err
		}
		e := Entry{Preview: latest, highest: latest, Auto: r.Auto, LastSuccess: r.LastSuccess, RolledBack: r.RolledBack, CanRollback: !r.RolledBack && len(r.Previous) > 0}
		if r.Auto && r.Subscription == "" {
			return nil, errors.New("缺少订阅地址")
		}
		if len(r.Previous) > 0 || r.RolledBack {
			old, err := verify(r.Previous, r.Subscription)
			if err != nil || !samePublisher(old, latest) || compare(old.Version, latest.Version) >= 0 {
				return nil, errors.New("音源包历史版本校验失败")
			}
			if r.RolledBack {
				e.Preview, old = old, latest
			}
			e.Alternate, e.PreviousSource = old.Sources, old.Source
		}
		for _, other := range entries {
			if e.ID == other.ID || conflict(e.Sources, other.Sources) || conflict(e.Sources, other.Alternate) || conflict(e.Alternate, other.Sources) || conflict(e.Alternate, other.Alternate) {
				return nil, errors.New("已安装音源包标识、名称或解析地址冲突")
			}
		}
		e.Sources = slices.Clone(e.Sources)
		r.apply(e.Sources)
		for _, c := range e.Sources {
			if c.Source.Enabled {
				e.Enabled = true
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func (r record) apply(children []Child) {
	rank := func(id string) int {
		if i := slices.Index(r.Order, id); i >= 0 {
			return i
		}
		return len(r.Order)
	}
	slices.SortStableFunc(children, func(a, b Child) int { return rank(a.ID) - rank(b.ID) })
	for i, c := range children {
		children[i].Source.Enabled = r.Switches[c.ID]
		if c.ID == "legacy" {
			children[i].Source.Enabled = r.Enabled
		}
	}
}

func (r *record) set(id string, on bool) {
	if id == "legacy" {
		r.Enabled = on
		return
	}
	if r.Switches == nil {
		r.Switches = make(map[string]bool)
	}
	r.Switches[id] = on
}

func (r *record) reconcile(old, next []Child) {
	for id := range r.Switches {
		if !slices.ContainsFunc(old, func(c Child) bool { return c.ID == id }) {
			delete(r.Switches, id)
		}
	}
	r.Order = nil
	for _, c := range old {
		r.Order = append(r.Order, c.ID)
	}
	for _, c := range next {
		if !slices.Contains(r.Order, c.ID) {
			r.Order = append(r.Order, c.ID)
		}
	}
}

func (s Store) SetAuto(id string, on bool) error {
	return s.change(id, func(r *record, _ Preview) error {
		if r.Subscription == "" {
			return errors.New("此包没有订阅地址")
		}
		r.Auto = on
		return nil
	})
}
func (s Store) SetChild(id, child string, on bool) error {
	return s.change(id, func(r *record, p Preview) error {
		for _, c := range p.Sources {
			if c.ID == child {
				r.set(child, on)
				return nil
			}
		}
		return missing
	})
}
func (s Store) Move(id, child string, delta int) error {
	return s.change(id, func(r *record, p Preview) error {
		r.apply(p.Sources)
		i := slices.IndexFunc(p.Sources, func(c Child) bool { return c.ID == child })
		if i < 0 || delta != 1 && delta != -1 || i+delta < 0 || i+delta >= len(p.Sources) {
			return errors.New("排序位置无效")
		}
		p.Sources[i], p.Sources[i+delta] = p.Sources[i+delta], p.Sources[i]
		r.Order = nil
		for _, c := range p.Sources {
			r.Order = append(r.Order, c.ID)
		}
		return nil
	})
}
