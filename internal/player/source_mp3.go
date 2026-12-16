package player

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/Markio520/Cloudy-Music/internal/netease"
)

// A Xing or Info frame is metadata. Its own bitrate can be quite different
// from the music. Count it in the PCM length because go-mp3 decodes it too.
type mp3Quality struct {
	rate, kbps int
	frames     int64
}

func (q mp3Quality) label() string {
	return fmt.Sprintf("MP3 %d kbps / %d Hz", q.kbps, q.rate)
}

// probeMP3 checks consecutive Layer III frames. At open, read only the
// beginning and use the Xing byte and frame counts for VBR. At EOF, walk
// every frame: the decoder can turn a partial final frame into a clean EOF.
func probeMP3(dl *download, start, size int64, full bool) (mp3Quality, error) {
	var q mp3Quality
	w := window{dl: dl}
	off := start
	var count, declared, musicBytes, sum int64
	var tagged, variable bool
	for full || count < 8 {
		if full && off == size {
			break
		}
		if !full && !dl.waitAt(off, 4) {
			return q, io.ErrUnexpectedEOF
		}
		h := w.at(off, 4)
		if full && size-off == 128 && len(h) == 4 && string(h[:3]) == "TAG" {
			break // trailing ID3v1
		}
		n := frameSize(h)
		if n <= 0 || h[1]&0x18 != 0x18 {
			return q, errQuality
		}
		rate := rates[(h[2]>>2)&3]
		if rate < 44100 || (q.rate != 0 && q.rate != rate) {
			return q, errQuality
		}
		q.rate = rate
		if full && off+int64(n) > size || !full && !dl.waitAt(off, int64(n)) {
			return q, io.ErrUnexpectedEOF
		}
		if off == start {
			// MPEG-1 side information is 17 bytes for mono, 32 for stereo.
			pos := 36
			if h[3]>>6 == 3 {
				pos = 21
			}
			tag := w.at(off+int64(pos), 16)
			if len(tag) == 16 && (string(tag[:4]) == "Xing" || string(tag[:4]) == "Info") {
				tagged, variable = true, string(tag[:4]) == "Xing"
				flags := binary.BigEndian.Uint32(tag[4:])
				if flags&1 != 0 {
					declared = int64(binary.BigEndian.Uint32(tag[8:]))
				}
				if flags&3 == 3 {
					bytes := int64(binary.BigEndian.Uint32(tag[12:]))
					if bytes <= int64(n) || (size > 0 && bytes > size-start) {
						return q, io.ErrUnexpectedEOF
					}
					musicBytes = bytes - int64(n)
				}
				off += int64(n)
				continue
			}
		}
		kbps := bitratesV1[h[2]>>4]
		if count > 0 && !variable && kbps != q.kbps {
			return q, errQuality // no reliable duration for unindexed VBR
		}
		q.kbps = kbps
		sum += int64(kbps)
		count++
		off += int64(n)
	}
	if full {
		if count == 0 || (declared > 0 && declared != count) {
			return q, io.ErrUnexpectedEOF
		}
		q.kbps = int(sum / count)
		q.frames = count * 1152
	} else if declared > 0 {
		q.frames = declared * 1152
		if variable {
			q.kbps = int(musicBytes * 8 * int64(q.rate) / (q.frames * 1000))
			if q.kbps <= 0 || q.kbps > 320 {
				return q, errQuality
			}
		}
	} else {
		if variable || size <= start || size-start > 1<<40 {
			return q, errQuality
		}
		q.frames = (size - start) * 8 * int64(q.rate) / (int64(q.kbps) * 1000)
		return q, nil
	}
	if tagged {
		q.frames += 1152
	}
	return q, nil
}

func openSourceMP3(dl *download, off, durationMS int64, minKbps int) (*netease.Stream, stream, error) {
	return openSourceMP3WithMinDur(dl, off, durationMS, minKbps, 0)
}

func openSourceMP3WithMinDur(dl *download, off, durationMS int64, minKbps int, minDurationMS int64) (*netease.Stream, stream, error) {
	size := dl.totalSize()
	q, err := probeMP3(dl, off, size, false)
	if err != nil {
		// In unrestricted mode (minKbps == 1), still open playable MP3s even if
		// they are unindexed VBR or lack Content-Length, while still rejecting short trials.
		if minKbps == 1 && errors.Is(err, errQuality) {
			s, serr := openMP3Stream(dl, durationMS)
			if serr != nil {
				return nil, nil, serr
			}
			if rate := s.SampleRate(); rate > 0 && s.Len() > 0 {
				actual := s.Len() * 1000 / int64(rate)
				if (minDurationMS > 0 && actual < minDurationMS) || (durationMS > 90000 && actual <= 65000) {
					s.Close()
					return nil, nil, errQuality
				}
			}
			return &netease.Stream{Size: size, Type: "mp3", Level: "standard", SourceQuality: "MP3"}, s, nil
		}
		return nil, nil, err
	}
	ms := q.frames * 1000 / int64(q.rate)
	// Always skip VIP trial / preview clips (e.g. 30s or 60s truncated audio).
	if (minDurationMS > 0 && ms < minDurationMS) || (durationMS > 90000 && ms > 0 && ms <= 65000) {
		return nil, nil, errQuality
	}
	if q.kbps < minKbps || !matchesDuration(ms, durationMS) {
		return nil, nil, errQuality
	}
	// The starvation watch compares delivery with playback speed, just as
	// it does for audio opened by openStream.
	dl.mu.Lock()
	dl.durationMs = ms
	dl.mu.Unlock()
	s, err := openMP3Stream(dl, ms)
	if err != nil {
		return nil, nil, err
	}
	if s.rate != q.rate {
		return nil, nil, errQuality
	}
	s.frames, s.minKbps = q.frames, minKbps
	level := "higher"
	if q.kbps >= 320 {
		level = "exhigh"
	} else if q.kbps < 192 {
		level = "standard"
	}
	return &netease.Stream{Size: size, Type: "mp3", Level: level, SourceQuality: q.label()}, s, nil
}
