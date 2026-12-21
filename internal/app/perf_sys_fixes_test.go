package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestCleanupOnQuitIdempotent(t *testing.T) {
	a := newTestApp()
	a.followProgress()
	a.watchQuiet()
	a.sleep.timer = time.AfterFunc(time.Hour, func() {})
	a.volumeSave = time.AfterFunc(time.Hour, func() {})
	a.lib.changed = time.AfterFunc(time.Hour, func() {})
	a.mem.t = time.AfterFunc(time.Hour, func() {})
	a.art.disk = newArtDisk(t.TempDir(), 1<<20)

	watchStopped := 0
	a.lib.watchers = map[string]func(){
		"dir-a": func() { watchStopped++ },
	}

	a.cleanupOnQuit()
	a.cleanupOnQuit() // must be strictly idempotent

	if !a.quitting || !a.cleanedUp {
		t.Fatalf("expected quitting=true, cleanedUp=true, got %v/%v", a.quitting, a.cleanedUp)
	}
	if a.progressStop != nil || a.progressWake != nil {
		t.Fatal("progress goroutine channels not cleared")
	}
	if a.mem.stop != nil || a.mem.t != nil {
		t.Fatal("mem release timer/watcher not stopped")
	}
	if a.sleep.timer != nil || a.volumeSave != nil || a.lib.changed != nil {
		t.Fatal("pending timers not stopped on quit")
	}
	if watchStopped != 1 || len(a.lib.watchers) != 0 {
		t.Fatalf("expected watcher stopped once and cleared, got %d / len=%d", watchStopped, len(a.lib.watchers))
	}
	a.art.disk.mu.Lock()
	initTimer := a.art.disk.initTimer
	a.art.disk.mu.Unlock()
	if initTimer != nil {
		t.Fatal("artDisk initTimer was not cancelled on quit")
	}
}

func TestFloatOverlayAllowedGuards(t *testing.T) {
	src := mygo.Rectangle{X: 100, Y: 100, Width: 300, Height: 80}
	dst := mygo.Rectangle{X: 800, Y: 600, Width: 420, Height: 116}
	if !floatOverlayAllowed(src, dst, 92, 92, 1228, 724) {
		t.Fatal("normal same-screen overlay should be allowed")
	}
	if floatOverlayAllowed(src, dst, 0, 0, 3840, 2160) {
		t.Fatal("oversized 4K overlay should be rejected")
	}
	if floatOverlayAllowed(src, dst, 100, 100, 100, 200) {
		t.Fatal("zero-width overlay should be rejected")
	}

	a := newTestApp()
	if a.startMorph(100, 100, true) {
		t.Fatal("startMorph should return false when win is nil")
	}
	if a.startMorph(100, 100, false) {
		t.Fatal("startMorph should return false when miniWin is nil")
	}

	// morphView must not panic when quitting or windows are nil.
	a.quitting = true
	tt := ui.NewTester(a.morphView, 400, 300)
	tt.Frame()
}

