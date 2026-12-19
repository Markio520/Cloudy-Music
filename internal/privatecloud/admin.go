//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

type adminSession struct {
	csrf    string
	expires time.Time
}

type adminServer struct {
	srv      *Server
	passHash []byte
	httpSrv  *http.Server
	started  time.Time

	mu         sync.Mutex
	sessions   map[string]adminSession
	failures   int
	lockedTill time.Time
	addr       string
	origins    http.CrossOriginProtection
	workers    chan struct{}
}

// HashAdminPassword derives the SHA-256 hex digest stored in AdminPasswordHash.
func HashAdminPassword(pass string) string {
	h := sha256.Sum256([]byte(pass))
	return hex.EncodeToString(h[:])
}

func startAdmin(srv *Server, addr, passHashHex string, configs ...*tls.Config) (*adminServer, error) {
	host, _, err := net.SplitHostPort(addr)
	var cfg *tls.Config
	if len(configs) > 0 {
		cfg = configs[0]
	}
	if cfg != nil && len(cfg.Certificates) == 0 {
		return nil, errors.New("管理页缺少 HTTPS 证书")
	}
	if err != nil || cfg == nil && (host != "127.0.0.1" && host != "::1") {
		return nil, errors.New("非本机管理页必须启用 HTTPS")
	}
	hashBytes, err := hex.DecodeString(strings.TrimSpace(passHashHex))
	if err != nil || len(hashBytes) != sha256.Size || strings.EqualFold(strings.TrimSpace(passHashHex), HashAdminPassword("")) {
		return nil, errors.New("无效的管理员密码摘要")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	a := &adminServer{
		srv: srv, addr: ln.Addr().String(), workers: make(chan struct{}, 2),
		passHash: hashBytes,
		started:  time.Now(),
		sessions: make(map[string]adminSession),
	}
	a.httpSrv = &http.Server{
		Handler: a, ErrorLog: log.New(io.Discard, "", 0),
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		IdleTimeout:    20 * time.Second,
		MaxHeaderBytes: 8192,
	}
	scheme := "http"
	if cfg != nil {
		cfg = cfg.Clone()
		cfg.MinVersion = max(cfg.MinVersion, tls.VersionTLS12)
		ln = tls.NewListener(ln, cfg)
		scheme = "https"
	}
	go a.httpSrv.Serve(ln)
	srv.logf("admin page enabled on %s://%s", scheme, ln.Addr().String())
	return a, nil
}

func (a *adminServer) Close() {
	if a != nil && a.httpSrv != nil {
		_ = a.httpSrv.Close()
	}
}

func (a *adminServer) currentSession(r *http.Request) (string, adminSession, bool) {
	c, err := r.Cookie("cloudy_admin")
	if err != nil || c.Value == "" {
		return "", adminSession{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, s := range a.sessions {
		if now.After(s.expires) {
			delete(a.sessions, k)
		}
	}
	s, ok := a.sessions[c.Value]
	if !ok || now.After(s.expires) {
		return "", adminSession{}, false
	}
	return c.Value, s, true
}

func (a *adminServer) checkCSRF(r *http.Request, s adminSession) bool {
	tok := r.PostForm.Get("csrf")
	return len(tok) > 0 && subtle.ConstantTimeCompare([]byte(tok), []byte(s.csrf)) == 1
}

func (a *adminServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; img-src data:; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	host, _, _ := net.SplitHostPort(r.Host)
	if r.TLS == nil && host != "localhost" && host != "127.0.0.1" && host != "::1" || r.URL.RawQuery != "" || a.origins.Check(r) != nil {
		http.Error(w, "请求来源无效", 403)
		return
	}
	select {
	case a.workers <- struct{}{}:
		defer func() { <-a.workers }()
	default:
		http.Error(w, "管理页繁忙，请稍后重试", 503)
		return
	}

	if r.URL.Path == "/admin/login" && r.Method == "POST" {
		a.handleLogin(w, r)
		return
	}
	sid, sess, authed := a.currentSession(r)
	if !authed {
		if r.Method != "GET" || r.URL.Path != "/admin" {
			w.WriteHeader(401)
		}
		a.renderLogin(w, "")
		return
	}
	if r.Method == "POST" {
		var err error
		if r.URL.Path == "/admin/packages/upload" {
			r.Body = http.MaxBytesReader(w, r.Body, sourcepack.MaxSize+4096)
			err = r.ParseMultipartForm(sourcepack.MaxSize + 4096)
		} else {
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			err = r.ParseForm()
		}
		if err != nil {
			http.Error(w, "表单不完整或超出大小限制", 400)
			return
		}
		// A slow upload can outlive its session or overlap a logout.
		if current, _, ok := a.currentSession(r); !ok || current != sid {
			http.Error(w, "会话已结束，请重新登录", http.StatusUnauthorized)
			return
		}
		if !a.checkCSRF(r, sess) {
			http.Error(w, "CSRF 校验失败", 403)
			return
		}
		switch r.URL.Path {
		case "/admin/logout":
			a.mu.Lock()
			delete(a.sessions, sid)
			a.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "cloudy_admin", Value: "", Path: "/admin", Secure: r.TLS != nil, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		case "/admin/packages/upload":
			a.handleUpload(w, r)
		default:
			a.action(w, r)
		}
		return
	}
	if r.URL.Path == "/admin/status" && r.Method == "GET" {
		a.status(w)
		return
	}
	if strings.HasPrefix(r.URL.Path, adminBackupPrefix) && r.Method == http.MethodGet {
		a.backupHistory(w, r, sess)
		return
	}
	if r.Method != "GET" || r.URL.Path != "/admin" {
		http.NotFound(w, r)
		return
	}
	a.renderDashboard(w, sess)
}

func (a *adminServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	if time.Now().Before(a.lockedTill) {
		a.mu.Unlock()
		w.WriteHeader(429)
		a.renderLogin(w, "登录尝试过于频繁，请稍后再试")
		return
	}
	a.mu.Unlock()

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(400)
		a.renderLogin(w, "请求无效")
		return
	}
	pass := r.PostForm.Get("password")
	sum := sha256.Sum256([]byte(pass))
	ok := subtle.ConstantTimeCompare(sum[:], a.passHash) == 1

	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Now().Before(a.lockedTill) {
		http.Error(w, "请稍后重试", 429)
		return
	}
	if !ok {
		a.failures++
		if a.failures >= 5 {
			a.lockedTill = time.Now().Add(60 * time.Second)
			a.failures = 0
		}
		a.srv.logf("admin login failed (failures=%d)", a.failures)
		w.WriteHeader(401)
		a.renderLogin(w, "管理员口令错误")
		return
	}
	a.failures = 0
	a.lockedTill = time.Time{}
	if len(a.sessions) >= 8 {
		var oldest string
		for k, v := range a.sessions {
			if oldest == "" || v.expires.Before(a.sessions[oldest].expires) {
				oldest = k
			}
		}
		delete(a.sessions, oldest)
	}
	sid := ID()
	csrf := ID()
	a.sessions[sid] = adminSession{csrf: csrf, expires: time.Now().Add(30 * time.Minute)}
	http.SetCookie(w, &http.Cookie{
		Name:   "cloudy_admin",
		Value:  sid,
		Path:   "/admin",
		Secure: r.TLS != nil, MaxAge: 1800,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (a *adminServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	file, _, err := r.FormFile("pack")
	if err != nil {
		http.Error(w, "缺少上传文件", 400)
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, sourcepack.MaxSize+1))
	if err != nil || len(raw) > sourcepack.MaxSize {
		http.Error(w, "音源包超过 1 MiB", 400)
		return
	}
	p, err := sourcepack.Parse(raw)
	if err != nil {
		http.Error(w, "签名或格式校验失败", 400)
		return
	}
	target := filepath.Join(a.srv.PackageDir(), p.ID+".cloudysource")
	tmp, err := os.CreateTemp(a.srv.PackageDir(), ".upload-*")
	if err == nil {
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(raw)
		if closeErr := tmp.Close(); err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(tmp.Name(), target)
		}
	}
	if err != nil {
		http.Error(w, "写入失败", 500)
		return
	}
	a.srv.invalidatePkgCache()
	a.srv.logf("admin uploaded package id=%s version=%s", p.ID, p.Version)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}
