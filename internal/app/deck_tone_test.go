package app

import (
	"image"
	"image/color"
	"testing"
)

// A picture with clear parts is as clear on the whole as they are, its
// color that of its painted parts.
func TestMeanColorKeepsClearness(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 16 {
			img.Set(x, y, color.RGBA{200, 40, 60, 255})
		}
	}
	m := meanColor(img)
	if a := float32(m.A) / 255; a < 0.45 || a > 0.55 {
		t.Errorf("alpha %.2f, want half", a)
	}
	if m.R < 190 || m.G > 50 {
		t.Errorf("color %v, want the painted red", m)
	}
	if meanColor(image.NewRGBA(image.Rect(0, 0, 8, 8))).A != 0 {
		t.Error("a clear picture has a color")
	}
}