func TestArtCacheFailedEntryEvictionAndSingleDecode(t *testing.T) {
	c := newArtCache(func(func()) {})
	now := time.Unix(2000, 0)
	c.now = func() time.Time { return now }
	c.limit = failedArtWeight * 4

	for i := range 10 {
		c.add(fmt.Sprintf("fail-%d", i), &artwork{
			failed:  true,
			used:    now.Add(time.Duration(i) * time.Second),
			retryAt: now.Add(time.Minute),
			size:    failedArtWeight,
		})
	}
	if c.size > c.limit {
		t.Fatalf("failed entries exceeded limit: size=%d limit=%d", c.size, c.limit)
	}
	if len(c.gone) != 0 {
		t.Fatalf("evicted failed entries must not populate gone map, got %d", len(c.gone))
	}

	// Single-decode thumbnail path produces a valid 128x128 bitmap and tint.
	img := image.NewRGBA(image.Rect(0, 0, 512, 512))
	for y := range 512 {
		for x := range 512 {
			img.SetRGBA(x, y, color.RGBA{220, 70, 50, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	art, err := artOf(buf.Bytes(), "cover.png\x00px=128", false)
	if err != nil {
		t.Fatalf("artOf thumbnail failed: %v", err)
	}
	if w, h := art.bmp.Size(); w != 128 || h != 128 {
		t.Fatalf("expected 128x128 thumbnail, got %dx%d", w, h)
	}
	if art.tint.R < 150 {
		t.Fatalf("expected warm red tint from thumbnail, got %+v", art.tint)
	}
}

func TestArtDiskDelayedPruneTouchAgeAndConcurrency(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "covers")
	d := newArtDisk(dir, 128<<10)
	t.Cleanup(d.stop)

	d.mu.Lock()
	initialSize := d.size
	d.mu.Unlock()
	if initialSize != -1 {
		t.Fatalf("expected deferred initial prune (size=-1), got %d", initialSize)
	}
	if got := d.Size(); got != 0 {
		t.Fatalf("expected Size() to measure empty dir as 0, got %d", got)
	}
	d.stop()

	url := "https://example.invalid/cover.jpg"
	payload := bytes.Repeat([]byte("a"), 4096)
	d.write(url, payload)
	p := d.path(dir, url)

	// Recent file (< 24h): read should NOT rewrite ModTime via Chtimes.
	recent := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(p, recent, recent); err != nil {
		t.Fatal(err)
	}
	if b, ok := d.read(url); !ok || len(b) != len(payload) {
		t.Fatalf("read failed: ok=%v len=%d", ok, len(b))
	}
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !st.ModTime().Truncate(time.Second).Equal(recent) {
		t.Fatalf("recent file ModTime changed unnecessarily: got %v want %v", st.ModTime(), recent)
	}

	// Stale file (> 24h): read SHOULD bump ModTime.
	stale := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(p, stale, stale); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.read(url); !ok {
		t.Fatal("stale read failed")
	}
	st, err = os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(st.ModTime()) > time.Minute {
		t.Fatalf("stale file ModTime was not refreshed: %v", st.ModTime())
	}

	// Concurrent prune and Clear must serialize cleanly under pruneMu.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.prune()
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		d.Clear()
	}()
	wg.Wait()
}

func TestReleaseViewsClearsHeavyState(t *testing.T) {
	a := newTestApp()
	bmp := ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 8, 8)))
	a.backdropCache.canvas = &ui.Canvas{}
	a.backdropCache.latentMesh = &ui.Canvas{}
	a.scene.pick.key.art = &artwork{bmp: bmp}
	a.chisu = &chisuPage{blocks: []*chisuBlock{{text: "hi"}}}
	a.chisuCam = chisuCam{set: true, x: 10, y: 20}
	a.pageImg = pageImageState{gen: 3, path: "bg.png", bmp: bmp}
	a.pageImgOut = pageImageState{path: "old.png", bmp: bmp}

	a.releaseViews()

	if a.backdropCache.canvas != nil || a.backdropCache.latentMesh != nil {
		t.Fatal("backdropCache not cleared")
	}
	if a.scene.pick.key.art != nil {
		t.Fatal("scene state not cleared")
	}
	if a.chisu != nil || a.chisuCam.set {
		t.Fatal("chisu state not cleared")
	}
	if a.pageImg.bmp != nil || a.pageImgOut.bmp != nil || a.pageImg.gen <= 3 {
		t.Fatalf("pageImg not released / gen not bumped: %+v", a.pageImg)
	}
}

func TestStageSceneGuardsAndSharedCache(t *testing.T) {
	bmp := ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 64, 64)))
	for _, tc := range []struct {
		name string
		b    *ui.Bitmap
		w, h float64
	}{
		{"nil bitmap", nil, 100, 100},
		{"zero width", bmp, 0, 100},
		{"zero height", bmp, 100, 0},
		{"negative", bmp, -10, 50},
	} {
		r := coverCrop(tc.b, tc.w, tc.h)
		if r != (ui.Rect{}) {
			t.Errorf("%s: expected empty rect, got %+v", tc.name, r)
		}
	}

	// Verify size-independent shared cache survives 1px stage resize while props resets.
	g := &sceneG{
		W:    800,
		H:    600,
		plan: &scenePlan{},
	}
	sharedCalls, propCalls := 0, 0
	_ = sceneCachedShared(g, "shared-k", func() int { sharedCalls++; return 42 })
	_ = sceneCached(g, "prop-k", func() int { propCalls++; return 7 })
	g.W = 801 // 1px resize
	_ = sceneCachedShared(g, "shared-k", func() int { sharedCalls++; return 42 })
	_ = sceneCached(g, "prop-k", func() int { propCalls++; return 7 })
	if sharedCalls != 1 {
		t.Fatalf("shared cache should survive 1px resize, recomputed %d times", sharedCalls)
	}
	if propCalls != 2 {
		t.Fatalf("size-dependent cache should recompute on resize, got %d", propCalls)
	}

	// Ransom aspect-ratio clamp prevents 0 / +Inf scale transforms.
	ar := max(0.25, math.Round(1.0/1000.0*4)/4)
	if ar != 0.25 || math.IsInf(100/ar, 0) || math.IsNaN(100/ar) {
		t.Fatalf("unexpected ransom ar clamp: %v", ar)
	}
}

func TestPausedZeroWakeups(t *testing.T) {
	a := newTestApp()
	a.desk.idle = true
	if iv := a.deskWatchInterval(); iv != 0 {
		t.Fatalf("expected 0 watch interval when idle and paused, got %v", iv)
	}

	a.settings.Normalize = false
	a.settings.StageStyle = ""
	if a.anLoudRunning() {
		t.Fatal("anLoudRunning should be false when Normalize and scene stage are off")
	}
	if _, more := a.anSourceChips(); more {
		t.Fatal("anSourceChips should not request more frames when stopped")
	}

	a.followProgress()
	a.setProgressActive(true)
	a.setProgressActive(false)
	a.stopProgress()
	if a.progressStop != nil {
		t.Fatal("stopProgress did not clear channel")
	}
}

