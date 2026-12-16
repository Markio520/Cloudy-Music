//go:build !android

package privatecloud

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// An authenticated device may only read signed, flat files whose basename
// matches the verified ID. Administration is a local filesystem operation.
func (s *Server) PackageDir() string { return filepath.Join(s.dir, "packages") }
func (s *Server) packages(w http.ResponseWriter, r *http.Request, hash string) {
	var auth int
	if s.db.QueryRow("SELECT 1 FROM devices WHERE hash=?", hash).Scan(&auth) != nil {
		w.WriteHeader(403)
		return
	}
	root, err := os.OpenRoot(s.PackageDir())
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
	var query struct{ ID string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&query) != nil {
		w.WriteHeader(400)
		return
	}
	names := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".cloudysource") {
			continue
		}
		id := strings.TrimSuffix(name, ".cloudysource")
		if query.ID != "" && query.ID != id {
			continue
		}
		file, err := root.Open(name)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(file, sourcepack.MaxSize+1))
		file.Close()
		if err != nil {
			continue
		}
		p, err := sourcepack.Parse(raw)
		if err != nil || p.ID != id {
			continue
		}
		if query.ID != "" {
			json.NewEncoder(w).Encode(raw)
			return
		}
		names = append(names, id)
	}
	if query.ID != "" {
		w.WriteHeader(404)
		return
	}
	json.NewEncoder(w).Encode(names)
}
