package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/netease"
)

// Save the hovered playlist row in both themes.
func TestRowActsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	save := func(name string, tt *ui.Tester) {
		for range 20 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		a.settings = defaultSettings()
		var tracks []netease.Track
		for i, name := range []string{"不得不爱", "烟花落", "懒羊羊当大厨", "SPRING BREAK IN MEXICO", "2 days into college", "かたわれ時"} {
			tracks = append(tracks, netease.Track{ID: int64(10 + i), Name: name, Artists: []netease.Artist{{Name: "歌手"}},
				Album: netease.Album{ID: int64(90 + i), Name: name}, Duration: 200000})
		}
		a.playlists[42] = &netease.Playlist{ID: 42, Name: "喜欢的音乐", Tracks: tracks}
		a.pl.Cue([]netease.Track{{ID: 9999, Name: "一张相片"}})
		tt := ui.NewTester(a.view, 1280, 820)
		tt.SetDark(dark)
		a.open(route{page: pagePlaylist, id: 42})
		save("rowacts-none-"+theme, tt)
		r, _ := tt.Find("烟花落")
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		save("rowacts-hover-"+theme, tt)
	}
}
