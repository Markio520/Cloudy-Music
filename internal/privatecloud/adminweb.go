//go:build !android

package privatecloud

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed adminweb.html
var adminHeader string

// The admin router disallows query strings. Hand a single notice across the
// POST/redirect/GET boundary, scoped to the authenticated session. Expire it
// even if the browser never follows the redirect.
var adminFlashes sync.Map

const (
	adminUsersPrefix = "/admin/users/"
	usersPerPage     = 20
)

// safeAdminReturn strictly restricts return links and redirects to known
// admin dashboard anchors or positive paginated history pages.
func safeAdminReturn(raw string) string {
	raw = strings.TrimSpace(raw)
	switch raw {
	case "/admin", adminSecurityPath, "/admin#users", "/admin#approvals", "/admin#defaults", "/admin#packages", "/admin#backups":
		return raw
	}
	for _, prefix := range []string{adminBackupPrefix, adminUsersPrefix} {
		if strings.HasPrefix(raw, prefix) && !strings.ContainsAny(raw, "?#\\") {
			rest := strings.TrimPrefix(raw, prefix)
			if page, err := strconv.Atoi(rest); err == nil && page >= 1 && strconv.Itoa(page) == rest {
				return prefix + rest
			}
		}
	}
	return "/admin"
}

func adminReturnFor(r *http.Request, fallback string) string {
	if r != nil {
		if raw := strings.TrimSpace(r.PostForm.Get("return")); raw != "" {
			return safeAdminReturn(raw)
		}
		if page := strings.TrimSpace(r.PostForm.Get("page")); page != "" {
			if ret := safeAdminReturn(adminBackupPrefix + page); ret != "/admin" {
				return ret
			}
		}
	}
	return safeAdminReturn(fallback)
}

func adminReturnHidden(ret string) string {
	safe := safeAdminReturn(ret)
	if safe == "/admin" {
		return ""
	}
	return `<input type="hidden" name="return" value="` + html.EscapeString(safe) + `">`
}

func adminSuccess(w http.ResponseWriter, r *http.Request, message, fallback string) {
	key := r.PostForm.Get("csrf")
	adminFlashes.Store(key, &message)
	time.AfterFunc(time.Minute, func() { adminFlashes.CompareAndDelete(key, &message) })
	http.Redirect(w, r, adminReturnFor(r, fallback), http.StatusSeeOther)
}

func adminBrandIcon(size int, idPrefix string) string {
	return fmt.Sprintf(`<svg class="brand-mark" width="%d" height="%d" viewBox="0 0 100 100" aria-hidden="true"><defs><linearGradient id="%s-t" x1="0%%" y1="0%%" x2="55%%" y2="100%%"><stop offset="0%%" stop-color="var(--mark-tile-a)"/><stop offset="100%%" stop-color="var(--mark-tile-b)"/></linearGradient><linearGradient id="%s-m" x1="0%%" y1="0%%" x2="55%%" y2="100%%"><stop offset="0%%" stop-color="var(--mark-fg-a)"/><stop offset="100%%" stop-color="var(--mark-fg-b)"/></linearGradient></defs><rect x="3" y="3" width="94" height="94" rx="21" fill="url(#%s-t)"/><path d="M 81.85 47 A 30 30 0 1 0 78.26 64.5 L 45 64.5 A 9 9 0 0 1 39 48.79 A 12 12 0 0 0 42.54 43.15 A 14 14 0 0 1 70 47 Z" fill="url(#%s-m)"/></svg>`, size, size, idPrefix, idPrefix, idPrefix, idPrefix)
}

func adminError(w http.ResponseWriter, status int, msg, ret string) {
	back := safeAdminReturn(ret)
	w.WriteHeader(status)
	fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card danger-card"><h1>操作未完成</h1><p role="alert">%s</p><div class="actions"><a href="%s">返回重试</a>`, adminHeader, html.EscapeString(msg), html.EscapeString(back))
	if back != "/admin" {
		fmt.Fprint(w, `<a href="/admin">返回管理页</a>`)
	}
	fmt.Fprint(w, `</div></section></main></body></html>`)
}

// Preserve quotas created outside the web UI, including fractions of a
// decimal MB, without rounding them up to a larger limit or down to zero.
func quotaMB(n int64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%06d", n/1e6, n%1e6), "0"), ".")
}

func parseQuotaMB(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	whole, fraction, dot := strings.Cut(s, ".")
	if len(fraction) > 6 || dot && fraction == "" {
		return 0, false
	}
	mb, err := strconv.ParseUint(whole, 10, 42)
	if err != nil {
		return 0, false
	}
	remainder, err := strconv.ParseUint(fraction+strings.Repeat("0", 6-len(fraction)), 10, 20)
	return int64(mb)*1_000_000 + int64(remainder), err == nil
}

func validLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// These dashboard actions post to a separate review page. The final POST
// goes through the same session, origin and CSRF checks as the first one.
func (a *adminServer) reviewAction(w http.ResponseWriter, r *http.Request) {
	action := r.PostForm.Get("action")
	field, target := "id", r.PostForm.Get("id")
	defaultRet := "/admin"
	switch action {
	case "disable", "revoke":
		defaultRet = "/admin#users"
	case "packages/delete":
		defaultRet = "/admin#packages"
	}
	ret := adminReturnFor(r, defaultRet)
	var title, detail, label string
	switch action {
	case "disable":
		title, detail = "禁用用户", "该用户的设备将暂停访问，未使用的配对邀请将失效。已同步的数据会保留。"
		a.srv.dbRW.RLock()
		err := a.srv.db.QueryRowContext(r.Context(), "SELECT COALESCE(NULLIF(up.nickname,''), u.name) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.id!='admin' AND u.disabled=0", target).Scan(&label)
		a.srv.dbRW.RUnlock()
		if err != nil {
			adminError(w, 400, "该用户不存在、已禁用或无法禁用。", ret)
			return
		}
	case "revoke":
		title, detail = "撤销设备授权", "该设备将无法继续同步，重新使用时需要再次配对。"
		field, target = "hash", r.PostForm.Get("hash")
		if !validLowerHex64(target) {
			adminError(w, 400, "设备标识无效", ret)
			return
		}
		name, _ := a.srv.DeviceName(target)
		label = strings.TrimSpace(name + " " + target[:12])
	case "packages/delete":
		ids, err := a.srv.listValidPackageIDs()
		if err != nil {
			adminError(w, 500, "无法读取音源包", ret)
			return
		}
		if !slices.Contains(ids, target) {
			adminError(w, 404, "音源包不存在", ret)
			return
		}
		title, detail, label = "移除共享音源包", "服务器将删除此音源包，所有用户都将无法再从这里下载。", target
	default:
		adminError(w, 400, "请选择需要确认的操作。", ret)
		return
	}
	fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card danger-card"><h1>确认%s？</h1><p class="target"><bdi>%s</bdi></p><p>%s</p><div class="actions"><a href="%s">取消</a><form method="post" action="/admin/%s">%s%s<input type="hidden" name="%s" value="%s"><button class="danger">确认%s</button></form></div></section></main></body></html>`,
		adminHeader, title, html.EscapeString(label), detail, html.EscapeString(ret), action, adminCSRF(adminSession{csrf: r.PostForm.Get("csrf")}), adminReturnHidden(ret), field, html.EscapeString(target), title)
}

