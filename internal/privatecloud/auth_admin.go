//go:build !android

package privatecloud

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	adminSecurityPath   = "/admin/security"
	adminSecurityPrefix = "/admin/security/"
	trustCookie         = "cloudy_trust"
	pendingTOTPLifetime = 10 * time.Minute
	loginQueueWait      = 5 * time.Second
)

// pendingTOTP is an enrollment awaiting its first code, bound to one session.
type pendingTOTP struct {
	sid, secret string
	expires     time.Time
}

var errBadCredentials = errors.New("口令或验证码错误")

// loginView is what the sign-in page needs.
type loginView struct {
	Message   string
	NeedCode  bool // 2FA is on and this browser is not trusted
	ShowTrust bool // offer "trust this device"
}

func trustToken(r *http.Request) string {
	if c, err := r.Cookie(trustCookie); err == nil {
		return c.Value
	}
	return ""
}

func (a *adminServer) loginView(r *http.Request, msg string) loginView {
	v := loginView{Message: msg}
	if a.store == nil {
		return v
	}
	st, err := a.store.state()
	if err != nil {
		v.Message, v.NeedCode = err.Error()+"，请在服务器本机重置二次验证", true
		return v
	}
	if st.TOTPSecret != "" && st.findTrusted(trustToken(r), time.Now()) < 0 {
		v.NeedCode, v.ShowTrust = true, true
	}
	return v
}

func waitText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d 秒", int((d+time.Second-1)/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟", int((d+time.Minute-1)/time.Minute))
	default:
		return fmt.Sprintf("%d 小时", int((d+time.Hour-1)/time.Hour))
	}
}

func setRetryAfter(w http.ResponseWriter, d time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int((d+time.Second-1)/time.Second)))
}

// acquireVerify bounds concurrent bcrypt work from unauthenticated clients.
func (a *adminServer) acquireVerify(ctx context.Context) bool {
	t := time.NewTimer(loginQueueWait)
	defer t.Stop()
	select {
	case a.verifiers <- struct{}{}:
		return true
	case <-t.C:
	case <-ctx.Done():
	}
	return false
}

// checkPassword verifies pass and upgrades a legacy SHA-256 digest on success.
func (a *adminServer) checkPassword(pass string) bool {
	a.mu.Lock()
	digest := a.password
	a.mu.Unlock()
	if !VerifyAdminPassword(digest, pass) {
		return false
	}
	if isLegacyAdminHash(digest) {
		upgraded := HashAdminPassword(pass)
		a.mu.Lock()
		a.password = upgraded
		a.mu.Unlock()
		path := filepath.Join(a.srv.dir, adminHashFile)
		if err := writeFileAtomic(path, []byte(upgraded+"\n")); err != nil {
			a.srv.logf("admin password digest upgraded in memory; saving failed")
		} else {
			a.srv.logf("admin password digest upgraded; replace the old SHA-256 value with the content of %s", adminHashFile)
		}
	}
	return true
}

// consumeSecondFactor accepts a TOTP code or a backup code exactly once.
func consumeSecondFactor(st *adminAuthState, input string, now time.Time) (string, bool) {
	code := normalizeCode(input)
	if len(code) == totpDigits {
		if step, ok := matchTOTP(st.TOTPSecret, code, now, st.TOTPLast); ok {
			st.TOTPLast = step
			return "totp", true
		}
		return "", false
	}
	if len(code) == backupCodeLen {
		if i := slices.Index(st.BackupCodes, backupCodeHash(st.BackupSalt, code)); i >= 0 {
			st.BackupCodes = slices.Delete(st.BackupCodes, i, i+1)
			return "backup", true
		}
	}
	return "", false
}

