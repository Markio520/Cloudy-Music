package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 主页渐变's style and colors are kept over a restart, and settings from
// before it read as the window was.
func TestPageGradientSettingsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := loadSettingsFrom(path)
	if s.PageGradient != "" || s.PageGradientColors != "" {
		t.Fatalf("new settings have a gradient: %q %q", s.PageGradient, s.PageGradientColors)
	}
	for _, g := range gradientStyles {
		for _, colors := range []string{"", "sea", "lilac", "sunset", "accent", "#2E9191"} {
			s.PageGradient, s.PageGradientColors = g.id, colors
			if err := s.save(); err != nil {
				t.Fatal(err)
			}
			got := loadSettingsFrom(path)
			if got.PageGradient != g.id || got.PageGradientColors != colors || got.gradientStyle() != g.id {
				t.Errorf("saved %q %q, read %q %q", g.id, colors, got.PageGradient, got.PageGradientColors)
			}
		}
	}
	if err := os.WriteFile(path, []byte(`{"accent":"#3D7BD9"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSettingsFrom(path); got.gradientStyle() != "" {
		t.Errorf("settings from before read as %q", got.gradientStyle())
	}
}

// A style not known, as from a later version, and power saving leave the
// window as it was.
func TestPageGradientStyleInForce(t *testing.T) {
	s := defaultSettings()
	s.PageGradient = "unknown"
	if got := s.gradientStyle(); got != "" {
		t.Errorf("an unknown style is %q", got)
	}
	s.PageGradient, s.PowerSaver = gradientGlow, true
	if got := s.gradientStyle(); got != "" {
		t.Errorf("saving power, the style is %q", got)
	}
}

// Over a gradient the bars are neutral and opaque, liquid or frosted; as the
// window was, and with the gradient off, they are as before.
func TestPageGradientKeepsOutOfBars(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	for _, style := range []string{gradientDawn, gradientDiagonal, gradientGlow, gradientCurtain} {
		for _, frost := range []bool{false, true} {
			a.settings.PageGradient, a.settings.BarFrost = style, frost
			for _, dark := range []bool{false, true} {
				g, ok := a.barMaterial(dark).(barGlass)
				if !ok || g.translucent || g.base != barBase(dark) {
					t.Errorf("%s, frost %v, dark %v: the bar lets the gradient in: %+v", style, frost, dark, g)
				}
			}
		}
	}
	a.settings.BarFrost = false
	for _, style := range []string{"", gradientOff} {
		a.settings.PageGradient = style
		if g := a.floatGlass(false); g.base != (ui.Color{}) {
			t.Errorf("%q: the bar has a neutral base", style)
		}
	}
}

// Each set of colors gives its own, and each appearance its own shade.
func TestPageGradientColors(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(&ui.Theme{})
	seen := map[[3]ui.Color]string{}
	for _, id := range []string{"", "sea", "lilac", "sunset", "accent", "#2E9191"} {
		light, dark := a.gradientColors(id, false), a.gradientColors(id, true)
		if light == dark {
			t.Errorf("%q: the light and the dark are alike", id)
		}
		if other, ok := seen[light]; ok {
			t.Errorf("%q and %q give the same colors", id, other)
		}
		seen[light] = id
	}
}

// The row in 主题 chooses the style, and its colors show only with one on.
func TestPageGradientRow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	for _, step := range []struct{ label, style string }{
		{"晨昏", gradientDawn}, {"斜流", gradientDiagonal}, {"光晕", gradientGlow}, {"顶幕", gradientCurtain},
	} {
		if err := tt.Click(step.label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if a.settings.PageGradient != step.style {
			t.Fatalf("after %s the style is %q", step.label, a.settings.PageGradient)
		}
	}
	if err := tt.Click("渐变配色：海盐"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settings.PageGradientColors != "sea" {
		t.Errorf("the colors are %q", a.settings.PageGradientColors)
	}
	if err := tt.Click("默认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.settings.PageGradient != "" {
		t.Errorf("after 默认 the style is %q", a.settings.PageGradient)
	}
	if err := tt.Click("渐变配色：海盐"); err == nil {
		t.Error("the colors show with no style on")
	}
}
