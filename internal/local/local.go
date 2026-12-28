// Package local reads the songs in a folder of the listener's: which files
// are songs, and what their tags say they are.
package local

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Song is a file of the listener's folder, as its tags describe it, or as
// its name does when it has none.
type Song struct {
	Path   string
	Title  string
	Artist string
	// AlbumArtist is the artist of the whole album, as TPE2 or ALBUMARTIST
	// name it: one for all its songs, where Artist names each song's
	// guests too (#347). Artist falls back to it.
	AlbumArtist string
	Album       string
	Duration    time.Duration
	Picture     []byte
	PictureMIME string
	// NeteaseID is the NetEase song the file was downloaded as, which Cloudy
	// writes into what it downloads, or 0.
	NeteaseID int64
	// Track and Disc are where the song sits in its album, as its tags
	// number it, or 0.
	Track, Disc int
	// Lyrics are the lyrics the tags carry, as LRC when they are timed,
	// else as plain lines; empty without.
	Lyrics string

	pictureType byte
	skipPicture bool
}

// LyricsOf returns the lyrics the tags of the song at path carry, or "".
func LyricsOf(path string) string {
	s, err := read(context.Background(), path, true)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(s.Lyrics)
}

// number reads "3" or "3/12", as tags number a track or a disc.
func number(v string) int {
	v, _, _ = strings.Cut(strings.TrimSpace(v), "/")
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// Scan returns the songs in dir, and those below it, in the order of their
// paths. Files it cannot read are left out rather than stopping it.
func Scan(dir string) ([]Song, error) {
	paths, err := Paths(dir)
	if err != nil {
		return nil, err
	}
	songs := make([]Song, 0, len(paths))
	for _, path := range paths {
		s, err := Read(path)
		if err != nil {
			continue
		}
		songs = append(songs, *s)
	}
	return songs, nil
}

// Paths returns the paths of the songs in dir, and those below it, in
// order, without reading them: Read reads each, one at a time, for a large
// folder's covers not to be all in memory at once.
func Paths(dir string) ([]string, error) {
	return PathsWithErrors(dir, nil)
}

// PathsWithErrors also reports inaccessible descendants so callers can
// distinguish a temporary read failure from a deliberately removed file.
func PathsWithErrors(dir string, unavailable func(string, error)) ([]string, error) {
	return PathsContext(context.Background(), dir, unavailable)
}

// PathsContext preserves Paths' ordering and never returns a canceled prefix.
func PathsContext(ctx context.Context, dir string, unavailable func(string, error)) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Case folding a full path on every sort comparison was expensive
	// for mixed-case libraries. Keep one sort key per entry instead.
	type entry struct{ path, key string }
	var files []entry
	err := WalkAudioFiles(ctx, dir, unavailable, func(path string, _ fs.DirEntry) {
		files = append(files, entry{path, strings.ToLower(path)})
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 || ctx.Err() != nil {
		return nil, ctx.Err()
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].key != files[j].key {
			return files[i].key < files[j].key
		}
		return files[i].path < files[j].path
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	paths := make([]string, len(files))
	for i := range files {
		paths[i] = files[i].path
	}
	return paths, nil
}

// WalkAudioFiles visits each audio file as it is found. A caller that sorts
// by metadata can reuse the directory entry without building a path list.
func WalkAudioFiles(ctx context.Context, dir string, unavailable func(string, error), visit func(string, fs.DirEntry)) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if canceled := ctx.Err(); canceled != nil {
			return canceled
		}
		if err != nil {
			if path == dir {
				return err
			}
			if unavailable != nil {
				unavailable(path, err)
			}
			return nil
		}
		if !d.IsDir() && Playable(filepath.Ext(path)) {
			visit(path, d)
		}
		return nil
	})
}

// Read returns the song at path, MP3 or FLAC, with the fallbacks its name
// gives where its tags say nothing.
func Read(path string) (*Song, error) {
	return ReadContext(context.Background(), path)
}

// ReadContext checks cancellation between metadata reads. A filesystem
// request already in progress still has to return.
func ReadContext(ctx context.Context, path string) (*Song, error) {
	return read(ctx, path, false)
}

type contextReaderAt struct {
	ctx context.Context
	r   io.ReaderAt
}

func (r contextReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.ReadAt(p, off)
}

