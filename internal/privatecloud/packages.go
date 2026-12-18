//go:build !android

package privatecloud

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type pkgMeta struct {
	size    int64
	modTime int64
	valid   bool
}

func (s *Server) invalidatePkgCache() {
	s.pkgMu.Lock()
	clear(s.pkgCache)
	s.pkgMu.Unlock()
}

func (s *Server) listValidPackageIDs() ([]string, error) {
	root, err := os.OpenRoot(s.PackageDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".cloudysource") {
			continue
		}
		id := strings.TrimSuffix(name, ".cloudysource")
		info, err := entry.Info()
		if err != nil || info.Size() > sourcepack.MaxSize {
			continue
		}
		sz, mt := info.Size(), info.ModTime().UnixNano()
		s.pkgMu.Lock()
		cached, hit := s.pkgCache[name]
		s.pkgMu.Unlock()
		if hit && cached.size == sz && cached.modTime == mt {
			if cached.valid {
				names = append(names, id)
			}
			continue
		}
		file, err := root.Open(name)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(file, sourcepack.MaxSize+1))
		_ = file.Close()
		valid := false
		if err == nil && len(raw) <= sourcepack.MaxSize {
			if p, err := sourcepack.Parse(raw); err == nil && p.ID == id {
				valid = true
			}
		}
		s.pkgMu.Lock()
		s.pkgCache[name] = pkgMeta{size: sz, modTime: mt, valid: valid}
		s.pkgMu.Unlock()
		if valid {
			names = append(names, id)
		}
	}
	return names, nil
}

// An authenticated device may only read signed, flat files whose basename
// matches the verified ID. Administration is a local filesystem operation.
func (s *Server) PackageDir() string { return filepath.Join(s.dir, "packages") }
func (s *Server) packages(w http.ResponseWriter, r *http.Request, hash string) {
	var auth int
	if s.db.QueryRow("SELECT 1 FROM devices WHERE hash=?", hash).Scan(&auth) != nil {
		w.WriteHeader(403)
		return
	}
	var query struct{ ID string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&query) != nil {
		w.WriteHeader(400)
		return
	}
	if query.ID != "" {
		if strings.Contains(query.ID, "..") || strings.ContainsAny(query.ID, `/\`) {
			w.WriteHeader(400)
			return
		}
		root, err := os.OpenRoot(s.PackageDir())
		if err != nil {
			w.WriteHeader(500)
			return
		}
		defer root.Close()
		name := query.ID + ".cloudysource"
		file, err := root.Open(name)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > sourcepack.MaxSize {
			w.WriteHeader(404)
			return
		}
		sz, mt := info.Size(), info.ModTime().UnixNano()
		s.pkgMu.Lock()
		cached, hit := s.pkgCache[name]
		s.pkgMu.Unlock()
		valid := hit && cached.size == sz && cached.modTime == mt && cached.valid
		if !valid {
			raw, rErr := io.ReadAll(io.LimitReader(file, sourcepack.MaxSize+1))
			if rErr != nil || len(raw) > sourcepack.MaxSize {
				w.WriteHeader(404)
				return
			}
			p, pErr := sourcepack.Parse(raw)
			valid = pErr == nil && p.ID == query.ID
			s.pkgMu.Lock()
			s.pkgCache[name] = pkgMeta{size: sz, modTime: mt, valid: valid}
			s.pkgMu.Unlock()
			if !valid {
				w.WriteHeader(404)
				return
			}
			if _, sErr := file.Seek(0, io.SeekStart); sErr != nil {
				w.WriteHeader(500)
				return
			}
		}
		// Stream JSON base64 string directly without holding a second 5.3 MiB buffer in heap.
		_, _ = w.Write([]byte{'"'})
		enc := base64.NewEncoder(base64.StdEncoding, w)
		var buf [32 << 10]byte
		_, _ = io.CopyBuffer(enc, io.LimitReader(file, sourcepack.MaxSize), buf[:])
		_ = enc.Close()
		_, _ = w.Write([]byte("\"\n"))
		return
	}
	names, err := s.listValidPackageIDs()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	_ = json.NewEncoder(w).Encode(names)
}
