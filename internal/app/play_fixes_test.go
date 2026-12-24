package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/audio"
	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// PLAY-03：关联前先确认放得了，MP3 之类说明原因，不写曲库。
func TestRelinkRefusesFilesThatCannotPlay(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.wav")
	repairCheck(t, os.WriteFile(good, offlineWAV(44100), 0o600))
	if tr, err := relinkFile(good, dir); err != nil || tr.LocalPath != good {
		t.Fatalf("a playable file was refused: %+v %v", tr, err)
	}
	mp3, err := os.ReadFile("../player/testdata/seek.mp3")
	repairCheck(t, err)
	for name, b := range map[string][]byte{"song.mp3": mp3, "renamed.wav": mp3, "cut.wav": offlineWAV(44100)[:200]} {
		path := filepath.Join(dir, name)
		repairCheck(t, os.WriteFile(path, b, 0o600))
		if _, err := relinkFile(path, dir); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// PLAY-04：手选的 GBK 歌词保存成 UTF-8；以前存下的 GBK 副本也读得对。
func TestOwnLyricsKeepUTF8(t *testing.T) {
	const text = "[00:10.00]晴天"
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(text))
	repairCheck(t, err)
	dir := t.TempDir()
	from := filepath.Join(dir, "gbk.lrc")
	repairCheck(t, os.WriteFile(from, gbk, 0o600))
	tr := model.Track{ID: 5, Name: "晴天"}
	if msg, ok := keepOwnLyrics(dir, tr, from); !ok {
		t.Fatal(msg)
	}
	if b, _ := os.ReadFile(ownLyricsPath(dir, tr)); string(b) != text {
		t.Fatalf("kept as %q", b)
	}
	repairCheck(t, os.WriteFile(ownLyricsPath(dir, tr), gbk, 0o600))
	if lines := readOwnLyrics(dir, tr); len(lines) != 1 || lines[0].Text != "晴天" {
		t.Fatalf("an old copy reads %+v", lines)
	}
}

// PLAY-07、PLAY-08：拔掉的设备单独列出，能改回默认；同名设备各选各的。
func TestOutputChoices(t *testing.T) {
	outs := []audio.Output{{ID: "a", Name: "显示器", Default: true}, {ID: "b", Name: "显示器"}, {ID: "c", Name: "显示器"}}
	labels, ids, chosen := outputChoices(outs, "gone")
	if chosen == outputFollow || labels[0] != outputFollow || ids[slices.Index(labels, chosen)] != "gone" {
		t.Fatalf("a missing device shows as %q of %v", chosen, labels)
	}
	seen := map[string]bool{}
	for _, l := range labels {
		if seen[l] {
			t.Fatalf("two choices are called %q", l)
		}
		seen[l] = true
	}
	for _, id := range []string{"", "a", "b", "c"} {
		labels, ids, chosen := outputChoices(outs, id)
		if got := ids[slices.Index(labels, chosen)]; got != id || len(labels) != 4 {
			t.Fatalf("%q came back as %q of %v", id, got, labels)
		}
	}
}
