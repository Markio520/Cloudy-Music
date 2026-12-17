package app

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

// A chunk includes the length, four-byte type, payload, and checksum.
func splitPNGChunk(data []byte) (chunk, rest []byte) {
	if len(data) < 12 {
		return nil, nil
	}
	size := binary.BigEndian.Uint32(data)
	if uint64(size) > uint64(len(data)-12) {
		return nil, nil
	}
	end := int(size) + 12
	return data[:end], data[end:]
}

func validPNGChunkCRC(chunk []byte) bool {
	return crc32.ChecksumIEEE(chunk[4:len(chunk)-4]) == binary.BigEndian.Uint32(chunk[len(chunk)-4:])
}

// Some CDN PNGs carry palette transparency alongside full per-pixel alpha.
// Remove the redundant chunk only for alpha color types and a valid checksum.
func stripPNGAlphaTransparency(data []byte) []byte {
	if !bytes.HasPrefix(data, []byte(pngSignature)) {
		return data
	}
	const signatureLen = len(pngSignature)
	header, rest := splitPNGChunk(data[signatureLen:])
	if len(header) != 25 || string(header[4:8]) != "IHDR" || (header[17] != 4 && header[17] != 6) {
		return data
	}
	var clean []byte
	for len(rest) > 0 {
		chunk, tail := splitPNGChunk(rest)
		if chunk == nil || string(chunk[4:8]) == "IDAT" {
			break
		}
		if string(chunk[4:8]) == "tRNS" && validPNGChunkCRC(chunk) {
			if clean == nil {
				clean = append([]byte(nil), data[:len(data)-len(rest)]...)
			}
		} else if clean != nil {
			clean = append(clean, chunk...)
		}
		rest = tail
	}
	if clean != nil {
		return append(clean, rest...)
	}
	return data
}
