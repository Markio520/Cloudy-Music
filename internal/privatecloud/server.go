//go:build !android

package privatecloud

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

// Options configures a Private Cloud server instance.
type Options struct {
	Dir               string
	Addr              string
	Base              string
	Tunnel            bool
	BackupKeep        int
	BackupInterval    time.Duration
	AdminAddr         string
	AdminPasswordHash string
	LogMaxBytes       int64
	LogKeep           int
	MaxSyncWorkers    int
	MaxPackageWorkers  int
	EnableLogs         bool
	EnableLocalControl bool
}

type Server struct {
	db            *sql.DB
	http          *http.Server
	admin         *adminServer
	control       *localControl
	logger        *rotatingLogger
	Base, Library string
	dir           string
	backupKeep    int

	syncSem  chan struct{}
	pkgSem   chan struct{}
	backupMu sync.Mutex
	dbRW     sync.RWMutex
	pkgMu       sync.Mutex
	pkgCache    map[string]pkgMeta
	bridgeCache map[string]bridgeMeta

	stopOnce     sync.Once
	stopCh       chan struct{}
	shutdownOnce sync.Once
	shutdownCh   chan struct{}
	lastFree     atomic.Int64
}

func openServerDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	pragmas := `
PRAGMA busy_timeout=5000;
PRAGMA cache_size=-64;
PRAGMA temp_store=FILE;
PRAGMA mmap_size=0;
PRAGMA journal_mode=WAL;
PRAGMA wal_autocheckpoint=100;
PRAGMA journal_size_limit=1048576;
PRAGMA synchronous=NORMAL;`
	if _, err := db.Exec(pragmas); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func Start(dir, addr, base string) (*Server, error) {
	return StartWithOptions(Options{Dir: dir, Addr: addr, Base: base})
}

