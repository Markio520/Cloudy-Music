package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// The listener may give their own playlists and the songs whose files are
// here a cover of their own, in Cloudy alone (a viewer, 1.3.2: the covers
// they had chosen for their music were NetEase's once imported). Nothing
// is uploaded and no file is written to: the picture is copied beside the
// settings, and what it stands for is noted in own-covers.json.

// ownCover is a cover the listener chose: the copy of their picture, and
// for a song, the cover it had before, which it gets back.
type ownCover struct {
	Path string `json:"path"`
	Orig string `json:"orig,omitempty"`
}

// ownCovers are the covers chosen, by ownPlaylistKey or ownSongKey.
type ownCovers struct {
	loaded bool
	m      map[string]ownCover
	err    error
}

func ownPlaylistKey(id int64) string { return fmt.Sprintf("playlist:%d", id) }
func ownSongKey(path string) string  { return "file:" + downloadPathKey(path) }

// ownCoversDir is where the copies are kept, beside the settings: none for
// settings never loaded, as in tests.
func (a *app) ownCoversDir() string {
	if a.settings.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings.path), "own-covers")
}

func (a *app) ownCoversFile() string {
	if dir := a.ownCoversDir(); dir != "" {
		return dir + ".json"
	}
	return ""
}

// ownCoverMap reads own-covers.json the first time it is asked.
func (a *app) ownCoverMap() map[string]ownCover {
	if !a.ownCovers.loaded {
		a.ownCovers.load(a.ownCoversFile())
	}
	return a.ownCovers.m
}

func (oc *ownCovers) load(path string) {
	if !oc.loaded {
		oc.loaded = true
		oc.m = map[string]ownCover{}
		if path != "" {
			if b, err := os.ReadFile(path); err == nil {
				oc.err = json.Unmarshal(b, &oc.m)
				if oc.err != nil {
					oc.m = nil // do not publish a partially decoded map
				}
			} else if !os.IsNotExist(err) {
				oc.err = err
			}
		}
		if oc.m == nil {
			oc.m = map[string]ownCover{}
		}
	}
}

// Retry a failed read only on an explicit edit. Never replace an unreadable
// index with the empty map used to keep the rest of the library usable.
func (a *app) editOwnCovers() (map[string]ownCover, error) {
	if a.ownCovers.err != nil {
		a.ownCovers = ownCovers{}
	}
	m := a.ownCoverMap()
	if a.ownCovers.err != nil {
		return nil, fmt.Errorf("无法读取自选封面记录，已保留原文件")
	}
	return maps.Clone(m), nil
}

// Publish the new index before retiring the old copy. A path restored from
// another device may point outside this profile and must never be removed.
func (a *app) saveOwnCovers(next map[string]ownCover, key string) error {
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicfile.WriteFile(a.ownCoversFile(), b, 0600); err != nil {
		return err
	}
	old := a.ownCovers.m[key]
	a.ownCovers.m = next
	if !a.ownsCoverCopy(key, old.Path) {
		return nil
	}
	pathKey := downloadPathKey(old.Path)
	referencesOld := func(path string) bool {
		return path != "" && downloadPathKey(path) == pathKey
	}
	if referencesOld(old.Orig) {
		return nil
	}
	for _, other := range next {
		if referencesOld(other.Path) || referencesOld(other.Orig) {
			return nil
		}
	}
	_ = os.Remove(old.Path)
	return nil
}

