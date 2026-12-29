package download

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/local"
)

// A downloaded song's file carries its title, artist, album and cover, and
// still starts as the audio it was, MP3 or FLAC.
func TestWriteTags(t *testing.T) {
	cover := append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{7}, 300)...)
	for _, name := range []string{"seek.mp3", "seek.flac"} {
		src, err := os.ReadFile(filepath.Join("..", "player", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "歌手 - 歌名"+filepath.Ext(name))
		os.WriteFile(path, src, 0o644)
		tags := Tags{Title: "晴天", Artist: "周杰伦", Album: "叶惠美", Lyrics: "[00:01.00]故事的小黄花", Cover: cover, Track: 4, Disc: 2}
		if err := WriteTags(path, tags); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// Twice: the tag written first is replaced, not stacked.
		if err := WriteTags(path, tags); err != nil {
			t.Fatalf("%s again: %v", name, err)
		}
		s, err := local.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		if s.Title != "晴天" || s.Artist != "周杰伦" || s.Album != "叶惠美" || s.NeteaseID != 0 {
			t.Errorf("%s: read %q / %q / %q / %d", name, s.Title, s.Artist, s.Album, s.NeteaseID)
		}
		if s.Track != 4 || s.Disc != 2 {
			t.Errorf("%s: track %d disc %d, want 4 and 2 (#96)", name, s.Track, s.Disc)
		}
		if !bytes.Equal(s.Picture, cover) {
			t.Errorf("%s: cover of %d bytes, want %d", name, len(s.Picture), len(cover))
		}
		got, _ := os.ReadFile(path)
		if !bytes.HasSuffix(got, src[id3Len(src)+audioStart(t, src[id3Len(src):], name):]) {
			t.Errorf("%s: the audio changed", name)
		}
	}
}

func TestEditTagsKeepsAudioAndUnrelatedMetadata(t *testing.T) {
	for _, ext := range []string{".mp3", ".flac"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test"+ext)
			audio := append([]byte{0xff, 0xfb, 0x90, 0}, bytes.Repeat([]byte{0x33}, 4000)...)
			var src []byte
			if ext == ".flac" {
				src = append([]byte("fLaC"), flacBlock(0x80, make([]byte, 34))...)
			}
			if err := os.WriteFile(path, append(src, audio...), 0600); err != nil {
				t.Fatal(err)
			}
			oldArt := append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{1}, 300)...)
			newArt := append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{2}, 300)...)
			if err := WriteTags(path, Tags{Title: "before", Artist: "old", Album: "old", Lyrics: "synthetic lyrics", Disc: 2, Track: 3, Year: 1998, Cover: oldArt}); err != nil {
				t.Fatal(err)
			}
			edit := Tags{Edit: true, Title: "新标题", Artist: "新歌手", Album: "新专辑", Track: 7, TotalTrackCount: 12, Year: 2024}
			check := func(art []byte) {
				t.Helper()
				if err := WriteTags(path, edit); err != nil {
					t.Fatal(err)
				}
				s, err := local.Read(path)
				if err != nil || s.Title != edit.Title || s.Artist != edit.Artist || s.Album != edit.Album ||
					s.Track != 7 || s.Disc != 2 || s.Lyrics != "synthetic lyrics" || !bytes.Equal(s.Picture, art) {
					t.Fatalf("edit readback: %v, %+v", err, s)
				}
				got, err := os.ReadFile(path)
				if err != nil || !bytes.HasSuffix(got, audio) {
					t.Fatal("audio changed", err)
				}
				year, track := []byte("DATE=2024"), []byte("TRACKNUMBER=7/12")
				if ext == ".mp3" {
					year, track = utf16BOM("2024"), utf16BOM("7/12")
				}
				if !bytes.Contains(got, year) || !bytes.Contains(got, track) || bytes.Count(got, art) != 1 {
					t.Fatal("year, track total or artwork missing")
				}
			}
			check(oldArt)
			edit.Cover = newArt
			edit.Track, edit.Year = 0, 0
			edit.PreserveTrack, edit.PreserveYear = true, true
			check(newArt)
			got, _ := os.ReadFile(path)
			if bytes.Contains(got, oldArt) {
				t.Fatal("old front cover still present")
			}
		})
	}
}

func TestEditID3v24KeepsUnknownFramesAndBackCover(t *testing.T) {
	var frames bytes.Buffer
	frame(&frames, 4, "TXXX", bytes.Repeat([]byte{0x45}, 280))
	frame(&frames, 4, "APIC", []byte("\x00image/jpeg\x00\x04\x00back"))
	raw := append([]byte("ID3\x04\x00\x00"), syncsafeSize(frames.Len())...)
	raw = append(raw, frames.Bytes()...)
	edit := Tags{Edit: true, Title: "demo", Year: 2025, Cover: bytes.Repeat([]byte{1}, 300)}
	for range 2 {
		got, err := tagMP3(raw, edit)
		if err != nil || !bytes.Contains(got, frames.Bytes()) || bytes.Count(got, []byte("APIC")) != 2 || !bytes.Contains(got, []byte("TDRC")) {
			t.Fatal("could not preserve v2.4 metadata", err)
		}
		raw = got
	}
}

func TestEditFLACKeepsCustomCommentsAndOtherPictures(t *testing.T) {
	var comments bytes.Buffer
	entries := []string{"title=previous", "ALBUMARTIST=ensemble", "GENRE=first", "GENRE=second", "REPLAYGAIN_TRACK_GAIN=-3 dB"}
	binary.Write(&comments, binary.LittleEndian, uint32(0))
	binary.Write(&comments, binary.LittleEndian, uint32(len(entries)))
	for _, field := range entries {
		binary.Write(&comments, binary.LittleEndian, uint32(len(field)))
		comments.WriteString(field)
	}
	src := append([]byte("fLaC"), flacBlock(0, make([]byte, 34))...)
	src = append(src, flacBlock(4, comments.Bytes())...)
	back := []byte("\x00\x00\x00\x04back cover")
	src = append(src, flacBlock(0x86, back)...)
	got, err := tagFLAC(src, Tags{Edit: true, Title: "new", Cover: []byte("front cover")})
	if err != nil || !bytes.Contains(got, back) || bytes.Contains(got, []byte(entries[0])) {
		t.Fatal("FLAC comment replacement or back cover failed", err)
	}
	for _, field := range entries[1:] {
		if !bytes.Contains(got, []byte(field)) {
			t.Fatalf("lost %s", field)
		}
	}
}

func TestUnsafeTagEditLeavesOriginalUntouched(t *testing.T) {
	for name, raw := range map[string][]byte{
		"bad.mp3":   []byte("ID3\x03\x00\x00\x00\x00\x00\x0aTIT2\xff\xff\xff\xff\x00\x00\xff\xfb\x90\x00"),
		"wrong.mp3": []byte("not an mp3"),
		"bad.flac":  append([]byte("fLaC"), append(flacBlock(0, make([]byte, 34)), []byte("\x84\x00\x00\x04\xff\xff\xff\xffaudio")...)...),
	} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if err := WriteTags(path, Tags{Edit: true, Title: "edit"}); err == nil {
			t.Fatalf("accepted %s", name)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("modified %s", name)
		}
	}
}

// audioStart is where the audio of b starts after FLAC's metadata, or 0.
func audioStart(t *testing.T, b []byte, name string) int {
	if filepath.Ext(name) != ".flac" {
		return 0
	}
	p := 4
	for {
		last := b[p]&0x80 != 0
		p += 4 + (int(b[p+1])<<16 | int(b[p+2])<<8 | int(b[p+3]))
		if last {
			return p
		}
	}
}
