package app

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/local"
)

// localLibrary is the listener's own music, in the folders they chose
// (settings.LocalFolders): read once, kept in an index of its own, and read
// again as the folders change.
type localLibrary struct {
	offline     []download.Item // disconnected folders, kept out of playback and matching
	indexLoaded bool
	items       []download.Item
	tracks      []model.Track // items as the player queues them
	loaded      bool
	err         string
	// The folders being read: scanning is the scan's number while it runs,
	// scanGen the last begun; scanned says how far it has read.
	scanning, scanGen int
	scanned           *scanCount
	index             string // where the index is kept
	artDir            string // where the covers of the files are kept
	unwatch           []func()
	writes            *libraryWrites
	changed           *time.Timer // a change in a folder, waiting for the rest
}

// localSettle is how long a folder has been still before it is read again:
// a copy of an album changes it many times over.
const localSettle = 2 * time.Second

// libraryStore is where the library's index is kept.
func (a *app) libraryStore() download.Store {
	if a.lib.index == "" {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			a.lib.index = filepath.Join(dir, "local-music.json")
		}
	}
	return download.Store{Path: a.lib.index}
}

// libraryArt is where the covers of the library's files are kept.
func (a *app) libraryArt() string {
	if a.lib.artDir == "" {
		if cache, err := mygo.App.Path(mygo.PathCache); err == nil {
			a.lib.artDir = filepath.Join(cache, "local-covers")
		}
	}
	return a.lib.artDir
}

// Load the index and inspect folders off the window thread. A newer scan
// may supersede the first while an external drive is unavailable.
func (a *app) loadLibrary(scan bool) {
	if a.lib.loaded && !scan {
		return
	}
	a.lib.loaded = true
	a.scanLibraryLater()
}

// setLibrary shows items, sorted as the downloads are: newest first.
func (a *app) setLibrary(items []download.Item) {
	sortDownloads(items)
	a.applyOwnCovers(items)
	a.lib.items = items
	tracks := make([]model.Track, 0, len(items))
	for _, it := range items {
		tr := it.Track
		tr.LocalPath, tr.Privilege, tr.Fee, tr.ProgramID, tr.Reason = it.Path, nil, 0, 0, ""
		tracks = append(tracks, tr)
	}
	a.lib.tracks = tracks
	a.noteLocalFiles()
}

// Published entries are immutable. A background scan or writer can keep
// reading the old slice while setLibrary publishes a new one. Cover edits
// copy before sorting or mutating any entry.
func (lib *localLibrary) snapshot() []download.Item {
	if len(lib.offline) == 0 {
		return slices.Clip(lib.items)
	}
	if len(lib.items) == 0 {
		return slices.Clip(lib.offline)
	}
	return slices.Concat(lib.items, lib.offline)
}

// scanLibraryLater reads the folders away from the window.
func (a *app) scanLibraryLater() {
	a.lib.scanGen++
	gen := a.lib.scanGen
	dirs := slices.Clone(a.settings.LocalFolders)
	indexed := a.lib.snapshot()
	store := a.libraryStore()
	loadIndex := !a.lib.indexLoaded
	var offline []download.Item
	var loadErr error
	var watchers []func()
	watch := a.win != nil
	count := &scanCount{}
	a.lib.scanned = count
	art := a.libraryArt()
	run := func() ([]download.Item, error) {
		if loadIndex {
			indexed, loadErr = store.Load()
		}
		// Keep old watchers alive until the new generation is installed. Every
		// scan attempts all roots, including previously disconnected drives.
		if watch {
			for _, dir := range dirs {
				if off := watchFolder(dir, func() { a.post(a.libraryChanged) }); off != nil {
					watchers = append(watchers, off)
				}
			}
		}
		return scanLibraryWithOffline(dirs, indexed, art, &offline, func(n, all int) {
			count.all.Store(int64(all))
			count.done.Store(int64(n))
		})
	}
	finish := func(items []download.Item, err error) {
		if gen != a.lib.scanGen {
			stopLibraryWatchers(watchers)
			return // other folders, or another scan, since
		}
		a.lib.scanning = 0
		stopLibraryWatchers(a.lib.unwatch)
		a.lib.unwatch = watchers
		a.lib.err = ""
		if err != nil {
			a.lib.err = "部分文件暂时无法读取，请检查连接或权限后重新扫描。"
			if len(offline) > 0 {
				a.lib.err = "部分文件暂时无法读取，已保留记录。请检查连接或权限后重新扫描。"
			}
		}
		a.lib.offline = offline
		a.lib.indexLoaded = true
		a.setLibrary(items)
		if loadErr != nil && err != nil {
			// A partial scan cannot safely reconstruct an unreadable index.
			a.lib.indexLoaded = false
			a.lib.err = "音乐索引和部分文件暂时无法读取，请检查连接或权限后重新扫描。"
		} else {
			a.saveLibraryIndex()
		}
		a.redraw()
	}
	a.lib.scanning = gen
	if a.win == nil {
		finish(run()) // no window to come back to (tests)
		return
	}
	go func() {
		items, err := run()
		a.post(func() { finish(items, err) })
	}()
	a.redraw()
}

