package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/netease"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

func playerBarLayoutApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.dl.loaded = true
	a.route = route{page: pageRecent}
	song := netease.Track{ID: 7, Name: "Only Love", Artists: []netease.Artist{{Name: "Ben Howard"}},
		Album: netease.Album{PicURL: "bar-cover"}, Duration: 249000}
	a.pl.Cue([]netease.Track{song})
	a.pl.Seek(84 * time.Second)
	a.pl.SetLyrics(nil)
	a.art.add("bar-cover", &artwork{bmp: ui.NewBitmap(coverTestImage()), used: time.Now(), size: 1})
	return a
}

func playerBarTester(a *app, width int) *ui.Tester {
	tt := ui.NewTester(a.view, width, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(time.Second)
	tt.Frame()
	return tt
}

func barElement(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("%q has no usable bounds: %+v", name, r)
	}
	return r
}

// The old equal-sided layout squeezed song text to zero width. Covers,
// credits and controls now fit independently of sidebar size or long text.
func TestPlayerBarKeepsReadableCredits(t *testing.T) {
	for _, tc := range []struct {
		width, sidebar int
		zoom           float64
		plain          bool
	}{
		{880, 232, 1, false}, {1000, 232, 1, false}, {1180, 232, 1, false},
		{1440, 232, 1, false}, {880, 380, 1, false}, {1180, 380, 1, false},
		{1180, 232, 1.25, false}, {880, 232, 1, true},
	} {
		t.Run(fmt.Sprintf("%d-side%d-zoom%g-plain%v", tc.width, tc.sidebar, tc.zoom, tc.plain), func(t *testing.T) {
			a := playerBarLayoutApp()
			a.settings.SidebarWidth, a.settings.UIZoom = tc.sidebar, tc.zoom
			a.settings.LiquidGlass = !tc.plain
			// Use a title and credits that cannot fit without truncation.
			tr := *a.pl.Current()
			tr.Name = strings.Repeat("那些你很冒险的梦 ", 5)
			tr.Artists = []netease.Artist{{Name: strings.Repeat("林俊杰 JJ Lin ", 4)}}
			a.pl.Cue([]netease.Track{tr})
			tt := playerBarTester(a, tc.width)
			info := barElement(t, tt, "打开正在播放")
			cover := barElement(t, tt, "播放栏封面")
			title := barElement(t, tt, "播放栏歌名")
			artist := barElement(t, tt, "播放栏歌手")
			heart := barElement(t, tt, "喜欢")
			prev := barElement(t, tt, "上一首")
			play := barElement(t, tt, "播放/暂停")
			next := barElement(t, tt, "下一首")
			progress := barElement(t, tt, "播放进度")
			more := barElement(t, tt, "歌曲详情")
			z := float32(tc.zoom)
			if title.W < 96*z || artist.W < 96*z {
				t.Fatalf("credits squeezed: title=%+v artist=%+v", title, artist)
			}
			if title.X < cover.X+cover.W+10*z || title.X+title.W > info.X+info.W+0.5 ||
				artist.Y < title.Y+title.H || info.X+info.W > heart.X || heart.X+heart.W > prev.X || prev.X+prev.W > play.X || play.X+play.W > next.X ||
				next.X+next.W > more.X || more.X+more.W > float32(tc.width)-12*z || progress.W < 48*z {
				t.Fatalf("overlapping or clipped bar: info=%+v title=%+v heart=%+v prev=%+v play=%+v next=%+v progress=%+v more=%+v", info, title, heart, prev, play, next, progress, more)
			}
			// The credits remain a useful target, not just painted text.
			tt.ClickAt(title.X+title.W/2, title.Y+title.H/2)
			if !a.nowPlaying {
				t.Fatal("clicking the title did not open Now Playing")
			}
		})
	}
}

// Roomy, the controls sit in the middle of the bar; narrower, the progress
// is no shorter than in 1.3.1 (about 250 at 1180).
func TestPlayerBarCentered(t *testing.T) {
	for _, width := range []int{1180, 1440, 1680} {
		a := playerBarLayoutApp()
		tt := playerBarTester(a, width)
		play := barElement(t, tt, "播放/暂停")
		progress := barElement(t, tt, "播放进度")
		bar := a.barBox
		if d := play.X + play.W/2 - (bar.X + bar.W/2); width >= 1440 && (d > 4 || d < -4) {
			t.Fatalf("%d: play is %.1f off the bar's center (bar=%+v play=%+v)", width, d, bar, play)
		}
		if progress.W < 250 {
			t.Fatalf("%d: progress squeezed to %.0f", width, progress.W)
		}
	}
}