func (a *adminServer) renderLogin(w http.ResponseWriter, r *http.Request, msg string) {
	v := a.loginView(r, msg)
	fmt.Fprintf(w, `%s<main class="login-wrap"><section class="login glass-dialog"><div class="login-head"><div class="login-icon">%s</div><h1>登录私人云</h1><p class="login-sub">Cloudy Server · 私人云管理后台</p><span class="sec-pill">零脚本 · 仅限本地或 TLS 访问</span></div>`, adminHeader, adminBrandIcon(56, "lg"))
	if v.Message != "" {
		fmt.Fprintf(w, `<p role="alert">%s</p>`, html.EscapeString(v.Message))
	}
	fmt.Fprint(w, `<form method="post" action="/admin/login">`)
	writeLoginFields(w, v)
	fmt.Fprint(w, `<button class="primary full">登录</button></form><p class="login-foot">同一来访地址连续错误 5 次起锁定，越错越久</p></section></main></body></html>`)
}

func (a *adminServer) action(w http.ResponseWriter, r *http.Request) {
	id := r.PostForm.Get("id")
	defaultRet := "/admin"
	switch r.URL.Path {
	case "/admin/users", "/admin/disable", "/admin/enable", "/admin/revoke", "/admin/quota", "/admin/space", "/admin/user-policy", "/admin/invite-member", "/admin/reset-password":
		defaultRet = "/admin#users"
	case "/admin/approval/approve", "/admin/approval/reject":
		defaultRet = "/admin#approvals"
	case "/admin/defaults":
		defaultRet = "/admin#defaults"
	case "/admin/packages/delete":
		defaultRet = "/admin#packages"
	case "/admin/backup", "/admin/verify":
		defaultRet = "/admin#backups"
	}
	ret := adminReturnFor(r, defaultRet)
	var err error
	var message string
	switch r.URL.Path {
	case "/admin/review":
		a.reviewAction(w, r)
		return
	case "/admin/users":
		message = "用户已创建"
		_, err = a.srv.CreateUser(strings.TrimSpace(r.PostForm.Get("name")))
	case "/admin/disable", "/admin/enable":
		message = "用户已恢复使用"
		if r.URL.Path == "/admin/disable" {
			message = "用户已禁用"
		}
		err = a.srv.SetUserDisabled(id, r.URL.Path == "/admin/disable")
	case "/admin/invite", "/admin/register-invite":
		a.userInvitation(w, r)
		return
	case "/admin/invite-member":
		a.memberInvitation(w, r)
		return
	case "/admin/reset-password":
		a.passwordResetPage(w, r)
		return
	case "/admin/user-policy":
		limit, convErr := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("device_limit")))
		if convErr != nil || limit < 0 || limit > 1000 {
			adminError(w, 400, "设备上限须为 0（不限）到 1000 之间的整数。", ret)
			return
		}
		mode := strings.TrimSpace(r.PostForm.Get("approval_mode"))
		if !validApprovalMode(mode) {
			adminError(w, 400, "请选择有效的新设备审批方式。", ret)
			return
		}
		message = "成员设备与审批策略已保存"
		err = a.srv.SetUserPolicy(id, UserPolicy{
			DeviceLimit:     limit,
			ApprovalMode:    mode,
			AllowSelfRemove: parseFormBool(r.PostForm.Get("allow_self_remove")),
			AllowPassword:   parseFormBool(r.PostForm.Get("allow_password")),
		})
	case "/admin/defaults":
		limit, convErr := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("default_device_limit")))
		if convErr != nil || limit < 0 || limit > 1000 {
			adminError(w, 400, "默认设备上限须为 0（不限）到 1000 之间的整数。", ret)
			return
		}
		mode := strings.TrimSpace(r.PostForm.Get("default_approval_mode"))
		if !validApprovalMode(mode) {
			adminError(w, 400, "请选择有效的默认审批方式。", ret)
			return
		}
		message = "已保存新成员默认策略（不影响已有成员）"
		err = a.srv.SetServerDefaults(ServerDefaults{
			PublicRegistration:     parseFormBool(r.PostForm.Get("public_registration")),
			DefaultDeviceLimit:     limit,
			DefaultApprovalMode:    mode,
			DefaultAllowSelfRemove: parseFormBool(r.PostForm.Get("default_allow_self_remove")),
			DefaultAllowPassword:   parseFormBool(r.PostForm.Get("default_allow_password")),
		})
	case "/admin/approval/approve", "/admin/approval/reject":
		approve := r.URL.Path == "/admin/approval/approve"
		if strings.TrimSpace(id) == "" {
			adminError(w, 400, "缺少审批请求标识", ret)
			return
		}
		message = "已拒绝该审批请求"
		if approve {
			message = "已允许该审批请求"
		}
		err = a.srv.ResolveApproval(id, approve, "admin-web")
	case "/admin/revoke":
		hash := r.PostForm.Get("hash")
		if !validLowerHex64(hash) {
			adminError(w, 400, "设备标识无效", ret)
			return
		}
		message = "设备授权已撤销"
		err = a.srv.Revoke(hash)
	case "/admin/quota":
		limit, ok := parseQuotaMB(r.PostForm.Get("mb"))
		if !ok {
			adminError(w, 400, "请输入非负容量（MB），最多保留六位小数。", ret)
			return
		}
		message = "容量上限已更新"
		err = a.srv.SetUserQuota(id, limit)
	case "/admin/space":
		var path string
		path, err = a.srv.BackupUser(id)
		if err == nil {
			fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card ok-card"><h1>个人空间备份已校验</h1><p>已保存到服务器数据目录的 %s。请妥善保管，恢复时使用全新目录并重新配对设备。</p><div class="actions">`, adminHeader, html.EscapeString(filepath.Base(path)))
			if ret != "/admin" {
				fmt.Fprintf(w, `<a href="%s">返回用户列表</a>`, html.EscapeString(ret))
			}
			fmt.Fprint(w, `<a href="/admin">返回管理页</a></div></section></main></body></html>`)
			return
		}
	case "/admin/backup":
		message = "已创建备份快照"
		_, err = a.srv.BackupWithRetention(a.srv.backupKeep)
	case "/admin/verify":
		a.verifySnapshot(w, r, id)
		return
	case "/admin/packages/delete":
		ids, e := a.srv.listValidPackageIDs()
		if e != nil {
			err = e
			break
		}
		if !slices.Contains(ids, id) {
			adminError(w, 404, "音源包不存在", ret)
			return
		}
		message = "已移除共享音源包"
		err = os.Remove(filepath.Join(a.srv.PackageDir(), id+".cloudysource"))
		if err == nil {
			a.srv.invalidatePkgCache()
		}
	default:
		adminError(w, 404, "找不到该管理操作。", ret)
		return
	}
	if err != nil {
		// Show the cause without exposing the server's filesystem layout.
		var pathErr *os.PathError
		var linkErr *os.LinkError
		switch {
		case errors.As(err, &pathErr):
			err = pathErr.Err
		case errors.As(err, &linkErr):
			err = linkErr.Err
		}
		adminError(w, 400, strings.ReplaceAll(err.Error(), a.srv.dir, "数据目录"), ret)
		return
	}
	adminSuccess(w, r, message, defaultRet)
}