func userAgentLabel(ua string) string {
	pick := func(pairs [][2]string, fallback string) string {
		for _, p := range pairs {
			if strings.Contains(ua, p[0]) {
				return p[1]
			}
		}
		return fallback
	}
	browser := pick([][2]string{{"Edg", "Edge"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"}}, "未知浏览器")
	system := pick([][2]string{{"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Windows", "Windows"}, {"Mac OS", "macOS"}, {"Linux", "Linux"}}, "未知系统")
	return browser + " · " + system
}

type loginResult struct {
	via        string
	trustToken string // set when this sign-in newly trusts the browser
}

// authenticate applies the second factor and trusted-device rules after the
// password matched. Codes are consumed atomically, so one code works once.
// Without a trusted cookie the code is checked before any further password
// hashing: the extra time would reveal that the password was right.
func (a *adminServer) authenticate(r *http.Request, ip, pass string) (loginResult, error) {
	res := loginResult{via: "password"}
	cookie, now := trustToken(r), time.Now()
	st, err := a.store.state()
	if err != nil || st.TOTPSecret == "" {
		return res, err
	}
	// A password changed since trust was granted revokes every trusted device.
	ref := st.PasswordRef
	revoke := func(st *adminAuthState) {
		if st.PasswordRef == ref {
			st.Trusted, st.PasswordRef = nil, ""
		}
	}
	if st.findTrusted(cookie, now) >= 0 {
		if VerifyAdminPassword(ref, pass) {
			err = a.store.update(func(st *adminAuthState) error {
				st.pruneTrusted(now)
				i := st.findTrusted(cookie, now)
				if i < 0 {
					return errBadCredentials
				}
				st.Trusted[i].Used, st.Trusted[i].IP = now.Unix(), ip
				return nil
			})
			res.via = "trusted"
			return res, err
		}
		if err = a.store.update(func(st *adminAuthState) error { revoke(st); return nil }); err != nil {
			return res, err
		}
	}
	res.via = "code"
	err = a.store.update(func(st *adminAuthState) error {
		if st.TOTPSecret == "" {
			res.via = "password"
			return nil
		}
		via, ok := consumeSecondFactor(st, r.PostForm.Get("code"), now)
		if !ok {
			return errBadCredentials
		}
		res.via, ref = via, st.PasswordRef
		return nil
	})
	if err != nil || res.via == "password" {
		return res, err
	}
	changed := ref != "" && !VerifyAdminPassword(ref, pass)
	trust := parseFormBool(r.PostForm.Get("trust"))
	if !changed && !trust {
		return res, nil
	}
	newRef := ""
	if trust {
		newRef = HashAdminPassword(pass)
	}
	err = a.store.update(func(st *adminAuthState) error {
		if changed {
			revoke(st)
		}
		st.pruneTrusted(now)
		if !trust || st.TOTPSecret == "" {
			return nil
		}
		res.trustToken = hex.EncodeToString(randomBytes(32))
		st.Trusted = append(st.Trusted, trustedDevice{
			ID: hex.EncodeToString(randomBytes(8)), Token: tokenHash(res.trustToken),
			Label: userAgentLabel(r.UserAgent()), IP: ip,
			Created: now.Unix(), Used: now.Unix(), Expires: now.Add(trustedLifetime).Unix(),
		})
		if n := len(st.Trusted) - maxTrustedDevices; n > 0 {
			st.Trusted = st.Trusted[n:]
		}
		st.PasswordRef = newRef
		return nil
	})
	return res, err
}

// limiterKey gives a trusted browser its own failure count, so strangers behind
// the same address (a proxy or container gateway) cannot lock it out.
func (a *adminServer) limiterKey(r *http.Request) (ip, key string) {
	ip, key = loginAddr(r.RemoteAddr)
	if token := trustToken(r); token != "" {
		if st, err := a.store.state(); err == nil {
			if i := st.findTrusted(token, time.Now()); i >= 0 {
				key = "trusted:" + st.Trusted[i].ID
			}
		}
	}
	return ip, key
}

// endOtherSessions signs out every browser except the one using sid.
func (a *adminServer) endOtherSessions(sid string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k := range a.sessions {
		if k != sid {
			delete(a.sessions, k)
		}
	}
}

func (a *adminServer) recordLogin(ip string, ok bool, via string) {
	if err := a.store.record(LoginRecord{Time: time.Now().Unix(), IP: ip, OK: ok, Via: via}); err != nil {
		a.srv.logf("admin login history could not be saved")
	}
}

func (a *adminServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip, key := a.limiterKey(r)
	refuse := func(status int, msg string) {
		w.WriteHeader(status)
		a.renderLogin(w, r, msg)
	}
	tooMany := func(wait time.Duration) {
		setRetryAfter(w, wait)
		refuse(http.StatusTooManyRequests, "登录尝试过于频繁，请 "+waitText(wait)+"后再试")
	}
	if wait := a.limiter.locked(key); wait > 0 {
		tooMany(wait)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		refuse(400, "请求无效")
		return
	}
	wait, ok := a.limiter.begin(key)
	if !ok {
		tooMany(wait)
		return
	}
	if !a.acquireVerify(r.Context()) {
		a.limiter.release(key)
		refuse(http.StatusServiceUnavailable, "管理页繁忙，请稍后重试")
		return
	}
	pass := r.PostForm.Get("password")
	var res loginResult
	var err error
	if a.checkPassword(pass) {
		res, err = a.authenticate(r, ip, pass)
	} else {
		err = errBadCredentials
	}
	<-a.verifiers
	if err != nil {
		if !errors.Is(err, errBadCredentials) {
			a.limiter.release(key)
			a.srv.logf("admin security state unavailable")
			refuse(500, "无法读取或保存管理验证配置，请检查服务器数据目录")
			return
		}
		lock := a.limiter.done(key, false)
		via := "password"
		if res.via == "code" {
			via = "code"
		}
		a.recordLogin(ip, false, via)
		a.srv.logf("admin login failed ip=%s lock=%s", ip, lock)
		msg := errBadCredentials.Error()
		if lock > 0 {
			msg += "，已锁定 " + waitText(lock)
		}
		refuse(http.StatusUnauthorized, msg)
		return
	}
	a.limiter.done(key, true)
	a.recordLogin(ip, true, res.via)
	a.mu.Lock()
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
	a.sessions[sid] = adminSession{csrf: ID(), expires: time.Now().Add(30 * time.Minute)}
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "cloudy_admin", Value: sid, Path: "/", Secure: r.TLS != nil, MaxAge: 1800, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	if res.trustToken != "" {
		http.SetCookie(w, &http.Cookie{Name: trustCookie, Value: res.trustToken, Path: "/admin", Secure: r.TLS != nil, MaxAge: int(trustedLifetime / time.Second), HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	http.Redirect(w, r, safeAdminReturn(r.PostForm.Get("return")), http.StatusSeeOther)
}

func isPublicIP(raw string) bool {
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	cgnat := netip.MustParsePrefix("100.64.0.0/10")
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !cgnat.Contains(ip)
}

// exposedToPublic is true when the listener is bound to all interfaces or a
// public address, or when this request came from a public address.
func (a *adminServer) exposedToPublic(r *http.Request) bool {
	host, _ := loginAddr(a.addr)
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsUnspecified() {
		return true
	}
	client, _ := loginAddr(r.RemoteAddr)
	return isPublicIP(host) || isPublicIP(client)
}

func (a *adminServer) showPublicWarning(r *http.Request) bool {
	st, err := a.store.state()
	return err == nil && st.TOTPSecret == "" && !st.WarnDismiss && a.exposedToPublic(r)
}

// trustedDeviceView and securityView are the data behind the security page.
type trustedDeviceView struct {
	ID, Label, IP          string
	Created, Used, Expires time.Time
	Current                bool
}

type securityView struct {
	Message     string
	TOTPEnabled bool
	BackupLeft  int
	Trusted     []trustedDeviceView
	Logins      []LoginRecord
}

func (a *adminServer) securityData(r *http.Request) (securityView, error) {
	st, err := a.store.state()
	if err != nil {
		return securityView{}, err
	}
	now := time.Now()
	st.pruneTrusted(now)
	v := securityView{TOTPEnabled: st.TOTPSecret != "", BackupLeft: len(st.BackupCodes)}
	current := st.findTrusted(trustToken(r), now)
	for i, d := range st.Trusted {
		v.Trusted = append(v.Trusted, trustedDeviceView{ID: d.ID, Label: d.Label, IP: d.IP,
			Created: time.Unix(d.Created, 0), Used: time.Unix(d.Used, 0), Expires: time.Unix(d.Expires, 0), Current: i == current})
	}
	v.Logins, err = a.store.logins()
	if err != nil {
		v.Message = "无法读取登录记录"
	}
	return v, nil
}

// reauthorize guards 2FA changes against a stolen session: the password (and,
// with withCode, a current second factor) must be presented again, under the
// same per-address limits as signing in.
func (a *adminServer) reauthorize(w http.ResponseWriter, r *http.Request, withCode bool) bool {
	ip, key := a.limiterKey(r)
	wait, ok := a.limiter.begin(key)
	if !ok {
		setRetryAfter(w, wait)
		a.securityRefused(w, r, withCode, http.StatusTooManyRequests, "尝试过于频繁，请 "+waitText(wait)+"后再试")
		return false
	}
	if !a.acquireVerify(r.Context()) {
		a.limiter.release(key)
		a.securityRefused(w, r, withCode, http.StatusServiceUnavailable, "管理页繁忙，请稍后重试")
		return false
	}
	ok = a.checkPassword(r.PostForm.Get("password"))
	<-a.verifiers
	if ok && withCode {
		err := a.store.update(func(st *adminAuthState) error {
			if _, ok := consumeSecondFactor(st, r.PostForm.Get("code"), time.Now()); !ok {
				return errBadCredentials
			}
			return nil
		})
		if err != nil && !errors.Is(err, errBadCredentials) {
			a.limiter.release(key)
			adminError(w, 500, "无法保存管理验证配置", adminSecurityPath)
			return false
		}
		ok = err == nil
	}
	a.limiter.done(key, ok)
	if !ok {
		a.recordLogin(ip, false, "security")
		msg := "口令错误"
		if withCode {
			msg = errBadCredentials.Error()
		}
		a.securityRefused(w, r, withCode, http.StatusForbidden, msg)
	}
	return ok
}

// securityAction handles POSTs under /admin/security/. Session, origin and CSRF
// checks have already passed.
func (a *adminServer) securityAction(w http.ResponseWriter, r *http.Request, sid string, sess adminSession) {
	st, err := a.store.state()
	if err != nil {
		adminError(w, 500, err.Error(), adminSecurityPath)
		return
	}
	saveThen := func(back, message string, fn func(*adminAuthState) error) {
		if err := a.store.update(fn); err != nil {
			adminError(w, 500, "无法保存管理验证配置", adminSecurityPath)
			return
		}
		adminSuccess(w, r, message, back)
	}
	// Loosening or revoking access also signs out all other browsers.
	revoke := func(message string, fn func(*adminAuthState) error) {
		saveThen(adminSecurityPath, message, func(st *adminAuthState) error {
			if err := fn(st); err != nil {
				return err
			}
			a.endOtherSessions(sid)
			return nil
		})
	}
	switch strings.TrimPrefix(r.URL.Path, adminSecurityPrefix) {
	case "totp/begin":
		if st.TOTPSecret != "" {
			adminError(w, 400, "二次验证已启用。", adminSecurityPath)
			return
		}
		if !a.reauthorize(w, r, false) {
			return
		}
		p := pendingTOTP{sid: sid, secret: newTOTPSecret(), expires: time.Now().Add(pendingTOTPLifetime)}
		a.mu.Lock()
		a.pending = p
		a.mu.Unlock()
		a.renderTOTPEnroll(w, sess.csrf, p.secret, "")
	case "totp/confirm":
		a.mu.Lock()
		p := a.pending
		a.mu.Unlock()
		if st.TOTPSecret != "" {
			adminError(w, 400, "二次验证已启用，备用码不再显示。", adminSecurityPath)
			return
		}
		if p.sid != sid || time.Now().After(p.expires) {
			adminError(w, 400, "绑定已过期，请重新开始。", adminSecurityPath)
			return
		}
		step, ok := matchTOTP(p.secret, normalizeCode(r.PostForm.Get("code")), time.Now(), 0)
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			a.renderTOTPEnroll(w, sess.csrf, p.secret, "验证码不正确，请核对验证器与服务器时间后重试")
			return
		}
		codes, salt, hashes := newBackupCodes()
		err := a.store.update(func(st *adminAuthState) error {
			st.disableSecondFactor()
			st.TOTPSecret, st.TOTPLast, st.BackupSalt, st.BackupCodes = p.secret, step, salt, hashes
			return nil
		})
		if err != nil {
			adminError(w, 500, "无法保存管理验证配置", adminSecurityPath)
			return
		}
		a.mu.Lock()
		a.pending = pendingTOTP{}
		a.mu.Unlock()
		a.endOtherSessions(sid)
		a.srv.logf("admin second factor enabled")
		a.renderBackupCodes(w, codes)
	case "totp/disable":
		if st.TOTPSecret == "" {
			adminError(w, 400, "二次验证尚未启用。", adminSecurityPath)
			return
		}
		if !a.reauthorize(w, r, true) {
			return
		}
		a.srv.logf("admin second factor disabled")
		revoke("已关闭二次验证，所有信任设备已失效", func(st *adminAuthState) error {
			st.disableSecondFactor()
			return nil
		})
	case "trusted/delete":
		id := r.PostForm.Get("id")
		revoke("已删除信任设备", func(st *adminAuthState) error {
			st.Trusted = slices.DeleteFunc(st.Trusted, func(d trustedDevice) bool { return d.ID == id })
			return nil
		})
	case "trusted/clear":
		revoke("已删除全部信任设备", func(st *adminAuthState) error {
			st.Trusted, st.PasswordRef = nil, ""
			return nil
		})
	case "warning/dismiss":
		saveThen("/admin", "提醒已关闭", func(st *adminAuthState) error {
			st.WarnDismiss = true
			return nil
		})
	default:
		adminError(w, 404, "找不到该管理操作。", adminSecurityPath)
	}
}