// Index snapshots may arrive while a previous save is still running.
// Write in generation order and skip snapshots superseded while waiting.
type libraryWrites struct {
	mu      sync.Mutex
	latest  atomic.Uint64
	pending sync.WaitGroup
}

func (w *libraryWrites) submit(save func() error, report func(uint64, error)) {
	id := w.latest.Add(1)
	w.pending.Go(func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if id != w.latest.Load() {
			return
		}
		if err := save(); err != nil {
			report(id, err)
		}
	})
}

func (a *app) saveLibraryIndex() {
	if !a.lib.indexLoaded {
		return
	}
	store := a.libraryStore()
	items := a.lib.snapshot()
	const msg = "无法保存本地音乐索引，请检查磁盘空间和写入权限。"
	if a.win == nil {
		if store.Save(items) != nil {
			a.lib.err = msg
		}
		return
	}
	if a.lib.writes == nil {
		a.lib.writes = &libraryWrites{}
	}
	w := a.lib.writes
	w.submit(func() error { return store.Save(items) }, func(id uint64, _ error) {
		a.post(func() {
			if w.latest.Load() == id {
				a.lib.err = msg
				a.redraw()
			}
		})
	})
}

func stopLibraryWatchers(stops []func()) {
	for _, stop := range stops {
		stop()
	}
}

// scanLibrary reads the songs in dirs and the folders below them. A file the
// index knows, of the same size and time, is not read again. The first
// folder that cannot be read is said, the others read all the same.
func scanLibrary(dirs []string, indexed []download.Item, artDir string, progress func(done, all int)) ([]download.Item, error) {
	return scanLibraryWithOffline(dirs, indexed, artDir, nil, progress)
}

func scanLibraryWithOffline(dirs []string, indexed []download.Item, artDir string, offline *[]download.Item, progress func(int, int)) ([]download.Item, error) {
	type candidate struct{ path, key string }
	var paths []candidate
	var failed error
	unavailable := map[string]bool{}
	noteFailure := func(path string, err error) {
		if failed == nil {
			failed = err
		}
		unavailable[downloadPathKey(path)] = true
	}
	seen := map[string]bool{}
	for _, dir := range dirs {
		found, err := local.PathsWithErrors(dir, noteFailure)
		if err != nil {
			noteFailure(dir, err)
			continue
		}
		for _, p := range found {
			if independent && !losslessPath(p) {
				continue
			}
			if key := downloadPathKey(p); !seen[key] {
				seen[key] = true
				paths = append(paths, candidate{p, key})
			}
		}
	}
	var byPath map[string]*download.Item
	if len(paths) > 0 {
		byPath = make(map[string]*download.Item, len(indexed))
		for i := range indexed {
			it := &indexed[i]
			byPath[downloadPathKey(it.Path)] = it
		}
	}
	out := make([]download.Item, 0, len(paths))
	for n, item := range paths {
		path := item.path
		if progress != nil && n%16 == 0 {
			progress(n, len(paths))
		}
		info, err := os.Stat(path)
		if err != nil {
			noteFailure(path, err)
			delete(seen, item.key)
			continue
		}
		if it, ok := byPath[item.key]; ok && it.Numbered && it.Keyed && it.Grouped && it.Size == info.Size() && it.At.Equal(info.ModTime()) {
			cached := *it
			cached.Path = path
			out = append(out, cached)
			continue
		}
		s, err := local.Read(path)
		if err != nil {
			noteFailure(path, err)
			delete(seen, item.key)
			continue
		}
		out = append(out, download.Item{Track: downloadFileTrack(*s, artDir), Path: path, Size: info.Size(), At: info.ModTime(), Numbered: true, Keyed: true, Grouped: true})
	}
	if progress != nil {
		progress(len(paths), len(paths))
	}
	if offline != nil && len(unavailable) > 0 {
		var keep []int
		for i := range indexed {
			key := downloadPathKey(indexed[i].Path)
			if seen[key] {
				continue
			}
			for parent := key; ; {
				if unavailable[parent] {
					keep = append(keep, i)
					seen[key] = true
					break
				}
				next := filepath.Dir(parent)
				if next == parent {
					break
				}
				parent = next
			}
		}
		if len(keep) > 0 && len(keep) == len(indexed) && len(*offline) == 0 {
			// The whole index remains available for the next reconnect.
			*offline = slices.Clip(indexed)
		} else if len(keep) > 0 {
			*offline = slices.Grow(*offline, len(keep))
			for _, i := range keep {
				*offline = append(*offline, indexed[i])
			}
		}
	}
	return out, failed
}

