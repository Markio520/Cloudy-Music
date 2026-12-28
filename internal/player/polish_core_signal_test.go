package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestPolishCorePlaylistResumeBounds(t *testing.T) {
	tracks := []model.Track{{ID: 1}, {ID: 2, Duration: (26 * time.Hour).Milliseconds()}, {ID: 3}}
	for _, ms := range []int64{-1, math.MaxInt64, math.MaxInt64/int64(time.Millisecond) + 1} {
		if i, at, ok := SpotIn(tracks, ListSpot{Song: 2, At: ms}); ok {
			t.Errorf("invalid playlist position %d offered resume at %d, %v", ms, i, at)
		}
	}
	want := 25*time.Hour + 123*time.Millisecond
	if i, at, ok := SpotIn(tracks, ListSpot{Song: 2, At: want.Milliseconds()}); !ok || i != 1 || at != want {
		t.Fatalf("valid long position: %d, %v, %t", i, at, ok)
	}
}

func TestPolishCoreEnvelopeWindow(t *testing.T) {
	// A transient immediately after the requested window cannot affect its
	// silence decision or consume audio needed by the next analysis step.
	s := &shapedDecoder{n: 200000, level: func(at float64) float64 {
		if at >= startWindow.Seconds() {
			return .5
		}
		return 0
	}}
	env, n, err := readEnvelope(context.Background(), s, startWindow, nil)
	_, audible := env.before(silentDB)
	want := int64(startWindow.Seconds() * float64(s.SampleRate()))
	if err != nil || audible || n != want || s.pos != want || len(env) != int(startWindow/envStep) {
		t.Fatalf("frames=%d want=%d consumed=%d steps=%d audible=%t err=%v", n, want, s.pos, len(env), audible, err)
	}
	for _, rate := range []int{44100, 48000, 96000} {
		stereo := &sine{rate: rate, freq: 1000, amp: .5, frames: int64(rate)}
		env, n, err = readEnvelope(context.Background(), stereo, 150*time.Millisecond, nil)
		if err != nil || n != int64(rate)*15/100 || len(env) != 3 || stereo.at != n {
			t.Errorf("%dHz frames=%d consumed=%d steps=%d err=%v", rate, n, stereo.at, len(env), err)
		}
	}
}

func TestPolishCoreCorruptFloatRecovery(t *testing.T) {
	for _, bits := range []int{32, 64} {
		wav := wavFile(2, bits, true, false, 8000)
		data := wav[bytes.Index(wav, []byte("data"))+8:]
		for i, v := range []float64{math.NaN(), 0.25, math.Inf(1), -0.5, math.Inf(-1), 1.25, math.MaxFloat64, 0.125} {
			if bits == 32 {
				binary.LittleEndian.PutUint32(data[i*4:], math.Float32bits(float32(v)))
			} else {
				binary.LittleEndian.PutUint64(data[i*8:], math.Float64bits(v))
			}
		}
		s := openWAVFile(t, wav)
		dst := make([]float32, 8)
		n, err := s.Read(dst)
		if err != nil || n != 8 || !slices.Equal(dst, []float32{0, .25, 0, -.5, 0, 1.25, 0, .125}) {
			t.Errorf("float%d: n=%d err=%v samples=%v", bits, n, err, dst)
		}
		if err := s.SetPosition(s.Len() - 1); err != nil {
			t.Fatal(err)
		}
		if n, err = s.Read(dst); n != 2 || err != nil {
			t.Fatalf("last frame: %d %v", n, err)
		}
		if n, err = s.Read(dst); n != 0 || err != io.EOF {
			t.Fatalf("past end: %d %v", n, err)
		}
		if _, err := decodeSource(t.Context(), openWAVFile(t, wav)); err == nil {
			t.Errorf("strict source validation accepted corrupt float%d PCM", bits)
		}
	}
}

func TestPolishCoreLongSeekAndEnvelopes(t *testing.T) {
	const rate = 192000
	const frames = int64(24 * 60 * 60 * rate)
	s := wavStream{dl: &download{}, wavFormat: wavFormat{rate: rate, start: 80, align: 8}, frames: frames}
	for _, at := range []int64{-1, 1, frames - 1, frames + 1, 0} {
		if err := s.SetPosition(at); err != nil {
			t.Fatal(err)
		}
		if s.input.pos != 80+8*min(frames, max(at, 0)) {
			t.Fatal("incorrect PCM byte offset", at, s.input.pos)
		}
	}
	start := time.Unix(1, 0)
	f := fader{from: 0, to: 1, start: start, dur: fadeIn, gainFrom: .5, gain: 1, gainStart: start, gainDur: fadeIn}
	out, in := joinOut(.3), joinIn(.3)
	var peakError, last float64
	for i := range 101 {
		u := float64(i) / 100
		at := start.Add(fadeIn * time.Duration(i) / 100)
		v := f.level(at) * f.gainAt(at)
		if !(v >= last && v <= 1) || i == 50 && math.Abs(v-.375) > 1e-12 {
			t.Fatal("fade-in", i, v)
		}
		last = v
		peakError = max(peakError, math.Abs(out(u)*out(u)+in(u)*in(u)-1))
	}
	if last != 1 || !(peakError < 1e-12) {
		t.Fatal(last, peakError)
	}
	f.from, f.to, f.dur = 1, 0, fadeOut
	if f.level(start) != 1 || math.Abs(f.level(start.Add(fadeOut/2))-.5) > 1e-12 || f.level(start.Add(fadeOut)) != 0 {
		t.Fatal("fade-out")
	}
	t.Logf("24h/192kHz last frame byte offset=%d, max equal-power error=%.3g", 80+8*(frames-1), peakError)
}