func read(ctx context.Context, path string, skipPicture bool) (*Song, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if ctx.Done() == nil {
		return readFrom(path, f, info.Size(), skipPicture)
	}
	song, err := readFrom(path, contextReaderAt{ctx, f}, info.Size(), skipPicture)
	// Tolerant tag parsers fall back to the filename on read errors.
	// Cancellation must never publish that fallback as a successful read.
	if canceled := ctx.Err(); canceled != nil {
		return nil, canceled
	}
	return song, err
}

// ReadFrom is Read for a song opened by the caller, size bytes long; path
// gives its format and, where its tags say nothing, its name.
func ReadFrom(path string, f io.ReaderAt, size int64) (*Song, error) {
	return readFrom(path, f, size, false)
}

func readFrom(path string, f io.ReaderAt, size int64, skipPicture bool) (*Song, error) {
	s := &Song{Path: path, skipPicture: skipPicture}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		readMP3(f, size, s)
	case ".flac":
		readFLAC(f, size, s)
	case ".wav":
		readWAV(f, size, s)
	case ".m4a", ".m4b":
		readMP4(f, size, s)
	case ".aac":
		readADTS(f, size, s)
	case ".dsf":
		readDSF(f, size, s)
	case ".dff":
		readDFF(f, size, s)
	case ".aif", ".aiff", ".aifc":
		readAIFF(f, size, s)
	case ".wma":
		readWMA(f, size, s)
	default:
		return nil, fmt.Errorf("local: %s is not a song the player plays", path)
	}
	infer(s)
	return s, nil
}

// infer fills what the tags left empty from the file's name.
func infer(s *Song) {
	s.Title = strings.TrimSpace(s.Title)
	s.AlbumArtist = strings.TrimSpace(s.AlbumArtist)
	s.Artist = first(strings.TrimSpace(s.Artist), s.AlbumArtist)
	s.Album = strings.TrimSpace(s.Album)
	base := strings.TrimSpace(strings.TrimSuffix(filepath.Base(s.Path), filepath.Ext(s.Path)))
	if s.Title == "" {
		name := trimTrackNumber(base)
		if s.Artist == "" {
			if artist, title, ok := strings.Cut(name, " - "); ok {
				s.Artist = strings.TrimSpace(artist)
				name = strings.TrimSpace(title)
			}
		}
		s.Title = name
	}
	if s.Title == "" {
		s.Title = base
	}
}

// trimTrackNumber drops a number at the front of a file's name, as
// "01 - " or "01. ", which says where it sits in an album rather than what
// it is.
func trimTrackNumber(name string) string {
	i := 0
	for i < len(name) && i < 3 && name[i] >= '0' && name[i] <= '9' {
		i++
	}
	if i == 0 {
		return name
	}
	rest := name[i:]
	if !strings.HasPrefix(rest, ".") && !strings.HasPrefix(rest, "-") &&
		!strings.HasPrefix(rest, "_") && !strings.HasPrefix(rest, " - ") {
		return name
	}
	rest = strings.TrimLeft(rest, " ._-")
	if rest == "" {
		return name
	}
	return strings.TrimSpace(rest)
}

// readMP3 reads what an ID3v2 tag, or else an ID3v1 one, says of the song,
// and how long it plays.
func readMP3(r io.ReaderAt, size int64, s *Song) {
	start := id3TagSize(r)
	if start > 10 && start < size && start < 64<<20 {
		b := make([]byte, start)
		if got, _ := r.ReadAt(b, 0); int64(got) == int64(len(b)) {
			readID3v2(b, s)
		}
	}
	if s.Title == "" || s.Artist == "" || s.Album == "" {
		readID3v1(r, size, s)
	}
	if s.Duration <= 0 {
		s.Duration = mp3Duration(r, size, start)
	}
}

// id3TagSize returns how many bytes the ID3v2 tag at the start takes, with
// its header, or 0 without one.
func id3TagSize(r io.ReaderAt) int64 {
	h := make([]byte, 10)
	if n, _ := r.ReadAt(h, 0); n < 10 || string(h[:3]) != "ID3" {
		return 0
	}
	n := int64(syncsafe(h[6:10]))
	if h[3] == 4 && h[5]&0x10 != 0 {
		n += 10 // the footer stands after the tag's size, before the audio.
	}
	return 10 + n
}

