package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Global glass takes effect only after confirmation, and can be turned off
// directly. Cancelling the prompt keeps the previous setting.
func TestGlobalGlassRequiresConfirmation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	a.settingsView.materialOpen = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if _, ok := tt.Find("切换全局液态玻璃"); ok {
		t.Fatal("global material preset must not be duplicated in advanced options")
	}
	click("材质：通透玻璃")
	if !a.settingsView.confirmGlass || a.settings.GlobalGlass {
		t.Fatal("enabling glass should wait for confirmation")
	}
	click("取消")
	if a.settingsView.confirmGlass || a.settings.GlobalGlass || !a.settingsView.open {
		t.Fatal("cancelling should leave settings open with global glass off")
	}
	click("材质：通透玻璃")
	click("确认开启")
	if a.settingsView.confirmGlass || !a.settings.GlobalGlass || !loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("confirmation should apply and save global glass")
	}
	click("材质：纯色")
	if a.settingsView.confirmGlass || a.settings.GlobalGlass || loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("disabling should apply and save directly")
	}
}

// Switching categories keeps edited settings and each category's scroll position.
func TestSettingsCategoryNavigation(t *testing.T) {
	asked := make(chan struct{}, 1)
	defer fakeUpdateCheck(asked)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	choose := func(label string, want settingsCategory) {
		t.Helper()
		if err := tt.Click("设置分类：" + label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != want {
			t.Fatalf("%s opened category %d", label, a.settingsView.tab)
		}
	}
	toggle := func(label, desc string) {
		t.Helper()
		// What a row has to say is under its card, or a tooltip: the row
		// is its name.
		_ = desc
		title, ok1 := tt.Find(label)
		pane, ok3 := tt.Find(settingsCategories[a.settingsView.tab].label + "设置项")
		if !ok1 || !ok3 {
			t.Fatalf("the %s control is not in this category", label)
		}
		tt.ClickAt(pane.X+pane.W-30-14-22, title.Y+title.H/2)
		tt.Frame()
	}
	choose("外观", settingsAppearance)
	wasAccent := a.settings.AccentCover
	a.settings.AccentCover = !wasAccent
	pane, _ := tt.Find("外观设置项")
	tt.Scroll(pane.X+40, pane.Y+pane.H/2, 0, 320)
	tt.Advance(time.Second)
	tt.Frame()
	at := a.settingsView.scroll[settingsAppearance].Y
	if at <= 0 {
		t.Fatal("the effects category did not scroll")
	}
	choose("音源管理", settingsAccount)
	if a.settingsView.scroll[settingsAccount].Y != 0 || a.settings.AccentCover == wasAccent {
		t.Fatal("switching categories lost the edit or shared the scroll position")
	}
	choose("外观", settingsAppearance)
	if math.Abs(float64(a.settingsView.scroll[settingsAppearance].Y-at)) > 1 {
		t.Fatal("returning to effects lost its scroll position")
	}
	choose("播放", settingsPlayback)
	choose("关于", settingsAbout)
	a.settings.UpdateChecks = true
	tt.Frame()
	scrollAbout := func(dy float32) {
		pane, _ := tt.Find("关于设置项")
		tt.Scroll(pane.X+40, pane.Y+pane.H/2, 0, dy)
		tt.Advance(time.Second)
		tt.Frame()
	}
	scrollAbout(2000)
	toggle("自动安装更新", "后台发现新版本时直接装好，下次打开软件时生效；手动检查仍会先问你")
	if !a.settings.UpdateInstall {
		t.Fatal("the update preference did not change")
	}
	choose("音源管理", settingsAccount)
	choose("关于", settingsAbout)
	if !a.settings.UpdateInstall {
		t.Fatal("returning to about lost the update preference")
	}
	// 检查更新 is beside the version, at the head of the page.
	scrollAbout(-2000)
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the about category did not check for updates")
	}
}

