package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/netease"
)

// socialAlbum shows the page of an album many saved, in a window w wide.
func socialAlbum(w int) (*app, *ui.Tester) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	al := &netease.AlbumProfile{Album: netease.Album{ID: 7, Name: "朔望凝待之庭 Where Roads Are Pledged to Cross"}, PublishTime: 1773100800000,
		Artists: []netease.Artist{{ID: 1, Name: "HOYO-MiX"}}, Description: "第二张挪德卡莱篇OST正式上线，专辑分为三张分碟，共收录73首原声音乐。"}
	for i := range 20 {
		al.Songs = append(al.Songs, netease.Track{ID: int64(100 + i), Name: fmt.Sprintf("泊船入梦 %d", i+1), Artists: al.Artists, Duration: 120000})
	}
	a.albums[7] = &albumData{album: al}
	a.route = route{page: pageAlbum, id: 7}
	tt := ui.NewTester(a.view, w, 800)
	tt.Frame()
	return a, tt
}

// A playlist counts the listener in as they save it, and out again as
// NetEase refuses.
func TestPlaylistSavedCounted(t *testing.T) {
	a := editTestApp()
	pl := &netease.Playlist{ID: 30, SubscribedCount: 41010}
	a.playlists[30] = pl
	at := a.setSaved(*pl, true, 0)
	if pl.SubscribedCount != 41011 {
		t.Errorf("saved by %d", pl.SubscribedCount)
	}
	a.setSaved(*pl, false, max(at, 0))
	a.setSaved(*pl, false, 0)
	if pl.SubscribedCount != 41010 {
		t.Errorf("undone: saved by %d", pl.SubscribedCount)
	}
}

// 分享 on an album's page copies its link, and a private playlist, whose
// link nobody else can open, offers none.
func TestSharePage(t *testing.T) {
	var copied string
	old := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = old }()
	_, tt := socialAlbum(1200)
	if err := chooseItem(tt, "分享", "复制专辑链接"); err != nil {
		t.Fatal(err)
	}
	if copied != "/album?id=7" {
		t.Errorf("copied %q", copied)
	}
	a := editTestApp()
	a.playlists[10].Creator.UserID, a.playlists[10].Privacy = a.profile.UserID, privatePlaylist
	tt = ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("分享"); ok {
		t.Error("a private playlist offers its link")
	}
}

// 下载 on an album's page asks first, and queues its songs only once
// confirmed.
func TestAlbumDownloadAsks(t *testing.T) {
	a, tt := socialAlbum(1200)
	if err := tt.Click("下载"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.dl.confirm.open || a.dl.queue.running != nil {
		t.Fatalf("asked %v, job %+v", a.dl.confirm.open, a.dl.queue.running)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.dl.confirm.open || a.dl.queue.running != nil || len(a.dl.queue.waiting) != 0 {
		t.Error("cancelling downloaded")
	}
}

// Save album and playlist pages in both themes and at four widths.
func TestSocialFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, page := range []string{"album", "saved", "liked"} {
		for _, dark := range []bool{false, true} {
			for _, w := range []int{880, 1180, 1440, 1707} {
				a, _ := socialAlbum(w)
				if page != "album" {
					pl := &netease.Playlist{ID: 30, Name: "原神bgm精选，学习工作用（至冬已更新）", Description: "所有专辑从头到尾听过一遍后，个人最喜欢的曲子们",
						PlayCount: 1694961, SubscribedCount: 41010, ShareCount: 402, Tracks: a.albums[7].album.Songs}
					pl.Creator.UserID, pl.Creator.Nickname = 2, "Ritabita"
					if page == "liked" {
						pl.Creator.UserID, pl.SpecialType, pl.SubscribedCount, pl.ShareCount, pl.Description = 1, 5, 1, 0, ""
					} else {
						pl.Subscribed = true
					}
					for i := range pl.Tracks {
						pl.Tracks[i].Album.PicURL = fmt.Sprint("cover", i)
					}
					a.playlists[30] = pl
					a.route = route{page: pagePlaylist, id: 30}
				}
				tt := ui.NewTester(a.view, w, 800)
				tt.SetDark(dark)
				tt.Frame()
				tt.Advance(2 * time.Second)
				tt.Frame()
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%v-%d.png", page, dark, w)))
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

// The share button shows a count only when it is positive.
func TestShareIsAnIcon(t *testing.T) {
	a := newTestApp()
	n := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Children(func() {
			a.sharePill(c, "歌单", "喜欢的音乐", "https://music.163.com/playlist?id=1", n, headFit{pad: 18, gap: 10})
		})
	}, 600, 200)
	tt.Frame()
	// Its name is the button's label, not a text of its own.
	if got := tt.Texts(); len(got) != 1 {
		t.Errorf("the share button shows %q", got)
	}
	if r, ok := tt.Find("分享"); !ok || r.W != 36 || r.H != 36 {
		t.Errorf("the share button is %v (found %v), want 36 × 36", r, ok)
	}
	n = 1200
	tt.Frame()
	if !tt.HasText(count(1200)) {
		t.Errorf("shared 1200 times, it shows %q", tt.Texts())
	}
}
