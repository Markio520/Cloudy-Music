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
	n, err := io.Copy(h, io.LimitReader(f, p.Size+1))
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
		w.WriteHeader(403)
		return
	}
	var query struct{ SHA256 string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&query) != nil {
		w.WriteHeader(400)
		return
	}
	if query.SHA256 != "" && (len(query.SHA256) != 64 || strings.Trim(query.SHA256, "0123456789abcdef") != "") {
		w.WriteHeader(400)
		return
	}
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
	// Deduplicate the binary verification only within this request.
	verified := make(map[string]int64)
	for _, entry := range entries {
		if r.Context().Err() != nil {
			return
		}
		if !strings.HasSuffix(entry.Name(), ".cloudybridge") {
			continue
		}
		f := openBridgeFile(root, entry.Name(), bridgecomponent.MaxManifest)
		if f == nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(f, bridgecomponent.MaxManifest+1))
		f.Close()
		if err != nil {
			continue
		}
		p, err := bridgecomponent.Parse(raw)
		if err != nil || query.SHA256 != "" && p.SHA256 != query.SHA256 {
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
		items = append(items, base64.StdEncoding.EncodeToString(p.Raw()))
	}
	if query.SHA256 != "" {
		w.WriteHeader(404)
		return
	}
	_ = json.NewEncoder(w).Encode(struct{ Items []string }{items})
}

func writeBridgeBinary(w http.ResponseWriter, file *os.File, size int64) {
	// Never complete a JSON string for a short or failed read.
	_, _ = w.Write([]byte{'"'})
	enc := base64.NewEncoder(base64.StdEncoding, w)
	var buf [32 << 10]byte
	n, err := io.CopyBuffer(enc, io.LimitReader(file, size), buf[:])
	if err != nil || n != size || enc.Close() != nil {
		return
	}
	_, _ = w.Write([]byte("\"\n"))
}
