package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Issue #12: default cover renders vinyl artwork with glyph/note and keeps
// cover hit geometry intact in Now Playing and Stage bar.
func TestNowPlayingDefaultCoverAndGlyph(t *testing.T) {
	if got := npDefaultCoverGlyph(&model.Track{Name: "晴天", Album: model.Album{Name: "叶惠美"}}); got != "叶" {
		t.Fatalf("album glyph = %q, want 叶", got)
	}
	if got := npDefaultCoverGlyph(&model.Track{Name: "only love", Album: model.Album{Name: "未知专辑"}}); got != "O" {
		t.Fatalf("track fallback glyph = %q, want O", got)
	}
	if got := npDefaultCoverGlyph(&model.Track{Name: "   "}); got != "" {
		t.Fatalf("empty glyph = %q, want empty", got)
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]model.Track{{
		ID:       11,
		Name:     "海阔天空",
		Artists:  []model.Artist{{Name: "Beyond"}},
		Album:    model.Album{Name: "乐与怒"},
		Duration: 326000,
	}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	a.npPane = paneLyrics

	tt := ui.NewTester(a.view, 1100, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(time.Second)
	tt.Frame()
	if r, ok := tt.Find("专辑封面"); !ok || r.W < 100 || r.H < 100 {
		t.Fatalf("missing Now Playing cover bounds: %+v ok=%v", r, ok)
	}
	if !tt.HasText("乐") {
		t.Fatalf("expected vinyl center label glyph 乐 in Now Playing, got %q", tt.Texts())
	}

	// Stage bar also shows a fallback cover even when artwork is missing.
	a.npPane = paneStage
	a.npPointer = true
	tt.Move(550, 360)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if r, ok := tt.Find("律动封面"); !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("missing stage bar fallback cover bounds: %+v ok=%v", r, ok)
	}
}

// Issue #12: immediately next lyric line stays crisp and readable while
// distant upcoming and past lines preserve progressive depth-of-field blur.
func TestLyricLineDepthNextLineClarity(t *testing.T) {
	onA, onB := lyricLineDepth(2, 2, true, false, false, true, 0.5)
	if onA != 1 || onB != 0 {
		t.Fatalf("active line = (%v, %v), want (1, 0)", onA, onB)
	}
	nextA, nextB := lyricLineDepth(3, 2, false, false, false, true, 0.5)
	if nextA < 0.48 || nextA > 0.58 || nextB > 0.25 {
		t.Fatalf("next line = (alpha=%v, blur=%v), want readable alpha [0.48,0.58] and crisp blur <=0.25", nextA, nextB)
	}
	farA, farB := lyricLineDepth(4, 2, false, false, false, true, 0.5)
	far2A, far2B := lyricLineDepth(5, 2, false, false, false, true, 0.5)
	if farB <= nextB || far2B <= farB || far2A >= farA {
		t.Fatalf("expected progressive blur/fade on distant lines: +2=(%v,%v) +3=(%v,%v)", farA, farB, far2A, far2B)
	}
	pastA, pastB := lyricLineDepth(1, 2, false, false, false, true, 0.5)
	if pastA >= nextA || pastB <= nextB {
		t.Fatalf("expected past line softer than next line: past=(%v,%v) next=(%v,%v)", pastA, pastB, nextA, nextB)
	}
	hovA, hovB := lyricLineDepth(5, 2, false, true, false, true, 0.5)
	if hovA < 0.55 || hovB != 0 {
		t.Fatalf("hovered line should stay crisp: (%v, %v)", hovA, hovB)
	}
}

// Issue #12: pure instrumental vs missing lyrics empty states are distinct and helpful.
func TestNowPlayingEmptyLyricsStates(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := model.Track{ID: 21, Name: "夜的钢琴曲", Duration: 180000}
	a.pl.Cue([]model.Track{tr})

	// Missing lyrics state offers retry action.
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(func(c *ui.Context) { a.lyricsPane(c, &tr, 600) }, 640, 600)
	tt.Frame()
	if !tt.HasText("暂无歌词") || !tt.HasText("重新获取") {
		t.Fatalf("missing lyrics state texts = %q", tt.Texts())
	}

	// Pure instrumental state shows calm message without retry button.
	a.pl.SetLyrics(lyrics.FromText("[00:01.00]纯音乐，请欣赏"))
	tt.Frame()
	if !tt.HasText("纯音乐，请欣赏") || tt.HasText("重新获取") {
		t.Fatalf("pure music state texts = %q", tt.Texts())
	}
}

// Issue #13: bottom player bar prioritizes song title and artist even when
// stream metadata has a long source name or empty SourceQuality.
func TestPlayerBarStreamMetaAndArtistPriority(t *testing.T) {
	// No double separator when SourceQuality is empty.
	badge, detail := playerBarStreamMeta(&model.Stream{SourceName: "自建无损源", SourceQuality: "", Level: "lossless"}, 44100, 16)
	if strings.Contains(detail, "·  ·") {
		t.Fatalf("double separator in detail: %q", detail)
	}
	if badge != "无损" || detail != "自建无损源 · 无损" {
		t.Fatalf("got badge=%q detail=%q", badge, detail)
	}
	badge2, detail2 := playerBarStreamMeta(&model.Stream{SourceName: "高解析源", SourceQuality: "FLAC 96kHz/24bit", Level: "hires"}, 96000, 24)
	if badge2 != "Hi-Res" || detail2 != "高解析源 · FLAC 96kHz/24bit" {
		t.Fatalf("got badge=%q detail=%q", badge2, detail2)
	}

	for _, tc := range []struct {
		name  string
		width int
		zoom  float64
		glass bool
		dark  bool
		qual  string
	}{
		{"narrow-glass-dark-empty-qual", 880, 1, true, true, ""},
		{"narrow-plain-light-long-qual", 880, 1, false, false, "FLAC 192kHz/24bit"},
		{"zoom125-glass-light", 1180, 1.25, true, false, "FLAC 44.1kHz/16bit"},
		{"wide-glass-dark", 1440, 1, true, true, "FLAC 96kHz/24bit"},
		{"wide-plain-light", 1440, 1, false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := playerBarLayoutApp()
			a.settings.UIZoom = tc.zoom
			a.settings.LiquidGlass = tc.glass
			tr := *a.pl.Current()
			tr.Name = strings.Repeat("那些你很冒险的梦 ", 4)
			tr.Artists = []model.Artist{{Name: strings.Repeat("林俊杰 JJ Lin ", 4)}}
			a.pl.Cue([]model.Track{tr})
			a.pl.SetStream(&model.Stream{
				SourceName:    "这是一个非常非常长的自定义无损音乐源名称",
				SourceQuality: tc.qual,
				Level:         "lossless",
			})
			tt := playerBarTester(a, tc.width)
			tt.SetDark(tc.dark)
			tt.Frame()

			title := barElement(t, tt, "播放栏歌名")
			artist := barElement(t, tt, "播放栏歌手")
			z := float32(tc.zoom)
			if title.W < 96*z || artist.W < 96*z {
				t.Fatalf("credits squeezed with stream metadata: title=%+v artist=%+v", title, artist)
			}
			for _, txt := range tt.Texts() {
				if strings.Contains(txt, "·  ·") {
					t.Fatalf("found double separator in player bar text: %q", txt)
				}
			}
		})
	}
}

