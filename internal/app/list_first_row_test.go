package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 小窗口放大后，打开歌单不滚动就要完整看到并点中第一首；滚到底时最后一首
// 完整可见。初始位置由应用决定，测试不替它滚动。
func TestListFirstAndLastRowVisible(t *testing.T) {
	skipSlowVisualInShort(t)
	long := strings.Repeat("测试歌单 · 轻音乐 ", 4)
	for _, tc := range []struct {
		w, h, zoom int
		title      string
	}{
		{880, 580, 100, "通勤"}, {880, 580, 125, long}, {880, 580, 150, "通勤"}, {880, 580, 150, long},
		{880, 580, 160, long}, {880, 580, 175, long}, {880, 580, 190, long}, {880, 580, 200, "通勤"}, {880, 580, 200, long},
		{1180, 780, 150, long}, {1180, 780, 200, long}, {1440, 900, 100, long},
	} {
		t.Run(fmt.Sprintf("%dx%d-%d-%d", tc.w, tc.h, tc.zoom, len(tc.title)), func(t *testing.T) {
			z := float32(tc.zoom) / 100
			a := polishDesktopList(float64(z))
			a.library.lists[0].Name = tc.title
			a.library.lists[0].Tracks[0].Name = "首曲" + strings.Repeat(" 很长的曲名 Cloudy", 4)
			tt := polishDesktopTester(a.view, tc.w, tc.h, true)
			settle(tt)
			polishDesktopSnapshot(t, tt, fmt.Sprintf("rows-first-%dx%d-%d-%d", tc.w, tc.h, tc.zoom, len(tc.title)))
			bar := float32(tc.h) - playerBarHeight*z
			whole := func(i int) ui.Rect {
				t.Helper()
				r := barElement(t, tt, a.localPlaylist(42).Tracks[i].Name)
				if r.H != songRowH*z || r.Y < 46*z || r.Y+r.H > bar {
					t.Errorf("row %d is %.0f–%.0f, room %.0f–%.0f", i+1, r.Y, r.Y+r.H, 46*z, bar)
				}
				return r
			}
			// 点行的右下部，只露出上半行时点不中。
			click := func(r ui.Rect) string {
				a.pl.Cue(auditTracks(9)[5:])
				tt.Frame()
				x, y := r.X+r.W*0.6, r.Y+r.H-4*z
				tt.Press(x, y)
				tt.Release(x, y)
				settle(tt)
				return a.pl.Current().LocalPath
			}
			first := whole(0)
			for _, label := range []string{"随机播放", "添加歌曲", "管理歌单", "批量操作", "筛选当前列表", "排序"} {
				r := barElement(t, tt, label)
				if r.X < 0 || r.X+r.W > float32(tc.w) || r.Y+r.H > first.Y+0.5 || label != "筛选当前列表" && r.H < 32*z-0.5 {
					t.Errorf("%s out of reach: %+v", label, r)
				}
			}
			if !tt.HasText("30 首") && !strings.Contains(strings.Join(tt.Texts(), "|"), "共 30 首") {
				t.Errorf("no song count: %q", tt.Texts())
			}
			if got := click(first); got != "/m/00001.flac" {
				t.Errorf("the click on the first row opened %q", got)
			}
			tt.Scroll(float32(tc.w)*0.7, 100*z, 0, 9000)
			settle(tt)
			polishDesktopSnapshot(t, tt, fmt.Sprintf("rows-last-%dx%d-%d-%d", tc.w, tc.h, tc.zoom, len(tc.title)))
			if got := click(whole(29)); got != "/m/00030.flac" {
				t.Errorf("the click on the last row opened %q", got)
			}
		})
	}
}

