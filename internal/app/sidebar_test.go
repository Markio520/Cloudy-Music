package app

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
	"testing"
)

// A sidebar choice opens the selected local list without mixing up the songs.
func TestLocalPlaylistSidebar(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.library.lists = []model.Playlist{{ID: 7, Name: "本地一", Tracks: []model.Track{{ID: 11, Name: "第一首"}}}, {ID: 8, Name: "本地二", Tracks: []model.Track{{ID: 12, Name: "第二首"}}}}
	tt := ui.NewTester(a.view, 1200, 900)
	settle(tt)
	for _, pl := range a.library.lists {
		if err := tt.Click(pl.Name); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if a.route != (route{page: pagePlaylist, id: pl.ID}) || !tt.HasText(pl.Tracks[0].Name) {
			t.Fatalf("playlist %d opened as %+v", pl.ID, a.route)
		}
	}
}
