//go:build !android

package privatecloud

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"modernc.org/sqlite"
)

// Options configures a Private Cloud server instance.
type Options struct {
	Dir                string
	Addr               string
	Base               string
	Tunnel             bool
	BackupKeep         int
	BackupInterval     time.Duration
	AdminTLS           *tls.Config
	AdminAddr          string
	AdminPasswordHash  string
	LogMaxBytes        int64
	LogKeep            int
	MaxSyncWorkers     int
	MaxPackageWorkers  int
	EnableLogs         bool
	LogStdout          bool
	AllowNonLoopback   bool
	EnableLocalControl bool
	// LAN serves HTTPS with the server's own certificate to the local network
	// on the sync port. LANAdapter names the adapter whose address goes into
	// invitations; empty picks the one with a default route.
	LAN        bool
	LANAdapter string
	// TrustedProxies lists the addresses or CIDR ranges, separated by commas,
	// whose X-Forwarded-For is believed. Empty trusts nobody.
	TrustedProxies string
}

type Server struct {
	accounts       accountState
	localAdminAddr string
	listenAddr     string
	dirLock        *sql.DB
	db             *sql.DB
	http           *http.Server
	admin          *adminServer
	control        *localControl
	logger         *rotatingLogger
	Base, Library  string
	dir            string
	backupKeep     int
	backupEvery    time.Duration
	proxies        trustedProxies
	lan            lanState

	syncSem      chan struct{}
	syncReadSem  chan struct{} // bounds concurrent pre-read sync bodies before syncSem
	pkgSem       chan struct{} // component and package downloads
	listSem      chan struct{} // small lists, never queued behind a download
	backupMu     sync.Mutex
	backupWg     sync.WaitGroup
	backupActive atomic.Bool
	dbRW         sync.RWMutex
	pkgMu        sync.Mutex
	pkgCache     map[string]pkgMeta
	bridgeMu     sync.Mutex
	bridgeCache  map[string]bridgeManifestMeta

	stopOnce     sync.Once
	stopCh       chan struct{}
	shutdownOnce sync.Once
	shutdownCh   chan struct{}
	lastFree     atomic.Int64
	faults       faultLog
	guard        *restoreGuard
	lastSyncUnix atomic.Int64
}

