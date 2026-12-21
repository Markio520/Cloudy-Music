package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"github.com/Markio520/Cloudy-Music/internal/automix"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// makeTestWAV builds an uncompressed 16-bit stereo PCM WAV of duration seconds.
func makeTestWAV(rate int, seconds float64) []byte {
	frames := int(float64(rate) * seconds)
	dataSize := frames * 4
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+dataSize))
	b.WriteString("WAVE")
	b.WriteString("fmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(rate*4))
	binary.Write(&b, binary.LittleEndian, uint16(4))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(dataSize))
	for i := range frames {
		v := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		binary.Write(&b, binary.LittleEndian, v)
		binary.Write(&b, binary.LittleEndian, v)
	}
	return b.Bytes()
}

func TestPodcastSpeedRebuildsPlayerAndFixesDurationFreeze(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "ep.wav")
	if err := os.WriteFile(wavPath, makeTestWAV(8000, 10), 0o600); err != nil {
		t.Fatal(err)
	}
	p := NewIsolated(func(fn func()) { fn() })
	defer p.stopClose(true)
	ep := model.Track{ID: 1, ProgramID: 99, Name: "ep", Duration: 10000, LocalPath: wavPath}

	// Case 1: Start at 2x (5s heard), switch to 0.5x (20s heard), verify Seek to 8s works
	// and resume(true) at 7.5s does not jump back to 0.
	p.PodcastSpeed = 2.0
	st, s, err := openLocal(wavPath, ep.Duration)
	if err != nil {
		t.Fatal(err)
	}
	p.queue, p.order, p.at, p.track = []model.Track{ep}, []int{0}, 0, &ep
	p.playing = false
	p.opened(p.gen, ep, st, s, nil, 0, 1, 0)
	if d := p.out.Duration(); math.Abs(d.Seconds()-5) > 0.2 {
		t.Fatalf("initial 2x out.Duration = %v, want ~5s", d)
	}

	p.SetPodcastSpeed(0.5)
	if d := p.out.Duration(); math.Abs(d.Seconds()-20) > 0.2 {
		t.Fatalf("after 2x->0.5x out.Duration = %v, want ~20s", d)
	}
	p.Seek(8 * time.Second)
	if pos := p.Position(); math.Abs(pos.Seconds()-8) > 0.2 {
		t.Fatalf("Seek(8s) after 2x->0.5x landed at %v, want ~8s", pos)
	}
	p.resume(true)
	if pos := p.Position(); math.Abs(pos.Seconds()-8) > 0.3 {
		t.Fatalf("resume(true) at 8s/10s reset position to %v", pos)
	}
	p.out.Pause()
	p.playing = false

	// Case 2: Switch 0.5x -> 2x, move to end (10s source = 5s heard), finish() must NOT
	// report incomplete audio.
	p.SetPodcastSpeed(2.0)
	if d := p.out.Duration(); math.Abs(d.Seconds()-5) > 0.2 {
		t.Fatalf("after 0.5x->2x out.Duration = %v, want ~5s", d)
	}
	p.Seek(10 * time.Second)
	checked := p.stream.(*checkedStream)
	p.finish(checked)
	if p.Err() != "" {
		t.Fatalf("finish after 0.5x->2x errored: %q", p.Err())
	}
}

