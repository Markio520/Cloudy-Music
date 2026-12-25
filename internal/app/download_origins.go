package app

import (
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// downloadOrigin says which online song a downloaded file is. It is kept
// apart from the list of the download folder, which forgets the files of
// another folder, and never leaves this computer.
type downloadOrigin struct {
	// Track is the online song as it was downloaded, without a LocalPath.
	Track model.Track `json:"track"`
	// From is the source the audio came from, which a pinned song minds.
	From string `json:"from,omitempty"`
	Path string `json:"path"`
	Size int64  `json:"size,omitempty"`
}

// downloadOrigins belongs to the window's goroutine but for index, which the
// player reads and which is never changed once published.
type downloadOrigins struct {
	list    []downloadOrigin
	loaded  bool
	missing map[string]bool // by downloadPathKey, as last checked
	index   atomic.Value    // *originIndex
	// The files being looked for, and whether to look again after that.
	checking, again bool
}

// known is what was last published, or nil. Safe on any goroutine.
func (o *downloadOrigins) known() *originIndex {
	x, _ := o.index.Load().(*originIndex)
	return x
}

type originIndex struct {
	songs   map[string]*downloadOrigin // by identity key
	files   map[string]*downloadOrigin // by downloadPathKey
	missing map[string]bool
}

func newOriginIndex(list []downloadOrigin, missing map[string]bool) *originIndex {
	x := &originIndex{songs: make(map[string]*downloadOrigin, len(list)), files: make(map[string]*downloadOrigin, len(list)), missing: missing}
	// A file that is there goes before one that is not, and a song's own
	// identity before that of a candidate.
	for _, gone := range []bool{false, true} {
		for _, primary := range []bool{true, false} {
			for i := range list {
				o := &list[i]
				path := downloadPathKey(o.Path)
				if missing[path] != gone {
					continue
				}
				x.files[path] = o
				keys := []string{o.Track.IdentityKey()}
				if !primary {
					keys = o.Track.IdentityKeys()
				}
				for _, key := range keys {
					if x.songs[key] == nil {
						x.songs[key] = o
					}
				}
			}
		}
	}
	return x
}

func (x *originIndex) find(t model.Track) *downloadOrigin {
	if x == nil || len(x.songs) == 0 || t.LocalPath != "" {
		return nil
	}
	if _, ok := t.Key(); !ok {
		return nil
	}
	for _, key := range t.IdentityKeys() {
		if o := x.songs[key]; o != nil {
			return o
		}
	}
	return nil
}

func (a *app) originsPath() string {
	if index := a.downloadStore().Path; index != "" {
		return filepath.Join(filepath.Dir(index), "download-origins.json")
	}
	return ""
}

func readOrigins(path string) []downloadOrigin {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Print("download origins: ", err)
		}
		return nil
	}
	var list []downloadOrigin
	if err := json.Unmarshal(b, &list); err != nil {
		log.Print("download origins: ", err)
		return nil
	}
	return slices.DeleteFunc(list, func(o downloadOrigin) bool {
		_, ok := o.Track.Key()
		return !ok || o.Path == ""
	})
}

func (a *app) ensureOrigins() *downloadOrigins {
	o := &a.dl.origins
	if !o.loaded {
		o.loaded = true
		o.list = readOrigins(a.originsPath())
		if x := o.known(); x != nil {
			o.missing = x.missing
		} else {
			o.index.Store(newOriginIndex(slices.Clone(o.list), nil))
		}
	}
	return o
}

// publishOrigins shows what changed of the list or its files.
func (a *app) publishOrigins() {
	o := &a.dl.origins
	o.index.Store(newOriginIndex(slices.Clone(o.list), maps.Clone(o.missing)))
	a.dl.rev++
}

func (a *app) saveOrigins() bool {
	path := a.originsPath()
	if path == "" {
		return true
	}
	b, err := json.Marshal(a.dl.origins.list)
	if err == nil {
		err = writeFileAtomic(path, b, 0o600)
	}
	if err != nil {
		log.Print("download origins: ", err)
	}
	return err == nil
}

// addOrigin remembers which song the finished job j saved.
func (a *app) addOrigin(j *offlineJob) bool {
	if _, ok := j.track.Key(); !ok || j.path == "" {
		return true
	}
	t := persistentTrack(j.track)
	t.LocalPath, t.CustomLyrics, t.Reason = "", "", ""
	o := a.ensureOrigins()
	song, file := t.IdentityKey(), downloadPathKey(j.path)
	o.list = slices.DeleteFunc(slices.Clone(o.list), func(old downloadOrigin) bool {
		return old.Track.IdentityKey() == song || downloadPathKey(old.Path) == file
	})
	o.list = append(o.list, downloadOrigin{Track: t, From: j.from, Path: j.path, Size: j.done.Load()})
	delete(o.missing, file)
	o.again = o.checking
	a.publishOrigins()
	return a.saveOrigins()
}

// dropOrigins forgets the files deleted, by downloadPathKey.
func (a *app) dropOrigins(removed map[string]bool) {
	o := a.ensureOrigins()
	kept := slices.DeleteFunc(slices.Clone(o.list), func(d downloadOrigin) bool { return removed[downloadPathKey(d.Path)] })
	if len(kept) == len(o.list) {
		return
	}
	o.list = kept
	o.again = o.checking
	a.publishOrigins()
	a.saveOrigins()
}

