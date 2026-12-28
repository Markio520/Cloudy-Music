package player

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Cache keeps the songs played on disk, so that they play again at once,
// and without the network: each as <id>-<level>.mp3 or .flac, with what
// its stream was beside it in <id>-<level>.json. Once they take more than
// the limit, those played longest ago go first.
type Cache struct {
	mu      sync.Mutex
	cond    *sync.Cond
	dir     string // where the songs are, which the listener may move
	limit   int64  // in bytes; 0 keeps nothing
	fresh   map[string]int
	dirty   bool
	waiting int
	running bool
}

// pruneHook, when set, runs at the start of a prune. Tests hold it to
// show that keeping a song does not wait for the directory to be cleaned.
var pruneHook atomic.Pointer[func()]

func setPruneHook(fn func()) {
	if fn == nil {
		pruneHook.Store(nil)
		return
	}
	pruneHook.Store(&fn)
}

// NewCache returns a cache in dir of limit bytes.
func NewCache(dir string, limit int64) *Cache {
	c := &Cache{dir: dir, limit: limit, fresh: map[string]int{}}
	c.cond = sync.NewCond(&c.mu)
	return c
}

// SetLimit changes how much the cache may take, and drops what is over.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	c.limit = limit
	c.mu.Unlock()
	c.pruneWait()
}

// Dir returns the folder the songs are kept in.
func (c *Cache) Dir() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dir
}

// SetDir keeps the songs in dir from now, and drops those kept where they
// were: the listener moved the cache, as off a disk short of room. A song
// coming in still goes where it began, and is not kept.
func (c *Cache) SetDir(dir string) {
	c.mu.Lock()
	old := c.dir
	c.dir = dir
	c.mu.Unlock()
	if old == dir {
		return
	}
	for _, f := range songsIn(old) {
		c.remove(f.path)
	}
	dropParts(old, time.Hour)
	if info, err := os.Lstat(old); err == nil && info.IsDir() {
		os.Remove(old) // only once it is empty
	}
	c.pruneWait()
}

func cacheKey(id int64, level string) string { return fmt.Sprintf("%d-%s", id, level) }

// keepable reports whether a song of level and type ext may be kept: they
// name its file, so only those known, which keep it in the cache's folder.
func keepable(level, ext string) bool {
	return slices.Contains(model.Levels, level) && slices.Contains(model.StreamTypes, ext)
}

// lookup returns a song kept at level or a better one, open to read, with
// its stream.
func (c *Cache) lookup(id int64, level string) (*download, *model.Stream, bool) {
	if c == nil {
		return nil, nil, false
	}
	dir := c.Dir()
	at := max(slices.Index(model.Levels, level), 0)
	for _, lv := range model.Levels[at:] {
		key := cacheKey(id, lv)
		meta, err := os.ReadFile(filepath.Join(dir, key+".json"))
		if err != nil {
			continue
		}
		var st model.Stream
		if json.Unmarshal(meta, &st) != nil || !keepable(lv, st.Type) {
			continue
		}
		path := filepath.Join(dir, key+"."+st.Type)
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		if info, err := f.Stat(); err != nil || info.Size() != st.Size {
			f.Close()
			continue
		}
		// Played now: the last to go.
		now := time.Now()
		os.Chtimes(path, now, now)
		return opened(f, st.Size), &st, true
	}
	return nil, nil, false
}

// download fetches the song into a file. Songs the cache does not keep use
// a temporary spool, removed when playback and its readers have finished.
func (c *Cache) download(id int64, st *model.Stream) *download {
	part := c.part(st)
	if part == nil {
		part, _ = os.CreateTemp("", streamSpools)
		return startDownload(st.URL, st.Size, part, nil, nil)
	}
	keep, settle := c.keeper(id, st)
	return startDownload(st.URL, st.Size, part, keep, settle)
}

// part makes a file for a song of the stream st to come into, or returns
// nil if the cache would not keep it. Each has a name of its own: the same
// song played again while it still comes in has another.
func (c *Cache) part(st *model.Stream) *os.File {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	limit, dir := c.limit, c.dir
	c.mu.Unlock()
	// A song of more than a quarter of it would push out too many.
	if limit <= 0 || st.Size > limit/4 {
		return nil
	}
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	f, err := os.CreateTemp(dir, cacheSpools)
	if err != nil {
		return nil
	}
	return f
}

func (c *Cache) keeper(id int64, st *model.Stream) (func(string, int64) (string, bool), func(string)) {
	return func(part string, n int64) (string, bool) {
		return c.keep(id, st, part, n)
	}, c.settled
}

func (c *Cache) settled(path string) {
	c.forget(path)
	if c.kick() {
		go c.pruneLoop()
	}
}

// keep keeps the song of the stream st, n bytes, from the file part, which
// is closed. It returns where the song is: kept, or still at part. The
// caller settles the file once it has opened it.
func (c *Cache) keep(id int64, st *model.Stream, part string, n int64) (string, bool) {
	c.mu.Lock()
	limit, dir := c.limit, c.dir
	c.mu.Unlock()
	if n > limit/4 || filepath.Dir(part) != filepath.Clean(dir) {
		return part, false
	}
	kept := *st
	if kept.Type == "" {
		kept.Type = "mp3"
	}
	kept.Size = n
	if !keepable(kept.Level, kept.Type) {
		return part, false
	}
	key := cacheKey(id, kept.Level)
	meta, _ := json.Marshal(kept)
	path := filepath.Join(dir, key+"."+kept.Type)
	// keep is called with the download lock held, and the decoder waits
	// on that lock. Protect the name before it exists, then make sure a
	// clean starts after the file is there: one may already have looked.
	c.protect(path)
	if os.Rename(part, path) != nil {
		c.forget(path)
		return part, false
	}
	os.WriteFile(filepath.Join(dir, key+".json"), meta, 0o600)
	if c.kick() {
		go c.pruneLoop()
	}
	return path, true
}

