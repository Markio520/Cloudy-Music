package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
)

// Credits leave the lyrics shown once hidden, and come back when shown.
func TestShownLyricsHideCredits(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	lines := []lyrics.Line{
		{At: 0, Text: "作词 : 林夕"},
		{At: time.Second, Text: "作曲：陈小霞"},
		{At: 5 * time.Second, Text: "第一句"},
		{At: 9 * time.Second, Text: "制作人: 某某"},
		{At: 12 * time.Second, Text: "第二句"},
	}
	a.pl.SetLyrics(lines)
	if got, _ := a.shownLyrics(); len(got) != 5 {
		t.Fatalf("credits hidden by default: %d lines", len(got))
	}
	a.settings.HideCredits = true
	got, _ := a.shownLyrics()
	if len(got) != 2 || got[0].Text != "第一句" || got[1].Text != "第二句" {
		t.Fatalf("shown %v", got)
	}
	// The same lines are sifted once.
	if again, _ := a.shownLyrics(); &again[0] != &got[0] {
		t.Fatal("sifted again for the same lyrics")
	}
	// Lyrics of credits alone stay.
	a.pl.SetLyrics(lines[:2])
	if got, _ := a.shownLyrics(); len(got) != 2 {
		t.Fatalf("only credits: %d lines", len(got))
	}
}

// Ctrl+= and Ctrl+- zoom the window by tens, within bounds, and Ctrl+0
// zooms it back; the zoom is kept in the settings.
func TestZoomShortcuts(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Frame()
	if a.settings.UIZoom != 1.1 || a.uiZoom() != 1.1 {
		t.Fatalf("zoom %v after Ctrl+=", a.settings.UIZoom)
	}
	for range 20 {
		tt.Key(ui.Cmd, ui.KeyEqual)
	}
	if a.uiZoom() != maxUIZoom {
		t.Fatalf("zoom %v past the most", a.uiZoom())
	}
	for range 30 {
		tt.Key(ui.Cmd, ui.KeyMinus)
	}
	if a.uiZoom() != minUIZoom {
		t.Fatalf("zoom %v past the least", a.uiZoom())
	}
	tt.Key(ui.Cmd, ui.Key0)
	if a.settings.UIZoom != 0 || a.uiZoom() != 1 {
		t.Fatalf("zoom %v after Ctrl+0", a.settings.UIZoom)
	}
}

// With 整行亮起 on, the line sung in Now Playing lights whole, as one with
// no words; and so does one whose words have no times of their own.
func TestNowPlayingWordsSwitch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	spread := lyrics.Line{Text: "谁知道这份渴望", Words: []lyrics.Word{{Text: "谁知道"}, {Text: "这份渴望"}}}
	if got := a.npLine(spread); len(got.Words) != 0 || got.Text != spread.Text {
		t.Fatalf("words timed only by line lit word by word: %+v", got)
	}
	l := lyrics.Line{Text: "谁知道这份渴望", Timed: true, Words: []lyrics.Word{{Text: "谁知道"}, {Text: "这份渴望"}}}
	if len(a.npLine(l).Words) != 2 {
		t.Fatal("not word by word by default")
	}
	a.settings.NpWholeLines = true
	if got := a.npLine(l); len(got.Words) != 0 || got.Text != l.Text {
		t.Fatalf("off: %+v", got)
	}
	if len(l.Words) != 2 {
		t.Fatal("the lyrics themselves lost their words")
	}
}
