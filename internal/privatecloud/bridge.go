//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
)

type bridgeManifestMeta struct {
	size    int64
	modTime int64
	valid   bool
	preview bridgecomponent.Preview
	rawB64  string
}

// BridgeDir is where administrators place signed bridge manifests
// (*.cloudybridge) and their executables (<sha256>.exe). It is a local
// filesystem operation, like packages; authorized devices only read it.
func (s *Server) BridgeDir() string { return filepath.Join(s.dir, "bridge") }

// Reject non-regular entries and verify the opened file is the one we
// inspected. Both manifest and binary paths stay inside the bridge root.
func openBridgeFile(root *os.Root, name string, max int64) *os.File {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > max {
		return nil
	}
	f, err := root.Open(name)
	if err != nil {
		return nil
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil
	}
	return f
}

// Local administrators can repair or replace a binary independently of
// its manifest. Verify the current bytes, then serve from this same handle.
func verifiedBridgeFile(root *os.Root, p bridgecomponent.Preview) *os.File {
	f := openBridgeFile(root, p.SHA256+".exe", p.Size)
	if f == nil {
		return nil
	}
	h := sha256.New()
	var buf [32 << 10]byte
	n, err := io.CopyBuffer(h, io.LimitReader(f, p.Size+1), buf[:])
	if err == nil && n == p.Size && hex.EncodeToString(h.Sum(nil)) == p.SHA256 {
		if _, err := f.Seek(0, io.SeekStart); err == nil {
			return f
		}
	}
	f.Close()
	return nil
}

// bridge serves the trusted component distribution endpoint:
//
//	{}                  -> {"Items":["<base64 signed manifest>", ...]}
//	{"SHA256":"<hex>"}  -> JSON base64 string of the matching executable
//
// Both require an authorized device. The server never signs, builds or runs
// the component; it only relays what an administrator staged.
func (s *Server) bridge(w http.ResponseWriter, r *http.Request, hash string) {
	var owner string
	s.dbRW.RLock()
	err := s.db.QueryRow(deviceOwnerSQL, hash).Scan(&owner)
	s.dbRW.RUnlock()
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(403)
		} else {
			w.WriteHeader(500)
		}
		return
	}
	s.touchDeviceSeen(hash)
	var query struct{ SHA256 string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&query) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	if query.SHA256 != "" && (len(query.SHA256) != 64 || strings.Trim(query.SHA256, "0123456789abcdef") != "") {
		w.WriteHeader(400)
		return
	}
	release, ok := s.acquireFiles(w, r, query.SHA256 != "")
	if !ok {
		return
	}
	defer release()
	dir := s.BridgeDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		w.WriteHeader(500)
		return
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		w.WriteHeader(500)
		return
	}
	items := []string{}
	seen := make(map[string]struct{}, len(entries))
	// Deduplicate the binary verification only within this request.
	verified := make(map[string]int64)
	for _, entry := range entries {
		if r.Context().Err() != nil {
			return
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".cloudybridge") {
			continue
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() > bridgecomponent.MaxManifest {
			continue
		}
		seen[name] = struct{}{}
		sz, mt := info.Size(), info.ModTime().UnixNano()
		s.bridgeMu.Lock()
		cached, hit := s.bridgeCache[name]
		s.bridgeMu.Unlock()
		var meta bridgeManifestMeta
		if hit && cached.size == sz && cached.modTime == mt {
			meta = cached
		} else {
			f, err := root.Open(name)
			if err != nil {
				delete(seen, name)
				continue
			}
			opened, statErr := f.Stat()
			if statErr != nil || !os.SameFile(info, opened) {
				f.Close()
				delete(seen, name)
				continue
			}
			raw, rErr := io.ReadAll(io.LimitReader(f, bridgecomponent.MaxManifest+1))
			f.Close()
			meta = bridgeManifestMeta{size: sz, modTime: mt}
			if rErr == nil && int64(len(raw)) <= bridgecomponent.MaxManifest {
				if p, pErr := bridgecomponent.Parse(raw); pErr == nil {
					meta.valid = true
					meta.preview = p
					meta.rawB64 = base64.StdEncoding.EncodeToString(p.Raw())
				}
			}
			s.bridgeMu.Lock()
			if s.bridgeCache == nil {
				s.bridgeCache = make(map[string]bridgeManifestMeta)
			}
			s.bridgeCache[name] = meta
			s.bridgeMu.Unlock()
		}
		if !meta.valid {
			continue
		}
		p := meta.preview
		if query.SHA256 != "" && p.SHA256 != query.SHA256 {
			continue
		}
		if verified[p.SHA256] != p.Size {
			file := verifiedBridgeFile(root, p)
			if file == nil {
				continue
			}
			if query.SHA256 != "" {
				defer file.Close()
				writeBridgeBinary(w, file, p.Size)
				return
			}
			file.Close()
			verified[p.SHA256] = p.Size
		}
		items = append(items, meta.rawB64)
	}
	if query.SHA256 == "" {
		s.bridgeMu.Lock()
		for k := range s.bridgeCache {
			if _, ok := seen[k]; !ok {
				delete(s.bridgeCache, k)
			}
		}
		s.bridgeMu.Unlock()
	}
	if query.SHA256 != "" {
		w.WriteHeader(404)
		return
	}
	_ = json.NewEncoder(w).Encode(struct{ Items []string }{items})
}

func writeBridgeBinary(w http.ResponseWriter, file *os.File, size int64) {
	// Never complete a JSON string for a short, overgrown, or failed read.
	if _, err := w.Write([]byte{'"'}); err != nil {
		return
	}
	enc := base64.NewEncoder(base64.StdEncoding, w)
	var buf [32 << 10]byte
	n, err := io.CopyBuffer(enc, io.LimitReader(file, size+1), buf[:])
	if err != nil || n != size || enc.Close() != nil {
		return
	}
	_, _ = w.Write([]byte("\"\n"))
}