func readID3v2(b []byte, s *Song) {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return
	}
	version, flags := b[3], b[5]
	end := 10 + syncsafe(b[6:10])
	if end > int64(len(b)) {
		end = int64(len(b))
	}
	b = b[10:end]
	if version < 4 && flags&0x80 != 0 {
		b = deunsynchronize(b)
	}
	off := 0
	if flags&0x40 != 0 && len(b) >= 4 {
		if version >= 4 {
			ext := syncsafe(b[:4])
			if ext < 6 {
				ext = 6
			}
			if ext > int64(len(b)) {
				return
			}
			off = int(ext)
		} else {
			ext := binary.BigEndian.Uint32(b[:4])
			if uint64(ext) > uint64(len(b)-4) {
				return
			}
			off = 4 + int(ext)
		}
	}
	for off >= 0 && off < len(b) {
		if b[off] == 0 {
			break
		}
		idLen, head := 4, 10
		if version == 2 {
			idLen, head = 3, 6
		}
		if off+head > len(b) {
			break
		}
		id := string(b[off : off+idLen])
		var rawSize uint64
		switch {
		case version == 2:
			rawSize = uint64(b[off+3])<<16 | uint64(b[off+4])<<8 | uint64(b[off+5])
		case version >= 4:
			rawSize = uint64(syncsafe(b[off+4 : off+8]))
		default:
			rawSize = uint64(binary.BigEndian.Uint32(b[off+4 : off+8]))
		}
		if rawSize == 0 || rawSize > uint64(len(b)-(off+head)) {
			break
		}
		size := int(rawSize)
		body := b[off+head : off+head+size]
		var f2 byte
		if version >= 3 {
			f2 = b[off+9]
		}
		off += head + size

		// Handle frame-level format flags (ID3v2.3 & ID3v2.4).
		if version == 3 {
			if f2&(0x80|0x40) != 0 {
				// Compressed or encrypted frame: skip safely.
				continue
			}
			if f2&0x20 != 0 {
				// Grouping identity byte precedes body.
				if len(body) < 1 {
					continue
				}
				body = body[1:]
			}
		} else if version >= 4 {
			if f2&(0x08|0x04) != 0 {
				// Compressed or encrypted frame: skip safely.
				continue
			}
			if flags&0x80 != 0 || f2&0x02 != 0 {
				// ID3v2.4 unsynchronization is per-frame.
				body = deunsynchronize(body)
			}
			if f2&0x40 != 0 {
				// Grouping identity byte.
				if len(body) < 1 {
					continue
				}
				body = body[1:]
			}
			if f2&0x01 != 0 {
				// 4-byte Data Length Indicator precedes payload.
				if len(body) < 4 {
					continue
				}
				body = body[4:]
			}
		}
		switch id {
		case "TIT2", "TT2":
			s.Title = first(s.Title, id3Text(body))
		case "TPE1", "TP1":
			s.Artist = first(s.Artist, id3Text(body))
		case "TALB", "TAL":
			s.Album = first(s.Album, id3Text(body))
		case "TPE2", "TP2":
			s.AlbumArtist = first(s.AlbumArtist, id3Text(body))
		case "TRCK", "TRK":
			if s.Track == 0 {
				s.Track = number(id3Text(body))
			}
		case "TPOS", "TPA":
			if s.Disc == 0 {
				s.Disc = number(id3Text(body))
			}
		case "USLT", "ULT":
			if s.Lyrics == "" {
				s.Lyrics = readUSLT(body)
			}
		case "SYLT", "SLT":
			// Timed lyrics win over plain ones.
			if l := readSYLT(body); l != "" {
				s.Lyrics = l
			}
		case "TXXX":
			readTXXX(body, s)
		case "APIC":
			readAPIC(body, s)
		case "PIC":
			readPIC(body, s)
		}
	}
}

func readID3v1(r io.ReaderAt, size int64, s *Song) {
	if size < 128 {
		return
	}
	b := make([]byte, 128)
	if n, _ := r.ReadAt(b, size-128); n < 128 || string(b[:3]) != "TAG" {
		return
	}
	clean := func(b []byte) string {
		return strings.TrimSpace(decodeLegacyBytes(b))
	}
	s.Title = first(s.Title, clean(b[3:33]))
	s.Artist = first(s.Artist, clean(b[33:63]))
	s.Album = first(s.Album, clean(b[63:93]))
}