const ServerVersion = "1.1.0"

type adminMetrics struct {
	Version       string
	Protocol      string
	UptimeSeconds int64
	HeapBytes     uint64
	Resources     string
}

func (a *adminServer) metrics() adminMetrics {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return adminMetrics{ServerVersion, "v1", int64(time.Since(a.started).Seconds()), ms.HeapAlloc, adminResources(a.srv.dir)}
}

func (a *adminServer) status(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.metrics())
}

func adminButton(w io.Writer, csrf, action, name, value, label, ret string) {
	class := "secondary"
	switch action {
	case "disable", "revoke", "packages/delete":
		csrf += `<input type="hidden" name="action" value="` + action + `">`
		action, class = "review", "danger"
	case "backup":
		class = "primary"
	case "approval/approve":
		class = "ok"
	case "approval/reject":
		class = "danger"
	case "invite":
		class = "btn-accent"
	}
	csrf += adminReturnHidden(ret)
	if name != "" {
		csrf += `<input type="hidden" name="` + html.EscapeString(name) + `" value="` + html.EscapeString(value) + `">`
	}
	fmt.Fprintf(w, `<form method="post" action="/admin/%s">%s<button class="%s">%s</button></form>`, action, csrf, class, label)
}

func formatUptimeCN(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	if sec < 60 {
		return fmt.Sprintf("%d 秒", sec)
	}
	if sec < 3600 {
		m, s := sec/60, sec%60
		if s == 0 {
			return fmt.Sprintf("%d 分钟", m)
		}
		return fmt.Sprintf("%d 分 %d 秒", m, s)
	}
	if sec < 86400 {
		h, m := sec/3600, (sec%3600)/60
		if m == 0 {
			return fmt.Sprintf("%d 小时", h)
		}
		return fmt.Sprintf("%d 小时 %d 分", h, m)
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	switch {
	case h == 0 && m == 0:
		return fmt.Sprintf("%d 天", d)
	case m == 0:
		return fmt.Sprintf("%d 天 %d 小时", d, h)
	case h == 0:
		return fmt.Sprintf("%d 天 %d 分", d, m)
	default:
		return fmt.Sprintf("%d 天 %d 小时 %d 分", d, h, m)
	}
}

func splitAdminResources(raw string) (cpuVal, diskVal string) {
	cpuPart, diskPart, ok := strings.Cut(raw, " · ")
	if !ok {
		cpuPart = strings.TrimSpace(raw)
		if cpuPart == "" {
			return "不可用", "不可用"
		}
		return cpuPart, "不可用"
	}
	cpuPart = strings.TrimSpace(cpuPart)
	diskPart = strings.TrimSpace(diskPart)
	if v, found := strings.CutPrefix(cpuPart, "累计 CPU "); found {
		cpuVal = strings.TrimSpace(v)
	} else if cpuPart == "" || cpuPart == "CPU 不可用" {
		cpuVal = "不可用"
	} else {
		cpuVal = cpuPart
	}
	if v, found := strings.CutPrefix(diskPart, "可用磁盘 "); found {
		diskVal = strings.TrimSpace(v)
	} else if diskPart == "" || diskPart == "磁盘空间不可用" {
		diskVal = "不可用"
	} else {
		diskVal = diskPart
	}
	return cpuVal, diskVal
}

func renderAdminFlash(w io.Writer, msg string) {
	fmt.Fprintf(w, `<div class="flash-wrap"><input class="flash-toggle" type="checkbox" id="flash-dismiss" aria-label="关闭提示"><p class="flash" role="status"><span class="flash-msg">%s</span><label class="flash-close" for="flash-dismiss" title="关闭提示" aria-label="关闭提示">×</label></p></div>`, html.EscapeString(msg))
}

func parseFormBool(v string) bool {
	v = strings.TrimSpace(v)
	return v == "1" || v == "on" || strings.EqualFold(v, "true")
}

func deviceLimitLabel(limit int) string {
	if limit <= 0 {
		return "不限"
	}
	return fmt.Sprintf("%d 台", limit)
}

func approvalModeLabel(mode string) string {
	switch mode {
	case ApprovalAdmin:
		return "管理员审批"
	case ApprovalSelf:
		return "成员自主管理"
	default:
		return "已授权设备确认"
	}
}

func renderApprovalSelect(w io.Writer, name, selected string) {
	if !validApprovalMode(selected) {
		selected = ApprovalDevice
	}
	opts := []struct {
		val, label string
	}{
		{ApprovalDevice, "已授权设备确认"},
		{ApprovalAdmin, "管理员审批"},
		{ApprovalSelf, "成员自主管理"},
	}
	fmt.Fprintf(w, `<select name="%s">`, html.EscapeString(name))
	for _, o := range opts {
		sel := ""
		if o.val == selected {
			sel = " selected"
		}
		fmt.Fprintf(w, `<option value="%s"%s>%s</option>`, o.val, sel, o.label)
	}
	fmt.Fprint(w, `</select>`)
}

func adminCSRF(sess adminSession) string {
	return `<input type="hidden" name="csrf" value="` + html.EscapeString(sess.csrf) + `">`
}

type adminUserDevice struct {
	Hash       string
	Name       string
	Platform   string
	LastSeenAt int64
	Online     bool
}

type adminUserRow struct {
	User
	Used       int64
	Quota      int64
	LibraryRev int64
	OrderRev   int64
	ExtraRev   int64
	HasProfile bool
	Devices    []adminUserDevice
}

func userPages(n int) int { return max(1, (n+usersPerPage-1)/usersPerPage) }

func (a *adminServer) loadAdminUsersPage(page int) ([]adminUserRow, int, error) {
	a.srv.dbRW.RLock()
	defer a.srv.dbRW.RUnlock()
	var total int
	if err := a.srv.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&total); err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * usersPerPage
	if total == 0 || offset >= total {
		return nil, total, nil
	}
	rows, err := a.srv.db.Query(`SELECT u.id, u.name, u.library, u.disabled,
  COALESCE(NULLIF(up.nickname,''), u.name),
  COALESCE(up.username, ''),
  EXISTS(SELECT 1 FROM accounts a WHERE a.owner = u.id),
  COALESCE(up.joined_at, 0),
  COALESCE(up.device_limit, CASE WHEN u.id='admin' THEN 0 ELSE 2 END),
  COALESCE(up.approval_mode, CASE WHEN u.id='admin' THEN 'self' ELSE 'device' END),
  COALESCE(up.allow_self_remove, 1),
  COALESCE(up.allow_password, 1),
  COALESCE(s.used, 0), COALESCE(s.quota, 0),
  COALESCE((SELECT MAX(seq) FROM changes c WHERE c.owner = u.id), 0),
  COALESCE((SELECT MAX(version) FROM playlist_orders o WHERE o.owner = u.id), 0),
  COALESCE((SELECT MAX(version) FROM extras e WHERE e.owner = u.id), 0),
  EXISTS(SELECT 1 FROM profiles p WHERE p.owner = u.id)
FROM users u
LEFT JOIN user_policies up ON up.owner = u.id
LEFT JOIN user_storage s ON s.owner = u.id
ORDER BY u.rowid
LIMIT ? OFFSET ?`, usersPerPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]adminUserRow, 0, min(usersPerPage, total-offset))
	idxByID := make(map[string]int, usersPerPage)
	for rows.Next() {
		var r adminUserRow
		var hasPwd, allowSelfRem, allowPwd int
		if err := rows.Scan(&r.ID, &r.Name, &r.Library, &r.Disabled,
			&r.Nickname, &r.Username, &hasPwd, &r.JoinedAt, &r.DeviceLimit, &r.ApprovalMode, &allowSelfRem, &allowPwd,
			&r.Used, &r.Quota, &r.LibraryRev, &r.OrderRev, &r.ExtraRev, &r.HasProfile); err != nil {
			return nil, 0, err
		}
		r.Admin = r.ID == "admin"
		r.HasPassword = hasPwd != 0
		r.AllowSelfRemove = allowSelfRem != 0
		r.AllowPassword = allowPwd != 0
		idxByID[r.ID] = len(out)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(out) == 0 {
		return out, total, nil
	}
	placeholders := strings.Repeat("?,", len(out))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(out))
	for i, u := range out {
		args[i] = u.ID
	}
	drows, err := a.srv.db.Query(`SELECT d.owner, d.token_hash, COALESCE(n.name, ''), COALESCE(m.platform, ''), COALESCE(m.last_seen_at, 0)
FROM devices d
LEFT JOIN device_names n ON n.hash = d.token_hash
LEFT JOIN device_meta m ON m.hash = d.token_hash
WHERE d.owner IN (`+placeholders+`)
ORDER BY d.rowid`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer drows.Close()
	now := time.Now().Unix()
	for drows.Next() {
		var owner, hash, name, platform string
		var lastSeen int64
		if err := drows.Scan(&owner, &hash, &name, &platform, &lastSeen); err != nil {
			return nil, 0, err
		}
		if idx, ok := idxByID[owner]; ok {
			online := lastSeen > 0 && now-lastSeen <= deviceOnlineWindowSec
			out[idx].Devices = append(out[idx].Devices, adminUserDevice{
				Hash:       hash,
				Name:       name,
				Platform:   platform,
				LastSeenAt: lastSeen,
				Online:     online,
			})
			out[idx].DeviceCount++
			if online {
				out[idx].OnlineCount++
			}
		}
	}
	return out, total, drows.Err()
}

