package app

import (
	"fmt"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 独立复核 R04：首屏第一首完整可见并能点中。不滚动，不隐藏播放栏。
func reviewFirstRow(t *testing.T, a *app, w, h int, zoom float32, name string) {
	t.Helper()
	tt := polishDesktopTester(a.view, w, h, true)
	settle(tt)
	polishDesktopSnapshot(t, tt, "review-"+name)
	if len(a.shownTracks) == 0 {
		t.Fatal("no songs listed")
	}
	first := a.shownTracks[0]
	bar := float32(h) - playerBarHeight*zoom
	r, ok := tt.Find(first.Name)
	if !ok || r.H < songRowH*zoom-0.5 || r.Y < 46*zoom-0.5 || r.Y+r.H > bar+0.5 {
		t.Errorf("first row %q found %t at %.0f-%.0f, room %.0f-%.0f", first.Name, ok, r.Y, r.Y+r.H, 46*zoom, bar)
		return
	}
	a.pl.Cue(auditTracks(40)[35:])
	tt.Frame()
	x, y := r.X+r.W*0.6, r.Y+r.H-4*zoom
	tt.Press(x, y)
	tt.Release(x, y)
	settle(tt)
	if got := a.pl.Current().LocalPath; got != first.LocalPath {
		t.Errorf("the click on %s played %s", first.LocalPath, got)
	}
}

func TestReviewABFirstRowEverySort(t *testing.T) {
	for _, zoom := range []int{100, 150, 200} {
		for sort, label := range plSorts {
			name := fmt.Sprintf("sort%d-%d", sort, zoom)
			t.Run(fmt.Sprintf("%s-%d", label, zoom), func(t *testing.T) {
				a := polishDesktopList(float64(zoom) / 100)
				a.plView.route = a.route
				a.plView.sort = sort
				reviewFirstRow(t, a, 880, 580, float32(zoom)/100, name)
				if a.plView.sort != sort {
					t.Fatal("the page reset the sort")
				}
			})
		}
	}
}

func TestReviewABFirstRowPagesAndSizes(t *testing.T) {
	skipSlowVisualInShort(t)
	pages := map[string]func(a *app){
		"playlist": func(a *app) {},
		"back":     func(a *app) { a.history = []route{{page: pageHome}} },
		"recent": func(a *app) {
			a.route = route{page: pageRecent}
			a.library.recent = model.Playlist{ID: recentCollection, Tracks: auditTracks(30)}
		},
		"liked": func(a *app) {
			a.route = route{page: pagePlaylist, id: likedCollection}
			a.library.likes = model.Playlist{ID: likedCollection, Tracks: auditTracks(30)}
		},
		"daily": func(a *app) { a.route = route{page: pageDaily}; a.lib.tracks = auditTracks(30) },
	}
	for _, name := range []string{"playlist", "back", "recent", "liked", "daily"} {
		for _, s := range [][3]int{{880, 580, 100}, {880, 580, 150}, {880, 580, 200}, {1000, 580, 200}, {1180, 580, 200}, {1180, 780, 200}, {1440, 900, 200}} {
			t.Run(fmt.Sprintf("%s-%dx%d-%d", name, s[0], s[1], s[2]), func(t *testing.T) {
				a := polishDesktopList(float64(s[2]) / 100)
				pages[name](a)
				reviewFirstRow(t, a, s[0], s[1], float32(s[2])/100, fmt.Sprintf("%s-%dx%d-%d", name, s[0], s[1], s[2]))
			})
		}
	}
}

// 高度一样不够、只是更宽的窗口。
func TestReviewABFirstRowWideAndLow(t *testing.T) {
	for _, page := range []string{"playlist", "local"} {
		for _, s := range [][3]int{{1300, 580, 200}, {1440, 580, 200}, {1920, 600, 200}, {1180, 580, 175}, {1300, 580, 150}} {
			t.Run(fmt.Sprintf("%s-%dx%d-%d", page, s[0], s[1], s[2]), func(t *testing.T) {
				a := polishDesktopList(float64(s[2]) / 100)
				if page == "local" {
					a.route = route{page: pageLocal}
					a.settings.LocalFolders = []string{"/m"}
					a.lib.tracks = auditTracks(30)
				}
				reviewFirstRow(t, a, s[0], s[1], float32(s[2])/100, fmt.Sprintf("low-%s-%dx%d-%d", page, s[0], s[1], s[2]))
			})
		}
	}
}
