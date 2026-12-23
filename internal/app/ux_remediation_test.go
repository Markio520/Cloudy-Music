package app

import (
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUXBrand(t *testing.T) {
	for _, name := range []string{"Cloudy", "Cloudy Music", "Cloudy Test"} {
		old := mygo.App.Name()
		mygo.App.SetName(name)
		for _, dark := range []bool{true, false} {
			want := "gradient"
			if name == "Cloudy Test" {
				want = "test"
			}
			if !strings.Contains(brandFile("", dark, true), want) || !strings.Contains(brandFile("cat", dark, true), "cat") || !strings.Contains(brandFile("solid", dark, true), "solid") {
				t.Error(name, dark)
			}
		}
		mygo.App.SetName(old)
	}
}
func TestUXIdentity(t *testing.T) {
	for _, pair := range [][]model.Track{
		{{ID: 18, SourceID: "blue", SourceKey: "x"}, {ID: 18, SourceID: "amber", SourceKey: "y"}},
		{{ID: 18, LocalPath: "a"}, {ID: 18, LocalPath: "b"}},
		{{ID: 18, ProgramID: 10}, {ID: 18, ProgramID: 11}},
	} {
		a := newTestApp()
		pair[0].Name = "Blue"
		pair[1].Name = "Amber"
		a.plView.query = "Amber"
		shown := a.listShown(pair)
		q, i := a.queueShown(shown, 0)
		if q[i].Name != "Amber" {
			t.Error("resolved", q[i].Name)
		}
		a.startSongsBatch()
		a.clickBatch(pair, 1, 0)
		if got := a.chosenOf(pair); len(got) != 1 || got[0].Name != "Amber" {
			t.Errorf("selected %d", len(got))
		}
	}
}
func TestUXVisibleSelection(t *testing.T) {
	for _, page := range []string{"playlist", "likes", "downloads", "home", "recent", "search"} {
		t.Run(page, func(t *testing.T) {
			a := testDownloadApp(t)
			if err := os.MkdirAll(a.settings.DownloadFolder, 0700); err != nil {
				t.Fatal(err)
			}
			a.restored = true
			tracks := []model.Track{{ID: 1, Name: "Blue"}, {ID: 2, Name: "Amber"}, {ID: 3, Name: "Green"}}
			for i := range tracks {
				tr := &tracks[i]
				tr.LocalPath = filepath.Join(a.settings.DownloadFolder, tr.Name+".flac")
				if err := os.WriteFile(tr.LocalPath, []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				a.dl.items = append(a.dl.items, download.Item{Track: *tr, Path: tr.LocalPath})
			}
			pl := model.Playlist{ID: 42, Name: "通勤", Tracks: tracks, TrackCount: 3}
			a.library.lists = []model.Playlist{pl}
			switch page {
			case "playlist":
				a.open(route{page: pagePlaylist, id: 42})
			case "likes":
				pl.ID = likedCollection
				a.library.likes = pl
				a.open(route{page: pagePlaylist, id: likedCollection})
			case "downloads":
				a.open(route{page: pageDownloads})
			case "home":
				a.open(route{page: pageHome})
			case "recent":
				a.library.recent = pl
				a.open(route{page: pageRecent})
			case "search":
				a.open(route{page: pageSearch, query: "e"})
			}
			tt := ui.NewTester(a.view, 1040, 780)
			settle(tt)
			click := func(s string) {
				t.Helper()
				if err := tt.Click(s); err != nil {
					t.Fatal(err, tt.Texts())
				}
				settle(tt)
			}
			a.plView.query = "Blue"
			settle(tt)
			click("批量操作")
			click("全选")
			if len(a.batch.selected) != 1 || len(a.chosenOf(tracks)) != 1 {
				t.Errorf("Blue selected %d", len(a.batch.selected))
			}
			if page == "downloads" {
				items := a.downloadBatchItems()
				if len(items) != 1 || items[0].Path != tracks[0].LocalPath {
					t.Error("wrong files")
				}
				a.confirmDeleteSelectedDownloads()
				a.dl.items[0], a.dl.items[1] = a.dl.items[1], a.dl.items[0]
				a.noteDownloads()
				a.deleteDownload()
				for i, tr := range tracks {
					_, err := os.Stat(tr.LocalPath)
					if i == 0 && !os.IsNotExist(err) || i > 0 && err != nil {
						t.Errorf("file %d %v", i, err)
					}
				}
				return
			}
			a.plView.query = "absent"
			settle(tt)
			if len(a.batch.selected) != 0 || tt.HasText("全选") {
				t.Error("hidden selection retained")
			}
			a.plView.query = ""
			a.plView.sort = 1
			settle(tt)
			click("全选")
			click("加入队列")
			if got := a.pl.Queue(); len(got) != 3 || got[0].Name != "Amber" || tracks[0].Name != "Blue" {
				t.Error("queue order", len(got))
			}
		})
	}
}
func TestUXLibrary(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "ux.db"))
	next()
	tracks := []model.Track{{ID: 1, Name: "Blue"}, {ID: 2, Name: "Amber"}, {ID: 3, Name: "Green"}}
	if len(artistGroups(tracks)) != 1 {
		t.Error("unknown artist split")
	}
	a.changeLibrary(libraryCommand{kind: "create", name: "Mix", tracks: tracks})
	next()
	id := a.route.id
	for _, group := range a.listMenu(id) {
		for _, act := range group {
			if strings.Contains(act.label, "管理导入") {
				t.Error("ordinary list")
			}
		}
	}
	for _, act := range a.playlistActions(&tracks[1], id) {
		if act.label == "从歌单中移除" {
			act.do()
			next()
		}
	}
	a.library.edit.pendingToast.do()
	next()
	if got := a.localPlaylist(id).Tracks; len(got) != 3 || got[1].Name != "Amber" {
		t.Error("wrong undo order")
	}
	a.likeAll(tracks)
	next()
	if !strings.Contains(a.toast, "已喜欢 3 首") {
		t.Error(a.toast)
	}
	a.unlikeAll(tracks)
	next()
	if !strings.Contains(a.toast, "已取消喜欢 3 首") {
		t.Error(a.toast)
	}
	blocked := []model.Track{{ID: 18, Fee: 1}}
	a.addAllToQueue(blocked)
	if !strings.Contains(a.toast, "不可播") {
		t.Error(a.toast)
	}
	a.playNext(blocked)
	if len(a.pl.Queue()) != 0 {
		t.Error("blocked queued")
	}
	a.catalog.tracks = tracks
	a.setSearchScope("local")
	a.queryCatalog("")
	if len(a.catalog.tracks) != 3 {
		t.Error("lost catalog")
	}
}
func TestUXFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES")
	}
	for _, w := range []int{880, 1040, 1180} {
		for _, dark := range []bool{true, false} {
			a := testDownloadApp(t)
			if err := os.MkdirAll(a.settings.DownloadFolder, 0700); err != nil {
				t.Fatal(err)
			}
			a.restored = true
			pl := model.Playlist{ID: 42, Name: "通勤", Tracks: []model.Track{{ID: 1, Name: "Blue"}, {ID: 2, Name: "Amber"}, {ID: 3, Name: "Green"}}}
			a.library.lists = []model.Playlist{pl}
			a.open(route{page: pagePlaylist, id: 42})
			tt := ui.NewTester(a.view, w, 780)
			tt.SetDark(dark)
			settle(tt)
			a.startBatch(&pl)
			a.clickBatch(pl.Tracks, 1, 0)
			a.say("selected", "已创建歌单")
			settle(tt)
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("ux-%d-%t.png", w, dark)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestUXRecentAndUndoRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "isolated.sqlite")
	a, next := openTestLibrary(t, path)
	next()
	a.restored = true
	a.settings = defaultSettings()
	tracks := []model.Track{{ID: 1, Name: "Blue"}, {ID: 2, Name: "Amber"}, {ID: 3, Name: "Green"}, {ID: 4, Name: "New"}}
	for _, tr := range tracks[:3] {
		a.recordLocalPlay(tr)
		next()
	}
	a.open(route{page: pageRecent})
	tt := ui.NewTester(a.view, 1040, 760)
	settle(tt)
	a.plView.query = "Blue"
	settle(tt)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err, tt.Texts())
		}
		settle(tt)
	}
	if tt.HasText("清空全部记录（3）") {
		t.Fatal("destructive action beside play")
	}
	click("更多")
	click("清空全部记录（3）")
	if len(a.localRecent()) != 3 {
		t.Fatal("clear before confirm")
	}
	click("确认清空")
	next()
	if len(a.localRecent()) != 0 {
		t.Fatal("not cleared")
	}
	undo := a.library.edit.pendingToast
	if undo == nil {
		t.Fatal("missing undo")
	}
	a.recordLocalPlay(tracks[3])
	next()
	undo.do()
	next()
	got := a.localRecent()
	if len(got) != 4 || got[0].ID != 4 || got[1].ID != 3 || got[2].ID != 2 || got[3].ID != 1 {
		t.Fatal("recent order")
	}
	a.changeLibrary(libraryCommand{kind: "create", name: "commute", tracks: tracks[:3]})
	next()
	id := a.route.id
	a.changeLibrary(libraryCommand{kind: "remove", id: id, tracks: tracks[1:2], original: tracks[:3]})
	next()
	undo = a.library.edit.pendingToast
	a.changeLibrary(libraryCommand{kind: "add", id: id, tracks: tracks[3:]})
	next()
	a.changeLibrary(libraryCommand{kind: "remove", id: id, tracks: tracks[:1]})
	next()
	undo.do()
	next()
	a.flushLibrary()
	b, loaded := openTestLibrary(t, path)
	loaded()
	got = b.localPlaylist(id).Tracks
	if len(got) != 3 || got[0].ID != 2 || got[1].ID != 3 || got[2].ID != 4 {
		t.Fatal("undo lost concurrent changes")
	}
}

