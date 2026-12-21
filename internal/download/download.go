// Package download keeps the songs the listener saves on disk: where each
// one is, and how to fetch another.
package download

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Item is a song saved on disk, and what the app knew of it when it was.
type Item struct {
	Track model.Track `json:"track"`
	Path  string      `json:"path"`
	Level string      `json:"level,omitempty"`
	Size  int64       `json:"size,omitempty"`
	At    time.Time   `json:"at"`
	// Tagged says its file carries its title, cover, lyrics and legacy ID,
	// which Cloudy wrote into it.
	Tagged bool `json:"tagged,omitempty"`
	// Matched says a file the listener put in the folder was found on
	// a catalog: the index knows its song, and the file is left as it is.
	Matched bool `json:"matched,omitempty"`
	// Numbered says the file's track and disc numbers were read into
	// Track (No, Cd), which indexes before 1.2.13 lack: such a file is
	// read once more.
	Numbered bool `json:"numbered,omitempty"`
	// Keyed says the file was read for the song a previous app wrote
	// into its comment ("163 key"), which indexes before 1.4.1 did not:
	// such a file is read once more (#84).
	Keyed bool `json:"keyed,omitempty"`
	// Grouped says the file was read for its album artist (Album.TagArtist),
	// which indexes before 1.5.0 did not: such a file is read once more
	// (#347).
	Grouped bool `json:"grouped,omitempty"`
	// ModTime is when the file was last changed as it was last read: changed
	// since, as by another app writing its tags, it is read again.
	ModTime time.Time `json:"modTime,omitempty"`
}

// Store is where the index of the saved songs is kept.
type Store struct {
	Path string
}

const (
	indexLoadSample = 8192
	maxIndexReserve = 100000 // capacity hint only; larger indexes still load
)

// Use a decoded prefix to estimate the remaining rows, including the cost
// of any discarded rows. Avoid multiplying a potentially huge file size.
func indexReserveHint(size, offset int64) int {
	if offset < indexLoadSample || size <= offset {
		return 0
	}
	bytesPerItem := offset / indexLoadSample
	remaining := 1 + (size-offset-1)/bytesPerItem
	return indexLoadSample + int(min(remaining, maxIndexReserve-indexLoadSample))
}

// Load returns the songs the index lists; a missing index is no songs.
func (s Store) Load() ([]Item, error) {
	f, err := os.Open(s.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := json.NewDecoder(bufio.NewReaderSize(f, 64<<10))
	first, err := d.Token()
	if err != nil {
		return nil, err
	}
	var items []Item
	switch first {
	case nil: // Older empty indexes may be JSON null.
	case json.Delim('['):
		var size int64
		if stat, e := f.Stat(); e == nil && stat.Size() > 0 {
			size = stat.Size()
		}
		items = make([]Item, 0, int(min(size/320, indexLoadSample)))
		for d.More() {
			// Reserve once, and only if another row follows the valid sample.
			// An explicit allocation keeps the hint below the hard cap.
			if len(items) == indexLoadSample && size > 0 {
				if n := indexReserveHint(size, d.InputOffset()); n > cap(items) {
					grown := make([]Item, len(items), n)
					copy(grown, items)
					items = grown
				}
				size = 0 // An invalid next row may leave len(items) unchanged.
			}
			items = append(items, Item{})
			row := &items[len(items)-1]
			if err := d.Decode(row); err != nil {
				return nil, err
			}
			if strings.TrimSpace(row.Path) == "" || row.Track.Name == "" {
				*row = Item{}
				items = items[:len(items)-1]
			}
		}
		end, e := d.Token()
		if e != nil {
			return nil, e
		}
		if end != json.Delim(']') {
			return nil, fmt.Errorf("invalid index end")
		}
	default:
		return nil, fmt.Errorf("invalid index format")
	}
	// A short read, truncated array or a second JSON value invalidates
	// the entire snapshot, even when its first rows decoded successfully.
	if _, err = d.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unexpected data after index")
	}
	return items, nil
}