func TestDownloadHandErrorNotOverwrittenByWhole(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "4")
		w.Write([]byte("abcd"))
	}))
	defer srv.Close()

	part, err := os.CreateTemp(t.TempDir(), "part-*")
	if err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "does-not-exist.cache")
	dl := startDownload(srv.URL, 4, part, func(p string, n int64) (string, bool) {
		os.Remove(p)
		return missing, true
	}, nil)
	defer dl.Close()

	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		dl.mu.Lock()
		done, derr := dl.done, dl.err
		dl.mu.Unlock()
		if done {
			if derr == nil {
				t.Fatal("download.hand() error was overwritten by finish(nil)")
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("download did not complete")
}

func TestOpenFLACRejectsInvalidBitsPerSample(t *testing.T) {
	data, err := os.ReadFile("testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	// STREAMINFO starts at byte 8; sampleRate(20) | channels-1(3) | bps-1(5) spans bytes 18..21.
	// Byte 20 bit 0 is high bit of bps-1, Byte 21 bits 7..4 are low 4 bits of bps-1.
	// Set bps-1 = 1 (bps = 2 < 4).
	bad := append([]byte(nil), data...)
	bad[20] &^= 0x01
	bad[21] = (bad[21] & 0x0f) | (1 << 4)
	badDL := downloaded(bad)
	defer badDL.Close()
	if _, err := openFLACStream(badDL); err == nil {
		t.Fatal("expected openFLACStream to reject BitsPerSample < 4")
	}
}

func TestFinishSyncCloseRemovesCacheBeforeReturning(t *testing.T) {
	cacheDir := t.TempDir()
	cache := NewCache(cacheDir, 10<<20)
	cachedFile := filepath.Join(cacheDir, "123-exhigh.wav")
	if err := os.WriteFile(cachedFile, makeTestWAV(8000, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(cachedFile)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := f.Stat()
	dl := opened(f, info.Size())
	s, err := openStream(dl, 2000)
	if err != nil {
		t.Fatal(err)
	}

	p := NewIsolated(func(fn func()) { fn() })
	p.Cache = cache
	tr := model.Track{ID: 123, Name: "bad", Duration: 2000}
	p.queue, p.order, p.at, p.track = []model.Track{tr}, []int{0}, 0, &tr
	p.opened(p.gen, tr, &model.Stream{Size: info.Size(), Type: "wav", Level: "exhigh"}, s, nil, 0, 1, 0)
	checked := p.stream.(*checkedStream)
	checked.mu.Lock()
	checked.err = errors.New("corrupt frame")
	checked.mu.Unlock()
	pd := p.outDec

	p.finish(checked)

	select {
	case <-pd.closed:
	default:
		t.Fatal("expected playerDecoder closed synchronously during finish()")
	}
	if _, err := os.Stat(cachedFile); !os.IsNotExist(err) {
		t.Fatalf("expected corrupt cache file removed immediately, stat err=%v", err)
	}
}

func TestStemCacheKeyNoCollisionForLocalAndCustom(t *testing.T) {
	a := model.Track{LocalPath: "/music/a.flac"}
	b := model.Track{LocalPath: "/music/b.flac"}
	c := model.Track{SourceID: "s1", SourceKey: "k1"}
	d := model.Track{SourceID: "s1", SourceKey: "k2"}
	keys := map[string]bool{}
	for _, k := range []string{
		stemCacheKey(&a, "end"),
		stemCacheKey(&a, "end"),
		stemCacheKey(&b, "end"),
		stemCacheKey(&c, "start"),
		stemCacheKey(&d, "start"),
	} {
		if keys[k] {
			t.Fatalf("duplicate stem cache key: %q", k)
		}
		keys[k] = true
	}
}

func TestClearAndCancelUnusedNextDiscardStalePreload(t *testing.T) {
	p := NewIsolated(func(fn func()) { fn() })
	tr1 := model.Track{ID: 1, Name: "one"}
	tr2 := model.Track{ID: 2, Name: "two"}
	tr3 := model.Track{ID: 3, Name: "three"}
	p.queue, p.order, p.at, p.track = []model.Track{tr1, tr2, tr3}, []int{0, 1, 2}, 0, &tr1

	var canceled atomic.Bool
	makePre := func(at int, tr model.Track) *preload {
		a := make(chan struct{})
		close(a)
		return &preload{
			at:      at,
			id:      tr.ID,
			track:   tr,
			level:   p.level(),
			cancel:  func() { canceled.Store(true) },
			audio:   a,
			art:     a,
			started: a,
		}
	}

	// Mismatch: preloaded tr2, then queue changes so tr3 is next.
	p.pre = makePre(1, tr2)
	p.order = []int{0, 2, 1}
	p.cancelUnusedNext()
	if p.pre != nil || !canceled.Load() {
		t.Fatal("cancelUnusedNext did not discard mismatched preload")
	}

	// Clear() cleans pre, armed, and transition fields.
	canceled.Store(false)
	p.pre = makePre(1, tr3)
	p.endFade, p.fadeInNext, p.startAt, p.again = 7, time.Second, time.Second, 2
	p.crossNext, p.crossing = &crossing{}, &crossing{}
	p.armed = &armed{gen: p.gen}
	p.Clear()
	if p.pre != nil || !canceled.Load() || p.armed != nil || p.endFade != 0 || p.fadeInNext != 0 ||
		p.startAt != 0 || p.crossNext != nil || p.crossing != nil || p.again != 0 {
		t.Fatal("Clear() left stale transition/preload state")
	}
}

type failingDecoder struct {
	reads int
	err   error
}

func (d *failingDecoder) SampleRate() int         { return 8000 }
func (d *failingDecoder) Channels() int           { return 2 }
func (d *failingDecoder) Len() int64              { return 80000 }
func (d *failingDecoder) SetPosition(int64) error { return nil }
func (d *failingDecoder) Read(dst []float32) (int, error) {
	d.reads++
	if d.reads == 1 {
		for i := range dst {
			dst[i] = 0.2
		}
		return len(dst), nil
	}
	return 0, d.err
}

func TestMeasureWaveStopsEarlyOnErrorOrCancel(t *testing.T) {
	w := &waveform{}
	measureWave(context.Background(), &failingDecoder{err: errors.New("net fail")}, 10000, w)
	if w.filled == WaveBuckets {
		t.Fatal("measureWave filled all buckets despite read error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w2 := &waveform{}
	measureWave(ctx, &failingDecoder{err: io.EOF}, 10000, w2)
	if w2.filled == WaveBuckets {
		t.Fatal("measureWave filled all buckets despite cancelled context")
	}
}

func TestDeckJoinReturnsActualFromAndTailSoftClipRefCount(t *testing.T) {
	d := newDeck(&onesDecoder{n: 1000})
	buf := make([]float32, 2*300)
	d.Read(buf)
	if got := d.join(deckMix{from: 100, n: 200, gain: powerOut, speed: 1}); got != 300 {
		t.Fatalf("deck.join shifted from = %d, want 300", got)
	}

	// Verify activeTails refcount and nil-dl tail.close() safety.
	softClipMu.Lock()
	base := activeTails
	softClipMu.Unlock()
	t1 := &tail{out: audio.NewPlayer(&onesDecoder{n: 100}), clipping: true}
	t2 := &tail{out: audio.NewPlayer(&onesDecoder{n: 100}), clipping: true}
	retainTailClip()
	retainTailClip()
	t1.close()
	softClipMu.Lock()
	mid := activeTails
	softClipMu.Unlock()
	if mid != base+1 {
		t.Fatalf("after closing first of two tails, activeTails = %d, want %d", mid, base+1)
	}
	t2.close()
	softClipMu.Lock()
	after := activeTails
	softClipMu.Unlock()
	if after != base {
		t.Fatalf("after closing second tail, activeTails = %d, want %d", after, base)
	}
}

func TestStemsEqualPowerFallAndMissingFileFallback(t *testing.T) {
	for _, u := range []float64{0, 0.1, 0.25, 0.5, 0.75, 0.9, 1} {
		r := rise(2, 6, 2+4*u)
		f := fall(2, 6, 2+4*u)
		power := r*r + f*f
		if math.Abs(power-1) > 1e-12 {
			t.Fatalf("u=%v: rise^2+fall^2 = %v, want 1", u, power)
		}
	}

	l := newStemLayer(&onesDecoder{n: 100})
	missing := &stemPlan{w: &stemWindow{Stems: automix.Stems{Path: filepath.Join(t.TempDir(), "missing.stems")}}}
	if err := l.use(missing); err == nil {
		t.Fatal("expected error from stemLayer.use on missing file")
	}
}

func TestShareUsesQueueIdentity(t *testing.T) {
	p := NewIsolated(func(fn func()) { fn() })
	t1 := model.Track{LocalPath: "/a.flac"}
	t2 := model.Track{LocalPath: "/b.flac"}
	p.track = &t1
	p.queue, p.order, p.at = []model.Track{t1}, []int{0}, 0
	before := p.choice
	p.Share([]model.Track{t2}, nil, ModeOrder, 0, 0, false)
	if p.choice == before {
		t.Fatal("Share treated two distinct local tracks (ID 0) as the same track")
	}
	p.stopClose(true)
}

func TestLoudKeyCustomSourceAndConcurrentSave(t *testing.T) {
	key := loudKey(model.Track{SourceID: "my-src", SourceKey: "track-42"}, "")
	if key != "smy-src|track-42" {
		t.Fatalf("loudKey custom = %q, want %q", key, "smy-src|track-42")
	}
	path := filepath.Join(t.TempDir(), "loud.json")
	l := OpenLoudness(path)
	l.put(key, loudness{Gain: -6, Peak: 0.9})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l.save()
		}()
	}
	wg.Wait()
	reloaded := OpenLoudness(path)
	if v, ok := reloaded.get(key); !ok || v.Gain != -6 {
		t.Fatalf("reloaded custom loudness = (%+v, %v)", v, ok)
	}
}

func TestP2GuardsAndOptimizations(t *testing.T) {
	// Spectrum & Analyzer at low/invalid sample rates.
	for _, rate := range []int{0, -1, 8000, 11025, 44100} {
		sp := newSpectrum(rate, 0)
		for i, e := range sp.edges {
			if e < 1 || e > fftSize/2 {
				t.Fatalf("spectrum rate %d edge[%d]=%d out of [1,%d]", rate, i, e, fftSize/2)
			}
		}
		sp.acc = make([]float32, fftSize)
		sp.analyze(0)

		an := newAnalyzer(rate)
		for i, e := range an.edges {
			if e < 1 || e > fftSize/2 {
				t.Fatalf("analyzer rate %d edge[%d]=%d out of [1,%d]", rate, i, e, fftSize/2)
			}
		}
		an.analyze(0, make([]float32, fftSize), make([]float32, fftSize), &sp.window)
	}

	// Spatial 8D orbitPeriod clamping + smooth zero crossing.
	if orbitPeriod(-5) != 16 || orbitPeriod(0) != 16 || orbitPeriod(1) != 4 || orbitPeriod(5) != 4 || orbitPeriod(math.NaN()) != 16 {
		t.Fatalf("orbitPeriod clamping broken")
	}
	o := newOrbit(44100)
	var prevL, prevR float64
	maxStep := 0.0
	for i := range 44100 * 5 {
		v := 0.5 * math.Sin(2*math.Pi*220*float64(i)/44100)
		l, r := o.run(v, v, 1)
		if i > 100 {
			maxStep = max(maxStep, math.Abs(l-prevL), math.Abs(r-prevR))
		}
		prevL, prevR = l, r
	}
	if maxStep > 0.15 {
		t.Fatalf("8D orbit discontinuity detected: max sample step = %v", maxStep)
	}

	// shaper.SetPosition resets effects in-place without reallocating.
	var fx atomic.Pointer[Effects]
	fx.Store(&Effects{On: true, Room: "hall", Spatial: Spatial8D, Orbit: 0.5})
	sh := newShaper(&tone{hz: 440, rate: 44100, frames: 44100}, &fx, nil)
	buf := make([]float32, 2048)
	sh.Read(buf)
	roomPtr, orbitPtr := sh.room, sh.orbit
	if err := sh.SetPosition(0); err != nil {
		t.Fatal(err)
	}
	if sh.room != roomPtr || sh.orbit != orbitPtr {
		t.Fatal("shaper.SetPosition reallocated reverb/orbit instead of resetting in-place")
	}

	// mp3toc: vbriTOC rejects scale==0 or per==0.
	h := make([]byte, 30)
	copy(h[0:4], "VBRI")
	binary.BigEndian.PutUint32(h[14:18], 100)
	binary.BigEndian.PutUint16(h[18:20], 1)
	binary.BigEndian.PutUint16(h[20:22], 0) // scale=0
	binary.BigEndian.PutUint16(h[22:24], 2)
	binary.BigEndian.PutUint16(h[24:26], 10)
	if vbriTOC(h, 0) != nil {
		t.Fatal("vbriTOC accepted scale==0")
	}
	binary.BigEndian.PutUint16(h[20:22], 1)
	binary.BigEndian.PutUint16(h[24:26], 0) // per=0
	if vbriTOC(h, 0) != nil {
		t.Fatal("vbriTOC accepted per==0")
	}

	// newLoudMeter invalid args do not panic.
	lm := newLoudMeter(0, 0)
	lm.feed([]float32{0.1, 0.2, 0.3, 0.4})

	// foldRatio, grid.phase, beatPeriod boundary guards.
	for _, r := range []float64{0, -1, math.Inf(1), math.Inf(-1), math.NaN()} {
		if got := foldRatio(r); got != 1 {
			t.Fatalf("foldRatio(%v) = %v, want 1", r, got)
		}
	}
	if got := (grid{offset: time.Second, period: 0}).phase(500 * time.Millisecond); got != 0 {
		t.Fatalf("zero-period grid.phase = %v", got)
	}
	if p, _, _ := beatPeriod([]float64{1, 1, 1, 1, 1, 1, 1, 1, 1}); p != 0 {
		t.Fatalf("duplicate beats returned period %v", p)
	}

	// SessionWriter RemoveSession removes file even when lastSession == "".
	sessPath := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(sessPath, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var sw SessionWriter
	sw.Enqueue(SessionWriteJob{RemoveSession: true, SessionPath: sessPath})
	sw.Wait()
	if _, err := os.Stat(sessPath); !os.IsNotExist(err) {
		t.Fatalf("RemoveSession blocked when lastSession == \"\": stat err=%v", err)
	}

	// fader.fade synchronous return when d<=0 or from==to.
	var fd fader
	fd.attach(nil, 1)
	called := false
	fd.fade(1, time.Second, func() { called = true })
	if !called {
		t.Fatal("fader.fade(from==to) did not invoke done synchronously")
	}
	called = false
	fd.fade(0, 0, func() { called = true })
	if !called {
		t.Fatal("fader.fade(d==0) did not invoke done synchronously")
	}
}
