package core

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/local"
)

func TestTagEditorRejectsMissingCoverAndKeepsPriorLyrics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "staging.tmp")
	audio := append([]byte{0xff, 0xfb, 0x90, 0x00}, bytes.Repeat([]byte{7}, 4000)...)
	if err := os.WriteFile(path, audio, 0600); err != nil {
		t.Fatal(err)
	}
	req := map[string]any{"path": path, "extension": "mp3", "lyrics": "test", "title": "old"}
	if env := mustInvoke(t, "track.write_tags", req); !env.OK {
		t.Fatal(env)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	req["edit"], req["title"], req["lyrics"] = true, "new", ""
	req["year"], req["trackNumber"], req["totalTrackCount"] = 2024, 6, 11
	req["coverPath"] = filepath.Join(dir, "missing.png")
	if env := mustInvoke(t, "track.write_tags", req); env.OK {
		t.Fatal("missing image accepted")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(before, got) {
		t.Fatal("failed edit modified file")
	}
	delete(req, "coverPath")
	if env := mustInvoke(t, "track.write_tags", req); !env.OK {
		t.Fatal(env)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(got, []byte("TYER")) || !bytes.Contains(got, []byte("6\x00/\x001\x001\x00")) {
		t.Fatal("missing album tags", err)
	}
	s, err := local.ReadFrom("test.mp3", bytes.NewReader(got), int64(len(got)))
	if err != nil || s.Title != "new" || s.Track != 6 || s.Lyrics != "test" {
		t.Fatalf("read back %+v: %v", s, err)
	}
}

func TestTagsWrittenIntoADownloadComeBack(t *testing.T) {
	dir := t.TempDir()
	cover := filepath.Join(dir, "cover")
	if err := os.WriteFile(cover, append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 200)...), 0o600); err != nil {
		t.Fatal(err)
	}
	audio := append([]byte{0xff, 0xfb, 0x90, 0x00}, bytes.Repeat([]byte{7}, 4000)...)
	song := filepath.Join(dir, "task.part")
	if err := os.WriteFile(song, audio, 0o600); err != nil {
		t.Fatal(err)
	}
	env := mustInvoke(t, "track.write_tags", map[string]any{
		"path": song, "extension": "mp3", "title": "晴天", "artist": "周杰伦", "album": "叶惠美",
		"lyrics": "[00:01.00]故事的小黄花", "coverPath": cover,
	})
	if !env.OK {
		t.Fatalf("%+v", env)
	}
	f, err := os.Open(song)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var got struct{ Title, Artist, Album, Lyrics string }
	if runtime.GOOS == "windows" {
		info, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		s, err := local.ReadFrom("x.mp3", f, info.Size())
		if err != nil {
			t.Fatal(err)
		}
		got.Title, got.Artist, got.Album, got.Lyrics = s.Title, s.Artist, s.Album, s.Lyrics
	} else {
		env = mustInvoke(t, "track.read_tags", map[string]any{"fd": int(f.Fd()), "fileName": "x.mp3"})
		if !env.OK || json.Unmarshal(env.Data, &got) != nil {
			t.Fatalf("%+v %+v", env, got)
		}
	}
	if got.Title != "晴天" || got.Artist != "周杰伦" || got.Album != "叶惠美" || got.Lyrics == "" {
		t.Fatalf("%+v", got)
	}
	written, err := os.ReadFile(song)
	if err != nil || !bytes.HasSuffix(written, audio) || !bytes.Contains(written, []byte("\x89PNG")) {
		t.Fatal("the sound stays as it was, with the cover before it", err)
	}
	if env := mustInvoke(t, "track.write_tags", map[string]any{"path": song, "extension": "m4a"}); env.OK {
		t.Error("only MP3 and FLAC take tags")
	}
}
