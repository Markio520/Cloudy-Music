package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

type downloadFetcher func(context.Context, model.Track, string, string, download.Layout, download.Progress) (download.Item, error)

// downloadLayout is how downloads go in the download folder, as the
// settings say (#83).
func (a *app) downloadLayout() download.Layout {
	return download.Layout{Folder: a.settings.DownloadDirs, Name: a.settings.DownloadName}
}

// chooseFolder asks for a folder, under title; tests replace it.
var chooseFolder = func(parent *mygo.Window, title, start string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            parent,
		Title:             title,
		DefaultPath:       start,
		ButtonLabel:       "选择",
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// chooseDownloadFolder asks for the folder downloaded songs are kept in;
// tests replace it.
var chooseDownloadFolder = func(parent *mygo.Window, start string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            parent,
		Title:             "选择下载歌曲文件夹",
		DefaultPath:       start,
		ButtonLabel:       "选择",
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// songKey names a download by its song.
type songKey struct{}

func (songKey) key(tr model.Track) string { return strconv.FormatInt(tr.ID, 10) }

// defaultDownloadFolder is where songs go until the listener names another
// folder: Cloudy Downloads among their music.
func (a *app) defaultDownloadFolder() string {
	dir, err := mygo.App.Path(mygo.PathMusic)
	if err != nil || dir == "" {
		if home, herr := os.UserHomeDir(); herr == nil {
			dir = home
		}
	}
	if dir == "" {
		dir = "."
	}

	return filepath.Join(dir, "Cloudy Music Downloads")

}

// downloadFolder is where downloaded songs are kept.
func (a *app) downloadFolder() string {
	if dir := strings.TrimSpace(a.settings.DownloadFolder); dir != "" {
		return dir
	}
	return a.defaultDownloadFolder()
}

// downloadStore is where the index of downloaded songs is kept.
func (a *app) downloadStore() download.Store {
	if a.dl.index == "" {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			a.dl.index = filepath.Join(dir, "downloads.json")
		}
	}
	return download.Store{Path: a.dl.index}
}

// ensureDownloadFolder makes the folder downloaded songs are kept in, and
// returns it.
func (a *app) ensureDownloadFolder() (string, error) {
	dir := a.downloadFolder()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return dir, err
	}
	return dir, nil
}

// setDownloadFolder changes where downloaded songs go. An empty path goes
// back to Cloudy Downloads among the listener's music.
func (a *app) setDownloadFolder(dir string) {
	dir = strings.Trim(strings.TrimSpace(dir), `"`)
	if dir != "" {
		if !filepath.IsAbs(dir) {
			if abs, err := filepath.Abs(dir); err == nil {
				dir = abs
			}
		}
		dir = filepath.Clean(dir)
		if folderRoot(dir) {
			a.toast = "不能把整块磁盘当作下载文件夹"
			a.dl.pathDraft = a.downloadFolder()
			a.redraw()
			return
		}
	}
	next := a.settings
	next.DownloadFolder = dir
	if err := next.saveNow(); err != nil {
		a.toast = "无法写入设置，下载位置未更改"
		a.dl.pathDraft = a.downloadFolder()
		a.redraw()
		return
	}
	a.settings.DownloadFolder = dir
	a.dl.pathDraft = a.downloadFolder()
	a.dl.loaded, a.dl.items, a.dl.err = false, nil, ""
	a.dl.rev++
	a.loadDownloads(true)
	a.redraw()
}

