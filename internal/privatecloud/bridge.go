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

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
)

// bridgeMeta caches the validity of one signed bridge manifest and the
// binary it describes. Only small metadata is kept in memory.
type bridgeMeta struct {
	size        int64
	modTime     int64
	valid       bool
	manifest    []byte
	binarySHA   string
	binarySize  int64
}

// BridgeDir is where administrators place signed bridge manifests
// (*.cloudybridge) and their executables (<sha256>.exe). It is a local
// filesystem operation, like packages; authorized devices only read it.
func (s *Server) BridgeDir() string { return filepath.Join(s.dir, "bridge") }

func (s *Server) invalidateBridgeCache() {
	s.pkgMu.Lock()
	clear(s.bridgeCache)
	s.pkgMu.Unlock()
}

// listBridgeManifests returns canonical signed manifests for every valid
// *.cloudybridge file whose described executable is present and matches the
// manifest's size and SHA-256.
func (s *Server) listBridgeManifests() ([][]byte, error) {
	dir := s.BridgeDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	out := [][]byte{}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".cloudybridge") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() > bridgecomponent.MaxManifest {
			continue
		}
		sz, mt := info.Size(), info.ModTime().UnixNano()
		s.pkgMu.Lock()
		cached, hit := s.bridgeCache[name]
		s.pkgMu.Unlock()
		if hit && cached.size == sz && cached.modTime == mt {
			if cached.valid {
				out = append(out, cached.manifest)
			}
			continue
		}
		file, err := root.Open(name)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(file, bridgecomponent.MaxManifest+1))
		_ = file.Close()
		meta := bridgeMeta{size: sz, modTime: mt}
		if err == nil && len(raw) <= bridgecomponent.MaxManifest {
			if p, pErr := bridgecomponent.Parse(raw); pErr == nil && s.bridgeBinaryMatches(root, p.SHA256, p.Size) {
				meta.valid = true
				meta.manifest = p.Raw()
				meta.binarySHA, meta.binarySize = p.SHA256, p.Size
			}
		}
		s.pkgMu.Lock()
		s.bridgeCache[name] = meta
		s.pkgMu.Unlock()
		if meta.valid {
			out = append(out, meta.manifest)
		}
	}
	return out, nil
}

// bridgeBinaryMatches checks that <sha>.exe exists, has the manifest's size
// and hashes to the manifest's SHA-256. It is only called when a manifest is
// first seen or changed, so the hash cost is not paid per request.
func (s *Server) bridgeBinaryMatches(root *os.Root, sha string, size int64) bool {
	if len(sha) != 64 || size < bridgecomponent.MinBinary || size > bridgecomponent.MaxBinary {
		return false
	}
	f, err := root.Open(sha + ".exe")
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != size {
		return false
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, size+1)); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == sha
}

// bridge serves the trusted component distribution endpoint:
//
//	{}                  -> {"Items":["<base64 signed manifest>", ...]}
//	{"SHA256":"<hex>"}  -> JSON base64 string of the matching executable
//
// Both require an authorized device. The server never signs, builds or runs
// the component; it only relays what an administrator staged.
func (s *Server) bridge(w http.ResponseWriter, r *http.Request, hash string) {
	var auth int
	if s.db.QueryRow("SELECT 1 FROM devices WHERE hash=?", hash).Scan(&auth) != nil {
		w.WriteHeader(403)
		return
	}
	var query struct{ SHA256 string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&query) != nil {
		w.WriteHeader(400)
		return
	}
	if query.SHA256 == "" {
		manifests, err := s.listBridgeManifests()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		items := make([]string, 0, len(manifests))
		for _, raw := range manifests {
			items = append(items, base64.StdEncoding.EncodeToString(raw))
		}
		_ = json.NewEncoder(w).Encode(struct{ Items []string }{items})
		return
	}
	if len(query.SHA256) != 64 || strings.Trim(query.SHA256, "0123456789abcdef") != "" {
		w.WriteHeader(400)
		return
	}
	manifests, err := s.listBridgeManifests()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	known := false
	for _, raw := range manifests {
		if p, pErr := bridgecomponent.Parse(raw); pErr == nil && p.SHA256 == query.SHA256 {
			known = true
			break
		}
	}
	if !known {
		w.WriteHeader(404)
		return
	}
	root, err := os.OpenRoot(s.BridgeDir())
	if err != nil {
		w.WriteHeader(500)
		return
	}
	defer root.Close()
	file, err := root.Open(query.SHA256 + ".exe")
	if err != nil {
		w.WriteHeader(404)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > bridgecomponent.MaxBinary {
		w.WriteHeader(404)
		return
	}
	// Stream the base64 JSON string so the executable never sits fully in
	// server heap; working set stays well under the server memory budget.
	_, _ = w.Write([]byte{'"'})
	enc := base64.NewEncoder(base64.StdEncoding, w)
	var buf [32 << 10]byte
	_, _ = io.CopyBuffer(enc, io.LimitReader(file, bridgecomponent.MaxBinary), buf[:])
	_ = enc.Close()
	_, _ = w.Write([]byte("\"\n"))
}
