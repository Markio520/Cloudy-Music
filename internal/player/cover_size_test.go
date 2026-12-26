package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func mediaCoverFixture(t *testing.T) (model.Track, []byte) {
	t.Helper()
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2400, 1200))); err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 32)
	binary.BigEndian.PutUint32(block, 3)
	binary.BigEndian.PutUint32(block[28:], uint32(pic.Len()))
	block = append(block, pic.Bytes()...)
	data := []byte{'f', 'L', 'a', 'C', 0x86, byte(len(block) >> 16), byte(len(block) >> 8), byte(len(block))}
	tr := model.Track{LocalPath: filepath.Join(t.TempDir(), "封面 #1.flac")}
	if err := os.WriteFile(tr.LocalPath, append(data, block...), 0600); err != nil {
		t.Fatal(err)
	}
	return tr, pic.Bytes()
}

func TestMediaCoverLocalSizes(t *testing.T) {
	defer CoverSize.Store(CoverSize.Load())
	tr, original := mediaCoverFixture(t)
	p := &Player{Independent: true}
	for _, n := range []int32{600, 1080, 0} {
		CoverSize.Store(n)
		b, err := p.trackCover(t.Context(), tr)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			if !bytes.Equal(b, original) {
				t.Error("original changed")
			}
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != int(n) || cfg.Height != int(n)/2 {
			t.Errorf("size %d: %dx%d, %v", n, cfg.Width, cfg.Height, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.trackCover(ctx, tr); err != context.Canceled {
		t.Errorf("canceled cover: %v", err)
	}
}

func TestMediaCoverIgnoresOlderRefresh(t *testing.T) {
	defer CoverSize.Store(CoverSize.Load())
	tr, original := mediaCoverFixture(t)
	posted := make(chan func(), 2)
	p := &Player{Independent: true, track: &tr, post: func(f func()) { posted <- f }}
	refresh := func(n int32) func() {
		CoverSize.Store(n)
		p.RefreshCover()
		select {
		case f := <-posted:
			return f
		case <-time.After(5 * time.Second):
			t.Fatal("missing cover result")
			return nil
		}
	}
	old, current := refresh(600), refresh(0)
	current()
	old()
	if !bytes.Equal(p.Cover(), original) {
		t.Fatal("a late thumbnail replaced the requested original")
	}
}

// System media controls request the chosen size for local artwork.
func TestCoverURLFollowsCoverSize(t *testing.T) {
	defer CoverSize.Store(CoverSize.Load())
	path := filepath.Join(t.TempDir(), "cover.jpg")
	tr := model.Track{Album: model.Album{PicURL: path}}
	for _, n := range []int32{600, 1080, 0} {
		CoverSize.Store(n)
		if got, size := cover.LocalSize(coverURL(tr)); got != path || size != int(n) {
			t.Errorf("size %d: got %q, %d", n, got, size)
		}
	}
}

// A signed cover URL must reach the source unchanged, even at original size.
func TestCoverURLPreservesRemoteRequest(t *testing.T) {
	defer CoverSize.Store(CoverSize.Load())
	const raw = "http://127.0.0.1/cover?signature=example&size=1"
	tr := model.Track{Album: model.Album{PicURL: raw}}
	for _, n := range []int32{0, 600, 1080} {
		CoverSize.Store(n)
		if coverURL(tr) != raw {
			t.Errorf("changed request at size %d", n)
		}
	}
}