// Issue #07: local music explicitly states FLAC/WAV format support before
// adding folders and diagnoses empty/unsupported/corrupt/offline scans.
func TestLocalMusicFormatNoticeAndDiagnostics(t *testing.T) {
	oldInd := independent
	independent = true
	t.Cleanup(func() { independent = oldInd })

	// 1. Empty state before adding any folder states FLAC/WAV support.
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.lib.index = filepath.Join(t.TempDir(), "local.json")
	a.lib.artDir = t.TempDir()
	a.open(route{page: pageLocal})
	tt := ui.NewTester(a.view, 1200, 760)
	tt.Frame()
	if !tt.HasText("添加本地音乐") || !tt.HasText("FLAC、WAV") {
		t.Fatalf("expected format notice before adding folder, got %q", tt.Texts())
	}

	// 2. Folder containing only MP3 reports skippedFormat clearly.
	mp3Dir := t.TempDir()
	mp3Bytes, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mp3Dir, "song.mp3"), mp3Bytes, 0o644); err != nil {
		t.Fatal(err)
	}
	a.settings.LocalFolders = []string{mp3Dir}
	a.scanLibraryLater()
	if a.lib.stats.skippedFormat != 1 || len(a.lib.tracks) != 0 {
		t.Fatalf("expected 1 skipped MP3, stats=%+v tracks=%d", a.lib.stats, len(a.lib.tracks))
	}
	tt.Frame()
	if !tt.HasText("已跳过 1 个非 FLAC/WAV 文件") {
		t.Fatalf("expected skipped format diagnostic, got %q", tt.Texts())
	}

	// 3. Corrupt FLAC file reports skippedCorrupt clearly.
	corruptDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(corruptDir, "broken.flac"), []byte("not-a-valid-flac"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.settings.LocalFolders = []string{corruptDir}
	a.scanLibraryLater()
	if a.lib.stats.skippedCorrupt != 1 || len(a.lib.tracks) != 0 {
		t.Fatalf("expected 1 corrupt FLAC, stats=%+v tracks=%d", a.lib.stats, len(a.lib.tracks))
	}
	tt.Frame()
	if !tt.HasText("1 个文件无法读取或已损坏") {
		t.Fatalf("expected corrupt file diagnostic, got %q", tt.Texts())
	}

	// 4. Empty directory reports empty-folder message with format notice.
	emptyDir := t.TempDir()
	a.settings.LocalFolders = []string{emptyDir}
	a.scanLibraryLater()
	tt.Frame()
	if !tt.HasText("所选文件夹为空") || !tt.HasText("FLAC、WAV") {
		t.Fatalf("expected empty folder diagnostic, got %q", tt.Texts())
	}

	// 5. Missing/offline folder reports offlineFolders without leaking raw path.
	missingDir := filepath.Join(t.TempDir(), "usb-drive-offline")
	a.settings.LocalFolders = []string{missingDir}
	a.scanLibraryLater()
	if a.lib.stats.offlineFolders != 1 || a.lib.err == "" || strings.Contains(a.lib.err, missingDir) {
		t.Fatalf("unexpected offline state: stats=%+v err=%q", a.lib.stats, a.lib.err)
	}
}

