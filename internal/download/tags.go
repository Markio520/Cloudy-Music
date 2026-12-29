package download

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
)

// Tags are what a downloaded song's file says of it, so that it shows as
// itself in other players, and here again if the index is lost.
type Tags struct {
	Title, Artist, Album string
	Lyrics               string // as LRC
	Cover                []byte // JPEG or PNG
	// Track and Disc are where the song sits in its album: its number,
	// and the disc's; 0 where unknown, and then not written.
	Track, Disc           int
	Year, TotalTrackCount int
	// Edit changes only the fields exposed by the local editor. Downloads
	// continue to build a clean tag instead of copying metadata from a source.
	Edit, PreserveYear, PreserveTrack bool
}

// WriteTags writes tags into the MP3 or FLAC file at path, in place of
// those it has: an ID3v2.3 tag, or FLAC's comments and picture. The file
// is written beside it and moved over it, so a failure leaves it whole.
//
// Only the tags are read into memory: the audio, some 50 MB of a lossless
// song, is copied from the file as it is, a piece at a time.
func WriteTags(path string, t Tags) error {
	return WriteTagsAs(path, filepath.Ext(path), t)
}

// WriteTagsAs is WriteTags for a file whose name does not say its format,
// which ext does: ".mp3" or ".flac".
func WriteTagsAs(path, ext string, t Tags) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	ext = strings.ToLower(ext)
	if ext != ".mp3" && ext != ".flac" {
		return errors.New("download: not an MP3 or a FLAC")
	}
	head, err := headOf(f, info.Size(), ext == ".flac")
	if err != nil {
		return err
	}
	if t.Edit {
		if int64(len(head)) >= info.Size() {
			return io.ErrUnexpectedEOF
		}
		if ext == ".mp3" {
			var audio [4]byte
			if _, err := f.ReadAt(audio[:], int64(len(head))); err != nil || audio[0] != 0xff || audio[1]&0xe6 != 0xe2 {
				return errors.New("download: missing MPEG layer III frame")
			}
		}
	}
	var out []byte
	if ext == ".mp3" {
		out, err = tagMP3(head, t)
	} else {
		out, err = tagFLAC(head, t)
	}
	if err != nil {
		return err
	}
	w, err := os.CreateTemp(filepath.Dir(path), ".tagging-*.tmp")
	if err != nil {
		return err
	}
	tmp := w.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	_, err = w.Write(out)
	if err == nil {
		_, err = io.Copy(w, io.NewSectionReader(f, int64(len(head)), info.Size()-int64(len(head))))
	}
	if err == nil {
		if perm := info.Mode().Perm(); perm != 0 {
			err = w.Chmod(perm)
		}
	}
	if err == nil {
		err = w.Sync()
	}
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	_ = f.Close()
	if err != nil {
		return err
	}
	if err := atomicfile.Replace(tmp, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// headOf reads what of a file comes before its audio: its ID3 tag, and a
// FLAC's mark and metadata blocks.
func headOf(r io.ReaderAt, size int64, flac bool) ([]byte, error) {
	at := func(off, n int64) ([]byte, error) {
		if off < 0 || n < 0 || n > size-off || n > 64<<20 {
			return nil, io.ErrUnexpectedEOF
		}
		b := make([]byte, n)
		_, err := r.ReadAt(b, off)
		return b, err
	}
	var end int64
	if h, err := at(0, 10); err == nil && string(h[:3]) == "ID3" {
		end = 10 + (int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f))
		if h[5]&0x10 != 0 {
			end += 10 // a footer
		}
	}
	if flac {
		mark, err := at(end, 4)
		if err != nil || string(mark) != "fLaC" {
			return nil, errors.New("download: not a FLAC file")
		}
		p := end + 4
		for {
			h, err := at(p, 4)
			if err != nil {
				return nil, err
			}
			p += 4 + (int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3]))
			if h[0]&0x80 != 0 {
				break
			}
		}
		end = p
	}
	return at(0, end)
}

// LyricsPath is where the .lrc of the song at path is kept: beside it, by
// the same name, as players look for it.
func LyricsPath(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc"
}

// coverMIME says what the picture b is.
func coverMIME(b []byte) string {
	if bytes.HasPrefix(b, []byte("\x89PNG")) {
		return "image/png"
	}
	return "image/jpeg"
}

// id3Len returns the length of the ID3v2 tag at the start of b, or 0.
func id3Len(b []byte) int {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	n := int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f)
	n += 10
	if b[5]&0x10 != 0 {
		n += 10 // a footer
	}
	return min(n, len(b))
}

func (t Tags) trackText() string {
	number := strconv.Itoa(t.Track)
	if t.TotalTrackCount >= t.Track {
		number += "/" + strconv.Itoa(t.TotalTrackCount)
	}
	return number
}

