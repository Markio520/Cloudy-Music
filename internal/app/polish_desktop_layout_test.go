package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
)

// NewTester draws immediately. Keep the view empty until its clock is
// aligned, so neither timers nor animations can start at wall-clock time.
func polishDesktopTester(view func(*ui.Context), width, height int, dark bool) *ui.Tester {
	start := false
	tt := ui.NewTester(func(c *ui.Context) {
		if start {
			view(c)
		}
	}, width, height)
	tt.SetDark(dark)
	tt.Advance(time.Unix(4102448000, 0).Sub(tt.Now()))
	start = true
	tt.Frame()
	return tt
}

func polishDesktopList(zoom float64) *app {
	a := auditListApp(30, pagePlaylist)
	a.settings.Motion = "off"
	a.settings.UIZoom = zoom
	a.settings.SearchHistory = []string{"月光"}
	a.pl.Cue(auditTracks(7))
	a.pl.SetLyrics(nil)
	return a
}

func TestPolishDesktopBatchBounds(t *testing.T) {
	for _, size := range [][3]int{{880, 580, 200}, {880, 580, 150}, {1180, 780, 200}, {1440, 900, 100}} {
		w, h, z := size[0], size[1], size[2]
		t.Run(fmt.Sprintf("%dx%d-%d", w, h, z), func(t *testing.T) {
			a := polishDesktopList(float64(z) / 100)
			tt := polishDesktopTester(a.view, w, h, false)
			a.startBatch(a.localPlaylist(42))
			settle(tt)
			for _, all := range []bool{false, true} {
				if all {
					auditClick(t, tt, "全选")
				}
				for _, label := range []string{"下一首播放", "加入队列", "加入歌单", "移除", "取消"} {
					r := barElement(t, tt, label)
					if r.X < 0 || r.X+r.W > float32(w) || r.Y+r.H > float32(h) {
						t.Errorf("all=%t %s clipped: %+v", all, label, r)
					}
				}
			}
			auditClick(t, tt, "取消")
			if a.batch.on {
				t.Error("cancel left selection active")
			}
		})
	}
}

func polishDesktopSubmenu(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	var rows []menuAction
	for i := 1; i <= 17; i++ {
		rows = append(rows, menuAction{label: fmt.Sprintf("歌单 %02d", i), do: func() {}})
	}
	a.openMenu(405, 215, 215, false, [][]menuAction{{{label: "选择目标歌单", sub: [][]menuAction{rows}}}}, nil)
	settle(tt)
	auditClick(t, tt, "选择目标歌单")
	settle(tt)
	if a.menu.sub == nil {
		t.Fatal("submenu did not open")
	}
}

func TestPolishDesktopSubmenuBounds(t *testing.T) {
	a := polishDesktopList(2)
	tt := polishDesktopTester(a.view, 880, 580, true)
	polishDesktopSubmenu(t, a, tt)
	if b := a.menu.at; b.Y < 0 || b.Y+b.H > 290 {
		t.Errorf("submenu extends past 290 DIP: %+v", b)
	}
	r := barElement(t, tt, "歌单 01")
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 2000)
	settle(tt)
	last := barElement(t, tt, "歌单 17")
	if last.Y < 0 || last.Y+last.H > 580 {
		t.Errorf("last item outside viewport: %+v", last)
	}
	auditClick(t, tt, "歌单 17")
	if a.menu.open {
		t.Error("last item not actionable")
	}
}

func TestPolishDesktopDropCommand(t *testing.T) {
	a := orderTestApp(t)
	pl := a.localPlaylist(10)
	a.songDrag = songDrag{on: true, pid: pl.ID, id: 1, ids: []int64{1}, from: 0, slot: 1}
	a.dropSongs(pl)
	select {
	case c := <-a.library.commands:
		if c.kind != "reorder" || c.id != pl.ID || len(c.original) != 5 || len(c.tracks) != 5 || c.original[0].ID != 1 || c.tracks[0].ID != 2 || pl.Tracks[0].ID != 2 {
			t.Fatalf("wrong before/after snapshots: %+v", c)
		}
		pl.Tracks[0].ID = 99
		if c.tracks[0].ID != 2 {
			t.Fatal("queued order shares the displayed slice")
		}
	default:
		t.Fatal("no reorder command")
	}
}

