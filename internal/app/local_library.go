package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// localScanStats records what a library scan found and why files or folders
// were skipped, so the UI can explain empty or partial results clearly.
type localScanStats struct {
	totalFound       int
	reused           int
	skippedFormat    int
	skippedCorrupt   int
	offlineFolders   int
	permissionErrors int
	lastError        string
}

// summary returns a concise, path-free diagnostic summary of scan issues.
func (s localScanStats) summary(hasOfflineItems bool) string {
	var parts []string
	if s.offlineFolders > 0 {
		if hasOfflineItems {
			parts = append(parts, fmt.Sprintf("%d 个文件夹当前离线（已保留记录）", s.offlineFolders))
		} else {
			parts = append(parts, fmt.Sprintf("%d 个文件夹当前离线", s.offlineFolders))
		}
	}
	if s.permissionErrors > 0 {
		parts = append(parts, "无权访问部分文件夹")
	}
	if s.skippedFormat > 0 {
		parts = append(parts, fmt.Sprintf("已跳过 %d 个非 FLAC/WAV 文件（如 MP3/M4A）", s.skippedFormat))
	}
	if s.skippedCorrupt > 0 {
		parts = append(parts, fmt.Sprintf("%d 个文件无法读取或已损坏", s.skippedCorrupt))
	}
	return strings.Join(parts, "；")
}

// localLibrary is the listener's own music, in the folders they chose
// (settings.LocalFolders): read once, kept in an index of its own, and read
// again as the folders change.
type localLibrary struct {
	offline     []download.Item // disconnected folders, kept out of playback and matching
	indexLoaded bool
	items       []download.Item
	tracks      []model.Track // items as the player queues them
	totalBytes  int64
	firstCover  string
	loaded      bool
	err         string
	stats       localScanStats
	manualScan  bool
	// The folders being read: scanning is the scan's number while it runs,
	// scanGen the last begun; scanned says how far it has read.
	scanning, scanGen int
	scanned           *scanCount
	cancelScan        context.CancelFunc
	index             string            // where the index is kept
	artDir            string            // where the covers of the files are kept
	watchers          map[string]func() // active folder watchers keyed by downloadPathKey
	watchRetry        *time.Timer
	watchDelay        time.Duration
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
	a.publishLibrary(items)
}