// Bound encoding memory to one item and a buffered writer. The index
// remains a JSON array readable by older versions, including nil as null.
func writeIndex(dst io.Writer, items []Item) error {
	if items == nil {
		_, err := io.WriteString(dst, "null")
		return err
	}
	w := bufio.NewWriterSize(dst, 64<<10)
	if err := w.WriteByte('['); err != nil {
		return err
	}
	encoder := json.NewEncoder(w)
	for i := range items {
		if i > 0 {
			if err := w.WriteByte(','); err != nil {
				return err
			}
		}
		if err := encoder.Encode(&items[i]); err != nil {
			return err
		}
	}
	if err := w.WriteByte(']'); err != nil {
		return err
	}
	return w.Flush()
}

// Save writes the index, replacing the one there atomically enough that a
// crash does not leave half of it.
func (s Store) Save(items []Item) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.Path), ".downloads-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := writeIndex(tmp, items); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// The temporary index is always on the same volume. A failed rename
	// must preserve the previous snapshot, even if the file is writable.
	return atomicfile.Replace(name, s.Path)
}

// Progress reports how much of a download has arrived, and how much is
// expected when that is known.
type Progress func(done, total int64)

// An unscoped ID cannot authorize a download. Only tests inject a resolver.
var (
	resolveDownload func(context.Context, int64, string) (*model.Stream, error)
	client          = &http.Client{Timeout: 2 * time.Hour}
)

// Fetch downloads tr at level into dir, and returns what was saved. A file
// that is not the audio it claims to be is thrown away rather than kept.
func Fetch(ctx context.Context, tr model.Track, level, dir string, progress Progress) (Item, error) {
	return fetch(ctx, tr, level, dir, Layout{}, progress)
}

func fetch(ctx context.Context, tr model.Track, level, dir string, l Layout, progress Progress) (Item, error) {
	if tr.LocalPath != "" {
		return Item{}, fmt.Errorf("这首歌已经是本地文件")
	}
	if tr.ProgramID != 0 {
		return Item{}, fmt.Errorf("播客节目不能作为歌曲下载")
	}
	if err := ctx.Err(); err != nil {
		return Item{}, err
	}
	if resolveDownload == nil {
		return Item{}, model.ErrUnavailable
	}
	st, err := resolveDownload(ctx, tr.ID, level)
	if err != nil {
		return Item{}, err
	}
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(st.Type)), ".")
	if ext == "" {
		ext = extensionOf(st.URL)
	}
	if ext != "mp3" && ext != "flac" {
		return Item{}, fmt.Errorf("不支持的下载格式：%s", ext)
	}
	u, err := url.Parse(st.URL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return Item{}, fmt.Errorf("下载地址不可用")
	}
	// Laid out as the listener chose, in folders of its artist or album
	// perhaps (#83); as always, without a choice.
	rel := FileName(tr, ext)
	if l != (Layout{}) {
		rel = l.RelPath(tr, ext)
	}
	if !isSafeRelPath(rel) {
		return Item{}, fmt.Errorf("下载目标路径非法")
	}
	baseDir := filepath.Clean(dir)
	targetDir := filepath.Join(baseDir, filepath.Dir(rel))
	if !withinDir(baseDir, targetDir) {
		return Item{}, fmt.Errorf("下载目标路径超出下载目录")
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return Item{}, err
	}
	path, err := uniquePath(targetDir, filepath.Base(rel), ext)
	if err != nil {
		return Item{}, err
	}
	if !withinDir(baseDir, path) || filepath.Clean(path) == baseDir {
		return Item{}, fmt.Errorf("下载目标路径超出下载目录")
	}
	tmp, err := os.CreateTemp(targetDir, ".Cloudy-*.part")
	if err != nil {
		return Item{}, err
	}
	tmpName := tmp.Name()
	kept := false
	defer func() {
		tmp.Close()
		if !kept {
			os.Remove(tmpName)
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, st.URL, nil)
	if err != nil {
		return Item{}, err
	}
	req.Header.Set("User-Agent", model.UserAgent)

	// The progress is of the file, not of a compressed stream of it.
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return Item{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Item{}, fmt.Errorf("下载请求失败（%d）", resp.StatusCode)
	}
	progressTotal := resp.ContentLength
	if progressTotal <= 0 {
		progressTotal = st.Size
	}
	var done int64
	last := time.Now()
	buf := make([]byte, 64<<10)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := tmp.Write(buf[:n]); err != nil {
				return Item{}, err
			}
			done += int64(n)
			if progress != nil && time.Since(last) >= 100*time.Millisecond {
				progress(done, progressTotal)
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return Item{}, readErr
		}
	}
	if progress != nil {
		progress(done, progressTotal)
	}
	// Only reject truncated bodies against the HTTP Content-Length header;
	// chunked transfers may legitimately differ from the metadata st.Size hint.
	if (resp.ContentLength > 0 && done != resp.ContentLength) || done == 0 {
		return Item{}, fmt.Errorf("下载不完整")
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return Item{}, err
	}
	head := make([]byte, 12)
	n, _ := io.ReadFull(tmp, head)
	if !audioHead(head[:n], ext) {
		return Item{}, fmt.Errorf("下载的内容不是有效的音频")
	}
	if err := tmp.Close(); err != nil {
		return Item{}, err
	}
	if err := moveFile(tmpName, path); err != nil {
		return Item{}, err
	}
	kept = true
	return Item{Track: tr, Path: path, Level: st.Level, Size: done, At: time.Now()}, nil
}