// 收紧后的页头里，筛选、排序和批量仍然能用。
func TestShortHeadToolsWork(t *testing.T) {
	a := polishDesktopList(2)
	tt := polishDesktopTester(a.view, 880, 580, true)
	settle(tt)
	auditClick(t, tt, "筛选当前列表")
	tt.Type("00007")
	settle(tt)
	if !tt.HasText("1/30") {
		t.Errorf("no result count: %q", tt.Texts())
	}
	polishDesktopSnapshot(t, tt, "rows-filter-200")
	if r := barElement(t, tt, "歌曲 00007"); r.Y+r.H > 412 {
		t.Errorf("the song found is behind the player: %+v", r)
	}
	auditClick(t, tt, "清除列表筛选")
	settle(tt)
	auditClick(t, tt, "排序")
	settle(tt)
	auditClick(t, tt, plSorts[sortLength])
	settle(tt)
	if a.plView.sort != sortLength {
		t.Error("sort not chosen")
	}
	auditClick(t, tt, "批量操作")
	settle(tt)
	auditClick(t, tt, "歌曲 00001")
	if len(a.batch.selected) != 1 {
		t.Error("first row cannot be chosen")
	}
	polishDesktopSnapshot(t, tt, "rows-batch-200")
	a.cancelBatch()
	a.library.commands = make(chan libraryCommand, 1)
	a.startOrder(a.localPlaylist(42))
	for range 6 {
		settle(tt)
	}
	polishDesktopSnapshot(t, tt, "rows-order-200")
	done := barElement(t, tt, "完成")
	if r := barElement(t, tt, "歌曲 00001"); r.Y < 92 || r.Y+r.H > done.Y {
		t.Errorf("first row is not clear of the order bar: %+v, bar %+v", r, done)
	}
}

func TestShortHeadEmptyPlaylist(t *testing.T) {
	for _, zoom := range []float64{1, 1.5, 2} {
		a := polishDesktopList(zoom)
		a.library.lists[0].Tracks = []model.Track{}
		tt := polishDesktopTester(a.view, 880, 580, true)
		settle(tt)
		polishDesktopSnapshot(t, tt, fmt.Sprintf("rows-empty-%.0f", zoom*100))
		r := barElement(t, tt, "添加歌曲")
		if r.Y < 0 || r.Y+r.H > 580-playerBarHeight*float32(zoom) {
			t.Errorf("%.1f: 添加歌曲 behind the player: %+v", zoom, r)
		}
	}
}

// 其他歌曲列表页用同一套页头，也要露出完整的第一首。
func TestShortHeadOtherPages(t *testing.T) {
	for _, page := range []pageKind{pageHome, pageLocal, pageDownloads, pagePlaylist} {
		for _, zoom := range []float32{1.5, 2} {
			a := polishDesktopList(float64(zoom))
			a.settings.LocalFolders = []string{"/m"}
			a.lib.tracks = auditTracks(30)
			for _, tr := range auditTracks(30) {
				a.dl.items = append(a.dl.items, download.Item{Track: tr, Path: tr.LocalPath})
			}
			a.library.likes = model.Playlist{ID: likedCollection, Name: "我喜欢的音乐", Tracks: auditTracks(30)}
			a.route = route{page: page}
			if page == pagePlaylist {
				a.route.id = likedCollection
			}
			tt := polishDesktopTester(a.view, 880, 580, true)
			settle(tt)
			polishDesktopSnapshot(t, tt, fmt.Sprintf("rows-page%d-%.0f", page, zoom*100))
			r := barElement(t, tt, "歌曲 00001")
			if r.H != songRowH*zoom || r.Y+r.H > 580-playerBarHeight*zoom {
				t.Errorf("page %d at %.0f%%: first row %+v", page, zoom*100, r)
			}
			for _, label := range []string{"随机播放", "批量操作", "筛选当前列表", "排序"} {
				if b := barElement(t, tt, label); b.Y+b.H > r.Y || b.X+b.W > 880 {
					t.Errorf("page %d at %.0f%%: %s at %+v", page, zoom*100, label, b)
				}
			}
		}
	}
}

