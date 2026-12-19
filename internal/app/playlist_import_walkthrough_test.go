package app

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// TestPlaylistImportWalkthrough 用真实按钮（ui.Tester 点击）走查：确认→自动
// 匹配、第 21 项、千首末项、重启后管理导入并补匹配、窄窗、深浅色、关闭玻璃
// 与导入歌单的播放页。NM_FRAMES 指向输出目录；结果写 walkthrough-record.txt。
func TestPlaylistImportWalkthrough(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := &strings.Builder{}
	note := func(format string, args ...any) {
		fmt.Fprintf(rec, format+"\n", args...)
	}
	shot := func(tt *ui.Tester, name string) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		note("shot %s", name)
	}
	newTester := func(a *app, w int, dark bool) *ui.Tester {
		a.settings = defaultSettings()
		a.restored = true
		tt := ui.NewTester(a.view, w, 800)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		return tt
	}

	path := filepath.Join(t.TempDir(), "library.sqlite")
	a, next := openTestLibrary(t, path)
	next()

	// --- 1. 输入 → 预览 → 确认导入（真实按钮） ---
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = true
	s.text = "歌名,歌手,专辑,时长\nMoon,Lee,Album,180000\nMoon,Lee,Album,180000\n"
	var hits int
	s.search = func(context.Context, string) ([]customsource.Track, error) {
		hits++
		return []customsource.Track{playlistImportTestHit("demo", "55", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	tt := newTester(a, 1180, false)
	shot(tt, "walkthrough-01-input-light-1180.png")
	importClick(t, tt, "预览")
	shot(tt, "walkthrough-02-preview-light-1180.png")
	importClick(t, tt, "确认导入 2 首")
	next()
	settle(tt)
	note("after confirm: step=%d rows=%d hits=%d matched=%d first=%q", s.step, len(s.rows), hits, s.rows[0].Status == playlistImportMatched, s.rows[0].ChosenSourceKey)
	if s.step != 2 || s.rows[0].Status != playlistImportMatched || s.rows[0].ChosenSourceKey != "55" {
		t.Fatalf("auto match after confirm: step=%d %+v", s.step, s.rows[0])
	}
	shot(tt, "walkthrough-03-status-after-confirm-light-1180.png")
	id := s.playlistID

	// 深色与窄窗。
	tt.SetDark(true)
	tt.Frame()
	shot(tt, "walkthrough-04-status-dark-1180.png")
	ttNarrow := ui.NewTester(a.view, 880, 800)
	ttNarrow.SetDark(false)
	ttNarrow.Frame()
	shot(ttNarrow, "walkthrough-05-status-light-880.png")

	// --- 2. 第 21 项：导入 25 首，翻页到第 2 页并点锁定 21 ---
	a2, next2 := openTestLibrary(t, filepath.Join(t.TempDir(), "library25.sqlite"))
	next2()
	a2.openPlaylistImport()
	s2 := &a2.playlistImport
	s2.auto = false
	var buf25 strings.Builder
	buf25.WriteString("title,artist,album,duration\n")
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&buf25, "song-%02d,artist,album,200000\n", i)
	}
	s2.text = buf25.String()
	tt2 := newTester(a2, 880, false)
	importClick(t, tt2, "预览")
	importClick(t, tt2, "确认导入 25 首")
	next2()
	settle(tt2)
	importClick(t, tt2, "下一页")
	note("page2 has 21: %v", tt2.HasText("21. "))
	if !tt2.HasText("21. ") {
		t.Fatal("page 2 does not show row 21")
	}
	shot(tt2, "walkthrough-06-status-page2-row21-880.png")
	importClick(t, tt2, "锁定 21")
	next2()
	settle(tt2)
	if !s2.rows[20].Locked {
		t.Fatal("row 21 not locked")
	}
	note("row21 locked=%v", s2.rows[20].Locked)

	// 深色第 2 页。
	tt2.SetDark(true)
	tt2.Frame()
	shot(tt2, "walkthrough-07-status-page2-dark-880.png")

	// --- 3. 千首末项：1000 首 → 末页 → 滚动 → 锁定 1000 ---
	a3, next3 := openTestLibrary(t, filepath.Join(t.TempDir(), "library1000.sqlite"))
	next3()
	a3.openPlaylistImport()
	s3 := &a3.playlistImport
	s3.auto = false
	var bigBuf strings.Builder
	bigBuf.WriteString("title,artist,album,duration\n")
	for i := 1; i <= 1000; i++ {
		fmt.Fprintf(&bigBuf, "big-%04d,artist,album,200000\n", i)
	}
	s3.text = bigBuf.String()
	tt3 := newTester(a3, 1180, false)
	importClick(t, tt3, "预览")
	importClick(t, tt3, "确认导入 1000 首")
	next3()
	settle(tt3)
	importClick(t, tt3, "末页")
	if !tt3.HasText("1000. ") {
		t.Fatal("last page doesn't show row 1000")
	}
	for _, tx := range tt3.Texts() {
		if strings.HasPrefix(tx, "981. ") {
			if r, ok := tt3.Find(tx); ok {
				tt3.Scroll(r.X+40, r.Y+r.H/2, 0, 2000)
				settle(tt3)
			}
			break
		}
	}
	shot(tt3, "walkthrough-08-status-last-page-1000-1180.png")
	importClick(t, tt3, "锁定 1000")
	next3()
	settle(tt3)
	if !s3.rows[999].Locked {
		t.Fatal("row 1000 not locked")
	}
	note("row1000 locked=%v", s3.rows[999].Locked)

	// --- 4. 重启后：从歌单菜单“管理导入…”进入 → 装源 → 重新匹配（真实按钮） ---
	a.flushLibrary()
	b, load := openTestLibrary(t, path)
	load()
	// 重启后先不做任何匹配：状态应是上一轮的已匹配。
	var manage func()
	for _, g := range b.listMenu(id) {
		for _, act := range g {
			if act.label == "管理导入…" {
				manage = act.do
			}
		}
	}
	if manage == nil {
		t.Fatal("playlist menu has no 管理导入… action")
	}
	manage()
	load()
	if b.playlistImport.step != 2 || len(b.playlistImport.rows) != 2 {
		t.Fatalf("manage dialog after restart: step=%d rows=%d", b.playlistImport.step, len(b.playlistImport.rows))
	}
	tt4 := newTester(b, 1180, false)
	shot(tt4, "walkthrough-09-restart-manage-1180.png")
	// 模拟“装了音源包”：给搜索注入命中，再点“重新匹配”。
	b.playlistImport.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("pack-x", "9", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	importClick(t, tt4, "重新匹配")
	load()
	settle(tt4)
	if b.playlistImport.rows[0].Status != playlistImportMatched || b.playlistImport.rows[0].ChosenSourceKey != "9" {
		t.Fatalf("rematch after restart: %+v", b.playlistImport.rows[0])
	}
	note("restart rematch: status=%s key=%s", b.playlistImport.rows[0].Status, b.playlistImport.rows[0].ChosenSourceKey)
	shot(tt4, "walkthrough-10-restart-rematch-1180.png")

	// --- 5. 关闭玻璃（界面玻璃关）与导入歌单的播放页 ---
	glassOff := defaultSettings()
	glassOff.GlobalGlass = false
	glassOff.LiquidGlass = false
	glassOff.SidebarGlass = false
	glassOff.MainGlass = false
	glassOff.GlassPanels = false
	b.settings = glassOff
	b.restored = true
	tt5 := ui.NewTester(b.view, 1180, 800)
	tt5.Frame()
	shot(tt5, "walkthrough-11-glass-off-1180.png")
	b.settings = defaultSettings()
	b.open(route{page: pagePlaylist, id: id})
	tt6 := ui.NewTester(b.view, 1180, 800)
	tt6.Frame()
	shot(tt6, "walkthrough-12-playlist-page-1180.png")
	note("playlist page: tracks=%d hasRow=%v", len(b.localPlaylist(id).Tracks), tt6.HasText("Moon"))

	if err := os.WriteFile(filepath.Join(dir, "walkthrough-record.txt"), []byte(rec.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log(rec.String())
}
