package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// BenchmarkLargeCatalogFilterFrame measures rebuilding a 10,000-track local+catalog
// page with an active in-list query and sort order.
func BenchmarkLargeCatalogFilterFrame(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.lib.loaded = true
	tracks := make([]model.Track, 10000)
	for i := range tracks {
		tracks[i] = model.Track{
			ID:        int64(i + 1),
			Name:      fmt.Sprintf("Track %05d Melody", i),
			Artists:   []model.Artist{{Name: fmt.Sprintf("Artist %03d", i%200)}},
			Album:     model.Album{Name: fmt.Sprintf("Album %03d", i%150)},
			Duration:  210000 + int64(i%60)*1000,
			LocalPath: fmt.Sprintf("D:/Music/Track_%05d.flac", i),
		}
	}
	a.lib.tracks = tracks
	a.catalog.filter = "local"
	a.route = route{page: pageHome}
	a.plView = plView{route: a.route, query: "Melody", sort: 1}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.independentContent(c)
	}, 1200, 800)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		tt.Frame()
	}
}

// BenchmarkReadCustomIconMissing measures repeated missing-icon lookups.
func BenchmarkReadCustomIconMissing(b *testing.B) {
	a := newTestApp()
	_, _ = readCustomIcon(a.customIconAt)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = readCustomIcon(a.customIconAt)
	}
}

// BenchmarkSyncAppIcon measures the per-frame icon sync check called inside view().
func BenchmarkSyncAppIcon(b *testing.B) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.IconLook = "custom"
	a.syncAppIcon(false)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		a.syncAppIcon(false)
	}
}

// BenchmarkDownloadedLookup measures checking download status while hovering rows.
func BenchmarkDownloadedLookup(b *testing.B) {
	a := newTestApp()
	a.dl.loaded = true
	items := make([]download.Item, 2000)
	for i := range items {
		items[i] = download.Item{
			Track: model.Track{ID: int64(i + 1), Name: fmt.Sprintf("Song %d", i)},
			Path:  fmt.Sprintf("Z:/nonexistent/path/song_%04d.flac", i),
			Size:  12345678,
		}
	}
	a.dl.items = items
	a.noteDownloads()
	target := &model.Track{ID: 1999, Name: "Song 1998"}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = a.downloadedSong(target)
	}
}