// 200% 下收成图标或收进“更多”的按钮：仍能点到，悬停有说明。
func TestShortHeadButtonsReachable(t *testing.T) {
	skipSlowVisualInShort(t)
	hover := func(tt *ui.Tester, label, says string) {
		t.Helper()
		r := barElement(t, tt, label)
		if r.X+r.W > 880 || r.Y+r.H > 412 {
			t.Errorf("%s at %+v", label, r)
		}
		count := func() (n int) {
			for _, s := range tt.Texts() {
				if s == says {
					n++
				}
			}
			return n
		}
		was := count()
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		settle(tt)
		settle(tt)
		if count() <= was {
			t.Errorf("no tooltip %q: %q", says, tt.Texts())
		}
		tt.Move(5, 575)
		settle(tt)
	}
	t.Run("recent", func(t *testing.T) {
		a := polishDesktopList(2)
		a.route = route{page: pageRecent}
		a.library.recent = model.Playlist{ID: recentCollection, Tracks: auditTracks(30)}
		tt := polishDesktopTester(a.view, 880, 580, true)
		settle(tt)
		hover(tt, "随机播放", "随机播放")
		hover(tt, "清空全部记录（30）", "清空全部记录（30）")
		auditClick(t, tt, "清空全部记录（30）")
		if len(a.library.edit.clearRecent) != 30 {
			t.Error("clearing was not asked for")
		}
	})
	t.Run("daily", func(t *testing.T) {
		a := polishDesktopList(2)
		a.route = route{page: pageDaily}
		a.lib.tracks = auditTracks(30)
		tt := polishDesktopTester(a.view, 880, 580, true)
		settle(tt)
		x := barElement(t, tt, "随机播放") // the sidebar has a 私人 FM too
		tt.Move(x.X+x.W+6*2+18*2, x.Y+x.H/2)
		settle(tt)
		tt.ClickAt(x.X+x.W+6*2+18*2, x.Y+x.H/2)
		settle(tt)
		if a.route.page != pageFM {
			t.Errorf("on page %v", a.route.page)
		}
	})
	for _, sort := range []int{sortArtist, sortAlbum} {
		t.Run(plSorts[sort], func(t *testing.T) {
			a := polishDesktopList(2)
			a.plView.route, a.plView.sort = a.route, sort
			tt := polishDesktopTester(a.view, 880, 580, true)
			settle(tt)
			hover(tt, "更多", "更多")
			hover(tt, "排序", "排序："+a.plView.sortLabel())
			auditClick(t, tt, "更多")
			settle(tt)
			polishDesktopSnapshot(t, tt, fmt.Sprintf("rows-fold%d-200", sort))
			for _, item := range []string{"随机播放", "添加歌曲", "重命名"} {
				if !tt.HasText(item) {
					t.Errorf("no %s in the menu: %q", item, tt.Texts())
				}
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			auditClick(t, tt, "筛选当前列表")
			tt.Type("00007")
			settle(tt)
			polishDesktopSnapshot(t, tt, fmt.Sprintf("rows-foldfilter%d-200", sort))
			if f := barElement(t, tt, "筛选当前列表"); f.W < 60 {
				t.Errorf("no room to type: %+v", f)
			}
			if r := barElement(t, tt, "歌曲 00007"); r.Y+r.H > 412 {
				t.Errorf("the song found is behind the player: %+v", r)
			}
			auditClick(t, tt, "清除列表筛选")
			settle(tt)
			auditClick(t, tt, "批量操作")
			settle(tt)
			auditClick(t, tt, a.shownTracks[0].Name)
			if len(a.batch.selected) != 1 {
				t.Error("first row cannot be chosen")
			}
		})
	}
}

// 矮而更宽的窗口按歌手、按专辑排序，首行同样完整。
func TestShortHeadWideSorted(t *testing.T) {
	for _, s := range [][3]int{{1180, 580, 175}, {1300, 580, 200}, {1440, 580, 200}, {1920, 600, 200}} {
		for _, sort := range []int{sortArtist, sortAlbum} {
			zoom := float32(s[2]) / 100
			a := polishDesktopList(float64(zoom))
			a.plView.route, a.plView.sort = a.route, sort
			tt := polishDesktopTester(a.view, s[0], s[1], true)
			settle(tt)
			// 歌单名在页头里仍要有地方，不能被按钮挤成省略号。
			play, batch := barElement(t, tt, a.listPlayLabel(a.shownTracks)), barElement(t, tt, "批量操作")
			if room := (play.X - batch.X) / zoom; room < 88+8+40 {
				t.Errorf("%v %s: %.0f left for the name and the count", s, plSorts[sort], room)
			}
			polishDesktopSnapshot(t, tt, fmt.Sprintf("rows-wide%d-%dx%d-%d", sort, s[0], s[1], s[2]))
			r := barElement(t, tt, a.shownTracks[0].Name)
			if r.H != songRowH*zoom || r.Y < 46*zoom || r.Y+r.H > float32(s[1])-playerBarHeight*zoom {
				t.Errorf("%v %s: first row %+v", s, plSorts[sort], r)
			}
		}
	}
}