// loadDownloads reads what was saved, and, when asked, reads the folder too
// for files put there by hand. A missing or broken index is rebuilt from the
// folder rather than taking the songs away.
func (a *app) loadDownloads(scan bool) {
	if a.dl.loaded && !scan {
		return
	}
	dir, err := a.ensureDownloadFolder()
	if err != nil {
		a.dl.loaded, a.dl.err = true, "无法打开下载文件夹"
		return
	}
	if a.dl.artDir == "" {
		if cache, e := mygo.App.Path(mygo.PathCache); e == nil {
			a.dl.artDir = filepath.Join(cache, "download-covers")
		}
	}
	a.dl.err = ""
	store := a.downloadStore()
	_, statErr := os.Stat(store.Path)
	missing := os.IsNotExist(statErr)
	items, err := store.Load()
	broken := err != nil && !os.IsNotExist(err)
	if broken {
		items = nil
	}
	if scan || broken || missing {
		a.scanDownloadsLater(dir, items)
		a.checkOrigins()
		return
	}
	if a.win == nil {
		// Deterministic synchronous pruning in headless tests.
		items = existingDownloads(items)
		recoverRetiredCovers(context.Background(), items, a.ownCoversDir(), a.libraryArt())
		sortDownloads(items)
		a.dl.items = items
		a.noteDownloads()
		a.dl.loaded = true
		return
	}
	// Live UI: publish indexed items immediately without blocking the window
	// thread on N synchronous os.Stat syscalls, then prune missing files in
	// the background.
	sortDownloads(items)
	a.dl.items = items
	a.noteDownloads()
	a.dl.loaded = true
	a.pruneDownloadsLater(slices.Clone(items))
}

// pruneDownloadsLater checks indexed download files off the window thread and
// drops entries whose files were removed externally.
func (a *app) pruneDownloadsLater(snapshot []download.Item) {
	if len(snapshot) == 0 {
		return
	}
	gen, revision := a.dl.scanGen, a.dl.rev
	ownDir, artDir := a.ownCoversDir(), a.libraryArt()
	go func() {
		recovered := recoverRetiredCovers(context.Background(), snapshot, ownDir, artDir)
		var missing map[string]bool
		for _, it := range snapshot {
			if _, err := os.Stat(it.Path); err != nil {
				if missing == nil {
					missing = make(map[string]bool)
				}
				missing[downloadPathKey(it.Path)] = true
			}
		}
		if len(missing) == 0 && !recovered {
			return
		}
		a.post(func() {
			if gen != a.dl.scanGen {
				return
			}
			source := a.dl.items
			if recovered && revision == a.dl.rev {
				source = snapshot
			} else if len(missing) == 0 {
				return
			}
			kept := make([]download.Item, 0, len(source))
			for _, it := range source {
				if !missing[downloadPathKey(it.Path)] {
					kept = append(kept, it)
				}
			}
			if len(kept) == len(a.dl.items) && !(recovered && revision == a.dl.rev) {
				return
			}
			a.dl.items = kept
			a.noteDownloads()
			_ = a.saveDownloads()
			a.redraw()
		})
	}()
}

// rescanDownloads triggers a download folder scan and reports completion only
// after the scan actually finishes.
func (a *app) rescanDownloads() {
	a.dl.scanNotify = true
	a.loadDownloads(true)
	if scanning, _, _ := a.scanningDownloads(); scanning {
		a.say("downloads", "正在重新扫描下载文件夹…")
	}
}

// scanDownloadsLater reads the folder away from the window, which shows
// what the index knew meanwhile, and how far the reading has come: a
// folder of thousands of songs may take a minute.
func (a *app) scanDownloadsLater(dir string, indexed []download.Item) {
	a.dl.scanGen++
	gen := a.dl.scanGen
	known := slices.Clone(indexed)
	if a.win == nil {
		known = existingDownloads(known)
	}
	sortDownloads(known)
	a.dl.items, a.dl.loaded = known, true
	a.noteDownloads()
	count := &scanCount{}
	a.dl.scanned = count
	artDir := a.dl.artDir
	ownDir, recoveryDir := a.ownCoversDir(), a.libraryArt()
	run := func() ([]download.Item, error) {
		items, err := scanDownloadFolder(dir, indexed, artDir, func(n, all int) {
			count.all.Store(int64(all))
			count.done.Store(int64(n))
		})
		// A manual rescan can reuse the same legacy records as startup.
		recoverRetiredCovers(context.Background(), items, ownDir, recoveryDir)
		return items, err
	}
	finish := func(items []download.Item, err error) {
		if gen != a.dl.scanGen {
			return // another folder, or another scan, since
		}
		a.dl.scanning = 0
		notify := a.dl.scanNotify
		a.dl.scanNotify = false
		if err != nil {
			a.dl.err = "无法读取下载文件夹"
		}
		// What finished downloading while the folder was read stays.
		have := make(map[string]bool, len(items))
		for _, it := range items {
			have[downloadPathKey(it.Path)] = true
		}
		for _, it := range a.dl.items {
			if !have[downloadPathKey(it.Path)] && pathWithin(dir, it.Path) {
				items = append(items, it)
			}
		}
		sortDownloads(items)
		a.dl.items = items
		a.noteDownloads()
		if err := a.saveDownloads(); err != nil {
			a.dl.err = "无法保存下载记录"
		}
		if notify {
			if a.dl.err != "" {
				a.say("downloads", a.dl.err)
			} else {
				a.say("downloads", fmt.Sprintf("已重新扫描下载文件夹，共 %d 首", len(items)))
			}
		}
		a.redraw()
	}
	a.dl.scanning = gen
	if a.win == nil {
		// No window to come back to (tests): at once.
		finish(run())
		return
	}
	go func() {
		items, err := run()
		a.post(func() { finish(items, err) })
	}()
}

