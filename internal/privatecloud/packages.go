//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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
	info    PackageInfo
}

// PackageSourceInfo describes one declared source inside a signed package so
// a device can review version, origin and permissions before downloading it.
type PackageSourceInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Origin      string   `json:"origin"`
	Permissions []string `json:"permissions"`
	Codecs      []string `json:"codecs,omitempty"`
}

// PackageInfo is the server-side summary of one valid signed package file.
// The file itself is still downloaded and verified by the client; this only
// lets the device show what is available before asking the user to confirm.
type PackageInfo struct {
	ID          string              `json:"id"`
	Format      int                 `json:"format"`
	Version     string              `json:"version"`
	MinClient   string              `json:"minClient"`
	Size        int64               `json:"size"`
	SHA256      string              `json:"sha256"`
	Fingerprint string              `json:"fingerprint"`
	Sources     []PackageSourceInfo `json:"sources"`
}

func packageInfoOf(p sourcepack.Preview, size int64, sha string) PackageInfo {
	info := PackageInfo{
		ID: p.ID, Format: p.Format, Version: p.Version, MinClient: p.MinClient,
		Size: size, SHA256: sha, Fingerprint: p.Fingerprint,
	}
	for _, ch := range p.Sources {
		info.Sources = append(info.Sources, PackageSourceInfo{
			ID: ch.ID, Name: ch.Source.Name, Origin: ch.Origin,
			Permissions: append([]string(nil), ch.Permissions...),
			Codecs:      append([]string(nil), ch.Codecs...),
		})
	}
	return info
}

func (s *Server) invalidatePkgCache() {
	s.pkgMu.Lock()
	clear(s.pkgCache)
	s.pkgMu.Unlock()
}

func (s *Server) listValidPackageInfos() ([]PackageInfo, error) {
	root, err := os.OpenRoot(s.PackageDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	infos := []PackageInfo{}
	seen := make(map[string]struct{}, len(entries))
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
		seen[name] = struct{}{}
		sz, mt := info.Size(), info.ModTime().UnixNano()
		s.pkgMu.Lock()
		cached, hit := s.pkgCache[name]
		s.pkgMu.Unlock()
		if hit && cached.size == sz && cached.modTime == mt {
			if cached.valid {
				infos = append(infos, cached.info)
			}
			continue
		}
		file, err := root.Open(name)
		if err != nil {
			delete(seen, name)
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(file, sourcepack.MaxSize+1))
		_ = file.Close()
		var meta pkgMeta
		meta.size, meta.modTime = sz, mt
		if err == nil && len(raw) <= sourcepack.MaxSize {
			if p, err := sourcepack.Parse(raw); err == nil && p.ID == id {
				sum := sha256.Sum256(raw)
				meta.valid = true
				meta.info = packageInfoOf(p, sz, hex.EncodeToString(sum[:]))
			}
		}
		s.pkgMu.Lock()
		s.pkgCache[name] = meta
		s.pkgMu.Unlock()
		if meta.valid {
			infos = append(infos, meta.info)
		}
	}
	s.pkgMu.Lock()
	for k := range s.pkgCache {
		if _, ok := seen[k]; !ok {
			delete(s.pkgCache, k)
		}
	}
	s.pkgMu.Unlock()
	return infos, nil
}

func (s *Server) listValidPackageIDs() ([]string, error) {
	infos, err := s.listValidPackageInfos()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(infos))
	for _, info := range infos {
		names = append(names, info.ID)
	}
	return names, nil
}

// packageInfos lists metadata for every valid signed package without sending
// the package bytes. Devices still download and verify the signed file itself.
func (s *Server) packageInfos(w http.ResponseWriter, r *http.Request, hash string) {
	var owner string
	if s.db.QueryRow(deviceOwnerSQL, hash).Scan(&owner) != nil {
		w.WriteHeader(403)
		return
	}
	var query struct{}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&query) != nil {
		w.WriteHeader(400)
		return
	}
	infos, err := s.listValidPackageInfos()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	_ = json.NewEncoder(w).Encode(infos)
}

// An authenticated device may only read signed, flat files whose basename
// matches the verified ID. Administration is a local filesystem operation.
func (s *Server) PackageDir() string { return filepath.Join(s.dir, "packages") }
func (s *Server) packages(w http.ResponseWriter, r *http.Request, hash string) {
	var owner string
	if s.db.QueryRow(deviceOwnerSQL, hash).Scan(&owner) != nil {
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
			s.pkgMu.Lock()
			delete(s.pkgCache, name)
			s.pkgMu.Unlock()
			w.WriteHeader(404)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > sourcepack.MaxSize {
			s.pkgMu.Lock()
			delete(s.pkgCache, name)
			s.pkgMu.Unlock()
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
			meta := pkgMeta{size: sz, modTime: mt, valid: valid}
			if valid {
				sum := sha256.Sum256(raw)
				meta.info = packageInfoOf(p, sz, hex.EncodeToString(sum[:]))
			}
			s.pkgMu.Lock()
			s.pkgCache[name] = meta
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