func renderUserSyncSummary(w io.Writer, library, order, extra int64, profile bool) {
	if library == 0 && order == 0 && extra == 0 && !profile {
		return
	}
	saved := "尚未保存"
	if profile {
		saved = "已保存"
	}
	fmt.Fprintf(w, `<details class="sub-detail"><summary><span class="sum-title">同步概况</span><span class="sum-meta">收藏与歌单修订 %d</span></summary><ul><li>歌单排序修订 %d</li><li>附加状态修订 %d</li><li>个人配置%s</li></ul><p>各项修订号分别计数，仅代表服务器已收到的记录。请在播放器上确认设备是否已同步。</p></details>`, library, order, extra, saved)
}

func renderUsersList(w io.Writer, csrf string, users []adminUserRow, total, page int, returnTo string) {
	pages := userPages(total)
	if pages > 1 {
		fmt.Fprintf(w, `<p class="muted-line">共 %d 位用户 · 第 %d / %d 页</p>`, total, page, pages)
	}
	for _, u := range users {
		displayName := u.Nickname
		if displayName == "" {
			displayName = u.Name
		}
		fmt.Fprintf(w, `<article class="user-row"><div class="user-top"><div class="user-ident"><b><bdi>%s</bdi></b>`, html.EscapeString(displayName))
		if u.Admin {
			fmt.Fprint(w, `<span class="badge badge-admin">管理员</span>`)
		}
		if u.Disabled {
			fmt.Fprint(w, `<span class="badge badge-disabled">已禁用</span>`)
		}
		quotaCls := "badge"
		if u.DeviceLimit > 0 && u.DeviceCount > u.DeviceLimit {
			quotaCls = "badge badge-warn"
		}
		if u.DeviceLimit <= 0 {
			fmt.Fprintf(w, `<span class="%s">已授权 %d / 不限</span>`, quotaCls, u.DeviceCount)
		} else {
			fmt.Fprintf(w, `<span class="%s">已授权 %d / %d 台</span>`, quotaCls, u.DeviceCount, u.DeviceLimit)
		}
		if u.HasPassword {
			uname := u.Username
			if uname == "" {
				uname = u.Name
			}
			fmt.Fprintf(w, `<span class="badge"><bdi>%s</bdi></span>`, html.EscapeString(uname))
		} else if !u.AllowPassword {
			fmt.Fprint(w, `<span class="badge">仅设备配对</span>`)
		} else {
			fmt.Fprint(w, `<span class="badge badge-subtle">未设登录密码</span>`)
		}
		fmt.Fprint(w, `</div><div class="user-actions">`)
		if u.Disabled {
			adminButton(w, csrf, "enable", "id", u.ID, "恢复使用", returnTo)
		} else {
			adminButton(w, csrf, "invite", "id", u.ID, "邀请配对", returnTo)
			adminButton(w, csrf, "reset-password", "id", u.ID, "重置密码", returnTo)
			if !u.Admin {
				adminButton(w, csrf, "disable", "id", u.ID, "禁用", returnTo)
			}
		}
		fmt.Fprint(w, `</div></div>`)

		if u.DeviceLimit > 0 && u.DeviceCount > u.DeviceLimit {
			fmt.Fprintf(w, `<p class="local-note">当前已授权 %d 台，高于上限 %d 台。现有设备已保留，系统将阻止新增授权，可在下方手动撤销。</p>`, u.DeviceCount, u.DeviceLimit)
		}

		// Drawer 1: 设备上限与审批策略
		selfRemChecked := ""
		if u.AllowSelfRemove {
			selfRemChecked = " checked"
		}
		allowPwdChecked := ""
		if u.AllowPassword {
			allowPwdChecked = " checked"
		}
		fmt.Fprintf(w, `<details class="sub-detail"><summary><span class="sum-title">设备上限与审批策略</span><span class="sum-meta">%s · %s</span></summary><form method="post" action="/admin/user-policy" class="policy-form">%s%s<input type="hidden" name="id" value="%s"><div class="setting-list"><div class="setting-row"><label><span>设备上限（0 为不限）</span><input type="number" inputmode="numeric" name="device_limit" min="0" max="1000" value="%d" required></label></div><div class="setting-row"><label><span>新设备审批方式</span>`,
			html.EscapeString(deviceLimitLabel(u.DeviceLimit)),
			html.EscapeString(approvalModeLabel(u.ApprovalMode)),
			csrf, adminReturnHidden(returnTo), html.EscapeString(u.ID), u.DeviceLimit)
		renderApprovalSelect(w, "approval_mode", u.ApprovalMode)
		fmt.Fprintf(w, `</label></div><div class="setting-row"><label class="check-row"><span>允许自行移除旧设备</span><input type="checkbox" role="switch" name="allow_self_remove" value="1"%s></label></div><div class="setting-row"><label class="check-row"><span>允许设置或补设登录密码</span><input type="checkbox" role="switch" name="allow_password" value="1"%s></label></div></div><div class="actions"><button class="primary">保存策略</button></div></form></details>`,
			selfRemChecked, allowPwdChecked)

		// Drawer 2: 容量与备份
		if u.Quota > 0 {
			pct := float64(u.Used) * 100 / float64(u.Quota)
			cls := ""
			switch {
			case pct >= 100:
				cls = " over"
			case pct >= 85:
				cls = " warn"
			}
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
			fmt.Fprintf(w, `<div class="quota-track" role="progressbar" aria-label="存储空间使用率" aria-valuemin="0" aria-valuemax="100" aria-valuenow="%.0f"><div class="quota-fill%s" style="width:%.1f%%"></div></div>`, pct, cls, pct)
		}
		if u.Quota > 0 && u.Used >= u.Quota {
			fmt.Fprint(w, `<p role="alert">已达到容量上限，新增同步数据可能无法保存。请检查容量设置。</p>`)
		}
		limit := quotaMB(u.Quota)
		fmt.Fprintf(w, `<details class="sub-detail"><summary><span class="sum-title">容量与备份</span><span class="sum-meta">已用 %.2f MB</span></summary><p>当前上限 %s MB，0 表示不限。</p>
 <div class="actions"><form method="post" action="/admin/quota">%s%s<input type="hidden" name="id" value="%s"><label>新上限（MB）<input type="number" inputmode="decimal" min="0" step="any" required name="mb" value="%s"></label><button class="primary">应用上限</button></form>`, float64(u.Used)/1e6, limit, csrf, adminReturnHidden(returnTo), html.EscapeString(u.ID), limit)
		adminButton(w, csrf, "space", "id", u.ID, "备份个人空间", returnTo)
		fmt.Fprint(w, "</div></details>")

		// Drawer 3: 已授权设备
		if len(u.Devices) > 0 {
			var sumHTML string
			switch {
			case u.Disabled:
				sumHTML = fmt.Sprintf(`<span class="sum-title">已绑定设备 %d 台</span><span class="sum-meta sum-warn">访问已暂停</span>`, len(u.Devices))
			case u.OnlineCount > 0:
				sumHTML = fmt.Sprintf(`<span class="sum-title">已授权设备 %d 台</span><span class="sum-meta sum-ok">%d 台在线</span>`, len(u.Devices), u.OnlineCount)
			default:
				sumHTML = fmt.Sprintf(`<span class="sum-title">已授权设备 %d 台</span>`, len(u.Devices))
			}
			fmt.Fprintf(w, `<details class="sub-detail"><summary>%s</summary><div class="device-list">`, sumHTML)
			for _, dev := range u.Devices {
				label := dev.Name
				if label == "" {
					label = "未命名设备"
				}
				fmt.Fprintf(w, `<div class="device-item"><div class="device-meta"><strong><bdi>%s</bdi></strong>`, html.EscapeString(label))
				if dev.Platform != "" {
					fmt.Fprintf(w, `<span><bdi>%s</bdi></span>`, html.EscapeString(dev.Platform))
				}
				if dev.Online {
					fmt.Fprint(w, `<span class="badge badge-ok">在线</span>`)
				} else {
					fmt.Fprint(w, `<span class="badge">离线</span>`)
				}
				fmt.Fprintf(w, `<code>%s</code></div>`, html.EscapeString(dev.Hash[:min(12, len(dev.Hash))]))
				adminButton(w, csrf, "revoke", "hash", dev.Hash, "撤销授权", returnTo)
				fmt.Fprint(w, `</div>`)
			}
			fmt.Fprint(w, `</div></details>`)
		}

		// Drawer 4: 同步概况
		hasSync := u.LibraryRev != 0 || u.OrderRev != 0 || u.ExtraRev != 0 || u.HasProfile
		if hasSync {
			renderUserSyncSummary(w, u.LibraryRev, u.OrderRev, u.ExtraRev, u.HasProfile)
		}

		if len(u.Devices) == 0 || !hasSync {
			fmt.Fprint(w, `<div class="user-meta-foot">`)
			if len(u.Devices) == 0 {
				fmt.Fprint(w, `<span class="meta-pill">尚未添加设备</span>`)
			}
			if !hasSync {
				fmt.Fprint(w, `<span class="meta-pill">尚无同步记录</span>`)
			}
			fmt.Fprint(w, `</div>`)
		}
		fmt.Fprint(w, "</article>")
	}
	if pages > 1 {
		fmt.Fprint(w, `<nav class="pager" aria-label="用户分页">`)
		if page > 1 {
			fmt.Fprintf(w, `<a href="%s%d">上一页</a>`, adminUsersPrefix, page-1)
		}
		if page < pages {
			fmt.Fprintf(w, `<a href="%s%d">下一页</a>`, adminUsersPrefix, page+1)
		}
		fmt.Fprint(w, "</nav>")
	}
}

