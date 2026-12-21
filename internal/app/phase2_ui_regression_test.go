package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
)

func TestReleaseGlobalKeysUnregistersHeld(t *testing.T) {
	oldUnreg := unregisterShortcut
	var released []string
	unregisterShortcut = func(key string) {
		released = append(released, key)
	}
	t.Cleanup(func() { unregisterShortcut = oldUnreg })

	a := newTestApp()
	a.keys.held = []string{"Ctrl+Alt+P", "Ctrl+Alt+Right"}
	a.keys.bound = map[string]string{"play": "Ctrl+Alt+P"}
	a.keys.taken = map[string]bool{"next": true}
	a.keys.holder = "other.exe"

	a.releaseGlobalKeys()
	if len(released) != 2 || released[0] != "Ctrl+Alt+P" || released[1] != "Ctrl+Alt+Right" {
		t.Fatalf("released %v", released)
	}
	if len(a.keys.held) != 0 || len(a.keys.bound) != 0 || len(a.keys.taken) != 0 || a.keys.holder != "" {
		t.Fatalf("keys state not cleared: %+v", a.keys)
	}
}

func TestAnimColorSnapsWhenMotionOff(t *testing.T) {
	a := newTestApp()
	a.motion = motionOff
	want := ui.RGB(240, 240, 245)
	if got := a.animColor(ui.Element{}, "ink", want); got != want {
		t.Fatalf("expected immediate target color when motionOff, got %+v", got)
	}
}

func TestSweepForZeroAllocsOnCacheHit(t *testing.T) {
	a := newTestApp()
	words := []lyrics.Word{
		{Text: "你"}, {Text: "好"}, {Text: "世"}, {Text: "界"},
		{Text: "今"}, {Text: "天"}, {Text: "天"}, {Text: "气"},
		{Text: "真"}, {Text: "不"}, {Text: "错"},
	}
	font := ui.Font{Size: 28, LineHeight: 1.35, Weight: 700}
	// Warm the cache on the first call.
	first := a.sweepFor(words, font, 500, 0, false)
	if first == nil {
		t.Fatal("expected non-nil sweepLayout")
	}
	allocs := testing.AllocsPerRun(200, func() {
		got := a.sweepFor(words, font, 500, 0, false)
		if got != first {
			t.Fatal("cache miss on identical words")
		}
	})
	if allocs != 0 {
		t.Fatalf("sweepFor cache hit allocated %.1f allocs/op, want 0", allocs)
	}
}

func TestMarqueeLineRespectsMotionOff(t *testing.T) {
	a := newTestApp()
	a.motion = motionOff
	longTitle := "这是一首非常非常非常非常非常非常非常非常非常非常长的测试歌曲标题用于验证关闭动效时不滚动"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Width(160).Height(32).Children(func() {
			a.marqueeLine(c, "title", longTitle, 14, 600, 0)
		})
	}, 200, 40)
	tt.Frame()
	if !tt.HasText(longTitle) {
		t.Fatalf("marquee title missing: %q", tt.Texts())
	}
}
