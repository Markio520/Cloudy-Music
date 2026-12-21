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
	case "/admin", "/admin#users", "/admin#packages", "/admin#backups":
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
		err := a.srv.db.QueryRowContext(r.Context(), "SELECT name FROM users WHERE id=? AND id!='admin' AND disabled=0", target).Scan(&label)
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

func (a *adminServer) renderLogin(w http.ResponseWriter, msg string) {
	fmt.Fprintf(w, `%s<main class="login-wrap"><section class="login glass-dialog"><div class="login-head"><div class="login-icon">%s</div><h1>登录私人云</h1><p class="login-sub">Cloudy Server · 私人云管理后台</p><span class="sec-pill">零脚本 · 仅限本地或 TLS 访问</span></div><form method="post" action="/admin/login"><label>管理口令<input type="password" name="password" placeholder="请输入管理口令" autocomplete="current-password" required autofocus></label><button class="primary full">登录</button></form>`, adminHeader, adminBrandIcon(56, "lg"))
	if msg != "" {
		fmt.Fprintf(w, `<p role="alert">%s</p>`, html.EscapeString(msg))
	}
	fmt.Fprint(w, `<p class="login-foot">口令连续错误 5 次将自动锁定 60 秒</p></section></main></body></html>`)
}

func (a *adminServer) action(w http.ResponseWriter, r *http.Request) {
	id := r.PostForm.Get("id")
	defaultRet := "/admin"
	switch r.URL.Path {
	case "/admin/users", "/admin/disable", "/admin/enable", "/admin/revoke", "/admin/quota", "/admin/space":
		defaultRet = "/admin#users"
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
	}
	csrf += adminReturnHidden(ret)
	if name != "" {
		csrf += `<input type="hidden" name="` + html.EscapeString(name) + `" value="` + html.EscapeString(value) + `">`
	}
	fmt.Fprintf(w, `<form method="post" action="/admin/%s">%s<button class="%s">%s</button></form>`, action, csrf, class, label)
}

func adminCSRF(sess adminSession) string {
	return `<input type="hidden" name="csrf" value="` + html.EscapeString(sess.csrf) + `">`
}

