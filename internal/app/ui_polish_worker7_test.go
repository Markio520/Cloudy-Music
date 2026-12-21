package app

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestPaletteHierarchyStrictOrder(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		if !(p.text.A >= p.muted.A && p.muted.A > p.faint.A) {
			t.Fatalf("dark=%v: broken hierarchy text.A=%d muted.A=%d faint.A=%d", dark, p.text.A, p.muted.A, p.faint.A)
		}
		if int(p.muted.A)-int(p.faint.A) < 40 {
			t.Fatalf("dark=%v: muted (%d) and faint (%d) too close", dark, p.muted.A, p.faint.A)
		}
	}
}

func TestTrackRowHoverDoesNotShiftColumns(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := []model.Track{
		{ID: 1, Name: "第一首非常长的歌名测试", Artists: []model.Artist{{Name: "歌手甲"}}, Album: model.Album{ID: 10, Name: "专辑名称甲"}, Duration: 210000, LocalPath: "a.flac"},
		{ID: 2, Name: "第二首非常长的歌名测试", Artists: []model.Artist{{Name: "歌手乙"}}, Album: model.Album{ID: 20, Name: "专辑名称乙"}, Duration: 220000, LocalPath: "b.flac"},
	}
	a.library.lists = []model.Playlist{{ID: 55, Name: "对齐测试", Tracks: tracks}}
	a.route = route{page: pagePlaylist, id: 55}

	tt := ui.NewTester(a.view, 1280, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()

	rowRest, ok := tt.Find("第二首非常长的歌名测试")
	if !ok {
		t.Fatalf("missing track row: %v", tt.Texts())
	}
	albRest, ok := tt.Find("专辑名称乙")
	if !ok {
		t.Fatalf("missing album column: %v", tt.Texts())
	}

	// Hover the second row and verify column X and width do not shift at all.
	tt.Move(rowRest.X+40, rowRest.Y+rowRest.H/2)
	tt.Frame()
	tt.Frame()

	albHover, ok := tt.Find("专辑名称乙")
	if !ok {
		t.Fatal("album column disappeared on hover")
	}
	if abs(albHover.X-albRest.X) > 0.5 || abs(albHover.W-albRest.W) > 0.5 {
		t.Fatalf("album column jumped on hover: rest=%+v hover=%+v", albRest, albHover)
	}
	if _, ok := tt.Find("添加到歌单"); !ok {
		t.Fatalf("expected hover row actions to appear; texts=%v", tt.Texts())
	}
}

func TestPlaylistTopMountsWithoutHistory(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	var tracks []model.Track
	for i := range 40 {
		tracks = append(tracks, model.Track{ID: int64(i + 1), Name: "歌曲", Duration: 180000, LocalPath: "x.flac"})
	}
	a.library.lists = []model.Playlist{{ID: 77, Name: "直进测试歌单", Tracks: tracks}}
	a.route = route{page: pagePlaylist, id: 77}
	a.history, a.forward = nil, nil

	tt := ui.NewTester(a.view, 1180, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Scroll(800, 400, 0, 1200)
	tt.Frame()
	tt.Frame()

	if _, ok := tt.Find("回到歌单开头"); !ok {
		t.Fatalf("playlistTop did not appear without navigation history (headGone=%v)", a.headGone)
	}
}

func TestAccountFormPreservesModeAndUserOnTabSwitch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open = false
	a.privateCloud.account = accountForm{
		mode:       accountLogin,
		user:       "alice",
		password:   "supersecret",
		repeat:     "supersecret",
		invitation: "https://example.invalid/inv",
	}
	a.privateCloud.pairCode = "654321"

	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()

	if a.privateCloud.account.mode != accountLogin || a.privateCloud.account.user != "alice" {
		t.Fatalf("mode/user wiped: %+v", a.privateCloud.account)
	}
	if a.privateCloud.account.password != "" || a.privateCloud.account.repeat != "" ||
		a.privateCloud.account.invitation != "" || a.privateCloud.pairCode != "" {
		t.Fatalf("sensitive fields not cleared: account=%+v pairCode=%q", a.privateCloud.account, a.privateCloud.pairCode)
	}
}

func TestVolumeButtonOnDarkAndWindowClamp(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.volume = 0.5
	a.volumeOpen = true

	// Place button near the top-right edge so naive placement would overflow.
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		setMotionContext(c, motionOff)
		ui.Box(c).Fill().Children(func() {
			ui.Box(c).Absolute().Top(12).Right(4).Children(func() {
				a.volumeButtonOn(c, white, 16, true)
			})
		})
	}, 320, 320)
	tt.Frame()
	tt.Frame()

	r, ok := tt.Find("50%")
	if !ok {
		t.Fatalf("volume popover not rendered: %v", tt.Texts())
	}
	if r.X < 8 || r.X+r.W > 312 || r.Y < 8 || r.Y+r.H > 312 {
		t.Fatalf("volume popover overflowed window bounds: %+v", r)
	}
}