// scanningDownloads reports whether the folder is being read, and how many
// of how many songs are.
func (a *app) scanningDownloads() (bool, int, int) {
	if a.dl.scanning == 0 || a.dl.scanning != a.dl.scanGen || a.dl.scanned == nil {
		return false, 0, 0
	}
	return true, int(a.dl.scanned.done.Load()), int(a.dl.scanned.all.Load())
}

// scanDownloadFolder reads the songs in dir, taking the details of those the
// index knows and reading the rest from their tags or names, one file at a
// time, its cover kept in artDir. It runs away from the window: it touches
// nothing of the app's. progress hears how many of how many it has read.
func scanDownloadFolder(dir string, indexed []download.Item, artDir string, progress func(done, all int)) ([]download.Item, error) {
	// Store indices, not a second copy of every track. Keep the normalized
	// keys for the unreadable-file pass, including duplicate index entries.
	byPath := make(map[string]int, len(indexed))
	keys := make([]string, len(indexed))
	for i := range indexed {
		keys[i] = downloadPathKey(indexed[i].Path)
		byPath[keys[i]] = i
	}
	paths, err := local.Paths(dir)
	if err != nil {
		return existingDownloads(slices.Clone(indexed)), err
	}
	out := make([]download.Item, 0, max(len(paths), len(indexed)))
	seen := make(map[string]bool, len(paths))
	for n, path := range paths {
		if independent && !losslessPath(path) {
			continue
		}
		if progress != nil && n%16 == 0 {
			progress(n, len(paths))
		}
		key := downloadPathKey(path)
		idx, ok := byPath[key]
		var it download.Item
		if ok {
			it = indexed[idx]
		}
		info, statErr := os.Stat(path)
		// Another app wrote its tags since it was read: read again (#347).
		changed := ok && statErr == nil && ((!it.ModTime.IsZero() && !it.ModTime.Equal(info.ModTime())) ||
			(it.Size > 0 && it.Size != info.Size()))
		if ok && !changed && downloadComplete(it.Track) && (it.Numbered || it.Tagged) && (it.Tagged || it.Matched || it.Keyed) && it.Grouped {
			// The index says all there is: the file need not be read.
			seen[key] = true
			it.Path = path
		} else {
			s, err := local.Read(path)
			if err != nil {
				continue
			}
			seen[key] = true
			switch {
			case !ok || changed && it.Level == "":
				// A file of the listener's, or one whose tags they changed:
				// what its tags say now.
				was := it
				it = download.Item{Track: downloadFileTrack(*s, artDir), Path: path, Numbered: true, Keyed: true, Grouped: true}
				it.Size, it.At = was.Size, was.At
				// Downloaded by Cloudy, it says which song it is.
				it.Tagged = s.NeteaseID > 0
			default:
				it.Path = path
				it.Track = downloadDetails(it.Track, *s)
				it.Numbered, it.Keyed, it.Grouped = true, true, true
			}
			if statErr == nil {
				it.ModTime = info.ModTime()
			}
		}
		if statErr == nil {
			if it.Size == 0 || changed {
				it.Size = info.Size()
			}
			if it.At.IsZero() {
				it.At = info.ModTime()
			}
		}
		out = append(out, it)
	}
	if progress != nil {
		progress(len(paths), len(paths))
	}
	// A file the scanner could not read still belongs to the listener if
	// the index knows it: keep it listed, so playback can report the fault.
	for i, key := range keys {
		if seen[key] {
			continue
		}
		it := indexed[i]
		if _, err := os.Stat(it.Path); err == nil && pathWithin(dir, it.Path) {
			out = append(out, it)
		}
	}
	return out, nil
}

