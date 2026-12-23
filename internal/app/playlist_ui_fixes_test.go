package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestSongMenuQueueActionsUnambiguous(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	cur := model.Track{ID: 1, Name: "当前曲", LocalPath: "a.flac"}
	other := model.Track{ID: 2, Name: "待播曲", LocalPath: "b.flac"}
	tail := model.Track{ID: 3, Name: "原队尾", LocalPath: "c.flac"}
	a.pl.Cue([]model.Track{cur, tail})

	groups := a.songActions(&other, 0)
	if len(groups) == 0 || len(groups[0]) < 3 {
		t.Fatalf("unexpected song menu groups: %+v", groups)
	}
	want := []string{"下一首播放", "立即插播", "加入队尾"}
	for i, label := range want {
		if groups[0][i].label != label || groups[0][i].icon == nil {
			t.Fatalf("slot %d = %q (icon=%v), want %q with icon", i, groups[0][i].label, groups[0][i].icon != nil, label)
		}
	}

	// "加入队尾" appends without replacing current playback.
	groups[0][2].do()
	q := a.pl.Queue()
	if len(q) != 3 || q[2].ID != other.ID || a.pl.Current().ID != cur.ID {
		t.Fatalf("AddToQueue unexpected queue=%+v cur=%+v", q, a.pl.Current())
	}

	// "立即插播" plays immediately without clearing the existing queue.
	other2 := model.Track{ID: 4, Name: "插播曲", LocalPath: "d.flac"}
	g2 := a.songActions(&other2, 0)
	g2[0][1].do()
	if a.pl.Current() == nil || a.pl.Current().ID != other2.ID || len(a.pl.Queue()) < 3 {
		t.Fatalf("PlayNow unexpected cur=%+v queue=%d", a.pl.Current(), len(a.pl.Queue()))
	}
}

func TestSearchScopePreSubmitCancelAndStability(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.lib.loaded = true
	a.lib.tracks = []model.Track{
		{ID: 1, Name: "晴天", Artists: []model.Artist{{Name: "周杰伦"}}, LocalPath: "q.flac"},
		{ID: 2, Name: "晴天 Live", Artists: []model.Artist{{Name: "周杰伦"}}, LocalPath: "q2.flac"},
	}

	// Pre-submit scope selector in librarySearchField.
	ttField := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.librarySearchField(c)
		a.menuOverlay(c)
	}, 260, 400)
	ttField.Frame()
	if !ttField.HasText("范围：全部") {
		t.Fatalf("expected pre-submit scope chip, got %v", ttField.Texts())
	}
	if err := chooseItem(ttField, "搜索范围：全部", "本地音乐"); err != nil {
		t.Fatal(err)
	}
	if a.catalog.filter != "local" {
		t.Fatalf("expected pre-submit filter=local, got %q", a.catalog.filter)
	}

	// Clearing search input cancels in-flight remote search.
	canceled := false
	a.query = "晴天"
	a.catalog.searching.cancel = func() { canceled = true }
	ttField.Frame()
	if err := ttField.Click("清除搜索"); err != nil {
		t.Fatal(err)
	}
	if !canceled || a.query != "" || a.catalog.searching.cancel != nil {
		t.Fatalf("clear did not cancel search: canceled=%v query=%q", canceled, a.query)
	}

	// Progressive search: filter position stays stable from 0 -> 2 results,
	// and "停止" cancels remote search WITHOUT clearing already-found results.
	a.catalog.filter = ""
	a.route = route{page: pageSearch, query: "周杰伦"}
	a.catalog.matches = nil
	a.lib.tracks = nil
	stopCalled := false
	_, cancel := context.WithCancel(context.Background())
	a.catalog.searching.cancel = func() {
		stopCalled = true
		cancel()
	}

	ttSearch := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.independentContent(c)
	}, 1100, 760)
	ttSearch.Frame()
	ttField.Frame()
	filter0, ok := ttField.Find("搜索范围：全部")
	if !ok {
		t.Fatalf("missing scope filter at 0 results: %v", ttSearch.Texts())
	}

	// Progressive results arrive (0 -> 2).
	a.catalog.matches = []model.Track{
		{ID: 10, Name: "晴天", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 269000, Candidates: []customsource.Candidate{{SourceID: "s1", Key: "k1", Codec: "flac"}}},
		{ID: 11, Name: "稻香", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 223000, Candidates: []customsource.Candidate{{SourceID: "s1", Key: "k2", Codec: "flac"}}},
	}
	ttSearch.Frame()
	ttField.Frame()
	filter2, ok := ttField.Find("搜索范围：全部")
	if !ok {
		t.Fatal("missing scope filter at 2 results")
	}
	if abs(filter2.X-filter0.X) > 1 {
		t.Fatalf("filter button shifted during progressive search: x=%.1f -> %.1f", filter0.X, filter2.X)
	}
	if _, exists := ttSearch.Find("全部音源"); exists {
		t.Fatal("duplicate scope filter on search results page")
	}
	// Duplicate "2 首" header count must not appear beside listTools "共 2 首 · ...".
	if slices.Contains(ttSearch.Texts(), "2 首") {
		t.Fatalf("duplicate header count appeared: %v", ttSearch.Texts())
	}
	// Source badge must NOT have stray leading " · FLAC" when source name is empty.
	for _, txt := range ttSearch.Texts() {
		if strings.HasPrefix(txt, " · ") {
			t.Fatalf("stray leading separator in badge: %q", txt)
		}
	}
	if !ttSearch.HasText("FLAC") {
		t.Fatalf("expected clean FLAC badge, got %v", ttSearch.Texts())
	}

	// Clicking "停止" cancels the request without clearing already-found matches.
	if err := ttSearch.Click("停止"); err != nil {
		t.Fatal(err)
	}
	ttSearch.Frame()
	if !stopCalled || a.catalog.searching.cancel != nil {
		t.Fatalf("stop did not cancel active search: stopCalled=%v", stopCalled)
	}
	if len(a.catalog.matches) != 2 {
		t.Fatalf("stop cleared already-found results: got %d", len(a.catalog.matches))
	}
}

