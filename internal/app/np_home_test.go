package app

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Closing playback restores the library scroll and song selection even after reversing the animation.
func TestClosingPlaybackRestoresHomeCards(t *testing.T) {
	a := transitionPlaylist()
	a.route = route{page: pageHome}
	dir := t.TempDir()
	for i := range 40 {
		name := fmt.Sprintf("Library song %02d", i)
		a.catalog.tracks = append(a.catalog.tracks, model.Track{ID: int64(100 + i), Name: name, LocalPath: filepath.Join(dir, name+".flac"), Duration: 170000})
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	a.pageScroll.Y = 250
	tt.Frame()
	y := a.pageScroll.Y
	if y <= 0 {
		t.Fatal("home did not scroll")
	}
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Advance(time.Second)
	tt.Frame()
	if a.nowPlaying || !tt.Focused("搜索") || a.pageScroll.Y != y {
		t.Fatalf("home restore: open=%v search=%v scroll=%v (was %v)", a.nowPlaying, tt.Focused("搜索"), a.pageScroll.Y, y)
	}
	for _, tr := range a.catalog.tracks {
		if r, ok := tt.Find(tr.Name); ok && r.Y > 60 && r.Y+r.H < 680 {
			if err := tt.Click(tr.Name); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := a.pl.Current(); got == nil || got.ID != tr.ID {
				t.Fatalf("song selection did not start %d", tr.ID)
			}
			return
		}
	}
	t.Fatal("no visible song after returning home")
}
