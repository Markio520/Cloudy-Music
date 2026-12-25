package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"

	"golang.org/x/image/draw"

	"github.com/Markio520/Cloudy-Music/internal/cloudmark"
)

// The Android icon is the same drawing as vectors, so nothing is scaled: an adaptive icon (a 108 grid of
// which the launcher shows the middle 72, whatever its mask) and the square art the app shows itself.
const (
	androidRes  = "mobile/android/app/src/main/res/"
	androidNote = "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<!-- 由 icon/android.go 按 internal/cloudmark 生成，不手改：go run ./icon -->\n"
	fullSquare  = "M0,0h%[1]gv%[1]gh-%[1]gz"
)

func androidIcons() {
	// The tile fills the 72 of 108 every launcher shows; the C keeps its place in it, inside the safe 66.
	adaptive := cloudmark.Place{Scale: 72 / cloudmark.TileW, OffX: 18 - cloudmark.TileX*72/cloudmark.TileW, OffY: 18 - cloudmark.TileX*72/cloudmark.TileW}
	l := cloudmark.Gradient
	saveXML("drawable/ic_launcher_background.xml", vectorXML(108, tilePath(l, 108, adaptive)))
	saveXML("drawable/ic_launcher_foreground.xml", vectorXML(108, markPath(l.Mark, adaptive)))
	saveXML("drawable/ic_launcher_monochrome.xml", vectorXML(108, markPath([]string{"#000000"}, adaptive)))
	saveXML("mipmap-anydpi-v26/ic_launcher.xml", adaptiveXML("@drawable/ic_launcher_background", "@drawable/ic_launcher_foreground"))

	// The other icons 设置 offers, the same as the desktop's. The monochrome layer is shared.
	for name, l := range map[string]cloudmark.Look{"gradient_dark": cloudmark.GradientDark, "solid": cloudmark.Solid, "solid_dark": cloudmark.SolidDark} {
		saveXML("drawable/ic_launcher_"+name+"_background.xml", vectorXML(108, tilePath(l, 108, adaptive)))
		saveXML("drawable/ic_launcher_"+name+"_foreground.xml", vectorXML(108, markPath(l.Mark, adaptive)))
		saveXML("mipmap-anydpi-v26/ic_launcher_"+name+".xml", adaptiveXML("@drawable/ic_launcher_"+name+"_background", "@drawable/ic_launcher_"+name+"_foreground"))
	}
	androidCat()

	bleed := 96 / cloudmark.TileW
	art := cloudmark.Place{Scale: bleed, OffX: -cloudmark.TileX * bleed, OffY: -cloudmark.TileX * bleed}
	for name, l := range map[string]cloudmark.Look{"light": cloudmark.Gradient, "dark": cloudmark.GradientDark} {
		saveXML("drawable/ic_cloudy_brand_"+name+".xml", vectorXML(96, tilePath(l, 96, art)+markPath(l.Mark, art)))
	}
}

func adaptiveXML(background, foreground string) string {
	return fmt.Sprintf(`<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="%s" />
    <foreground android:drawable="%s" />
    <monochrome android:drawable="@drawable/ic_launcher_monochrome" />
</adaptive-icon>
`, background, foreground)
}

// androidCat places the cat's picture, a rounded tile with a margin, so that the tile covers the 72 of 108
// every launcher shows; its own colour fills the rest.
func androidCat() {
	f, err := os.Open("internal/app/brand/icon-cat.png")
	must(err)
	defer f.Close()
	src, err := png.Decode(f)
	must(err)
	// The opaque part of the picture.
	b := src.Bounds()
	tile := image.Rectangle{Min: b.Max, Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a > 0x8000 {
				tile = image.Rectangle{Min: image.Pt(min(tile.Min.X, x), min(tile.Min.Y, y)), Max: image.Pt(max(tile.Max.X, x+1), max(tile.Max.Y, y+1))}
			}
		}
	}
	const size, shown = 432, 288
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(out, image.Rect((size-shown)/2, (size-shown)/2, (size+shown)/2, (size+shown)/2), src, tile, draw.Over, nil)
	w, err := os.Create(androidRes + "drawable-nodpi/ic_launcher_cat_foreground.png")
	must(err)
	defer w.Close()
	must(png.Encode(w, out))
	// The tile's colour above the cat, where nothing is drawn on it.
	r, g, bl, _ := src.At(tile.Min.X+tile.Dx()/5, tile.Min.Y+tile.Dy()/6).RGBA()
	saveXML("drawable/ic_launcher_cat_background.xml", vectorXML(108,
		fmt.Sprintf("    <path android:pathData=\"M0,0h108v108h-108z\" android:fillColor=\"#%02x%02x%02x\" />\n", r>>8, g>>8, bl>>8)))
	saveXML("mipmap-anydpi-v26/ic_launcher_cat.xml", adaptiveXML("@drawable/ic_launcher_cat_background", "@drawable/ic_launcher_cat_foreground"))
}

func saveXML(name, body string) {
	must(os.WriteFile(androidRes+name, []byte(androidNote+body), 0o644))
	fmt.Println(androidRes + name)
}

func vectorXML(size float64, paths string) string {
	return fmt.Sprintf(`<vector xmlns:android="http://schemas.android.com/apk/res/android"
    xmlns:aapt="http://schemas.android.com/aapt"
    android:width="%[1]gdp"
    android:height="%[1]gdp"
    android:viewportWidth="%[1]g"
    android:viewportHeight="%[1]g">
%[2]s</vector>
`, size, paths)
}

func tilePath(l cloudmark.Look, size float64, at cloudmark.Place) string {
	return pathXML(fmt.Sprintf(fullSquare, size), l.Tile, cloudmark.TileX, cloudmark.TileX, cloudmark.TileW, at)
}

func markPath(colours []string, at cloudmark.Place) string {
	return pathXML(pathData(cloudmark.Mark(), at), colours, cloudmark.CX-cloudmark.R, cloudmark.CY-cloudmark.R, 2*cloudmark.R, at)
}

// pathXML fills data with one colour, or with the looks' gradient (cloudmark.GradientAt) over the box.
func pathXML(data string, colours []string, x, y, w float64, at cloudmark.Place) string {
	if len(colours) == 1 {
		return fmt.Sprintf("    <path android:pathData=\"%s\" android:fillColor=\"%s\" />\n", data, colours[0])
	}
	return fmt.Sprintf(`    <path android:pathData="%s">
        <aapt:attr name="android:fillColor">
            <gradient
                android:type="linear"
                android:startX="%.3f"
                android:startY="%.3f"
                android:endX="%.3f"
                android:endY="%.3f"
                android:startColor="%s"
                android:endColor="%s" />
        </aapt:attr>
    </path>
`, data, x*at.Scale+at.OffX, y*at.Scale+at.OffY, (x+.55*w)*at.Scale+at.OffX, (y+w)*at.Scale+at.OffY, colours[0], colours[1])
}

func pathData(o cloudmark.Outline, at cloudmark.Place) string {
	var b strings.Builder
	pt := func(p cloudmark.Pt) string {
		return fmt.Sprintf("%.3f,%.3f", p.X*at.Scale+at.OffX, p.Y*at.Scale+at.OffY)
	}
	b.WriteString("M" + pt(o.Start))
	for _, s := range o.Segs {
		if s.Line {
			b.WriteString("L" + pt(s.P[2]))
		} else {
			b.WriteString("C" + pt(s.P[0]) + " " + pt(s.P[1]) + " " + pt(s.P[2]))
		}
	}
	return b.String() + "Z"
}
