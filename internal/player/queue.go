package player

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"slices"
	"time"
)

// The queue as the listener edits it: in play order, as Now Playing lists
// it. Positions are of the play order, not of the queue as it was given.

// PlayNext puts tracks right after the one playing, in their order: those
// already queued move there, the others join the queue. With nothing
// playing, the first of them starts. It returns how many it placed.
func (p *Player) PlayNext(tracks []model.Track) int {
	placed := p.placeNext(tracks)
	if placed > 0 {
		if p.track == nil {
			p.load(max(p.at, 0))
		} else {
			p.sync()
		}
	}
	return placed
}

// A mirror choice changes how the same queue entry plays. A different
// source/key or local file can share a numeric ID and needs its own entry.
type QueueKey struct {
	id, program       int64
	source, key, path string
}

// QueueIdentity keys both the playback queue and its visible rows.
func QueueIdentity(t *model.Track) QueueKey {
	return QueueKey{t.ID, t.ProgramID, t.SourceID, t.SourceKey, t.LocalPath}
}

// placeNext puts tracks in the queue without starting playback.
func (p *Player) placeNext(tracks []model.Track) int {
	if len(tracks) == 0 {
		return 0
	}
	var cur QueueKey
	if p.track != nil {
		cur = QueueIdentity(p.track)
	}
	// Index only the requested keys. Scanning backwards keeps the first
	// queue entry when a playlist contains the same song more than once.
	requested := make(map[QueueKey]int, len(tracks))
	for i := range tracks {
		if key := QueueIdentity(&tracks[i]); key != cur {
			requested[key] = -1
		}
	}
	if len(requested) == 0 {
		return 0
	}
	for k := len(p.queue) - 1; k >= 0; k-- {
		key := QueueIdentity(&p.queue[k])
		if _, ok := requested[key]; ok {
			requested[key] = k
		}
	}
	picked := make([]int, 0, len(requested))
	var moving []bool
	for i := range tracks {
		t := &tracks[i]
		key := QueueIdentity(t)
		k, ok := requested[key]
		if !ok {
			continue
		}
		delete(requested, key)
		if k < 0 {
			p.queue = append(p.queue, *t)
			k = len(p.queue) - 1
		} else {
			if t.PinnedSource != "" {
				p.queue[k] = *t
			}
			if moving == nil {
				moving = make([]bool, len(p.queue))
			}
			moving[k] = true
		}
		picked = append(picked, k)
	}
	if moving != nil {
		kept, at := p.order[:0], p.at
		for pos, k := range p.order {
			if !moving[k] {
				kept = append(kept, k)
			} else if pos < at {
				p.at--
			}
		}
		p.order = kept
	}
	p.order = slices.Insert(p.order, p.at+1, picked...)
	return len(picked)
}

// PlayNow plays t at once, put right after the track that was playing,
// and leaves what was to come as it was: a song picked from a search is
// heard now without the queue being replaced by the search's results. A
// radio playing ends, as a queue of its own does. t playing already goes
// on, from where it is.
func (p *Player) PlayNow(t model.Track) {
	p.playNow(t, -1)
}

// PlayNowAt plays t from an explicit point, including when it is already current.
func (p *Player) PlayNowAt(t model.Track, from time.Duration) {
	p.playNow(t, max(from, 0))
}

func (p *Player) playNow(t model.Track, from time.Duration) {
	p.choose()
	p.endRadio()
	if len(p.order) == 0 {
		p.playQueue([]model.Track{t}, 0, max(from, 0))
		return
	}
	if p.track != nil && QueueIdentity(p.track) == QueueIdentity(&t) {
		// Switching mirrors keeps the queue position and any explicit seek.
		if t.PinnedSource != "" && t.PinnedSource != p.track.PinnedSource {
			if from < 0 {
				from = p.Position()
			}
			p.queue[p.order[p.at]] = t
			p.loadSkipping(p.at, 0, true, from, 1)
			return
		}
		if from >= 0 {
			if !p.playing && !p.loading && p.out == nil {
				p.loadSkipping(p.at, 0, true, from, 1)
				return
			}
			p.Seek(from)
			if !p.playing && p.out != nil {
				p.resume(false)
				return
			}
		}
		if !p.playing {
			p.TogglePlay()
		}
		return
	}
	if p.placeNext([]model.Track{t}) > 0 {
		p.loadSkipping(p.at+1, 0, true, max(from, 0), 1)
	}
}

