package player

import (
	"math"
	"sync/atomic"
	"testing"
)

// spoiled is a tone with samples that are no numbers near its start, as a
// damaged float file holds.
type spoiled struct{ tone }

func (s *spoiled) Read(dst []float32) (int, error) {
	first := s.at == 0
	n, err := s.tone.Read(dst)
	if first && n >= 8 {
		dst[2], dst[5] = float32(math.NaN()), float32(math.Inf(1))
	}
	return n, err
}

func TestEffectsRecoverFromNonFiniteSamples(t *testing.T) {
	for _, e := range []Effects{
		{On: true, Bass: 1, Loudness: 1, Depth: 1, Room: "hall"},
		{On: true, Treble: 1, Spatial: Spatial8D},
		{On: true, Vocal: 1, Spatial: Spatial360},
	} {
		var fx atomic.Pointer[Effects]
		fx.Store(&e)
		s := newShaper(&spoiled{tone{hz: 440, rate: 44100, frames: 44100}}, &fx, nil)
		buf := make([]float32, 4096)
		var loud float64
		for {
			n, err := s.Read(buf)
			for _, v := range buf[:n] {
				if x := float64(v); math.IsNaN(x) || math.IsInf(x, 0) {
					t.Fatalf("%+v: non-finite output", e)
				}
			}
			if n > 0 {
				loud = 0
				for _, v := range buf[:n] {
					loud = max(loud, math.Abs(float64(v)))
				}
			}
			if err != nil {
				break
			}
		}
		if loud < 0.01 {
			t.Fatalf("%+v: silent after a bad sample", e)
		}
	}
}
