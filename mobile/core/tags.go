package core

import (
	"encoding/json"
	"errors"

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
