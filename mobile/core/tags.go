package core

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/local"
)

// handleReadTags reads the tags of a file the Android side has open. The
// descriptor stays its caller's: it is neither closed nor moved.
func handleReadTags(raw []byte) (any, error) {
	var req struct {
		FD       int    `json:"fd"`
		FileName string `json:"fileName"`
	}
	if err := json.Unmarshal(raw, &req); err != nil || req.FD < 0 {
		return nil, errors.New("读取标签的参数无效")
	}
	f, size, err := borrowFile(req.FD)
	if err != nil {
		return nil, errors.New("无法读取这个文件")
	}
	defer f.Close()
	s, err := local.ReadFrom(req.FileName, f, size)
	if err != nil {
		return nil, errors.New("不支持读取这种格式的标签")
	}
	return map[string]any{
		"title":       s.Title,
		"artist":      s.Artist,
		"albumArtist": s.AlbumArtist,
		"album":       s.Album,
		"durationMs":  s.Duration.Milliseconds(),
		"track":       s.Track,
		"disc":        s.Disc,
		"lyrics":      s.Lyrics,
	}, nil
}

// maxTagCover is the largest picture put into a file; a FLAC block holds 16 MB.
const maxTagCover = 8 << 20

// handleWriteTags puts the tags of a downloaded song into its file, which
// is still the app's own. A cover that is not JPEG or PNG is left out.
func handleWriteTags(raw []byte) (any, error) {
	var req struct {
		Path      string `json:"path"`
		Extension string `json:"extension"`
		Title     string `json:"title"`
		Artist    string `json:"artist"`
		Album     string `json:"album"`
		Lyrics    string `json:"lyrics"`
		CoverPath string `json:"coverPath"`
	}
	if err := json.Unmarshal(raw, &req); err != nil || req.Path == "" {
		return nil, errors.New("写入标签的参数无效")
	}
	tags := download.Tags{Title: req.Title, Artist: req.Artist, Album: req.Album, Lyrics: req.Lyrics}
	if info, err := os.Stat(req.CoverPath); err == nil && info.Size() <= maxTagCover {
		if b, err := os.ReadFile(req.CoverPath); err == nil {
			if kind := http.DetectContentType(b); kind == "image/jpeg" || kind == "image/png" {
				tags.Cover = b
			}
		}
	}
	if err := download.WriteTagsAs(req.Path, "."+req.Extension, tags); err != nil {
		return nil, errors.New("没能写入歌曲信息")
	}
	return map[string]bool{"written": true}, nil
}
