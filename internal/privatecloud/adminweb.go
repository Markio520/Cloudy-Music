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

// safeAdminReturn strictly restricts return links and redirects to known
// admin dashboard anchors or positive backup history pages.
func safeAdminReturn(raw string) string {
	raw = strings.TrimSpace(raw)
	switch raw {
	case "/admin", "/admin#users", "/admin#packages", "/admin#backups":
		return raw
	}
	if strings.HasPrefix(raw, adminBackupPrefix) && !strings.ContainsAny(raw, "?#\\") {
		rest := strings.TrimPrefix(raw, adminBackupPrefix)
		if page, err := strconv.Atoi(rest); err == nil && page >= 1 && strconv.Itoa(page) == rest {
			return adminBackupPrefix + rest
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

func adminError(w http.ResponseWriter, status int, msg, ret string) {
	back := safeAdminReturn(ret)
	w.WriteHeader(status)
	fmt.Fprintf(w, `%s<main><section><h1>操作未完成</h1><p role="alert">%s</p><div class="actions"><a href="%s">返回重试</a>`, adminHeader, html.EscapeString(msg), html.EscapeString(back))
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
		if err := a.srv.db.QueryRowContext(r.Context(), "SELECT name FROM users WHERE id=? AND id!='admin' AND disabled=0", target).Scan(&label); err != nil {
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
	fmt.Fprintf(w, `%s<main><section><h1>确认%s？</h1><p class="target"><bdi>%s</bdi></p><p>%s</p><div class="actions"><a href="%s">取消</a><form method="post" action="/admin/%s">%s%s<input type="hidden" name="%s" value="%s"><button class="danger">确认%s</button></form></div></section></main></body></html>`,
		adminHeader, title, html.EscapeString(label), detail, html.EscapeString(ret), action, adminCSRF(adminSession{csrf: r.PostForm.Get("csrf")}), adminReturnHidden(ret), field, html.EscapeString(target), title)
}

func (a *adminServer) renderLogin(w http.ResponseWriter, msg string) {
	fmt.Fprint(w, adminHeader, `<main class="login"><h1>登录私人云</h1><form method="post" action="/admin/login"><label>管理口令<input type="password" name="password" placeholder="请输入管理口令" autocomplete="current-password" required autofocus></label><button>登录</button></form>`)
	if msg != "" {
		fmt.Fprintf(w, `<p role="alert">%s</p>`, html.EscapeString(msg))
	}
	fmt.Fprint(w, `</main></body></html>`)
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
			fmt.Fprintf(w, `%s<main><section><h1>个人空间备份已校验</h1><p>已保存到服务器数据目录的 %s。请妥善保管，恢复时使用全新目录并重新配对设备。</p><div class="actions">`, adminHeader, html.EscapeString(filepath.Base(path)))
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

func (a *adminServer) renderDashboard(w http.ResponseWriter, sess adminSession) {
	csrf := adminCSRF(sess)
	m := a.metrics()
	fmt.Fprint(w, adminHeader, `<main><header><h1>私人云管理</h1>`)
	adminButton(w, csrf, "logout", "", "", "退出", "")
	fmt.Fprint(w, "</header>")
	if notice, ok := adminFlashes.LoadAndDelete(sess.csrf); ok {
		fmt.Fprintf(w, `<p class="flash" role="status">%s</p>`, html.EscapeString(*notice.(*string)))
	}
	fmt.Fprintf(w, `<div class="status"><details><summary>已运行 %s</summary><p>Server %s · 协议 %s</p><p>Go 堆 %.2f MB · %s</p></details><a href="/admin">刷新状态</a></div>`, time.Duration(m.UptimeSeconds)*time.Second, m.Version, m.Protocol, float64(m.HeapBytes)/1e6, html.EscapeString(m.Resources))
	fmt.Fprintf(w, `<section id="users"><h2>用户与设备</h2><form method="post" action="/admin/users">%s%s<input aria-label="用户名称" placeholder="用户名称" name="name" required maxlength="48"><button class="primary">创建用户</button></form>`, csrf, adminReturnHidden("/admin#users"))
	adminButton(w, csrf, "register-invite", "id", "", "邀请新用户", "/admin#users")
	users, err := a.srv.Users()
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取用户列表</p>`)
	}
	for _, u := range users {
		fmt.Fprintf(w, `<article><div class="actions"><b><bdi>%s</bdi></b> `, html.EscapeString(u.Name))
		if u.Admin {
			fmt.Fprint(w, "管理员")
		}
		if u.Disabled {
			fmt.Fprint(w, " · 已禁用")
			adminButton(w, csrf, "enable", "id", u.ID, "恢复使用", "/admin#users")
		} else {
			adminButton(w, csrf, "invite", "id", u.ID, "邀请配对", "/admin#users")
			if !u.Admin {
				adminButton(w, csrf, "disable", "id", u.ID, "禁用", "/admin#users")
			}
		}
		fmt.Fprint(w, "</div>")
		a.userSyncSummary(w, u.ID)
		if used, quota, e := a.srv.UserStorage(u.ID); e == nil {
			if quota > 0 && used >= quota {
				fmt.Fprint(w, `<p role="alert">已达到容量上限，新增同步数据可能无法保存。请检查容量设置。</p>`)
			}
			limit := quotaMB(quota)
			fmt.Fprintf(w, `<details><summary>容量与备份 · 已用 %.2f MB</summary><p>当前上限 %s MB，0 表示不限。</p>
 <div class="actions"><form method="post" action="/admin/quota">%s%s<input type="hidden" name="id" value="%s"><label>新上限（MB）<input type="number" min="0" step="0.000001" required name="mb" value="%s"></label><button class="primary">应用上限</button></form>`, float64(used)/1e6, limit, csrf, adminReturnHidden("/admin#users"), html.EscapeString(u.ID), limit)
			adminButton(w, csrf, "space", "id", u.ID, "备份个人空间", "/admin#users")
			fmt.Fprint(w, "</div></details>")
		} else {
			fmt.Fprint(w, `<p role="alert">暂时无法读取容量，请刷新重试。</p>`)
		}
		devices, e := a.srv.UserDevices(u.ID)
		if e != nil {
			fmt.Fprint(w, `<p role="alert">暂时无法读取设备，请刷新重试。</p>`)
		} else if len(devices) == 0 {
			fmt.Fprint(w, "<p>尚未添加设备</p>")
		} else if u.Disabled {
			fmt.Fprintf(w, "<p>已绑定设备 %d 台 · 访问已暂停</p>", len(devices))
		} else {
			fmt.Fprintf(w, "<p>已授权设备 %d 台</p>", len(devices))
		}
		for _, h := range devices {
			label, _ := a.srv.DeviceName(h)
			if label == "" {
				label = "设备"
			}
			fmt.Fprintf(w, `<details><summary><bdi>%s</bdi> · %s</summary>`, html.EscapeString(label), html.EscapeString(h[:min(12, len(h))]))
			adminButton(w, csrf, "revoke", "hash", h, "撤销授权", "/admin#users")
			fmt.Fprint(w, "</details>")
		}
		fmt.Fprint(w, "</article>")
	}
	fmt.Fprintf(w, `</section><section id="packages"><h2>共享音源</h2><p>所有授权设备可访问，请勿上传个人凭据。</p><form method="post" action="/admin/packages/upload" enctype="multipart/form-data">%s%s<input aria-label="签名音源包" type="file" name="pack" accept=".cloudysource" required><button class="primary">上传签名包</button></form>`, csrf, adminReturnHidden("/admin#packages"))
	pkgs, err := a.srv.listValidPackageIDs()
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取音源包</p>`)
	} else if len(pkgs) == 0 {
		fmt.Fprint(w, "<p>暂无共享音源</p>")
	}
	for _, id := range pkgs {
		fmt.Fprintf(w, `<details><summary>%s</summary>`, html.EscapeString(id))
		adminButton(w, csrf, "packages/delete", "id", id, "移除", "/admin#packages")
		fmt.Fprint(w, "</details>")
	}
	fmt.Fprint(w, `</section><section id="backups"><h2>备份快照</h2>`)
	adminButton(w, csrf, "backup", "", "", "立即备份", "/admin#backups")
	backups, err := a.adminSnapshots()
	if err != nil {
		fmt.Fprint(w, `<p role="alert">无法读取备份列表</p>`)
	} else {
		renderSnapshots(w, csrf, backups, 1, "/admin#backups")
	}
	fmt.Fprint(w, `</section></main></body></html>`)
}
