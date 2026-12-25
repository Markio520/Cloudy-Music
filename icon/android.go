package main

import (
	"fmt"
	"os"
	"strings"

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
	saveXML("mipmap-anydpi-v26/ic_launcher.xml", `<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@drawable/ic_launcher_background" />
    <foreground android:drawable="@drawable/ic_launcher_foreground" />
    <monochrome android:drawable="@drawable/ic_launcher_monochrome" />
</adaptive-icon>
`)

	bleed := 96 / cloudmark.TileW
	art := cloudmark.Place{Scale: bleed, OffX: -cloudmark.TileX * bleed, OffY: -cloudmark.TileX * bleed}
	for name, l := range map[string]cloudmark.Look{"light": cloudmark.Gradient, "dark": cloudmark.GradientDark} {
		saveXML("drawable/ic_cloudy_brand_"+name+".xml", vectorXML(96, tilePath(l, 96, art)+markPath(l.Mark, art)))
	}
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