func openServerDB(path string) (*sql.DB, error) {
	// SQLite creates its log files with the mode of the main file.
	if err := createPrivateFile(path); err != nil {
		return nil, err
	}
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
	if err != nil {
		return nil, errors.New("监听地址格式无效")
	}
	isLoopback := host == "127.0.0.1" || host == "::1"
	if !isLoopback {
		if !opts.AllowNonLoopback {
			return nil, errors.New("仅允许监听回环地址 (127.0.0.1 或 ::1)，非回环监听需显式启用 AllowNonLoopback")
		}
		trimmedBase := strings.TrimSpace(opts.Base)
		if trimmedBase == "" || !strings.HasPrefix(strings.ToLower(trimmedBase), "https://") {
			return nil, errors.New("非回环监听必须显式指定 HTTPS 外部地址")
		}
	}
	var gatewayHost string
	if opts.Tunnel {
		var err error
		gatewayHost, err = tunnelHost(opts.Base)
		if err != nil {
			return nil, err
		}
	}
	proxies, err := parseTrustedProxies(opts.TrustedProxies)
	if err != nil {
		return nil, err
	}
	network, listen := "tcp", opts.Addr
	if opts.LAN {
		if opts.Tunnel {
			return nil, errors.New("局域网访问不能与 Tunnel 同时开启")
		}
		_, port, _ := net.SplitHostPort(opts.Addr)
		network, listen = "tcp4", net.JoinHostPort(lanListenHost, port)
	}
	ln, err := net.Listen(network, listen)
	if err != nil {
		return nil, err
	}
	base := opts.Base
	if base == "" {
		local := ln.Addr().String()
		if opts.LAN {
			_, port, _ := net.SplitHostPort(local)
			local = net.JoinHostPort("127.0.0.1", port)
		}
		base = "http://" + local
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
	lock, err := lockDirectory(opts.Dir)
	if err != nil {
		ln.Close()
		return nil, err
	}
	defer func() {
		if lock != nil {
			lock.Close()
		}
	}()
	// The lock proves that no other instance is still writing these files.
	removeStaleTemps(opts.Dir)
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
		accounts:    newAccountState(),
		listenAddr:  ln.Addr().String(),
		dirLock:     lock,
		Base:        base,
		dir:         opts.Dir,
		db:          db,
		backupKeep:  opts.BackupKeep,
		backupEvery: opts.BackupInterval,
		proxies:     trustedProxies{nets: proxies},
		syncSem:     make(chan struct{}, opts.MaxSyncWorkers),
		syncReadSem: make(chan struct{}, max(2, opts.MaxSyncWorkers)),
		pkgSem:      make(chan struct{}, opts.MaxPackageWorkers),
		listSem:     make(chan struct{}, 1),
		pkgCache:    make(map[string]pkgMeta),
		bridgeCache: make(map[string]bridgeManifestMeta),
		stopCh:      make(chan struct{}),
		shutdownCh:  make(chan struct{}),
	}
	if opts.EnableLogs || opts.LogStdout {
		if l, err := newRotatingLogger(opts.Dir, opts.LogMaxBytes, opts.LogKeep, opts.EnableLogs, opts.LogStdout); err == nil {
			s.logger = l
		}
	}
	err = initializeUsers(db, opts.Dir)
	if err == nil {
		err = initializeStorage(db)
	}
	if err == nil {
		err = initializeProfiles(db)
	}
	if err == nil {
		_, err = db.Exec(accountSchema)
	}
	if err == nil {
		_, err = db.Exec(`CREATE TABLE IF NOT EXISTS device_names(hash TEXT PRIMARY KEY,name TEXT NOT NULL);
CREATE TRIGGER IF NOT EXISTS forget_name AFTER DELETE ON devices BEGIN
 DELETE FROM device_names WHERE hash=old.token_hash;
END;`)
	}
	if err == nil {
		err = initializeFamilyAuth(db)
	}
	if err == nil {
		err = db.QueryRow("SELECT id FROM library").Scan(&s.Library)
	}
	if err == nil {
		s.guard, err = loadRestoreGuard(db, opts.Dir)
	}
	if err != nil {
		_ = ln.Close()
		_ = db.Close()
		s.logger.Close()
		return nil, err
	}
	if opts.AdminAddr != "" {
		adm, err := startAdmin(s, opts.AdminAddr, opts.AdminPasswordHash, opts.AdminTLS)
		if err != nil {
			_ = ln.Close()
			_ = db.Close()
			s.logger.Close()
			return nil, err
		}
		s.admin = adm
		if opts.AdminTLS == nil {
			s.localAdminAddr = adm.addr
		}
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
	var lanCert tls.Certificate
	if opts.LAN {
		s.lan.on, s.lan.adapter = true, opts.LANAdapter
		if lanCert, err = loadLANIdentity(opts.Dir); err != nil {
			if s.control != nil {
				s.control.Close()
			}
			if s.admin != nil {
				s.admin.Close()
			}
			_ = ln.Close()
			_ = db.Close()
			s.logger.Close()
			return nil, err
		}
	}
	var handler http.Handler = s
	if opts.Tunnel {
		handler = tunnelGateway(gatewayHost, s)
	}
	s.http = &http.Server{Handler: handler, ErrorLog: log.New(io.Discard, "", 0), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	served := ln
	if opts.LAN {
		served = s.startLAN(ln, lanCert)
	}
	go s.http.Serve(served)
	if opts.BackupInterval > 0 {
		s.backupWg.Add(1)
		go func() {
			defer s.backupWg.Done()
			s.backupLoop(opts.BackupInterval)
		}()
	}
	s.logf("server started listen=%s lib=%s", ln.Addr().String(), s.Library[:min(12, len(s.Library))])
	if path := filepath.Join(opts.Dir, "server.sqlite"); readableByOthers(path) {
		s.logf("WARN server.sqlite is accessible to other accounts and its mode cannot be changed; restrict access to the data directory")
	}
	if name := s.MissingRestoreRecord(); name != "" {
		s.logf("WARN restore record %s is missing: paired devices stay stopped until the original file is put back while the server is stopped", name)
	}
	lock = nil
	return s, nil
}

// MissingRestoreRecord names the lost restore record that the server stands in
// for by stopping every device that has synced before.
func (s *Server) MissingRestoreRecord() string {
	if s.guard == nil || !s.guard.Rebuilt {
		return ""
	}
	return filepath.Base(s.guard.path)
}

// ListenAddr returns the actual bound TCP listen address (useful when started with :0).
func (s *Server) ListenAddr() string {
	return s.listenAddr
}

func (s *Server) markSyncNow() {
	s.lastSyncUnix.Store(time.Now().Unix())
}

func (s *Server) logf(format string, args ...any) {
	if s.logger != nil {
		s.logger.Printf(format, args...)
	}
}

func (s *Server) releaseMemNow() {
	s.dbRW.RLock()
	if s.db != nil {
		_, _ = s.db.Exec("PRAGMA shrink_memory")
	}
	s.dbRW.RUnlock()
	// FreeOSMemory already runs a full GC before returning unused pages.
	debug.FreeOSMemory()
	s.lastFree.Store(time.Now().UnixMilli())
}

const releaseMemCooldownMs = 5000

// maybeReleaseMem runs in the background so the response it follows is not
// held back by a collection, and throttles full STW GC bursts.
func (s *Server) maybeReleaseMem() {
	now := time.Now().UnixMilli()
	prev := s.lastFree.Load()
	if now-prev < releaseMemCooldownMs || !s.lastFree.CompareAndSwap(prev, now) {
		return
	}
	go s.releaseMemNow()
}

const (
	backupStartDelay = time.Minute
	backupRetryDelay = 10 * time.Minute
)

// elapsed counts the time a machine was asleep, which timers leave out, and is
// not misled by a clock that was set back.
func elapsed(start, now time.Time) time.Duration {
	return max(now.Sub(start), now.Round(0).Sub(start.Round(0)))
}

// nextBackupDelay counts from the newest snapshot rather than from startup, so
// a machine that is switched off every day still gets its scheduled backups.
func (s *Server) nextBackupDelay(interval time.Duration) time.Duration {
	overdue := min(interval/10, backupStartDelay)
	list, err := ListBackups(s.dir)
	if err != nil || len(list) == 0 {
		return overdue
	}
	// A snapshot dated in the future (clock change) must not stall the schedule.
	return min(max(interval-time.Since(list[0].ModifiedAt), overdue), interval)
}

func (s *Server) backupLoop(interval time.Duration) {
	wait := s.nextBackupDelay(interval)
	for {
		start := time.Now()
		for left := wait; left > 0; left = wait - elapsed(start, time.Now()) {
			t := time.NewTimer(min(left, time.Hour))
			select {
			case <-s.stopCh:
				t.Stop()
				return
			case <-t.C:
			}
		}
		if _, err := s.scheduledBackupWithRetention(s.backupKeep); err != nil {
			s.logf("scheduled backup failed: %v", err)
			wait = min(interval, backupRetryDelay)
			continue
		}
		wait = s.nextBackupDelay(interval)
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
			s.control.Shutdown()
		}
		if s.admin != nil {
			s.admin.Close()
		}
		if s.lan.discovery != nil {
			_ = s.lan.discovery.Close()
		}
		if s.http != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if err := s.http.Shutdown(ctx); err != nil {
				_ = s.http.Close()
			}
			cancel()
		}
		s.backupWg.Wait()
		s.backupMu.Lock()
		defer s.backupMu.Unlock()
		s.dbRW.Lock()
		defer s.dbRW.Unlock()
		if s.db != nil {
			_ = s.db.Close()
		}
		s.logger.Close()
		if s.dirLock != nil {
			s.dirLock.Close()
		}
		if s.control != nil {
			s.control.RemoveFile()
		}
	})
}

