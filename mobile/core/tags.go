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

// Android supplies a private staging file for both downloads and local edits.
func handleWriteTags(raw []byte) (any, error) {
	var req struct {
		Path            string `json:"path"`
		Extension       string `json:"extension"`
		Title           string `json:"title"`
		Artist          string `json:"artist"`
		Album           string `json:"album"`
		Lyrics          string `json:"lyrics"`
		CoverPath       string `json:"coverPath"`
		Year            int    `json:"year"`
		TrackNumber     int    `json:"trackNumber"`
		TotalTrackCount int    `json:"totalTrackCount"`
		Edit            bool   `json:"edit"`
		PreserveYear    bool   `json:"preserveYear"`
		PreserveTrack   bool   `json:"preserveTrack"`
	}
	if err := json.Unmarshal(raw, &req); err != nil || req.Path == "" {
		return nil, errors.New("写入标签的参数无效")
	}
	tags := download.Tags{
		Title: req.Title, Artist: req.Artist, Album: req.Album, Lyrics: req.Lyrics,
		Year: req.Year, Track: req.TrackNumber, TotalTrackCount: req.TotalTrackCount,
		Edit: req.Edit, PreserveYear: req.PreserveYear, PreserveTrack: req.PreserveTrack,
	}
	if info, err := os.Stat(req.CoverPath); err == nil && info.Size() <= maxTagCover {
		if b, err := os.ReadFile(req.CoverPath); err == nil {
			if kind := http.DetectContentType(b); kind == "image/jpeg" || kind == "image/png" {
				tags.Cover = b
			}
		}
	}
	if req.Edit && req.CoverPath != "" && len(tags.Cover) == 0 {
		return nil, errors.New("封面须为不超过 8 MB 的 JPEG 或 PNG 图片")
	}
	if err := download.WriteTagsAs(req.Path, "."+req.Extension, tags); err != nil {
		if req.Edit {
			return nil, errors.New("无法安全编辑这个文件，请检查 MP3 或 FLAC 标签格式和存储空间")
		}
		return nil, errors.New("没能写入歌曲信息")
	}
	return map[string]bool{"written": true}, nil
}
