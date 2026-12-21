package app

import (
	"time"

	"github.com/Markio520/Cloudy-Music/internal/download"
)

const maxNavHistory = 64

func (a *app) pushHistory(r route) {
	a.history = download.TrimHistory(append(a.history, r), maxNavHistory)
}

func trimMap[K comparable, V any](m map[K]V, limit int, seen func(K) time.Time, keep func(K, V) bool) {
	download.TrimMap(m, limit, seen, keep)
}
