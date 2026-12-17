package local

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Previously tagged MP3 and FLAC files keep their explicit IDs for index recovery.
func TestLegacyDownloadTags(t *testing.T) {
	const want = 9223372036854775806
	var mp3, flac Song
	readTXXX([]byte("\x03NETEASE_ID\x009223372036854775806"), &mp3)
	var b bytes.Buffer
	value := "NETEASE_ID=9223372036854775806"
	for _, n := range []uint32{0, 1, uint32(len(value))} {
		binary.Write(&b, binary.LittleEndian, n)
	}
	b.WriteString(value)
	readVorbisComment(b.Bytes(), &flac)
	if mp3.NeteaseID != want || flac.NeteaseID != want {
		t.Fatalf("legacy IDs: %d %d", mp3.NeteaseID, flac.NeteaseID)
	}
}
