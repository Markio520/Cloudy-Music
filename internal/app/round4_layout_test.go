package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

const r4LongLine = "I never meant to leave you standing in the pouring rain and all the promises we made were washed away again and again until there was nothing left"

// R4-DUI-01, 02, 12: a long line keeps every word inside the window, and
// so do its translation and the line coming next.
func TestStageLongLineInside(t *testing.T) {
	const w, h = 1000, 640
	for _, style := range []string{"", "partita"} {
		at := 10 * time.Second
		l := cadenzaTestLine(r4LongLine, at)
		l.Translation = strings.Repeat("很长的翻译文字", 14)
		next := strings.Repeat("下一句也很长", 14)
		a := cadenzaStage([]lyrics.Line{l, {Text: next, At: at + 20*time.Second, End: at + 22*time.Second}})
		a.settings.StageStyle = style
		a.pl.Hold(l.Words[len(l.Words)-1].Start + 100*time.Millisecond)
		tt := ui.NewTester(a.view, w, h)
		for range 3 {
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
		}
		foot, ok := tt.Find(l.Translation)
		if !ok {
			t.Fatalf("%q: no translation", style)
		}
		seen := 0
		for _, word := range l.Words {
			r, ok := tt.Find(word.Text)
			if !ok {
				r, ok = tt.Find(strings.TrimSpace(word.Text))
			}
			if !ok {
				continue
			}
			seen++
			// A rect ends where it is cut: at the window's side, and at the
			// foot of the room of the words, 23 over the translation.
			if r.X < 2 || r.Y < 2 || r.X+r.W > w-2 || r.Y+r.H > foot.Y-24 {
				t.Errorf("%q: %q is cut: %v", style, word.Text, r)
			}
		}
		if seen < len(l.Words)/2 {
			t.Errorf("%q: only %d of %d words found", style, seen, len(l.Words))
		}
		for _, text := range []string{l.Translation, next} {
			if r, ok := tt.Find(text); !ok || r.X < 20 || r.X+r.W > w-20 {
				t.Errorf("%q: the foot is at %v (%v)", style, r, ok)
			}
		}
	}
}

// R4-DUI-10: moving with the keyboard shows where the focus is.
func TestKeyboardFocusShows(t *testing.T) {
	a := auditListApp(5, pageHome)
	a.settings.Motion = "off"
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Column(c).Fill().Padding(20).Children(func() {
			a.foldButton(c, false, 9)
		})
	}, 300, 80)
	settle(tt)
	before := tt.Image()
	tt.Key(0, ui.KeyTab)
	settle(tt)
	after := tt.Image()
	b := before.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if before.At(x, y) != after.At(x, y) {
				return
			}
		}
	}
	t.Error("nothing shows the button has the focus")
}

// R4-DUI-11: the card's buttons keep inside a mini window, however narrow.
func TestMiniCardButtonsInside(t *testing.T) {
	for _, s := range [][2]int{{260, 170}, {260, 200}, {300, 180}, {300, 207}, {340, 200}, {720, 220}} {
		a := cadenzaStage([]lyrics.Line{cadenzaTestLine("一句很长很长很长很长很长的歌词在这里", 0)})
		a.nowPlaying = false
		a.settings.Motion = "off"
		tt := ui.NewTester(a.miniView, s[0], s[1])
		settle(tt)
		for _, label := range []string{"上一首", "下一首", "打开桌面歌词"} {
			r, ok := tt.Find(label)
			if !ok && label == "打开桌面歌词" && s[0] < 340 {
				continue // given up for room
			}
			if !ok || r.X < 0 || r.X+r.W > float32(s[0]) || r.Y+r.H > float32(s[1]) {
				t.Errorf("%v: %s at %v (%v)", s, label, r, ok)
			}
		}
		if s[0] <= 300 && s[1] <= 180 { // a card, not the square
			// The title has the room of the lock till the pointer comes.
			_, away := tt.Find("锁定位置和大小")
			tt.Move(float32(s[0])/2, 60)
			settle(tt)
			if _, there := tt.Find("锁定位置和大小"); away || !there {
				t.Errorf("%v: the lock shows %v without the pointer, %v with it", s, away, there)
			}
		}
	}
}

// R4-DUI-17: a shortcut another action has taken since is not taken back;
// the row says which.
func TestShortcutBackTellsConflict(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.GlobalKeys = false // nothing is registered with the system
	act := func(id string) shortcutAction {
		for _, x := range shortcutActions {
			if x.id == id {
				return x
			}
		}
		t.Fatal(id)
		return shortcutAction{}
	}
	a.settings.Shortcuts = map[string]string{"next": shortcutOff, "again": "Ctrl+Alt+Right"}
	a.setShortcutOff(act("next"), false)
	if _, off := a.shortcutSetting("next"); !off || a.keys.setup.errFor != "next" || a.keys.setup.err != "已用于「再听一遍」" {
		t.Errorf("on again: off %v, %q for %q", off, a.keys.setup.err, a.keys.setup.errFor)
	}
	a.settings.Shortcuts["next"] = "Ctrl+Alt+N"
	a.keys.setup.err, a.keys.setup.errFor = "", ""
	a.resetShortcut(act("next"))
	if a.settings.Shortcuts["next"] != "Ctrl+Alt+N" || a.keys.setup.errFor != "next" {
		t.Errorf("reset: %v, %q", a.settings.Shortcuts, a.keys.setup.err)
	}
	delete(a.settings.Shortcuts, "again")
	a.resetShortcut(act("next"))
	if _, kept := a.settings.Shortcuts["next"]; kept || a.keys.setup.err != "" {
		t.Errorf("free: %v, %q", a.settings.Shortcuts, a.keys.setup.err)
	}
}

// R4-DUI-19: zoomed in on a small screen, the settings' controls keep
// inside the window.
func TestSettingsControlsInsideNarrow(t *testing.T) {
	for _, tab := range []settingsCategory{settingsAppearance, settingsSystem} {
		labels := []string{"顶幕"}
		if tab == settingsSystem {
			labels = nil
			for _, act := range shortcutActions {
				labels = append(labels, "启用"+act.label+"的快捷键")
			}
		}
		// What the pane cuts off is not in the rects found: a control cut is
		// narrower than with all the room.
		whole := map[string]float32{}
		for _, w := range []int{1100, 640, 760, 800, 830, 880} {
			a := auditListApp(5, pageHome)
			a.settings.Motion = "off"
			a.settingsView.open, a.settingsView.tab = true, tab
			tt := ui.NewTester(a.view, w, 1400)
			settle(tt)
			for _, label := range labels {
				r, ok := tt.Find(label)
				if w == 1100 {
					whole[label] = r.W
				}
				if !ok || r.W < 10 || r.W < whole[label]-1 {
					t.Errorf("tab %d, %d wide: %s is %v wide of %v (%v)", tab, w, label, r.W, whole[label], ok)
				}
			}
		}
	}
}

// R4-DUI-20: times of a hundred minutes and more keep to one line.
func TestLongTimesOneLine(t *testing.T) {
	a := auditListApp(5, pageHome)
	a.settings.Motion = "off"
	a.pl.Cue([]model.Track{{ID: 1, Name: "演唱会", Duration: 125 * 60000}})
	a.pl.Hold(101 * time.Minute)
	tt := ui.NewTester(a.view, 1000, 700)
	settle(tt)
	for _, s := range []string{"125:00", "101:00"} {
		if r, ok := tt.Find(s); !ok || r.H > 20 {
			t.Errorf("%s at %v (%v)", s, r, ok)
		}
	}
}