func TestPolishDesktopPaneBounds(t *testing.T) {
	for _, z := range []float64{1.5, 2} {
		t.Run(fmt.Sprint(z), func(t *testing.T) {
			a := polishDesktopList(z)
			a.nowPlaying, a.npPane = true, paneLyrics
			a.pl.SetLyrics([]lyrics.Line{{Text: "测试第一行", Translation: "Line one"}, {At: time.Minute, Text: "测试第二行"}})
			tt := polishDesktopTester(a.view, 880, 580, false)
			// Keep the pointer on the empty title strip. A hovered artist's
			// tooltip owns Escape while visible.
			tt.Move(26, 26)
			settle(tt)
			check := func(name string) {
				r, ok := tt.Find(name)
				if !ok || r.W < 10 || r.H < 10 || r.X < 0 || r.Y < 0 || r.X+r.W > 880 || r.Y+r.H > 580 {
					t.Errorf("%s unavailable: %+v", name, r)
				}
			}
			for _, label := range []string{"测试第一行", "歌词字号减小", "原文下方显示音译", "播放/暂停", "下一首"} {
				check(label)
			}
			a.npPane = paneQueue
			settle(tt)
			for _, label := range []string{"添加歌单到播放队列", "停止并清空队列", "歌曲 00001"} {
				check(label)
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if a.nowPlaying {
				t.Error("Escape did not leave playback")
			}
		})
	}
}

func TestPolishDesktopRejectedRemoval(t *testing.T) {
	a := polishDesktopList(2)
	tt := polishDesktopTester(a.view, 880, 580, false)
	a.startBatch(a.localPlaylist(42))
	settle(tt)
	auditClick(t, tt, "全选")
	auditClick(t, tt, "移除")
	settle(tt)
	auditClick(t, tt, "确认移除")
	settle(tt)
	if !a.batch.on || a.batch.confirmRemove || len(a.batch.selected) != 30 || !tt.HasText("本地音乐库不可用") || len(a.localPlaylist(42).Tracks) != 30 {
		t.Fatalf("rejected removal lost selection: selected=%d messages=%q", len(a.batch.selected), tt.Texts())
	}
}

func TestPolishDesktopEscapeWithTooltip(t *testing.T) {
	a := polishDesktopList(2)
	a.nowPlaying, a.npPane = true, paneLyrics
	a.pl.SetLyrics([]lyrics.Line{{Text: "测试第一行", Translation: "Line one"}, {At: time.Minute, Text: "测试第二行"}})
	tt := polishDesktopTester(a.view, 880, 580, false)
	tt.Move(225, 225)
	settle(tt)
	a.npPane = paneQueue
	settle(tt)
	tooltip := func() int {
		n := 0
		for _, s := range tt.Texts() {
			if s == "歌手 00 — 专辑 000" {
				n++
			}
		}
		return n
	}
	if n := tooltip(); n != 2 {
		t.Fatalf("artist and its tooltip not both visible: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !a.nowPlaying || tooltip() != 1 {
		t.Fatal("first Escape should only dismiss the active tooltip")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.nowPlaying {
		t.Error("second Escape did not leave playback")
	}
}

func TestPolishDesktopLastRowAndResize(t *testing.T) {
	a := polishDesktopList(2)
	tt := polishDesktopTester(a.view, 880, 580, true)
	a.startBatch(a.localPlaylist(42))
	settle(tt)
	a.trackList.ScrollTo(30, ui.End)
	settle(tt)
	tt.Scroll(630, 202, 0, 4000)
	settle(tt)
	last := barElement(t, tt, "歌曲 00030")
	barTop := float32(580 - 2*(playerBarHeight+10+52))
	if last.Y+last.H > barTop {
		t.Fatalf("last row behind batch strip: %+v bar top %.0f", last, barTop)
	}
	auditClick(t, tt, "歌曲 00030")
	if len(a.batch.selected) != 1 {
		t.Fatal("cannot select last song")
	}
	auditClick(t, tt, "取消")
	if a.batch.on {
		t.Fatal("cannot cancel")
	}
	tt.SetSize(1440, 900)
	settle(tt)
	tt.SetSize(880, 580)
	settle(tt)
	if tt.FramePending() {
		t.Error("stationary paused list requests another frame after resizing")
	}
	if a.route.id != 42 || len(a.pl.Queue()) != 7 || a.pl.Current().ID != 1 {
		t.Error("window resize lost page or queue")
	}
}

func TestPolishDesktopLongLyric(t *testing.T) {
	// When the midpoint is below the viewport the beginning must still show.
	if e := lineEdge(ui.Rect{Y: 160, H: 240}, ui.Rect{Y: 160, H: 84}, 0, 0); e != 1 {
		t.Errorf("wrapped lyric faded while filling the pane: %g", e)
	}
	a := polishDesktopList(2)
	a.nowPlaying, a.npPane = true, paneLyrics
	const text = "合成歌词用于检查换行 合成歌词用于检查换行 合成歌词用于检查换行 合成歌词用于检查换行 "
	a.pl.SetLyrics([]lyrics.Line{{Text: text, Translation: "Line one"}, {At: time.Minute, Text: "测试第二行"}})
	tt := polishDesktopTester(a.view, 880, 580, false)
	tt.Move(26, 26)
	settle(tt)
	line := barElement(t, tt, text)
	tools := barElement(t, tt, "歌词字号减小")
	if line.Y+line.H > tools.Y {
		t.Errorf("lyric overlaps tools: line=%v tools=%v", line, tools)
	}
	tt.Scroll(440, 400, 0, 180)
	settle(tt)
	if a.lyricScroll.Y <= 0 {
		t.Error("long lyric cannot be scrolled")
	}
}

func TestPolishDesktopSettingsLastCategory(t *testing.T) {
	a := polishDesktopList(2)
	a.openSettingsAt(settingsAppearance)
	tt := polishDesktopTester(a.view, 880, 580, true)
	settle(tt)
	polishDesktopSnapshot(t, tt, "settings-rest")
	nav := barElement(t, tt, "设置分类")
	active, _ := tt.Find("设置分类：外观")
	rose, _ := tt.Find("主题色：" + accentColors[len(accentColors)-1].label)
	if active.H < 71 || rose.H < 59 {
		t.Errorf("selected category or swatch clipped: active=%v swatch=%v", active, rose)
	}
	tt.Scroll(nav.X+nav.W/2, nav.Y+nav.H/2, 0, 2000)
	settle(tt)
	polishDesktopSnapshot(t, tt, "settings-last")
	r := barElement(t, tt, "设置分类：我的账号")
	if nav.Y+nav.H > 580 || r.Y+r.H > 580 || r.H < 71 {
		t.Fatalf("last category is clipped: sidebar=%v last=%v", nav, r)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !tt.Focused("搜索设置") {
		t.Error("settings search not focused")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.settingsView.open || a.route.id != 42 {
		t.Error("Escape did not return to the playlist")
	}
}

func polishDesktopSnapshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("CLOUDY_DESKTOP_FRAMES")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, tt.Image())
	if closeErr := f.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestPolishDesktopNarrowPlaylist(t *testing.T) {
	a := polishDesktopList(2)
	a.library.lists[0].Name = strings.Repeat("测试歌单 · 轻音乐 ", 4)
	a.history = []route{{page: pageHome}}
	tt := polishDesktopTester(a.view, 880, 580, true)
	settle(tt)
	save := func(name string) { polishDesktopSnapshot(t, tt, name) }
	save("playlist-head")
	for _, label := range []string{"随机播放", "添加歌曲", "管理歌单", "批量操作", "筛选当前列表", "排序"} {
		r, ok := tt.Find(label)
		if !ok || r.W <= 0 || r.H <= 0 || r.Y+r.H > 412 {
			t.Errorf("header action %q behind player: %v", label, r)
		}
	}
	auditClick(t, tt, "批量操作")
	settle(tt)
	save("playlist-first-batch")
	first := barElement(t, tt, "歌曲 00001")
	if first.Y < 92 || first.Y+first.H > 288 {
		t.Errorf("first row behind controls on entry: %v", first)
	}
	auditClick(t, tt, "歌曲 00001")
	if len(a.batch.selected) != 1 {
		t.Error("cannot select first row after entering batch mode")
	}
	auditClick(t, tt, "取消")
	settle(tt)
	scrollEnd := func() { tt.Scroll(550, 200, 0, 6000); settle(tt) }
	scrollEnd()
	save("playlist-last")
	last := barElement(t, tt, "歌曲 00030")
	if last.Y < 92 || last.Y+last.H > 412 {
		t.Errorf("last song not above player: %v", last)
	}
	gear := barElement(t, tt, "迷你窗口")
	if up, ok := tt.Find("回到歌单开头"); ok && up.X+up.W > gear.X {
		t.Errorf("playlist link overlaps mini window: %v %v", up, gear)
	}
	a.startBatch(a.localPlaylist(42))
	settle(tt)
	scrollEnd()
	save("playlist-last-batch")
	auditClick(t, tt, "歌曲 00030")
	if len(a.batch.selected) != 1 {
		t.Fatal("last track cannot be selected after scrolling")
	}
	a.cancelBatch()
	a.library.commands = make(chan libraryCommand, 1)
	a.startOrder(a.localPlaylist(42))
	settle(tt)
	scrollEnd()
	last = barElement(t, tt, "歌曲 00030")
	x, y := last.X+25, last.Y+last.H/2
	tt.Press(x, y)
	for step := 1; step <= 4; step++ {
		tt.Move(x, y-float32(step*18))
		tt.Frame()
	}
	if !a.songDrag.moving() {
		t.Fatal("last row did not lift")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Release(x, y-72)
	settle(tt)
	if len(a.library.commands) != 0 || a.localPlaylist(42).Tracks[29].ID != 30 {
		t.Fatal("cancelled drag changed order")
	}
}

func TestPolishDesktopSidebarPreference(t *testing.T) {
	a := polishDesktopList(2)
	a.settings.SidebarWidth = 310
	if a.sideWidth(440) != 176 || a.sideWidth(1180) != 310 || a.settings.SidebarWidth != 310 {
		t.Error("temporary clamp changed the saved sidebar width")
	}
}

func TestPolishDesktopBatchLikeRetry(t *testing.T) {
	a := polishDesktopList(2)
	a.library.commands = make(chan libraryCommand, 1)
	a.library.commands <- libraryCommand{kind: "load"}
	a.startBatch(a.localPlaylist(42))
	tt := polishDesktopTester(a.view, 880, 580, false)
	settle(tt)
	auditClick(t, tt, "全选")
	auditClick(t, tt, "喜欢")
	settle(tt)
	if !a.batch.on || len(a.batch.selected) != 30 || !tt.HasText("音乐库正忙，请稍后重试") {
		t.Fatalf("busy library lost selection: %+v", len(a.batch.selected))
	}
	<-a.library.commands
	auditClick(t, tt, "喜欢")
	if a.batch.on || len(a.library.commands) != 1 {
		t.Fatal("retry did not submit exactly once")
	}
	if c := <-a.library.commands; c.kind != "add" || c.id != likedCollection || len(c.tracks) != 30 {
		t.Fatalf("wrong retry: %s id=%d n=%d", c.kind, c.id, len(c.tracks))
	}
}

func TestPolishDesktopSelectionBars(t *testing.T) {
	for _, mode := range []string{"order", "downloads"} {
		t.Run(mode, func(t *testing.T) {
			a := polishDesktopList(2)
			done := "完成"
			if mode == "order" {
				pl := a.localPlaylist(42)
				a.startOrder(pl)
				a.chooseAll(pl.Tracks, true)
			} else {
				a.route = route{page: pageDownloads}
				for _, tr := range auditTracks(30) {
					a.dl.items = append(a.dl.items, download.Item{Track: tr, Path: tr.LocalPath})
				}
				a.startDownloadBatch()
				done = "取消"
			}
			tt := polishDesktopTester(a.view, 880, 580, true)
			settle(tt)
			if mode == "downloads" {
				auditClick(t, tt, "全选")
				barElement(t, tt, "删除选中")
			}
			if len(a.batch.selected) != 30 {
				t.Fatal("not all selected")
			}
			if !tt.HasText("已选 30 首") {
				t.Errorf("missing count %v", tt.Texts())
			}
			barElement(t, tt, done)
			auditClick(t, tt, done)
			if a.batch.on {
				t.Error("cannot close selection")
			}
		})
	}
}

func TestPolishDesktopHoverRegion(t *testing.T) {
	a := polishDesktopList(2)
	a.startBatch(a.localPlaylist(42))
	tt := polishDesktopTester(a.view, 880, 580, true)
	settle(tt)
	auditClick(t, tt, "全选")
	tt.Move(0, 0)
	settle(tt)
	b := barElement(t, tt, "加入队列")
	before := append([]byte(nil), tt.Image().Pix...)
	tt.Move(b.X+b.W/2, b.Y+b.H/2)
	tt.Advance(230 * time.Millisecond)
	tt.Frame()
	after := tt.Image()
	changed, outside := 0, 0
	for y := 0; y < 580; y++ {
		for x := 0; x < 880; x++ {
			i := after.PixOffset(x, y)
			if before[i] == after.Pix[i] && before[i+1] == after.Pix[i+1] && before[i+2] == after.Pix[i+2] && before[i+3] == after.Pix[i+3] {
				continue
			}
			changed++
			if y < 288 || y >= 392 {
				outside++
			}
		}
	}
	t.Logf("hover pixel changes=%d outside batch strip=%d", changed, outside)
	if changed == 0 || outside != 0 || tt.FramePending() {
		t.Error("hover should settle and affect only the action strip")
	}
}