func TestMiniWindowLocalTrackHeartAccentAndShortcuts(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Accent = "#4E9E60"
	tr := model.Track{ID: 99, Name: "本地无损", LocalPath: "local.flac", Duration: 180000}
	a.pl.Cue([]model.Track{tr})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	// Simulate an open dialog in the main window: mini window arrows & Space must still work!
	a.dialogsUp = 1
	tt := ui.NewTester(a.miniView, miniW, miniH)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()

	if _, ok := tt.Find("喜欢"); !ok {
		t.Fatalf("local track missing heart button in mini window")
	}

	// Space toggles playback in mini window independently.
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.pl.Playing() {
		t.Fatal("mini window Space did not pause playback")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("mini window Space did not resume playback")
	}

	// Right arrow seeks independently even when main window has a.dialogsUp > 0.
	start := a.pl.Position()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.pl.Position() <= start {
		t.Fatalf("mini window Right arrow did not seek: start=%v now=%v", start, a.pl.Position())
	}

	// Strip scrubber stays strictly above the 6px bottom resize grip.
	ttStrip := ui.NewTester(a.miniView, 420, 76)
	ttStrip.SetPreferences(ui.Preferences{ReduceMotion: true})
	ttStrip.Frame()
	scrub, ok := ttStrip.Find("播放进度")
	if !ok {
		t.Fatal("missing strip scrubber")
	}
	if scrub.Y+scrub.H > 76-miniGrip+0.5 {
		t.Fatalf("strip scrubber overlaps bottom 6px resize grip: scrub=%+v", scrub)
	}
}

func TestFilterBoxEscapeClearsThenBlurs(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := []model.Track{
		{ID: 1, Name: "晴天", Duration: 200000, LocalPath: "a.flac"},
		{ID: 2, Name: "稻香", Duration: 200000, LocalPath: "b.flac"},
	}
	a.library.lists = []model.Playlist{{ID: 88, Name: "筛选测试", Tracks: tracks}}
	a.route = route{page: pagePlaylist, id: 88}

	tt := ui.NewTester(a.view, 1180, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if err := tt.Click("筛选当前列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.plView.query = "晴天"
	tt.Frame()
	if !tt.Focused("筛选当前列表") {
		t.Fatal("filterBox not focused")
	}
	// First Esc clears query.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.plView.query != "" {
		t.Fatalf("first Esc did not clear query: %q", a.plView.query)
	}
	// Second Esc blurs filterBox.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.Focused("筛选当前列表") {
		t.Fatal("second Esc did not blur filterBox")
	}
}

