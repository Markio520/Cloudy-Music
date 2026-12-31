//go:build !android

package privatecloud

import (
	"context"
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
	"unicode/utf8"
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
	adminSourcePrefix = "/admin/sources/"
	adminSearchPath   = "/admin/search"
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

// adminSection is the page an action belongs to: where it returns without a
// valid return address, and where its own address leads when opened directly.
func adminSection(path string) string {
	switch path {
	case "/admin/users", "/admin/delete-member", "/admin/disable", "/admin/enable", "/admin/revoke", "/admin/rename-device", "/admin/quota", "/admin/space", "/admin/user-policy", "/admin/invite", "/admin/register-invite", "/admin/invite-member", "/admin/reset-password":
		return "/admin/members"
	case "/admin/approval/approve", "/admin/approval/reject":
		return "/admin/approvals"
	case "/admin/defaults":
		return "/admin/defaults"
	case "/admin/packages/upload", "/admin/packages/delete":
		return "/admin/sources"
	case "/admin/backup", "/admin/verify":
		return "/admin/backups"
	case "/admin/security/totp/begin", "/admin/security/totp/confirm", "/admin/security/totp/disable", "/admin/security/trusted/delete", "/admin/security/trusted/clear":
		return adminSecurityPath
	case "/admin/login", "/admin/logout", "/admin/review", "/admin/sidebar", "/admin/security/warning/dismiss":
		return "/admin"
	}
	return ""
}

// safeAdminReturn strictly restricts return links and redirects to the known
// management pages, member pages and positive paginated history pages.
func safeAdminReturn(raw string) string {
	raw = strings.TrimSpace(raw)
	if path, ok := adminSections[raw]; ok {
		return path
	}
	switch raw {
	case "/admin", adminSecurityPath, "/admin/members", adminSearchPath, "/admin/approvals", "/admin/defaults", "/admin/sources", "/admin/backups":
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
	if ret == "" {
		return ""
	}
	return `<input type="hidden" name="return" value="` + html.EscapeString(safeAdminReturn(ret)) + `">`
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

// maxQuotaMB is the largest limit parseQuotaMB accepts.
const maxQuotaMB = 104_857_600 // 100 TB, only to catch a slip of the keyboard

// quotaError explains why parseQuotaMB refused s.
func quotaError(s string) string {
	whole, _, _ := strings.Cut(strings.TrimSpace(s), ".")
	n, err := strconv.ParseUint(whole, 10, 64)
	if errors.Is(err, strconv.ErrRange) || err == nil && n >= maxQuotaMB {
		return fmt.Sprintf("上限最大为 %d MB（100 TB）；不限制请填 0。", maxQuotaMB)
	}
	return "请输入非负容量（MB），最多保留六位小数。"
}

func parseQuotaMB(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	whole, fraction, dot := strings.Cut(s, ".")
	if len(fraction) > 6 || dot && fraction == "" {
		return 0, false
	}
	mb, err := strconv.ParseUint(whole, 10, 64)
	if err != nil || mb > maxQuotaMB {
		return 0, false
	}
	remainder, err := strconv.ParseUint(fraction+strings.Repeat("0", 6-len(fraction)), 10, 20)
	if err != nil || mb == maxQuotaMB && remainder > 0 {
		return 0, false
	}
	return int64(mb)*1_000_000 + int64(remainder), true
}

// Confirmation pages for destructive actions have an address of their own and
// only show the question, so that going back or reloading is harmless. The POST
// behind the button goes through the session, origin and CSRF checks.
func disablePath(id string) string { return adminMemberPrefix + id + "/disable" }

func revokePath(id, hash string) string { return adminMemberPrefix + id + "/remove/" + hash }

func renameDevicePath(id, hash string) string { return adminMemberPrefix + id + "/rename/" + hash }

func removeSourcePath(id string) string { return adminSourcePrefix + id + "/remove" }

// confirmPath splits the address of a confirmation page into the action, its
// member owner (when scoped to a member), target and the page it is shown over.
func confirmPath(path string) (action, owner, target, ret string) {
	if rest, ok := strings.CutPrefix(path, adminSourcePrefix); ok {
		if id, ok := strings.CutSuffix(rest, "/remove"); ok {
			return "packages/delete", "", id, "/admin/sources"
		}
	}
	rest, _ := strings.CutPrefix(path, adminMemberPrefix)
	id, rest, _ := strings.Cut(rest, "/")
	if !validMemberID(id) {
		return "", "", "", ""
	}
	if rest == "disable" || rest == "delete-member" {
		return rest, id, id, adminMemberPrefix + id
	}
	if hash, ok := strings.CutPrefix(rest, "remove/"); ok {
		return "revoke", id, hash, adminMemberPrefix + id
	}
	if hash, ok := strings.CutPrefix(rest, "rename/"); ok {
		return "rename-device", id, hash, adminMemberPrefix + id
	}
	return "", "", "", ""
}

func (a *adminServer) serveConfirm(w http.ResponseWriter, r *http.Request, csrf, action, owner, target, ret string) {
	dialog, status, _ := a.confirmDialog(r, csrf, action, owner, target, ret)
	if status != 200 {
		// Already done, or gone since: show where it was.
		http.Redirect(w, r, ret, http.StatusSeeOther)
		return
	}
	a.respond(w, csrf, ret, 200, dialog)
}

// reviewAction is the same step for forms that post to it.
func (a *adminServer) reviewAction(w http.ResponseWriter, r *http.Request) {
	action, owner, target := r.PostForm.Get("action"), strings.TrimSpace(r.PostForm.Get("id")), r.PostForm.Get("id")
	if action == "revoke" || action == "rename-device" {
		target = r.PostForm.Get("hash")
	}
	defaultRet := adminSection("/admin/" + action)
	if defaultRet == "" {
		defaultRet = "/admin"
	}
	ret, csrf := adminReturnFor(r, defaultRet), r.PostForm.Get("csrf")
	dialog, status, msg := a.confirmDialog(r, csrf, action, owner, target, ret)
	if status != 200 {
		a.actionError(w, r, status, msg, ret)
		return
	}
	a.respond(w, csrf, ret, 200, dialog)
}

// confirmDialog asks before action; without a valid target it returns the
// status and message to answer with instead.
func (a *adminServer) confirmDialog(r *http.Request, csrf, action, owner, target, ret string) (dialog string, status int, msg string) {
	field := "id"
	switch action {
	case "delete-member":
		name, err := a.deletableName(r.Context(), target)
		if err != nil {
			return "", 400, "无法删除该成员。"
		}
		return deleteMemberDialog(csrf, ret, target, name, ""), 200, ""
	case "rename-device":
		if !validLowerHex64(target) {
			return "", 400, "设备标识无效"
		}
		if owner != "" && !validMemberID(owner) {
			return "", 400, "成员标识无效"
		}
		var devOwner, ownerName, name string
		a.srv.dbRW.RLock()
		var err error
		if owner != "" {
			err = a.srv.db.QueryRowContext(r.Context(), `SELECT d.owner, COALESCE(NULLIF(up.nickname,''), u.name), COALESCE(n.name,'')
FROM devices d JOIN users u ON u.id=d.owner LEFT JOIN user_policies up ON up.owner=u.id
LEFT JOIN device_names n ON n.hash=d.token_hash WHERE d.token_hash=? AND d.owner=?`, target, owner).Scan(&devOwner, &ownerName, &name)
		} else {
			err = a.srv.db.QueryRowContext(r.Context(), `SELECT d.owner, COALESCE(NULLIF(up.nickname,''), u.name), COALESCE(n.name,'')
FROM devices d JOIN users u ON u.id=d.owner LEFT JOIN user_policies up ON up.owner=u.id
LEFT JOIN device_names n ON n.hash=d.token_hash WHERE d.token_hash=?`, target).Scan(&devOwner, &ownerName, &name)
		}
		a.srv.dbRW.RUnlock()
		if err != nil {
			return "", 404, "该设备不存在或已移除。"
		}
		trimmed := strings.TrimSpace(name)
		return renameDeviceDialog(csrf, ret, devOwner, target, ownerName, trimmed, trimmed, ""), 200, ""
	}
	var icon, title, sub, label string
	var facts []fact
	switch action {
	case "disable":
		icon, label = "lock", "停用"
		facts = []fact{{"phone", "设备将暂停访问，未用的邀请失效"}, {"box", "数据保留"}}
		var name string
		a.srv.dbRW.RLock()
		err := a.srv.db.QueryRowContext(r.Context(), "SELECT COALESCE(NULLIF(up.nickname,''), u.name) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.id!='admin' AND u.disabled=0", target).Scan(&name)
		a.srv.dbRW.RUnlock()
		if err != nil {
			return "", 400, "该成员不存在、已停用或无法停用。"
		}
		title = "停用" + name + "？"
	case "revoke":
		field, label = "hash", "移除"
		if !validLowerHex64(target) {
			return "", 400, "设备标识无效"
		}
		var owner, name, platform string
		var seen int64
		a.srv.dbRW.RLock()
		err := a.srv.db.QueryRowContext(r.Context(), `SELECT COALESCE(NULLIF(up.nickname,''), u.name), COALESCE(n.name,''), COALESCE(m.platform,''), COALESCE(m.last_seen_at,0)
FROM devices d JOIN users u ON u.id=d.owner LEFT JOIN user_policies up ON up.owner=u.id
LEFT JOIN device_names n ON n.hash=d.token_hash LEFT JOIN device_meta m ON m.hash=d.token_hash WHERE d.token_hash=?`, target).Scan(&owner, &name, &platform, &seen)
		a.srv.dbRW.RUnlock()
		if err != nil {
			return "", 404, "该设备不存在或已移除。"
		}
		if name = strings.TrimSpace(name); name == "" {
			name = "未命名设备 " + target[:12]
		}
		title = "移除「" + name + "」？"
		parts := []string{owner}
		if platform != "" {
			parts = append(parts, platformLabel(platform))
		}
		if seen > 0 {
			parts = append(parts, relativeTime(seen)+"在线")
		}
		icon, sub = "pc", `<bdi>`+html.EscapeString(strings.Join(parts, " · "))+`</bdi>`
		if strings.EqualFold(platform, "android") || strings.EqualFold(platform, "ios") {
			icon = "phone"
		}
		facts = []fact{{"refresh", "该设备将无法继续同步，重新使用时需要再次配对"}}
	case "packages/delete":
		ids, err := a.srv.listValidPackageIDs()
		if err != nil {
			return "", 500, "无法读取音源包"
		}
		if !slices.Contains(ids, target) {
			return "", 404, "音源包不存在"
		}
		icon, label = "wave", "移除"
		facts = []fact{{"wave", "服务器将删除此音源包，全部成员都将无法再从这里下载"}}
		title = "移除「" + target + "」？"
	default:
		return "", 400, "请选择需要确认的操作。"
	}
	return askDialog("", icon, title, ret, sub, facts, `<div class="acts"><a class="btn" href="`+html.EscapeString(ret)+`">取消</a>`+
		adminPostForm(action, csrf, ret, "", field, target)+`<button class="btn p">`+label+`</button></form></div>`), 200, ""
}

// deletableName is the name that has to be typed to delete member id.
func (a *adminServer) deletableName(ctx context.Context, id string) (name string, err error) {
	a.srv.dbRW.RLock()
	defer a.srv.dbRW.RUnlock()
	err = a.srv.db.QueryRowContext(ctx, "SELECT COALESCE(NULLIF(up.nickname,''),u.name) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.id!='admin'", id).Scan(&name)
	return name, err
}

// deleteMemberDialog asks for the member's name. After a wrong one it comes back
// with the name it expects.
func deleteMemberDialog(csrf, ret, id, name, typed string) string {
	title, block := "删除成员「"+name+"」？", ""
	if utf8.RuneCountInString(name) > 12 {
		// The name has to be read in full to be typed, so it gets its own block.
		title, block = "删除成员？", `<p class="fullname"><bdi>`+html.EscapeString(name)+`</bdi></p>`
	}
	invalid, msg := "", ""
	if typed != "" {
		invalid, msg = ` aria-invalid="true"`, "昵称不匹配，请输入「"+strings.TrimSpace(name)+"」"
	}
	back := html.EscapeString(ret)
	return askDialog("", "x", title, ret, "", []fact{{"x", "撤销所有设备授权并删除云端数据，无法撤销"}, {"box", "保留设备上的本地音乐和已有备份"}, {"lock", "只需暂停访问时，请选择停用"}},
		block+adminPostForm("delete-member", csrf, "/admin/members", "", "id", id)+
			`<label class="field"><span>输入成员昵称以确认</span><input class="input" name="confirmation" value="`+html.EscapeString(typed)+`" autocomplete="off" maxlength="48" required autofocus`+invalid+`></label>`+fieldError(msg)+
			`<div class="acts"><a class="btn" href="`+back+`">取消</a><button class="btn p">删除成员</button></div></form>`)
}

func renameDeviceDialog(csrf, ret, owner, hash, ownerName, currentName, draftName, errMsg string) string {
	invalid := ""
	if errMsg != "" {
		invalid = ` aria-invalid="true"`
	}
	displayName := strings.TrimSpace(currentName)
	if displayName == "" && len(hash) >= 12 {
		displayName = "未命名设备 " + hash[:12]
	}
	var parts []string
	if ownerName = strings.TrimSpace(ownerName); ownerName != "" {
		parts = append(parts, ownerName)
	}
	if displayName != "" {
		parts = append(parts, displayName)
	}
	sub := ""
	if len(parts) > 0 {
		sub = `<p class="sub"><bdi>` + html.EscapeString(strings.Join(parts, " · ")) + `</bdi></p>`
	}
	back := html.EscapeString(ret)
	return adminDialog("", "重命名设备", ret,
		sub+adminPostForm("rename-device", csrf, ret, "", "id", owner, "hash", hash)+
			`<label class="field"><span>设备名称</span><input class="input" name="name" value="`+html.EscapeString(draftName)+`" placeholder="例如：客厅电脑、我的手机" autocomplete="off" maxlength="48" required autofocus`+invalid+`></label>`+fieldError(errMsg)+
			`<div class="acts"><a class="btn" href="`+back+`">取消</a><button class="btn p">保存</button></div></form>`)
}

const maxAdminSubmitted = 256

// firstSubmit takes the number of a one-time form. Forms without one are not
// limited. A number is given back with forgetSubmit when the action failed.
func (a *adminServer) firstSubmit(r *http.Request) bool {
	once := r.PostForm.Get("once")
	if once == "" {
		return true
	}
	if !validID(once) {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, until := range a.submitted {
		if now.After(until) {
			delete(a.submitted, k)
		}
	}
	if _, used := a.submitted[once]; used {
		return false
	}
	if len(a.submitted) >= maxAdminSubmitted {
		var oldestKey string
		var oldestTime time.Time
		for k, until := range a.submitted {
			if oldestKey == "" || until.Before(oldestTime) {
				oldestKey, oldestTime = k, until
			}
		}
		if oldestKey != "" {
			delete(a.submitted, oldestKey)
		}
	}
	if a.submitted == nil {
		a.submitted = make(map[string]time.Time)
	}
	// Longer than a session lasts: the form cannot be sent again after that.
	a.submitted[once] = now.Add(time.Hour)
	return true
}

func (a *adminServer) forgetSubmit(r *http.Request) {
	a.mu.Lock()
	delete(a.submitted, r.PostForm.Get("once"))
	a.mu.Unlock()
}

// repeated answers a reloaded result page.
func (a *adminServer) repeated(w http.ResponseWriter, r *http.Request, msg, ret string) {
	a.respond(w, r.PostForm.Get("csrf"), ret, http.StatusConflict, adminDialog("", "没有重复执行", ret,
		`<p class="sub">`+msg+`</p><div class="acts"><a class="btn p" href="`+html.EscapeString(ret)+`">完成</a></div>`))
}

const codeRepeated = "这个页面被刷新或重复提交，没有生成新码。之前的码在有效期内仍可用；需要新码请重新操作。"

func (a *adminServer) renderLogin(w http.ResponseWriter, r *http.Request, msg string) {
	v := a.loginView(r, msg)
	alert := ""
	if msg = v.Message; msg != "" {
		// Name the consequence of further wrong attempts next to the error.
		if msg == errBadCredentials.Error() {
			if !v.NeedCode {
				msg = "密码错误"
			}
			msg += "，连续 5 次起锁定，越错越久"
		}
		alert = fieldError(msg)
	}
	// Go back to where the visitor was, not always to the overview.
	ret := r.PostForm.Get("return")
	if ret == "" {
		if ret = adminSection(r.URL.Path); ret == "" {
			ret = r.URL.Path
			if _, _, _, over := confirmPath(ret); over != "" {
				ret = over
			}
		}
	}
	var b strings.Builder
	b.WriteString(`<form method="post" action="/admin/login">`)
	if ret = safeAdminReturn(ret); ret != "/admin" {
		b.WriteString(adminReturnHidden(ret))
	}
	writeLoginFields(&b, v)
	b.WriteString(alert + `<div class="acts"><button class="btn p">登录</button></div></form>`)
	adminSoloPage(w, "Cloudy Server", b.String())
}

func (a *adminServer) action(w http.ResponseWriter, r *http.Request) {
	id := r.PostForm.Get("id")
	defaultRet := adminSection(r.URL.Path)
	if defaultRet == "" {
		defaultRet = "/admin"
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
		if _, err = a.srv.CreateUser(strings.TrimSpace(r.PostForm.Get("name"))); err != nil {
			csrf := r.PostForm.Get("csrf")
			a.respond(w, csrf, ret, 400, createDialog(csrf, "", ret, r.PostForm.Get("name"), a.publicError(err)))
			return
		}
	case "/admin/delete-member":
		if len(r.PostForm["id"]) != 1 || len(r.PostForm["confirmation"]) != 1 {
			a.actionError(w, r, 400, "请核对成员昵称", "/admin/members")
			return
		}
		message = "成员及其云端数据已删除"
		typed := r.PostForm.Get("confirmation")
		if err = a.srv.DeleteUser(id, typed); errors.Is(err, errNicknameMismatch) {
			if name, e := a.deletableName(r.Context(), id); e == nil {
				csrf := r.PostForm.Get("csrf")
				back := adminMemberPrefix + id
				a.respond(w, csrf, back, 400, deleteMemberDialog(csrf, back, id, name, typed))
				return
			}
		}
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
		now := UserPolicy{
			DeviceLimit:     limit,
			ApprovalMode:    mode,
			AllowSelfRemove: parseFormBool(r.PostForm.Get("allow_self_remove")),
			AllowPassword:   parseFormBool(r.PostForm.Get("allow_password")),
		}
		if was, ok := parsePolicyWas(r.PostForm.Get("was")); ok {
			err = a.srv.ChangeUserPolicy(id, was, now, true)
		} else {
			err = a.srv.SetUserPolicy(id, now)
		}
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
		message = "已保存新成员默认规则（不影响已有成员）"
		now := ServerDefaults{
			PublicRegistration:     parseFormBool(r.PostForm.Get("public_registration")),
			DefaultDeviceLimit:     limit,
			DefaultApprovalMode:    mode,
			DefaultAllowSelfRemove: parseFormBool(r.PostForm.Get("default_allow_self_remove")),
			DefaultAllowPassword:   parseFormBool(r.PostForm.Get("default_allow_password")),
		}
		if was, ok := parsePolicyWas(r.PostForm.Get("was")); ok {
			err = a.srv.ChangeServerDefaults(ServerDefaults{false, was.DeviceLimit, was.ApprovalMode, was.AllowSelfRemove, was.AllowPassword}, now, true)
		} else {
			err = a.srv.SetServerDefaults(now)
		}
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
	case "/admin/rename-device":
		hash := r.PostForm.Get("hash")
		if !validLowerHex64(hash) {
			a.actionError(w, r, 400, "设备标识无效", ret)
			return
		}
		owner := strings.TrimSpace(id)
		if owner == "" {
			if memberID, ok := strings.CutPrefix(ret, adminMemberPrefix); ok && validMemberID(memberID) {
				owner = memberID
			}
		}
		if !validMemberID(owner) {
			a.actionError(w, r, 400, "成员标识无效", ret)
			return
		}
		var ownerName, currentName string
		a.srv.dbRW.RLock()
		ownerErr := a.srv.db.QueryRowContext(r.Context(), `SELECT COALESCE(NULLIF(up.nickname,''), u.name), COALESCE(n.name,'')
FROM devices d JOIN users u ON u.id=d.owner LEFT JOIN user_policies up ON up.owner=u.id
LEFT JOIN device_names n ON n.hash=d.token_hash WHERE d.token_hash=? AND d.owner=?`, hash, owner).Scan(&ownerName, &currentName)
		a.srv.dbRW.RUnlock()
		if ownerErr != nil {
			a.actionError(w, r, 404, "该设备不存在或已移除。", ret)
			return
		}
		name := strings.TrimSpace(r.PostForm.Get("name"))
		if name == "" || !validDeviceName(name) {
			csrf := r.PostForm.Get("csrf")
			a.respond(w, csrf, ret, 400, renameDeviceDialog(csrf, ret, owner, hash, ownerName, strings.TrimSpace(currentName), name, "设备名称需为 1 到 48 个字符"))
			return
		}
		message = "设备名称已更新"
		err = a.srv.RenameDeviceBy(owner, hash, name, "admin-web")
	case "/admin/quota":
		limit, ok := parseQuotaMB(r.PostForm.Get("mb"))
		if !ok {
			csrf, mb := r.PostForm.Get("csrf"), r.PostForm.Get("mb")
			a.respond(w, csrf, ret, 400, quotaDialog(csrf, "", ret, id, mb, quotaError(mb)))
			return
		}
		message = "存储上限已更新"
		err = a.srv.SetUserQuota(id, limit)
	case "/admin/space":
		if !a.firstSubmit(r) {
			a.repeated(w, r, "这个页面被刷新或重复提交，没有再次备份。之前的备份已保存。", ret)
			return
		}
		var path string
		if path, err = a.srv.BackupUser(id); err != nil {
			a.forgetSubmit(r)
		} else {
			a.respond(w, r.PostForm.Get("csrf"), ret, 200, adminDialog("", "个人空间备份已校验", ret,
				`<div class="card kv"><div class="row"><span>文件</span><b>`+html.EscapeString(filepath.Base(path))+`</b></div><div class="row"><span>位置</span><b>服务器数据目录</b></div></div><p class="sub">请妥善保管，恢复时使用全新目录并重新配对设备。</p><div class="acts"><a class="btn p" href="`+html.EscapeString(ret)+`">完成</a></div>`))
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
	if errors.Is(err, ErrPolicyChanged) {
		a.actionError(w, r, http.StatusConflict, err.Error(), ret)
		return
	}
	if err != nil {
		a.actionError(w, r, 400, a.publicError(err), ret)
		return
	}
	adminSuccess(w, r, message, defaultRet)
}

// publicError is the cause without the server's filesystem layout.
func (a *adminServer) publicError(err error) string {
	if isDiskFull(err) {
		return ErrorText(err)
	}
	var pathErr *os.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &pathErr):
		err = pathErr.Err
	case errors.As(err, &linkErr):
		err = linkErr.Err
	}
	return strings.ReplaceAll(err.Error(), a.srv.dir, "数据目录")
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
