package app

import (
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// The desktop interface's audit of 2026-12-24, each finding by its number.

func auditTracks(n int) []model.Track {
	out := make([]model.Track, n)
	for i := range out {
		out[i] = model.Track{ID: int64(i + 1), Name: fmt.Sprintf("歌曲 %05d", i+1), LocalPath: fmt.Sprintf("/m/%05d.flac", i+1),
			Artists: []model.Artist{{ID: int64(i%97 + 1), Name: fmt.Sprintf("歌手 %02d", i%97)}},
			Album:   model.Album{ID: int64(i%211 + 1), Name: fmt.Sprintf("专辑 %03d", i%211)}, Duration: 200000}
	}
	return out
}

// auditListApp shows a playlist of n songs, or the music library.
func auditListApp(n int, page pageKind) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.restored, a.dl.loaded, a.lib.loaded = true, true, true
	tracks := auditTracks(n)
	a.route = route{page: page}
	if page == pagePlaylist {
		a.library.lists = []model.Playlist{{ID: 42, Name: "大歌单", TrackCount: n, Tracks: tracks}}
		a.route.id = 42
	} else {
		a.lib.tracks = tracks
	}
	return a
}

// frameAllocs is what a rebuilt frame allocates, at rest, on average.
func frameAllocs(tt *ui.Tester, n int) (bytes, count uint64) {
	settle(tt)
	settle(tt)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range n {
		tt.Frame()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(n), (after.Mallocs - before.Mallocs) / uint64(n)
}

// checkFlat measures a frame at 1000 and 10000 items: what it allocates does
// not grow with the list.
func checkFlat(t *testing.T, open func(n int) *ui.Tester) {
	t.Helper()
	b1, c1 := frameAllocs(open(1000), 20)
	b2, c2 := frameAllocs(open(10000), 20)
	t.Logf("每帧分配：1000 项 %.2f MB / %d 次，10000 项 %.2f MB / %d 次", float64(b1)/(1<<20), c1, float64(b2)/(1<<20), c2)
	if b2 > b1+256<<10 || c2 > c1+500 {
		t.Errorf("a frame's allocations grow with the list: %d B/%d at 1000, %d B/%d at 10000", b1, c1, b2, c2)
	}
}

// DUI-04: the songs to add are worked out as the picker opens, not each frame.
func TestPickerFrameAllocations(t *testing.T) {
	for _, q := range []string{"", "歌手"} {
		t.Run("query="+q, func(t *testing.T) {
			checkFlat(t, func(n int) *ui.Tester {
				a := auditListApp(n, pageHome)
				a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
				a.openPlaylistPicker(7)
				a.library.edit.pickerQuery = q
				return ui.NewTester(a.view, 1180, 780)
			})
		})
	}
}

// DUI-05: with every song chosen, a frame does not copy them all.
func TestBatchFrameAllocations(t *testing.T) {
	checkFlat(t, func(n int) *ui.Tester {
		a := auditListApp(n, pagePlaylist)
		tt := ui.NewTester(a.view, 1180, 780)
		tt.Frame()
		a.startBatch(a.localPlaylist(42))
		settle(tt)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if err := tt.Click("全选"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		runtime.ReadMemStats(&after)
		if len(a.batch.selected) != n || !tt.HasText(fmt.Sprintf("已选 %d 首", n)) {
			t.Fatalf("chose %d of %d", len(a.batch.selected), n)
		}
		t.Logf("%d 首点“全选”连同动画共分配 %.1f MB", n, float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
		return tt
	})
}

// DUI-10: the queue's window does not list every job again each frame.
func TestDownloadQueueFrameAllocations(t *testing.T) {
	checkFlat(t, func(n int) *ui.Tester {
		a := auditListApp(0, pageRecent)
		a.offline = make(independentDownloadState)
		for i, tr := range auditTracks(n) {
			tr.LocalPath, tr.SourceID, tr.SourceKey = "", "src", fmt.Sprint(i)
			a.offline[offlineKey(tr)] = &offlineJob{track: tr, order: i}
		}
		a.openDownloadQueue()
		return ui.NewTester(a.view, 1180, 780)
	})
}

func auditClick(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// DUI-01: the filter keeps the focus as its results come to none.
func TestFilterKeepsFocusWithNoResults(t *testing.T) {
	for _, page := range []pageKind{pagePlaylist, pageHome} {
		a := auditListApp(5, page)
		tt := ui.NewTester(a.view, 1180, 780)
		settle(tt)
		auditClick(t, tt, "筛选当前列表")
		for _, r := range []string{"z", "z", "q", " "} {
			tt.Type(r)
			tt.Frame()
		}
		if a.plView.query != "zzq " {
			t.Fatalf("page %v: typed zzq and a space, the filter has %q", page, a.plView.query)
		}
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if a.plView.query != "zzq" {
			t.Fatalf("page %v: after backspace %q", page, a.plView.query)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.plView.query != "" || len(a.shownTracks) != 5 {
			t.Fatalf("page %v: Esc left %q, %d songs", page, a.plView.query, len(a.shownTracks))
		}
	}
}

// DUI-02: the drawer of playlists in the queue scrolls to its last one.
func TestQueueAddDrawerScrolls(t *testing.T) {
	skipSlowVisualInShort(t)
	for _, size := range [][2]int{{1180, 780}, {880, 580}} {
		a := auditListApp(0, pageRecent)
		a.settings.Motion = "off"
		songs := auditTracks(60)
		for i := range 40 {
			a.library.lists = append(a.library.lists, model.Playlist{ID: int64(i + 1), Name: fmt.Sprintf("歌单%02d", i+1), TrackCount: 1, Tracks: songs[i+20 : i+21]})
		}
		a.pl.Cue(songs[:20])
		tt := ui.NewTester(a.view, size[0], size[1])
		settle(tt)
		auditClick(t, tt, "播放队列")
		settle(tt)
		auditClick(t, tt, "添加歌单到播放队列")
		settle(tt)
		first, ok := tt.Find("加入播放队列 歌单01")
		if !ok {
			t.Fatal("no first playlist")
		}
		if row, ok := tt.Find(songs[1].Name); !ok || row.Y+row.H > float32(size[1]) {
			t.Errorf("%v: the queue is pushed out of its pane: %+v %v", size, row, ok)
		}
		for range 30 {
			tt.Wheel(first.X+first.W/2, first.Y+first.H/2, 0, 120)
			tt.Advance(100 * time.Millisecond)
		}
		settle(tt)
		last, ok := tt.Find("加入播放队列 歌单40")
		if !ok || last.Y+last.H > float32(size[1])-playerBarHeight {
			t.Fatalf("%v: the last playlist is out of reach: %+v %v", size, last, ok)
		}
		before := len(a.pl.Queue())
		auditClick(t, tt, "加入播放队列 歌单40")
		if len(a.pl.Queue()) != before+1 {
			t.Fatalf("%v: queue has %d songs, had %d", size, len(a.pl.Queue()), before)
		}
	}
}

// DUI-09: the first letter typed in the filter does not move it.
func TestFilterStaysPut(t *testing.T) {
	a := auditListApp(20, pageHome)
	tt := ui.NewTester(a.view, 1180, 780)
	settle(tt)
	was, _ := tt.Find("筛选当前列表")
	auditClick(t, tt, "筛选当前列表")
	tt.Type("歌")
	settle(tt)
	if is, ok := tt.Find("筛选当前列表"); !ok || max(is.Y+is.H/2-was.Y-was.H/2, was.Y+was.H/2-is.Y-is.H/2) > 1 {
		t.Fatalf("the filter moved from %+v to %+v", was, is)
	}
}

// inWindow reports whether the element named shows whole.
func inWindow(tt *ui.Tester, name string, w, h int) bool {
	r, ok := tt.Find(name)
	return ok && r.W > 1 && r.H > 1 && r.X >= 0 && r.Y >= 0 && r.X+r.W <= float32(w)+0.5 && r.Y+r.H <= float32(h)+0.5
}

// DUI-03: zoomed in, the window's least size grows with it, as far as the
// screen goes, and where it cannot, the controls show all the same.
func TestZoomKeepsControls(t *testing.T) {
	big, laptop := mygo.Rectangle{Width: 3840, Height: 2100}, mygo.Rectangle{Width: 1366, Height: 728}
	for _, c := range []struct {
		zoom float32
		area mygo.Rectangle
		w, h int
	}{{1, big, 880, 580}, {0.8, big, 880, 580}, {1.5, big, 1320, 870}, {2, big, 1760, 1160}, {2, laptop, 1366, 728}, {1.3, laptop, 1144, 728},
		{2, mygo.Rectangle{Width: 800, Height: 500}, 880, 580}} {
		if w, h := mainMinSize(c.zoom, c.area); w != c.w || h != c.h {
			t.Errorf("zoom %v on %v: least %dx%d, want %dx%d", c.zoom, c.area, w, h, c.w, c.h)
		}
	}
	for _, c := range []struct {
		w, h  int
		zoom  float64
		tools bool // the queue's button too
	}{
		{880, 580, 1, true}, {1180, 780, 1.3, true}, {1366, 728, 1.5, true}, {1366, 728, 2, true}, {1760, 1040, 2, true},
		{880, 580, 1.3, true}, {1180, 780, 2, false}, {880, 580, 1.5, false}, {880, 580, 1.75, false}, {880, 580, 2, false},
	} {
		a := auditListApp(5, pageHome)
		a.settings.UIZoom = c.zoom
		a.pl.Cue(auditTracks(3))
		tt := ui.NewTester(a.view, c.w, c.h)
		settle(tt)
		names := []string{"上一首", "播放/暂停", "下一首"}
		if c.tools {
			names = append(names, "播放队列", "歌曲详情", "喜欢")
		}
		for _, name := range names {
			if !inWindow(tt, name, c.w, c.h) {
				r, _ := tt.Find(name)
				t.Errorf("%dx%d at %v: %s is cut off: %+v", c.w, c.h, c.zoom, name, r)
			}
		}
	}
}

// DUI-03: the settings' controls stay in their pane, zoomed in.
func TestZoomKeepsSettings(t *testing.T) {
	for _, c := range []struct {
		w, h int
		zoom float64
	}{{880, 580, 1}, {880, 580, 1.5}, {1180, 780, 2}, {880, 580, 2}} {
		a := auditListApp(5, pageHome)
		a.settings.UIZoom = c.zoom
		a.settings.Motion = "off"
		a.openSettingsAt(settingsAppearance)
		tt := ui.NewTester(a.view, c.w, c.h)
		settle(tt)
		half := min(940*float32(c.zoom), float32(c.w)-48*float32(c.zoom)) / 2
		left, right := float32(c.w)/2-half, float32(c.w)/2+half
		for _, name := range []string{"主题色：" + accentColors[0].label, "主题色：" + accentColors[len(accentColors)-1].label, "跟随当前歌曲的封面", "跟随系统"} {
			r, ok := tt.Find(name)
			if !ok || r.W <= 1 || r.X < left || r.X+r.W > right {
				t.Errorf("%dx%d at %v: %s at %+v, the pane from %v to %v", c.w, c.h, c.zoom, name, r, left, right)
			}
		}
	}
}

// DUI-04: the songs listed follow the library and the words searched.
func TestPickerFollowsLibrary(t *testing.T) {
	a := auditListApp(3, pageHome)
	a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
	a.openPlaylistPicker(7)
	d := &a.library.edit
	if all, shown := a.pickerSongs(d, a.localPlaylist(7), "00002"); len(all) != 3 || len(shown) != 1 || shown[0].ID != 2 {
		t.Fatalf("%d songs, %v found", len(all), shown)
	}
	a.lib.tracks = auditTracks(12)
	if all, shown := a.pickerSongs(d, a.localPlaylist(7), "0001"); len(all) != 12 || len(shown) != 4 {
		t.Fatalf("after a scan: %d songs, %d found", len(all), len(shown))
	}
	a.library.lists = []model.Playlist{{ID: 7, Name: "目标", Tracks: a.lib.tracks[:2]}}
	if all, shown := a.pickerSongs(d, a.localPlaylist(7), ""); len(all) != 10 || len(shown) != 10 {
		t.Fatalf("after two went in: %d songs, %d shown", len(all), len(shown))
	}
}

// DUI-06: the shortcut hides the window only in front.
func TestToggleHidesOnlyInFront(t *testing.T) {
	for _, c := range [][4]bool{{true, false, true, true}, {true, true, false, false}, {true, false, false, false}, {false, false, false, false}} {
		if got := toggleHides(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("visible %v minimized %v focused %v: hides %v", c[0], c[1], c[2], got)
		}
	}
}

// DUI-07: a double click does not answer the question it raised.
func TestConfirmTakesNoDoubleClick(t *testing.T) {
	a := auditListApp(3, pageHome)
	ran := 0
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false), plain: true}
		k.confirm("reset", "恢复", false, func() { ran++ })
	}, 400, 200)
	tt.Frame()
	r, ok := tt.Find("恢复")
	if !ok {
		t.Fatal("no button")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	for range 3 {
		tt.ClickAt(x, y)
		tt.Advance(120 * time.Millisecond)
	}
	if ran != 0 || !tt.HasText("确认恢复") {
		t.Fatalf("clicked in a row it ran %d times", ran)
	}
	tt.Advance(confirmGuard)
	tt.ClickAt(x, y)
	if ran != 1 {
		t.Fatalf("confirmed, it ran %d times", ran)
	}
	tt.ClickAt(x, y)
	tt.Advance(5 * time.Second)
	tt.ClickAt(x, y)
	tt.Frame()
	if ran != 1 {
		t.Fatal("a question asked over 4 seconds ago was still answered")
	}
}

// DUI-08: songs chosen and text pasted survive a press outside the dialog
// and Esc; 取消 drops them, and with nothing in it the dialog closes.
func TestDialogsKeepDrafts(t *testing.T) {
	outside := map[string]func(*ui.Tester){
		"press": func(tt *ui.Tester) { tt.ClickAt(8, 400) },
		"Esc":   func(tt *ui.Tester) { tt.Key(0, ui.KeyEscape) },
	}
	for name, leave := range outside {
		a := auditListApp(5, pageHome)
		a.settings.Motion = "off"
		a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
		tt := ui.NewTester(a.view, 1180, 780)
		settle(tt)
		a.openPlaylistPicker(7)
		settle(tt)
		leave(tt)
		settle(tt)
		if a.library.edit.open {
			t.Fatalf("%s: the empty picker stayed", name)
		}
		a.openPlaylistPicker(7)
		a.library.edit.pickerSel["x"] = model.Track{ID: 3}
		settle(tt)
		leave(tt)
		settle(tt)
		if !a.library.edit.open || len(a.library.edit.pickerSel) != 1 {
			t.Fatalf("%s: the songs chosen were lost", name)
		}
		auditClick(t, tt, "取消")
		settle(tt)
		if a.library.edit.open {
			t.Fatalf("%s: 取消 did not close the picker", name)
		}

		a.openPlaylistImport()
		settle(tt)
		leave(tt)
		settle(tt)
		if a.playlistImport.open {
			t.Fatalf("%s: the empty import stayed", name)
		}
		a.openPlaylistImport()
		a.playlistImport.text = "晴天 - 周杰伦"
		settle(tt)
		leave(tt)
		settle(tt)
		if !a.playlistImport.open || a.playlistImport.text == "" {
			t.Fatalf("%s: the text pasted was lost", name)
		}
		auditClick(t, tt, "取消")
		settle(tt)
		if a.playlistImport.open {
			t.Fatalf("%s: 取消 did not close the import", name)
		}
	}
}

// DUI-10: the rows kept follow the jobs.
func TestDownloadQueueRowsFollowJobs(t *testing.T) {
	a := queueTestApp()
	a.offline = make(independentDownloadState)
	for i := range 3 {
		tr := model.Track{ID: int64(20 + i), SourceID: "src", SourceKey: fmt.Sprint(i), Name: fmt.Sprintf("音源歌 %d", i)}
		a.offline[offlineKey(tr)] = &offlineJob{track: tr, order: i}
	}
	say := func() string {
		var out []string
		for _, e := range a.downloadQueueEntries() {
			out = append(out, fmt.Sprintf("%s/%v/%d/%d/%s", e.title, e.active, e.pos, e.done, e.failed))
		}
		return strings.Join(out, " ")
	}
	expect := func(want string) {
		t.Helper()
		if got := say(); got != want {
			t.Fatalf("rows\n%s\nwant\n%s", got, want)
		}
	}
	expect("正在下载/true/0/50/ 等待一/false/1/0/ 等待二/false/2/0/ 音源歌 0/false/1/0/ 音源歌 1/false/2/0/ 音源歌 2/false/3/0/")
	a.dl.queue.Done = 80
	job := a.offline.ordered()[0]
	job.cancel = func() {}
	job.done.Store(9)
	expect("正在下载/true/0/80/ 等待一/false/1/0/ 等待二/false/2/0/ 音源歌 0/true/0/9/ 音源歌 1/false/1/0/ 音源歌 2/false/2/0/")
	job.done.Store(12)
	job2 := a.offline.ordered()[1]
	job2.failed = "网络中断"
	expect("正在下载/true/0/80/ 等待一/false/1/0/ 等待二/false/2/0/ 音源歌 0/true/0/12/ 音源歌 1/false/0/0/网络中断 音源歌 2/false/1/0/")
	delete(a.offline, offlineKey(job.track))
	a.dl.queue.Running = nil
	a.dl.queue.Waiting = a.dl.queue.Waiting[1:]
	a.dl.queue.Failed = append(a.dl.queue.Failed, failedJob[model.Track]{Item: model.Track{ID: 5, Name: "五"}, Reason: "x"})
	expect("等待二/false/1/0/ 五/false/0/0/x 音源歌 1/false/0/0/网络中断 音源歌 2/false/1/0/")
}

// DUI-11: the covers asked for last load first, and those scrolled away
// long ago are dropped, to be asked for again if they come back.
func TestCoversLoadNewestFirst(t *testing.T) {
	c := newArtCache(func(fn func()) {})
	now := time.Unix(1000, 0)
	c.now = func() time.Time { return now }
	var mu sync.Mutex
	var loaded []string
	hold, started := make(chan struct{}), make(chan struct{}, 1000)
	c.load = func(_ *artDisk, url string, _ bool) (*artwork, error) {
		turn := hold
		started <- struct{}{}
		<-turn
		mu.Lock()
		loaded = append(loaded, url)
		mu.Unlock()
		return nil, errors.New("none")
	}
	screen := func(from int) {
		now = now.Add(time.Second)
		for i := range 10 {
			c.get(fmt.Sprintf("u%04d", from+i), false)
		}
	}
	for i := range artWorkers {
		c.get(fmt.Sprint("busy", i), false)
	}
	for range artWorkers {
		<-started
	}
	for page := range 50 {
		screen(page * 10)
	}
	screen(480) // looked at again, still waiting: now the newest
	if n := len(c.queue.waiting); n > artWaiting || c.busy["u0000"] || !c.busy["u0499"] {
		close(hold)
		t.Fatalf("%d covers wait, the first page's still among them %v", n, c.busy["u0000"])
	}
	// Check the exact dispatch order while all workers are parked. The
	// order in which concurrent calls finish cannot establish this.
	q := artQueue{waiting: slices.Clone(c.queue.waiting)}
	for i := range 10 {
		ask, ok := q.next()
		if want := fmt.Sprintf("u%04d", 480+i); !ok || ask.key != want {
			t.Errorf("dispatch %d: got %q, want %q", i, ask.key, want)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	// An instantaneous fake can drain the queue on one worker before a
	// peer records its first completion. Give each worker one turn at a
	// time until the busy batch and both batches of visible covers finish.
	// Every worker reads hold before sending started and waits on that
	// channel until the next turn has been installed.
	for range 1 + (10+artWorkers-1)/artWorkers {
		prev := hold
		hold = make(chan struct{})
		close(prev)
		for range artWorkers {
			select {
			case <-started:
			case <-time.After(time.Until(deadline)):
				close(hold)
				t.Fatal("cover workers did not reach the next batch")
			}
		}
	}
	close(hold)
	for {
		mu.Lock()
		n := len(loaded)
		mu.Unlock()
		if n == artWorkers+artWaiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d covers loaded", n)
		}
		time.Sleep(time.Millisecond)
	}
	// Eight load at once, so near the front rather than in exact order.
	for i := range 10 {
		if at := slices.Index(loaded, fmt.Sprintf("u%04d", 480+i)); at < 0 || at > 3*artWorkers {
			t.Errorf("cover %d of the screen loaded as number %d", i, at)
		}
	}
	screen(0)
	if !c.busy["u0000"] {
		t.Error("a cover dropped is not asked for again")
	}
}

// DUI-12: by name and by artist, Chinese goes by its pinyin and the case of
// Latin does not count; chosen again, a sort turns round.
func TestSortByPinyin(t *testing.T) {
	a := auditListApp(0, pageHome)
	names := []string{"张学友", "apple", "李宗盛", "Zebra", "阿杜", "周杰伦", "Banana", "陈奕迅"}
	var tracks []model.Track
	for i, n := range names {
		tracks = append(tracks, model.Track{ID: int64(i + 1), Name: n, Duration: int64(1000 * (i + 1)), Artists: []model.Artist{{Name: n}}})
	}
	shown := func() string {
		var out []string
		for _, tr := range a.listShown(tracks) {
			out = append(out, tr.Name)
		}
		return strings.Join(out, " ")
	}
	v := &a.plView
	v.route = a.route
	up := "apple Banana Zebra 阿杜 陈奕迅 李宗盛 张学友 周杰伦"
	down := "周杰伦 张学友 李宗盛 陈奕迅 阿杜 Zebra Banana apple"
	for _, by := range []int{sortTitle, sortArtist} {
		v.chooseSort(by)
		if got := shown(); got != up {
			t.Errorf("%s: %s", v.sortLabel(), got)
		}
		v.chooseSort(by)
		if got := shown(); got != down {
			t.Errorf("%s: %s", v.sortLabel(), got)
		}
	}
	v.chooseSort(sortLength)
	if got := shown(); !strings.HasPrefix(got, "陈奕迅") {
		t.Errorf("longest first: %s", got)
	}
	v.chooseSort(sortLength)
	if got := shown(); !strings.HasPrefix(got, "张学友") || v.sortLabel() != "按时长 · 倒序" {
		t.Errorf("%s: %s", v.sortLabel(), got)
	}
	v.chooseSort(0)
	v.chooseSort(0)
	if v.desc || shown() != strings.Join(names, " ") {
		t.Error("the list's own order was turned round")
	}
	// Names that differ only in case keep each artist's songs together.
	tracks = nil
	for i, n := range []string{"abba", "ABBA", "abba", "ABBA"} {
		tracks = append(tracks, model.Track{ID: int64(i + 1), Artists: []model.Artist{{Name: n}}})
	}
	v.chooseSort(sortArtist)
	a.listShown(tracks)
	if len(v.groups) != 2 {
		t.Errorf("%d artists' groups, want 2", len(v.groups))
	}
}

// DUI-13: songs that could not be added are not said to be.
func TestPickerSaysWhatFailed(t *testing.T) {
	a := auditListApp(5, pageHome)
	a.settings.Motion = "off"
	a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
	tt := ui.NewTester(a.view, 1180, 780)
	a.openPlaylistPicker(7)
	a.library.edit.pickerSel["x"] = model.Track{ID: 3}
	a.library.edit.pickerOrder = []string{"x"}
	settle(tt)
	auditClick(t, tt, "添加 (1)")
	settle(tt)
	if tt.HasText("已添加 1 首") || !tt.HasText("本地音乐库不可用") || !a.library.edit.open || len(a.library.edit.pickerSel) != 1 {
		t.Fatalf("open %v, chosen %d, texts %q", a.library.edit.open, len(a.library.edit.pickerSel), tt.Texts())
	}
}

// DUI-14: a row's ✕ asks first, as cancelling those chosen does.
func TestDownloadQueueRowAsks(t *testing.T) {
	a := queueTestApp()
	a.settings.Motion = "off"
	tt := ui.NewTester(a.view, 1180, 780)
	settle(tt)
	auditClick(t, tt, "等待二")
	auditClick(t, tt, "移出队列")
	settle(tt)
	if len(a.dl.queue.Waiting) != 2 || !tt.HasText("取消下载“等待一”？") {
		t.Fatalf("not asked: %d wait", len(a.dl.queue.Waiting))
	}
	auditClick(t, tt, "返回")
	settle(tt)
	if len(a.dl.queue.Waiting) != 2 {
		t.Fatal("返回 took it out")
	}
	auditClick(t, tt, "移出队列")
	settle(tt)
	auditClick(t, tt, "确认取消下载")
	settle(tt)
	if len(a.dl.queue.Waiting) != 1 || a.dl.queue.Waiting[0].ID != 3 || !a.dl.view.selected["3"] {
		t.Fatalf("waiting %+v, chosen %v", a.dl.queue.Waiting, a.dl.view.selected)
	}
}

// DUI-15: small print that says how things stand reads at 4.5:1.
func TestStatusInkContrast(t *testing.T) {
	lum := luminanceWCAG
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		for _, bg := range []ui.Color{p.bg, p.pane} {
			x, y := lum(statusInk(p.text).Over(bg)), lum(bg)
			ratio := (max(x, y) + 0.05) / (min(x, y) + 0.05)
			t.Logf("dark %v: %.2f:1", dark, ratio)
			if ratio < 4.5 {
				t.Errorf("dark %v: the status ink on %v is %.2f:1", dark, bg, ratio)
			}
		}
	}
}

func luminanceWCAG(c ui.Color) float64 {
	f := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

// DUI-16: Ctrl+A and Delete work on the songs being chosen, and Esc clears
// and leaves the search.
func TestBatchAndSearchKeys(t *testing.T) {
	a := auditListApp(5, pagePlaylist)
	tt := ui.NewTester(a.view, 1180, 780)
	settle(tt)
	a.startBatch(a.localPlaylist(42))
	settle(tt)
	tt.Key(0, ui.KeyDelete)
	tt.Frame()
	if a.batch.confirmRemove {
		t.Fatal("Delete asked with nothing chosen")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	settle(tt)
	if len(a.batch.selected) != 5 || !tt.HasText("已选 5 首") {
		t.Fatalf("Ctrl+A chose %d", len(a.batch.selected))
	}
	tt.Key(0, ui.KeyDelete)
	settle(tt)
	if !a.batch.confirmRemove || len(a.batch.removing) != 5 || !tt.HasText("确认移除") {
		t.Fatal("Delete did not ask")
	}
	auditClick(t, tt, "关闭")
	settle(tt)
	// In the filter, both are the text's.
	a.plView.query = "歌"
	settle(tt)
	auditClick(t, tt, "筛选当前列表")
	auditClick(t, tt, "取消全选")
	auditClick(t, tt, "筛选当前列表")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyDelete)
	settle(tt)
	if a.batch.confirmRemove || len(a.batch.selected) != 0 || a.plView.query != "" {
		t.Fatalf("asked %v, chosen %d, filter %q", a.batch.confirmRemove, len(a.batch.selected), a.plView.query)
	}

	a = auditListApp(5, pageHome)
	tt = ui.NewTester(a.view, 1180, 780)
	settle(tt)
	auditClick(t, tt, "搜索")
	tt.Type("abc")
	tt.Frame()
	if a.query != "abc" {
		t.Fatalf("typed %q", a.query)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.query != "" || !tt.Focused("搜索") {
		t.Fatalf("Esc left %q, focused %v", a.query, tt.Focused("搜索"))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.Focused("搜索") {
		t.Fatal("Esc did not leave the search")
	}
}

// DUI-17: asked for from the tray, the main window takes the mini window's
// place rather than showing beside it.
func TestOpenMainLeavesMini(t *testing.T) {
	origClose, origOpen := onCloseMini, onMiniOpen
	t.Cleanup(func() { onCloseMini, onMiniOpen = origClose, origOpen })
	closed, open := 0, false
	onCloseMini = func(*app) { closed++ }
	onMiniOpen = func(*app) bool { return open }
	a := newTestApp()
	a.openMain()
	if closed != 0 {
		t.Fatal("closed a mini window that was not open")
	}
	open = true
	a.openMain()
	a.openSettings()
	if closed != 2 {
		t.Fatalf("left the mini window %d times, want 2", closed)
	}
}

// DUI-18: files are deleted away from the window, and what stays says why.
func TestDeleteDownloadsOffWindow(t *testing.T) {
	a := testDownloadApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	dir := a.settings.DownloadFolder
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var items []download.Item
	for i := range 4 {
		path := filepath.Join(dir, fmt.Sprintf("%d.mp3", i))
		if i == 3 {
			// A folder with something in it is refused, on every system.
			if err := os.MkdirAll(filepath.Join(path, "held"), 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, []byte("ID3"), 0o644); err != nil {
			t.Fatal(err)
		}
		items = append(items, download.Item{Track: model.Track{ID: int64(i + 1), Name: fmt.Sprint(i)}, Path: path})
	}
	a.dl.items, a.dl.loaded = slices.Clone(items), true
	a.pl.Cue([]model.Track{{ID: 1, LocalPath: items[0].Path}})
	var work func() func()
	runOffWindow = func(w func() func(), _ func(func())) { work = w }
	t.Cleanup(func() { runOffWindow = nil })
	a.dl.deletion = downloadDelete{open: true, items: items}
	a.deleteDownload()
	if work == nil || a.dl.deletion.open || len(a.dl.items) != 4 {
		t.Fatal("deleted on the window's thread")
	}
	if _, err := os.Stat(items[1].Path); err != nil {
		t.Fatal("deleted before its turn")
	}
	a.confirmDeleteSelectedDownloads()
	work()()
	if len(a.dl.items) != 2 || a.dl.items[0].Track.ID != 1 || a.dl.items[1].Track.ID != 4 || a.dl.deletion.busy {
		t.Fatalf("left %+v", a.dl.items)
	}
	if a.toast != "已删除 2 首，2 首未删除：正在播放 1 首，系统拒绝删除 1 首" {
		t.Fatalf("toast %q", a.toast)
	}
	if got := deleteReason(&fs.PathError{Op: "remove", Err: fs.ErrPermission}); got != "没有删除权限" {
		t.Fatalf("no permission reads %q", got)
	}
}

// With NM_FRAMES set, saves what the audit's fixes changed, in both
// appearances and at the zooms and sizes it was read at.
func TestAuditFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	scenes := []struct {
		name string
		make func(tt func(*app) *ui.Tester)
	}{
		{"filter-none", func(open func(*app) *ui.Tester) {
			a := auditListApp(30, pageHome)
			tt := open(a)
			auditClick(t, tt, "筛选当前列表")
			tt.Type("zz")
			settle(tt)
		}},
		{"filter-some", func(open func(*app) *ui.Tester) {
			a := auditListApp(30, pageHome)
			tt := open(a)
			auditClick(t, tt, "筛选当前列表")
			tt.Type("歌曲")
			settle(tt)
		}},
		{"queue-drawer", func(open func(*app) *ui.Tester) {
			a := auditListApp(0, pageRecent)
			songs := auditTracks(60)
			for i := range 40 {
				a.library.lists = append(a.library.lists, model.Playlist{ID: int64(i + 1), Name: fmt.Sprintf("歌单%02d", i+1), TrackCount: 1, Tracks: songs[i+20 : i+21]})
			}
			a.pl.Cue(songs[:20])
			a.more.queue.open, a.queueAdding = true, true
			tt := open(a)
			settle(tt)
			tt.Move(600, 300)
			settle(tt)
		}},
		{"bar", func(open func(*app) *ui.Tester) {
			a := auditListApp(30, pageHome)
			a.pl.Cue(auditTracks(20))
			settle(open(a))
		}},
		{"settings", func(open func(*app) *ui.Tester) {
			a := auditListApp(30, pageHome)
			a.openSettingsAt(settingsAppearance)
			settle(open(a))
		}},
		{"download-queue", func(open func(*app) *ui.Tester) {
			a := queueTestApp()
			a.dl.queue.Failed = []failedJob[model.Track]{{Item: model.Track{ID: 9, Name: "失败的歌"}, Reason: "网络中断"}}
			settle(open(a))
		}},
	}
	for _, size := range [][2]int{{1180, 780}, {880, 580}} {
		for _, zoom := range []float64{1, 1.5, 2} {
			for _, dark := range []bool{false, true} {
				for _, s := range scenes {
					if zoom != 1 && (s.name == "filter-none" || s.name == "filter-some" || s.name == "download-queue") {
						continue
					}
					var tt *ui.Tester
					s.make(func(a *app) *ui.Tester {
						if zoom != 1 {
							a.settings.UIZoom = zoom
						}
						tt = ui.NewTester(a.view, size[0], size[1])
						tt.SetDark(dark)
						settle(tt)
						return tt
					})
					look := "light"
					if dark {
						look = "dark"
					}
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d-%d-%s.png", s.name, size[0], size[1], int(zoom*100), look)))
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(f, tt.Image()); err != nil {
						t.Fatal(err)
					}
					f.Close()
				}
			}
		}
	}
}
