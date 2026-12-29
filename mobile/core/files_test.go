//go:build !android

package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

func parsePlaylist(t *testing.T, payload map[string]any) playlistimport.Preview {
	t.Helper()
	env := mustInvoke(t, "playlist.parse", payload)
	var p playlistimport.Preview
	if !env.OK || json.Unmarshal(env.Data, &p) != nil {
		t.Fatalf("%+v", env)
	}
	return p
}

func TestFilesInOlderEncodings(t *testing.T) {
	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("歌名,歌手\n晴天,周杰伦\n"))
	if err != nil {
		t.Fatal(err)
	}
	var text struct{ Text string }
	if env := mustInvoke(t, "text.decode", map[string]any{"base64": gbk}); json.Unmarshal(env.Data, &text) != nil || !strings.Contains(text.Text, "周杰伦") {
		t.Fatalf("%+v", env)
	}
	p := parsePlaylist(t, map[string]any{"base64": gbk, "fileName": "a.csv", "name": "我的"})
	if p.Name != "我的" || len(p.Entries) != 1 || p.Entries[0].Title != "晴天" {
		t.Fatalf("%+v", p)
	}
}

func TestExportsComeBackWhole(t *testing.T) {
	tracks := []exportTrack{
		{Title: "-Remix", Artist: "@You", Album: "=1+1", DurationMS: 200000, Path: "Music/r.mp3", SourceID: "pack-a.b", SourceKey: "9"},
		{Title: "Back In Black", Artist: "AC/DC", SourceID: "local", SourceKey: "ms:1"},
	}
	for _, format := range []string{"json", "csv", "m3u8"} {
		env := mustInvoke(t, "playlist.export", map[string]any{"name": "我的", "format": format, "tracks": tracks})
		var file struct{ Content string }
		if !env.OK || json.Unmarshal(env.Data, &file) != nil {
			t.Fatalf("%s: %+v", format, env)
		}
		p := parsePlaylist(t, map[string]any{"base64": []byte(file.Content), "fileName": "a." + format})
		wantCount := len(tracks)
		if format == "m3u8" {
			wantCount--
			if !strings.HasSuffix(file.Content, "# 跳过（无路径）: AC/DC - Back In Black\n") {
				t.Fatalf("missing explanation for the final pathless song: %s", file.Content)
			}
		}
		if len(p.Entries) != wantCount {
			t.Fatalf("%s: %+v", format, p)
		}
		for i, e := range p.Entries {
			got := exportTrack{e.Title, strings.Join(e.Artists, "、"), e.Album, e.DurationMS, e.Path, e.SourceID, e.SourceKey}
			want := tracks[i]
			if format == "m3u8" {
				want.Album, want.SourceID, want.SourceKey = "", "", ""
			}
			if got != want {
				t.Errorf("%s %d = %+v, want %+v", format, i, got, want)
			}
		}
	}
}

func TestPlaylistMatchCall(t *testing.T) {
	p := parsePlaylist(t, map[string]any{"input": "周杰伦 - 晴天\n不存在 - 谁\n"})
	env := mustInvoke(t, "playlist.match", map[string]any{
		"entries": p.Entries,
		"tracks":  []map[string]any{{"sourceId": "local", "sourceKey": "ms:1", "title": "晴天", "artist": "周杰伦 / 某人"}, {"title": "晴天", "artist": "周杰倫", "sourceId": "local", "sourceKey": "ms:2"}},
	})
	var out struct{ Matches []playlistimport.LibraryMatch }
	if !env.OK || json.Unmarshal(env.Data, &out) != nil || len(out.Matches) != 2 {
		t.Fatalf("%+v", env)
	}
	if m := out.Matches[0]; m.Status != playlistimport.StatusPending || !reflect.DeepEqual(m.Tracks, []int{1, 0}) || m.Reading == 0 {
		t.Errorf("%+v", m)
	}
	if out.Matches[1].Status != playlistimport.StatusUnmatched {
		t.Errorf("%+v", out.Matches[1])
	}
}

func TestTagsOfABorrowedDescriptor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("descriptors are only shared on Android")
	}
	uslt := append([]byte{3, 'c', 'h', 'i', 0}, "[00:01.00]你好"...)
	frame := append([]byte{'U', 'S', 'L', 'T', 0, 0, 0, byte(len(uslt)), 0, 0}, uslt...)
	data := append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, byte(len(frame))}, frame...)
	data = append(data, make([]byte, 64)...) // Where the audio would be.
	path := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for range 2 { // The descriptor is still good after the first time.
		env := mustInvoke(t, "track.read_tags", map[string]any{"fd": int(f.Fd()), "fileName": "周杰伦 - 晴天.mp3"})
		var tags struct{ Title, Lyrics string }
		if !env.OK || json.Unmarshal(env.Data, &tags) != nil || !strings.Contains(tags.Lyrics, "你好") || tags.Title != "晴天" {
			t.Fatalf("%+v", env)
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if env := mustInvoke(t, "track.read_tags", map[string]any{"fd": int(r.Fd()), "fileName": "a.mp3"}); env.OK {
		t.Error("a pipe cannot be read at any place")
	}
}
