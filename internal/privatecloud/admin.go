//go:build !android

package privatecloud

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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
	lastInvite string
}

// HashAdminPassword derives the SHA-256 hex digest stored in AdminPasswordHash.
func HashAdminPassword(pass string) string {
	h := sha256.Sum256([]byte(pass))
	return hex.EncodeToString(h[:])
}

func startAdmin(srv *Server, addr, passHashHex string) (*adminServer, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || (host != "127.0.0.1" && host != "::1") {
		return nil, errors.New("管理页仅允许监听本机回环地址 (127.0.0.1 / ::1)")
	}
	hashBytes, err := hex.DecodeString(strings.TrimSpace(passHashHex))
	if err != nil || len(hashBytes) != sha256.Size {
		return nil, errors.New("无效的管理员密码摘要")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	a := &adminServer{
		srv:      srv,
		passHash: hashBytes,
		started:  time.Now(),
		sessions: make(map[string]adminSession),
	}
	a.httpSrv = &http.Server{
		Handler:        a,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		IdleTimeout:    20 * time.Second,
		MaxHeaderBytes: 8192,
	}
	go a.httpSrv.Serve(ln)
	srv.logf("admin page enabled on http://%s (loopback only)", ln.Addr().String())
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
	tok := r.FormValue("csrf")
	return len(tok) > 0 && subtle.ConstantTimeCompare([]byte(tok), []byte(s.csrf)) == 1
}

func (a *adminServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")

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
		if !a.checkCSRF(r, sess) {
			http.Error(w, "CSRF 校验失败", 403)
			return
		}
		switch r.URL.Path {
		case "/admin/logout":
			a.mu.Lock()
			delete(a.sessions, sid)
			a.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "cloudy_admin", Value: "", Path: "/admin", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		case "/admin/invite":
			link, err := a.srv.Invite()
			a.mu.Lock()
			if err == nil {
				a.lastInvite = link
			}
			a.mu.Unlock()
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		case "/admin/revoke":
			hash := strings.TrimSpace(r.FormValue("hash"))
			if len(hash) == 64 {
				_ = a.srv.Revoke(hash)
			}
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		case "/admin/backup":
			_, _ = a.srv.BackupWithRetention(a.srv.backupKeep)
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		case "/admin/packages/upload":
			a.handleUpload(w, r)
			return
		case "/admin/packages/delete":
			id := strings.TrimSpace(r.FormValue("id"))
			if id != "" && !strings.Contains(id, "..") && !strings.ContainsAny(id, `/\`) {
				_ = os.Remove(filepath.Join(a.srv.PackageDir(), id+".cloudysource"))
				a.srv.invalidatePkgCache()
			}
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		default:
			http.NotFound(w, r)
			return
		}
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
	pass := r.FormValue("password")
	sum := sha256.Sum256([]byte(pass))
	ok := subtle.ConstantTimeCompare(sum[:], a.passHash) == 1

	a.mu.Lock()
	defer a.mu.Unlock()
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
		clear(a.sessions)
	}
	sid := ID()
	csrf := ID()
	a.sessions[sid] = adminSession{csrf: csrf, expires: time.Now().Add(30 * time.Minute)}
	http.SetCookie(w, &http.Cookie{
		Name:     "cloudy_admin",
		Value:    sid,
		Path:     "/admin",
		MaxAge:   1800,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (a *adminServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, sourcepack.MaxSize+4096)
	if err := r.ParseMultipartForm(sourcepack.MaxSize + 4096); err != nil {
		http.Error(w, "上传文件超出 1 MiB 限制", 400)
		return
	}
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
		http.Error(w, "签名或格式校验失败: "+err.Error(), 400)
		return
	}
	target := filepath.Join(a.srv.PackageDir(), p.ID+".cloudysource")
	if err := os.WriteFile(target, raw, 0600); err != nil {
		http.Error(w, "写入失败", 500)
		return
	}
	a.srv.invalidatePkgCache()
	a.srv.logf("admin uploaded package id=%s version=%s", p.ID, p.Version)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (a *adminServer) renderLogin(w http.ResponseWriter, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	msg := ""
	if errMsg != "" {
		msg = fmt.Sprintf(`<p style="color:#d93025">%s</p>`, html.EscapeString(errMsg))
	}
	fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>Cloudy 私人云管理</title>
<style>body{font-family:system-ui,sans-serif;max-width:420px;margin:48px auto;padding:0 16px;color:#111}input,button{font:inherit;padding:8px 12px;margin:6px 0}</style>
<h2>Cloudy 私人云 · 本机管理</h2><p>仅限本机管理员口令登录；设备配对令牌无法访问后台。</p>%s
<form method="post" action="/admin/login"><input type="password" name="password" placeholder="管理员口令" required autofocus><br><button type="submit">登录</button></form></html>`, msg)
}

func (a *adminServer) renderDashboard(w http.ResponseWriter, sess adminSession) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	devices, _ := a.srv.Devices()
	backups, _ := ListBackups(a.srv.dir)
	var rev int64
	_ = a.srv.db.QueryRow("SELECT COALESCE(MAX(seq),0) FROM changes").Scan(&rev)
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	pkgs, _ := a.srv.listValidPackageIDs()

	a.mu.Lock()
	invite := a.lastInvite
	a.lastInvite = ""
	a.mu.Unlock()

	csrf := html.EscapeString(sess.csrf)
	fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>Cloudy 私人云管理</title>
<style>body{font-family:system-ui,sans-serif;max-width:760px;margin:28px auto;padding:0 16px;line-height:1.5}section{border:1px solid #ddd;border-radius:10px;padding:12px 16px;margin:14px 0}button{padding:5px 10px}code{background:#f3f4f6;padding:2px 5px;border-radius:4px}</style>
<h2>Cloudy 私人云 · 轻量管理台</h2>
<form method="post" action="/admin/logout" style="float:right"><input type="hidden" name="csrf" value="%s"><button type="submit">退出管理</button></form>
<section><h3>运行状态</h3><p>库标识: <code>%s</code> · 修订号: <b>%d</b> · Go HeapAlloc: <b>%.2f MB</b> · 运行时长: %s</p></section>`,
		csrf, html.EscapeString(a.srv.Library[:min(12, len(a.srv.Library))]), rev, float64(ms.HeapAlloc)/1e6, time.Since(a.started).Round(time.Second))

	fmt.Fprintf(w, `<section><h3>一次性配对邀请 (5 分钟)</h3><form method="post" action="/admin/invite"><input type="hidden" name="csrf" value="%s"><button type="submit">生成新邀请</button></form>`, csrf)
	if invite != "" {
		fmt.Fprintf(w, `<p>新邀请（仅显示一次）: <code>%s</code></p>`, html.EscapeString(invite))
	}
	fmt.Fprint(w, `</section>`)

	fmt.Fprintf(w, `<section><h3>已授权设备 (%d)</h3><ul>`, len(devices))
	for _, h := range devices {
		fmt.Fprintf(w, `<li><code>%s</code> <form method="post" action="/admin/revoke" style="display:inline"><input type="hidden" name="csrf" value="%s"><input type="hidden" name="hash" value="%s"><button type="submit">撤销</button></form></li>`,
			html.EscapeString(h[:min(12, len(h))]), csrf, html.EscapeString(h))
	}
	fmt.Fprint(w, `</ul></section>`)

	fmt.Fprintf(w, `<section><h3>签名音源包 (%d)</h3><form method="post" action="/admin/packages/upload" enctype="multipart/form-data"><input type="hidden" name="csrf" value="%s"><input type="file" name="pack" accept=".cloudysource" required> <button type="submit">上传签名包 (≤1 MiB)</button></form><ul>`, len(pkgs), csrf)
	for _, id := range pkgs {
		fmt.Fprintf(w, `<li><code>%s.cloudysource</code> <form method="post" action="/admin/packages/delete" style="display:inline"><input type="hidden" name="csrf" value="%s"><input type="hidden" name="id" value="%s"><button type="submit">移除</button></form></li>`,
			html.EscapeString(id), csrf, html.EscapeString(id))
	}
	fmt.Fprint(w, `</ul></section>`)

	fmt.Fprintf(w, `<section><h3>备份快照 (%d)</h3><form method="post" action="/admin/backup"><input type="hidden" name="csrf" value="%s"><button type="submit">立即备份</button></form><ul>`, len(backups), csrf)
	for i, b := range backups {
		if i >= 10 {
			break
		}
		fmt.Fprintf(w, `<li><code>%s</code> (%.1f KB · %s)</li>`, html.EscapeString(filepath.Base(b.Path)), float64(b.SizeBytes)/1024, b.ModifiedAt.Format("2006-01-02 15:04:05"))
	}
	fmt.Fprint(w, `</ul></section></html>`)
}