func approvalScopeLabel(scope string) string {
	switch scope {
	case ApprovalAdmin:
		return "管理员审批"
	case ApprovalDevice:
		return "已授权设备确认"
	default:
		return approvalModeLabel(scope)
	}
}

func renderApprovalsSection(w io.Writer, csrf string, approvals []ApprovalRequest, loadErr error) {
	fmt.Fprint(w, `<section id="approvals" class="glass-card panel"><div class="panel-head"><h2>审批请求</h2>`)
	if loadErr == nil && len(approvals) > 0 {
		fmt.Fprintf(w, `<p>共 %d 项待处理</p>`, len(approvals))
	}
	fmt.Fprint(w, `</div>`)
	if loadErr != nil {
		fmt.Fprint(w, `<p role="alert">无法读取审批请求</p></section>`)
		return
	}
	if len(approvals) == 0 {
		fmt.Fprint(w, `<div class="empty-state"><p>暂无待处理审批请求</p><small>当成员申请授权新设备或提高设备上限时，请求会显示在这里。</small></div></section>`)
		return
	}
	now := time.Now()
	for _, ap := range approvals {
		member := ap.Nickname
		if member == "" {
			member = ap.UserName
		}
		var desc string
		switch ap.Kind {
		case ApprovalKindDeviceAuth:
			dev := ap.DeviceName
			if dev == "" {
				dev = "未命名设备"
			}
			if ap.Platform != "" {
				desc = fmt.Sprintf("申请添加设备 · %s (%s)", html.EscapeString(dev), html.EscapeString(ap.Platform))
			} else {
				desc = fmt.Sprintf("申请添加设备 · %s", html.EscapeString(dev))
			}
		case ApprovalKindQuotaIncrease:
			desc = fmt.Sprintf("申请提高设备上限 · %s → %s",
				html.EscapeString(deviceLimitLabel(ap.DeviceLimit)),
				html.EscapeString(deviceLimitLabel(ap.RequestedLimit)))
		default:
			desc = html.EscapeString(ap.Kind)
		}
		scopeCls := "badge"
		if ap.ApproverScope == ApprovalAdmin {
			scopeCls = "badge badge-admin"
		}
		fmt.Fprintf(w, `<article class="approval-item"><div class="approval-info"><div class="approval-title"><span><bdi>%s</bdi> · %s</span>`,
			html.EscapeString(member), desc)
		if ap.ApproverScope != "" {
			fmt.Fprintf(w, `<span class="%s">%s</span>`, scopeCls, html.EscapeString(approvalScopeLabel(ap.ApproverScope)))
		}
		fmt.Fprintf(w, `</div><p class="muted-line">当前已授权 %d / %s`,
			ap.CurrentDevices, html.EscapeString(deviceLimitLabel(ap.DeviceLimit)))
		if ap.CreatedAt > 0 {
			fmt.Fprintf(w, ` · %s`, time.Unix(ap.CreatedAt, 0).Format("01-02 15:04"))
		}
		if ap.ExpiresAt > 0 {
			exp := time.Unix(ap.ExpiresAt, 0)
			switch rem := exp.Sub(now); {
			case rem <= 0:
				fmt.Fprint(w, ` · 已过期`)
			case rem <= 2*time.Minute:
				fmt.Fprintf(w, ` · 即将过期（%s）`, exp.Format("15:04"))
			case rem < time.Hour:
				fmt.Fprintf(w, ` · 有效至 %s`, exp.Format("15:04"))
			default:
				fmt.Fprintf(w, ` · 有效至 %s`, exp.Format("01-02 15:04"))
			}
		}
		fmt.Fprint(w, `</p>`)
		if ap.Reason != "" {
			fmt.Fprintf(w, `<p class="muted-line">说明：<bdi>%s</bdi></p>`, html.EscapeString(ap.Reason))
		}
		fmt.Fprint(w, `</div><div class="approval-actions">`)
		adminButton(w, csrf, "approval/reject", "id", ap.ID, "拒绝", "/admin#approvals")
		adminButton(w, csrf, "approval/approve", "id", ap.ID, "允许", "/admin#approvals")
		fmt.Fprint(w, `</div></article>`)
	}
	fmt.Fprint(w, `</section>`)
}