// The compact menu retains mode selection and playlist actions.
func TestPlayerBarCompactActions(t *testing.T) {
	a := playerBarLayoutApp()
	a.profile = &netease.Profile{UserID: 1}
	a.mine = []netease.Playlist{{ID: 42, Name: "收藏测试"}}
	tt := playerBarTester(a, 880)
	if err := tt.Click("歌曲详情"); err != nil {
		t.Fatal(err)
	}
	if err := chooseItem(tt, "播放模式", "单曲循环"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Mode() != player.ModeOne {
		t.Fatal("compact menu did not set playback mode")
	}
	// Let the menu's close guard expire on the test clock by reopening via
	// a context-independent frame, rather than relying on a wall-clock wait.
	a.menu.closedAt = time.Time{}
	if err := tt.Click("歌曲详情"); err != nil {
		t.Fatal(err)
	}
	// With 再听一遍 the menu is taller than the window has room for: it
	// scrolls to 添加到歌单, at its foot.
	tt.Frame()
	if r, ok := tt.Find("复制链接"); ok {
		tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 600)
		tt.Frame()
	}
	if err := chooseItem(tt, "添加到歌单", "新建歌单…"); err != nil {
		t.Fatal(err)
	}
	if !a.naming.open || a.naming.add == nil || a.naming.add.ID != 7 {
		t.Fatal("playlist action lost the current song")
	}
}

// With NM_FRAMES set, save the real wide and compact bars, including a
// both appearances, for checking spacing and truncation.
func TestPlayerBarResponsiveFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save bar previews")
	}
	for _, width := range []int{880, 1180} {
		for _, dark := range []bool{false, true} {
			a := playerBarLayoutApp()
			tt := playerBarTester(a, width)
			tt.SetDark(dark)
			tt.Frame()
			img := tt.Image()
			scale := float32(img.Bounds().Dx()) / float32(width)
			crop := img.SubImage(image.Rect(int(a.sideWidth(float32(width))*scale), int(670*scale), img.Bounds().Dx(), img.Bounds().Dy()))
			path := filepath.Join(dir, fmt.Sprintf("player-bar-%d-dark%v.png", width, dark))
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, crop)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// The queue belongs just after Add to Playlist
// and before Volume, even as the wide bar becomes compact.
func TestPlayerBarEvenSteps(t *testing.T) {
	for _, width := range []int{1180, 1440} {
		a := playerBarLayoutApp()
		tt := playerBarTester(a, width)
		add, queue, volume := barElement(t, tt, "添加到歌单"), barElement(t, tt, "播放列表"), barElement(t, tt, "音量")
		if gap := queue.X - (add.X + add.W); gap < 0 || gap > 5 || queue.X+queue.W > volume.X {
			t.Fatalf("%d: want add, queue, volume adjacent, got %+v %+v %+v", width, add, queue, volume)
		}
		for _, name := range []string{"桌面歌词", "歌词翻译", "添加到歌单", "播放列表", "音量", "歌曲详情"} {
			if r := barElement(t, tt, name); r.W < 33 {
				t.Fatalf("%d: %q still has its old size: %+v", width, name, r)
			}
		}
		for name, minW := range map[string]float32{a.pl.Mode().Name(): 28, "上一首": 33, "播放/暂停": 41, "下一首": 33} {
			if r := barElement(t, tt, name); r.W < minW {
				t.Fatalf("%d: %q still has its old size: %+v", width, name, r)
			}
		}
	}
	a := playerBarLayoutApp()
	tt := playerBarTester(a, 880)
	trans, queue, volume := barElement(t, tt, "歌词翻译"), barElement(t, tt, "播放列表"), barElement(t, tt, "音量")
	if queue.X < trans.X+trans.W || queue.X+queue.W > volume.X {
		t.Fatalf("compact queue is no longer with the tools: %+v %+v %+v", trans, queue, volume)
	}
}