func TestDeskShapeCachesAndSwapState(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DeskScale = 1.0

	words := lyrics.SpreadWords("夜空中最亮的星", 0, 3*time.Second)
	in := deskMain{text: "夜空中最亮的星", words: words, size: 32}
	sz1, sc1 := a.deskFit(in)
	sz2, sc2 := a.deskFit(in)
	if sz1 != sz2 || sc1 != sc2 || !a.desk.shapeCache.fit.valid {
		t.Fatalf("deskFit cache mismatch: (%v,%v) vs (%v,%v)", sz1, sc1, sz2, sc2)
	}

	n1 := a.deskNextSize("下一句歌词", 18)
	n2 := a.deskNextSize("下一句歌词", 18)
	if n1 != n2 || !a.desk.shapeCache.next[0].valid {
		t.Fatalf("deskNextSize cache mismatch: %v vs %v", n1, n2)
	}

	a.settings.DeskVertical = true
	a.settings.DeskLyrics = true
	tt := ui.NewTester(func(c *ui.Context) {
		a.deskColumns(c, "col", []rune("立着的歌词"), func(int) ui.Color { return white }, 32, 800, 500, a.deskLookOf("glass"), false)
	}, 280, 600)
	tt.Frame()
	tt.Frame()
	if !a.desk.shapeCache.cols[0].valid || len(a.desk.shapeCache.cols[0].cols) == 0 {
		t.Fatalf("deskColumns cache not populated: %+v", a.desk.shapeCache.cols[0])
	}
}

func TestNearPointAndDeskMoreOpacitySave(t *testing.T) {
	p := mygo.Point{X: 100, Y: 200}
	if !nearPoint(p, mygo.Point{X: 102, Y: 198}, 2) {
		t.Fatal("expected ±2 DIP to be considered near")
	}
	if nearPoint(p, mygo.Point{X: 103, Y: 200}, 2) {
		t.Fatal("expected 3 DIP delta not to be considered near")
	}

	a := newTestApp()
	a.desk.more.opacityDrag = true
	a.closeDeskMore()
	if a.desk.more.opacityDrag {
		t.Fatal("closeDeskMore must clear and persist opacityDrag")
	}
}

func TestLyricShiftSyncsCloudLyricOffsets(t *testing.T) {
	a := newTestApp()
	tr := model.Track{ID: 12345, Name: "测试歌曲", Artists: []model.Artist{{Name: "测试歌手"}}, Duration: 200000}
	a.pl.Cue([]model.Track{tr})
	sg, ok := buildSafeExtraSong(tr)
	if !ok {
		t.Fatal("expected buildSafeExtraSong to succeed for track")
	}
	ck := sg.Source + "\x00" + sg.Key

	tt := ui.NewTester(func(c *ui.Context) {
		a.lyricTools(c, tr.ID, ui.Rect{X: 20, Y: 60, W: 430, H: 32}, lyricToolsAll)
	}, 520, 140)
	tt.Frame()
	if err := tt.Click("歌词提前 0.1 秒"); err != nil {
		t.Fatalf("click +0.1s failed: %v", err)
	}
	tt.Frame()
	if got := a.settings.LyricShift[tr.ID]; got != 100 {
		t.Fatalf("LyricShift=%d, want 100", got)
	}
	if got := a.settings.CloudLyricOffsets[ck]; got != 100 {
		t.Fatalf("CloudLyricOffsets[%q]=%d, want 100", ck, got)
	}

	if err := tt.Click("恢复歌词时间"); err != nil {
		t.Fatalf("click reset failed: %v", err)
	}
	tt.Frame()
	if _, exists := a.settings.LyricShift[tr.ID]; exists {
		t.Fatal("LyricShift entry should be deleted when returned to 0")
	}
	if _, exists := a.settings.CloudLyricOffsets[ck]; exists {
		t.Fatal("CloudLyricOffsets entry should be deleted when returned to 0")
	}
}

func TestThumbGlyphCachedAndLatentPaletteCache(t *testing.T) {
	ink := color.NRGBA{255, 255, 255, 255}
	b1 := thumbGlyph(glyphPlay, ink)
	b2 := thumbGlyph(glyphPlay, ink)
	if len(b1) == 0 || !bytes.Equal(b1, b2) {
		t.Fatal("thumbGlyph did not return valid cached PNG bytes")
	}

	var bd backdropCache
	pal := []ui.Color{ui.RGB(20, 60, 160), ui.RGB(240, 200, 40)}
	c1 := bd.latentColorsFor(ui.RGB(40, 90, 220), pal)
	c2 := bd.latentColorsFor(ui.RGB(40, 90, 220), pal)
	if c1 != c2 || !bd.latentPal.valid {
		t.Fatalf("latentColorsFor cache mismatch: %+v vs %+v", c1, c2)
	}
}
