package player

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"testing"
	"time"
)

func TestADTSRepeatedRewind(t *testing.T) {
	b, err := os.ReadFile("testdata/sine.aac")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openMFStream(downloaded(b), 2000, "AAC")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	spec := s.spec
	var buf [512]float32
	for i := 0; i < 8; i++ {
		if i == 0 {
			if n, err := s.Read(buf[:]); err != nil || n == 0 {
				t.Fatal("first read", n, err)
			}
		}
		if err := s.SetPosition(s.Len() / 2); err != nil {
			t.Fatal(err)
		}
		if n, err := s.Read(buf[:]); err != nil || n == 0 {
			t.Fatal("middle", n, err)
		}
		old := s.reader
		if err := s.SetPosition(0); err != nil {
			t.Fatal("rewind", err)
		}
		if s.reader == old || s.pos != 0 || s.skip != 0 || s.spec != spec {
			t.Fatal("rewind lost stream state")
		}
		frames, crossings, power := decodeTone(t, s)
		hz := float64(crossings) * float64(s.SampleRate()) / (2 * float64(frames))
		if frames < 80000 || frames > 95000 || math.Abs(hz-440) > 15 || power < 0.001 {
			t.Fatalf("rewind %d decoded %d frames at %.2f Hz, power %v", i, frames, hz, power)
		}
		if n, err := s.Read(buf[:]); n != 0 || err != io.EOF {
			t.Fatal("expected stable EOF", n, err)
		}
	}
}

func TestADTSRewindAfterEOFReleasesCursors(t *testing.T) {
	data, err := os.ReadFile("testdata/sine.aac")
	if err != nil {
		t.Fatal(err)
	}
	dl := downloaded(data)
	s, err := openMFStream(dl, 2000, "AAC")
	if err != nil {
		dl.Close()
		t.Fatal(err)
	}
	defer s.Close()
	first, _, _ := decodeTone(t, s)
	if first < 80000 {
		t.Fatal("incomplete initial stream", first)
	}
	for range 4 {
		if err := s.SetPosition(0); err != nil {
			t.Fatal(err)
		}
		if frames, _, _ := decodeTone(t, s); frames != first {
			t.Fatalf("rewound %d frames, expected %d", frames, first)
		}
	}
	s.Close()
	// A native work queue may finish releasing references after Close.
	// Only count cursors belonging to this test's own download.
	until := time.Now().Add(5 * time.Second)
	for {
		live := 0
		streamsMu.Lock()
		for gs := range streams {
			if gs.dl == dl {
				live++
			}
		}
		streamsMu.Unlock()
		if live == 0 {
			return
		}
		if time.Now().After(until) {
			t.Fatalf("%d native cursors remained after closing the decoder", live)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestADTSRewindPreservesSharedDownload(t *testing.T) {
	b, err := os.ReadFile("testdata/sine.aac")
	if err != nil {
		t.Fatal(err)
	}
	dl := downloaded(b)
	main, err := openStream(dl, 2000)
	if err != nil {
		t.Fatal(err)
	}
	defer main.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	shared, err := openSharedContext(ctx, dl, 2000)
	if err != nil {
		t.Fatal(err)
	}
	defer shared.Close()
	view, _ := shared.source()
	var block [512]float32
	for range 3 {
		if n, err := shared.Read(block[:]); err != nil || n != len(block) {
			t.Fatal("probe", n, err)
		}
		if err := shared.SetPosition(0); err != nil {
			t.Fatal(err)
		}
		if d, spec := shared.source(); d != view || d.parent != dl || spec != nil {
			t.Fatal("rewind lost the background view")
		}
	}
	cancel()
	if err := shared.SetPosition(0); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled view reopened", err)
	}
	shared.Close()
	shared.Close()
	dl.mu.Lock()
	users := dl.users
	dl.mu.Unlock()
	if users != 1 {
		t.Fatal("incorrect download ownership", users)
	}
	if frames, _, _ := decodeTone(t, main); frames < 80000 {
		t.Fatal("shared rewind interrupted main stream", frames)
	}
}

// AAC in an M4A and bare (ADTS), and ALAC in an M4A, play through Media
// Foundation: two seconds of a 440 Hz tone, at its rate, from the start
// and from a second in.
func TestMediaFoundationDecodes(t *testing.T) {
	for _, name := range []string{"sine.m4a", "sine.aac", "sine-alac.m4a"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open("testdata/" + name)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			info, _ := f.Stat()
			s, err := openStream(opened(f, info.Size()), 2000)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.SampleRate() != 44100 {
				t.Fatalf("rate %d", s.SampleRate())
			}
			if n := s.Len(); n < 85000 || n > 92000 {
				t.Errorf("length %d frames, want about 88200", n)
			}
			frames, crossings, power := decodeTone(t, s)
			if frames < 80000 || frames > 95000 {
				t.Errorf("decoded %d frames", frames)
			}
			if hz := float64(crossings) / 2 / (float64(frames) / 44100); math.Abs(hz-440) > 15 {
				t.Errorf("tone at %.0f Hz", hz)
			}
			if power < 0.001 {
				t.Errorf("silent: power %f", power)
			}
			if err := s.SetPosition(44100); err != nil {
				t.Fatal(err)
			}
			rest, _, _ := decodeTone(t, s)
			if rest < 40000 || rest > 48000 {
				t.Errorf("from a second in, %d frames, want about 44100", rest)
			}
		})
	}
}

func TestSharedMediaFoundationLeavesPlaybackOpen(t *testing.T) {
	for _, name := range []string{"sine.m4a", "sine.aac", "sine-alac.m4a"} {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile("testdata/" + name)
			if err != nil {
				t.Fatal(err)
			}
			checkSharedPlayback(t, b, 2000)
		})
	}
}