// downloadComplete reports whether an index entry has all downloadDetails
// would fill from the file.
func downloadComplete(tr model.Track) bool {
	return tr.Name != "" && len(tr.Artists) > 0 && tr.Album.Name != "" && tr.Duration > 0
}

// downloadDetails fills what an index entry left empty from the file's tags.
func downloadDetails(tr model.Track, s local.Song) model.Track {
	if tr.Name == "" {
		tr.Name = s.Title
	}
	if len(tr.Artists) == 0 {
		artist := strings.TrimSpace(s.Artist)
		if artist == "" {
			artist = "未知歌手"
		}
		tr.Artists = []model.Artist{{Name: artist}}
	}
	if tr.Album.Name == "" {
		tr.Album.Name = s.Album
	}
	if tr.Album.TagArtist == "" {
		tr.Album.TagArtist = s.AlbumArtist
	}
	if tr.Duration <= 0 {
		tr.Duration = s.Duration.Milliseconds()
	}
	numberTrack(&tr, s)
	return tr
}

// numberTrack gives tr the track and disc numbers of its file's tags,
// where it has none of its own.
func numberTrack(tr *model.Track, s local.Song) {
	if tr.No == 0 {
		tr.No = model.Num(s.Track)
	}
	if tr.Cd == 0 {
		tr.Cd = model.Num(s.Disc)
	}
}

// existingDownloads keeps those of items whose file is still there.
func existingDownloads(items []download.Item) []download.Item {
	out := items[:0]
	for _, it := range items {
		if _, err := os.Stat(it.Path); err == nil {
			out = append(out, it)
		}
	}
	return out
}

func sortDownloads(items []download.Item) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].At.Equal(items[j].At) {
			return items[i].Path < items[j].Path
		}
		return items[i].At.After(items[j].At)
	})
}