func TestUXFullListAndSearchClear(t *testing.T) {
	a := testDownloadApp(t)
	a.restored = true
	for i := range 101 {
		a.lib.tracks = append(a.lib.tracks, model.Track{ID: int64(i + 1), LocalPath: fmt.Sprintf("fixture-%d.wav", i), Name: fmt.Sprintf("Blue %03d", i)})
	}
	a.open(route{page: pageSearch, query: "Blue"})
	tt := ui.NewTester(a.view, 880, 760)
	settle(tt)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("批量操作")
	click("全选")
	if len(a.batch.selected) != 101 {
		t.Fatal("viewport-only selection")
	}
	a.plView.query = "Green"
	settle(tt)
	if len(a.batch.selected) != 0 || len(a.shownTracks) != 0 || !tt.HasText("全局搜索 · Blue") {
		t.Fatal("nested search not cleared")
	}
	click("清除列表筛选")
	if len(a.shownTracks) != 101 {
		t.Fatal("lost global results")
	}
	click("取消")
	click("清除搜索")
	if a.query != "" || a.route.page != pageHome || a.plView.query != "" {
		t.Error("stale search")
	}
	a.back()
	settle(tt)
	if a.query != "Blue" || a.route.query != "Blue" {
		t.Error("lost search history")
	}
}