// id3Text reads a text frame's body, its encoding first.
func id3Text(b []byte) string {
	if len(b) < 1 {
		return ""
	}
	enc, b := b[0], b[1:]
	switch enc {
	case 1:
		return joinID3Values(decodeUTF16(b, true))
	case 2:
		return joinID3Values(decodeUTF16(b, false))
	case 3:
		return joinID3Values(string(b))
	default:
		return decodeLegacyMulti(b)
	}
}

// decodeLegacyBytes decodes ID3v1 or ID3v2 enc==0 bytes: valid UTF-8 stays
// UTF-8, otherwise valid GBK is decoded, falling back to ISO-8859-1 (Latin-1).
func decodeLegacyBytes(b []byte) string {
	b = bytes.TrimRight(b, "\x00")
	if len(b) == 0 {
		return ""
	}
	if utf8.Valid(b) {
		return string(b)
	}
	if decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil && !bytes.ContainsRune(decoded, utf8.RuneError) {
		return string(decoded)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func decodeLegacyMulti(b []byte) string {
	b = bytes.TrimRight(b, "\x00")
	if !bytes.ContainsRune(b, 0) {
		return strings.TrimSpace(decodeLegacyBytes(b))
	}
	parts := bytes.Split(b, []byte{0})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(decodeLegacyBytes(p)); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

func joinID3Values(s string) string {
	s = strings.TrimRight(s, "\x00")
	if !strings.ContainsRune(s, 0) {
		return strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
	}
	parts := strings.Split(s, "\x00")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(strings.TrimPrefix(p, "\ufeff"))
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

func decodeUTF16(b []byte, bom bool) string {
	var order binary.ByteOrder = binary.BigEndian
	if bom {
		order = binary.LittleEndian
		if len(b) >= 2 {
			switch {
			case b[0] == 0xfe && b[1] == 0xff:
				order, b = binary.BigEndian, b[2:]
			case b[0] == 0xff && b[1] == 0xfe:
				b = b[2:]
			}
		}
	}
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = order.Uint16(b[2*i:])
	}
	return strings.TrimRight(string(utf16.Decode(u)), "\x00")
}

// readAPIC reads an ID3v2.3 or 2.4 attached picture: its MIME type, the
// kind of picture, a description, and the picture itself.
func readAPIC(b []byte, s *Song) {
	if len(b) < 4 {
		return
	}
	enc, b := b[0], b[1:]
	i := bytes.IndexByte(b, 0)
	if i < 0 || i+2 > len(b) {
		return
	}
	mime, b := string(b[:i]), b[i+1:]
	typ, b := b[0], b[1:]
	rest, ok := cutDescription(b, enc)
	if !ok {
		return
	}
	setPicture(s, typ, mime, rest)
}

// readPIC reads the same as readAPIC, as ID3v2.2 spells it: a three-letter
// format rather than a MIME type.
func readPIC(b []byte, s *Song) {
	if len(b) < 5 {
		return
	}
	enc, b := b[0], b[1:]
	format, b := string(b[:3]), b[3:]
	typ, b := b[0], b[1:]
	mime := "image/" + strings.ToLower(strings.TrimSpace(format))
	if mime == "image/jpg" {
		mime = "image/jpeg"
	}
	rest, ok := cutDescription(b, enc)
	if !ok {
		return
	}
	setPicture(s, typ, mime, rest)
}

func cutDescription(b []byte, enc byte) ([]byte, bool) {
	if enc == 1 || enc == 2 {
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				return b[i+2:], true
			}
		}
		return nil, false
	}
	i := bytes.IndexByte(b, 0)
	if i < 0 {
		return nil, false
	}
	return b[i+1:], true
}

func setPicture(s *Song, typ byte, mime string, data []byte) {
	if s.skipPicture || len(data) == 0 {
		return
	}
	// The front cover is the one to show, wherever the tag puts it.
	if s.Picture != nil && (s.pictureType == 3 || typ != 3) {
		return
	}
	// Copy to detach from the parent tag buffer.
	s.Picture, s.PictureMIME, s.pictureType = append([]byte(nil), data...), mime, typ
}

func syncsafe(b []byte) int64 {
	if len(b) < 4 {
		return 0
	}
	return int64(b[0]&0x7f)<<21 | int64(b[1]&0x7f)<<14 | int64(b[2]&0x7f)<<7 | int64(b[3]&0x7f)
}

func deunsynchronize(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xff && i+1 < len(b) && b[i+1] == 0 {
			i++
		}
	}
	return out
}

