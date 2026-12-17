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
)

type fileEntry struct {
	name   string
	folder bool
}

type fileLibrary struct {
	*privateSource
	list  func(context.Context, libraryCredential, string, int) ([]fileEntry, bool, error)
	mu    sync.Mutex
	files map[string]string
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
	files := map[string]string{}
	requests := 0
	for i := 0; i < len(dirs) && requests < maxRequests; i++ {
		for page := 1; requests < maxRequests; page++ {
			if err := ctx.Err(); err != nil {
				return nil, "", err
			}
			entries, more, err := s.list(ctx, c, dirs[i], page)
			if err != nil {
				return nil, "", err
			}
			requests++
			for _, item := range entries {
				name := item.name
				if name == "" || name == "." || name == ".." || strings.Contains(name, "/") || !safeLibraryPath("/"+name) {
					continue
				}
				file := path.Join(dirs[i], name)
				if item.folder {
					if len(dirs) < maxRequests {
						dirs = append(dirs, file)
					}
					continue
				}
				ext := path.Ext(name)
				title := strings.TrimSuffix(name, ext)
				codec := libraryCodec(strings.TrimPrefix(ext, "."))
				if codec == "" || strings.TrimSpace(title) == "" || !strings.Contains(normalized(title), term) {
					continue
				}
				sum := sha256.Sum256([]byte(file))
				id := hex.EncodeToString(sum[:])
				if key != "" {
					if key == id {
						return nil, file, nil
					}
					continue
				}
				if _, ok := files[id]; ok {
					continue
				}
				files[id] = file
				out = append(out, Track{SourceID: s.id, Key: id, Title: title, Codec: codec})
				if len(out) == searchLimit {
					break
				}
			}
			if !more || len(out) == searchLimit {
				break
			}
		}
		if len(out) == searchLimit {
			break
		}
	}
	if key != "" {
		return nil, "", errors.New("library file not found")
	}
	s.mu.Lock()
	s.files = files
	s.mu.Unlock()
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