// scanningLibrary reports whether the folders are being read, and how far.
func (a *app) scanningLibrary() (bool, int, int) {
	if a.lib.scanning == 0 || a.lib.scanned == nil {
		return false, 0, 0
	}
	return true, int(a.lib.scanned.done.Load()), int(a.lib.scanned.all.Load())
}

// addLibraryFolder adds dir to the folders of the library: a folder in one
// of them is in it already, and one that holds some of them takes their
// place.
func (a *app) addLibraryFolder(dir string) {
	dir = strings.Trim(strings.TrimSpace(dir), `"`)
	if dir == "" {
		return
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	dir = filepath.Clean(dir)
	if folderRoot(dir) {
		a.toast = "不能把整块磁盘当作音乐文件夹，请选择其中的文件夹"
		a.redraw()
		return
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		a.toast = "无法打开这个文件夹"
		a.redraw()
		return
	}
	var kept []string
	for _, have := range a.settings.LocalFolders {
		switch {
		case pathWithin(have, dir):
			a.toast = "这个文件夹已经在本地音乐里了"
			a.redraw()
			return
		case pathWithin(dir, have):
			// Held by the one added: it goes.
		default:
			kept = append(kept, have)
		}
	}
	a.settings.LocalFolders = append(kept, dir)
	a.changed()
	a.toast = "已添加文件夹，正在读取：" + filepath.Base(dir)
	a.libraryFoldersChanged()
}

// removeLibraryFolder takes dir out of the library. Its files stay where
// they are.
func (a *app) removeLibraryFolder(dir string) {
	a.settings.LocalFolders = slices.DeleteFunc(slices.Clone(a.settings.LocalFolders), func(d string) bool {
		return downloadPathKey(d) == downloadPathKey(dir)
	})
	a.changed()
	a.toast = "已从本地音乐移除：" + filepath.Base(dir) + "（文件不会被删除）"
	a.libraryFoldersChanged()
}

// libraryFoldersChanged reads the folders again, and watches those there
// are now.
func (a *app) libraryFoldersChanged() {
	if !a.lib.loaded {
		a.loadLibrary(false)
		a.redraw()
		return
	}
	a.scanLibraryLater()
	a.redraw()
}

// pickLibraryFolder asks for a folder to add to the library.
func (a *app) pickLibraryFolder() {
	start := ""
	if n := len(a.settings.LocalFolders); n > 0 {
		start = a.settings.LocalFolders[n-1]
	} else if music, err := mygo.App.Path(mygo.PathMusic); err == nil {
		start = music
	}
	go func() {
		dir, err := chooseFolder(a.win, "添加本地音乐文件夹", start)
		if err != nil || dir == "" {
			return
		}
		a.post(func() { a.addLibraryFolder(dir) })
	}()
}

// libraryChanged hears that a folder of the library changed.
func (a *app) libraryChanged() {
	if a.lib.changed != nil {
		a.lib.changed.Reset(localSettle)
		return
	}
	a.lib.changed = time.AfterFunc(localSettle, func() {
		a.post(func() {
			a.lib.changed = nil
			a.scanLibraryLater()
		})
	})
}

// inDownloads reports whether path is in the downloads folder: a file of
// the listener's own music elsewhere is never deleted by Cloudy.
func (a *app) inDownloads(path string) bool {
	return pathWithin(a.downloadFolder(), path)
}

// loadLibraryLater reads the library soon after the window opens, for its
// folders to be watched from the start: not at once, which the window's
// first frames have the computer for.
func (a *app) loadLibraryLater() {
	if len(a.settings.LocalFolders) == 0 {
		return
	}
	time.AfterFunc(3*time.Second, func() { a.post(func() { a.loadLibrary(false) }) })
}