// FileName is what a song is called on disk: its artist, then its title, with
// what a file system cannot hold taken out.
func FileName(tr model.Track, ext string) string {
	artist := strings.TrimSpace(tr.ArtistNames())
	if artist == "" {
		artist = "未知歌手"
	}
	title := strings.TrimSpace(tr.Name)
	if title == "" {
		title = "未知歌曲"
	}
	name := clean(artist) + " - " + clean(title)
	name = strings.Trim(name, " ._")
	if name == "" || name == " - " {
		name = "未知歌曲"
	}
	name = guardReservedName(truncate(name, 120))
	ext = strings.TrimPrefix(strings.ToLower(clean(strings.TrimSpace(ext))), ".")
	return name + "." + ext
}

// LyricFileName names one half of a split lyric export using the song's title.
func LyricFileName(tr model.Track, part, ext string) string {
	title := strings.Trim(clean(strings.TrimSpace(tr.Name)), " ._")
	if title == "" {
		title = "未知歌曲"
	}
	title = guardReservedName(truncate(title, 100))
	part = strings.Trim(clean(strings.TrimSpace(part)), " ._")
	ext = strings.TrimPrefix(strings.ToLower(clean(strings.TrimSpace(ext))), ".")
	stem := title
	if part != "" {
		stem = title + "-" + part
	}
	stem = guardReservedName(stem)
	return stem + "." + ext
}

// clean takes out the characters Windows, macOS and Linux refuse in a name,
// and the control characters none of them want.
func clean(name string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return '-'
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
}

// truncate keeps at most n runes, so a long title does not pass what a file
// system takes.
func truncate(name string, n int) string {
	if utf8.RuneCountInString(name) <= n {
		return name
	}
	runes := []rune(name)
	return strings.TrimRight(string(runes[:n]), " .")
}

func extensionOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "mp3"
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(u.Path)), ".")
	if ext != "mp3" && ext != "flac" {
		return "mp3"
	}
	return ext
}

// uniquePath keeps a second song of the same name from writing over the
// first: it takes the next free " (2)", " (3)".
func uniquePath(dir, name, ext string) (string, error) {
	base := strings.TrimSuffix(name, "."+ext)
	path := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		} else if err != nil {
			return "", err
		}
		path = filepath.Join(dir, fmt.Sprintf("%s (%d).%s", base, i, ext))
	}
}

// audioHead reports whether the first bytes are those of the format asked
// for: an MP3 frame or its ID3 tag, or FLAC's mark.
func audioHead(head []byte, ext string) bool {
	switch ext {
	case "flac":
		return bytes.HasPrefix(head, []byte("fLaC"))
	case "mp3":
		if bytes.HasPrefix(head, []byte("ID3")) {
			return true
		}
		return len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0
	}
	return false
}

// moveFile puts a finished file where it belongs. Rename is the way; where
// the file system or a sandbox refuses it, the bytes are copied instead, so
// a download still lands.
func moveFile(from, to string) error {
	if err := atomicfile.Replace(from, to); err == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	inErr := in.Close()
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(to)
		return copyErr
	}
	if inErr != nil {
		os.Remove(to)
		return inErr
	}
	if closeErr != nil {
		os.Remove(to)
		return closeErr
	}
	return os.Remove(from)
}
