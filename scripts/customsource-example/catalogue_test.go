package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// Named files keep their IDs when the folder changes. A search reveals only
// metadata and same-origin links, never a filesystem path.
func TestNamedRecording(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// One second of 16-bit stereo silence.
	b := make([]byte, 44+44100*4)
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	copy(b[36:], "data")
	for offset, n := range map[int]int{4: len(b) - 8, 16: 16, 24: 44100, 28: 44100 * 4, 40: len(b) - 44} {
		binary.LittleEndian.PutUint32(b[offset:], uint32(n))
	}
	b[20], b[22], b[32], b[34] = 1, 2, 4, 16
	const stem = "乐队 - My Song"
	write(stem+".WAV", b)
	write(stem+".lrc", []byte("\ufeff[00:00]首句"))
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	write(stem+".png", cover.Bytes())
	h := testLibrary(t, dir)
	search := func(h http.Handler) customsource.Track {
		t.Helper()
		res := request(h, "POST", "/search", `{"query":"SONG 乐队","limit":5}`)
		var got struct{ Tracks []customsource.Track }
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &got) != nil || len(got.Tracks) != 1 {
			t.Fatalf("search %d %s", res.Code, res.Body)
		}
		return got.Tracks[0]
	}
	tr := search(h)
	if tr.Title != "My Song" || strings.Join(tr.Artists, "") != "乐队" || tr.DurationMS != 1000 || tr.ID <= 0 || tr.Lyrics != "[00:00]首句" || !tr.Downloadable {
		t.Fatalf("metadata %+v", tr)
	}
	id := strconv.FormatInt(tr.ID, 10)
	path := "/cover/" + id
	if tr.CoverURL != "http://"+testHost+path {
		t.Fatalf("cover %q", tr.CoverURL)
	}
	if res := request(h, "GET", path, ""); res.Code != 200 || res.Header().Get("Content-Type") != "image/png" || !bytes.Equal(res.Body.Bytes(), cover.Bytes()) {
		t.Fatalf("cover %d", res.Code)
	}
	res := request(h, "POST", "/resolve", `{"id":`+id+`}`)
	var r customsource.Result
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &r) != nil || !r.Downloadable || r.URL != "http://"+testHost+"/audio/"+id+".wav" {
		t.Fatalf("resolver %d %s", res.Code, res.Body)
	}
	if res := request(h, "GET", "/audio/"+id+".wav", ""); res.Code != 200 || !bytes.Equal(res.Body.Bytes(), b) {
		t.Fatalf("audio %d", res.Code)
	}
	write("000 another.wav", b)
	if updated := search(testLibrary(t, dir)); updated.ID != tr.ID {
		t.Fatalf("unstable id %d -> %d", tr.ID, updated.ID)
	}
}
