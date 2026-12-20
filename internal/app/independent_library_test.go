package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func openTestLibrary(t *testing.T, path string) (*app, func()) {
	t.Helper()
	old := independent
	independent = true
	t.Cleanup(func() { independent = old })
	a := newTestApp()
	replies := make(chan func(), 64)
	started := time.Now()
	a.startLibrary(path, func(deliver func()) { replies <- deliver })
	t.Cleanup(func() {
		start := time.Now()
		a.flushLibrary()
		if t.Failed() {
			t.Logf("SQLite worker shutdown=%v pending replies=%d", time.Since(start), len(replies))
		}
	})
	step := 0
	return a, func() {
		t.Helper()
		step++
		select {
		case fn := <-replies:
			fn()
		case <-time.After(time.Second):
			t.Fatalf("SQLite callback %d timed out after 1s (first is load, worker age=%v, commands=%d, replies=%d)", step, time.Since(started), len(a.library.commands), len(replies))
		}
	}
}

// Both favorites and playlists must preserve the resolver keys after restarting.
func TestIndependentCandidateRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	a, next := openTestLibrary(t, path)
	next()
	song := model.Track{ID: customsource.GlobalID("a", "55"), Name: "test", SourceID: "a", SourceKey: "55", Candidates: []customsource.Candidate{{SourceID: "a", Key: "55"}, {SourceID: "b", Key: "remote"}}}
	a.toggleLike(&song)
	next()
	a.changeLibrary(libraryCommand{kind: "create", name: "saved", tracks: []model.Track{song}})
	next()
	a.flushLibrary()
	b, load := openTestLibrary(t, path)
	load()
	for _, list := range [][]model.Track{b.localLikes(), b.localPlaylists()[0].Tracks} {
		if len(list) != 1 || list[0].SourceKey != "55" || len(list[0].Candidates) != 2 || list[0].Candidates[1].Key != "remote" {
			t.Fatalf("lost resolver keys: %+v", list)
		}
	}
}

// A like or play submitted while the library loads survives immediate quit, including file-only and embedded metadata.
func TestIndependentLibraryRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	a, _ := openTestLibrary(t, path)
	song := model.Track{ID: 55, Name: "曲目", Duration: 189100, CustomLyrics: "[00:01]一句", Downloadable: true, SourceID: "source-1"}
	file := model.Track{Name: "本机", LocalPath: "test.flac"}
	a.toggleLike(&song)
	a.toggleLike(&file)
	a.toggleLike(&song)
	a.toggleLike(&song)
	a.recordLocalPlay(song)
	a.recordLocalPlay(file)
	a.recordLocalPlay(song)
	a.flushLibrary()
	b, next := openTestLibrary(t, path)
	next()
	if !b.isLiked(&song) || !b.isLiked(&file) || len(b.localLikes()) != 2 || b.localLikes()[0].ID != 55 {
		t.Fatalf("lost a local heart after restart: %+v", b.localLikes())
	}
	got := b.localRecent()
	if len(got) != 2 || got[0].ID != 55 || got[0].CustomLyrics != song.CustomLyrics || got[0].SourceID != song.SourceID || !got[0].Downloadable || got[1].LocalPath != file.LocalPath {
		t.Fatalf("history lost order or metadata: %+v", got)
	}
	if len(b.localListActions(likedCollection)) != 0 {
		t.Fatal("offered to delete built-in likes")
	}
	b.recordLocalPlay(file)
	next()
	if now := b.localRecent(); len(now) != 2 || now[0].LocalPath != file.LocalPath || got[0].ID != song.ID {
		t.Fatal("replaying a file duplicated it or rewrote the old snapshot")
	}
}

// A file without a service ID can be liked and added to a new playlist, then renamed, removed and deleted without login.
func TestIndependentPlaylistDialog(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	file := model.Track{ID: -123, Name: "曲目", LocalPath: "test.wav", Duration: 180000, Artists: []model.Artist{{Name: "本地歌手"}}}
	a.lib.tracks = []model.Track{file}
	a.settings = defaultSettings()
	a.restored = true
	a.route = route{page: pageHome}
	dark := false
	tt := ui.NewTester(func(c *ui.Context) {
		if dark {
			c.SetTheme(ui.DarkTheme())
		}
		a.view(c)
	}, 1100, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	menu := func(row string, choices ...string) {
		t.Helper()
		settle(tt)
		if err := tt.RightClick(row); err != nil {
			t.Fatal(err)
		}
		if err := chooseItem(tt, choices...); err != nil {
			t.Fatalf("%v: %v", err, tt.Texts())
		}
		settle(tt)
	}
	r, ok := tt.Find(file.Name)
	if !ok {
		t.Fatal("local track missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	settle(tt)
	click("喜欢")
	next()
	if !a.isLiked(&file) || a.automationState().SignedIn {
		t.Fatal("heart did not work locally")
	}
	menu(file.Name, "添加到歌单", "新建歌单…")
	tt.Type("  本机曲目  ")
	saveFixFrame(t, tt, "library-create.png")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	next()
	lists := a.localPlaylists()
	if len(lists) != 1 || lists[0].ID <= 0 || lists[0].Name != "本机曲目" || len(lists[0].Tracks) != 1 || lists[0].Tracks[0].ID != file.ID || a.route.id != lists[0].ID {
		t.Fatalf("new playlist %+v route %+v", lists, a.route)
	}
	id := lists[0].ID
	before := lists[0].Tracks
	dark = true
	menu("本机曲目", "重命名…")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("新名字")
	click("保存")
	next()
	if a.localPlaylist(id).Name != "新名字" {
		t.Fatal("failed to rename")
	}
	a.localPlaylistActions(file)[0].sub[1][0].do()
	next()
	if a.localPlaylist(id).TrackCount != 1 {
		t.Fatal("duplicate song added")
	}
	menu(file.Name, "从歌单中移除")
	next()
	if len(a.localPlaylist(id).Tracks) != 0 || before[0].ID != file.ID || !a.isLiked(&file) {
		t.Fatal("removal changed the old queue or likes")
	}
	menu("新名字", "删除歌单…")
	saveFixFrame(t, tt, "library-delete.png")
	click("取消")
	if a.localPlaylist(id) == nil || a.library.edit.open {
		t.Fatal("cancel did not keep playlist")
	}
	menu("新名字", "删除歌单…")
	click("删除")
	next()
	if a.localPlaylist(id) != nil || a.route.page != pageHome {
		t.Fatal("deleted list remained open")
	}
}

// Local suggestions prefer new recordings by liked artists, deduplicate results and ignore lossy files.
func TestIndependentRecommendations(t *testing.T) {
	artist := []model.Artist{{Name: "歌手"}}
	likes := []model.Track{{ID: 1, Artists: artist}}
	library := []model.Track{{ID: 1, Artists: artist}, {ID: 2}, {ID: 3, Artists: artist}, {ID: -1, Artists: artist, LocalPath: "test.mp3"}}
	got := rankLocalSongs(1, likes, nil, [][]model.Track{library, library})
	if len(got) != 3 || got[0].ID != 3 {
		t.Fatalf("recommendations %+v", got)
	}
}
