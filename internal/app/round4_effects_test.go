package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// R4-DUI-05: what 智能音效 chose is what the pane shows, and 自定义 goes on
// from it.
func TestCustomGoesOnFromAuto(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.usePreset(presetByID("rock"))
	a.settings.Effects.Spatial = "360"
	a.settings.EffectsPreset = smartPreset
	a.autoApply(presetEffects(presetByID("bass")), "按声音特点：低频饱满")
	want := a.currentEffects()
	if a.settings.Effects.Bands != want.Bands || a.settings.Effects.Bass != want.Bass {
		t.Errorf("the pane shows %v, the sound is %v", a.settings.Effects.Bands, want.Bands)
	}
	a.shaped()
	if got := a.currentEffects(); got.Bands != want.Bands || got.Spatial != "360" {
		t.Errorf("自定义 jumped to %+v from %+v", got, want)
	}
}

// R4-DUI-06: lyrics loaded after the song started still choose its mood.
func TestMoodWaitsForLyrics(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Effects.On, a.settings.EffectsPreset = true, moodPreset
	a.pl.Cue([]model.Track{{ID: 7, Name: "曲", Duration: 180000}})
	a.auto.song = 7
	a.autoChoose(nil, nil)
	if a.auto.listen.IsZero() {
		t.Fatal("it is not listening")
	}
	a.pl.SetLyrics([]lyrics.Line{{Text: "燃烧吧我的梦想"}, {Text: "冲向远方 无畏"}, {Text: "勇敢地飞翔"}})
	a.autoListen()
	if !strings.HasPrefix(a.auto.note, "当前情绪：热血") {
		t.Errorf("note %q", a.auto.note)
	}
}

// R4-DUI-13: a preset keeps where the sound is placed and its room; 原声
// takes all of it away.
func TestPresetKeepsPlacing(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Effects = player.Effects{On: true, Spatial: "360", Room: "hall"}
	a.usePreset(presetByID("rock"))
	if e := a.settings.Effects; e.Spatial != "360" || e.Room != "hall" || e.Bands != presetByID("rock").bands {
		t.Errorf("rock: %+v", e)
	}
	a.usePreset(effectPresets[0])
	if e := a.settings.Effects; e.Spatial != "" || e.Room != "" {
		t.Errorf("%s: %+v", effectPresets[0].label, e)
	}
}

// R4-DUI-18: the narrow pane's button keeps off the head, and its menu
// checks the preset chosen whichever it is.
func TestCompactPresetsMarkAuto(t *testing.T) {
	a := auditListApp(5, pageHome)
	a.settings.Motion = "off"
	a.settings.Effects.On, a.settings.EffectsPreset = true, smartPreset
	a.effects.open = true
	tt := ui.NewTester(a.view, 640, 600)
	settle(tt)
	auditClick(t, tt, "选择预设")
	checked := ""
	for _, group := range a.menu.groups {
		for _, it := range group {
			if it.checked {
				checked += it.label
			}
		}
	}
	if checked != "智能音效" {
		t.Errorf("checked %q", checked)
	}
}
