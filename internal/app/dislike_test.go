package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// By the heart in Now Playing, 添加到歌单 stands where 不感兴趣 did (#403),
// for a day's song as for any other, and opens the listener's playlists.
func TestNowPlayingAddToPlaylist(t *testing.T) {
	a := editTestApp()
	daily := []model.Track{{ID: 1, Name: "一张相片", Duration: 200000}}
	a.pl.Cue(daily)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("不感兴趣"); ok {
		t.Fatal("不感兴趣 still stands by the heart")
	}
	if err := tt.Click("添加到歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.menu.open || !tt.HasText("通勤") {
		t.Fatal("添加到歌单 opened no playlists")
	}
}
