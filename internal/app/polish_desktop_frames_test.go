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

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
)

// Use a fixed palette in queue order. No asynchronous decoder is involved.
func polishDesktopCovers(a *app) {
	colors := []ui.Color{ui.RGB(90, 140, 220), ui.RGB(220, 120, 160), ui.RGB(120, 200, 170)}
	for i := range a.pl.Queue() {
		url := fmt.Sprintf("fixture-%d", i)
		a.pl.Queue()[i].Album.PicURL = url
		col := colors[i%len(colors)]
		art := &artwork{bmp: solidBitmap(col), tint: col}
		for _, size := range []int{96, 120, 240, 600} {
			key := coverfile.Sized(url, size)
			a.art.art[key], a.art.art[key+"#backdrop"] = art, art
		}
	}
}

func TestPolishDesktopFrames(t *testing.T) {
	dir := os.Getenv("CLOUDY_DESKTOP_FRAMES")
	if dir == "" {
		t.Skip("set CLOUDY_DESKTOP_FRAMES to export fixed desktop frames")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	save := func(tt *ui.Tester, name string, ms int) {
		t.Helper()
		tt.Advance(time.Duration(ms) * time.Millisecond)
		tt.Frame()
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
		t.Logf("%s %d", name, tt.Now().UnixMilli())
	}
	for _, size := range [][3]int{{880, 580, 100}, {880, 580, 150}, {880, 580, 200}, {1180, 780, 150}, {1180, 780, 200}, {1440, 900, 100}} {
		w, h, z := size[0], size[1], size[2]
		suffix := fmt.Sprintf("-%dx%d-%d", w, h, z)
		t.Run("list"+suffix, func(t *testing.T) {
			a := polishDesktopList(float64(z) / 100)
			a.library.lists[0].Name = strings.Repeat("测试歌单 · 轻音乐 ", 4)
			a.pl.Queue()[0].Name = strings.Repeat("很长的曲名 Cloudy ", 4)
			tt := polishDesktopTester(a.view, w, h, w == 880)
			save(tt, "list"+suffix, 500)
			a.startBatch(a.localPlaylist(42))
			settle(tt)
			save(tt, "batch"+suffix, 0)
			if z == 200 && w == 880 {
				a.cancelBatch()
				polishDesktopSubmenu(t, a, tt)
				save(tt, "menu"+suffix, 0)
				r := barElement(t, tt, "歌单 01")
				tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 2000)
				save(tt, "menu-end"+suffix, 500)
				tt.Key(0, ui.KeyEscape)
				settle(tt)
				a.openSettingsAt(settingsAppearance)
				save(tt, "settings"+suffix, 500)
			}
		})
	}
	for _, theme := range []string{"light", "dark"} {
		dark := theme == "dark"
		t.Run(theme, func(t *testing.T) {
			a := skeletonApp(func(a *app) { a.nowPlaying, a.npPane = true, paneStage })
			tt := polishDesktopTester(a.view, 1200, 800, dark)
			save(tt, "skeleton-"+theme, 450)
			a = polishDesktopList(2)
			a.settings.AccentCover = true
			a.more.queue.open = true
			tt = polishDesktopTester(a.view, 880, 580, dark)
			save(tt, "queue-cold-"+theme, 500)
			polishDesktopCovers(a)
			save(tt, "queue-warm-"+theme, 500)
			if _, ok := a.coverAccent(); !ok {
				t.Fatal("missing cached tint")
			}
		})
		t.Run("gallery-"+theme, func(t *testing.T) {
			old := burnAlways
			burnAlways = true
			defer func() { burnAlways = old }()
			tmp := t.TempDir()
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(tmp, "settings.json")
			a.motion = motionFull
			for i, name := range []string{"backdrops.jpg", "cover-colors.jpg", "settings.jpg", "backdrops.jpg"} {
				path := galleryFixture(t, tmp, fmt.Sprintf("%s-%d.jpg", pageImageName, i), i%3)
				a.settings.PageImages = append(a.settings.PageImages, pageImageItem{Path: path, Label: name})
			}
			items := a.settings.PageImages
			a.settings.PageImage, a.settings.PageImageLabel = items[1].Path, items[1].Label
			seedGalleryThumbs(t, a, items)
			a.pageGallery.open = true
			tt := polishDesktopTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.pageGalleryPane(c, ui.Rect{}) }, 760, 560, dark)
			settle(tt)
			confirmDelete(t, tt, items[1])
			save(tt, "leave-start-"+theme, 0)
			save(tt, "leave-mid-"+theme, 480)
			save(tt, "leave-end-"+theme, 1560)
			if len(a.pageImages()) != 3 {
				t.Fatal("expected deletion")
			}
			auditClick(t, tt, "撤销删除")
			save(tt, "undo-mid-"+theme, 200)
			save(tt, "undo-end-"+theme, 400)
			if len(a.pageImages()) != 4 || a.settings.PageImage != items[1].Path {
				t.Fatal("undo failed to restore chosen background")
			}
		})
	}
	t.Run("wall", func(t *testing.T) {
		a := polishDesktopList(1)
		a.settings.Motion = defaultSettings().Motion
		a.nowPlaying, a.npPane = true, paneWall
		tt := polishDesktopTester(a.view, 1180, 780, true)
		save(tt, "wall-empty", 1000)
		polishDesktopCovers(a)
		tt.Frame()
		save(tt, "wall-mid", 160)
		save(tt, "wall-warm", 340)
		a.pl.Hold(0)
		tt.Frame()
		auditClick(t, tt, "搜索队列")
		tt.Type("00003")
		save(tt, "wall-find", 500)
	})
	t.Run("lyrics", func(t *testing.T) {
		a := polishDesktopList(1.5)
		a.pl.SetLyrics([]lyrics.Line{{Text: strings.Repeat("合成歌词用于检查换行 ", 4), Translation: "Synthetic translation for layout"}, {At: time.Minute, Text: "第二行"}})
		a.nowPlaying, a.npPane = true, paneLyrics
		tt := polishDesktopTester(a.view, 880, 580, false)
		tt.Move(225, 225)
		save(tt, "lyrics-880-150", 500)
		tt.SetSize(1440, 900)
		save(tt, "lyrics-1440-150", 500)
		tt.SetSize(880, 580)
		a.settings.UIZoom = 2
		save(tt, "lyrics-880-200", 500)
		a.npPane = paneQueue
		save(tt, "queue-pane-880-200", 500)
	})
}