// Size returns how many bytes the songs kept take.
func (c *Cache) Size() int64 {
	var n int64
	for _, f := range songsIn(c.Dir()) {
		n += f.size
	}
	return n
}

// Clear drops every song kept.
func (c *Cache) Clear() {
	for _, f := range songsIn(c.Dir()) {
		c.remove(f.path)
	}
}

type cachedSong struct {
	path string
	size int64
	used time.Time
}

// Neither an audio extension nor a quality suffix alone establishes
// ownership. Accept only the exact names generated by keep.
func cacheSongName(name string) bool {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	i := strings.LastIndexByte(base, '-')
	if i < 1 || ext == "" || !keepable(base[i+1:], ext[1:]) {
		return false
	}
	id, err := strconv.ParseInt(base[:i], 10, 64)
	return err == nil && strconv.FormatInt(id, 10) == base[:i]
}

// songsIn lists the songs kept in dir.
func songsIn(dir string) []cachedSong {
	if dir == "" {
		return nil
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return nil
	}
	entries, _ := os.ReadDir(dir)
	var out []cachedSong
	for _, e := range entries {
		if !cacheSongName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, cachedSong{filepath.Join(dir, e.Name()), info.Size(), info.ModTime()})
	}
	return out
}

func (c *Cache) remove(path string) {
	if !cacheSongName(filepath.Base(path)) {
		return
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || os.Remove(path) != nil {
		return
	}
	meta := strings.TrimSuffix(path, filepath.Ext(path)) + ".json"
	if info, err := os.Lstat(meta); err == nil && info.Mode().IsRegular() {
		os.Remove(meta)
	}
}

func (c *Cache) protect(path string) {
	c.mu.Lock()
	c.fresh[path]++
	c.mu.Unlock()
}

func (c *Cache) forget(path string) {
	c.mu.Lock()
	if c.fresh[path] > 1 {
		c.fresh[path]--
	} else {
		delete(c.fresh, path)
	}
	c.cond.Broadcast()
	c.mu.Unlock()
}

// kick queues a clean and reports whether this call must start it.
func (c *Cache) kick() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dirty = true
	c.cond.Broadcast()
	if c.running {
		return false
	}
	c.running = true
	return true
}

// pruneWait runs a clean to the end. Callers that change the limit or the
// directory expect songs over the limit to be gone before they return.
func (c *Cache) pruneWait() {
	c.mu.Lock()
	c.dirty = true
	c.waiting++
	start := !c.running
	if start {
		c.running = true
		c.mu.Unlock()
		c.pruneLoop()
		c.mu.Lock()
	} else {
		c.cond.Broadcast()
		for c.running {
			c.cond.Wait()
		}
	}
	c.waiting--
	c.mu.Unlock()
}

// pruneLoop drops what is over the limit away from the download lock.
// A pass keeps songs still being handed to playback. Work that arrives
// during the pass is done again; otherwise it waits for that hand-off.
func (c *Cache) pruneLoop() {
	for {
		c.mu.Lock()
		dir, limit := c.dir, c.limit
		c.dirty = false
		c.mu.Unlock()
		c.removeOver(dir, limit)
		c.mu.Lock()
		if c.dirty {
			c.mu.Unlock()
			continue
		}
		if len(c.fresh) > 0 && c.waiting == 0 {
			c.cond.Wait()
			c.mu.Unlock()
			continue
		}
		c.running = false
		c.cond.Broadcast()
		c.mu.Unlock()
		return
	}
}

// removeOver drops the songs played longest ago until the rest fit the limit.
func (c *Cache) removeOver(dir string, limit int64) {
	if dir == "" {
		return
	}
	dropParts(dir, time.Hour)
	songs := songsIn(dir)
	if hook := pruneHook.Load(); hook != nil {
		(*hook)()
	}
	slices.SortFunc(songs, func(a, b cachedSong) int { return a.used.Compare(b.used) })
	var total int64
	for _, f := range songs {
		total += f.size
	}
	for _, f := range songs {
		if total <= limit {
			return
		}
		c.mu.Lock()
		_, fresh := c.fresh[f.path]
		if !fresh {
			c.remove(f.path)
			total -= f.size
		}
		c.mu.Unlock()
	}
}

// dropParts removes the files in dir of songs that never all came in, left
// by an app that quit as they came, untouched for longer than idle: one
// coming in is written to every moment.
func dropParts(dir string, idle time.Duration) {
	dropPartsLike(dir, cacheSpools, idle)
}

// Old numeric-only names cannot be distinguished from user files.
const cacheSpools = "cloudy-music-cache-*.part"

// streamSpools is the name of the temporary files of songs the cache does
// not keep, in the system's temporary folder.
const streamSpools = "cloudy-music-stream-*.part"

// DropStreamSpools removes the temporary files of songs streamed without
// being kept that an app which crashed, or was killed, left behind: those
// untouched for an hour. One still playing is in use, and stays.
func DropStreamSpools() {
	dropPartsLike(os.TempDir(), streamSpools, time.Hour)
}

func dropPartsLike(dir, pattern string, idle time.Duration) {
	if dir == "" {
		return
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return
	}
	// Match names within this exact directory. A directory name containing
	// brackets must never be interpreted as a glob over sibling directories.
	prefix, suffix, _ := strings.Cut(pattern, "*")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		n, ok := strings.CutPrefix(e.Name(), prefix)
		if !ok {
			continue
		}
		n, ok = strings.CutSuffix(n, suffix)
		if !ok {
			continue
		}
		if _, err := strconv.ParseUint(n, 10, 32); err != nil {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > idle {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
