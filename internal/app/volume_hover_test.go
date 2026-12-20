package app

import (
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
)

// Hover alone does not change the speaker. A click pins the slider.
func TestVolumePinsOnClick(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]model.Track{{ID: 1, Name: "song", Duration: 200000}})
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	r, ok := tt.Find("音量")
	if !ok {
		t.Fatal("no speaker")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if a.volumeOpen {
		t.Fatal("hover opened the slider")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Move(20, 400)
	tt.Advance(time.Second)
	tt.Frame()
	if !a.volumeOpen {
		t.Fatal("click did not pin the slider")
	}
	tt.ClickAt(20, 400)
	settle(tt)
	if a.volumeOpen {
		t.Fatal("outside click did not close slider")
	}
	a.volume = 0.37
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.RightClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if a.volume != 0 {
		t.Fatalf("a click left the volume at %v", a.volume)
	}
	tt.RightClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if a.volume != 0.37 {
		t.Fatalf("a second click brought the volume to %v, not 0.37", a.volume)
	}
}
