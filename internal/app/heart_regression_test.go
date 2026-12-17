package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
)

// Removing a favorite moves its surviving neighbor over time instead of snapping to its final position.
func TestUnlikeRowsGlideIntoGap(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(fmt.Sprintf("reduced-%v", reduced), func(t *testing.T) {
			a, pl, apply := likedTestPage(t)
			if reduced {
				a.settings.Motion = "off"
			}
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			tt.Advance(time.Second)
			a.trackList.ScrollTo(25, ui.Start)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			index := -1
			var before ui.Rect
			for i := 1; i < 79; i++ {
				if r, ok := tt.Find(fmt.Sprintf("歌曲%03d", i)); ok && r.Y > 280 && r.Y < 450 {
					index = i - 1
					before, _ = tt.Find(fmt.Sprintf("歌曲%03d", i+1))
					break
				}
			}
			if index < 0 {
				t.Fatal("no visible test row")
			}
			name := pl.Tracks[index+1].Name
			a.toggleLike(&pl.Tracks[index])
			apply()
			tt.Frame()
			start, _ := tt.Find(name)
			tt.Advance(60 * time.Millisecond)
			tt.Frame()
			middle, _ := tt.Find(name)
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			end, _ := tt.Find(name)
			t.Logf("neighbor Y: before=%.2f start=%.2f middle=%.2f end=%.2f", before.Y, start.Y, middle.Y, end.Y)
			if math.Abs(float64(before.Y-end.Y-54)) > 1 {
				t.Fatal("neighbor did not fill the removed row")
			}
			if reduced {
				if math.Abs(float64(start.Y-end.Y)) > 1 {
					t.Fatal("disabled motion still animated the move")
				}
			} else if math.Abs(float64(start.Y-before.Y)) > 1 || middle.Y >= start.Y || middle.Y <= end.Y+1 {
				t.Fatal("row snapped or did not progress through the move")
			}
		})
	}
}

// With NM_FRAMES set, preview the cutout heart against the reference's dark background.
func TestHeartReferenceFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to inspect the reference style")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.applyLibraryWrite(libraryCommand{kind: "load"}, []model.Playlist{{ID: likedCollection, Tracks: []model.Track{{ID: 1}}}})
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Row(c).Fill().Center().Gap(100).Background(ui.Hex("#180006")).Children(func() {
			a.likeButton(c.Key("liked"), &model.Track{ID: 1}, 56, ui.Hex("#c4b9bd"))
			a.likeButton(c.Key("unliked"), &model.Track{ID: 2}, 56, ui.Hex("#c4b9bd"))
		})
	}, 600, 220)
	tt.SetDark(true)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "heart-reference.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