func TestUXHomeRefreshLoopback(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"tracks":[{"id":18,"title":"Remote","artists":["Demo"],"durationMs":12000}]}`)
	}))
	defer server.Close()
	a := customSourceApp(t, "")
	replies := make(chan func(), 16)
	a.catalog.post = func(fn func()) { replies <- fn }
	cfg := a.sources.copyConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Name: "Loop", Enabled: true, Type: "http", Endpoint: server.URL + "/resolve", SearchEndpoint: server.URL + "/search"}}
	publishFixture(t, a, cfg)
	a.lib.tracks = []model.Track{{Name: "Blue", LocalPath: "b.wav"}, {Name: "Amber", LocalPath: "a.wav"}, {Name: "Green", LocalPath: "g.wav"}}
	a.catalog.filter = "local"
	a.queryCatalog("Blue")
	if hits.Load() != 0 || a.catalog.searching.cancel != nil {
		t.Fatal("local search went online")
	}
	a.queryCatalog("")
	for a.catalog.listing.cancel != nil {
		select {
		case fn := <-replies:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("refresh timeout")
		}
	}
	if hits.Load() == 0 || len(a.catalogTracks("")) != 4 {
		t.Fatalf("hits=%d tracks=%d", hits.Load(), len(a.catalogTracks("")))
	}
	if got := a.catalogTracks("Blue"); len(got) != 1 || got[0].Name != "Blue" {
		t.Fatal("search scope leaked")
	}
}

func TestUXQueueCancelReopenAndUndo(t *testing.T) {
	a := editTestApp()
	tracks := []model.Track{{ID: 18, Name: "Blue", LocalPath: "blue.wav"}, {ID: 18, Name: "Amber", LocalPath: "amber.wav"}}
	a.pl.Cue(tracks)
	tt := ui.NewTester(a.view, 1040, 750)
	settle(tt)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err, tt.Texts())
		}
		settle(tt)
	}
	click("播放队列")
	click("停止并清空队列")
	click("取消")
	if len(a.pl.Queue()) != 2 {
		t.Fatal("cancel stopped queue")
	}
	click("停止并清空队列")
	click("关闭")
	settle(tt)
	click("播放队列")
	if tt.HasText("确认清空") {
		t.Fatal("stale confirmation")
	}
	click("停止并清空队列")
	click("确认清空")
	if a.pl.Current() != nil || len(a.pl.Queue()) != 0 {
		t.Fatal("queue not stopped")
	}
	click("撤销")
	if got := a.pl.Queue(); len(got) != 2 || got[0].Name != "Blue" || got[1].Name != "Amber" {
		t.Fatal("lost queue")
	}
}

func TestUXAlbumSelection(t *testing.T) {
	a := testDownloadApp(t)
	a.restored = true
	songs := []model.Track{{ID: 18, Name: "Blue", SourceID: "u", SourceKey: "one", Album: model.Album{ID: 1, Name: "Mix"}}, {ID: 18, Name: "Amber", SourceID: "u", SourceKey: "two", Album: model.Album{ID: 2, Name: "Other"}}, {ID: 3, Name: "Green", Album: model.Album{ID: 1, Name: "Mix"}}}
	a.library.lists = []model.Playlist{{ID: 42, Tracks: songs, Name: "Commute"}}
	a.open(route{page: pagePlaylist, id: 42})
	tt := ui.NewTester(a.view, 1040, 750)
	settle(tt)
	a.plView.sort = sortAlbum
	a.plView.album = albumKey(&songs[0])
	settle(tt)
	a.startBatch(a.localPlaylist(42))
	settle(tt)
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settle(tt)
	if got := a.chosenOf(songs); len(got) != 2 || got[0].Name != "Blue" || got[1].Name != "Green" {
		t.Fatal("album selection")
	}
	a.plView.album = albumKey(&songs[1])
	settle(tt)
	if len(a.batch.selected) != 0 {
		t.Fatal("album carried selections")
	}
}

func TestUXLogoutRequiresAcknowledgement(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, 0} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
			defer server.Close()
			if status == 0 {
				server.Close()
			}
			a := newTestApp()
			replies := make(chan func(), 4)
			a.privateCloud.postOverride = func(fn func()) { replies <- fn }
			device := cloud.Device{Base: server.URL, Token: cloud.ID(), Library: cloud.ID()}
			a.privateCloud.device = device
			a.logoutAccount(t.TempDir())
			takeCloudReply(t, replies)()
			if a.privateCloud.busy || a.privateCloud.device != device || !strings.Contains(a.toast, "未确认释放名额") {
				t.Fatalf("logout reported %q", a.toast)
			}
		})
	}
}
