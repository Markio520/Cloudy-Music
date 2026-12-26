package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func catalogFixture(n int) *app {
	a := &app{}
	a.lib.tracks = make([]model.Track, n)
	for i := range a.lib.tracks {
		a.lib.tracks[i] = model.Track{
			Name: fmt.Sprintf("听歌 Search %06d", i), ID: -int64(i + 1),
			LocalPath: fmt.Sprintf("D:/音乐/Album %d/歌曲 %06d.flac", i/100, i),
			Artists:   []model.Artist{{Name: "合成艺人"}}, Album: model.Album{Name: "测试专辑"},
		}
	}
	return a
}

func TestSparseCatalogDoesNotKeepFullLibraryCapacity(t *testing.T) {
	a := catalogFixture(5000)
	for _, q := range []string{"  SEARCH 003456 ", "没有此标题"} {
		got := a.catalogTracks(q)
		if cap(got) >= len(a.lib.tracks)/2 {
			t.Errorf("query %q retains space for %d tracks with only %d matches", q, cap(got), len(got))
		}
		if q == "没有此标题" && len(got) != 0 || q != "没有此标题" && (len(got) != 1 || got[0].ID != -3457) {
			t.Errorf("unexpected matches for %q: %d", q, len(got))
		}
	}
}

func TestCatalogSearchReplacesSnapshots(t *testing.T) {
	a := catalogFixture(2)
	if n := len(a.catalogTracks("search")); n != 2 {
		t.Fatal(n)
	}
	// Same length and file path, new metadata after a scan.
	a.lib.tracks = append([]model.Track(nil), a.lib.tracks...)
	a.lib.tracks[0].Name = "改名"
	if got := a.catalogTracks("改名"); len(got) != 1 || got[0].ID != -1 {
		t.Fatal("stale metadata", got)
	}
	a.catalog.matches = []model.Track{{Name: "远端"}}
	if got := a.catalogTracks("search"); len(got) != 2 || got[0].ID != -2 || got[1].Name != "远端" {
		t.Fatal("local match should precede remote results", got)
	}
	a.catalog.filter = "local"
	if got := a.catalogTracks("search"); len(got) != 1 || got[0].ID != -2 {
		t.Fatal("source scope leaked", got)
	}
	a.lib.tracks = nil
	if len(a.catalogTracks("search")) != 0 {
		t.Fatal("removed folder still searchable")
	}
}

func BenchmarkCatalogSearch50k(b *testing.B) {
	a := catalogFixture(50000)
	for _, q := range []struct{ name, first, second string }{
		{"single", "search 004999", "search 049999"},
		{"miss", "未找到", "不存在"},
		{"all", "听歌", "合成艺人"},
	} {
		b.Run(q.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := range b.N {
				query := q.first
				if i%2 != 0 {
					query = q.second
				}
				a.catalogTracks(query)
			}
		})
	}
}

func BenchmarkFirstCatalogSearch50k(b *testing.B) {
	a := catalogFixture(50000)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		a.catalog = independentCatalog{}
		if got := a.catalogTracks("search 049999"); len(got) != 1 {
			b.Fatal(len(got))
		}
	}
}

func TestLibraryCanceledScanDoesNotPublishPrefix(t *testing.T) {
	root := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 36 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("临时 %d.flac", i)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var offline []download.Item
	got, err := scanLibraryWithStats(ctx, []string{root}, nil, t.TempDir(), &offline, nil, func(n, total int) {
		if n == 16 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || got != nil || offline != nil {
		t.Fatalf("published %d songs and %d offline entries on cancel: %v", len(got), len(offline), err)
	}
}

func TestLibraryScanControlsAndUnchangedIndex(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	a.settings.LocalFolders = []string{dir}
	a.settings.path = filepath.Join(dir, "settings.json")
	a.lib.index, a.lib.artDir = filepath.Join(dir, "local-music.json"), t.TempDir()
	a.route = route{page: pageLocal}
	a.lib.loaded = true
	a.lib.scanned = &scanCount{}
	a.lib.scanning, a.lib.scanGen = 4, 4
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.lib.cancelScan = cancel
	tt := ui.NewTester(a.view, 1180, 760)
	settle(tt)
	if err := tt.Click("停止扫描"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settle(tt)
	if ctx.Err() == nil || a.lib.scanGen == 4 || a.lib.scanning != 0 || !tt.HasText("重新扫描") {
		t.Fatal("scan still active or no retry", tt.Texts())
	}
	if _, err := os.Stat(a.lib.index); !os.IsNotExist(err) {
		t.Fatal("cancel saved an empty index")
	}
	data, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.flac"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "試 験 & (01).flac")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重新扫描"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(a.lib.tracks) != 1 || a.lib.totalBytes != int64(len(data)) || a.lib.tracks[0].LocalPath != path {
		t.Fatal("rescan did not recover the track")
	}
	stamp := time.Unix(1650000000, 0)
	if err := os.Chtimes(a.lib.index, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	first := &a.lib.tracks[0]
	if err := tt.Click("重新扫描"); err != nil {
		t.Fatal("the populated list must allow a direct rescan", err)
	}
	settle(tt)
	info, err := os.Stat(a.lib.index)
	if err != nil || !info.ModTime().Equal(stamp) || &a.lib.tracks[0] != first || a.lib.stats.reused != 1 {
		t.Fatalf("unchanged library rewritten or republished: %v, %v", info, err)
	}
}

func TestPlayingTitleContrastOnAccentWash(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, accent := range accentColors {
			p := paletteFor(&ui.Theme{Dark: dark})
			if accent.hex != "" {
				p = themeAccent(p, accent.hex)
			}
			bg := luminanceWCAG(p.bg.Mix(p.accent, 0.24)) + .05
			fg := luminanceWCAG(p.playingInk()) + .05
			if ratio := max(bg, fg) / min(bg, fg); ratio < 4.5 {
				t.Errorf("dark=%t %s: %.2f", dark, accent.label, ratio)
			}
		}
	}
}