func (s *Server) Invite() (string, error) {
	p, err := s.inviteUser("admin", false)
	return p.Link, err
}

func (s *Server) Devices() ([]string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	rows, err := s.db.Query("SELECT token_hash FROM devices ORDER BY rowid")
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
	_, err := s.db.Exec("DELETE FROM devices WHERE token_hash=?", hash)
	if err == nil {
		s.logf("device revoked prefix=%s", hash[:min(12, len(hash))])
	}
	return err
}

func (s *Server) Backup() (string, error) {
	return s.BackupWithRetention(s.backupKeep)
}

// workerWait bounds how long a request queues for a worker before it gets a
// 503. It stays well below the 15 second client and server timeouts.
const workerWait = 5 * time.Second

func acquireSem(ctx context.Context, sem chan struct{}) bool {
	select {
	case sem <- struct{}{}:
		return true
	default:
	}
	t := time.NewTimer(workerWait)
	defer t.Stop()
	select {
	case sem <- struct{}{}:
		return true
	case <-t.C:
	case <-ctx.Done():
	}
	return false
}

// acquireFiles takes the worker for a list or a download. The two are separate
// so that one slow download cannot hold up everyone else's lists.
func (s *Server) acquireFiles(w http.ResponseWriter, r *http.Request, download bool) (release func(), ok bool) {
	sem := s.listSem
	if download {
		sem = s.pkgSem
	}
	if !acquireSem(r.Context(), sem) {
		writeBusy(w)
		return nil, false
	}
	return func() {
		<-sem
		s.maybeReleaseMem()
	}, true
}

func writeBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	w.WriteHeader(http.StatusServiceUnavailable)
}

// admitSync checks the device and reads the whole body before taking a worker,
// so neither unknown tokens nor slow uploads can occupy one. Concurrent body
// reads are bounded by s.syncReadSem so high concurrency cannot exceed the
// memory budget before acquiring s.syncSem. The caller must release s.syncSem
// when it returns true.
func (s *Server) admitSync(w http.ResponseWriter, r *http.Request, hash string, limit int64) bool {
	var owner string
	s.dbRW.RLock()
	err := s.db.QueryRowContext(r.Context(), deviceOwnerSQL, hash).Scan(&owner)
	s.dbRW.RUnlock()
	switch {
	case errors.Is(err, sql.ErrNoRows):
		w.WriteHeader(401)
		return false
	case err != nil:
		s.fail(w, r, err)
		return false
	}
	if key, vouched := s.clientAddr(r); vouched {
		s.accounts.familiar.add(owner, key)
	}
	if r.ContentLength > limit {
		w.WriteHeader(400)
		return false
	}
	if !acquireSem(r.Context(), s.syncReadSem) {
		writeBusy(w)
		return false
	}
	defer func() { <-s.syncReadSem }()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		w.WriteHeader(400)
		return false
	}
	if !acquireSem(r.Context(), s.syncSem) {
		writeBusy(w)
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return true
}

func (s *Server) releaseSync() {
	<-s.syncSem
	s.maybeReleaseMem()
}

const faultLogMaxEntries = 256

// faultLog limits repeated 500 records so a broken disk cannot flood the log.
type faultLog struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (f *faultLog) allow(key string, now time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, ts := range f.last {
		if now.Sub(ts) >= time.Minute {
			delete(f.last, k)
		}
	}
	if ts, ok := f.last[key]; ok && now.Sub(ts) < time.Minute {
		return false
	}
	if len(f.last) >= faultLogMaxEntries {
		return false
	}
	if f.last == nil {
		f.last = make(map[string]time.Time)
	}
	f.last[key] = now
	return true
}

