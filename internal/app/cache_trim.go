package app

import (
	"slices"
	"time"
)

const maxNavHistory = 64

func (a *app) pushHistory(r route) {
	a.history = append(a.history, r)
	if n := len(a.history) - maxNavHistory; n > 0 {
		a.history = append(a.history[:0], a.history[n:]...)
	}
}

func trimMap[K comparable, V any](m map[K]V, limit int, seen func(K) time.Time, keep func(K, V) bool) {
	if len(m) <= limit {
		return
	}
	type entry struct {
		k K
		t time.Time
	}
	var drop []entry
	for k, v := range m {
		if !keep(k, v) {
			drop = append(drop, entry{k, seen(k)})
		}
	}
	// Oldest first; never shown counts as oldest.
	slices.SortFunc(drop, func(x, y entry) int { return x.t.Compare(y.t) })
	for _, e := range drop {
		if len(m) <= limit {
			break
		}
		delete(m, e.k)
	}
}