func first(old, next string) string {
	if old != "" {
		return old
	}
	return next
}

// mp3Duration returns how long the MP3 plays: as its Xing or VBRI header
// counts frames, or, without one, as its first frame's bit rate and the
// file's size say.
func mp3Duration(r io.ReaderAt, size, start int64) time.Duration {
	if size <= start {
		return 0
	}
	n := min(int64(128<<10), size-start)
	b := make([]byte, n)
	if got, _ := r.ReadAt(b, start); got < 4 {
		return 0
	}
	for i := 0; i+4 <= len(b); i++ {
		h, ok := parseMP3Header(b[i : i+4])
		if !ok {
			continue
		}
		if i+h.frameLen+4 <= len(b) {
			if _, next := parseMP3Header(b[i+h.frameLen : i+h.frameLen+4]); !next {
				continue
			}
		}
		if d := mp3HeaderDuration(h, b[i:], size-start); d > 0 {
			return d
		}
	}
	return 0
}

type mp3Header struct {
	bitrate    int
	sampleRate int
	samples    int
	frameLen   int
	mono       bool
	mpeg1      bool
}

// parseMP3Header reads an MPEG Layer III frame header.
func parseMP3Header(b []byte) (mp3Header, bool) {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return mp3Header{}, false
	}
	version := (b[1] >> 3) & 3
	layer := (b[1] >> 1) & 3
	if version == 1 || layer != 1 {
		return mp3Header{}, false
	}
	br, sr := int(b[2]>>4), int((b[2]>>2)&3)
	if br == 0 || br == 15 || sr == 3 {
		return mp3Header{}, false
	}
	h := mp3Header{mono: b[3]>>6 == 3, mpeg1: version == 3}
	if h.mpeg1 {
		h.bitrate = [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}[br]
		h.samples = 1152
	} else {
		h.bitrate = [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}[br]
		h.samples = 576
	}
	h.sampleRate = [...]int{44100, 48000, 32000}[sr]
	if version == 2 {
		h.sampleRate /= 2
	} else if version == 0 {
		h.sampleRate /= 4
	}
	h.frameLen = h.samples/8*h.bitrate*1000/h.sampleRate + int((b[2]>>1)&1)
	return h, true
}

// mp3HeaderDuration reads a Xing or VBRI count of frames from the first
// frame, or falls back to its constant bit rate.
func mp3HeaderDuration(h mp3Header, frame []byte, bytes int64) time.Duration {
	side := 32
	if !h.mpeg1 {
		side = 17
	}
	if h.mono {
		side /= 2
	}
	if len(frame) >= 4+side+12 {
		tag := frame[4+side:]
		if string(tag[:4]) == "Xing" || string(tag[:4]) == "Info" {
			if binary.BigEndian.Uint32(tag[4:8])&1 != 0 {
				if frames := int64(binary.BigEndian.Uint32(tag[8:12])); frames > 0 {
					return framesDuration(frames, h)
				}
			}
		}
	}
	if len(frame) >= 4+32+18 && string(frame[4+32:4+32+4]) == "VBRI" {
		if frames := int64(binary.BigEndian.Uint32(frame[4+32+14:])); frames > 0 {
			return framesDuration(frames, h)
		}
	}
	if h.bitrate > 0 && h.sampleRate > 0 {
		return time.Duration(float64(bytes) * 8 * float64(time.Second) / float64(h.bitrate*1000))
	}
	return 0
}

func framesDuration(frames int64, h mp3Header) time.Duration {
	if h.sampleRate <= 0 {
		return 0
	}
	return time.Duration(float64(frames) * float64(h.samples) / float64(h.sampleRate) * float64(time.Second))
}

// readFLAC reads what a FLAC file's stream info, comments and pictures say.
func readFLAC(r io.ReaderAt, size int64, s *Song) {
	off := id3TagSize(r)
	h := make([]byte, 4)
	if n, _ := r.ReadAt(h, off); n < 4 || string(h) != "fLaC" {
		return
	}
	off += 4
	for off+4 <= size {
		if n, _ := r.ReadAt(h, off); n < 4 {
			return
		}
		last := h[0]&0x80 != 0
		typ := h[0] & 0x7f
		n := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		if n < 0 || n > size-(off+4) {
			return
		}
		if n > 0 && (typ == 0 || typ == 4 || typ == 6 && !s.skipPicture) {
			if n > 16<<20 {
				return
			}
			b := make([]byte, n)
			if got, _ := r.ReadAt(b, off+4); int64(got) != n {
				return
			}
			switch typ {
			case 0:
				readStreamInfo(b, s)
			case 4:
				readVorbisComment(b, s)
			case 6:
				readFLACPicture(b, s)
			}
		}
		off += 4 + n
		if last {
			return
		}
	}
}

