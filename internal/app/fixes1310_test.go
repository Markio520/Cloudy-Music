package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A cover kept on disk comes back from there, without the network; the
// pool keeps within its limit, those used least recently going first, and
// moving or clearing it leaves nothing else of the folder.
func TestCoversKeptOnDisk(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "covers")
	// Not newArtDisk, which measures the pool aside: a trim of its own between
	// the writes left the one below nothing to do.
	d := &artDisk{dir: dir, limit: 100 << 10, size: -1}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var buf bytes.Buffer
	png.Encode(&buf, img)
	url := "https://fixture.invalid/never-fetched.jpg"
	d.write(url, buf.Bytes())
	a, err := loadArtVia(d, url, false)
	if err != nil || a == nil || a.bmp == nil {
		t.Fatalf("not read back from disk: %v", err)
	}
	if _, ok := d.read("C:/music/a.jpg"); ok {
		t.Error("kept a local file's picture")
	}

	// Over the limit, the oldest go, down to nine tenths of it.
	chunk := bytes.Repeat([]byte{1}, 10<<10)
	for i := range 12 {
		d.write(fmt.Sprintf("https://x/%d", i), chunk)
		old := time.Now().Add(time.Duration(i-20) * time.Minute)
		os.Chtimes(d.path(dir, fmt.Sprintf("https://x/%d", i)), old, old)
	}
	d.prune()
	if n := d.Size(); n > 90<<10 {
		t.Errorf("pool takes %d bytes", n)
	}
	if _, ok := d.read("https://x/0"); ok {
		t.Error("the oldest kept")
	}
	if _, ok := d.read("https://x/11"); !ok {
		t.Error("the newest dropped")
	}

	// Its folder may hold the listener's own files: they stay.
	own := filepath.Join(dir, "notes.txt")
	os.WriteFile(own, []byte("mine"), 0o644)
	d.Clear()
	if _, ok := d.read("https://x/11"); ok {
		t.Error("kept after clearing")
	}
	if _, err := os.Stat(own); err != nil {
		t.Error("cleared the listener's file")
	}
	to := filepath.Join(t.TempDir(), "elsewhere")
	d.write("https://x/a", chunk)
	d.SetDir(to)
	if _, ok := d.read("https://x/a"); ok {
		t.Error("moved, still found in the old folder")
	}
	d.write("https://x/b", chunk)
	if _, ok := d.read("https://x/b"); !ok {
		t.Error("not kept in the new folder")
	}
	d.SetLimit(0)
	if _, ok := d.read("https://x/b"); ok || d.Size() != 0 {
		t.Error("turned off, still kept")
	}
}

// Downloaded and local files both support favorites, including files without a numeric ID.
func TestDownloadedSongsHaveHearts(t *testing.T) {
	for _, id := range []int64{5, -3, 0} {
		if heartless(&model.Track{ID: id, LocalPath: "test.flac"}) {
			t.Errorf("no heart for local track %d", id)
		}
	}
}

// Standing, an English line lies word by word, each word a piece, so that
// a long one goes on into the next column rather than being cut short with
// an ellipsis, as one piece longer than the column was (1.3.9).
func TestStandingEnglishWraps(t *testing.T) {
	var pieces []deskPiece
	tt := ui.NewTester(func(c *ui.Context) {
		pieces = deskPieces([]rune("I don't want to play around 我们"), 32, 800, "")
	}, 300, 300)
	tt.Frame()
	var words []string
	for _, p := range pieces {
		if p.sideways {
			words = append(words, p.text)
		}
	}
	if !slices.Equal(words, []string{"I", "don't", "want", "to", "play", "around"}) {
		t.Errorf("words %q", words)
	}
	room := float32(deskVH - deskToolsRoom - 8)
	for _, p := range pieces {
		if p.h > room {
			t.Errorf("%q longer than a column", p.text)
		}
	}
}

// A long line slides into its ends gently: no faster at an end than in
// between, and at rest there.
func TestDeskSlideEasesAtTheEnds(t *testing.T) {
	const run, d = 400, 60
	if softClamp(-200, run, d) != 0 || softClamp(900, run, d) != run || softClamp(200, run, d) != 200 {
		t.Fatal("not held within its ends")
	}
	prev := softClamp(-d, run, d)
	for x := float32(-d) + 1; x <= run+d; x++ {
		v := softClamp(x, run, d)
		if step := v - prev; step < -0.001 || step > 1.001 {
			t.Fatalf("at %v it moved %v", x, step)
		}
		prev = v
	}
	if near := softClamp(run+d-1, run, d); run-near > 0.01 {
		t.Errorf("still %v from the end just before it", run-near)
	}
}