// ID3v2.4 uses syncsafe lengths for individual frames as well as the header.
func syncsafeSize(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// Keep raw frames in their original ID3 version. Reject layouts that would
// require decoding extended headers, tag-level unsynchronisation or a footer.
func keepFrames(w *bytes.Buffer, src []byte, t Tags) error {
	if len(src) < 10 || (src[3] != 3 && src[3] != 4) || src[4] != 0 || src[5] != 0 ||
		!bytes.Equal(src[6:10], syncsafeSize(len(src)-10)) {
		return errors.New("download: unsupported ID3 header")
	}
	for b := src[10:]; len(b) != 0; {
		if b[0] == 0 && len(bytes.Trim(b, "\x00")) == 0 {
			break
		}
		if len(b) < 10 {
			return io.ErrUnexpectedEOF
		}
		n := int(binary.BigEndian.Uint32(b[4:8]))
		if src[3] == 4 {
			n = int(b[4])<<21 | int(b[5])<<14 | int(b[6])<<7 | int(b[7])
			if !bytes.Equal(b[4:8], syncsafeSize(n)) {
				return errors.New("download: invalid ID3 frame size")
			}
		}
		if n <= 0 || n > len(b)-10 {
			return io.ErrUnexpectedEOF
		}
		keep := true
		switch string(b[:4]) {
		case "TIT2", "TPE1", "TALB":
			keep = false
		case "TYER", "TDRC":
			keep = t.PreserveYear
		case "TRCK":
			keep = t.PreserveTrack
		case "APIC":
			if len(t.Cover) != 0 {
				body := b[10 : 10+n]
				end := bytes.IndexByte(body[1:], 0)
				if end < 0 || end+2 >= len(body) || b[9] != 0 {
					return errors.New("download: unsupported ID3 picture")
				}
				keep = body[end+2] != 3
			}
		}
		if keep {
			w.Write(b[:10+n])
		}
		b = b[10+n:]
	}
	return nil
}

func tagMP3(src []byte, t Tags) ([]byte, error) {
	var frames bytes.Buffer
	version := byte(3)
	if t.Edit && len(src) != 0 {
		if err := keepFrames(&frames, src, t); err != nil {
			return nil, err
		}
		version = src[3]
	}
	text := func(id, s string) {
		if s == "" {
			return
		}
		frame(&frames, version, id, append([]byte{1}, utf16BOM(s)...))
	}
	text("TIT2", t.Title)
	text("TPE1", t.Artist)
	text("TALB", t.Album)
	if t.Year > 0 && !t.PreserveYear {
		id := "TYER"
		if version == 4 {
			id = "TDRC"
		}
		text(id, strconv.Itoa(t.Year))
	}
	if t.Track > 0 && !t.PreserveTrack {
		text("TRCK", t.trackText())
	}
	if t.Disc > 0 {
		text("TPOS", strconv.Itoa(t.Disc))
	}
	if t.Lyrics != "" && !t.Edit {
		// Encoding, language, an empty description, the text.
		body := append([]byte{1}, "XXX"...)
		body = append(body, utf16BOM("")...)
		body = append(body, utf16BOM(t.Lyrics)...)
		frame(&frames, version, "USLT", body)
	}
	if len(t.Cover) > 0 {
		// Encoding, MIME type, the front cover, no description, the picture.
		body := append([]byte{0}, coverMIME(t.Cover)...)
		body = append(body, 0, 3, 0)
		body = append(body, t.Cover...)
		frame(&frames, version, "APIC", body)
	}
	size := frames.Len()
	if size >= 1<<28 {
		return nil, errors.New("download: ID3 too large")
	}
	out := make([]byte, 0, 10+size)
	out = append(out, 'I', 'D', '3', version, 0, 0)
	out = append(out, syncsafeSize(size)...)
	out = append(out, frames.Bytes()...)
	return out, nil
}

func frame(w *bytes.Buffer, version byte, id string, body []byte) {
	w.WriteString(id)
	if version == 4 {
		w.Write(syncsafeSize(len(body)))
	} else {
		binary.Write(w, binary.BigEndian, uint32(len(body)))
	}
	w.Write([]byte{0, 0})
	w.Write(body)
}

// utf16BOM is s in UTF-16 with its byte order mark, ended by a zero.
func utf16BOM(s string) []byte {
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return append(out, 0, 0)
}

// Preserve duplicate and custom Vorbis fields byte-for-byte, including
// lyrics, ReplayGain and album artist. Names are case insensitive.
func keepComments(b []byte, t Tags) ([][]byte, error) {
	if len(b) < 4 {
		return nil, io.ErrUnexpectedEOF
	}
	count := binary.LittleEndian.Uint32(b)
	b = b[4:]
	var fields [][]byte
	for range count {
		if len(b) < 4 {
			return nil, io.ErrUnexpectedEOF
		}
		n := int(binary.LittleEndian.Uint32(b))
		b = b[4:]
		if n < 0 || n > len(b) {
			return nil, io.ErrUnexpectedEOF
		}
		field := b[:n]
		b = b[n:]
		key, _, _ := bytes.Cut(field, []byte("="))
		switch strings.ToUpper(string(key)) {
		case "TITLE", "ARTIST", "ALBUM":
			continue
		case "YEAR", "DATE":
			if !t.PreserveYear {
				continue
			}
		case "TRACKNUMBER", "TRACK":
			if !t.PreserveTrack {
				continue
			}
		}
		fields = append(fields, field)
	}
	if len(b) != 0 {
		return nil, errors.New("download: trailing FLAC comment data")
	}
	return fields, nil
}

func tagFLAC(src []byte, t Tags) ([]byte, error) {
	off := id3Len(src)
	if len(src) < off+4 || string(src[off:off+4]) != "fLaC" {
		return nil, errors.New("download: not a FLAC file")
	}
	p := off + 4
	var keep [][]byte // whole blocks, header and all
	var vendor []byte
	var fields [][]byte
	for {
		if p+4 > len(src) {
			return nil, io.ErrUnexpectedEOF
		}
		last := src[p]&0x80 != 0
		typ := src[p] & 0x7f
		n := int(src[p+1])<<16 | int(src[p+2])<<8 | int(src[p+3])
		if p+4+n > len(src) {
			return nil, io.ErrUnexpectedEOF
		}
		block := src[p : p+4+n]
		switch typ {
		case 4: // the comments: their vendor stays
			if t.Edit && vendor != nil {
				return nil, errors.New("download: multiple FLAC comment blocks")
			}
			if n >= 4 {
				vlu := binary.LittleEndian.Uint32(block[4:8])
				if uint64(vlu) <= uint64(len(block)-8) {
					vendor = block[8 : 8+int(vlu)]
				}
			}
			if t.Edit {
				if vendor == nil {
					return nil, io.ErrUnexpectedEOF
				}
				var err error
				fields, err = keepComments(block[8+len(vendor):], t)
				if err != nil {
					return nil, err
				}
			}
		case 6: // replace only a front cover; keep booklets and other artwork
			if t.Edit && (len(t.Cover) == 0 || n < 4 || binary.BigEndian.Uint32(block[4:]) != 3) {
				keep = append(keep, block)
			}
		case 1: // padding
		default:
			keep = append(keep, block)
		}
		p += 4 + n
		if last {
			break
		}
	}
	if len(keep) == 0 || keep[0][0]&0x7f != 0 {
		return nil, errors.New("download: FLAC without stream info")
	}
	if vendor == nil {
		vendor = []byte("Cloudy")
	}
	var comments bytes.Buffer
	binary.Write(&comments, binary.LittleEndian, uint32(len(vendor)))
	comments.Write(vendor)
	add := func(k, v string) {
		if v != "" {
			fields = append(fields, []byte(k+"="+v))
		}
	}
	add("TITLE", t.Title)
	add("ARTIST", t.Artist)
	add("ALBUM", t.Album)
	if t.Year > 0 && !t.PreserveYear {
		add("DATE", strconv.Itoa(t.Year))
	}
	if t.Track > 0 && !t.PreserveTrack {
		add("TRACKNUMBER", t.trackText())
	}
	if t.Disc > 0 {
		add("DISCNUMBER", strconv.Itoa(t.Disc))
	}
	if !t.Edit {
		add("LYRICS", t.Lyrics)
	}
	binary.Write(&comments, binary.LittleEndian, uint32(len(fields)))
	for _, f := range fields {
		binary.Write(&comments, binary.LittleEndian, uint32(len(f)))
		comments.Write(f)
	}
	if comments.Len() >= 1<<24 {
		return nil, errors.New("download: FLAC comments too large")
	}
	blocks := append([][]byte(nil), keep...)
	blocks = append(blocks, flacBlock(4, comments.Bytes()))
	if len(t.Cover) > 0 {
		var pic bytes.Buffer
		mime := coverMIME(t.Cover)
		binary.Write(&pic, binary.BigEndian, uint32(3)) // the front cover
		binary.Write(&pic, binary.BigEndian, uint32(len(mime)))
		pic.WriteString(mime)
		binary.Write(&pic, binary.BigEndian, uint32(0)) // no description
		pic.Write(make([]byte, 16))                     // size and colors, unknown
		binary.Write(&pic, binary.BigEndian, uint32(len(t.Cover)))
		pic.Write(t.Cover)
		if pic.Len() >= 1<<24 {
			return nil, errors.New("download: FLAC picture too large")
		}
		blocks = append(blocks, flacBlock(6, pic.Bytes()))
	}
	out := make([]byte, 0, len(src)+len(t.Cover)+len(t.Lyrics)+1024)
	if t.Edit {
		out = append(out, src[:off]...)
	}
	out = append(out, "fLaC"...)
	for i, b := range blocks {
		h := b[0] & 0x7f
		if i == len(blocks)-1 {
			h |= 0x80
		}
		out = append(out, h)
		out = append(out, b[1:]...)
	}
	return append(out, src[p:]...), nil
}

// flacBlock is a metadata block of type typ holding body.
func flacBlock(typ byte, body []byte) []byte {
	n := len(body)
	return append([]byte{typ, byte(n >> 16), byte(n >> 8), byte(n)}, body...)
}