type adminUserDevice struct {
	Hash string
	Name string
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
  COALESCE(s.used, 0), COALESCE(s.quota, 0),
  COALESCE((SELECT MAX(seq) FROM changes c WHERE c.owner = u.id), 0),
  COALESCE((SELECT MAX(version) FROM playlist_orders o WHERE o.owner = u.id), 0),
  COALESCE((SELECT MAX(version) FROM extras e WHERE e.owner = u.id), 0),
  EXISTS(SELECT 1 FROM profiles p WHERE p.owner = u.id)
FROM users u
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
		if err := rows.Scan(&r.ID, &r.Name, &r.Library, &r.Disabled, &r.Used, &r.Quota, &r.LibraryRev, &r.OrderRev, &r.ExtraRev, &r.HasProfile); err != nil {
			return nil, 0, err
		}
		r.Admin = r.ID == "admin"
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
	drows, err := a.srv.db.Query(`SELECT d.owner, d.token_hash, COALESCE(n.name, '')
FROM devices d
LEFT JOIN device_names n ON n.hash = d.token_hash
WHERE d.owner IN (`+placeholders+`)
ORDER BY d.rowid`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer drows.Close()
	for drows.Next() {
		var owner, hash, name string
		if err := drows.Scan(&owner, &hash, &name); err != nil {
			return nil, 0, err
		}
		if idx, ok := idxByID[owner]; ok {
			out[idx].Devices = append(out[idx].Devices, adminUserDevice{Hash: hash, Name: name})
			out[idx].DeviceCount++
		}
	}
	return out, total, drows.Err()
}

func renderUserSyncSummary(w io.Writer, library, order, extra int64, profile bool) {
	if library == 0 && order == 0 && extra == 0 && !profile {
		fmt.Fprint(w, `<p class="muted-line">尚无同步记录</p>`)
		return
	}
	saved := "尚未保存"
	if profile {
		saved = "已保存"
	}
	fmt.Fprintf(w, `<details class="sub-detail"><summary>同步概况 · 收藏与歌单修订 %d</summary><ul><li>歌单排序修订 %d</li><li>附加状态修订 %d</li><li>个人配置%s</li></ul><p>各项修订号分别计数，仅代表服务器已收到的记录。请在播放器上确认设备是否已同步。</p></details>`, library, order, extra, saved)
}

func renderUsersList(w io.Writer, csrf string, users []adminUserRow, total, page int, returnTo string) {
	pages := userPages(total)
	if pages > 1 {
		fmt.Fprintf(w, `<p class="muted-line">共 %d 位用户 · 第 %d / %d 页</p>`, total, page, pages)
	}
	for _, u := range users {
		fmt.Fprintf(w, `<article class="user-row"><div class="user-top"><div class="actions"><b><bdi>%s</bdi></b>`, html.EscapeString(u.Name))
		if u.Admin {
			fmt.Fprint(w, `<span class="badge badge-admin">管理员</span>`)
		}
		if u.Disabled {
			fmt.Fprint(w, `<span class="badge badge-disabled">已禁用</span>`)
			adminButton(w, csrf, "enable", "id", u.ID, "恢复使用", returnTo)
		} else {
			adminButton(w, csrf, "invite", "id", u.ID, "邀请配对", returnTo)
			if !u.Admin {
				adminButton(w, csrf, "disable", "id", u.ID, "禁用", returnTo)
			}
		}
		fmt.Fprint(w, "</div></div>")
		renderUserSyncSummary(w, u.LibraryRev, u.OrderRev, u.ExtraRev, u.HasProfile)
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
			fmt.Fprintf(w, `<div class="quota-track"><div class="quota-fill%s" style="width:%.1f%%"></div></div>`, cls, pct)
		}
		if u.Quota > 0 && u.Used >= u.Quota {
			fmt.Fprint(w, `<p role="alert">已达到容量上限，新增同步数据可能无法保存。请检查容量设置。</p>`)
		}
		limit := quotaMB(u.Quota)
		fmt.Fprintf(w, `<details class="sub-detail"><summary>容量与备份 · 已用 %.2f MB</summary><p>当前上限 %s MB，0 表示不限。</p>
 <div class="actions"><form method="post" action="/admin/quota">%s%s<input type="hidden" name="id" value="%s"><label>新上限（MB）<input type="number" min="0" step="0.000001" required name="mb" value="%s"></label><button class="primary">应用上限</button></form>`, float64(u.Used)/1e6, limit, csrf, adminReturnHidden(returnTo), html.EscapeString(u.ID), limit)
		adminButton(w, csrf, "space", "id", u.ID, "备份个人空间", returnTo)
		fmt.Fprint(w, "</div></details>")
		if len(u.Devices) == 0 {
			fmt.Fprint(w, `<p class="muted-line">尚未添加设备</p>`)
		} else if u.Disabled {
			fmt.Fprintf(w, `<p class="muted-line">已绑定设备 %d 台 · 访问已暂停</p>`, len(u.Devices))
		} else {
			fmt.Fprintf(w, `<p class="muted-line">已授权设备 %d 台</p>`, len(u.Devices))
		}
		for _, dev := range u.Devices {
			label := dev.Name
			if label == "" {
				label = "设备"
			}
			fmt.Fprintf(w, `<details class="sub-detail"><summary><bdi>%s</bdi> · %s</summary>`, html.EscapeString(label), html.EscapeString(dev.Hash[:min(12, len(dev.Hash))]))
			adminButton(w, csrf, "revoke", "hash", dev.Hash, "撤销授权", returnTo)
			fmt.Fprint(w, "</details>")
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
	fmt.Fprintf(w, `%s<main class="dash-wrap"><header class="topbar glass-card"><div class="brand">%s<div class="brand-text"><h1>用户与设备</h1><span>Cloudy Server</span></div></div><a class="btn-link" href="/admin#users">返回管理页</a></header>`, adminHeader, adminBrandIcon(32, "pg"))
	if notice, ok := adminFlashes.LoadAndDelete(sess.csrf); ok {
		fmt.Fprintf(w, `<p class="flash" role="status">%s</p>`, html.EscapeString(*notice.(*string)))
	}
	fmt.Fprint(w, `<section class="glass-card panel">`)
	renderUsersList(w, csrf, users, total, page, ret)
	fmt.Fprint(w, `</section></main></body></html>`)
}

func (a *adminServer) renderDashboard(w http.ResponseWriter, sess adminSession) {
	csrf := adminCSRF(sess)
	m := a.metrics()
	fmt.Fprintf(w, `%s<main class="dash-wrap"><header class="topbar glass-card"><div class="brand">%s<div class="brand-text"><strong>Cloudy Server</strong><span>私人云管理</span></div></div><nav class="seg-nav" aria-label="管理分区"><a href="#status">概览</a><a href="#users">用户</a><a href="#packages">音源</a><a href="#backups">备份</a></nav><div class="topbar-actions"><a class="btn-link" href="/admin">刷新</a>`, adminHeader, adminBrandIcon(32, "tb"))
	adminButton(w, csrf, "logout", "", "", "退出", "")
	fmt.Fprint(w, `</div></header>`)
	if notice, ok := adminFlashes.LoadAndDelete(sess.csrf); ok {
		fmt.Fprintf(w, `<p class="flash" role="status">%s</p>`, html.EscapeString(*notice.(*string)))
	}
	fmt.Fprintf(w, `<section id="status" class="hero-card glass-card"><div class="hero-main"><div class="hero-status"><span class="status-dot" aria-hidden="true"></span><h1>私人云管理</h1><span class="ver-pill">Server %s · 协议 %s</span></div><p class="hero-uptime">已持续运行 %s</p></div><div class="metric-chips"><span class="chip">Go 堆 <b>%.2f MB</b></span><span class="chip">资源 <b>%s</b></span></div></section>`, m.Version, m.Protocol, time.Duration(m.UptimeSeconds)*time.Second, float64(m.HeapBytes)/1e6, html.EscapeString(m.Resources))
	fmt.Fprintf(w, `<section id="users" class="glass-card panel"><div class="panel-head"><h2>用户与设备</h2></div><div class="toolbar"><form method="post" action="/admin/users">%s%s<input aria-label="用户名称" placeholder="用户名称" name="name" required maxlength="48"><button class="primary">创建用户</button></form>`, csrf, adminReturnHidden("/admin#users"))
	adminButton(w, csrf, "register-invite", "id", "", "邀请新用户", "/admin#users")
	fmt.Fprint(w, `</div>`)
	users, total, err := a.loadAdminUsersPage(1)
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取用户列表</p>`)
	} else {
		renderUsersList(w, csrf, users, total, 1, "/admin#users")
	}
	fmt.Fprintf(w, `</section><section id="packages" class="glass-card panel"><div class="panel-head"><h2>共享音源</h2><p>所有授权设备可访问，请勿上传个人凭据。</p></div><div class="toolbar"><form method="post" action="/admin/packages/upload" enctype="multipart/form-data">%s%s<input aria-label="签名音源包" type="file" name="pack" accept=".cloudysource" required><button class="primary">上传签名包</button></form></div>`, csrf, adminReturnHidden("/admin#packages"))
	pkgs, err := a.srv.listValidPackageInfos()
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取音源包</p>`)
	} else if len(pkgs) == 0 {
		fmt.Fprint(w, `<p class="muted-line">暂无共享音源</p>`)
	}
	for _, p := range pkgs {
		fmt.Fprintf(w, `<details class="sub-detail pkg-item"><summary>%s</summary><p>版本 %s · %.1f KB · %d 个音源</p>`, html.EscapeString(p.ID), html.EscapeString(p.Version), float64(p.Size)/1024, len(p.Sources))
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
