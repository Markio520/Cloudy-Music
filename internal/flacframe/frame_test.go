package frame

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/flacframe/internal/bits"
	"github.com/Markio520/Cloudy-Music/internal/flacframe/internal/hashutil/crc16"
	"github.com/Markio520/Cloudy-Music/internal/flacframe/internal/hashutil/crc8"
	"github.com/Markio520/Cloudy-Music/internal/flacframe/internal/utf8"
)

func crc8Of(b []byte) byte {
	h := crc8.NewATM()
	h.Write(b)
	return h.Sum8()
}

func crc16Of(b []byte) uint16 {
	h := crc16.NewIBM()
	h.Write(b)
	return h.Sum16()
}

func TestReject16BitBlockSizeOverflow(t *testing.T) {
	// Sync 0xFFF8 (fixed blocksize), blockSize nibble = 0x7 (16-bit blocksize-1),
	// sampleRate nibble = 0x9 (44.1kHz), channels = 0 (mono), bps = 0x4 (16-bit),
	// utf8 frame num = 0x00, 16-bit blockSize-1 = 0xFFFF (invalid, wraps uint16 to 0).
	hdr := []byte{0xFF, 0xF8, 0x79, 0x08, 0x00, 0xFF, 0xFF}
	hdr = append(hdr, crc8Of(hdr))
	if _, err := New(bytes.NewReader(hdr)); err == nil {
		t.Fatal("expected error for 16-bit blockSize 0xFFFF")
	}
}

func TestRejectUTF8Leading0xFF(t *testing.T) {
	if _, err := utf8.Decode(bytes.NewReader([]byte{0xFF})); err == nil {
		t.Fatal("expected error for utf8 leading byte 0xFF")
	}
	// Also via frame header with utf8 frame number 0xFF.
	hdr := []byte{0xFF, 0xF8, 0x19, 0x08, 0xFF}
	hdr = append(hdr, crc8Of(hdr))
	if _, err := New(bytes.NewReader(hdr)); err == nil {
		t.Fatal("expected frame header error for 0xFF UTF-8 frame number")
	}
}

func TestRejectWastedBitsGEBPS(t *testing.T) {
	// Header: fixed blockSize=192 (0x1), 44.1kHz (0x9), mono (0x0), 8-bit (0x1 -> bits 0010), frame 0.
	hdr := []byte{0xFF, 0xF8, 0x19, 0x02, 0x00}
	hdr = append(hdr, crc8Of(hdr))
	// Subframe header: 1 bit pad (0), 6 bits PredConstant (000000), 1 bit hasWasted=1 -> 0x01.
	// Unary k-1=7 => 7 zero bits followed by 1 bit => 0x01, so Wasted = 8 == bps (8).
	frameBytes := append(hdr, 0x01, 0x01, 0x00)
	var crc [2]byte
	binary.BigEndian.PutUint16(crc[:], crc16Of(frameBytes))
	frameBytes = append(frameBytes, crc[:]...)

	if _, err := Parse(bytes.NewReader(frameBytes)); err == nil {
		t.Fatal("expected error when subframe.Wasted >= bps")
	}
}

