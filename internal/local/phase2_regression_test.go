package local

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFLACFrontCoverPrecedenceAndZeroLengthPadding(t *testing.T) {
	info := make([]byte, 34)
	// Test large sample count (e.g. 10 hours at 96kHz) without int64 duration overflow.
	rate := uint64(96000)
	total := rate * 36000 // 10 hours
	x := rate<<44 | uint64(1)<<41 | uint64(23)<<36 | total
	binary.BigEndian.PutUint64(info[10:18], x)

	makePic := func(typ uint32, mime string, data []byte) []byte {
		var pic bytes.Buffer
		writeBE(&pic, typ)
		writeBE(&pic, uint32(len(mime)))
		pic.WriteString(mime)
		writeBE(&pic, 0)
		writeBE(&pic, 1)
		writeBE(&pic, 1)
		writeBE(&pic, 8)
		writeBE(&pic, 0)
		writeBE(&pic, uint32(len(data)))
		pic.Write(data)
		return pic.Bytes()
	}

	backCover := makePic(4, "image/jpeg", []byte{0xff, 0xd8, 0x01})
	frontCover := makePic(3, "image/png", []byte{0x89, 'P', 'N', 'G'})

	b := []byte("fLaC")
	b = append(b, flacBlock(0, false, info)...)
	b = append(b, flacBlock(1, false, nil)...) // 0-byte PADDING block must not abort parsing
	b = append(b, flacBlock(6, false, backCover)...)
	b = append(b, flacBlock(6, true, frontCover)...)

	p := filepath.Join(t.TempDir(), "cover-order.flac")
	writeFile(t, p, b)

	s, err := Read(p)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if s.Duration != 10*time.Hour {
		t.Fatalf("Duration = %v, want 10h", s.Duration)
	}
	if s.PictureMIME != "image/png" || !bytes.Equal(s.Picture, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("expected front cover (type 3) to win over earlier back cover (type 4), got mime=%q len=%d", s.PictureMIME, len(s.Picture))
	}
}

func TestID3v2TruncatedAndUTF16BE(t *testing.T) {
	// Truncated ID3v2 header claiming a huge tag size must not panic.
	truncated := []byte{'I', 'D', '3', 4, 0, 0, 0x01, 0x00, 0x00, 0x00, 'T', 'I', 'T'}
	var s Song
	readID3v2(truncated, &s)

	// ID3v2.4 encoding 2 = UTF-16BE without BOM.
	var utf16be []byte
	utf16be = append(utf16be, 2) // encoding 2
	for _, r := range "夜曲" {
		utf16be = binary.BigEndian.AppendUint16(utf16be, uint16(r))
	}
	if got := id3Text(utf16be); got != "夜曲" {
		t.Fatalf("id3Text(UTF-16BE) = %q, want %q", got, "夜曲")
	}
}

func TestScanSpecialPathsCorruptFilesAndMissingRoot(t *testing.T) {
	dir := t.TempDir()
	specialSub := filepath.Join(dir, "中文 目录 (Deluxe) [FLAC] #1 & More", strings.Repeat("a", 40))
	writeFile(t, filepath.Join(specialSub, "01 - 歌手名 - 歌名 (Live).mp3"), plainMP3())
	writeFile(t, filepath.Join(specialSub, "corrupt.mp3"), []byte("not-actually-an-mp3"))
	writeFile(t, filepath.Join(specialSub, "corrupt.flac"), []byte("fLaC\x00\x00\x00\x10short"))
	writeFile(t, filepath.Join(specialSub, "empty.wav"), nil)
	writeFile(t, filepath.Join(specialSub, "readme.txt"), []byte("ignored"))

	songs, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(songs) != 4 {
		t.Fatalf("Scan returned %d playable-ext files (skipping readme.txt), want 4", len(songs))
	}

	// Missing / disconnected root directory must return an error so callers do not
	// mistake an offline drive for an emptied folder and delete library entries.
	missingDir := filepath.Join(dir, "disconnected-drive")
	if _, err := PathsWithErrors(missingDir, nil); !os.IsNotExist(err) {
		t.Fatalf("PathsWithErrors(missing) err = %v, want os.ErrNotExist", err)
	}
}