// With NM_FRAMES set, saves each settings category at regular and compact sizes.
func TestSettingsCategoryFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, size := range []struct{ w, h int }{{1180, 780}, {880, 580}} {
		for category := settingsAccount; category < settingsCategoryCount; category++ {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settingsView.open, a.updates = true, true
			a.settingsView.tab = category
			tt := ui.NewTester(a.view, size.w, size.h)
			tt.SetDark(true)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			name := fmt.Sprintf("settings-%d-%d.png", int(size.w), category)
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

// Every category opens, and each has something in it.
func TestSettingsEveryCategory(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for i, cat := range settingsCategories {
		if err := tt.Click("设置分类：" + cat.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != settingsCategory(i) {
			t.Fatalf("%s opened category %d", cat.label, a.settingsView.tab)
		}
		if _, ok := tt.Find(cat.label + "设置项"); !ok {
			t.Fatalf("%s shows no settings", cat.label)
		}
	}
	for _, label := range []string{"律动效果", "桌面歌词字号", "歌词字号"} {
		// The desk lyrics' are with the lyrics, the rest with Now Playing.
		page := "播放页"
		if label == "桌面歌词字号" {
			page = "歌词"
		}
		if err := tt.Click("设置分类：" + page); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		_, ok := tt.Find(label)
		if want := label == "歌词字号"; ok != want {
			t.Fatalf("%s shown: %v, with its switch off", label, ok)
		}
	}
}

// The search finds settings in any category, by their words or their
// group's, and says so when nothing matches.
func TestSettingsSearch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	search := func(q string) {
		t.Helper()
		a.settingsView.query = q
		tt.Frame()
		tt.Frame()
	}
	search("翻译")
	if !tt.HasText("原文下方") || tt.HasText("音量均衡") {
		t.Fatal("searching 翻译 did not find just the translation")
	}
	search("缓存")
	if !tt.HasText("在线播放") || !tt.HasText("本地与存储") {
		t.Fatal("searching 缓存 did not find the cache under its category")
	}
	// A group's title shows all its rows.
	search("桌面歌词")
	if !tt.HasText("锁定") || !tt.HasText("字号") {
		t.Fatal("searching a group did not show all its rows")
	}
	search("没有这种设置")
	if !tt.HasText("没有找到「没有这种设置」相关的设置") {
		t.Fatal("an empty search said nothing")
	}
	if err := tt.Click("设置分类：播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsView.query != "" || a.settingsView.tab != settingsPlayback {
		t.Fatal("choosing a category did not leave the search")
	}
}

// The power saver turns the costly effects off and puts them back as they
// were; turning one on by hand leaves it.
func TestPowerSaver(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	s := &a.settings
	s.Fog, s.Smoke = true, false
	s.GlobalGlass, s.SidebarGlass, s.MainGlass = true, true, false
	a.setPowerSaver(true)
	if s.panelGlass() || s.playerGlass() || s.sidebarGlass() || s.mainGlass() || s.BarSpin || s.NpLight || s.Fog || s.Smoke || !s.PowerSaver {
		t.Fatal("the saver left an effect on")
	}
	a.setPowerSaver(false)
	if !s.LiquidGlass || !s.GlobalGlass || !s.SidebarGlass || s.MainGlass || !s.BarSpin || !s.NpLight || !s.Fog || s.Smoke || s.PowerSaver {
		t.Fatalf("the saver did not put the effects back: %+v", s)
	}
	a.setPowerSaver(true)
	s.Fog = true
	a.leavePowerSaver()
	if s.PowerSaver || s.LiquidGlass || !s.Fog {
		t.Fatal("turning an effect on did not leave the saver as it was")
	}
}

// With NM_FRAMES set, saves a search of the settings, and a category in the
// light theme.
func TestSettingsSearchFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, shot := range []struct {
		name, query string
		tab         settingsCategory
		dark        bool
	}{{"settings-search.png", "缓存", 0, true}, {"settings-light.png", "", settingsAppearance, false}} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.open, a.updates = true, true
		a.settingsView.tab, a.settingsView.query = shot.tab, shot.query
		tt := ui.NewTester(a.view, 1180, 780)
		tt.SetDark(shot.dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, shot.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// A closed mail service must never start a feedback delivery.
func TestFeedbackMailClosed(t *testing.T) {
	if feedbackMailOpen {
		t.Skip("the mail is open")
	}
	a := newTestApp()
	a.feedback.text, a.feedback.open = "你好", true
	a.sendFeedback()
	if a.feedback.sending {
		t.Fatal("feedback went by mail while it is closed")
	}
}

// Enabling any glass option exits the saver without restoring unrelated effects.
func TestGlassOptionLeavesPowerSaver(t *testing.T) {
	for _, which := range []string{"global", "sidebar", "main", "panels"} {
		t.Run(which, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.setPowerSaver(true)
			switch which {
			case "global":
				a.settings.GlobalGlass = true
			case "sidebar":
				a.settings.SidebarGlass = true
			case "main":
				a.settings.MainGlass = true
			case "panels":
				a.settings.GlassPanels = true
			}
			a.leavePowerSaver()
			if a.settings.PowerSaver || a.settings.SaverBefore != nil || a.settings.BarSpin {
				t.Fatal("glass option did not leave the saver independently")
			}
		})
	}
}

func TestCloudSetupFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES")
	}
	for _, mode := range []int{1, 2} {
		for _, width := range []int{880, 1180} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settingsView.open, a.updates = true, true
			a.settingsView.tab = settingsHome
			a.privateCloud.mode = mode
			tt := ui.NewTester(a.view, width, 780)
			tt.SetDark(width == 880)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("cloud-%d-%d.png", mode, width)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWelcomeLocalFirst(t *testing.T) {
	for _, action := range []string{"跳过", "连接私人云"} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); c.Root().Background(a.pal.bg); a.emptyCatalog(c) }, 660, 550)
		tt.SetDark(action == "跳过")
		settle(tt)
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "welcome-"+action+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := tt.Click(action); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if a.privateCloud.server != nil || a.privateCloud.busy {
			t.Fatal("unexpected server activity")
		}
		if action == "跳过" && !loadSettingsFrom(a.settings.path).SkippedWelcome {
			t.Fatal("skip not persisted")
		}
		if action == "连接私人云" && (!a.settingsView.open || a.settingsView.tab != settingsHome || a.privateCloud.mode != 1) {
			t.Fatal("incorrect destination")
		}
	}
}