// Only retire regular copies named by setOwnCover. A common prefix alone
// does not identify a picture created by this app.
func (a *app) ownsCoverCopy(key, path string) bool {
	if !ownCoverName(key, path, a.ownCoversDir()) {
		return false
	}
	// A restored cover directory may itself be a link or junction.
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil || !dir.IsDir() {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func ownCoverName(key, path, dir string) bool {
	if path == "" || filepath.Clean(path) != path || filepath.Dir(path) != dir {
		return false
	}
	name, ok := strings.CutPrefix(filepath.Base(path), ownCoverPrefix(key))
	ext := filepath.Ext(name)
	if !ok || ext != ".jpg" && ext != ".png" {
		return false
	}
	stamp := strings.TrimSuffix(name, ext)
	ns, err := strconv.ParseInt(stamp, 10, 64)
	return err == nil && len(stamp) == 19 && ns > 0 && stamp == strconv.FormatInt(ns, 10)
}

func ownCoverPrefix(key string) string {
	h := fnv.New64a()
	h.Write([]byte(key))
	return fmt.Sprintf("%x-", h.Sum64())
}

// useOwnCovers has playlists show the covers chosen for them.
func (a *app) useOwnCovers() {
	model.PlaylistCover = func(id int64) string {
		if oc, ok := a.ownCoverMap()[ownPlaylistKey(id)]; ok {
			return oc.Path
		}
		return ""
	}
}

// applyOwnCovers gives the songs of items the covers chosen for them.
func (a *app) applyOwnCovers(items []download.Item) {
	m := a.ownCoverMap()
	if len(m) == 0 {
		return
	}
	for i := range items {
		if oc, ok := m[ownSongKey(items[i].Path)]; ok {
			items[i].Track.Album.PicURL = oc.Path
		}
	}
}

// Keep only the original image in a reusable scan or index snapshot.
// The display override has its own atomic index. Retiring its private copy
// must not break an older, still valid music index after a failed write.
func (a *app) originalCovers(items []download.Item) []download.Item {
	if len(items) == 0 {
		return items
	}
	covers := a.ownCoverMap()
	if len(covers) == 0 {
		return items
	}
	copied := false
	for i := range items {
		pic := items[i].Track.Album.PicURL
		if pic == "" || !strings.Contains(pic, "own-covers") {
			continue
		}
		if oc, ok := covers[ownSongKey(items[i].Path)]; ok && oc.Path == pic {
			if !copied {
				items = slices.Clone(items)
				copied = true
			}
			items[i].Track.Album.PicURL = oc.Orig
		}
	}
	return items
}

// Older indexes stored the displayed copy. If a reset was interrupted
// after that copy was retired, recover only its embedded image. Keep the
// cached track metadata and avoid probing unrelated paths from an index.
// Called on the scanner's private slice, off the window thread.
func recoverRetiredCovers(ctx context.Context, items []download.Item, ownDir, artDir string) bool {
	if ownDir == "" || artDir == "" {
		return false
	}
	changed := false
	var choices ownCovers
	for i := range items {
		if ctx.Err() != nil {
			break
		}
		it := &items[i]
		pic := it.Track.Album.PicURL
		if !strings.HasPrefix(pic, ownDir) {
			continue
		}
		key := ownSongKey(it.Path)
		if !ownCoverName(key, pic, ownDir) {
			continue
		}
		// A retired copy can still exist because another playlist needs
		// it. The atomic manifest, not the file, records the user's choice.
		choices.load(ownDir + ".json")
		if choices.err != nil || choices.m[key].Path == pic {
			continue
		}
		info, err := os.Stat(it.Path)
		if err != nil || !info.Mode().IsRegular() || !local.Playable(filepath.Ext(it.Path)) {
			continue
		}
		song, err := local.Read(it.Path)
		if err != nil || ctx.Err() != nil {
			continue
		}
		cover := cacheEmbeddedCover(*song, artDir, true)
		if cover == "" && len(song.Picture) > 0 {
			continue // Keep the recovery hint if the artwork cache is unwritable.
		}
		it.Track.Album.PicURL = cover
		changed = true
	}
	return changed
}

// hasOwnCover reports whether the listener chose the cover under key.
func (a *app) hasOwnCover(key string) bool {
	_, ok := a.ownCoverMap()[key]
	return ok
}

// ownCoverImage reads the picture at path, as a cover may be: a PNG or a
// JPEG, not too large.
func ownCoverImage(path string) ([]byte, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if info.Size() > 20<<20 {
		return nil, "", fmt.Errorf("图片太大了（超过 20 MB）")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || format != "jpeg" && format != "png" {
		return nil, "", fmt.Errorf("无法读取这张图片，请选择 PNG 或 JPG")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxArtworkPixels/cfg.Height {
		return nil, "", fmt.Errorf("图片分辨率过高，请先缩小图片")
	}
	// A valid header can outlive truncated pixel data. Check the complete
	// image off the UI thread before replacing the previous good copy.
	if _, err := decodeImage(b); err != nil {
		return nil, "", fmt.Errorf("图片数据损坏，请选择其他图片")
	}
	ext := ".jpg"
	if format == "png" {
		ext = ".png"
	}
	return b, ext, nil
}

// chooseOwnCoverFile asks for the picture; tests replace it.
var chooseOwnCoverFile = func(win *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择封面图片",
		Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg"}}}})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// pickOwnCover asks for a picture and makes it the cover under key: a
// playlist's, or the song's whose file is at path.
func (a *app) pickOwnCover(key, songPath string) {
	win := a.win
	go func() {
		path, err := chooseOwnCoverFile(win)
		if err != nil || path == "" {
			return
		}
		b, ext, err := ownCoverImage(path)
		a.post(func() {
			if err != nil {
				a.toast = err.Error()
				return
			}
			if err := a.setOwnCover(key, songPath, b, ext); err != nil {
				a.toast = "无法保存封面：" + err.Error()
				return
			}
			a.toast = "已更换封面（只在 Cloudy 里显示）"
		})
	}()
}

// setOwnCover keeps picture b as the cover under key.
func (a *app) setOwnCover(key, songPath string, b []byte, ext string) error {
	dir := a.ownCoversDir()
	if dir == "" {
		return fmt.Errorf("没有数据文件夹")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	m, err := a.editOwnCovers()
	if err != nil {
		return err
	}
	// A new name each time: the cover cache keeps pictures by their path.
	path := filepath.Join(dir, fmt.Sprintf("%s%d%s", ownCoverPrefix(key), time.Now().UnixNano(), ext))
	if err := atomicfile.WriteFile(path, b, 0o600); err != nil {
		return err
	}
	was, had := m[key]
	oc := ownCover{Path: path}
	if had {
		oc.Orig = was.Orig
	} else if songPath != "" {
		oc.Orig = a.songCoverNow(songPath)
	}
	m[key] = oc
	if err := a.saveOwnCovers(m, key); err != nil {
		_ = os.Remove(path)
		return err
	}
	a.ownCoversChanged(songPath)
	return nil
}

// resetOwnCover gives back the cover under key that NetEase or the file
// had.
func (a *app) resetOwnCover(key, songPath string) {
	m, err := a.editOwnCovers()
	if err != nil {
		a.toast = "恢复原封面失败，已保留原记录"
		return
	}
	oc, ok := m[key]
	if !ok {
		return
	}
	delete(m, key)
	if err := a.saveOwnCovers(m, key); err != nil {
		a.toast = "恢复原封面失败，已保留当前封面"
		return
	}
	a.updateSongCovers(songPath, &oc.Orig)
	a.toast = "已恢复原封面"
}

// songCoverNow is the cover the song at path shows, before the listener's.
func (a *app) songCoverNow(path string) string {
	key := downloadPathKey(path)
	for _, items := range [][]download.Item{a.dl.items, a.lib.items} {
		for _, it := range items {
			if downloadPathKey(it.Path) == key {
				return it.Track.Album.PicURL
			}
		}
	}
	return ""
}

// ownCoversChanged shows the covers as they now are, and keeps the indexes
// of the songs, whose covers are in them.
func (a *app) ownCoversChanged(songPath string) {
	a.updateSongCovers(songPath, nil)
}

func (a *app) updateSongCovers(songPath string, original *string) {
	if songPath != "" {
		library := slices.Clone(a.lib.items)
		if original != nil {
			key := downloadPathKey(songPath)
			for _, items := range [][]download.Item{a.dl.items, library} {
				for i := range items {
					if downloadPathKey(items[i].Path) == key {
						items[i].Track.Album.PicURL = *original
					}
				}
			}
		}
		a.applyOwnCovers(a.dl.items)
		a.noteDownloads()
		a.saveDownloads()
		if len(a.lib.items) > 0 {
			a.setLibrary(library)
			a.saveLibraryIndex()
		}
	}
	a.redraw()
}

// ownCoverActions are the menu's rows to change the cover under key, and to
// have the old one back once changed.
func (a *app) ownCoverActions(key, songPath string) []menuAction {
	acts := []menuAction{{label: "更换封面…", icon: iconImage, do: func() { a.pickOwnCover(key, songPath) }}}
	if a.hasOwnCover(key) {
		acts = append(acts, menuAction{label: "恢复原封面", icon: iconUndo, do: func() { a.resetOwnCover(key, songPath) }})
	}
	return acts
}
