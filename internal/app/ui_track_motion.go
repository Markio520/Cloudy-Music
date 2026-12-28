package app

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"time"

	"github.com/egoist/mygo/ui"
)

type trackRowLayout struct {
	route     route
	first     *model.Track
	rows      int
	groupH    float32
	keys      []any
	positions []float32
}

// Cache the identities and content positions, rather than rebuilding a
// map of a long favorite list on every animation frame.
func (a *app) movingTrackRows(c *ui.Context, tracks []model.Track, items []int, groups []albumGroup, rows int) []float32 {
	var first *model.Track
	if len(tracks) > 0 {
		first = &tracks[0]
	}
	l, groupH := &a.trackLayout, a.albumTitleH(c, true)
	if l.route != a.route || l.first != first || l.rows != rows || l.groupH != groupH || l.keys == nil {
		*l = trackRowLayout{route: a.route, first: first, rows: rows, groupH: groupH, keys: make([]any, rows), positions: make([]float32, len(items))}
		l.keys[0] = "header"
		seen := map[[2]int64]int{}
		top := float32(0)
		for n, item := range items {
			l.positions[n] = top
			if item < 0 {
				g := -1 - item
				l.keys[n+1] = "group:" + groups[g].key
				top += a.albumTitleH(c, g == 0)
			} else {
				t := tracks[item]
				id := [2]int64{t.ID, t.ProgramID}
				l.keys[n+1] = struct {
					ID         [2]int64
					Occurrence int
				}{id, seen[id]}
				seen[id]++
				top += 54
			}
		}
		for n := len(items) + 1; n < rows; n++ {
			l.keys[n] = n
		}
	}
	keys := l.keys
	a.trackList.Key = func(n int) any { return keys[n] }
	a.trackList.KeepOffset = true
	return l.positions
}

type trackRowPlace struct {
	top      float32
	revision int
}

// A surviving song keeps its old visual position, then slides into the gap
// left by an unlike. A later edit can retarget an unfinished move. part is
// how far it stands aside for a song dragged past it: let go there, the rows
// are where they stood aside to already.
func (a *app) trackRowShift(row ui.Element, top, part float32) float32 {
	place := ui.Local(row, "song-place", func() trackRowPlace { return trackRowPlace{top, a.library.revision} })
	anim := ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(0.22, 0.8, 0.25, 1)}
	if a.songDrag.on {
		anim = motionLand
	}
	shift := row.AnimateTo("song-shift", part, anim)
	// Songs leaving move the rows after them themselves (track_leave.go).
	if a.motion == motionFull && place.revision != a.library.revision && place.top != top && !a.tracksLeaving {
		row.Jump("song-shift", shift+place.top-top)
		shift = row.AnimateTo("song-shift", part, anim)
	} else if a.motion != motionFull {
		row.Jump("song-shift", part)
		shift = part
	}
	*place = trackRowPlace{top, a.library.revision}
	return shift
}
