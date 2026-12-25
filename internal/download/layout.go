package download

import (
	"context"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Layout is how downloads are put in the download folder: Folder, the
// folders a song goes in, and Name, what its file is called, each a
// template of the song's details (#83). Folder's "/" parts folders; empty,
// songs go in the folder itself. Name empty is DefaultName.
//
//	{title}  the song's name
//	{artist} its artists, "A, B"; in Folder, the first alone
//	{album}  its album
//	{track}  its number in the album, two digits
//	{disc}   its disc's
type Layout struct {
	Folder string
	Name   string
}

// DefaultName is what a song's file was always called.
const DefaultName = "{artist} - {title}"

// The presets the settings offer, the first of each the default.
var (
	FolderPresets = []string{"", "{artist}", "{artist}/{album}", "{album}"}
	NamePresets   = []string{DefaultName, "{title} - {artist}", "{track} - {title}", "{title}"}
)

// maxRel is how long a song's path in the download folder may run, in
// characters, so as to stay well under Windows' 260 with the folder's own.
const maxRel = 160

// RelPath is where tr, of format ext, goes in the download folder by l: its
// folders and file name, joined by the system's separator. A template that
// says nothing of the song, or leaves a path too long, falls back to the
// folder itself and DefaultName.
func (l Layout) RelPath(tr model.Track, ext string) string {
	ext = tidy(clean(strings.TrimPrefix(strings.ToLower(ext), ".")))
	name := strings.TrimSpace(l.Name)
	if name == "" {
		name = DefaultName
	}
	file := fill(name, tr, false)
	if file == "" {
		file = fill(DefaultName, tr, false)
	}
	parts := []string{}
	for _, seg := range strings.Split(strings.ReplaceAll(l.Folder, "\\", "/"), "/") {
		if seg = strings.TrimSpace(seg); seg == "" {
			continue
		}
		if f := fill(seg, tr, true); f != "" {
			parts = append(parts, guardReservedName(room{60, nameBytes}.cut(f)))
		}
	}
	parts = append(parts, guardReservedName(stemRoom(ext).cut(file))+"."+ext)
	rel := filepath.Join(parts...)
	if !isSafeRelPath(rel) || utf8.RuneCountInString(rel) > maxRel {
		return FileName(tr, ext)
	}
	return rel
}

// isSafeRelPath reports whether rel is a non-empty relative path that stays
// strictly inside an arbitrary base directory without path traversal.
func isSafeRelPath(rel string) bool {
	if rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return false
	}
	base := filepath.Clean(string(filepath.Separator) + "cloudy-root")
	joined := filepath.Join(base, rel)
	r, err := filepath.Rel(base, joined)
	if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return false
	}
	return true
}

// withinDir reports whether target lies inside baseDir (or equals baseDir).
func withinDir(baseDir, target string) bool {
	absBase, err1 := filepath.Abs(baseDir)
	absTarget, err2 := filepath.Abs(target)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// fill is a template filled with tr's details, made a name a file system
// takes: "" if nothing of the song is in it.
func fill(tmpl string, tr model.Track, folder bool) string {
	artist := strings.TrimSpace(tr.ArtistNames())
	if folder && len(tr.Artists) > 0 {
		artist = strings.TrimSpace(tr.Artists[0].Name)
	}
	if artist == "" {
		artist = "未知歌手"
	}
	title := strings.TrimSpace(tr.Name)
	if title == "" {
		title = "未知歌曲"
	}
	album := strings.TrimSpace(tr.Album.Name)
	if album == "" {
		album = "未知专辑"
	}
	num := func(n model.Num) string {
		if n <= 0 {
			return ""
		}
		return fmt.Sprintf("%02d", int(n))
	}
	r := strings.NewReplacer(
		"{title}", clean(title), "{artist}", clean(artist), "{album}", clean(album),
		"{track}", num(tr.No), "{disc}", num(tr.Cd),
	)
	out := r.Replace(tmpl)
	return tidy(clean(out))
}

// tidy takes off what an empty field leaves at either end, as "- " where
// there was no number, and what Windows refuses at the end of a name.
func tidy(s string) string {
	for {
		t := strings.Trim(s, " ._")
		t = strings.TrimPrefix(t, "- ")
		t = strings.TrimSuffix(t, " -")
		t = strings.Trim(t, " ._-")
		if t == s {
			break
		}
		s = t
	}
	return guardReservedName(s)
}

// guardReservedName neutralizes Windows reserved device names (CON, PRN, AUX,
// NUL, COM1-9, LPT1-9), including dotted forms like "CON.1".
func guardReservedName(s string) string {
	if s == "" {
		return s
	}
	base, rest, hasDot := strings.Cut(s, ".")
	trimmed := strings.TrimRight(base, " ")
	switch strings.ToUpper(trimmed) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		if hasDot {
			return trimmed + "_." + rest
		}
		return trimmed + "_"
	}
	return s
}

// FetchAs is Fetch, the song put in dir as l lays it out.
func FetchAs(ctx context.Context, tr model.Track, level, dir string, l Layout, progress Progress) (Item, error) {
	return fetch(ctx, tr, level, dir, l, progress)
}