func TestSpaceBlockedWhenOverlayOpen(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := model.Track{ID: 7, Name: "测试曲", Duration: 200000}
	a.pl.Cue([]model.Track{tr})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	tt := ui.NewTester(a.view, 1180, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	for _, tc := range []struct {
		name  string
		setup func()
		reset func()
	}{
		{"menu", func() { a.openMenu(100, 100, 100, false, [][]menuAction{{{label: "项"}}}, nil) }, func() { a.menu.open = false }},
		{"volume", func() { a.volumeOpen = true }, func() { a.volumeOpen = false }},
		{"gallery", func() { a.pageGallery.open = true }, func() { a.pageGallery.open = false }},
		{"settings", func() { a.settingsView.open = true }, func() { a.settingsView.open = false }},
	} {
		tc.setup()
		tt.Frame()
		tt.Key(0, ui.KeySpace)
		tt.Frame()
		if !a.pl.Playing() {
			t.Fatalf("Space paused playback while %s was open", tc.name)
		}
		tc.reset()
		tt.Frame()
	}

	// Once all overlays are closed, Space toggles playback normally.
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.pl.Playing() {
		t.Fatal("Space did not pause when overlays were closed")
	}
}

func TestMenuBelowDoesNotSwallowAdjacentButton(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	var opened string
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		setMotionContext(c, motionOff)
		ui.Row(c).Gap(20).Padding(20).Children(func() {
			b1 := actionBase(c.Key("btn-a")).Size(80, 32).Label("按钮A")
			if b1.Clicked() {
				a.menuBelow(b1, false, [][]menuAction{{{label: "菜单A"}}}, nil)
				opened = "A"
			}
			b2 := actionBase(c.Key("btn-b")).Size(80, 32).Label("按钮B")
			if b2.Clicked() {
				a.menuBelow(b2, false, [][]menuAction{{{label: "菜单B"}}}, nil)
				opened = "B"
			}
		})
		a.menuOverlay(c)
	}, 400, 300)
	tt.Frame()

	if err := tt.Click("按钮A"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.menu.open || opened != "A" {
		t.Fatalf("menu A did not open: open=%v opened=%q", a.menu.open, opened)
	}

	// Clicking adjacent button B immediately closes A and opens B on the same click.
	if err := tt.Click("按钮B"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.menu.open || !tt.HasText("菜单B") {
		t.Fatalf("adjacent button B click was swallowed: open=%v texts=%v", a.menu.open, tt.Texts())
	}
}

func TestScrubPosAndWavePathCache(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]model.Track{{ID: 1, Name: "歌", Duration: 200000}})
	a.npScrub.active = true
	a.npScrub.v = 95
	if got := a.scrubPos(&a.npScrub); got != 95*time.Second {
		t.Fatalf("scrubPos=%v want 95s", got)
	}
	a.npScrub.active = false
	if got := a.scrubPos(&a.npScrub); got != 0 {
		t.Fatalf("at rest scrubPos=%v want 0", got)
	}

	var vals [player.WaveBuckets]float32
	for i := range vals {
		vals[i] = float32(math.Sin(float64(i)*0.1)*0.5 + 0.5)
	}
	r := ui.Rect{X: 0, Y: 0, W: 300, H: 16}
	p1 := buildWavePath(r, 8, 16, &vals, player.WaveBuckets)
	if p1 == nil {
		t.Fatal("buildWavePath returned nil for non-zero waveform")
	}
}

func TestMotionOffAndLiteHonoredByDrawerAndLyricGlide(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "off"
	var glide lyricGlide
	var scroll ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		a.motion = a.motionLevel(c)
		setMotionContext(c, a.motion)
		if glide.start.IsZero() {
			glide.to(c, &scroll, 120, 1)
		}
		drawer(c, "d", true, func() {
			ui.Text(c, "抽屉内容")
		})
	}, 200, 200)
	tt.Frame()
	if glide.on {
		t.Fatal("lyricGlide animated despite settings.Motion == off")
	}
	if !tt.HasText("抽屉内容") {
		t.Fatal("drawer did not open immediately with settings.Motion == off")
	}

	// Lite motion eliminates spring overshoot.
	a.settings.Motion = "lite"
	var glideLite lyricGlide
	var scrollLite ui.ScrollState
	ttLite := ui.NewTester(func(c *ui.Context) {
		a.motion = a.motionLevel(c)
		setMotionContext(c, a.motion)
		if glideLite.start.IsZero() {
			glideLite.to(c, &scrollLite, 120, 1)
		}
	}, 200, 200)
	ttLite.Frame()
	for i := 0; i <= 100; i++ {
		if lag, _ := glideLite.at(glideLite.start.Add(time.Duration(i) * 10 * time.Millisecond)); lag > 0.01 {
			t.Fatalf("motionLite lyricGlide overshot by %v DIPs", lag)
		}
	}
}

func TestStartOrderSaysWhenClearingFilterAndAboutDynamicVersions(t *testing.T) {
	a := newTestApp()
	pl := model.Playlist{ID: 10, Name: "测试", Tracks: []model.Track{{ID: 1, Name: "一"}}}
	a.library.lists = []model.Playlist{pl}
	a.plView = plView{route: route{page: pagePlaylist, id: 10}, query: "一", sort: 1}
	a.startOrder(&a.library.lists[0])
	if a.toast == "" || a.toastAs != "state:order" {
		t.Fatalf("expected order toast when clearing filter/sort, got toast=%q as=%q", a.toast, a.toastAs)
	}

	oldVer := mygo.App.Version()
	defer mygo.App.SetVersion(oldVer)
	mygo.App.SetVersion("2.3.4")
	txt := a.aboutCopyText(appBuildMeta())
	for _, want := range []string{"2.3.4", privatecloud.ServerVersion, sourcepack.ClientVersion} {
		if !strings.Contains(txt, want) {
			t.Fatalf("aboutCopyText missing dynamic version %q: %q", want, txt)
		}
	}
}
