package app

import (
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A repeated submission refreshes the results even when the route stays put.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	a.rememberSearch(q)
	r := route{page: pageSearch, query: q}
	if r == a.route {
		a.nowPlaying = false
		a.queryCatalog(q)
		return
	}
	a.open(r)
}

// Older library records may identify the song a recording covers.
// Only promote an unambiguous match already present in the same source.
// New sources rank explicit credits before returning their results.
func originalFirst(songs []model.Track) *model.Track {
	type credit struct {
		source string
		id     int64
	}
	var best credit
	var counts map[credit]int
	for _, tr := range songs {
		if tr.Origin == nil || tr.Origin.ID == 0 {
			continue
		}
		if counts == nil {
			counts = make(map[credit]int)
		}
		k := credit{tr.SourceID, tr.Origin.ID}
		counts[k]++
		if counts[k] > counts[best] {
			best = k
		}
	}
	if best.id == 0 {
		return nil
	}
	at := -1
	for i, tr := range songs {
		if tr.SourceID == best.source && tr.ID == best.id {
			if at >= 0 {
				return nil
			}
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	original := songs[at]
	copy(songs[1:at+1], songs[:at])
	songs[0] = original
	return &songs[0]
}

func (a *app) isSearchOriginal(tr *model.Track) bool {
	if tr == nil {
		return false
	}
	if t := a.catalog.original; t != nil && t.ID == tr.ID && t.SourceID == tr.SourceID && t.SourceKey == tr.SourceKey && t.LocalPath == tr.LocalPath {
		return true
	}
	if tr.SourceID == "" || tr.SourceKey == "" {
		return false
	}
	t, ok := a.pl.CustomSources.Load().Recent(tr.ID)
	return ok && t.Original && t.SourceID == tr.SourceID && t.Key == tr.SourceKey
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
}