// downloadPathKey compares paths as the system does: Windows ignores case,
// the others do not.
func downloadPathKey(path string) string {
	if !filepath.IsAbs(path) {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

// pathWithin reports whether path is in dir or one of its folders.
func pathWithin(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// saveDownloads keeps the index, and says whether it could.
func (a *app) saveDownloads() error {
	return a.downloadStore().Save(persistentDownloadItems(a.originalCovers(a.dl.items)))
}

// downloadTracks are the downloaded songs as the player queues them: each
// one plays from its file even if the source is no longer available.
func (a *app) downloadTracks() []model.Track {
	// Made again only when the downloads changed: a fresh slice each frame
	// also kept the search and the sort of the page from being cached.
	if a.dl.tracks != nil && a.dl.tracksRev == a.dl.rev && len(a.dl.tracks) == len(a.dl.items) {
		return a.dl.tracks
	}
	tracks := make([]model.Track, 0, len(a.dl.items))
	for _, it := range a.dl.items {
		tr := it.Track
		tr.LocalPath, tr.Privilege, tr.Fee, tr.ProgramID, tr.Reason = it.Path, nil, 0, 0, ""
		tracks = append(tracks, tr)
	}
	a.dl.tracks, a.dl.tracksRev = tracks, a.dl.rev
	return tracks
}

// ensureDownloadStats recomputes cached summary stats purely from in-memory
// items whenever rev or item count changed. Never calls os.Stat on render frames.
func (a *app) ensureDownloadStats() {
	if a.dl.statsRev == a.dl.rev && a.dl.statsLen == len(a.dl.items) && (a.dl.statsRev > 0 || len(a.dl.items) == 0) {
		return
	}
	a.computeDownloadStats()
}

// computeDownloadStats caches total bytes, total duration and up to 3 unique
// cover URLs from a.dl.items without touching disk.
func (a *app) computeDownloadStats() {
	var totalBytes int64
	var totalDur time.Duration
	for i := range a.dl.items {
		it := &a.dl.items[i]
		if it.Size > 0 {
			totalBytes += it.Size
		}
		totalDur += it.Track.Length()
	}
	a.dl.totalBytes = totalBytes
	a.dl.totalDur = totalDur
	a.dl.statsRev = a.dl.rev
	a.dl.statsLen = len(a.dl.items)
}

// downloadBytes is how much the downloaded songs take, served from cache with
// zero per-frame disk syscalls.
func (a *app) downloadBytes() int64 {
	a.ensureDownloadStats()
	return a.dl.totalBytes
}

// downloadDuration is the cached total duration of downloaded songs.
func (a *app) downloadDuration() time.Duration {
	a.ensureDownloadStats()
	return a.dl.totalDur
}

// noteDownloads tells the player where the downloaded songs are, after
// a.dl.items changed: a song downloaded plays from its file wherever it is
// started from.
func (a *app) noteDownloads() {
	a.dl.rev++
	a.catalog.dropMerged()
	a.applyOwnCovers(a.dl.items)
	files := downloadIndex(a.dl.items)
	a.dl.files.Store(files)
	a.computeDownloadStats()
	a.noteLocalFiles()
}

// noteDownloadsAtStart reads the index of downloads off the window, for the
// player to know them before the downloads page is first opened. What the
// page reads, if it comes first, stays.
func (a *app) noteDownloadsAtStart() {
	a.noteOriginsAtStart()
	store := a.downloadStore()
	go func() {
		items, err := store.Load()
		if err != nil {
			return
		}
		files := downloadIndex(items)
		a.dl.files.CompareAndSwap(nil, files)
	}()
}

func downloadIndex(items []download.Item) map[string]string {
	files := make(map[string]string, len(items))
	for _, it := range items {
		for _, key := range it.Track.IdentityKeys() {
			if key != "" && files[key] == "" {
				files[key] = it.Path
			}
		}
	}
	return files
}

// downloadedFile is safe on the playback goroutine and never touches the disk.
func (a *app) downloadedFile(tr model.Track) string {
	if path := a.originFile(tr); path != "" {
		return path
	}
	files, _ := a.dl.files.Load().(map[string]string)
	for _, key := range tr.IdentityKeys() {
		if path := files[key]; path != "" {
			return path
		}
	}
	return ""
}
func (a *app) hasDownload(tr model.Track, verify bool) bool {
	if !verify {
		return a.downloadedFile(tr) != ""
	}
	if a.checkedOriginFile(tr) != "" {
		return true
	}
	for _, it := range a.dl.items {
		if tr.SameRecording(&it.Track) {
			if _, err := os.Stat(it.Path); err == nil {
				return true
			}
		}
	}
	return false
}

// startDownload adds a song to what is downloaded, or says why it cannot.
func (a *app) startDownload(tr model.Track) {
	if tr.LocalPath != "" || tr.ProgramID != 0 {
		return
	}
	if !tr.Playable() {
		a.toast = "这首歌暂时没有下载权限"
		a.redraw()
		return
	}
	a.loadDownloads(false)
	if a.hasDownload(tr, true) {
		a.toast = "这首歌已经下载过了"
		a.redraw()
		return
	}
	q := &a.dl.queue
	if cur, ok := q.current(); ok && cur.ID == tr.ID {
		a.toast = "这首歌正在下载"
		a.redraw()
		return
	}
	if !q.add(tr) {
		a.toast = "这首歌已经在下载队列里"
		a.redraw()
		return
	}
	a.toast = "已加入下载：" + tr.Name
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// pumpDownload starts the next song queued, unless one is downloading.
func (a *app) pumpDownload() {
	q := &a.dl.queue
	if q.Running != nil || len(q.Waiting) == 0 {
		return
	}
	dir, err := a.ensureDownloadFolder()
	if err != nil {
		// A drive not plugged in, as one may be: every song waits among
		// those that failed, to be tried again.
		a.toast = "无法创建下载文件夹"
		for _, tr := range q.Waiting {
			q.fail(tr, "无法创建下载文件夹")
		}
		q.Waiting = nil
		return
	}
	tr, _ := q.next()
	level, layout := a.downloadLevel(), a.downloadLayout()
	// Capture the same instance's fetcher with the job. No background read
	// of a shared setting after the queue has been stopped or replaced.
	fetch := a.dl.fetch
	if fetch == nil {
		fetch = download.FetchAs
	}
	q.run(tr, a.post, a.postQuiet(a.downloadProgressShown), func(ctx context.Context, progress func(done, size int64)) func() {
		item, err := fetch(ctx, tr, level, dir, layout, progress)
		if err == nil {
			item.Tagged = tagDownload(item)
		}
		return func() { a.finishDownload(item, err) }
	})
}

// downloadProgressShown reports whether how far the song downloading has
// come is on screen: on the downloads page, or in the queue's window.
func (a *app) downloadProgressShown() bool {
	return a.dl.view.open || a.route.page == pageDownloads && !a.nowPlaying
}

// finishDownload lists what arrived, or says why it did not, and starts the
// next one queued.
func (a *app) finishDownload(item download.Item, err error) {
	tr := a.dl.queue.finish()
	switch {
	case err == nil && !pathWithin(a.downloadFolder(), item.Path):
		// The folder was changed meanwhile: the song is in the one before,
		// which the list is not of any more.
		a.toast = "已下载到之前的文件夹：" + item.Track.Name
	case err == nil:
		// It takes the place of the record of its file, and of one of the
		// same song whose file was deleted by hand (#86 downloads it again):
		// else the song is listed twice.
		keep := make([]download.Item, 0, len(a.dl.items)+1)
		keep = append(keep, item)
		for _, it := range a.dl.items {
			if downloadPathKey(it.Path) == downloadPathKey(item.Path) {
				continue
			}
			if item.Track.ID > 0 && it.Track.ID == item.Track.ID {
				if _, err := os.Stat(it.Path); err != nil {
					continue
				}
			}
			keep = append(keep, it)
		}
		a.dl.items = keep
		sortDownloads(a.dl.items)
		a.noteDownloads()
		a.dl.loaded = true
		if saveErr := a.saveDownloads(); saveErr != nil {
			a.toast = "已下载：" + item.Track.Name + "，但下载记录没有保存"
		} else {
			a.toast = "已下载：" + item.Track.Name
		}
	case errors.Is(err, context.Canceled):
		a.toast = "已取消下载"
	case errors.Is(err, player.ErrNoCopyright):
		a.toast = "这首歌暂无版权，不能下载"
		a.dl.queue.fail(tr, "暂无版权")
	case errors.Is(err, player.ErrUnavailable):
		a.toast = "这首歌暂时不能下载"
		a.dl.queue.fail(tr, "没有下载权限")
	default:
		a.toast = "下载失败：" + err.Error()
		a.dl.queue.fail(tr, err.Error())
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// cancelDownload stops the song being saved and goes on with the queue.
func (a *app) cancelDownload() {
	if !a.dl.queue.stop() {
		return
	}
	a.toast = "已取消下载"
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// pickDownloadFolder asks for another folder, and reads it once chosen.
func (a *app) pickDownloadFolder() {
	start := a.downloadFolder()
	go func() {
		dir, err := chooseDownloadFolder(a.win, start)
		if err != nil || dir == "" {
			return
		}
		a.post(func() { a.setDownloadFolder(dir) })
	}()
}

func (a *app) openDownloadFolder() {
	dir, err := a.ensureDownloadFolder()
	if err == nil {
		err = mygo.Shell.OpenPath(dir)
	}
	if err != nil {
		a.toast = "无法打开下载文件夹"
	}
}

// folderRoot reports whether dir is a whole volume: reading or filling one
// of those is never what the listener meant.
func folderRoot(dir string) bool {
	if vol := filepath.VolumeName(dir); vol != "" {
		return filepath.Clean(dir) == filepath.Clean(vol+string(filepath.Separator))
	}
	return filepath.Clean(dir) == string(filepath.Separator)
}

// downloadFileTrack is the song a file is, its cover kept in artDir.
func downloadFileTrack(s local.Song, artDir string) model.Track {
	tr := model.Track{
		ID:        downloadFileID(s.Path),
		Name:      s.Title,
		Duration:  s.Duration.Milliseconds(),
		LocalPath: s.Path,
	}
	if tr.Name == "" {
		tr.Name = strings.TrimSuffix(filepath.Base(s.Path), filepath.Ext(s.Path))
	}
	artist := strings.TrimSpace(s.Artist)
	if artist == "" {
		artist = "未知歌手"
	}
	tr.Artists = []model.Artist{{Name: artist}}
	tr.Album.Name = strings.TrimSpace(s.Album)
	if tr.Album.Name == "" {
		tr.Album.Name = "未知专辑"
	}
	tr.Album.TagArtist = s.AlbumArtist
	if cover := downloadCover(s, artDir); cover != "" {
		tr.Album.PicURL = cover
	}
	numberTrack(&tr, s)
	return tr
}

// downloadFileID names a file apart from catalog songs: a hash of its
// path, below zero, the same each time the folder is read.
func downloadFileID(path string) int64 {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(filepath.Clean(path))))
	return -int64(h.Sum64()&0x3fffffffffffffff) - 1
}

// downloadCover keeps s's embedded cover in dir, or the cache's folder for
// them when dir is empty, and returns its path.
func downloadCover(s local.Song, dir string) string {
	return cacheEmbeddedCover(s, dir, false)
}

func cacheEmbeddedCover(s local.Song, dir string, verify bool) string {
	if len(s.Picture) == 0 {
		return ""
	}
	if dir == "" {
		cache, err := mygo.App.Path(mygo.PathCache)
		if err != nil {
			return ""
		}
		dir = filepath.Join(cache, "download-covers")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	h := fnv.New64a()
	h.Write(s.Picture)
	h.Write([]byte(s.PictureMIME))
	ext := ".jpg"
	switch {
	case strings.Contains(strings.ToLower(s.PictureMIME), "png"):
		ext = ".png"
	case strings.Contains(strings.ToLower(s.PictureMIME), "webp"):
		ext = ".webp"
	}
	path := filepath.Join(dir, fmt.Sprintf("%x%s", h.Sum64(), ext))
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return ""
		}
		if info.Size() == int64(len(s.Picture)) {
			// Only legacy recovery needs a byte check before discarding the
			// recovery hint. Avoid rereading every album on ordinary scans.
			if !verify {
				return path
			}
			if data, err := os.ReadFile(path); err == nil && bytes.Equal(data, s.Picture) {
				return path
			}
		}
	} else if !os.IsNotExist(err) {
		return ""
	}
	if err := atomicfile.WriteFile(path, s.Picture, 0o600); err != nil {
		return ""
	}
	return path
}

// downloadedSongActions lists what can be done with a song whose file is
// here: its title or path copied, and its file shown in the file manager.
// songActions puts 下一首播放 before them.
func (a *app) downloadedSongActions(tr *model.Track) [][]menuAction {
	song := *tr
	groups := [][]menuAction{
		{
			{label: "复制歌名", icon: iconCopy, do: func() { copyText(tr.Name) }},
			{label: "复制文件路径", icon: iconCopy, do: func() { copyText(tr.LocalPath) }},
		},
		{{label: "在文件夹中显示", icon: iconFolder, do: func() { mygo.Shell.ShowItemInFolder(tr.LocalPath) }}},
	}
	groups = append(groups, append([]menuAction{{label: "下载歌词", icon: iconLyrics, do: func() { a.openLyricDownload(song) }}}, a.ownLyricsActions(song)...))
	if tr.LocalPath != "" {
		groups = append(groups, a.ownCoverActions(ownSongKey(tr.LocalPath), tr.LocalPath))
	}
	// Only what Cloudy downloaded: the listener's own music stays theirs.
	if a.inDownloads(tr.LocalPath) {
		groups = append(groups, []menuAction{{label: "从本地删除", icon: iconTrash, danger: true, do: func() { a.confirmDeleteDownload(*tr) }}})
	}
	return groups
}