// RemoveAt takes the track at pos of the play order out of the queue. The
// track playing stays: there is nothing to play in its place.
func (p *Player) RemoveAt(pos int) bool {
	if pos < 0 || pos >= len(p.order) || pos == p.at {
		return false
	}
	k := p.order[pos]
	p.order = slices.Delete(p.order, pos, pos+1)
	p.queue = slices.Delete(p.queue, k, k+1)
	for i, v := range p.order {
		if v > k {
			p.order[i] = v - 1
		}
	}
	if pos < p.at {
		p.at--
	}
	p.refill()
	p.sync()
	return true
}

// Reorder moves the tracks at rows of the play order, in their order, to
// before the track at to, or to the end for len(order), as a list dragged
// says: the track playing goes on playing where it lands.
func (p *Player) Reorder(rows []int, to int) {
	if len(rows) == 0 {
		return
	}
	moving := map[int]bool{}
	var moved []int
	for _, r := range rows {
		if r >= 0 && r < len(p.order) && !moving[r] {
			moving[r] = true
			moved = append(moved, p.order[r])
		}
	}
	cur := -1
	if p.at >= 0 && p.at < len(p.order) {
		cur = p.order[p.at]
	}
	kept := make([]int, 0, len(p.order))
	at := 0
	for i, v := range p.order {
		if i == to {
			at = len(kept)
		}
		if !moving[i] {
			kept = append(kept, v)
		}
	}
	if to >= len(p.order) {
		at = len(kept)
	}
	p.order = slices.Insert(kept, at, moved...)
	if cur >= 0 {
		p.at = slices.Index(p.order, cur)
	}
	p.refill()
	p.sync()
}

// ClearUpcoming leaves only the track playing in the queue, and ends a
// radio, which would only fill it again.
func (p *Player) ClearUpcoming() {
	if p.radio != "" || p.feed != nil {
		p.endRadio()
	}
	if p.track == nil || p.at < 0 || p.at >= len(p.order) {
		p.queue, p.order, p.at = nil, nil, -1
		p.sync()
		return
	}
	p.queue = []model.Track{p.queue[p.order[p.at]]}
	p.order, p.at = []int{0}, 0
	p.sync()
}

// Clear empties the queue, the track playing too: the music stops, and
// nothing is left to play until something is chosen again. A radio ends.
func (p *Player) Clear() {
	if p.Leaving != nil && p.track != nil {
		p.Leaving()
	}
	if p.radio != "" || p.feed != nil {
		p.endRadio()
	}
	p.tellListened(false)
	if n := p.pre; n != nil {
		p.pre = nil
		n.discard()
	}
	p.disarm()
	p.endFade, p.endWait, p.fadeInNext, p.startAt = 0, 0, 0, 0
	p.crossNext, p.crossing, p.again = nil, nil, 0
	p.stop()
	p.queue, p.order, p.at = nil, nil, -1
	p.track, p.playing, p.err, p.awaiting = nil, false, "", false
	p.lyrics, p.lyricsLoaded = nil, false
	p.cover, p.coverOf = nil, 0
	p.sync()
}

// SetPrivileges gives the queued songs whose IDs by has the privileges it
// has for them: what the listener may play changes with their membership,
// and a queue kept from an earlier run says what was so then.
func (p *Player) SetPrivileges(by map[int64]model.Privilege) {
	set := func(t *model.Track) {
		if pr, ok := by[t.ID]; ok && t.ID > 0 && t.ProgramID == 0 {
			t.Privilege = &pr
		}
	}
	for i := range p.queue {
		set(&p.queue[i])
	}
	if p.track != nil {
		set(p.track)
	}
}