// fail answers 500 and records why. Only SQLite's own text is logged: other
// errors may quote playlist or song data.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	w.WriteHeader(http.StatusInternalServerError)
	if r.Context().Err() != nil || !s.faults.allow(r.URL.Path, time.Now()) {
		return
	}
	reason := "internal error"
	var dbErr *sqlite.Error
	if errors.As(err, &dbErr) {
		reason = dbErr.Error()
	} else if isDiskFull(err) {
		reason = "disk is full"
	}
	s.logf("request failed path=%s status=500 reason=%s", r.URL.Path, reason)
}

// failSync maps an exchange error to the status shared by all sync endpoints.
func (s *Server) failSync(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case strings.Contains(err.Error(), "cloudy_user_quota"):
		w.WriteHeader(http.StatusInsufficientStorage)
	case errors.Is(err, ErrUnauthorized):
		w.WriteHeader(401)
	case errors.Is(err, ErrInvalidChange):
		w.WriteHeader(400)
	case errors.Is(err, ErrCursorRollback), errors.Is(err, ErrProfileConflict):
		w.WriteHeader(http.StatusConflict)
	default:
		s.fail(w, r, err)
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if s.backupActive.Load() {
		select {
		case <-s.stopCh:
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
			return
		default:
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "backup": "active", "version": ServerVersion})
		return
	}
	s.dbRW.RLock()
	var err error
	if s.db == nil {
		err = errors.New("db closed")
	} else {
		err = s.db.PingContext(r.Context())
	}
	s.dbRW.RUnlock()
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": ServerVersion})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
		s.handleHealthz(w, r)
		return
	}
	if isJoinPageRequest(r) {
		serveJoinPage(w)
		return
	}
	if r.Method == "POST" && r.URL.Path == "/v1/login" {
		s.handleAccount(w, r, "")
		return
	}
	if r.Method == "POST" && r.URL.Path == "/v1/account-recovery" {
		s.handleAccountRecovery(w, r)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	validPairToken := r.URL.Path == "/v1/pair" && (shortCode(token) || strings.HasPrefix(token, "register-") && validID(strings.TrimPrefix(token, "register-")))
	if r.Method != "POST" || !ok || (!validID(token) && !validPairToken) {
		w.WriteHeader(401)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cloudy-Capabilities", CapOrderV1+","+CapExtrasV1+","+CapProfileV1)
	hash := digest(token)
	switch r.URL.Path {
	case "/v1/register":
		s.handleAccount(w, r, hash)
		return
	case "/v1/account":
		s.handleAccountSelf(w, r, hash)
		return
	case "/v1/my-devices":
		s.handleOwnDevices(w, r, hash)
		return
	case "/v1/pair":
		var req pairRequest
		if r.ContentLength != 0 {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || !validDeviceName(req.DeviceName) || !validPlatform(req.Platform) {
				w.WriteHeader(400)
				return
			}
		}
		res, err := s.redeem(token, strings.TrimSpace(req.DeviceName), strings.TrimSpace(req.Platform))
		var pendingErr *PendingApprovalError
		var limitErr *DeviceLimitError
		var lockedErr *PairLockedError
		switch {
		case errors.As(err, &lockedErr):
			writePairLocked(w, lockedErr)
			return
		case errors.As(err, &pendingErr):
			writePendingApproval(w, pendingErr)
			return
		case errors.As(err, &limitErr):
			writeDeviceLimitError(w, limitErr)
			return
		case errors.Is(err, ErrUnauthorized):
			w.WriteHeader(403)
			return
		case err != nil:
			s.fail(w, r, err)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"Token":          res.Token,
			"Library":        res.Library,
			"firstJoin":      res.FirstJoin,
			"canSetPassword": res.CanSetPassword,
			"hasPassword":    res.HasPassword,
			"nickname":       res.Nickname,
			"username":       res.Username,
		})
		return
	case "/v1/capabilities":
		s.handleCapabilities(w, r, hash)
		return
	case "/v1/packages":
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
		s.packages(w, r, hash)
		return
	case "/v1/package-info":
		s.packageInfos(w, r, hash)
		return
	case "/v1/bridge":
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
		s.bridge(w, r, hash)
		return
	case "/v1/profile":
		if !s.admitSync(w, r, hash, 1<<20) {
			return
		}
		defer s.releaseSync()
		s.handleProfile(w, r, hash)
		return
	case "/v1/order":
		if !s.admitSync(w, r, hash, MaxSyncRequest) {
			return
		}
		defer s.releaseSync()
		s.handleOrder(w, r, hash)
		return
	case "/v1/extras":
		if !s.admitSync(w, r, hash, 1<<20) {
			return
		}
		defer s.releaseSync()
		s.handleExtras(w, r, hash)
		return
	case "/v1/sync":
		if !s.admitSync(w, r, hash, MaxSyncRequest) {
			return
		}
		defer s.releaseSync()
	default:
		w.WriteHeader(404)
		return
	}

	var b Batch
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	decErr := dec.Decode(&b)
	trailingErr := dec.Decode(new(any))
	r.Body = http.NoBody
	if decErr != nil || trailingErr != io.EOF || b.After < 0 || len(b.Changes) > 100 {
		w.WriteHeader(400)
		return
	}
	out, err := s.exchange(hash, b)
	if err != nil {
		s.failSync(w, r, err)
		return
	}
	json.NewEncoder(w).Encode(out)
}

