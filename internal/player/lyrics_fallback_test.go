package player

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// A song the provider has no lyrics of reads them from the .lrc beside its file,
// not only when the provider cannot be reached.
func TestLyricsFallBackToFileWhenSourceHasNone(t *testing.T) {
	old := source.lyrics
	defer func() { source.lyrics = old }()
	source.lyrics = func(int64) (LyricTexts, error) { return LyricTexts{}, nil }
	dir := t.TempDir()
	song := filepath.Join(dir, "a.mp3")
	os.WriteFile(song, []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.lrc"), []byte("[00:01.00]第一句\n[00:03.00]第二句\n"), 0o644)
	lines := fetchLyrics(model.Track{ID: 5, LocalPath: song})
	if len(lines) != 2 || lines[0].Text != "第一句" {
		t.Fatalf("lines %+v", lines)
	}
}

// A cloud drive song with no lyrics on the provider is looked for elsewhere; a
// catalog song with none is not.
func TestCloudSongWithoutLyricsLooksElsewhere(t *testing.T) {
	old := MoreWords
	defer func() { MoreWords = old }()
	MoreWords = func(model.Track) []lyrics.Line { return nil }
	cloud := model.Track{ID: 9, Privilege: &model.Privilege{Cs: true}}
	if !wantsFoundLyrics(cloud, nil) {
		t.Error("cloud song not looked for")
	}
	if wantsFoundLyrics(model.Track{ID: 9}, nil) {
		t.Error("catalog song looked for")
	}
	if wantsFoundLyrics(cloud, []lyrics.Line{{Text: "x"}}) {
		t.Error("looked for though it has lyrics")
	}
}

// Export should use lyrics already supplied by a source without resolving a numeric ID.
func TestSourceLyricsExport(t *testing.T) {
	lines, err := FetchLyrics(model.Track{ID: 7, CustomLyrics: "[00:01]sample"}, func(int64) (LyricTexts, error) {
		t.Error("unexpected ID lookup")
		return LyricTexts{}, nil
	})
	if err != nil || len(lines) != 1 || lines[0].Text != "sample" {
		t.Fatalf("lyrics: %v %v", lines, err)
	}
}