func TestRejectInvalidPartOrder(t *testing.T) {
	cases := []struct {
		name      string
		blockSize uint8 // 8-bit blocksize-1 (header nibble 0x6)
		order     uint8 // fixed predictor order (0..4)
		partOrder uint8 // 4-bit partition order
	}{
		{"nparts_exceeds_nsamples", 3, 0, 3}, // NSamples=4, nparts=8
		{"not_divisible", 5, 0, 2},           // NSamples=6, nparts=4
		{"part_smaller_than_order", 7, 4, 2}, // NSamples=8, nparts=4 -> partSamples=2 < Order=4
		{"order_exceeds_nsamples", 1, 4, 0},  // NSamples=2 < Order=4
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Fixed blocksize, 8-bit blockSize-1 (0x6), 44.1kHz (0x9), mono (0x0), 8-bit (0x1 -> 0x02), frame 0.
			hdr := []byte{0xFF, 0xF8, 0x69, 0x02, 0x00, tc.blockSize}
			hdr = append(hdr, crc8Of(hdr))
			// Subframe header: 0 | 001xxx (PredFixed, xxx=order) | 0 (no wasted)
			subHdr := byte((0x08 | tc.order) << 1)
			body := []byte{subHdr}
			// Warm-up samples (order bytes for 8-bit bps).
			for range tc.order {
				body = append(body, 0x00)
			}
			// Residual coding method = 00 (rice1), 4-bit partOrder, remaining 2 bits = 0.
			body = append(body, tc.partOrder<<2)
			frameBytes := append(hdr, body...)
			var crc [2]byte
			binary.BigEndian.PutUint16(crc[:], crc16Of(frameBytes))
			frameBytes = append(frameBytes, crc[:]...)

			if _, err := Parse(bytes.NewReader(frameBytes)); err == nil {
				t.Fatalf("%s: expected error for invalid partition order", tc.name)
			}
		})
	}
}

func TestReadUnaryMatchesReference(t *testing.T) {
	// Reference bit-by-bit decoder.
	refUnary := func(br *bits.Reader) (uint64, error) {
		var x uint64
		for {
			b, err := br.Read(1)
			if err != nil {
				return 0, err
			}
			if b == 1 {
				return x, nil
			}
			x++
		}
	}

	patterns := [][]byte{
		{0xFF, 0x80, 0x01, 0x00, 0x00, 0x40, 0x25, 0x00, 0x01, 0xAA, 0x55},
		{0x00, 0x00, 0x00, 0x01},
		{0x80},
		{0x01},
		{0x00, 0x00}, // hits EOF
	}
	for _, pat := range patterns {
		// Also test every initial bit alignment offset (0..7 bits pre-read).
		for pre := uint(0); pre <= 7; pre++ {
			brFast := bits.NewReader(bytes.NewReader(pat))
			brRef := bits.NewReader(bytes.NewReader(pat))
			if pre > 0 {
				v1, e1 := brFast.Read(pre)
				v2, e2 := brRef.Read(pre)
				if v1 != v2 || e1 != e2 {
					t.Fatalf("pre-read mismatch: (%d,%v) vs (%d,%v)", v1, e1, v2, e2)
				}
			}
			for {
				got, err1 := brFast.ReadUnary()
				want, err2 := refUnary(brRef)
				if got != want || (err1 == nil) != (err2 == nil) || (err1 != nil && err1 != err2) {
					t.Fatalf("pat=%x pre=%d: ReadUnary=(%d,%v), ref=(%d,%v)", pat, pre, got, err1, want, err2)
				}
				if err1 != nil {
					break
				}
			}
		}
	}
}

func TestParseValidFLACAndDisconnectCRC8(t *testing.T) {
	// Parse real FLAC frames from player testdata to ensure header CRC-8
	// detachment + fast ReadUnary + CRC-16 check all agree bit-for-bit.
	data, err := os.ReadFile("../player/testdata/seek.flac")
	if err != nil {
		t.Skip("testdata/seek.flac not available:", err)
	}
	if !strings.HasPrefix(string(data), "fLaC") {
		t.Fatal("invalid flac fixture")
	}
	// Skip metadata blocks to locate the first audio frame.
	off := 4
	for {
		last := data[off]&0x80 != 0
		size := int(data[off+1])<<16 | int(data[off+2])<<8 | int(data[off+3])
		off += 4 + size
		if last {
			break
		}
	}
	r := bytes.NewReader(data[off:])
	frames := 0
	for {
		f, err := New(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("frame %d New: %v", frames, err)
		}
		if f.BitsPerSample == 0 {
			f.BitsPerSample = 16
		}
		if err := f.Parse(); err != nil {
			t.Fatalf("frame %d Parse: %v", frames, err)
		}
		frames++
	}
	if frames == 0 {
		t.Fatal("decoded zero frames")
	}
}
