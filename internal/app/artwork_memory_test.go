package app

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"sync"
	"testing"
)

func largeArtFixture(t testing.TB) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewYCbCr(image.Rect(0, 0, 3000, 3000), image.YCbCrSubsampleRatio420), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func BenchmarkLargeCoverBatch(b *testing.B) {
	data := largeArtFixture(b)
	for _, n := range []int{128, 512} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				var wg sync.WaitGroup
				for range 4 {
					wg.Go(func() {
						art, err := artOf(data, fmt.Sprintf("cover.jpg\x00px=%d", n), false)
						if err != nil {
							b.Error(err)
							return
						}
						if w, h := art.bmp.Size(); w != n || h != n {
							b.Errorf("got %dx%d", w, h)
						}
					})
				}
				wg.Wait()
			}
		})
	}
}

func TestLargeArtworkBound(t *testing.T) {
	data := largeArtFixture(t)
	marker := bytes.Index(data, []byte{0xff, 0xc0})
	if marker < 0 {
		t.Fatal("missing SOF")
	}
	// Exercise only header validation at the upper bound.
	for _, test := range []struct {
		height byte
		valid  bool
	}{{32, true}, {33, false}} {
		copy(data[marker+5:], []byte{test.height, 0, 32, 0})
		release, err := reserveArtwork(data, 0)
		if err == nil {
			release()
		}
		if (err == nil) != test.valid {
			t.Fatal("unexpected pixel guard result", err)
		}
	}
	if _, err := artOf(data, "cover.jpg\x00px=128", false); err == nil {
		t.Fatal("accepted oversized image")
	}
}
