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

// Pending gestures and the playback queue share the same local playlist snapshot.
func editTestApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.restored = true
	a.applyLibraryWrite(libraryCommand{kind: "load"}, []model.Playlist{
		{ID: likedCollection, Name: "我喜欢的音乐", TrackCount: 1, Tracks: []model.Track{{ID: 5, Name: "喜欢的歌"}}},
		{ID: 10, Name: "通勤", TrackCount: 2, Tracks: []model.Track{
			{ID: 1, Name: "一张相片", Artists: []model.Artist{{Name: "林宥嘉"}}, Duration: 200000},
			{ID: 2, Name: "宝船", Artists: []model.Artist{{Name: "DOUDOU"}}, Duration: 200000},
		}},
		{ID: 11, Name: "睡前"},
	})
	a.route = route{page: pagePlaylist, id: 10}
	return a
}

// Selecting a local playlist adds a song once, even if the item is clicked again.
func TestAddSongToPlaylist(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.changeLibrary(libraryCommand{kind: "create", name: "睡前"})
	next()
	tr := model.Track{ID: 7, Name: "宝船"}
	groups := a.localAddMenu([]model.Track{tr})
	for range 2 {
		groups[1][0].do()
		next()
	}
	if got := a.localPlaylists()[0].Tracks; len(got) != 1 || got[0].ID != 7 {
		t.Fatalf("songs %+v", got)
	}
}

// Same-name playlists each have a separate menu key and receive only the selected song.
func TestAddSongToSameNamePlaylists(t *testing.T) {
	for _, second := range []bool{false, true} {
		a := editTestApp()
		a.library.commands = make(chan libraryCommand, 2)
		a.library.lists = append(a.library.lists, model.Playlist{ID: 12, Name: "睡前"})
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		a.openMenu(500, 100, 0, false, a.localAddMenu([]model.Track{a.localPlaylist(10).Tracks[1]}), nil)
		settle(tt)
		r, ok := tt.Find("新建歌单…")
		if !ok {
			t.Fatal("missing playlist")
		}
		want := int64(11)
		y := r.Y + r.H/2 + 2*menuRowHeight + menuLineHeight
		if second {
			want, y = 12, y+menuRowHeight
		}
		tt.ClickAt(r.X+r.W/2, y)
		tt.Frame()
		if len(a.library.commands) != 1 {
			t.Fatalf("sent %d commands", len(a.library.commands))
		}
		got := <-a.library.commands
		if got.id != want || got.kind != "add" || len(got.tracks) != 1 || got.tracks[0].ID != 2 {
			t.Fatalf("wrong selection: %+v", got)
		}
	}
}