func TestSettingsPlaybackNoDuplicateEffectsAndFoldedFadeSearch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab = true, settingsPlayback
	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if tt.HasText("打开音效") {
		t.Fatal("duplicate 打开音效 row still present")
	}
	if !tt.HasText("均衡器与预设") || !tt.HasText("调节…") {
		t.Fatal("real effects sub-row missing")
	}
	// Transition defaults to off; searching 淡入淡出时长 must still find the folded sub-row.
	a.settingsView.query = "淡入淡出时长"
	tt.Frame()
	tt.Frame()
	if !tt.HasText("淡入淡出时长") {
		t.Fatal("search did not reveal folded 淡入淡出时长 setting")
	}
}

func TestSettingsGlassPreviewNotEmptyWhenGlassOff(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.setPowerSaver(true)
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.settingsView.query = "玻璃预览"
	tt.Frame()
	tt.Frame()
	if tt.HasText("材质") || !tt.HasText("没有找到「玻璃预览」相关的设置") {
		t.Fatal("searching 玻璃预览 with glass off rendered an empty 材质 card")
	}
	// With refractive glass enabled, searching 玻璃预览 finds it.
	a.setPowerSaver(false)
	a.settings.LiquidGlass = true
	a.settings.BarFrost = false
	tt.Frame()
	tt.Frame()
	if !tt.HasText("材质") {
		t.Fatal("searching 玻璃预览 with refractive glass on did not find it")
	}
}

func TestSettingsCacheMeterSingleLine(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.open, a.settingsView.tab = true, settingsStorage
		a.cacheUsed = 64 << 20
		tt := ui.NewTester(a.view, 960, 760)
		tt.SetScale(scale)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		b, ok := tt.Find("在线播放")
		if !ok {
			t.Fatalf("scale %.2f: 在线播放 label not found", scale)
		}
		if b.H > 28 {
			t.Fatalf("scale %.2f: 在线播放 wrapped onto multiple lines: rect=%+v", scale, b)
		}
	}
}

func TestSettingsDarkModeBrowseNoGlassClearDarkAndEscSearchAndBadReplace(t *testing.T) {
	// 1. Browsing custom material in dark mode must NOT allocate/write GlassClearDark.
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LiquidGlass = true
	a.settings.BarFrost = false
	a.settingsView.open = true
	a.settingsView.tab = settingsAppearance
	a.settingsView.materialOpen = true
	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if a.settings.GlassClearDark != nil {
		t.Fatalf("browsing dark mode unexpectedly wrote GlassClearDark=%v", *a.settings.GlassClearDark)
	}

	// 2. Pressing Esc in settings search box with non-empty query clears query without closing settings.
	a.settingsView.query = "歌词"
	settle(tt)
	if err := tt.Click("搜索设置"); err != nil {
		t.Fatalf("focus search box: %v", err)
	}
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !a.settingsView.open {
		t.Fatal("Esc with non-empty search query closed settings dialog")
	}
	if a.settingsView.query != "" {
		t.Fatalf("Esc did not clear settings search query: %q", a.settingsView.query)
	}

	// 3. loadSettingsFrom corrupt JSON replaces pre-existing settings.json.bad atomically.
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path+".bad", []byte("older-bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{corrupt-json"), 0600); err != nil {
		t.Fatal(err)
	}
	_ = loadSettingsFrom(path)
	got, err := os.ReadFile(path + ".bad")
	if err != nil {
		t.Fatalf("read .bad backup: %v", err)
	}
	if string(got) != "{corrupt-json" {
		t.Fatalf("expected .bad replaced with latest corrupt settings, got %q", string(got))
	}
}
