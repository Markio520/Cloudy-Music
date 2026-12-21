package beat

import (
	"math"
	"testing"
)

func TestDetectorLowRateAndBitmaskWrap(t *testing.T) {
	for _, rate := range []int{0, -1, 8000, 11025, 44100} {
		d := newDetector(rate)
		if d.size&(d.size-1) != 0 {
			t.Fatalf("rate %d: detector size %d is not power of two", rate, d.size)
		}
		frames := make([]float32, 2*d.size*6)
		for i := 0; i < len(frames); i += 2 {
			v := float32(0.5 * math.Sin(2*math.Pi*200*float64(i/2)/float64(d.rate)))
			frames[i], frames[i+1] = v, v
		}
		cols := 0
		d.write(frames, func(all, bass float32) {
			if math.IsNaN(float64(all)) || math.IsNaN(float64(bass)) {
				t.Fatalf("rate %d: NaN onset", rate)
			}
			cols++
		})
		if cols == 0 {
			t.Fatalf("rate %d: expected columns", rate)
		}
	}
}

func TestSpreadWeightsAndLoudDecay(t *testing.T) {
	in := []float32{0, 0, 1, 0, 0}
	out := spread(in)
	if len(out) != len(in) || out[2] <= out[1] || out[1] <= out[0] {
		t.Fatalf("unexpected spread output: %v", out)
	}
	l := NewLive(44100)
	if !(l.loudDecay > 0 && l.loudDecay < 1) {
		t.Fatalf("expected precomputed loudDecay in (0,1), got %v", l.loudDecay)
	}
}