func renderDefaultsSection(w io.Writer, csrf string, defaults ServerDefaults, loadErr error) {
	fmt.Fprint(w, `<section id="defaults" class="glass-card panel"><div class="panel-head"><h2>新成员默认策略</h2></div>`)
	if loadErr != nil {
		fmt.Fprint(w, `<p role="alert">无法读取默认策略</p></section>`)
		return
	}
	selfRemChecked := ""
	if defaults.DefaultAllowSelfRemove {
		selfRemChecked = " checked"
	}
	allowPwdChecked := ""
	if defaults.DefaultAllowPassword {
		allowPwdChecked = " checked"
	}
	fmt.Fprintf(w, `<form method="post" action="/admin/defaults" class="policy-form">%s%s<div class="setting-list"><div class="setting-row"><span class="setting-label">公开注册</span><span class="setting-val">已关闭（仅管理员邀请）</span></div><div class="setting-row"><label><span>新成员默认设备上限（0 为不限）</span><input type="number" inputmode="numeric" name="default_device_limit" min="0" max="1000" value="%d" required></label></div><div class="setting-row"><label><span>默认新设备审批方式</span>`,
		csrf, adminReturnHidden("/admin#defaults"), defaults.DefaultDeviceLimit)
	renderApprovalSelect(w, "default_approval_mode", defaults.DefaultApprovalMode)
	fmt.Fprintf(w, `</label></div><div class="setting-row"><label class="check-row"><span>允许成员自行移除旧设备</span><input type="checkbox" role="switch" name="default_allow_self_remove" value="1"%s></label></div><div class="setting-row"><label class="check-row"><span>允许成员设置或补设登录密码</span><input type="checkbox" role="switch" name="default_allow_password" value="1"%s></label></div></div><div class="actions"><button class="primary">保存默认策略</button></div></form><p class="muted-line">修改全局默认策略仅影响后续新成员，已有成员保留各自独立配置。</p></section>`,
		selfRemChecked, allowPwdChecked)
}

