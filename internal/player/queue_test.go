package player

import (
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// queued returns a player with tracks of ids queued, the one at at playing,
// without loading it.
func queued(at int, ids ...int64) *Player {
	p := New(func(func()) {})
	for i, id := range ids {
		p.queue = append(p.queue, model.Track{ID: id})
		p.order = append(p.order, i)
	}
	p.at = at
	t := p.queue[at]
	p.track = &t
	return p
}

// playOrder is the IDs of the queue in play order.
func playOrder(p *Player) []int64 {
	var out []int64
	for _, k := range p.order {
		out = append(out, p.queue[k].ID)
	}
	return out
}

// Songs asked to play next go right after the one playing, in their order;
// one already queued moves there rather than playing twice.
func TestPlayNext(t *testing.T) {
	p := queued(1, 1, 2, 3, 4)
	n := p.PlayNext([]model.Track{{ID: 9}, {ID: 4}, {ID: 2}})
	if n != 2 {
		t.Errorf("placed %d, want 2: the song playing stays where it is", n)
	}
	if got := playOrder(p); !slices.Equal(got, []int64{1, 2, 9, 4, 3}) {
		t.Errorf("order %v", got)
	}
	if p.queue[p.order[p.at]].ID != 2 {
		t.Errorf("playing %d, want 2", p.queue[p.order[p.at]].ID)
	}
}

func TestPlaceNextShuffledDuplicates(t *testing.T) {
	p := queued(2, 1, 2, 3, 4, 1, 5)
	p.order = []int{4, 3, 2, 1, 0, 5}
	n := p.placeNext([]model.Track{
		{ID: 4, PinnedSource: "first"}, {ID: 9}, {ID: 1}, {ID: 3},
		{ID: 4, PinnedSource: "second"}, {ID: 9}, {ID: 2},
	})
	if n != 4 || p.at != 1 || p.queue[3].PinnedSource != "first" ||
		!slices.Equal(p.order, []int{4, 2, 3, 6, 0, 1, 5}) {
		t.Fatalf("placed %d at %d, order %v, pin %q", n, p.at, p.order, p.queue[3].PinnedSource)
	}
}

func BenchmarkPlaceNextBatch(b *testing.B) {
	const size = 10000
	p := &Player{queue: make([]model.Track, size), order: make([]int, size), at: size / 2}
	tracks := make([]model.Track, size)
	for i := range p.queue {
		p.queue[i].ID = int64(i + 1)
		tracks[size-1-i] = p.queue[i]
	}
	p.track = &p.queue[p.at]
	b.ReportAllocs()
	for b.Loop() {
		p.at = size / 2
		for i := range p.order {
			p.order[i] = i
		}
		if n := p.placeNext(tracks); n != size-1 || p.at != 0 || p.order[0] != size/2 {
			b.Fatal("lost current track or queue items")
		}
	}
}

// Removing a song keeps the one playing; the song playing cannot go.
func TestRemoveAt(t *testing.T) {
	p := queued(2, 1, 2, 3, 4)
	if p.RemoveAt(2) {
		t.Error("removed the song playing")
	}
	if !p.RemoveAt(0) {
		t.Fatal("did not remove the first")
	}
	if got := playOrder(p); !slices.Equal(got, []int64{2, 3, 4}) {
		t.Errorf("order %v", got)
	}
	if p.queue[p.order[p.at]].ID != 3 {
		t.Errorf("playing %d, want 3", p.queue[p.order[p.at]].ID)
	}
}

// Dragged rows land before the row they are dropped on, and the song
// playing goes on being the one marked.
func TestReorder(t *testing.T) {
	p := queued(1, 1, 2, 3, 4, 5)
	p.Reorder([]int{3, 4}, 1)
	if got := playOrder(p); !slices.Equal(got, []int64{1, 4, 5, 2, 3}) {
		t.Errorf("order %v", got)
	}
	if p.queue[p.order[p.at]].ID != 2 {
		t.Errorf("playing %d, want 2", p.queue[p.order[p.at]].ID)
	}
	p.Reorder([]int{0}, 5)
	if got := playOrder(p); !slices.Equal(got, []int64{4, 5, 2, 3, 1}) {
		t.Errorf("to the end: order %v", got)
	}
}

// Clearing what is to come leaves the song playing alone.
func TestClearUpcoming(t *testing.T) {
	p := queued(2, 1, 2, 3, 4)
	p.ClearUpcoming()
	if got := playOrder(p); !slices.Equal(got, []int64{3}) || p.at != 0 {
		t.Errorf("order %v at %d", got, p.at)
	}
}

func TestClear(t *testing.T) {
	p := queued(2, 1, 2, 3, 4)
	p.track = &p.queue[p.order[p.at]]
	p.Clear()
	if len(p.Queue()) != 0 || p.Current() != nil || p.at != -1 || p.Playing() {
		t.Errorf("left %d songs, current %v, at %d", len(p.Queue()), p.Current(), p.at)
	}
}
