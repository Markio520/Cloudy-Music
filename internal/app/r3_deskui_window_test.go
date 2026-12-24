package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// R3-DUI-02: the main window is fit to the screen it is on, and one brought
// to a smaller screen comes down to what that holds.
func TestMainWindowFitsItsScreen(t *testing.T) {
	big := mygo.Rectangle{Width: 2560, Height: 1400}
	laptop := mygo.Rectangle{X: 2560, Width: 1280, Height: 680}
	areas := []mygo.Rectangle{big, laptop}
	for _, c := range []struct {
		name   string
		b      mygo.Rectangle
		area   mygo.Rectangle
		across bool
	}{
		{"on the first", mygo.Rectangle{X: 100, Y: 100, Width: 1320, Height: 870}, big, false},
		{"on the second", mygo.Rectangle{X: 2600, Y: 20, Width: 1000, Height: 600}, laptop, false},
		{"mostly on the second", mygo.Rectangle{X: 2500, Y: 20, Width: 1000, Height: 600}, laptop, false},
		{"across both", mygo.Rectangle{X: 1900, Y: 20, Width: 1320, Height: 600}, big, true},
		{"off them all", mygo.Rectangle{X: 9000, Y: 20, Width: 1000, Height: 600}, big, false},
	} {
		if area, across := mainScreen(areas, c.b); area != c.area || across != c.across {
			t.Errorf("%s: %v across %v, want %v across %v", c.name, area, across, c.area, c.across)
		}
	}
	if area, across := mainScreen(nil, big); area != (mygo.Rectangle{}) || across {
		t.Errorf("no screens: %v across %v", area, across)
	}

	// At 150% on the big screen, its least size there; then on the laptop's.
	w, h := mainMinSize(1.5, big)
	if w != 1320 || h != 870 {
		t.Fatalf("least %dx%d on the big screen", w, h)
	}
	w, h = mainMinSize(1.5, laptop)
	if w != 1280 || h != 680 {
		t.Fatalf("least %dx%d on the laptop", w, h)
	}
	for _, c := range []struct {
		name   string
		b      mygo.Rectangle
		area   mygo.Rectangle
		w, h   int
		shrink bool
		want   mygo.Rectangle
	}{
		{"brought to the laptop", mygo.Rectangle{X: 2700, Y: 40, Width: 1320, Height: 870}, laptop, w, h, true, laptop},
		{"too tall alone", mygo.Rectangle{X: 2600, Y: 40, Width: 1000, Height: 900}, laptop, 880, 580, true, mygo.Rectangle{X: 2600, Width: 1000, Height: 680}},
		{"only the settings changed", mygo.Rectangle{X: 2700, Y: 40, Width: 1320, Height: 870}, laptop, w, h, false, mygo.Rectangle{X: 2700, Y: 40, Width: 1320, Height: 870}},
		{"fits, partly off the edge", mygo.Rectangle{X: 3000, Y: 40, Width: 1000, Height: 600}, laptop, 880, 580, true, mygo.Rectangle{X: 3000, Y: 40, Width: 1000, Height: 600}},
		{"zoomed in", mygo.Rectangle{X: 1500, Y: 900, Width: 1180, Height: 780}, big, 1320, 870, false, mygo.Rectangle{X: 1240, Y: 530, Width: 1320, Height: 870}},
		{"a screen under the least", mygo.Rectangle{Width: 1000, Height: 700}, mygo.Rectangle{Width: 800, Height: 500}, 880, 580, true, mygo.Rectangle{Width: 880, Height: 580}},
	} {
		if got := fitMain(c.b, c.area, c.w, c.h, c.shrink); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Songs opened from the file manager bring the main window in the mini
// window's place, as the tray does.
func TestOpenedFilesLeaveMini(t *testing.T) {
	origClose, origOpen := onCloseMini, onMiniOpen
	t.Cleanup(func() { onCloseMini, onMiniOpen = origClose, origOpen })
	closed := 0
	onCloseMini = func(*app) { closed++ }
	onMiniOpen = func(*app) bool { return true }
	a := newTestApp()
	a.playOpened(nil, 1)
	if closed != 1 {
		t.Fatalf("left the mini window %d times, want once", closed)
	}
	if a.toast == "" {
		t.Error("what was opened was not played, nor said why")
	}
}
