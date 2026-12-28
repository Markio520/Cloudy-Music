package app

import (
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestPolishPlatformNotchDisplayEdge(t *testing.T) {
	a := newTestApp()
	a.settings.Notch = true
	n := &notch{a: a, winW: 528, w0: 200, h0: 32, screenX: -600, screenY: -200}
	old := cursorPoint
	t.Cleanup(func() { cursorPoint = old })
	for _, y := range []int{-500, -201, -200, -199, -198} {
		cursorPoint = func() mygo.Point { return mygo.Point{X: -336, Y: y} }
		n.poll()
		wantPass := y < -200 || y > -199
		if n.passing != wantPass {
			t.Errorf("unnotched display at -200: pointer %d, passing %v", y, n.passing)
		}
	}
}

func TestPolishPlatformSleepReplacedBeforeDispatch(t *testing.T) {
	a := playerBarLayoutApp()
	t.Cleanup(a.stopSleep)
	a.setSleep(15)
	first := a.sleep.at
	a.setSleep(30)
	second := a.sleep.at
	a.sleepNow(first)
	if a.sleep.minutes != 30 || a.sleep.at != second || a.sleep.timer == nil {
		t.Fatal("previous timer removed its replacement")
	}
	a.setSleep(sleepAfterSong)
	a.sleepNow(second)
	if !a.pl.StopAfterSong || a.sleep.minutes != sleepAfterSong {
		t.Fatal("previous timer removed stop-after-song")
	}
	a.setSleep(15)
	a.sleepNow(a.sleep.at)
	if a.sleep.minutes != 0 || a.sleep.timer != nil || a.pl.StopAfterSong || a.pl.Playing() {
		t.Fatal("current timer did not expire cleanly on paused track")
	}
}

func TestPolishPlatformTrayRecovery(t *testing.T) {
	for _, platform := range []string{"linux", "windows", "darwin"} {
		for _, ready := range []bool{false, true} {
			hide, login, closeText := traySettingsText(platform, ready)
			want := "托盘图标"
			if platform == "darwin" {
				want = "菜单栏图标"
				if !ready {
					want = "程序坞"
				}
			} else if !ready {
				if !strings.Contains(login, "不可用") || !strings.Contains(closeText, "关闭窗口将退出") {
					t.Errorf("%s missing unavailable tray warning", platform)
				}
				continue
			}
			if !strings.Contains(login, want) || !strings.Contains(closeText, want) || platform == "darwin" && strings.Contains(hide, "托盘") {
				t.Errorf("%s tray=%t: %q %q %q", platform, ready, hide, login, closeText)
			}
		}
	}
}

func TestPolishPlatformProgressSurface(t *testing.T) {
	for _, tc := range []struct{ platform, surface, condition string }{
		{"linux", "启动器", "Unity"},
		{"darwin", "程序坞", "Dock"},
		{"windows", "任务栏", "黄色"},
	} {
		name, desc := desktopProgressText(tc.platform)
		if name != tc.surface || !strings.Contains(desc, tc.condition) || strings.Contains(desc, "黄色") != (tc.platform == "windows") {
			t.Errorf("%s: %s %s", tc.platform, name, desc)
		}
	}
}

func TestPolishPlatformSettingsWithoutTray(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.StartHidden, a.settings.CloseQuits = true, false
	*a.loginKnown = true
	a.settingsView.tab = settingsSystem
	a.settingsView.open = true
	_, login, closeText := traySettingsText(runtime.GOOS, false)
	for _, theme := range []string{"light", "dark"} {
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.settingsPanel(c)
		}, 900, 1400)
		tt.SetDark(theme == "dark")
		settle(tt)
		if !tt.HasText(login) || !tt.HasText(closeText) || !a.settings.StartHidden || a.settings.CloseQuits {
			t.Errorf("%s: missing recovery text or changed a saved preference", theme)
		}
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "tray-unavailable-"+theme+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			if closeErr := f.Close(); err != nil || closeErr != nil {
				t.Fatal(err, closeErr)
			}
		}
	}
}

func TestPolishPlatformShortcutQueuedAfterRelease(t *testing.T) {
	a := playerBarLayoutApp()
	a.settings.GlobalKeys = true
	a.settings.Shortcuts = map[string]string{"again": "Ctrl+Alt+R"}
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	t.Cleanup(func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister })
	var callback func()
	registerShortcut = func(key string, fn func()) error {
		if key == "Ctrl+Alt+R" {
			callback = fn
		}
		return nil
	}
	unregisterShortcut = func(string) {}
	a.applyGlobalKeys()
	if callback == nil || a.pl.Again() {
		t.Fatal("missing shortcut or unexpected initial replay")
	}
	a.pauseKeys(true)
	callback()
	if a.pl.Again() {
		t.Fatal("queued shortcut changed playback during recording")
	}
	a.pauseKeys(false)
	callback()
	if !a.pl.Again() {
		t.Fatal("shortcut did not resume")
	}
	a.releaseGlobalKeys()
	callback()
	if !a.pl.Again() {
		t.Fatal("released shortcut still changed playback")
	}
}

func TestPolishPlatformSleepRemaining(t *testing.T) {
	a := newTestApp()
	a.sleep.at = time.Now().Add(18 * time.Second)
	var text string
	ui.NewTester(func(c *ui.Context) {
		a.sleepRow(c, func(_, desc string, _ func()) { text = desc })
	}, 640, 100).Frame()
	if !strings.Contains(text, "秒") {
		t.Errorf("last seconds rounded away: %q", text)
	}
}