// Issue #09: downloads empty state has accurate FLAC/WAV copy, primary CTA,
// unified title, offline queue album covers, and failure retry bar.
func TestDownloadsUXAndQueueCovers(t *testing.T) {
	a := testDownloadApp(t)
	a.open(route{page: pageDownloads})
	tt := ui.NewTester(a.view, 1180, 760)
	tt.Frame()
	if !tt.HasText("仅保存获准的无损原文件（FLAC / WAV）") {
		t.Fatalf("missing accurate downloads empty copy: %q", tt.Texts())
	}
	if tt.HasText("按设置里的音质保存到本机") {
		t.Fatalf("inaccurate legacy copy still present: %q", tt.Texts())
	}
	if !tt.HasText("去音乐库") || !tt.HasText("下载文件夹") {
		t.Fatalf("expected consolidated empty-state buttons, got %q", tt.Texts())
	}

	// Offline download queue entries carry real track cover URLs.
	tr := model.Track{
		ID:      77,
		Name:    "青花瓷",
		Artists: []model.Artist{{Name: "周杰伦"}},
		Album:   model.Album{Name: "我很忙", PicURL: "https://example.com/qhc.jpg"},
	}
	a.offline = independentDownloadState{
		offlineKey(tr): &offlineJob{
			track:  tr,
			order:  1,
			failed: "下载中断，请重试",
		},
	}
	entries := a.downloadQueueEntries()
	if len(entries) != 1 || entries[0].cover != tr.Album.PicURL {
		t.Fatalf("offline queue entry missing cover: %+v", entries)
	}

	// Downloads page renders unified title "已下载" and inline failure retry bar.
	tt.Frame()
	if !tt.HasText("已下载") || !tt.HasText("全部重试") {
		t.Fatalf("expected unified title and inline retry bar, got %q", tt.Texts())
	}

	// Manual rescan updates completion toast once finished.
	a.rescanDownloads()
	if !strings.Contains(a.toast, "已重新扫描下载文件夹") {
		t.Fatalf("expected completion toast after rescan, got %q", a.toast)
	}
}

// Perf #18: downloadedSong and download summary stats never run per-frame os.Stat.
func TestDownloadsZeroPerFrameStatAndCachedStats(t *testing.T) {
	a := testDownloadApp(t)
	ghostPath := filepath.Join(a.settings.DownloadFolder, "nonexistent-cached.flac")
	a.dl.items = []download.Item{
		{
			Track: model.Track{
				ID:       901,
				Name:     "缓存曲目一",
				Duration: 180000,
				Album:    model.Album{PicURL: "https://example.com/a.jpg"},
			},
			Path: ghostPath,
			Size: 30_000_000,
		},
		{
			Track: model.Track{
				ID:       902,
				Name:     "缓存曲目二",
				Duration: 240000,
				Album:    model.Album{PicURL: "https://example.com/b.jpg"},
			},
			Path: filepath.Join(a.settings.DownloadFolder, "nonexistent-zero-size.flac"),
			Size: 0, // Must NOT trigger os.Stat in downloadBytes()
		},
	}
	a.noteDownloads()

	// Lock-free O(1) lookup returns true from a.dl.files without calling os.Stat.
	if !a.downloadedSong(&model.Track{ID: 901}) {
		t.Fatal("downloadedSong did not use lock-free downloadedFile index")
	}
	if a.downloadedSong(&model.Track{ID: 999}) {
		t.Fatal("unexpected hit for non-downloaded track")
	}

	if got := a.downloadBytes(); got != 30_000_000 {
		t.Fatalf("downloadBytes = %d, want 30000000", got)
	}
	if got := a.downloadDuration(); got != 420*time.Second {
		t.Fatalf("downloadDuration = %v, want 7m0s", got)
	}
	if covers := a.downloadCovers(); len(covers) != 2 || covers[0] != "https://example.com/a.jpg" {
		t.Fatalf("downloadCovers = %v", covers)
	}

	// Updating items via noteDownloads refreshes cached stats immediately.
	a.dl.items = a.dl.items[:1]
	a.noteDownloads()
	if got := a.downloadDuration(); got != 180*time.Second {
		t.Fatalf("after update downloadDuration = %v, want 3m0s", got)
	}
	if a.downloadedSong(&model.Track{ID: 902}) {
		t.Fatal("removed download still reported as downloaded")
	}
}
