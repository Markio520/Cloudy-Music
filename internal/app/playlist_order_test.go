package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A local snapshot in explicit ordering mode exercises the row gestures without a server.
func orderTestApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.restored = true
	pl := model.Playlist{ID: 10, Name: "通勤", TrackCount: 5}
	for i := int64(1); i <= 5; i++ {
		pl.Tracks = append(pl.Tracks, model.Track{ID: i, Name: fmt.Sprintf("歌曲 %d", i), Artists: []model.Artist{{Name: "歌手"}}, Duration: 200000})
	}
	a.library.lists = []model.Playlist{pl}
	a.library.commands = make(chan libraryCommand, 8)
	a.route = route{page: pagePlaylist, id: 10}
	a.motion = motionOff
	a.startOrder(a.localPlaylist(10))
	return a
}
func listed(a *app) (ids []int64) {
	for _, tr := range a.localPlaylist(10).Tracks {
		ids = append(ids, tr.ID)
	}
	return ids
}

// dragSong drags the row of song from to to a little under the row of song to.
func dragSong(t *testing.T, tt *ui.Tester, from, to string) {
	t.Helper()
	f, ok := tt.Find(from)
	g, ok2 := tt.Find(to)
	if !ok || !ok2 {
		t.Fatalf("no rows %q, %q in %q", from, to, tt.Texts())
	}
	y := g.Y + g.H/2 + 8
	tt.Press(f.X, f.Y+f.H/2)
	for k := 1; k <= 4; k++ {
		tt.Move(f.X, f.Y+f.H/2+(y-f.Y-f.H/2)*float32(k)/4)
	}
	tt.Frame()
	tt.Frame()
	tt.Release(f.X, y)
	tt.Frame()
}

// A song dragged in the listener's own playlist goes there at once, and
// the press plays nothing.
func TestDragSongInPlaylist(t *testing.T) {
	a := orderTestApp(t)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	dragSong(t, tt, "歌曲 1", "歌曲 3")
	if got := listed(a); !slices.Equal(got, []int64{2, 3, 1, 4, 5}) {
		t.Fatalf("listed %v %+v", got, a.songDrag)
	}
	if a.pl.Current() != nil {
		t.Error("the drag played a song")
	}
}

// Of songs chosen, dragging one moves them all, in their order.
func TestDragChosenSongs(t *testing.T) {
	a := orderTestApp(t)
	a.startOrder(a.localPlaylist(10))
	a.batch.selected = map[trackKey]bool{keyOfTrack(&model.Track{ID: 1}): true, keyOfTrack(&model.Track{ID: 3}): true}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	dragSong(t, tt, "歌曲 3", "歌曲 4")
	if got := listed(a); !slices.Equal(got, []int64{2, 4, 1, 3, 5}) {
		t.Fatalf("listed %v", got)
	}
	if len(a.batch.selected) != 2 {
		t.Errorf("chosen %v", a.batch.selected)
	}
}

// Sorted, searched, or not their own, a playlist's songs stay.
func TestNotOrderable(t *testing.T) {
	a := orderTestApp(t)
	tracks := a.localPlaylist(10).Tracks
	a.plView.route = a.route
	if a.orderable(tracks) == nil {
		t.Fatal("their own cannot be ordered")
	}
	a.plView.sort = 1
	if a.orderable(tracks) != nil {
		t.Error("sorted by name")
	}
	a.plView.sort, a.plView.query = 0, "歌"
	if a.orderable(tracks) != nil {
		t.Error("searched")
	}
	a.plView.query = ""
	a.library.lists = nil
	if a.orderable(tracks) != nil {
		t.Error("not theirs")
	}
}

// Let go where it was, or given up with Escape, nothing is sent.
func TestDragGivenUp(t *testing.T) {
	a := orderTestApp(t)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	f, _ := tt.Find("歌曲 1")
	tt.Press(f.X, f.Y+8)
	tt.Move(f.X, f.Y+20)
	tt.Move(f.X, f.Y+10)
	tt.Release(f.X, f.Y+10)
	tt.Frame()
	tt.Press(f.X, f.Y+8)
	tt.Move(f.X, f.Y+30)
	tt.Move(f.X, f.Y+130)
	tt.Frame()
	tt.Frame()
	if !a.songDrag.moving() || a.songDrag.slot != 2 {
		t.Fatalf("dragging %+v", a.songDrag)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Release(f.X, f.Y+130)
	for range 90 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if got := listed(a); !slices.Equal(got, []int64{1, 2, 3, 4, 5}) || a.songDrag.on {
		t.Fatalf("listed %v, %+v", got, a.songDrag)
	}
}

// The songs the one dragged passes make room for it where it goes, and it
// settles there.
func TestDragMakesRoom(t *testing.T) {
	a := orderTestApp(t)
	a.motion = motionFull
	tt := ui.NewTester(a.view, 1200, 900)
	tick := func(n int) {
		for range n {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	tick(60)
	f, _ := tt.Find("歌曲 2")
	tt.Press(f.X, f.Y+8)
	tt.Move(f.X, f.Y+20)
	tt.Move(f.X, f.Y+8+2*songRowH)
	tick(60)
	for i, want := range []int{0, 0, -1, -1, 0} {
		if got := a.songDrag.part(i); got != want {
			t.Errorf("song %d stands %d aside, want %d", i+1, got, want)
		}
	}
	tt.Release(f.X, f.Y+8+2*songRowH)
	tick(2)
	if !a.songDrag.settling {
		t.Fatal("does not settle")
	}
	tick(90)
	if a.songDrag.on {
		t.Fatalf("settles on: %+v", a.songDrag)
	}
	g, ok := tt.Find("歌曲 2")
	if d := g.Y - f.Y; !ok || d < 2*songRowH-1 || d > 2*songRowH+1 {
		t.Errorf("settled %v lower, %v", d, ok)
	}
}

// Ambiguous IDs must never replace one recording with another on a drag.
func TestReorderAmbiguousIDs(t *testing.T) {
	pl := model.Playlist{Tracks: []model.Track{{ID: 1, Name: "A"}, {ID: 1, Name: "B"}, {ID: 2}}}
	if reorderTracks(&pl, []int64{1}, model.AtEnd) || pl.Tracks[0].Name != "A" || pl.Tracks[1].Name != "B" {
		t.Fatal("reordered ambiguous IDs")
	}
}

// Unlisted songs do not affect a visible subsequence.
func TestListedIn(t *testing.T) {
	tracks := []model.Track{{ID: 1}, {ID: 3}}
	if !listedIn(tracks, []int64{1, 2, 3}) {
		t.Error("a song not listed is in the way")
	}
	if listedIn(tracks, []int64{3, 2, 1}) || listedIn(tracks, []int64{1, 2}) {
		t.Error("in another order")
	}
}
