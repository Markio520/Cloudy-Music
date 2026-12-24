//go:build !android

package privatecloud

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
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
	adminUsersPrefix  = "/admin/users/"
	adminMemberPrefix = "/admin/members/"
	usersPerPage      = 20
)

// Older forms and admin.go name sections by the former dashboard anchors.
var adminSections = map[string]string{
	"/admin#users":     "/admin/members",
	"/admin#approvals": "/admin/approvals",
	"/admin#defaults":  "/admin/defaults",
	"/admin#packages":  "/admin/sources",
	"/admin#backups":   "/admin/backups",
}

// safeAdminReturn strictly restricts return links and redirects to the known
// management pages, member pages and positive paginated history pages.
func safeAdminReturn(raw string) string {
	raw = strings.TrimSpace(raw)
	if path, ok := adminSections[raw]; ok {
		return path
	}
	switch raw {
	case "/admin", adminSecurityPath, "/admin/members", "/admin/approvals", "/admin/defaults", "/admin/sources", "/admin/backups":
		return raw
	}
	if id, ok := strings.CutPrefix(raw, adminMemberPrefix); ok && validMemberID(id) {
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

func validMemberID(id string) bool { return id == "admin" || validID(id) }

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

// Destructive actions post to a confirmation step first, shown over the page
// they came from. The final POST goes through the same session, origin and CSRF
// checks as the first one.
func (a *adminServer) reviewAction(w http.ResponseWriter, r *http.Request) {
	action := r.PostForm.Get("action")
	field, target := "id", r.PostForm.Get("id")
	defaultRet := "/admin"
	switch action {
	case "disable", "revoke":
		defaultRet = "/admin/members"
	case "packages/delete":
		defaultRet = "/admin/sources"
	}
	ret := adminReturnFor(r, defaultRet)
	var title, detail, label string
	switch action {
	case "disable":
		detail, label = "设备将暂停访问，未用的邀请失效。数据保留。", "停用"
		var name string
		a.srv.dbRW.RLock()
		err := a.srv.db.QueryRowContext(r.Context(), "SELECT COALESCE(NULLIF(up.nickname,''), u.name) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.id!='admin' AND u.disabled=0", target).Scan(&name)
		a.srv.dbRW.RUnlock()
		if err != nil {
			a.actionError(w, r, 400, "该成员不存在、已停用或无法停用。", ret)
			return
		}
		title = "停用" + name + "？"
	case "revoke":
		detail, label = "该设备将无法继续同步，重新使用时需要再次配对。", "移除"
		field, target = "hash", r.PostForm.Get("hash")
		if !validLowerHex64(target) {
			a.actionError(w, r, 400, "设备标识无效", ret)
			return
		}
		name, _ := a.srv.DeviceName(target)
		if name = strings.TrimSpace(name); name == "" {
			name = "未命名设备 " + target[:12]
		}
		title = "移除「" + name + "」？"
	case "packages/delete":
		ids, err := a.srv.listValidPackageIDs()
		if err != nil {
			a.actionError(w, r, 500, "无法读取音源包", ret)
			return
		}
		if !slices.Contains(ids, target) {
			a.actionError(w, r, 404, "音源包不存在", ret)
			return
		}
		detail, label = "服务器将删除此音源包，所有用户都将无法再从这里下载。", "移除"
		title = "移除「" + target + "」？"
	default:
		a.actionError(w, r, 400, "请选择需要确认的操作。", ret)
		return
	}
	csrf := r.PostForm.Get("csrf")
	a.respond(w, csrf, ret, 200, adminDialog("", title, ret, `<p class="sub">`+detail+`</p><div class="acts"><a class="btn" href="`+html.EscapeString(ret)+`">取消</a>`+
		adminPostForm(action, csrf, ret, "", field, target)+`<button class="btn p">`+label+`</button></form></div>`))
}

func (a *adminServer) renderLogin(w http.ResponseWriter, r *http.Request, msg string) {
	v := a.loginView(r, msg)
	alert := ""
	if msg = v.Message; msg != "" {
		// Name the consequence of further wrong attempts next to the error.
		if msg == errBadCredentials.Error() {
			if !v.NeedCode {
				msg = "口令错误"
			}
			msg += "，连续 5 次起锁定，越错越久"
		}
		alert = `<p class="err" role="alert">` + adminIcon("warn") + `<span>` + html.EscapeString(msg) + `</span></p>`
	}
	var b strings.Builder
	b.WriteString(`<form method="post" action="/admin/login">`)
	writeLoginFields(&b, v)
	b.WriteString(alert + `<div class="acts"><button class="btn p">登录</button></div></form>`)
	adminSoloPage(w, "Cloudy Server", b.String())
}

func (a *adminServer) action(w http.ResponseWriter, r *http.Request) {
	id := r.PostForm.Get("id")
	defaultRet := "/admin"
	switch r.URL.Path {
	case "/admin/users", "/admin/disable", "/admin/enable", "/admin/revoke", "/admin/quota", "/admin/space", "/admin/user-policy", "/admin/invite-member", "/admin/reset-password":
		defaultRet = "/admin/members"
	case "/admin/approval/approve", "/admin/approval/reject":
		defaultRet = "/admin/approvals"
	case "/admin/defaults":
		defaultRet = "/admin/defaults"
	case "/admin/packages/delete":
		defaultRet = "/admin/sources"
	case "/admin/backup", "/admin/verify":
		defaultRet = "/admin/backups"
	}
	ret := adminReturnFor(r, defaultRet)
	var err error
	var message string
	switch r.URL.Path {
	case "/admin/review":
		a.reviewAction(w, r)
		return
	case "/admin/sidebar":
		value, age := "1", 365*24*3600
		if r.PostForm.Get("rail") != "1" {
			value, age = "", -1
		}
		http.SetCookie(w, &http.Cookie{Name: adminRailCookie, Value: value, Path: "/admin", Secure: r.TLS != nil, MaxAge: age, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, ret, http.StatusSeeOther)
		return
	case "/admin/search":
		a.searchMembers(w, r)
		return
	case "/admin/users":
		message = "成员已创建"
		_, err = a.srv.CreateUser(strings.TrimSpace(r.PostForm.Get("name")))
	case "/admin/disable", "/admin/enable":
		message = "已恢复使用"
		if r.URL.Path == "/admin/disable" {
			message = "成员已停用"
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
			a.actionError(w, r, 400, "设备上限须为 0（不限）到 1000 之间的整数。", ret)
			return
		}
		mode := strings.TrimSpace(r.PostForm.Get("approval_mode"))
		if !validApprovalMode(mode) {
			a.actionError(w, r, 400, "请选择有效的新设备审批方式。", ret)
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
			a.actionError(w, r, 400, "默认设备上限须为 0（不限）到 1000 之间的整数。", ret)
			return
		}
		mode := strings.TrimSpace(r.PostForm.Get("default_approval_mode"))
		if !validApprovalMode(mode) {
			a.actionError(w, r, 400, "请选择有效的默认审批方式。", ret)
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
			a.actionError(w, r, 400, "缺少审批请求标识", ret)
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
			a.actionError(w, r, 400, "设备标识无效", ret)
			return
		}
		message = "设备授权已撤销"
		err = a.srv.Revoke(hash)
	case "/admin/quota":
		limit, ok := parseQuotaMB(r.PostForm.Get("mb"))
		if !ok {
			a.actionError(w, r, 400, "请输入非负容量（MB），最多保留六位小数。", ret)
			return
		}
		message = "容量上限已更新"
		err = a.srv.SetUserQuota(id, limit)
	case "/admin/space":
		var path string
		path, err = a.srv.BackupUser(id)
		if err == nil {
			a.respond(w, r.PostForm.Get("csrf"), ret, 200, adminDialog("", "个人空间备份已校验", ret,
				`<p class="sub">已保存到服务器数据目录的 `+html.EscapeString(filepath.Base(path))+`。请妥善保管，恢复时使用全新目录并重新配对设备。</p><div class="acts"><a class="btn p" href="`+html.EscapeString(ret)+`">完成</a></div>`))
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
			a.actionError(w, r, 404, "音源包不存在", ret)
			return
		}
		message = "已移除共享音源包"
		err = os.Remove(filepath.Join(a.srv.PackageDir(), id+".cloudysource"))
		if err == nil {
			a.srv.invalidatePkgCache()
		}
	default:
		a.actionError(w, r, 404, "找不到该管理操作。", ret)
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
		a.actionError(w, r, 400, strings.ReplaceAll(err.Error(), a.srv.dir, "数据目录"), ret)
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
	out, err := a.queryAdminUsers("ORDER BY u.rowid LIMIT ? OFFSET ?", usersPerPage, offset)
	return out, total, err
}

// queryAdminUsers loads member rows with their devices. The caller holds dbRW;
// tail is a constant WHERE/ORDER clause and args bind its placeholders.
func (a *adminServer) queryAdminUsers(tail string, args ...any) ([]adminUserRow, error) {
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
`+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]adminUserRow, 0, usersPerPage)
	idxByID := make(map[string]int, usersPerPage)
	for rows.Next() {
		var r adminUserRow
		var hasPwd, allowSelfRem, allowPwd int
		if err := rows.Scan(&r.ID, &r.Name, &r.Library, &r.Disabled,
			&r.Nickname, &r.Username, &hasPwd, &r.JoinedAt, &r.DeviceLimit, &r.ApprovalMode, &allowSelfRem, &allowPwd,
			&r.Used, &r.Quota, &r.LibraryRev, &r.OrderRev, &r.ExtraRev, &r.HasProfile); err != nil {
			return nil, err
		}
		r.Admin = r.ID == "admin"
		r.HasPassword = hasPwd != 0
		r.AllowSelfRemove = allowSelfRem != 0
		r.AllowPassword = allowPwd != 0
		idxByID[r.ID] = len(out)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	placeholders := strings.Repeat("?,", len(out))
	placeholders = placeholders[:len(placeholders)-1]
	ids := make([]any, len(out))
	for i, u := range out {
		ids[i] = u.ID
	}
	drows, err := a.srv.db.Query(`SELECT d.owner, d.token_hash, COALESCE(n.name, ''), COALESCE(m.platform, ''), COALESCE(m.last_seen_at, 0)
FROM devices d
LEFT JOIN device_names n ON n.hash = d.token_hash
LEFT JOIN device_meta m ON m.hash = d.token_hash
WHERE d.owner IN (`+placeholders+`)
ORDER BY d.rowid`, ids...)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	now := time.Now().Unix()
	for drows.Next() {
		var owner, hash, name, platform string
		var lastSeen int64
		if err := drows.Scan(&owner, &hash, &name, &platform, &lastSeen); err != nil {
			return nil, err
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
	return out, drows.Err()
}
