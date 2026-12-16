//go:build !android

package privatecloud

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	_ "modernc.org/sqlite"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Server struct {
	db            *sql.DB
	http          *http.Server
	Base, Library string
	dir           string
}

func Start(dir, addr, base string) (*Server, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		return nil, errors.New("仅允许监听 127.0.0.1")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	if base == "" {
		base = "http://" + ln.Addr().String()
	}
	base = strings.TrimRight(base, "/")
	if !validBase(base) {
		ln.Close()
		return nil, errors.New("请使用 HTTPS 外部地址")
	}
	if err = os.MkdirAll(filepath.Join(dir, "packages"), 0700); err != nil {
		ln.Close()
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "server.sqlite"))
	if err != nil {
		ln.Close()
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Server{Base: base, dir: dir, db: db}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS devices(hash TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS invite(hash TEXT PRIMARY KEY,expires INTEGER);
 CREATE TABLE IF NOT EXISTS library(id TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS changes(seq INTEGER PRIMARY KEY,id TEXT UNIQUE,data BLOB);
 INSERT INTO library SELECT ? WHERE NOT EXISTS(SELECT 1 FROM library)`, ID())
	if err == nil {
		err = db.QueryRow("SELECT id FROM library").Scan(&s.Library)
	}
	if err != nil {
		ln.Close()
		db.Close()
		return nil, err
	}
	s.http = &http.Server{Handler: s, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	go s.http.Serve(ln)
	return s, nil
}
func (s *Server) Close() { s.http.Close(); s.db.Close() }
func (s *Server) Invite() (string, error) {
	code := ID()
	_, err := s.db.Exec("DELETE FROM invite; INSERT INTO invite VALUES(?,?)", digest(code), time.Now().Add(5*time.Minute).Unix())
	if err != nil {
		return "", err
	}
	return s.Base + "#" + code, nil
}
func (s *Server) Devices() ([]string, error) {
	rows, err := s.db.Query("SELECT hash FROM devices ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		list = append(list, id)
	}
	return list, rows.Err()
}
func (s *Server) Revoke(hash string) error {
	_, err := s.db.Exec("DELETE FROM devices WHERE hash=?", hash)
	return err
}
func (s *Server) Backup() (string, error) {
	path := filepath.Join(s.dir, "backup-"+ID()[:12]+".sqlite")
	_, err := s.db.Exec("VACUUM INTO ?", path)
	return path, err
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if r.Method != "POST" || !ok || !validID(token) {
		w.WriteHeader(401)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	hash := digest(token)
	if r.URL.Path == "/v1/pair" {
		tx, err := s.db.Begin()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		defer tx.Rollback()
		res, err := tx.Exec("DELETE FROM invite WHERE hash=? AND expires>?", hash, time.Now().Unix())
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			w.WriteHeader(403)
			return
		}
		key := ID()
		if _, err = tx.Exec("INSERT INTO devices VALUES(?)", digest(key)); err != nil || tx.Commit() != nil {
			w.WriteHeader(500)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"Token": key, "Library": s.Library})
		return
	}
	if r.URL.Path == "/v1/packages" {
		s.packages(w, r, hash)
		return
	}
	if r.URL.Path != "/v1/sync" {
		w.WriteHeader(404)
		return
	}
	var b Batch
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil || dec.Decode(new(any)) != io.EOF || b.After < 0 || len(b.Changes) > 100 {
		w.WriteHeader(400)
		return
	}
	out, err := s.exchange(hash, b)
	if err != nil {
		switch {
		case errors.Is(err, ErrUnauthorized):
			w.WriteHeader(401)
		case errors.Is(err, ErrInvalidChange):
			w.WriteHeader(400)
		default:
			w.WriteHeader(500)
		}
		return
	}
	json.NewEncoder(w).Encode(out)
}
func (s *Server) exchange(hash string, b Batch) (Batch, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Batch{}, err
	}
	defer tx.Rollback()
	var auth int
	if err = tx.QueryRow("SELECT 1 FROM devices WHERE hash=?", hash).Scan(&auth); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Batch{}, ErrUnauthorized
		}
		return Batch{}, err
	}
	var head int64
	if err := tx.QueryRow("SELECT COALESCE(MAX(seq),0) FROM changes").Scan(&head); err != nil || head < b.After {
		return Batch{}, errors.New("服务器记录早于本地同步版本")
	}
	for _, op := range b.Changes {
		if err := op.Validate(); err != nil {
			return Batch{}, fmt.Errorf("%w: %v", ErrInvalidChange, err)
		}
		data, err := json.Marshal(op)
		if err != nil {
			return Batch{}, err
		}
		if _, err = tx.Exec("INSERT INTO changes(id,data) VALUES(?,?) ON CONFLICT(id) DO NOTHING", op.ID, data); err != nil {
			return Batch{}, err
		}
	}
	rows, err := tx.Query("SELECT seq,data FROM changes WHERE seq>? ORDER BY seq LIMIT 100", b.After)
	if err != nil {
		return Batch{}, err
	}
	defer rows.Close()
	out := Batch{After: b.After}
	for rows.Next() {
		var data []byte
		var op Change
		if err = rows.Scan(&out.After, &data); err != nil {
			return Batch{}, err
		}
		if err = json.Unmarshal(data, &op); err != nil {
			return Batch{}, err
		}
		out.Changes = append(out.Changes, op)
	}
	if err = rows.Err(); err != nil {
		return Batch{}, err
	}
	return out, tx.Commit()
}
