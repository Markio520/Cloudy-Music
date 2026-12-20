package app

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsActionGroups(t *testing.T) {
	a, tt, _ := sourceTester(t, "", 920, 760)
	if err := tt.Click("+ 添加"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	top, one := tt.Find("导入文件或订阅链接…")
	mid, two := tt.Find("连接音乐服务器…")
	last, three := tt.Find("手动添加接口…")
	if !one || !two || !three || last.Y-mid.Y <= mid.Y-top.Y {
		t.Fatalf("missing separation before manual entry: %v %v %v", top, mid, last)
	}
	saveFixFrame(t, tt, "settings-add.png")
	if err := tt.Click("手动添加接口…"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.sources.open {
		t.Fatal("manual entry did not open")
	}
}

func TestSettingsSelectFitsAndScrolls(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	options, _ := scaleChoices(50, 200)
	chosen := options[0]
	tt := ui.NewTester(func(c *ui.Context) {
		a.mk.frame++
		ui.Column(c).Padding(145, 50, 0, 50).Children(func() {
			a.valueSelect(c.Key("zoom"), "缩放比例", &chosen, options)
		})
	}, 420, 320)
	settle(tt)
	if err := tt.Click("缩放比例"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Key(0, ui.KeyEnd)
	settle(tt)
	last := options[len(options)-1]
	bounds, ok := tt.Find(last)
	if !ok || bounds.Y < 0 || bounds.Y+bounds.H > 320 {
		t.Fatalf("last choice out of view: %v", bounds)
	}
	saveFixFrame(t, tt, "settings-zoom.png")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if chosen != last || tt.HasText(options[0]) {
		t.Fatalf("choice did not commit and close: %s", chosen)
	}
}

// Scrolling settings must keep the viewport's text as glyphs, not a resampled image.
func TestSettingsScrollKeepsDirectText(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open, a.settingsView.tab, a.updates = true, settingsAppearance, true
	tt := ui.NewTester(a.view, 1332, 849)
	tt.Frame()
	tt.Advance(time.Second)
	pane, ok := tt.Find("外观设置项")
	if !ok {
		t.Fatal("settings viewport missing")
	}
	tt.Scroll(pane.X+50, pane.Y+pane.H/2, 0, 320)
	tt.Advance(time.Second)
	tt.Frame()
	if a.settingsView.scroll[settingsAppearance].Y <= 24 {
		t.Fatal("settings did not scroll past the edge fade")
	}
	// The pinned Tester's display list exposes whether the middle of the
	// viewport still has text coverage in the final scene. Read only: no unsafe.
	glyphs := reflect.ValueOf(tt).Elem().FieldByName("h").Elem().FieldByName("last").Elem().FieldByName("Glyphs")
	direct := 0
	for i := 0; i < glyphs.Len(); i++ {
		g := glyphs.Index(i)
		x, y := g.FieldByName("X").Float(), g.FieldByName("Y").Float()
		if x > float64(pane.X+18) && x < float64(pane.X+pane.W-30) && y > float64(pane.Y+60) && y < float64(pane.Y+pane.H-30) {
			direct++
		}
	}
	if direct < 30 {
		t.Fatalf("scrolled viewport text was flattened into an image: direct glyphs=%d", direct)
	}
	before := a.settings.BarSpin
	if err := tt.Click("播放栏封面旋转"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.BarSpin == before {
		t.Fatal("scrolled switch did not toggle")
	}
	tt.Scroll(pane.X+50, pane.Y+pane.H/2, 0, -1000)
	tt.Advance(time.Second)
	tt.Frame()
	if a.settingsView.scroll[settingsAppearance].Y != 0 {
		t.Fatal("settings failed to return to top")
	}
}