func (s *Server) exchange(hash string, b Batch) (Batch, error) {
	out, err := func() (Batch, error) {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		tx, err := s.db.Begin()
		if err != nil {
			return Batch{}, err
		}
		defer tx.Rollback()
		var owner string
		if err = tx.QueryRow(deviceOwnerSQL, hash).Scan(&owner); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Batch{}, ErrUnauthorized
			}
			return Batch{}, err
		}
		var head int64
		if err := tx.QueryRow("SELECT COALESCE(MAX(seq),0) FROM changes WHERE owner=?", owner).Scan(&head); err != nil {
			return Batch{}, err
		}
		if head < b.After || !s.guard.allows(owner, hash, b.After) {
			if s.faults.allow("cursor:"+hash, time.Now()) {
				s.logf("WARN device stopped prefix=%s position=%d: it belongs to data dropped by a restore, or was handed out by a version without restore records; see the restore guide, section 3.3", hash[:min(12, len(hash))], b.After)
			}
			return Batch{}, ErrCursorRollback
		}
		for _, op := range b.Changes {
			if err := op.Validate(); err != nil {
				return Batch{}, fmt.Errorf("%w: %v", ErrInvalidChange, err)
			}
			op.Song = op.Song.PortableMetadata()
			data, err := json.Marshal(op)
			if err != nil {
				return Batch{}, err
			}
			res, err := tx.Exec("INSERT INTO changes(owner,seq,id,data) VALUES(?,?,?,?) ON CONFLICT(owner,id) DO NOTHING", owner, head+1, op.ID, data)
			if err != nil {
				return Batch{}, err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				head++
			}
		}
		rows, err := tx.Query("SELECT seq,data FROM changes WHERE owner=? AND seq>? ORDER BY seq LIMIT 100", owner, b.After)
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
			op.Song = op.Song.PortableMetadata()
			out.Changes = append(out.Changes, op)
		}
		if err = rows.Err(); err != nil {
			return Batch{}, err
		}
		if err = rows.Close(); err != nil {
			return Batch{}, err
		}
		if err = s.guard.issue(owner, hash, out.After); err != nil {
			return Batch{}, err
		}
		if err = tx.Commit(); err != nil {
			return Batch{}, err
		}
		return out, nil
	}()
	if err != nil {
		return Batch{}, err
	}
	s.markSyncNow()
	s.touchDeviceSeen(hash)
	return out, nil
}

// Keep one exclusive lock on a separate, empty SQLite file. The OS releases
// it on crash and normal read-only connections to server.sqlite still work.
func lockDirectory(dir string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, ".server.lock"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("BEGIN EXCLUSIVE"); err != nil {
		db.Close()
		return nil, errors.New("服务器目录正被占用或无法写入")
	}
	return db, nil
}
