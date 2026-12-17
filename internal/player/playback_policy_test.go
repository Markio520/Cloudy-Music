package player

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Sidecar lyrics on the listener's machine supersede stale catalogue text.
func TestPolicyLocalLyrics(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("[00:00]local"), 0600); err != nil {
		t.Fatal(err)
	}
	song := model.Track{LocalPath: filepath.Join(dir, "song.wav"), CustomLyrics: "[00:00]remote"}
	p := Player{Independent: true}
	load := p.startLyrics(song)
	<-load.done
	if len(load.lines) != 1 || load.lines[0].Text != "local" {
		t.Fatalf("lyrics=%v", load.lines)
	}
}

// Check decoding, seek and EOF independently of opening a container.
func TestPolicyDecodeAndSeek(t *testing.T) {
	for _, name := range []string{"seek.flac", "seek.mp3", "sine.m4a", "sine.aac", "tone.wav"} {
		t.Run(name, func(t *testing.T) {
			data := wavFile(2, 16, false, false, 48000)
			if name != "tone.wav" {
				var err error
				data, err = os.ReadFile(filepath.Join("testdata", name))
				if err != nil {
					t.Fatal(err)
				}
			}
			dl := downloaded(data)
			defer dl.Close()
			info, s, err := openSourceAudio(dl, 0, 1)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			t.Log(info.SourceQuality, s.Len(), s.SampleRate())
			if a, ok := s.(interface{ aacBitrate() (int, bool) }); ok {
				t.Log(a.aacBitrate())
			}
			var buf [512]float32
			if n, err := s.Read(buf[:]); err != nil || n < s.Channels() {
				t.Fatal("first", n, err)
			}
			if err := s.SetPosition(s.Len() / 2); err != nil {
				t.Fatal("seek", err)
			}
			if n, err := s.Read(buf[:]); err != nil || n < s.Channels() {
				t.Fatal("read after seek", n, err)
			}
			if err := s.SetPosition(0); err != nil {
				t.Fatal("rewind", err)
			}
			if frames, err := decodeSource(t.Context(), s); err != nil {
				t.Fatal("EOF", frames, err)
			} else {
				t.Log("decoded frames", frames)
			}
		})
	}
}

// MP3 and AAC thresholds apply to actual codecs independently of advertised format.
func TestPolicyThresholds(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mp3, aac int
		want     bool
	}{
		{"seek.mp3", 128, 256, true}, {"seek.mp3", 192, 1, false}, {"seek.mp3", 0, 1, false},
		{"sine.m4a", 320, 1, true}, {"sine.m4a", 1, 256, false}, {"sine.aac", 1, 256, false}, {"sine.m4a", 0, 1, false},
		{"seek.flac", 0, 256, true}, {"sine-alac.m4a", 1, 1, false},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", tc.name))
		if err != nil {
			t.Fatal(err)
		}
		dl := downloaded(data)
		_, s, err := openCandidate(dl, 0, customsource.Result{Format: "flac", MinKbps: tc.mp3, MinAACKbps: tc.aac})
		if s != nil {
			s.Close()
		} else {
			dl.Close()
		}
		if (err == nil) != tc.want {
			t.Errorf("%s MP3=%d AAC=%d err=%v", tc.name, tc.mp3, tc.aac, err)
		}
	}
}

// An unindexed stream with no Content-Length cannot substantiate a minimum bitrate.
func TestPolicyUnknownRate(t *testing.T) {
	frame := make([]byte, 960)
	copy(frame, []byte{0xff, 0xfb, 0xe4, 0})
	for _, tc := range []struct {
		min          int
		reject, want bool
	}{{1, false, true}, {1, true, false}, {192, false, false}} {
		dl := downloaded(bytes.Repeat(frame, 125))
		dl.size = 0
		_, s, err := openCandidate(dl, 3000, customsource.Result{MinKbps: tc.min, RejectUnknown: tc.reject})
		if s != nil {
			s.Close()
		} else {
			dl.Close()
		}
		if (err == nil) != tc.want {
			t.Errorf("min=%d reject=%t err=%v", tc.min, tc.reject, err)
		}
	}
}