func (a *adminServer) userHistory(w http.ResponseWriter, r *http.Request, sess adminSession) {
	raw := strings.TrimPrefix(r.URL.Path, adminUsersPrefix)
	page, err := strconv.Atoi(raw)
	if err != nil || page < 1 || strconv.Itoa(page) != raw || r.URL.RawPath != "" || r.URL.ForceQuery {
		adminError(w, http.StatusNotFound, "找不到该用户页。", "/admin#users")
		return
	}
	users, total, err := a.loadAdminUsersPage(page)
	if err != nil {
		adminError(w, 500, "无法读取用户列表", "/admin#users")
		return
	}
	if page > userPages(total) {
		adminError(w, http.StatusNotFound, "该用户页不存在。", "/admin#users")
		return
	}
	csrf := adminCSRF(sess)
	ret := fmt.Sprintf("%s%d", adminUsersPrefix, page)
	fmt.Fprintf(w, `%s<main class="dash-wrap"><header class="topbar glass-card"><div class="brand">%s<div class="brand-text"><h1>用户与设备</h1><span>Cloudy Server</span></div></div><div class="topbar-actions"><a class="btn-link" href="/admin#users">返回管理页</a></div></header>`, adminHeader, adminBrandIcon(32, "pg"))
	if notice, ok := adminFlashes.LoadAndDelete(sess.csrf); ok {
		renderAdminFlash(w, *notice.(*string))
	}
	fmt.Fprint(w, `<section class="glass-card panel">`)
	renderUsersList(w, csrf, users, total, page, ret)
	fmt.Fprint(w, `</section></main></body></html>`)
}