func TestEmptyCollectionsMultiSelectPickerAndUndo(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.settings = defaultSettings()
	a.lib.loaded = true
	a.lib.tracks = []model.Track{
		{ID: 1, Name: "晴天", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 269000, LocalPath: "q.flac"},
		{ID: 2, Name: "稻香", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 223000, LocalPath: "d.flac"},
	}

	// Create an empty custom playlist.
	a.changeLibrary(libraryCommand{kind: "create", name: "深夜歌单"})
	next()
	if len(a.library.lists) != 1 {
		t.Fatalf("expected 1 playlist, got %d", len(a.library.lists))
	}
	pid := a.library.lists[0].ID

	// 1. Empty custom playlist shows only actions for this playlist.
	a.route = route{page: pagePlaylist, id: pid}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.independentContent(c)
		a.libraryDialog(c)
		a.paneToasts(c)
	}, 1100, 760)
	tt.Frame()
	if tt.HasText("导入歌单…") {
		t.Fatal("import creates a different playlist")
	}
	for _, label := range []string{"添加歌曲", "管理歌单"} {
		if !tt.HasText(label) {
			t.Fatalf("empty playlist missing %q: %v", label, tt.Texts())
		}
	}

	// Open multi-select song picker, select both tracks, confirm add.
	if err := tt.Click("添加歌曲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.library.edit.open || a.library.edit.command.kind != "pick" {
		t.Fatalf("picker did not open: %+v", a.library.edit)
	}
	if err := tt.Click("晴天"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("稻香"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("添加 (2)"); err != nil {
		t.Fatalf("picker confirm missing: %v (%v)", err, tt.Texts())
	}
	next()
	tt.Frame()
	if pl := a.localPlaylist(pid); pl == nil || len(pl.Tracks) != 2 {
		t.Fatalf("picker did not add 2 tracks to playlist: %+v", pl)
	}

	// 2. Duplicate playlist name warning in create dialog.
	a.createLocalPlaylist()
	a.library.edit.command.name = "深夜歌单"
	tt.Frame()
	if !tt.HasText("已存在同名歌单") {
		t.Fatalf("missing duplicate playlist name warning: %v", tt.Texts())
	}
	a.library.edit.open = false

	// 3. Removing a track from a playlist offers undo that restores it.
	pl := a.localPlaylist(pid)
	acts := a.playlistActions(&pl.Tracks[0], pid)
	var removeDo func()
	for _, act := range acts {
		if act.label == "从歌单中移除" {
			removeDo = act.do
		}
	}
	if removeDo == nil {
		t.Fatal("missing remove action")
	}
	removeDo()
	next()
	tt.Frame()
	if len(a.localPlaylist(pid).Tracks) != 1 {
		t.Fatalf("expected 1 track after remove, got %d", len(a.localPlaylist(pid).Tracks))
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("expected undo toast button on playlist track removal: %v (%v)", err, tt.Texts())
	}
	next()
	tt.Frame()
	if len(a.localPlaylist(pid).Tracks) != 2 {
		t.Fatalf("undo did not restore removed track: got %d", len(a.localPlaylist(pid).Tracks))
	}

	// 4. Empty Likes shows "去音乐库" and "去私人 FM".
	a.route = route{page: pagePlaylist, id: likedCollection}
	tt.Frame()
	if !tt.HasText("去音乐库") || !tt.HasText("去私人 FM") {
		t.Fatalf("empty likes missing direct actions: %v", tt.Texts())
	}

	// 5. Empty Recent shows "去音乐库"; populated Recent shows "清空记录" with undo.
	a.route = route{page: pageRecent}
	tt.Frame()
	if !tt.HasText("去音乐库") {
		t.Fatalf("empty recent missing 去音乐库: %v", tt.Texts())
	}
	a.recordLocalPlay(a.lib.tracks[0])
	next()
	a.library.recent.Tracks = []model.Track{a.lib.tracks[0]}
	tt.Frame()
	if err := tt.Click("清空全部记录（1）"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(a.localRecent()) != 1 {
		t.Fatal("cleared without confirmation")
	}
	if err := tt.Click("确认清空"); err != nil {
		t.Fatalf("populated recent missing 清空记录: %v (%v)", err, tt.Texts())
	}
	next()
	tt.Frame()
	if len(a.localRecent()) != 0 {
		t.Fatalf("expected recent cleared, got %d", len(a.localRecent()))
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("expected undo toast button after clearing recent: %v (%v)", err, tt.Texts())
	}
	next()
	tt.Frame()
	if len(a.localRecent()) != 1 {
		t.Fatalf("undo did not restore recent history: got %d", len(a.localRecent()))
	}

	// 6. Empty Daily shows "添加文件夹", "管理音源", "去音乐库".
	a.lib.tracks = nil
	a.library.lists = nil
	a.library.recent.Tracks = nil
	a.library.picks = localPicks{}
	a.route = route{page: pageDaily}
	tt.Frame()
	for _, label := range []string{"添加文件夹", "管理音源", "去音乐库"} {
		if !tt.HasText(label) {
			t.Fatalf("empty daily missing %q: %v", label, tt.Texts())
		}
	}
}

func TestHomePopulatedOverviewStripDataDriven(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.lib.loaded = true
	a.lib.tracks = []model.Track{
		{ID: 1, Name: "晴天", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 269000, LocalPath: "q.flac"},
		{ID: 2, Name: "稻香", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 223000, LocalPath: "d.flac"},
	}
	a.route = route{page: pageHome}

	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.independentContent(c)
	}, 1100, 760)
	tt.Frame()

	// Without recent plays or likes, those overview tiles must NOT appear as fake placeholders.
	if tt.HasText("最近播放") || tt.HasText("我喜欢的音乐") {
		t.Fatalf("home overview showed empty placeholder tiles: %v", tt.Texts())
	}
	if tt.HasText("每日推荐") || tt.HasText("私人 FM") || !tt.HasText("全部曲库") || !tt.HasText("播放全部") {
		t.Fatalf("home must offer playback without duplicate navigation: %v", tt.Texts())
	}

	// Populated collections must not duplicate the sidebar either.
	a.library.recent.Tracks = []model.Track{a.lib.tracks[0]}
	a.library.likes.Tracks = []model.Track{a.lib.tracks[1]}
	tt.Frame()
	if tt.HasText("最近播放") || tt.HasText("我喜欢的音乐") || !tt.HasText("晴天") || !tt.HasText("稻香") {
		t.Fatalf("home duplicated links or lost music: %v", tt.Texts())
	}
}
