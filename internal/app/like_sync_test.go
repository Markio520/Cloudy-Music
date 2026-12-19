package app

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
)

func likedTestPage(t *testing.T) (*app, *model.Playlist, func()) {
	t.Helper()
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.settings = defaultSettings()
	a.restored = true
	var tracks []model.Track
	for i := 80; i > 0; i-- {
		tracks = append(tracks, model.Track{ID: int64(i), Name: fmt.Sprintf("歌曲%03d", i), Duration: 200000})
	}
	a.likeAll(tracks)
	next()
	a.route = route{page: pagePlaylist, id: likedCollection}
	return a, &a.library.likes, next
}

// Removing one local favorite preserves the list, viewport, search and sort.
func TestUnlikeKeepsPlaylistAndScroll(t *testing.T) {
	a, pl, next := likedTestPage(t)
	var removed model.Track
	a.plView = plView{route: a.route, query: "歌曲", sort: 1}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	a.trackList.ScrollTo(40, ui.Start)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	first, _ := a.trackList.Visible()
	if first < 10 {
		t.Fatalf("test did not scroll: first=%d", first)
	}
	clicked := false
	for i := 1; i <= 80; i++ {
		if r, ok := tt.Find(fmt.Sprintf("歌曲%03d", i)); ok && r.Y > 240 && r.Y+r.H < 600 {
			// The first virtual row can be under the sticky heading. Use a
			// visible row's heart, beside its duration column.
			tt.ClickAt(r.X+r.W-86, r.Y+r.H/2)
			removed = pl.Tracks[i-1]
			clicked = true
			break
		}
	}
	if !clicked {
		t.Fatal("no visible song to unlike")
	}
	next()
	tt.Frame()
	after, _ := a.trackList.Visible()
	if a.localPlaylist(likedCollection) != pl || len(pl.Tracks) != 79 || a.isLiked(&removed) {
		t.Fatal("unlike emptied or reloaded the page instead of removing one row")
	}
	if after < first-1 || after > first+1 || a.plView.query != "歌曲" || a.plView.sort != 1 {
		t.Fatalf("lost scroll/search/sort: before=%d after=%d", first, after)
	}
}

// Likes edited in a page must not shorten the queue that was started from its old slice.
func TestUnlikeKeepsPlaybackQueue(t *testing.T) {
	a, pl, next := likedTestPage(t)
	a.pl.Cue(pl.Tracks)
	a.toggleLike(&pl.Tracks[10])
	next()
	session, ok := a.pl.Session()
	if !ok || len(session.Queue) != 80 || session.Queue[10].ID != 11 || len(pl.Tracks) != 79 {
		t.Fatal("removing a favorite also changed playback queue")
	}
}

// Two fast toggles serialize through SQLite even before the UI receives the first update.
func TestLikeRapidClicksSerialize(t *testing.T) {
	a, pl, next := likedTestPage(t)
	tr := pl.Tracks[3]
	a.toggleLike(&tr)
	a.toggleLike(&tr)
	next()
	if a.isLiked(&tr) || len(pl.Tracks) != 79 {
		t.Fatal("first toggle lost")
	}
	next()
	if !a.isLiked(&tr) || len(pl.Tracks) != 80 {
		t.Fatal("later toggle lost")
	}
}

// A snapshot returned by a private sync must precede the local edits queued behind it.
func TestPrivateLibrarySyncKeepsLaterEdits(t *testing.T) {
	_, device := round2Cloud(t)
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	tr := model.Track{ID: 55, Name: "Test", SourceID: "demo", SourceKey: "55"}
	a.toggleLike(&tr)
	next()
	a.changeLibrary(libraryCommand{kind: "sync", device: device})
	a.toggleLike(&tr)
	next()
	next()
	// 导入清单的网络交换在写入协程之外：同步结果可能晚于后来的本地写交付，
	// 但最终状态必须以后来的本地写为准，且同步已经把之前的 like 上传。
	if !round2HasKey(round2Changes(t, device), "55") {
		t.Fatal("first sync did not include the like")
	}
	if a.isLiked(&tr) {
		t.Fatal("sync overwrote a later unlike")
	}
	a.changeLibrary(libraryCommand{kind: "sync", device: device})
	next()
	if a.isLiked(&tr) {
		t.Fatal("later sync revived a removed favorite")
	}
}
