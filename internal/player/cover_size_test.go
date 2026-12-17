package player

import (
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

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
