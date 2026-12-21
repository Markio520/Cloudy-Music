package local

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
	"time"
)

type countingReaderAt struct {
	b      []byte
	reads  int
	hitBad bool
	badMin int64
	badMax int64
}

func (c *countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	c.reads++
	if c.badMax > c.badMin && off < c.badMax && off+int64(len(p)) > c.badMin {
		c.hitBad = true
	}
	if off < 0 || off >= int64(len(c.b)) {
		return 0, io.EOF
	}
	n := copy(p, c.b[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func TestReadDFFRejectsMalformedAndParsesValid(t *testing.T) {
	be := binary.BigEndian
	// Malicious negative outer chunk size (-12) must terminate immediately (no infinite loop).
	malOuter := append([]byte("FRM8"), make([]byte, 8)...)
	malOuter = append(malOuter, []byte("DSD ")...)
	malOuter = append(malOuter, []byte("JUNK")...)
	neg12 := int64(-12)
	malOuter = binary.BigEndian.AppendUint64(malOuter, uint64(neg12))
	var s Song
	readDFF(bytesAt(malOuter), int64(len(malOuter)), &s)

	// Malicious negative inner PROP subchunk size (-12) must also terminate immediately.
	var propBad bytes.Buffer
	propBad.WriteString("SND ")
	propBad.WriteString("BAD ")
	binary.Write(&propBad, be, uint64(neg12))
	malInner := append([]byte("FRM8"), make([]byte, 8)...)
	malInner = append(malInner, []byte("DSD ")...)
	malInner = append(malInner, []byte("PROP")...)
	malInner = binary.BigEndian.AppendUint64(malInner, uint64(propBad.Len()))
	malInner = append(malInner, propBad.Bytes()...)
	readDFF(bytesAt(malInner), int64(len(malInner)), &s)

	// Valid DFF with 0-byte PROP subchunk at the end, FS=2822400, CHNL=2, 2 seconds of DSD data.
	var prop bytes.Buffer
	prop.WriteString("SND ")
	prop.WriteString("FS  ")
	binary.Write(&prop, be, uint64(4))
	binary.Write(&prop, be, uint32(2822400))
	prop.WriteString("CHNL")
	binary.Write(&prop, be, uint64(2))
	binary.Write(&prop, be, uint16(2))
	// 0-byte trailing subchunk (<16 bytes left in PROP): must be read cleanly via 12-byte header.
	prop.WriteString("ZERO")
	binary.Write(&prop, be, uint64(0))

	dataBytes := uint64(2822400 * 2 * 2 / 8) // 2s stereo 1-bit
	var dff bytes.Buffer
	dff.WriteString("FRM8")
	binary.Write(&dff, be, uint64(0))
	dff.WriteString("DSD ")
	dff.WriteString("PROP")
	binary.Write(&dff, be, uint64(prop.Len()))
	dff.Write(prop.Bytes())
	dff.WriteString("DSD ")
	binary.Write(&dff, be, dataBytes)
	dff.Write(make([]byte, dataBytes))

	var valid Song
	readDFF(bytesAt(dff.Bytes()), int64(dff.Len()), &valid)
	if valid.Duration != 2*time.Second {
		t.Fatalf("valid DFF duration = %v, want 2s", valid.Duration)
	}
}

func TestID3v24FrameFlagsMultiValueAndLegacyEncoding(t *testing.T) {
	syncsafe4 := func(n int) []byte {
		return []byte{byte(n>>21) & 0x7f, byte(n>>14) & 0x7f, byte(n>>7) & 0x7f, byte(n) & 0x7f}
	}
	v24Frame := func(id string, f2 byte, body []byte) []byte {
		var b bytes.Buffer
		b.WriteString(id)
		b.Write(syncsafe4(len(body)))
		b.Write([]byte{0, f2})
		b.Write(body)
		return b.Bytes()
	}

	// Frame 1: Compressed TIT2 (f2=0x08) -> must be skipped!
	compressedTitle := v24Frame("TIT2", 0x08, append([]byte{0, 0, 0, 4, 3}, []byte("BAD")...))
	// Frame 2: Encrypted TIT2 (f2=0x04) -> must be skipped!
	encryptedTitle := v24Frame("TIT2", 0x04, append([]byte{0x01, 3}, []byte("ENC")...))
	// Frame 3: Unsync (0x02) + DLI (0x01) TIT2 containing 0xFF 0x00 sequence in payload.
	// Real payload: enc=3 + "晴天"
	realTitle := append([]byte{3}, []byte("晴天")...)
	dli := syncsafe4(len(realTitle))
	// Unsync body (inserts 0x00 after 0xFF if any; include DLI + payload).
	titleWithDLI := append(dli, realTitle...)
	unsyncTitle := v24Frame("TIT2", 0x03, titleWithDLI)
	// Frame 4: Multi-value TPE1 separated by NUL bytes in UTF-8.
	multiArtist := v24Frame("TPE1", 0x00, append([]byte{3}, []byte("周杰伦\x00费玉清\x00")...))
	// Frame 5: enc=0 GBK album name ("雨夜").
	gbkAlbum := v24Frame("TALB", 0x00, append([]byte{0}, []byte{0xd3, 0xea, 0xd2, 0xb9}...))
	// Frame 6: enc=0 Latin-1 album artist ("café").
	latin1AA := v24Frame("TPE2", 0x00, append([]byte{0}, []byte("caf\xe9")...))

	body := bytes.Join([][]byte{compressedTitle, encryptedTitle, unsyncTitle, multiArtist, gbkAlbum, latin1AA}, nil)
	tag := append([]byte{'I', 'D', '3', 4, 0, 0}, syncsafe4(len(body))...)
	tag = append(tag, body...)

	var s Song
	readID3v2(tag, &s)
	if s.Title != "晴天" {
		t.Fatalf("Title = %q, want 晴天", s.Title)
	}
	if s.Artist != "周杰伦, 费玉清" {
		t.Fatalf("Artist = %q, want 周杰伦, 费玉清", s.Artist)
	}
	if s.Album != "雨夜" {
		t.Fatalf("Album = %q, want 雨夜 (GBK)", s.Album)
	}
	if s.AlbumArtist != "café" {
		t.Fatalf("AlbumArtist = %q, want café (Latin-1)", s.AlbumArtist)
	}

	// ID3v1 with GBK title and Latin-1 artist.
	id3v1 := make([]byte, 128)
	copy(id3v1[:3], "TAG")
	copy(id3v1[3:33], []byte{0xd3, 0xea, 0xd2, 0xb9}) // 雨夜 GBK
	copy(id3v1[33:63], []byte("caf\xe9"))             // café Latin-1
	copy(id3v1[63:93], []byte("晴天"))                  // UTF-8
	var s1 Song
	readID3v1(bytesAt(id3v1), int64(len(id3v1)), &s1)
	if s1.Title != "雨夜" || s1.Artist != "café" || s1.Album != "晴天" {
		t.Fatalf("ID3v1 = %+v", s1)
	}
}

func TestSetPictureDetachesFromTagBuffer(t *testing.T) {
	bigBuf := make([]byte, 1024)
	copy(bigBuf[100:104], []byte{0xff, 0xd8, 0xff, 0xd9})
	var s Song
	setPicture(&s, 3, "image/jpeg", bigBuf[100:104])
	if cap(s.Picture) >= 100 {
		t.Fatalf("Picture still backed by parent buffer: cap=%d", cap(s.Picture))
	}
	bigBuf[100] = 0x00
	if s.Picture[0] != 0xff {
		t.Fatal("mutating parent buffer altered Picture")
	}
}

func TestReadFLACAndWMASkipUnusedBlocks(t *testing.T) {
	// FLAC with large PADDING block: reader must never read its payload.
	info := make([]byte, 34)
	pad := make([]byte, 8192)
	b := []byte("fLaC")
	b = append(b, flacBlock(0, false, info)...)
	padStart := int64(len(b) + 4)
	b = append(b, flacBlock(1, true, pad)...)
	cr := &countingReaderAt{b: b, badMin: padStart, badMax: padStart + int64(len(pad))}
	var s Song
	readFLAC(cr, int64(len(b)), &s)
	if cr.hitBad {
		t.Fatal("readFLAC read PADDING block payload unnecessarily")
	}

	// WMA with unknown ASF object: reader must skip its body.
	le := binary.LittleEndian
	unknownGUID := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	var obj bytes.Buffer
	obj.Write(unknownGUID)
	binary.Write(&obj, le, uint64(24+4096))
	obj.Write(make([]byte, 4096))
	var wma bytes.Buffer
	wma.Write(asfHeader)
	binary.Write(&wma, le, uint64(30+obj.Len()))
	binary.Write(&wma, le, uint32(1))
	wma.Write([]byte{1, 2})
	unkBodyStart := int64(wma.Len() + 24)
	wma.Write(obj.Bytes())

	crWMA := &countingReaderAt{b: wma.Bytes(), badMin: unkBodyStart, badMax: unkBodyStart + 4096}
	var sw Song
	readWMA(crWMA, int64(wma.Len()), &sw)
	if crWMA.hitBad {
		t.Fatal("readWMA read unknown ASF object payload unnecessarily")
	}
}

func TestReadADTSUsesBufferedReads(t *testing.T) {
	// Build 1000 ADTS frames of 16 bytes each (16000 bytes total), 44100 Hz (index 4).
	frameLen := 16
	frame := make([]byte, frameLen)
	frame[0] = 0xff
	frame[1] = 0xf1
	frame[2] = 4 << 2 // 44100 Hz
	frame[3] = byte((frameLen >> 11) & 3)
	frame[4] = byte((frameLen >> 3) & 0xff)
	frame[5] = byte((frameLen & 7) << 5)
	buf := bytes.Repeat(frame, 1000)

	cr := &countingReaderAt{b: buf}
	var s Song
	readADTS(cr, int64(len(buf)), &s)
	// Expected duration: 1000 * 1024 / 44100 s ≈ 23.21995s
	frames := float64(1000)
	want := time.Duration(frames * 1024 / 44100.0 * float64(time.Second))
	if diff := s.Duration - want; diff < -time.Millisecond || diff > time.Millisecond {
		t.Fatalf("ADTS duration = %v, want ~%v", s.Duration, want)
	}
	// With 64KB buffering, 16KB total should need at most 3 ReadAt calls (id3TagSize + 1 buffer fill).
	if cr.reads > 5 {
		t.Fatalf("readADTS made %d ReadAt calls for 1000 frames, expected buffered <= 5", cr.reads)
	}
}

func TestReadWAVInfoHandlesHugeLengthSafely(t *testing.T) {
	bad := append([]byte("INAM"), 0xff, 0xff, 0xff, 0xff, 'a', 'b')
	var s Song
	readWAVInfo(bad, &s)
	if s.Title != "" {
		t.Fatalf("expected malformed chunk to be ignored, got %q", s.Title)
	}
}