// Rows of one label in any menu are rows of their own.
func TestMenuRowsOfOneLabel(t *testing.T) {
	var chose []int
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	b, _ := tt.Find("宝船")
	a.openMenu(b.X, b.Y, 0, false, [][]menuAction{{
		{label: "同名", do: func() { chose = append(chose, 1) }},
		{label: "同名", do: func() { chose = append(chose, 2) }},
	}}, nil)
	settle(tt) // it panicked here, two keys one
	r, ok := tt.Find("同名")
	if !ok {
		t.Fatalf("no row in %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2+39)
	tt.Frame()
	if len(chose) != 1 || chose[0] != 2 {
		t.Errorf("chose %v, want the second row", chose)
	}
}

// Removing a song updates the local list without mutating the old playback snapshot.
func TestRemoveSongFromPlaylist(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	tr := model.Track{ID: -1, LocalPath: "sample.flac", Name: "一张相片"}
	a.changeLibrary(libraryCommand{kind: "create", name: "通勤", tracks: []model.Track{tr}})
	next()
	old := a.localPlaylists()[0].Tracks
	acts := a.localPlaylistActions(tr)
	if len(acts) != 2 {
		t.Fatal("missing remove action")
	}
	acts[1].do()
	next()
	if len(a.localPlaylists()[0].Tracks) != 0 || old[0].ID != -1 {
		t.Fatal("removal lost the original snapshot or left the song behind")
	}
}

// Built-in collections cannot be renamed or deleted.
func TestNoRenamingLikedSongs(t *testing.T) {
	a := editTestApp()
	if len(a.localListActions(likedCollection)) != 0 || len(a.localListActions(recentCollection)) != 0 {
		t.Fatal("offered to edit a built-in list")
	}
}

// With NM_FRAMES set, saves the listener's playlist with its sidebar, and
// the dialogs that name and delete playlists, to look at.
func TestPlaylistEditFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	save := func(name string) {
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		defer f.Close()
		png.Encode(f, tt.Image())
	}
	for _, dark := range []bool{false, true} {
		suffix := "-light"
		if dark {
			suffix = "-dark"
		}
		tt.SetDark(dark)
		save("playlist" + suffix)
		a.createLocalPlaylist()
		save("create" + suffix)
		a.library.edit.open = false
		a.localListActions(11)[0].do()
		save("rename" + suffix)
		a.library.edit.open = false
		a.localListActions(11)[1].do()
		save("delete" + suffix)
		a.library.edit.open = false
	}
}

// The queue's ＋ opens the listener's playlists in a drawer within the
// queue's pane, the liked songs first, and choosing one puts its songs on
// the end of the queue, the song playing playing on and the pane staying
// open; 清空待播 empties the whole queue, the song playing too.
func TestQueueAddPlaylistAndClear(t *testing.T) {
	a := editTestApp()
	*a.localPlaylist(11) = model.Playlist{ID: 11, Name: "睡前", Tracks: []model.Track{
		{ID: 7, Name: "晚安", Duration: 200000}, {ID: 8, Name: "月光", Duration: 200000},
	}}
	a.pl.PlayQueue(a.localPlaylist(10).Tracks, 0)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("添加歌单到播放列表"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	liked, ok1 := tt.Find("加入播放列表 我喜欢的音乐")
	sleep, ok2 := tt.Find("加入播放列表 睡前")
	if !ok1 || !ok2 || liked.Y > sleep.Y {
		t.Fatalf("want the playlists, the liked songs first: %v %v", ok1, ok2)
	}
	if err := tt.Click("加入播放列表 睡前"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	q := a.pl.Queue()
	if len(q) != 4 || q[2].ID != 7 || q[3].ID != 8 || a.pl.Current().ID != 1 {
		t.Fatalf("queue %d, playing %v", len(q), a.pl.Current())
	}
	if !a.more.queue.open || a.queueAdding {
		t.Errorf("queue open %v, drawer open %v", a.more.queue.open, a.queueAdding)
	}
	if err := tt.Click("清空待播"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(a.pl.Queue()) != 0 || a.pl.Current() != nil || a.pl.Playing() {
		t.Errorf("left %d songs, current %v", len(a.pl.Queue()), a.pl.Current())
	}
}

// With nothing queued, the queue's pane lists the listener's playlists,
// the liked songs first, and clicking one plays all its songs.
func TestQueueEmptyPlaysAPlaylist(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	liked, ok1 := tt.Find("播放歌单 我喜欢的音乐")
	commute, ok2 := tt.Find("播放歌单 通勤")
	if !ok1 || !ok2 || liked.Y > commute.Y || !tt.HasText("还没有要播放的歌曲") || tt.HasText("从你的歌单开始播放") {
		t.Fatalf("want the playlists, the liked songs first: %v %v", ok1, ok2)
	}
	if err := tt.Click("播放歌单 通勤"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if cur := a.pl.Current(); cur == nil || cur.ID != 1 || len(a.pl.Queue()) != 2 {
		t.Fatalf("playing %v of %d", cur, len(a.pl.Queue()))
	}
}

// A song's menu goes on a second right click, rather than open again
// where it lands, and once the list under it scrolls (1.3.12).
func TestSongMenuClosesOnRightClickAndScroll(t *testing.T) {
	a := editTestApp()
	pl := a.localPlaylist(10)
	for i := 0; i < 80; i++ {
		pl.Tracks = append(pl.Tracks, model.Track{ID: int64(100 + i), Name: fmt.Sprintf("填充%d", i), Duration: 200000})
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	settle := func() {
		tt.Frame()
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	settle()
	if !a.menu.open {
		t.Fatal("a right click did not open the song's menu")
	}
	// Keep the click outside the open menu even when it extends over the row center.
	target, ok := tt.Find("填充2")
	if !ok {
		t.Fatal("missing second row")
	}
	tt.RightClickAt(target.X+20, target.Y+target.H/2)
	settle()
	if a.menu.open {
		t.Fatal("a second right click opened another menu rather than close it")
	}
	// Model a later click without relying on the machine speed for the debounce window.
	a.menu.closedAt = time.Time{}
	tt.RightClickAt(target.X+20, target.Y+target.H/2)
	settle()
	if !a.menu.open {
		t.Fatal("a right click after the menu closed did not open it again")
	}
	r, _ := tt.Find("填充3")
	tt.Wheel(r.X+r.W-20, r.Y+r.H/2, 0, 240)
	settle()
	if a.menu.open {
		t.Error("the menu stayed open as the list scrolled")
	}
}