func regularFile(path string) (int64, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}
	return info.Size(), true
}

// lookForOrigins finds which files are gone, and those that went along to
// dir, the download folder now: the same name and size there. A file gone is
// not forgotten, as its drive may only be unplugged.
func lookForOrigins(list []downloadOrigin, dir string) (missing map[string]bool, moved map[string]string) {
	missing, moved = map[string]bool{}, map[string]string{}
	known := make(map[string]bool, len(list))
	for _, o := range list {
		known[downloadPathKey(o.Path)] = true
	}
	for _, o := range list {
		if _, ok := regularFile(o.Path); ok {
			continue
		}
		key := downloadPathKey(o.Path)
		if dir != "" && o.Size > 0 {
			path := filepath.Join(dir, filepath.Base(o.Path))
			if size, ok := regularFile(path); ok && size == o.Size && !known[downloadPathKey(path)] {
				known[downloadPathKey(path)] = true
				moved[key] = path
				continue
			}
		}
		missing[key] = true
	}
	return missing, moved
}

// checkOrigins looks, away from the window, whether the files of the
// downloaded songs are still there.
func (a *app) checkOrigins() {
	o := a.ensureOrigins()
	if o.checking {
		o.again = true
		return
	}
	if len(o.list) == 0 || a.quitting {
		return
	}
	o.checking = true
	list, dir := slices.Clone(o.list), a.downloadFolder()
	a.offWindow(func() func() {
		missing, moved := lookForOrigins(list, dir)
		return func() {
			o.checking = false
			if a.quitting {
				return
			}
			if o.again {
				// The list or a file changed meanwhile.
				o.again = false
				a.checkOrigins()
				return
			}
			if len(moved) == 0 && maps.Equal(missing, o.missing) {
				return
			}
			o.missing = missing
			if len(moved) > 0 {
				o.list = slices.Clone(o.list)
				for i := range o.list {
					if path := moved[downloadPathKey(o.list[i].Path)]; path != "" {
						o.list[i].Path = path
					}
				}
				a.saveOrigins()
			}
			a.publishOrigins()
			a.redraw()
		}
	})
}

// noteOriginsAtStart reads the origins off the window, for the player and
// the first lists shown. What the window reads, if it comes first, stays.
func (a *app) noteOriginsAtStart() {
	path := a.originsPath()
	go func() {
		list := readOrigins(path)
		missing, _ := lookForOrigins(list, "")
		a.dl.origins.index.CompareAndSwap(nil, newOriginIndex(list, missing))
	}()
}

// originFile is the file tr was downloaded to, as last seen, or "". It never
// touches the disk and is safe on any goroutine.
func (a *app) originFile(tr model.Track) string {
	x := a.dl.origins.known()
	if o := x.find(tr); o != nil && !x.missing[downloadPathKey(o.Path)] {
		return o.Path
	}
	return ""
}

// checkedOriginFile is originFile looked up on the disk: a file deleted, or
// back again, since it was last seen is noticed.
func (a *app) checkedOriginFile(tr model.Track) string {
	a.ensureOrigins()
	x := a.dl.origins.known()
	o := x.find(tr)
	if o == nil {
		return ""
	}
	_, there := regularFile(o.Path)
	if there == x.missing[downloadPathKey(o.Path)] {
		a.checkOrigins()
	}
	if !there {
		return ""
	}
	return o.Path
}

// playbackFile is the file the player opens for an online song, or "" to
// stream it. A song pinned to a source plays only audio that came from it.
// It runs on the player's goroutine.
func (a *app) playbackFile(t model.Track) string {
	if path := a.fileOfOtherDevice(t); path != "" {
		return path
	}
	x := a.dl.origins.known()
	o := x.find(t)
	if o == nil || t.PinnedSource != "" && t.PinnedSource != o.From {
		return ""
	}
	_, there := regularFile(o.Path)
	if there == x.missing[downloadPathKey(o.Path)] {
		a.post(a.checkOrigins)
	}
	if !there {
		return ""
	}
	return o.Path
}

// onlineSong is the online song a downloaded file is, or t itself: what is
// liked, listed, remembered and synced is the song, not this computer's file.
func (a *app) onlineSong(t model.Track) model.Track {
	if t.LocalPath == "" {
		return t
	}
	x := a.dl.origins.known()
	if x == nil || len(x.files) == 0 {
		return t
	}
	if o := x.files[downloadPathKey(t.LocalPath)]; o != nil {
		return o.Track
	}
	return t
}

func (a *app) onlineSongs(tracks []model.Track) []model.Track {
	out := make([]model.Track, len(tracks))
	for i := range tracks {
		out[i] = a.onlineSong(tracks[i])
	}
	return out
}

// showInFolder shows a file in the file manager; tests replace it.
var showInFolder = func(path string) { mygo.Shell.ShowItemInFolder(path) }

// showDownloaded shows the file of a downloaded song in its folder.
func (a *app) showDownloaded(path string) {
	if _, ok := regularFile(path); !ok {
		a.checkOrigins()
		a.say("download", "本地文件已不在，可重新下载")
		return
	}
	showInFolder(path)
}
