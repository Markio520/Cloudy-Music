package core

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// handleTextDecode reads the text of a file by the rules lyrics files follow: its
// byte order mark, else UTF-8, else GB18030.
func handleTextDecode(raw []byte) (any, error) {
	var req struct {
		Base64 []byte `json:"base64"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("文件内容编码无效")
	}
	return map[string]string{"text": lyrics.Decode(req.Base64)}, nil
}

func handlePlaylistParse(raw []byte) (any, error) {
	var req struct {
		Input    string `json:"input"`
		Base64   []byte `json:"base64"`
		FileName string `json:"fileName"`
		Name     string `json:"name"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("歌单导入参数解析失败")
	}
	if len(req.Base64) == 0 {
		return playlistimport.ParseWithName(req.Input, req.Name)
	}
	data := req.Base64
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		data = []byte(lyrics.Decode(data))
	}
	preview, err := playlistimport.ParseBytes(data, req.FileName)
	if err == nil && strings.TrimSpace(preview.Name) == "" {
		preview.Name = strings.TrimSpace(req.Name)
	}
	return preview, err
}

func handlePlaylistMatch(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Entries []playlistimport.Entry `json:"entries"`
		Tracks  []struct {
			SourceID   string `json:"sourceId"`
			SourceKey  string `json:"sourceKey"`
			Title      string `json:"title"`
			Artist     string `json:"artist"`
			Album      string `json:"album"`
			DurationMS int64  `json:"durationMs"`
			Path       string `json:"path"`
		} `json:"tracks"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("匹配参数解析失败")
	}
	tracks := make([]playlistimport.LibraryTrack, len(req.Tracks))
	for i, t := range req.Tracks {
		tracks[i] = playlistimport.LibraryTrack{
			SourceID: t.SourceID, SourceKey: t.SourceKey, Title: t.Title,
			Artists: playlistimport.SplitArtists(t.Artist), Album: t.Album,
			DurationMS: t.DurationMS, Path: t.Path,
		}
	}
	index := playlistimport.NewLibraryIndex(tracks)
	out := make([]playlistimport.LibraryMatch, len(req.Entries))
	for i, e := range req.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[i] = index.Match(e)
	}
	return map[string]any{"matches": out}, nil
}

type exportTrack struct {
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	DurationMS int64  `json:"durationMs"`
	// Path is where another player can look for the file: a file name or a
	// path below the music folder. Empty when there is none.
	Path      string `json:"path"`
	SourceID  string `json:"sourceId"`
	SourceKey string `json:"sourceKey"`
}

func handlePlaylistExport(raw []byte) (any, error) {
	var req struct {
		Name   string        `json:"name"`
		Format string        `json:"format"`
		Tracks []exportTrack `json:"tracks"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("歌单导出参数解析失败")
	}
	format := strings.ToLower(strings.TrimSpace(req.Format))
	skipped := 0
	for i := range req.Tracks {
		req.Tracks[i].Path = portablePath(req.Tracks[i].Path)
		if format == "m3u8" && req.Tracks[i].Path == "" {
			skipped++
		}
	}
	var content, mime string
	var err error
	switch format {
	case "m3u8":
		content, mime = exportM3U8(req.Name, req.Tracks), "audio/x-mpegurl"
	case "csv":
		content, err = exportCSV(req.Tracks)
		mime = "text/csv"
	case "json":
		content, err = exportJSON(req.Name, req.Tracks)
		mime = "application/json"
	default:
		return nil, fmt.Errorf("不支持的导出格式: %s", req.Format)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"content":   content,
		"mimeType":  mime,
		"extension": format,
		"count":     len(req.Tracks) - skipped,
		"skipped":   skipped,
	}, nil
}

// portablePath drops addresses that mean nothing outside this app.
func portablePath(path string) string {
	path = oneLine(path)
	low := strings.ToLower(path)
	if strings.HasPrefix(low, "content:") || strings.HasPrefix(low, "file:") {
		return ""
	}
	return path
}

func oneLine(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(s))
}

func exportM3U8(name string, tracks []exportTrack) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	if name = oneLine(name); name != "" {
		fmt.Fprintf(&b, "#PLAYLIST:%s\n", name)
	}
	for _, t := range tracks {
		seconds := int64(-1)
		if t.DurationMS > 0 {
			seconds = t.DurationMS / 1000
		}
		label := oneLine(t.Title)
		if artist := oneLine(t.Artist); artist != "" {
			label = artist + " - " + label
		}
		if t.Path == "" {
			fmt.Fprintf(&b, "# 跳过（无路径）: %s\n", label)
			continue
		}
		fmt.Fprintf(&b, "#EXTINF:%d,%s\n", seconds, label)
		// A line starting with # would be read as a comment.
		if strings.HasPrefix(t.Path, "#") {
			t.Path = "./" + t.Path
		}
		b.WriteString(t.Path + "\n")
	}
	return b.String()
}

func exportCSV(tracks []exportTrack) (string, error) {
	var b strings.Builder
	b.WriteString("\ufeff") // Excel takes a file without it for the local code page.
	w := csv.NewWriter(&b)
	rows := [][]string{{"Title", "Artist", "Album", "DurationMs", "SourceId", "SourceKey", "Path"}}
	for _, t := range tracks {
		row := []string{t.Title, t.Artist, t.Album, strconv.FormatInt(t.DurationMS, 10), t.SourceID, t.SourceKey, t.Path}
		for i := range row {
			row[i] = playlistimport.QuoteCSVText(row[i])
		}
		rows = append(rows, row)
	}
	err := w.WriteAll(rows)
	return b.String(), err
}

func exportJSON(name string, tracks []exportTrack) (string, error) {
	doc := playlistimport.ExportDocument{
		Format:  playlistimport.ExportFormatName,
		Version: playlistimport.ExportVersion,
		Name:    name,
		Tracks:  make([]playlistimport.ExportTrack, len(tracks)),
	}
	for i, t := range tracks {
		doc.Tracks[i] = playlistimport.ExportTrack{
			Title: t.Title, Artists: playlistimport.SplitArtists(t.Artist), Album: t.Album,
			DurationMS: t.DurationMS, SourceID: t.SourceID, SourceKey: t.SourceKey, Path: t.Path,
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	return string(out), err
}