func StartWithOptions(opts Options) (*Server, error) {
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:19763"
	}
	host, _, err := net.SplitHostPort(opts.Addr)
	if err != nil || host != "127.0.0.1" {
		return nil, errors.New("仅允许监听 127.0.0.1")
	}
	var gatewayHost string
	if opts.Tunnel {
		var err error
		gatewayHost, err = tunnelHost(opts.Base)
		if err != nil {
			return nil, err
		}
	}
	ln, err := net.Listen("tcp", opts.Addr)
	if err != nil {
		return nil, err
	}
	base := opts.Base
	if base == "" {
		base = "http://" + ln.Addr().String()
	}
	base = strings.TrimRight(base, "/")
	if !validBase(base) {
		_ = ln.Close()
		return nil, errors.New("请使用 HTTPS 外部地址")
	}
	if err = os.MkdirAll(filepath.Join(opts.Dir, "packages"), 0700); err != nil {
		_ = ln.Close()
		return nil, err
	}
	db, err := openServerDB(filepath.Join(opts.Dir, "server.sqlite"))
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	if opts.MaxSyncWorkers <= 0 {
		opts.MaxSyncWorkers = 4
	}
	if opts.MaxPackageWorkers <= 0 {
		opts.MaxPackageWorkers = 1
	}
	s := &Server{
		Base:       base,
		dir:        opts.Dir,
		db:         db,
		backupKeep: opts.BackupKeep,
		syncSem:    make(chan struct{}, opts.MaxSyncWorkers),
		pkgSem:     make(chan struct{}, opts.MaxPackageWorkers),
		pkgCache:   make(map[string]pkgMeta),
		bridgeCache: make(map[string]bridgeMeta),
		stopCh:     make(chan struct{}),
		shutdownCh: make(chan struct{}),
	}
	if opts.EnableLogs {
		if l, err := newRotatingLogger(opts.Dir, opts.LogMaxBytes, opts.LogKeep); err == nil {
			s.logger = l
		}
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS devices(hash TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS invite(hash TEXT PRIMARY KEY,expires INTEGER);
 CREATE TABLE IF NOT EXISTS library(id TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS changes(seq INTEGER PRIMARY KEY,id TEXT UNIQUE,data BLOB);
 CREATE TABLE IF NOT EXISTS playlist_orders(list TEXT PRIMARY KEY,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,data BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS order_ops(id TEXT PRIMARY KEY,version INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS extras(kind TEXT PRIMARY KEY,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,device_hash TEXT NOT NULL,data BLOB NOT NULL);
 INSERT INTO library SELECT ? WHERE NOT EXISTS(SELECT 1 FROM library)`, ID())
	if err == nil {
		err = db.QueryRow("SELECT id FROM library").Scan(&s.Library)
	}
	if err != nil {
		_ = ln.Close()
		_ = db.Close()
		s.logger.Close()
		return nil, err
	}
	if opts.AdminAddr != "" {
		adm, err := startAdmin(s, opts.AdminAddr, opts.AdminPasswordHash)
		if err != nil {
			_ = ln.Close()
			_ = db.Close()
			s.logger.Close()
			return nil, err
		}
		s.admin = adm
	}
	if opts.EnableLocalControl {
		lc, err := startLocalControl(s)
		if err != nil {
			if s.admin != nil {
				s.admin.Close()
			}
			_ = ln.Close()
			_ = db.Close()
			s.logger.Close()
			return nil, err
		}
		s.control = lc
	}
	var handler http.Handler = s
	if opts.Tunnel {
		handler = tunnelGateway(gatewayHost, s)
	}
	s.http = &http.Server{Handler: handler, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	go s.http.Serve(ln)
	if opts.BackupInterval > 0 {
		go s.backupLoop(opts.BackupInterval)
	}
	s.logf("server started listen=%s lib=%s", ln.Addr().String(), s.Library[:min(12, len(s.Library))])
	return s, nil
}

func (s *Server) logf(format string, args ...any) {
	if s.logger != nil {
		s.logger.Printf(format, args...)
	}
}

func (s *Server) releaseMemNow() {
	_, _ = s.db.Exec("PRAGMA shrink_memory")
	runtime.GC()
	debug.FreeOSMemory()
	s.lastFree.Store(time.Now().UnixMilli())
}

func (s *Server) maybeReleaseMem() {
	now := time.Now().UnixMilli()
	prev := s.lastFree.Load()
	if now-prev < 250 || !s.lastFree.CompareAndSwap(prev, now) {
		return
	}
	s.releaseMemNow()
}

func (s *Server) backupLoop(interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-t.C:
			_, _ = s.BackupWithRetention(s.backupKeep)
		}
	}
}

// ShutdownCh is closed when a graceful shutdown is requested via the local control channel.
func (s *Server) ShutdownCh() <-chan struct{} {
	return s.shutdownCh
}

func (s *Server) requestShutdown() {
	s.shutdownOnce.Do(func() {
		close(s.shutdownCh)
	})
}

func (s *Server) Close() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
		if s.control != nil {
			s.control.Close()
		}
		if s.admin != nil {
			s.admin.Close()
		}
		if s.http != nil {
			_ = s.http.Close()
		}
		if s.db != nil {
			_ = s.db.Close()
		}
		s.logger.Close()
	})
}

func (s *Server) Invite() (string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	code := ID()
	_, err := s.db.Exec("DELETE FROM invite; INSERT INTO invite VALUES(?,?)", digest(code), time.Now().Add(5*time.Minute).Unix())
	if err != nil {
		return "", err
	}
	s.logf("invite generated")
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
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	_, err := s.db.Exec("DELETE FROM devices WHERE hash=?", hash)
	if err == nil {
		s.logf("device revoked prefix=%s", hash[:min(12, len(hash))])
	}
	return err
}

func (s *Server) Backup() (string, error) {
	return s.BackupWithRetention(s.backupKeep)
}

func acquireSem(ctx context.Context, sem chan struct{}) bool {
	select {
	case sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if r.Method != "POST" || !ok || !validID(token) {
		w.WriteHeader(401)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cloudy-Capabilities", CapOrderV1+","+CapExtrasV1)
	hash := digest(token)
	switch r.URL.Path {
	case "/v1/pair":
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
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
		s.logf("device paired prefix=%s", digest(key)[:12])
		json.NewEncoder(w).Encode(map[string]string{"Token": key, "Library": s.Library})
		return
	case "/v1/capabilities":
		s.handleCapabilities(w, r, hash)
		return
	case "/v1/packages":
		if !acquireSem(r.Context(), s.pkgSem) {
			w.WriteHeader(503)
			return
		}
		defer func() {
			<-s.pkgSem
			s.maybeReleaseMem()
		}()
		s.packages(w, r, hash)
		return
	case "/v1/package-info":
		if !acquireSem(r.Context(), s.pkgSem) {
			w.WriteHeader(503)
			return
		}
		defer func() {
			<-s.pkgSem
			s.maybeReleaseMem()
		}()
		s.packageInfos(w, r, hash)
		return
	case "/v1/bridge":
		if !acquireSem(r.Context(), s.pkgSem) {
			w.WriteHeader(503)
			return
		}
		defer func() {
			<-s.pkgSem
			s.maybeReleaseMem()
		}()
		s.bridge(w, r, hash)
		return
	case "/v1/order":
		if !acquireSem(r.Context(), s.syncSem) {
			w.WriteHeader(503)
			return
		}
		defer func() { <-s.syncSem }()
		s.handleOrder(w, r, hash)
		return
	case "/v1/extras":
		if !acquireSem(r.Context(), s.syncSem) {
			w.WriteHeader(503)
			return
		}
		defer func() { <-s.syncSem }()
		s.handleExtras(w, r, hash)
		return
	case "/v1/sync":
		if !acquireSem(r.Context(), s.syncSem) {
			w.WriteHeader(503)
			return
		}
		defer func() {
			<-s.syncSem
			s.maybeReleaseMem()
		}()
	default:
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
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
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
