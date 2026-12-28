package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// The rows of a list with rows leaving are its items and those, each
// before the item that was after it.
func TestLeaveRowOrder(t *testing.T) {
	// Items 0..3 left; one leaving before item 1, two before item 3.
	ls := []*rowLeave{{at: 1, key: "a"}, {at: 3, key: "b"}, {at: 3, key: "c"}}
	want := []any{0, "a", 1, 2, "b", "c", 3}
	for r, w := range want {
		item, l := leaveRow(ls, r)
		got := any(item)
		if l != nil {
			got = l.key
		}
		if got != w {
			t.Errorf("row %d shows %v, want %v", r, got, w)
		}
	}
	// Noted as taken out together, by where they were.
	a := newTestApp()
	a.motion = motionFull
	a.rowsLeave("x", time.Now(), rowGone{index: 4, key: "e"}, rowGone{index: 1, key: "b"}, rowGone{index: 2, key: "c"})
	var at []int
	for _, l := range a.leaves["x"] {
		at = append(at, l.at)
	}
	if fmt.Sprint(at) != "[1 1 2]" {
		t.Errorf("before items %v, want [1 1 2]", at)
	}
}

// queueApp is an app playing the first of n songs, its queue shown.
func queueApp(n int) (*app, *ui.Tester) {
	a := playerBarLayoutApp()
	var songs []model.Track
	for i := range n {
		songs = append(songs, model.Track{ID: int64(100 + i), Name: fmt.Sprintf("第 %d 首", i+1), Artists: []model.Artist{{Name: "某人"}},
			Album: model.Album{PicURL: "bar-cover"}, Duration: 200000})
	}
	a.pl.Cue(songs)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Size(420, 640).Background(ui.RGBA(28, 28, 32, 1)).Children(func() { a.queuePane(c) })
	}, 420, 640)
	tt.Frame()
	tt.Frame()
	return a, tt
}

// Taken out of the queue, a song is gone at once, its row fading where it
// was as the rows after it close up, and gone too once they have.
func TestQueueRowLeaves(t *testing.T) {
	a, tt := queueApp(6)
	a.motion = motionFull
	r, ok := tt.Find("第 3 首")
	if !ok {
		t.Fatal("no row of 第 3 首")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("从播放队列移除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := len(a.pl.Queue()); n != 5 {
		t.Fatalf("%d songs left, want 5", n)
	}
	if len(a.leaves["queue"]) != 1 {
		t.Fatal("its row does not leave")
	}
	next, _ := tt.Find("第 4 首")
	if next.Y <= r.Y+1 {
		t.Errorf("the next row is at %v at once, where it was %v", next.Y, r.Y)
	}
	for range 10 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
	if len(a.leaves["queue"]) != 0 {
		t.Error("its row never left")
	}
	if next, _ := tt.Find("第 4 首"); next.Y > r.Y+1 || next.Y < r.Y-1 {
		t.Errorf("the next row ends at %v, not in its place %v", next.Y, r.Y)
	}
	// With motion off, nothing is left behind.
	a.motion = motionOff
	r, _ = tt.Find("第 5 首")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Click("从播放队列移除")
	tt.Frame()
	if len(a.leaves["queue"]) != 0 {
		t.Error("a row leaves with motion off")
	}
}

// With NM_FRAMES set, saves the queue as a song is taken out of it, every
// 30 ms.
func TestQueueRowLeaveFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	a, tt := queueApp(7)
	a.motion = motionFull
	r, _ := tt.Find("第 3 首")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	// All rows share the same remove label. Click this row's button,
	// not the first matching (possibly invisible) control.
	tt.ClickAt(r.X+r.W-23, r.Y+r.H/2)
	for i := range 12 {
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("queue-%02d.png", i)))
		png.Encode(f, tt.Image())
		f.Close()
		tt.Advance(30 * time.Millisecond)
	}
	if q := a.pl.Queue(); len(q) != 6 || q[1].ID != 101 || q[2].ID != 103 {
		t.Fatal("preview removed the wrong row")
	}
}

// A song taken out of the listener's playlist leaves its row where it
// was, the songs after it closing up; the list sorted again simply shows.
func TestPlaylistSongLeaves(t *testing.T) {
	a := editTestApp()
	pl := a.localPlaylist(10)
	for i := range 5 {
		pl.Tracks = append(pl.Tracks, model.Track{ID: int64(30 + i), Name: fmt.Sprintf("歌 %d", i+1), Duration: 200000})
	}
	a.motion = motionFull
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	was, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no row of 宝船")
	}
	next, _ := tt.Find("歌 1")
	updated := *pl
	updated.Tracks = append([]model.Track{pl.Tracks[0]}, pl.Tracks[2:]...)
	updated.TrackCount = len(updated.Tracks)
	a.applyLibraryWrite(libraryCommand{kind: "remove", id: 10}, []model.Playlist{updated})
	tt.Frame()
	if ls := a.leaves["tracks"]; len(ls) != 1 || ls[0].item.(trackGhost).track.ID != 2 {
		t.Fatalf("leaving %v", ls)
	}
	if now, _ := tt.Find("歌 1"); now.Y <= was.Y+1 {
		t.Errorf("the next song is at %v at once; it was at %v, the one gone at %v", now.Y, next.Y, was.Y)
	}
	for range 10 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
	if now, _ := tt.Find("歌 1"); len(a.leaves["tracks"]) != 0 || now.Y < was.Y-1 || now.Y > was.Y+1 {
		t.Errorf("after: leaving %d, the next song at %v, want %v", len(a.leaves["tracks"]), now.Y, was.Y)
	}
	// Sorted again, nothing leaves.
	a.plView.sort = 1
	tt.Frame()
	tt.Frame()
	if len(a.leaves["tracks"]) != 0 {
		t.Error("sorting the list sent rows away")
	}
}

