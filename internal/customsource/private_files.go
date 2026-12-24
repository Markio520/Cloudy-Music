package customsource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"path"
	"strings"
	"sync"
	"sync/atomic"
)

type fileEntry struct {
	name   string
	folder bool
}

const maxFileCache = 4096

type cachedFile struct {
	id, path string
}

type fileLibrary struct {
	*privateSource
	list  func(context.Context, libraryCredential, string, int) ([]fileEntry, bool, error)
	mu    sync.Mutex
	files map[string]string
	order []string
	// The last walk of the folders left out one the server would not list.
	partial atomic.Bool
}

// folderFailure reports whether err is the server's word on one folder, which
// then is left out; a login no longer taken, a limit or an outage is not.
func folderFailure(err error) bool {
	var se *statusError
	return errors.As(err, &se) && se.Code != http.StatusUnauthorized && se.Code != http.StatusTooManyRequests
}

// Partial reports whether a file library left out folders it could not read.
func (m *Manager) Partial() bool {
	if m == nil {
		return false
	}
	for _, s := range m.sources {
		if f, ok := s.(*fileLibrary); ok && f.partial.Load() {
			return true
		}
	}
	return false
}

func (s *fileLibrary) cacheFiles(items []cachedFile) {
	if len(items) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files == nil {
		s.files = make(map[string]string, min(len(items), maxFileCache))
	}
	for _, item := range items {
		if item.id == "" || item.path == "" {
			continue
		}
		if _, ok := s.files[item.id]; ok {
			s.files[item.id] = item.path
			continue
		}
		for len(s.files) >= maxFileCache && len(s.order) > 0 {
			oldest := s.order[0]
			s.order = s.order[1:]
			delete(s.files, oldest)
		}
		s.files[item.id] = item.path
		s.order = append(s.order, item.id)
	}
	if len(s.order) == 0 {
		s.order = nil
	} else if cap(s.order) > maxFileCache*2 && len(s.order) <= maxFileCache {
		s.order = append([]string(nil), s.order...)
	}
}

func (s *fileLibrary) Check(ctx context.Context) error {
	c, err := s.credential()
	if err != nil {
		return err
	}
	_, _, err = s.list(ctx, c, s.root(c), 1)
	return err
}

func (s *fileLibrary) root(c libraryCredential) string {
	if s.kind == "openlist" && c.Root != "" {
		return path.Clean(c.Root)
	}
	return "/"
}

func (s *fileLibrary) Search(ctx context.Context, term string) ([]Track, error) {
	tracks, _, err := s.scan(ctx, normalized(term), "")
	return tracks, err
}

// Only a hash of the path is stored in the queue. A cold manager walks the
// same bounded directory tree to recover the file after a restart.
func (s *fileLibrary) scan(ctx context.Context, term, key string) ([]Track, string, error) {
	c, err := s.credential()
	if err != nil {
		return nil, "", err
	}
	const maxRequests = 64
	dirs := []string{s.root(c)}
	var out []Track
	var discovered []cachedFile
	var matched []cachedFile
	seenOut := map[string]bool{}
	defer func() {
		s.cacheFiles(discovered)
		s.cacheFiles(matched)
	}()
	requests := 0
	skipped := false
	for i := 0; i < len(dirs) && requests < maxRequests; i++ {
		for page := 1; requests < maxRequests; page++ {
			if err := ctx.Err(); err != nil {
				return nil, "", err
			}
			entries, more, err := s.list(ctx, c, dirs[i], page)
			requests++
			if err != nil {
				if i > 0 && ctx.Err() == nil && folderFailure(err) {
					skipped = true
					break
				}
				return nil, "", err
			}
			var foundFile string
			for _, item := range entries {
				name := item.name
				if name == "" || name == "." || name == ".." || strings.Contains(name, "/") || !safeLibraryPath("/"+name) {
					continue
				}
				file := path.Join(dirs[i], name)
				if item.folder {
					if foundFile == "" && len(out) < searchLimit && len(dirs) < maxRequests {
						dirs = append(dirs, file)
					}
					continue
				}
				ext := path.Ext(name)
				title := strings.TrimSuffix(name, ext)
				codec := libraryCodec(strings.TrimPrefix(ext, "."))
				if codec == "" || strings.TrimSpace(title) == "" {
					continue
				}
				sum := sha256.Sum256([]byte(file))
				id := hex.EncodeToString(sum[:])
				discovered = append(discovered, cachedFile{id: id, path: file})
				if key != "" {
					if key == id {
						foundFile = file
						matched = append(matched, cachedFile{id: id, path: file})
					}
					continue
				}
				if len(out) == searchLimit || !strings.Contains(normalized(title), term) || seenOut[id] {
					continue
				}
				seenOut[id] = true
				matched = append(matched, cachedFile{id: id, path: file})
				out = append(out, Track{SourceID: s.id, Key: id, Title: title, Codec: codec})
			}
			if foundFile != "" {
				return nil, foundFile, nil
			}
			if !more || len(out) == searchLimit {
				break
			}
		}
		if len(out) == searchLimit {
			break
		}
	}
	s.partial.Store(skipped)
	if key != "" {
		if skipped {
			return nil, "", errors.New("library folders unreadable")
		}
		return nil, "", errors.New("library file not found")
	}
	return out, "", nil
}

func (s *fileLibrary) Resolve(ctx context.Context, t Track) (Result, error) {
	if len(t.Key) != sha256.Size*2 {
		return Result{}, errLibrary
	}
	if _, err := hex.DecodeString(t.Key); err != nil {
		return Result{}, errLibrary
	}
	c, err := s.credential()
	if err != nil {
		return Result{}, err
	}
	s.mu.Lock()
	file := s.files[t.Key]
	s.mu.Unlock()
	if file == "" {
		_, file, err = s.scan(ctx, "", t.Key)
		if err != nil {
			return Result{}, err
		}
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	var req *http.Request
	if s.kind == "webdav" {
		req, err = s.davRequest(ctx, c, file, http.MethodGet)
	} else {
		if !strings.HasPrefix(file, strings.TrimSuffix(s.root(c), "/")+"/") {
			return Result{}, errLibrary
		}
		req, err = s.openFile(ctx, c, file)
	}
	if err != nil {
		return Result{}, err
	}
	return libraryResult(req, t), nil
}