func readStreamInfo(b []byte, s *Song) {
	if len(b) < 18 {
		return
	}
	x := binary.BigEndian.Uint64(b[10:18])
	rate := int(x >> 44)
	total := int64(x & (1<<36 - 1))
	if rate > 0 && total > 0 {
		s.Duration = time.Duration(total/int64(rate))*time.Second + time.Duration(total%int64(rate))*time.Second/time.Duration(rate)
	}
}

func readVorbisComment(b []byte, s *Song) {
	read := func() (string, bool) {
		if len(b) < 4 {
			return "", false
		}
		u := binary.LittleEndian.Uint32(b[:4])
		if uint64(u) > uint64(len(b)-4) {
			return "", false
		}
		n := int(u)
		v := string(b[4 : 4+n])
		b = b[4+n:]
		return v, true
	}
	if _, ok := read(); !ok {
		return
	}
	if len(b) < 4 {
		return
	}
	count := binary.LittleEndian.Uint32(b[:4])
	b = b[4:]
	for i := uint32(0); i < count; i++ {
		v, ok := read()
		if !ok {
			return
		}
		key, value, found := strings.Cut(v, "=")
		if !found {
			continue
		}
		switch strings.ToUpper(key) {
		case "TITLE":
			s.Title = first(s.Title, value)
		case "ARTIST":
			s.Artist = first(s.Artist, value)
		case "ALBUM":
			s.Album = first(s.Album, value)
		case "ALBUMARTIST", "ALBUM ARTIST":
			s.AlbumArtist = first(s.AlbumArtist, value)
		case "NETEASE_ID":
			s.NeteaseID, _ = strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		case "TRACKNUMBER":
			if s.Track == 0 {
				s.Track = number(value)
			}
		case "DISCNUMBER":
			if s.Disc == 0 {
				s.Disc = number(value)
			}
		case "LYRICS", "UNSYNCEDLYRICS", "UNSYNCED LYRICS", "SYNCEDLYRICS":
			// Timed lyrics win over plain ones.
			if s.Lyrics == "" || !timed(s.Lyrics) && timed(value) {
				s.Lyrics = value
			}
		}
	}
}

func readFLACPicture(b []byte, s *Song) {
	if len(b) < 8 {
		return
	}
	rawTyp := binary.BigEndian.Uint32(b[:4])
	var typ byte
	if rawTyp <= 255 {
		typ = byte(rawTyp)
	}
	mb, b := flacBytes(b[4:])
	mime := string(mb)
	if mime == "" {
		mime = "image/jpeg"
	}
	if _, b = flacBytes(b); b == nil {
		return
	}
	if len(b) < 16 {
		return
	}
	data, _ := flacBytes(b[16:])
	if len(data) == 0 {
		return
	}
	setPicture(s, typ, mime, data)
}

// flacBytes reads a 32-bit length and the bytes after it.
func flacBytes(b []byte) ([]byte, []byte) {
	if len(b) < 4 {
		return nil, nil
	}
	u := binary.BigEndian.Uint32(b[:4])
	if uint64(u) > uint64(len(b)-4) {
		return nil, nil
	}
	n := int(u)
	return b[4 : 4+n], b[4+n:]
}

// readTXXX reads a user text frame: Cloudy keeps the NetEase song a file
// was downloaded as in one, as NETEASE_ID, in Latin-1 or UTF-8.
func readTXXX(b []byte, s *Song) {
	if len(b) < 2 || b[0] != 0 && b[0] != 3 {
		return
	}
	desc, value, ok := bytes.Cut(b[1:], []byte{0})
	if !ok || string(desc) != "NETEASE_ID" {
		return
	}
	s.NeteaseID, _ = strconv.ParseInt(strings.TrimSpace(strings.TrimRight(string(value), "\x00")), 10, 64)
}
