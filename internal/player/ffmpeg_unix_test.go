//go:build (linux && !android) || (darwin && !ios)

package player

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestFFmpegADTSFrameCount(t *testing.T) {
	if p, _ := systemAudioTools(); p == "" {
		t.Skip("optional system FFmpeg tools unavailable")
	}
	data, err := os.ReadFile("testdata/sine.aac")
	if err != nil {
		t.Fatal(err)
	}
	dl := downloaded(bytes.Repeat(data, 5))
	defer dl.Close()
	s, err := openStream(dl, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	n, err := decodeSource(t.Context(), s)
	if err != nil || n != s.Len() {
		t.Fatalf("decoded %d, declared %d, err %v", n, s.Len(), err)
	}
}

func TestFFmpegInputBoundary(t *testing.T) {
	for _, format := range []string{"AAC", "AAC (M4A)", "WMA"} {
		args := ffInput(format)
		i := slices.Index(args, "-protocol_whitelist")
		if i < 0 || args[i+1] != "cache,pipe" || args[len(args)-1] != "cache:pipe:0" {
			t.Fatalf("unsafe input options %v", args)
		}
	}
	if ffInput("https://example.invalid") != nil || ffInput("concat") != nil {
		t.Fatal("arbitrary demuxer accepted")
	}
	dl := downloaded(nil)
	defer dl.Close()
	dl.size = ffInputLimit + 1
	if _, err := openFFmpeg(dl, "AAC", "", ""); !unplayable(err) {
		t.Fatalf("oversize input: %v", err)
	}
}

func TestFFmpegCancelIncompleteInput(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	dl := downloaded([]byte("partial"))
	dl.done, dl.base = false, ctx
	defer dl.Close()
	done := make(chan error, 1)
	go func() {
		_, err := openFFmpeg(dl, "AAC", "", "")
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("decoder blocked waiting for data after cancellation")
	}
}

func TestFFmpegDecodeSeekAndRelease(t *testing.T) {
	if p, _ := systemAudioTools(); p == "" {
		t.Skip("optional system FFmpeg tools unavailable")
	}
	for _, name := range []string{"sine.m4a", "sine.aac", "sine-alac.m4a"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			dl := downloaded(data)
			defer dl.Close()
			main, err := openStream(dl, 2000)
			if err != nil {
				t.Fatal(err)
			}
			defer main.Close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			view, err := openSharedContext(ctx, dl, 2000)
			if err != nil {
				t.Fatal(err)
			}
			defer view.Close()
			s := view.(*ffStream)
			if _, aac := s.aacBitrate(); aac != (name != "sine-alac.m4a") {
				t.Fatal("codec mismatch")
			}
			var block [512]float32
			for _, pos := range []int64{0, s.Len() / 2, 1000} {
				if err := s.SetPosition(pos); err != nil {
					t.Fatal(err)
				}
				if n, err := s.Read(block[:]); n != len(block) || err != nil {
					t.Fatalf("seek %d: %d, %v", pos, n, err)
				}
				peak := 0.0
				for _, x := range block {
					peak = max(peak, math.Abs(float64(x)))
				}
				if !(peak > 0 && peak <= 1.5) {
					t.Fatalf("invalid samples: peak %v", peak)
				}
			}
			cancel()
			if err := s.SetPosition(0); !errors.Is(err, context.Canceled) {
				t.Fatalf("reopened canceled view: %v", err)
			}
			s.Close()
			s.Close()
			if s.cmd != nil || len(ffSlots) != 1 {
				t.Fatal("decoder retained after close")
			}
			frames, err := decodeSource(t.Context(), main)
			if err != nil || frames < 85000 || frames > 92000 {
				t.Fatalf("main playback: %d frames, %v", frames, err)
			}
			t.Logf("%d Hz, %d frames, declared %d", main.SampleRate(), frames, main.Len())
			if n, err := main.Read(block[:]); n != 0 || err != io.EOF {
				t.Fatal("unexpected restart after EOF", n, err)
			}
			main.Close()
			if len(ffSlots) != 0 {
				t.Fatal("decode slot leak")
			}
		})
	}
}
