package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A song found by a search of the list plays among all of the list, sorted
// as it shows (#213); an album opened stays that album.
func TestSearchedSongPlaysInItsList(t *testing.T) {
	song := func(id int64, name, singer string, album int64, ms int64) model.Track {
		return model.Track{ID: id, Name: name, Duration: ms, Artists: []model.Artist{{Name: singer}},
			Album: model.Album{ID: album, Name: "专辑" + string(rune('A'+album))}}
	}
	list := []model.Track{song(1, "晴天", "周杰伦", 1, 200000), song(2, "Anchor", "Novo Amor", 2, 300000),
		song(3, "稻香", "周杰伦", 1, 100000), song(3, "稻香", "周杰伦", 1, 100000)}
	ids := func(q []model.Track) (out []int64) {
		for _, tr := range q {
			out = append(out, tr.ID)
		}
		return
	}
	for _, tc := range []struct {
		name, query string
		sort        int
		album       bool
		pick, at    int
		want        []int64
	}{
		{"unsearched", "", 0, false, 1, 1, []int64{1, 2, 3, 3}},
		{"searched", "周杰伦", 0, false, 1, 2, []int64{1, 2, 3, 3}},
		{"the second of the same song", "稻香", 0, false, 1, 3, []int64{1, 2, 3, 3}},
		{"searched and sorted", "anchor", 3, false, 0, 0, []int64{2, 1, 3, 3}},
		{"searched in an album", "周杰伦", sortAlbum, true, 1, 1, []int64{1, 3, 3}},
	} {
		a := newTestApp()
		a.route = route{page: pagePlaylist, id: 1}
		a.plView = plView{route: a.route, query: tc.query, sort: tc.sort}
		if tc.album {
			a.plView.album = albumKey(&list[0])
		}
		shown := a.listShown(list)
		q, at := a.queueShown(shown, tc.pick)
		if got := ids(q); len(got) != len(tc.want) || at != tc.at {
			t.Errorf("%s: %v at %d, want %v at %d", tc.name, got, at, tc.want, tc.at)
			continue
		}
		for i := range tc.want {
			if q[i].ID != tc.want[i] {
				t.Errorf("%s: %v, want %v", tc.name, ids(q), tc.want)
				break
			}
		}
	}
	if list[0].ID != 1 {
		t.Error("the list's own songs moved")
	}
}

// A click on a song found replaces the queue with the whole list, from it.
func TestClickOnSearchedSongQueuesTheList(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pagePlaylist, id: 1}
	list := []model.Track{{ID: 1, Name: "晴天", LocalPath: "a"}, {ID: 2, Name: "稻香", LocalPath: "b"}}
	a.plView = plView{route: a.route, query: "稻香"}
	a.playPicked(a.queueShown(a.listShown(list), 0))
	if q := a.pl.Queue(); len(q) != 2 || a.pl.Current() == nil || a.pl.Current().ID != 2 {
		t.Errorf("queue of %d, playing %v", len(q), a.pl.Current())
	}
}

func TestPlayAllAndShuffleRespectActiveFilterAndSort(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := []model.Track{
		{ID: 1, Name: "晴天", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 269000, LocalPath: "a.flac"},
		{ID: 2, Name: "Anchor", Artists: []model.Artist{{Name: "Novo Amor"}}, Duration: 310000, LocalPath: "b.flac"},
		{ID: 3, Name: "稻香", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 223000, LocalPath: "c.flac"},
	}
	a.library.lists = []model.Playlist{{ID: 11, Name: "测试歌单", Tracks: tracks, TrackCount: len(tracks)}}
	a.route = route{page: pagePlaylist, id: 11}
	// Active filter + sort by duration desc (3) -> [晴天(1), 稻香(3)].
	a.plView = plView{route: a.route, query: "周杰伦", sort: 3}

	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.independentContent(c)
	}, 1100, 760)
	tt.Frame()

	if !tt.HasText("只播放筛选结果（2）") {
		t.Fatalf("expected filtered play label, got %v", tt.Texts())
	}
	if !tt.HasText("找到 2 首 / 共 3 首") {
		t.Fatalf("expected unified filtered count, got %v", tt.Texts())
	}
	if err := tt.Click("只播放筛选结果（2）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	q := a.pl.Queue()
	if len(q) != 2 || q[0].ID != 1 || q[1].ID != 3 {
		t.Fatalf("Play All ignored active filter/sort: got %+v", q)
	}

	// Shuffle also respects the active filter.
	if err := tt.Click("随机播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	q = a.pl.Queue()
	ids := make([]int64, len(q))
	for i := range q {
		ids[i] = q[i].ID
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{1, 3}) {
		t.Fatalf("Shuffle ignored active filter: got %v", ids)
	}

	// 1 match hides redundant Shuffle button.
	a.plView.query = "Anchor"
	tt.Frame()
	if !tt.HasText("只播放筛选结果（1）") || tt.HasText("随机播放") {
		t.Fatalf("single match should hide shuffle: %v", tt.Texts())
	}

	// 0 matches hides Play All & Shuffle so unfiltered tracks cannot be queued.
	a.plView.query = "完全不存在的关键词"
	tt.Frame()
	if tt.HasText("播放全部") || tt.HasText("播放结果") || tt.HasText("随机播放") {
		t.Fatalf("zero matches must hide play/shuffle buttons: %v", tt.Texts())
	}

	// Local listHeader also respects filter & sort and hides on 0 matches.
	a.route = route{page: pageLocal}
	a.lib.loaded = true
	a.lib.tracks = tracks
	a.settings.LocalFolders = []string{"C:\\Music"}
	a.plView = plView{route: a.route, query: "周杰伦", sort: 1} // sort by name, by pinyin: 稻香(3), 晴天(1)
	ttLocal := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.localPage(c)
	}, 1100, 760)
	ttLocal.Frame()
	if err := ttLocal.Click("只播放筛选结果（2）"); err != nil {
		t.Fatalf("listHeader did not show filtered play label: %v (%v)", err, ttLocal.Texts())
	}
	ttLocal.Frame()
	if q := a.pl.Queue(); len(q) != 2 || q[0].ID != 3 || q[1].ID != 1 {
		t.Fatalf("local listHeader Play ignored filter/sort: %+v", q)
	}
	a.plView.query = "没有匹配"
	ttLocal.Frame()
	if ttLocal.HasText("播放全部") || ttLocal.HasText("播放结果") || ttLocal.HasText("随机播放") {
		t.Fatalf("local listHeader must hide play/shuffle on 0 matches: %v", ttLocal.Texts())
	}

	// Floating playlistTop header also respects active filter and hides on 0 matches.
	a.route = route{page: pagePlaylist, id: 11}
	a.headGone = 300
	a.plView = plView{route: a.route, query: "Anchor"}
	ttTop := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.playlistTop(c)
	}, 800, 120)
	ttTop.Frame()
	if err := ttTop.Click("只播放筛选结果（1）"); err != nil {
		t.Fatalf("playlistTop did not use filtered play button: %v", err)
	}
	ttTop.Frame()
	if q := a.pl.Queue(); len(q) != 1 || q[0].ID != 2 {
		t.Fatalf("playlistTop ignored active filter: %+v", q)
	}
	a.plView.query = "无匹配"
	ttTop.Frame()
	if _, ok := ttTop.Find("只播放筛选结果（0）"); ok {
		t.Fatal("playlistTop should hide play button when 0 tracks match")
	}
	if _, ok := ttTop.Find("播放全部"); ok {
		t.Fatal("playlistTop should not show unfiltered play button when 0 tracks match")
	}
}