func (a *adminServer) renderDashboard(w http.ResponseWriter, r *http.Request, sess adminSession) {
	csrf := adminCSRF(sess)
	m := a.metrics()
	approvals, approvalsErr := a.srv.ListApprovals(ApprovalStatusPending)
	defaults, defaultsErr := a.srv.ServerDefaults()
	approvalNav := "审批"
	approvalNavCls := ""
	if approvalsErr == nil && len(approvals) > 0 {
		approvalNav = fmt.Sprintf("审批 (%d)", len(approvals))
		approvalNavCls = ` class="nav-pending"`
	}
	fmt.Fprintf(w, `%s<main class="dash-wrap"><header class="topbar glass-card"><div class="brand">%s<div class="brand-text"><strong>Cloudy Server</strong><span>私人云管理</span></div></div><nav class="seg-nav" aria-label="管理分区"><a href="#status">概览</a><a href="#users">用户</a><a href="#approvals"%s>%s</a><a href="#defaults">默认策略</a><a href="#packages">音源</a><a href="#backups">备份</a><a href="/admin/security">安全</a></nav><div class="topbar-actions"><a class="btn-link" href="/admin">刷新</a>`,
		adminHeader, adminBrandIcon(32, "tb"), approvalNavCls, approvalNav)
	adminButton(w, csrf, "logout", "", "", "退出", "")
	fmt.Fprint(w, `</div></header>`)
	if a.showPublicWarning(r) {
		renderPublicWarning(w, csrf)
	}
	if notice, ok := adminFlashes.LoadAndDelete(sess.csrf); ok {
		renderAdminFlash(w, *notice.(*string))
	}
	cpuVal, diskVal := splitAdminResources(m.Resources)
	var approvalChip string
	switch {
	case approvalsErr != nil:
		approvalChip = `<div class="chip chip-danger"><small>待审批</small><b>读取失败</b></div>`
	case len(approvals) > 0:
		approvalChip = fmt.Sprintf(`<a class="chip chip-warn" href="#approvals"><small>待审批</small><b>%d 项</b></a>`, len(approvals))
	default:
		approvalChip = `<div class="chip"><small>待审批</small><b>0 项</b></div>`
	}
	fmt.Fprintf(w, `<section id="status" class="hero-card glass-card"><div class="hero-main"><div class="hero-status"><span class="status-dot" aria-hidden="true"></span><h1>私人云管理</h1><span class="ver-pill">Server %s · 协议 %s</span></div><p class="hero-uptime">已持续运行 %s</p></div><div class="metric-chips"><div class="chip"><small>Go 堆</small><b>%.2f MB</b></div><div class="chip"><small>累计 CPU</small><b>%s</b></div><div class="chip"><small>可用磁盘</small><b>%s</b></div>%s</div></section>`,
		m.Version, m.Protocol, html.EscapeString(formatUptimeCN(m.UptimeSeconds)), float64(m.HeapBytes)/1e6, html.EscapeString(cpuVal), html.EscapeString(diskVal), approvalChip)

	defLimit := 2
	defAllowPwd := true
	if defaultsErr == nil {
		defLimit = defaults.DefaultDeviceLimit
		defAllowPwd = defaults.DefaultAllowPassword
	}
	pwdSel, pairSel := " selected", ""
	if !defAllowPwd {
		pwdSel, pairSel = "", " selected"
	}
	fmt.Fprintf(w, `<section id="users" class="glass-card panel"><div class="panel-head"><h2>用户与设备</h2><p>新成员默认上限：%s · 仅管理员邀请</p></div><div class="invite-card"><div class="invite-card-head"><h3>邀请新成员</h3><p>生成一次性邀请码与二维码，受邀者扫码或输入短码即可加入私人云。</p></div><form method="post" action="/admin/invite-member" class="policy-form">%s%s<div class="invite-grid"><label class="field-box"><span>预设昵称（可选）</span><input type="text" name="nickname" placeholder="如：小明" maxlength="48"></label><label class="field-box"><span>设备上限（0 为不限）</span><input type="number" inputmode="numeric" name="device_limit" min="0" max="1000" value="%d" required></label><label class="field-box"><span>加入方式</span><select name="invite_mode"><option value="password"%s>可设密码</option><option value="pairOnly"%s>仅配对</option></select></label></div><div class="actions"><button class="primary">生成成员邀请</button></div></form></div><details class="sub-detail"><summary><span class="sum-title">直接创建本地用户（高级）</span><span class="sum-meta">仅建账号，稍后手动配对</span></summary><form method="post" action="/admin/users" class="inline-create-form">%s%s<input aria-label="用户名称" placeholder="用户名称" name="name" required pattern=".*\S.*" title="请输入非空用户名称" maxlength="48"><button class="secondary">创建用户</button></form></details>`,
		html.EscapeString(deviceLimitLabel(defLimit)),
		csrf, adminReturnHidden("/admin#users"), defLimit, pwdSel, pairSel,
		csrf, adminReturnHidden("/admin#users"))

	users, total, err := a.loadAdminUsersPage(1)
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取用户列表</p>`)
	} else {
		renderUsersList(w, csrf, users, total, 1, "/admin#users")
	}
	fmt.Fprint(w, `</section>`)
	renderApprovalsSection(w, csrf, approvals, approvalsErr)
	renderDefaultsSection(w, csrf, defaults, defaultsErr)
	fmt.Fprintf(w, `<section id="packages" class="glass-card panel"><div class="panel-head"><h2>共享音源</h2><p>所有授权设备可访问，请勿上传个人凭据。</p></div><form method="post" action="/admin/packages/upload" enctype="multipart/form-data" class="upload-bar">%s%s<input aria-label="签名音源包" type="file" name="pack" accept=".cloudysource" required><button class="primary">上传签名包</button></form>`, csrf, adminReturnHidden("/admin#packages"))
	pkgs, err := a.srv.listValidPackageInfos()
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取音源包</p>`)
	} else if len(pkgs) == 0 {
		fmt.Fprint(w, `<div class="empty-state"><p>暂无共享音源</p><small>上传已签名的 .cloudysource 文件后，所有授权设备均可同步获取。</small></div>`)
	}
	for _, p := range pkgs {
		fmt.Fprintf(w, `<details class="sub-detail pkg-item"><summary><span class="sum-title">%s</span><span class="sum-meta">v%s</span></summary><p>版本 %s · %.1f KB · %d 个音源</p>`, html.EscapeString(p.ID), html.EscapeString(p.Version), html.EscapeString(p.Version), float64(p.Size)/1024, len(p.Sources))
		adminButton(w, csrf, "packages/delete", "id", p.ID, "移除", "/admin#packages")
		fmt.Fprint(w, "</details>")
	}
	fmt.Fprint(w, `</section><section id="backups" class="glass-card panel"><div class="panel-head"><h2>备份快照</h2>`)
	adminButton(w, csrf, "backup", "", "", "立即备份", "/admin#backups")
	fmt.Fprint(w, `</div>`)
	backups, err := a.adminSnapshots()
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取备份列表</p>`)
	} else {
		renderSnapshots(w, csrf, backups, 1, "/admin#backups")
	}
	fmt.Fprint(w, `</section></main></body></html>`)
}
