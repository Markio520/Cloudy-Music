package main

import (
	"encoding/json"
	"hash/fnv"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/local"
)

type recording struct {
	name, format string
	cover        string
	track        customsource.Track
	key          string
}

func (s *recording) audioName() string {
	return strconv.FormatInt(s.track.ID, 10) + "." + s.format
}

type catalogue struct {
	rows   []*recording
	byID   map[int64]*recording
	byName map[string]*recording
}

// Numeric names let mirrors agree on IDs explicitly. Other recordings use
// stable positive IDs in the exact integer range of JSON clients. Adding an
// unrelated file must not change any existing IDs or leak local paths.
func songID(stem string) int64 {
	if id, err := strconv.ParseInt(stem, 10, 64); err == nil && id > 0 && strconv.FormatInt(id, 10) == stem {
		return id
	}
	h := fnv.New64a()
	h.Write([]byte(stem))
	return int64(h.Sum64()&((1<<52)-1)) | (1 << 52)
}

func readTags(root *os.Root, name string) *local.Song {
	before, err := root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() {
		return nil
	}
	tags, err := local.Read(filepath.Join(root.Name(), name))
	if err != nil {
		return nil
	}
	after, err := root.Lstat(name)
	if err != nil || !os.SameFile(before, after) {
		return nil
	}
	return tags
}

func scanLibrary(root *os.Root, host string) (*catalogue, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	lib := &catalogue{byID: map[int64]*recording{}, byName: map[string]*recording{}}
	for _, file := range entries {
		name := file.Name()
		ext := filepath.Ext(name)
		format := strings.ToLower(strings.TrimPrefix(ext, "."))
		if format != "flac" && format != "wav" {
			continue
		}
		stem := strings.TrimSuffix(name, ext)
		id := songID(stem)
		if prior := lib.byID[id]; prior != nil && (prior.format == "flac" || format == "wav") {
			continue
		}
		tags := readTags(root, name)
		if tags == nil {
			continue
		}
		tr := customsource.Track{
			ID: id, Title: tags.Title, Artists: []string{}, Album: tags.Album,
			DurationMS: tags.Duration.Milliseconds(), Downloadable: true,
		}
		if tags.Artist != "" {
			tr.Artists = []string{tags.Artist}
		}
		if len(tags.Lyrics) <= 32<<10 {
			tr.Lyrics = tags.Lyrics
		}
		if words := sidecar(root, stem+".lrc", 32<<10); len(words) > 0 {
			tr.Lyrics = strings.TrimPrefix(string(words), "\ufeff")
		}
		var cover string
		for _, ext := range []string{".jpg", ".jpeg", ".png"} {
			if info, err := root.Lstat(stem + ext); err == nil && info.Mode().IsRegular() && info.Size() <= 8<<20 {
				cover = stem + ext
				break
			}
		}
		if cover != "" || len(tags.Picture) > 0 && len(tags.Picture) <= 8<<20 {
			tr.CoverURL = "http://" + host + "/cover/" + strconv.FormatInt(id, 10)
		}
		row := &recording{name: name, format: format, track: tr, cover: cover,
			key: strings.ToLower(tags.Title + " " + tags.Artist + " " + tags.Album + " " + stem + " " + strconv.FormatInt(id, 10))}
		lib.byID[id] = row
	}
	// ReadDir order keeps results stable even across restarts.
	for _, file := range entries {
		name := file.Name()
		id := songID(strings.TrimSuffix(name, filepath.Ext(name)))
		if row := lib.byID[id]; row != nil && row.name == name {
			lib.rows = append(lib.rows, row)
			lib.byName[row.audioName()] = row
		}
	}
	return lib, nil
}

func sidecar(root *os.Root, name string, maxBytes int64) []byte {
	if st, err := root.Lstat(name); err != nil || !st.Mode().IsRegular() || st.Size() > maxBytes {
		return nil
	}
	f, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || int64(len(data)) > maxBytes {
		return nil
	}
	return data
}

// Fetch artwork only when requested, keeping large embedded pictures out
// of memory during browsing.
func (s *recording) serveCover(root *os.Root, w http.ResponseWriter) bool {
	var data []byte
	if s.cover != "" {
		data = sidecar(root, s.cover, 8<<20)
	} else if tags := readTags(root, s.name); tags != nil {
		data = tags.Picture
	}
	typ := http.DetectContentType(data)
	if len(data) > 8<<20 || (typ != "image/jpeg" && typ != "image/png") {
		return false
	}
	w.Header().Set("Content-Type", typ)
	w.Write(data)
	return true
}

func (lib *catalogue) search(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if !readRequest(w, r, &q) {
		return
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 200
	}
	words := strings.Fields(strings.ToLower(q.Query))
	found := make([]json.RawMessage, 0, q.Limit)
	bytesLeft := (4 << 20) - 32
next:
	for _, row := range lib.rows {
		for _, word := range words {
			if !strings.Contains(row.key, word) {
				continue next
			}
		}
		data, err := json.Marshal(row.track)
		if err != nil || len(data)+1 > bytesLeft {
			continue
		}
		found = append(found, data)
		bytesLeft -= len(data) + 1
		if len(found) == q.Limit {
			break
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"tracks": found})
}