func (a *app) publishLibrary(items []download.Item) {
	a.applyOwnCovers(items)
	a.lib.items = items
	a.lib.totalBytes, a.lib.firstCover = 0, ""
	tracks := make([]model.Track, 0, len(items))
	for _, it := range items {
		a.lib.totalBytes += it.Size
		if a.lib.firstCover == "" {
			a.lib.firstCover = it.Track.Album.PicURL
		}
		tr := it.Track
		tr.LocalPath, tr.Privilege, tr.Fee, tr.ProgramID, tr.Reason = it.Path, nil, 0, 0, ""
		tracks = append(tracks, tr)
	}
	a.lib.tracks = tracks
	a.catalog.dropMerged()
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

// syncLibraryWatchers reconciles directory watchers with dirs without tearing
// down existing healthy watchers on every rescan, and guards against quit leaks.
func (a *app) syncLibraryWatchers(dirs []string) {
	if a.win == nil || a.quitting {
		return
	}
	want := make(map[string]string, len(dirs))
	for _, dir := range dirs {
		want[downloadPathKey(dir)] = dir
	}
	for key, stop := range a.lib.watchers {
		if _, keep := want[key]; !keep {
			stop()
			delete(a.lib.watchers, key)
		}
	}
	var missing []func()
	if a.lib.watchers == nil {
		a.lib.watchers = make(map[string]func())
	}
	reconnecting := a.lib.watchDelay != 0
	for key, dir := range want {
		if a.lib.watchers[key] == nil {
			// Reserve the slot before starting I/O. Removing the directory or
			// quitting invalidates callbacks even if registration is still busy.
			ctx, cancel := context.WithCancel(context.Background())
			a.lib.watchers[key] = cancel
			missing = append(missing, func() {
				a.armLibraryWatch(ctx, dir, reconnecting, watchFolder, a.post)
			})
		}
	}
	a.cancelWatchRetry()
	if len(missing) == 0 {
		a.lib.watchDelay = 0
		return
	}
	go func() {
		for _, arm := range missing {
			arm()
		}
	}()
}

// A fresh context belongs to one registration, not to the path. Old loss
// notifications must not remove a replacement watching the same folder.
func (a *app) armLibraryWatch(ctx context.Context, dir string, reconnecting bool,
	start func(string, func(), func()) func(), post func(func())) {
	if ctx.Err() != nil {
		return
	}
	key := downloadPathKey(dir)
	changed := func() {
		post(func() {
			if ctx.Err() == nil {
				a.libraryChanged()
			}
		})
	}
	lost := func(wasWatching bool) {
		post(func() {
			if ctx.Err() != nil || a.quitting {
				return
			}
			a.dropLibraryWatch(key)
			a.retryLibraryWatch()
			if wasWatching {
				a.libraryChanged() // mark disconnected folders offline once
			}
		})
	}
	stop := start(dir, changed, func() { lost(true) })
	if stop == nil {
		lost(false)
		return
	}
	// Cover quit during registration, even when the window no longer
	// accepts callbacks.
	context.AfterFunc(ctx, stop)
	if reconnecting {
		changed() // pick up edits made while the folder was offline
	}
}

func (a *app) cancelWatchRetry() {
	if t := a.lib.watchRetry; t != nil {
		t.Stop()
		a.lib.watchRetry = nil
	}
}

func (a *app) retryLibraryWatch() {
	if a.quitting || a.lib.watchRetry != nil {
		return
	}
	switch runtime.GOOS {
	case "windows", "linux", "darwin":
	default:
		return
	}
	// Retry registrations only. An unavailable drive must not repeatedly
	// rescan thousands of healthy tracks.
	a.lib.watchDelay = min(time.Minute, max(5*time.Second, a.lib.watchDelay*2))
	var retry *time.Timer
	retry = time.AfterFunc(a.lib.watchDelay, func() {
		a.post(func() {
			if a.lib.watchRetry != retry || a.quitting {
				return
			}
			a.lib.watchRetry = nil
			a.syncLibraryWatchers(a.settings.LocalFolders)
		})
	})
	a.lib.watchRetry = retry
}

// dropLibraryWatch forgets a watcher that ended by itself, its drive or
// share gone, so that the next scan which finds the folder watches it again.
func (a *app) dropLibraryWatch(key string) {
	if stop := a.lib.watchers[key]; stop != nil {
		stop()
		delete(a.lib.watchers, key)
	}
}

// stopLibraryWatch stops all active directory watchers and invalidates any
// pending watcher registrations.
func (a *app) stopLibraryWatch() {
	a.cancelLibraryScan()
	a.cancelWatchRetry()
	a.lib.watchDelay = 0
	if a.lib.changed != nil {
		a.lib.changed.Stop()
		a.lib.changed = nil
	}
	for key, stop := range a.lib.watchers {
		stop()
		delete(a.lib.watchers, key)
	}
	a.lib.watchers = nil
}

// A scan can finish on a worker before its UI callback is delivered. Invalidate
// both so a canceled or superseded scan cannot replace the last good index.
func (a *app) cancelLibraryScan() {
	if a.lib.cancelScan != nil {
		a.lib.cancelScan()
		a.lib.cancelScan = nil
		a.lib.scanGen++
		a.lib.scanning, a.lib.scanned = 0, nil
	}
}

// scanLibraryLater reads the folders away from the window.
func (a *app) scanLibraryLater() {
	if a.quitting {
		return
	}
	a.cancelLibraryScan()
	ctx, cancel := context.WithCancel(context.Background())
	a.lib.cancelScan = cancel
	a.lib.scanGen++
	gen := a.lib.scanGen
	dirs := slices.Clone(a.settings.LocalFolders)
	a.syncLibraryWatchers(dirs)
	indexed := a.originalCovers(a.lib.snapshot())
	store := a.libraryStore()
	loadIndex := !a.lib.indexLoaded
	var offline []download.Item
	var stats localScanStats
	var loadErr error
	count := &scanCount{}
	a.lib.scanned = count
	art := a.libraryArt()
	ownDir := a.ownCoversDir()
	recovered := false
	run := func() ([]download.Item, error) {
		if loadIndex {
			indexed, loadErr = store.LoadContext(ctx)
			if loadErr == nil && ctx.Err() == nil {
				recovered = recoverRetiredCovers(ctx, indexed, ownDir, art)
			}
		}
		items, err := scanLibraryWithStats(ctx, dirs, indexed, art, &offline, &stats, func(n, all int) {
			count.all.Store(int64(all))
			count.done.Store(int64(n))
		})
		if ctx.Err() == nil {
			sortDownloads(items)
		}
		return items, err
	}
	finish := func(items []download.Item, err error) {
		defer cancel()
		if a.quitting || gen != a.lib.scanGen {
			return // quitting, other folders, or another scan, since
		}
		a.lib.scanning, a.lib.scanned, a.lib.cancelScan = 0, nil, nil
		unchanged := err == nil && loadErr == nil && len(items) > 0 &&
			len(items) == len(indexed) && stats.reused == len(items) && a.lib.err == "" && len(a.lib.offline) == 0
		a.lib.stats = stats
		a.lib.err = ""
		if err != nil {
			switch {
			case stats.permissionErrors > 0 && stats.offlineFolders == 0:
				a.lib.err = "无权访问部分文件夹，请检查权限后重新扫描。"
			case stats.offlineFolders > 0 && len(offline) > 0:
				a.lib.err = fmt.Sprintf("%d 个文件夹当前离线，已保留记录。请检查连接后重新扫描。", stats.offlineFolders)
			case stats.offlineFolders > 0:
				a.lib.err = fmt.Sprintf("%d 个文件夹当前离线，请检查连接后重新扫描。", stats.offlineFolders)
			case len(offline) > 0:
				a.lib.err = "部分文件暂时无法读取，已保留记录。请检查连接或权限后重新扫描。"
			default:
				a.lib.err = "部分文件暂时无法读取，请检查连接或权限后重新扫描。"
			}
		}
		a.lib.offline = offline
		a.lib.indexLoaded = true
		if loadIndex || !unchanged {
			a.publishLibrary(items)
		}
		if loadErr != nil && err != nil {
			// A partial scan cannot safely reconstruct an unreadable index.
			a.lib.indexLoaded = false
			a.lib.err = "音乐索引和部分文件暂时无法读取，请检查连接或权限后重新扫描。"
		} else if !unchanged || recovered {
			a.saveLibraryIndex()
		}
		if a.lib.manualScan {
			a.lib.manualScan = false
			if note := stats.summary(len(offline) > 0); note != "" {
				a.say("local-scan", fmt.Sprintf("扫描完成：共 %d 首（%s）", len(items), note))
			} else {
				a.say("local-scan", fmt.Sprintf("本地音乐扫描完成，共 %d 首", len(items)))
			}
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
	items := a.originalCovers(a.lib.snapshot())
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
	return scanLibraryWithStats(context.Background(), dirs, indexed, artDir, offline, nil, progress)
}

func scanLibraryWithStats(ctx context.Context, dirs []string, indexed []download.Item, artDir string, offline *[]download.Item, stats *localScanStats, progress func(int, int)) ([]download.Item, error) {
	type candidate struct {
		path, key string
		size      int64
		at        time.Time
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	paths := make([]candidate, 0, len(indexed))
	var failed error
	unavailable := map[string]bool{}
	noteFailure := func(path string, err error) {
		if failed == nil {
			failed = err
		}
		unavailable[downloadPathKey(path)] = true
		if stats != nil && stats.lastError == "" && err != nil {
			stats.lastError = err.Error()
		}
	}
	walkFailure := func(path string, err error) {
		noteFailure(path, err)
		if stats != nil && errors.Is(err, os.ErrPermission) {
			stats.permissionErrors++
		}
	}
	seen := make(map[string]bool, len(indexed))
	seenSkipped := map[string]bool{}
	for _, dir := range dirs {
		err := local.WalkAudioFiles(ctx, dir, walkFailure, func(p string, d fs.DirEntry) {
			if independent && !losslessPath(p) {
				if key := downloadPathKey(p); !seenSkipped[key] {
					seenSkipped[key] = true
					if stats != nil {
						stats.skippedFormat++
					}
				}
				return
			}
			key := downloadPathKey(p)
			if seen[key] {
				return
			}
			var info fs.FileInfo
			var err error
			if d.Type()&fs.ModeSymlink != 0 {
				info, err = os.Stat(p)
			} else {
				info, err = d.Info()
			}
			if err != nil {
				walkFailure(p, err)
				if stats != nil && !errors.Is(err, os.ErrPermission) {
					stats.skippedCorrupt++
				}
				return
			}
			if !info.Mode().IsRegular() {
				return
			}
			seen[key] = true
			paths = append(paths, candidate{p, key, info.Size(), info.ModTime()})
		})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			noteFailure(dir, err)
			if stats != nil {
				if errors.Is(err, os.ErrPermission) {
					stats.permissionErrors++
				} else {
					stats.offlineFolders++
				}
			}
		}
	}
	var byPath map[string]*download.Item
	if len(paths) > 0 {
		byPath = make(map[string]*download.Item, len(indexed))
		for i := range indexed {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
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
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if it, ok := byPath[item.key]; ok && it.Numbered && it.Keyed && it.Grouped && it.Size == item.size && it.At.Equal(item.at) {
			cached := *it
			cached.Path = path
			out = append(out, cached)
			if stats != nil {
				stats.totalFound++
				if it.Path == path {
					stats.reused++
				}
			}
			continue
		}
		s, err := local.Read(path)
		if err != nil {
			noteFailure(path, err)
			if stats != nil {
				if errors.Is(err, os.ErrPermission) {
					stats.permissionErrors++
				} else {
					stats.skippedCorrupt++
				}
			}
			delete(seen, item.key)
			continue
		}
		if s.Duration == 0 && losslessPath(path) && (item.size == 0 || !validLosslessHeader(path)) {
			if stats != nil {
				stats.skippedCorrupt++
			}
			delete(seen, item.key)
			continue
		}
		out = append(out, download.Item{Track: downloadFileTrack(*s, artDir), Path: path, Size: item.size, At: item.at, Numbered: true, Keyed: true, Grouped: true})
		if stats != nil {
			stats.totalFound++
		}
	}
	if progress != nil {
		progress(len(paths), len(paths))
	}
	paths = nil
	byPath = nil
	if offline != nil && len(unavailable) > 0 {
		var keep []int
		for i := range indexed {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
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

// validLosslessHeader checks whether a FLAC or WAV file begins with a valid
// container signature. Called only when tag parsing yields zero duration so
// healthy files incur no extra I/O.
func validLosslessHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var h [12]byte
	n, err := f.Read(h[:])
	if err != nil || n < 4 {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac":
		if string(h[:4]) == "fLaC" {
			return true
		}
		// FLAC files may carry a prepended ID3v2 header before "fLaC".
		if n >= 10 && string(h[:3]) == "ID3" {
			tagSize := int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f)
			off := int64(10) + tagSize
			if h[3] == 4 && h[5]&0x10 != 0 {
				off += 10
			}
			var magic [4]byte
			if m, err := f.ReadAt(magic[:], off); err == nil && m == 4 && string(magic[:]) == "fLaC" {
				return true
			}
		}
		return false
	case ".wav":
		if n < 12 || string(h[8:12]) != "WAVE" {
			return false
		}
		id := string(h[:4])
		return id == "RIFF" || id == "RF64" || id == "BW64"
	}
	return true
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
	if a.quitting {
		return
	}
	if a.lib.changed != nil {
		a.lib.changed.Reset(localSettle)
		return
	}
	a.lib.changed = time.AfterFunc(localSettle, func() {
		a.post(func() {
			a.lib.changed = nil
			if a.quitting {
				return
			}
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
	time.AfterFunc(250*time.Millisecond, func() {
		a.post(func() {
			if a.quitting {
				return
			}
			a.loadLibrary(false)
		})
	})
}