// With NM_FRAMES set, saves the listener's playlist as a song is taken out
// of it under the pointer, every 30 ms, light and dark.
func TestPlaylistSongLeaveFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	for _, dark := range []bool{false, true} {
		a := editTestApp()
		pl := a.localPlaylist(10)
		for i := range 6 {
			pl.Tracks = append(pl.Tracks, model.Track{ID: int64(30 + i), Name: fmt.Sprintf("歌 %d", i+1), Artists: []model.Artist{{Name: "某人"}}, Duration: 200000})
		}
		a.motion = motionFull
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.view(c)
		}, 1100, 760)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		r, _ := tt.Find("宝船")
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		updated := *pl
		updated.Tracks = append([]model.Track{pl.Tracks[0]}, pl.Tracks[2:]...)
		updated.TrackCount = len(updated.Tracks)
		a.applyLibraryWrite(libraryCommand{kind: "remove", id: 10}, []model.Playlist{updated})
		theme := map[bool]string{false: "light", true: "dark"}[dark]
		for i := range 12 {
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("%s-list-%02d.png", theme, i)))
			png.Encode(f, tt.Image())
			f.Close()
			tt.Advance(30 * time.Millisecond)
		}
	}
}

// From the bar's queue pane, a song's menu takes it out at once and the pane
// stays: with motion off the pane used to close on the press on the menu,
// and the song stayed queued until the pane opened again (#305).
func TestQueuePaneMenuRemoves(t *testing.T) {
	for _, motion := range []string{"off", "full"} {
		t.Run(motion, func(t *testing.T) {
			a := editTestApp()
			a.settings.Motion = motion
			var songs []model.Track
			for i := range 6 {
				songs = append(songs, model.Track{ID: int64(100 + i), Name: fmt.Sprintf("第 %d 首", i+1), Duration: 200000})
			}
			a.pl.PlayQueue(songs, 0)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Advance(time.Second)
			if err := tt.Click("播放队列"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if err := tt.RightClick("第 3 首"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			// The rows' ✕ share the item's name: the item is the menu's
			// first, one group above the song actions.
			next, ok := tt.Find("下一首播放")
			if !ok || !a.menu.open {
				t.Fatalf("no song menu: %q", tt.Texts())
			}
			tt.ClickAt(next.X+next.W/2, next.Y+next.H/2-menuRowHeight-menuLineHeight)
			tt.Frame()
			for _, tr := range a.pl.Queue() {
				if tr.ID == 102 {
					t.Fatalf("第 3 首 is still queued: %d songs", len(a.pl.Queue()))
				}
			}
			if len(a.pl.Queue()) != 5 || !a.more.queue.open {
				t.Errorf("%d songs, pane open %v", len(a.pl.Queue()), a.more.queue.open)
			}
			tt.Advance(time.Second)
			if len(a.pl.Queue()) != 5 {
				t.Errorf("%d songs once settled, want 5", len(a.pl.Queue()))
			}
		})
	}
}

func TestQueueRemoveRepeatedSong(t *testing.T) {
	a, tt := queueApp(4)
	// A playlist repeats the current song farther down the queue.
	a.pl.Queue()[2].ID = a.pl.Queue()[0].ID
	tt.Frame()
	r := barElement(t, tt, "第 3 首")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.ClickAt(r.X+r.W-23, r.Y+r.H/2)
	tt.Frame()
	q := a.pl.Queue()
	if len(q) != 3 || q[0].Name != "第 1 首" || q[1].Name != "第 2 首" || q[2].Name != "第 4 首" || a.pl.Current().Name != "第 1 首" {
		t.Fatalf("did not remove the selected occurrence, length %d", len(q))
	}
}

func TestQueueTakeOutSameID(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]model.Track{
		{ID: 7, SourceID: "one", SourceKey: "a"},
		{ID: 7, SourceID: "one", SourceKey: "b"},
		{ID: 7, SourceID: "two", SourceKey: "b"},
		{ID: 7, LocalPath: "x.flac"},
		{ID: 7, LocalPath: "y.flac"},
	})
	a.queueTakeOut = append(a.queueTakeOut, queueSlotAt(a.pl.Queue(), 2))
	a.takeOutOfQueue(time.Now(), 44, queueLook{}, 32)
	if q := a.pl.Queue(); len(q) != 4 || q[1].SourceID != "one" || q[2].LocalPath != "x.flac" {
		t.Fatalf("removed wrong source recording: %+v", q)
	}
	a.queueTakeOut = append(a.queueTakeOut, queueSlotAt(a.pl.Queue(), 3))
	a.settleQueueTakeOut()
	if q := a.pl.Queue(); len(q) != 3 || q[2].LocalPath != "x.flac" {
		t.Fatalf("removed wrong file: %+v", q)
	}
}

// Asked for while no queue was built, a song still goes by the end of the
// frame, and only once.
func TestQueueTakeOutWithoutRows(t *testing.T) {
	a := newTestApp()
	var songs []model.Track
	for i := range 4 {
		songs = append(songs, model.Track{ID: int64(100 + i), Duration: 200000})
	}
	a.pl.PlayQueue(songs, 0)
	a.queueTakeOut = append(a.queueTakeOut, queueSlotAt(songs, 2))
	a.settleQueueTakeOut()
	if n := len(a.pl.Queue()); n != 3 || len(a.queueTakeOut) != 0 {
		t.Fatalf("%d songs, %d waiting", n, len(a.queueTakeOut))
	}
	a.pl.AddToQueue([]model.Track{songs[2]})
	a.settleQueueTakeOut()
	if n := len(a.pl.Queue()); n != 4 {
		t.Fatalf("added back, %d songs, want 4", n)
	}
}
