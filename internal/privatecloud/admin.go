//go:build !android

package privatecloud

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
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

var adminReadTimeout = 10 * time.Second

type adminSession struct {
	csrf    string
	expires time.Time
	search  string // last words on the member search page
}

type adminServer struct {
	srv     *Server
	httpSrv *http.Server
	started time.Time

	mu        sync.Mutex
	password  string // digest; see auth_password.go
	sessions  map[string]adminSession
	pending   pendingTOTP
	limiter   *loginLimiter
	store     *adminStore
	verifiers chan struct{}
	addr      string
	origins   http.CrossOriginProtection
	workers   chan struct{}
	submitted map[string]time.Time // one-time forms already used; see firstSubmit
}

// uploadTimeout bounds receiving one source pack from a signed-in browser.
var uploadTimeout = 2 * time.Minute

func startAdmin(srv *Server, addr, passHash string, configs ...*tls.Config) (*adminServer, error) {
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
	passHash = strings.TrimSpace(passHash)
	if err := checkAdminDigest(passHash); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	a := &adminServer{
		srv: srv, addr: ln.Addr().String(), workers: make(chan struct{}, 2),
		password: passHash, limiter: newLoginLimiter(), store: &adminStore{dir: srv.dir},
		verifiers: make(chan struct{}, 2),
		started:   time.Now(),
		sessions:  make(map[string]adminSession),
	}
	a.httpSrv = &http.Server{
		Handler:           a,
		ErrorLog:          log.New(io.Discard, "", 0),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       adminReadTimeout,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       20 * time.Second,
		MaxHeaderBytes:    8192,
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
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := a.httpSrv.Shutdown(ctx); err != nil {
			_ = a.httpSrv.Close()
		}
		cancel()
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

func isLoopbackHost(rawHost string) bool {
	host := rawHost
	if h, _, err := net.SplitHostPort(rawHost); err == nil {
		host = h
	} else if strings.HasPrefix(rawHost, "[") && strings.HasSuffix(rawHost, "]") {
		host = rawHost[1 : len(rawHost)-1]
	}
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
}

func (a *adminServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; img-src data:; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.TLS == nil && !isLoopbackHost(r.Host) || r.URL.RawQuery != "" || r.URL.ForceQuery || a.origins.Check(r) != nil {
		adminError(w, 403, "请求来源无效", "/admin")
		return
	}

	if r.URL.Path == "/admin/login" && r.Method == "POST" {
		a.handleLogin(w, r)
		return
	}
	sid, sess, authed := a.currentSession(r)
	if !authed {
		msg := ""
		if r.Method == http.MethodPost && r.URL.Path != "/admin/logout" {
			msg = "登录已过期，刚才的操作没有完成"
			if r.URL.Path != "/admin/packages/upload" {
				r.Body = http.MaxBytesReader(w, r.Body, 4096)
				_ = r.ParseForm() // only for the page to return to
			}
		}
		if r.Method != "GET" || r.URL.Path != "/admin" {
			w.WriteHeader(401)
		}
		a.renderLogin(w, r, msg)
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/" {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	select {
	case a.workers <- struct{}{}:
		defer func() { <-a.workers }()
	default:
		adminError(w, 503, "管理页繁忙，请稍后重试", "/admin")
		return
	}
	if r.Method == "POST" {
		var err error
		if r.URL.Path == "/admin/packages/upload" {
			r.Body = http.MaxBytesReader(w, r.Body, sourcepack.MaxSize+4096)
			// The general limits are too short for a full pack on a slow line.
			until, rc := time.Now().Add(uploadTimeout), http.NewResponseController(w)
			_ = rc.SetReadDeadline(until)
			_ = rc.SetWriteDeadline(until.Add(time.Minute))
			defer func() {
				if r.MultipartForm != nil {
					_ = r.MultipartForm.RemoveAll()
				}
			}()
			err = r.ParseMultipartForm(sourcepack.MaxSize + 4096)
		} else {
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			err = r.ParseForm()
		}
		if err != nil {
			ret := "/admin"
			msg := "表单不完整或超出大小限制"
			if r.URL.Path == "/admin/packages/upload" {
				var maxErr *http.MaxBytesError
				switch {
				case errors.As(err, &maxErr):
					msg = "音源包超过 1 MiB"
				case errors.Is(err, os.ErrDeadlineExceeded):
					msg = "上传超时，请检查网络后重试"
				}
			}
			if r.URL.Path == "/admin/packages/upload" {
				// The form could not be read, so nothing was done; say why where
				// the file was chosen.
				a.respond(a.page(w, r), sess.csrf, "/admin/sources", 400, uploadDialog(sess.csrf, "", msg))
				return
			}
			adminError(w, 400, msg, ret)
			return
		}
		// A slow upload can outlive its session or overlap a logout.
		if current, _, ok := a.currentSession(r); !ok || current != sid {
			w.WriteHeader(http.StatusUnauthorized)
			a.renderLogin(w, r, "会话已结束，请重新登录")
			return
		}
		if !a.checkCSRF(r, sess) {
			adminError(w, 403, "页面已过期，请重新操作", adminReturnFor(r, "/admin"))
			return
		}
		// The write deadline includes time spent copying and checking SQLite.
		switch r.URL.Path {
		case "/admin/backup", "/admin/space", "/admin/verify":
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(backupTimeout))
		}
		w = a.page(w, r)
		switch r.URL.Path {
		case "/admin/logout":
			a.mu.Lock()
			delete(a.sessions, sid)
			a.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "cloudy_admin", Value: "", Path: "/", Secure: r.TLS != nil, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		case "/admin/packages/upload":
			a.handleUpload(w, r)
		default:
			if strings.HasPrefix(r.URL.Path, adminSecurityPrefix) {
				a.securityAction(w, r, sid, sess)
			} else {
				a.action(w, r)
			}
		}
		return
	}
	if r.URL.Path == "/admin/status" && r.Method == "GET" {
		a.status(w)
		return
	}
	if r.Method != "GET" {
		adminError(w, http.StatusNotFound, "找不到该页面。", "/admin")
		return
	}
	a.servePage(a.page(w, r), r, sess)
}

func (a *adminServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	defer a.srv.maybeReleaseMem()
	// A refused file is reported in the upload form itself.
	refuse := func(status int, msg string) {
		csrf := r.PostForm.Get("csrf")
		a.respond(w, csrf, "/admin/sources", status, uploadDialog(csrf, "", msg))
	}
	file, _, err := r.FormFile("pack")
	if err != nil {
		refuse(400, "缺少上传文件，请选择 .cloudysource 文件")
		return
	}
	defer file.Close()
	message := "已上传共享音源包"
	raw, err := io.ReadAll(io.LimitReader(file, sourcepack.MaxSize+1))
	if err != nil || len(raw) > sourcepack.MaxSize {
		refuse(400, "音源包超过 1 MiB")
		return
	}
	p, err := sourcepack.Parse(raw)
	if err != nil {
		refuse(400, "签名或格式校验失败，请重新选择文件")
		return
	}
	name := p.ID + ".cloudysource"
	target := filepath.Join(a.srv.PackageDir(), name)
	if info, statErr := os.Stat(target); statErr == nil && info.Mode().IsRegular() {
		sz, mt := info.Size(), info.ModTime().UnixNano()
		a.srv.pkgMu.Lock()
		cached, hit := a.srv.pkgCache[name]
		a.srv.pkgMu.Unlock()
		if hit && cached.size == sz && cached.modTime == mt {
			if cached.valid && cached.info.Version != "" && cached.info.Version != p.Version {
				message = "已将 " + cached.info.Version + " 替换为 " + p.Version
			}
		} else if sz <= sourcepack.MaxSize {
			if old, e := os.ReadFile(target); e == nil {
				if was, e := sourcepack.Parse(old); e == nil && was.Version != p.Version {
					message = "已将 " + was.Version + " 替换为 " + p.Version
				}
			}
		}
	}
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
		refuse(500, "写入失败，请稍后重试")
		return
	}
	a.srv.invalidatePkgCache()
	a.srv.logf("admin uploaded package id=%s version=%s", p.ID, p.Version)
	adminSuccess(w, r, message, "/admin#packages")
}
