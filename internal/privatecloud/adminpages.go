//go:build !android

package privatecloud

import (
	"database/sql"
	"errors"
	"fmt"
	"html"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// adminView is the content of one management page. Dialogs that belong to the
// page travel with it so a server response can be shown on top.
type adminView struct{ nav, content, dialogs string }

type adminViewError struct {
	status int
	msg    string
	ret    string
}

// view builds the page at path, which is also used to redraw the page behind a
// confirmation, result or error.
func (a *adminServer) view(path, csrf string) (adminView, *adminViewError) {
	switch path {
	case "/admin":
		return a.overviewView(csrf)
	case "/admin/members":
		return a.membersView(csrf, 1)
	case "/admin/approvals":
		return a.approvalsView(csrf), nil
	case "/admin/defaults":
		return a.defaultsView(csrf), nil
	case "/admin/sources":
		return a.sourcesView(csrf), nil
	case "/admin/backups":
		return a.backupsView(csrf, 0)
	}
	if id, ok := strings.CutPrefix(path, adminMemberPrefix); ok {
		return a.memberView(csrf, id)
	}
	for _, p := range []struct {
		prefix, missing, ret string
		view                 func(string, int) (adminView, *adminViewError)
	}{
		{adminUsersPrefix, "找不到该用户页。", "/admin/members", a.membersView},
		{adminBackupPrefix, "找不到该备份页。", "/admin/backups", a.backupsView},
	} {
		if raw, ok := strings.CutPrefix(path, p.prefix); ok {
			page, err := strconv.Atoi(raw)
			if err != nil || page < 1 || strconv.Itoa(page) != raw {
				return adminView{}, &adminViewError{http.StatusNotFound, p.missing, p.ret}
			}
			return p.view(csrf, page)
		}
	}
	return adminView{}, &adminViewError{http.StatusNotFound, "找不到该页面。", "/admin"}
}

func (a *adminServer) pendingCount() int {
	list, err := a.srv.ListApprovals(ApprovalStatusPending)
	if err != nil {
		return 0
	}
	return len(list)
}

func (a *adminServer) servePage(w http.ResponseWriter, r *http.Request, sess adminSession) {
	if r.URL.RawPath != "" {
		adminError(w, http.StatusNotFound, "找不到该页面。", "/admin")
		return
	}
	var v adminView
	var failed *adminViewError
	if r.URL.Path == adminSecurityPath {
		v, failed = a.securityPage(r, sess.csrf)
	} else {
		v, failed = a.view(r.URL.Path, sess.csrf)
	}
	if failed != nil {
		adminError(w, failed.status, failed.msg, failed.ret)
		return
	}
	overlay := v.dialogs
	if notice, ok := adminFlashes.LoadAndDelete(sess.csrf); ok {
		overlay += adminToast(*notice.(*string), false)
	}
	adminShell(w, sess.csrf, v.nav, a.pendingCount(), v.content, overlay)
}

// respond redraws the page at ret with overlay on top. A page that no longer
// exists falls back to its section.
func (a *adminServer) respond(w http.ResponseWriter, csrf, ret string, status int, overlay string) {
	v, failed := a.view(safeAdminReturn(ret), csrf)
	if failed != nil {
		if v, failed = a.view(failed.ret, csrf); failed != nil {
			v = adminView{nav: "overview"}
		}
	}
	w.WriteHeader(status)
	adminShell(w, csrf, v.nav, a.pendingCount(), v.content, v.dialogs+overlay)
}

// actionError reports a failed form over the page it was submitted from. It is
// only for requests whose session and CSRF token have already been checked.
func (a *adminServer) actionError(w http.ResponseWriter, r *http.Request, status int, msg, ret string) {
	a.respond(w, r.PostForm.Get("csrf"), ret, status, adminToast(msg, true))
}

// --- formatting ---

func trimDecimal(v float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0")
}

func megabytes(n int64) string { return trimDecimal(float64(n) / 1e6) }

func kilobytes(n int64) string {
	kb := float64(n) / 1024
	if kb < 100 {
		return fmt.Sprintf("%.1f KB", kb)
	}
	return fmt.Sprintf("%.0f KB", kb)
}

func relativeTime(unix int64) string {
	switch age := time.Now().Unix() - unix; {
	case age < 60:
		return "刚刚"
	case age < 3600:
		return fmt.Sprintf("%d 分钟前", age/60)
	case age < 86400:
		return fmt.Sprintf("%d 小时前", age/3600)
	default:
		return fmt.Sprintf("%d 天前", age/86400)
	}
}

func calendarDay(t time.Time) string {
	now := time.Now()
	switch t.Format("2006-01-02") {
	case now.Format("2006-01-02"):
		return "今天"
	case now.AddDate(0, 0, -1).Format("2006-01-02"):
		return "昨天"
	}
	return t.Format("2006-01-02")
}

func chevron() string { return adminIconClass("right", "chev") }

func emptyCard(icon, text, extra string) string {
	return `<div class="card"><div class="empty">` + adminIcon(icon) + text + extra + `</div></div>`
}

func pageHead(title, right string) string {
	return `<div class="head"><h1>` + title + `</h1>` + right + `</div>`
}

func pageView(nav, content, dialogs string) adminView {
	return adminView{nav, `<div class="page">` + content + `</div>`, dialogs}
}

func alertCard(msg string) string {
	return `<div class="card"><div class="row bad" role="alert">` + adminIcon("warn") + `<div class="t">` + msg + `</div></div></div>`
}

// --- overview ---

type adminTotals struct {
	members, devices, online int
	used                     int64
}

func (a *adminServer) totals() (t adminTotals, err error) {
	a.srv.dbRW.RLock()
	defer a.srv.dbRW.RUnlock()
	err = a.srv.db.QueryRow(`SELECT (SELECT COUNT(*) FROM users), (SELECT COUNT(*) FROM devices),
 (SELECT COUNT(*) FROM devices d JOIN device_meta m ON m.hash=d.token_hash WHERE m.last_seen_at>0 AND m.last_seen_at>=?),
 (SELECT COALESCE(SUM(used),0) FROM user_storage)`, time.Now().Unix()-deviceOnlineWindowSec).Scan(&t.members, &t.devices, &t.online, &t.used)
	return t, err
}

func (a *adminServer) overviewView(csrf string) (adminView, *adminViewError) {
	m := a.metrics()
	t, err := a.totals()
	members, online, used := "—", "—", "—"
	if err == nil {
		members = strconv.Itoa(t.members)
		online = fmt.Sprintf("%d <small>/ %d</small>", t.online, t.devices)
		used = megabytes(t.used) + " <small>MB</small>"
	}
	lastBackup := "—"
	if list, e := a.adminSnapshots(); e == nil && len(list) > 0 {
		at := list[0].ModifiedAt
		switch day := calendarDay(at); day {
		case "今天":
			lastBackup = at.Format("15:04")
		case "昨天":
			lastBackup = day
		default:
			lastBackup = at.Format("01-02")
		}
	}
	var b strings.Builder
	b.WriteString(pageHead("概览", `<span class="sub"><i class="dot"></i>运行中 `+html.EscapeString(formatUptimeCN(m.UptimeSeconds))+`</span><a class="btn ic" href="/admin" aria-label="刷新">`+adminIcon("refresh")+`</a>`))
	b.WriteString(`<div class="stats">`)
	for _, s := range [][2]string{{"成员", members}, {"在线设备", online}, {"同步数据", used}, {"上次备份", lastBackup}} {
		fmt.Fprintf(&b, `<div class="card stat"><span>%s</span><b>%s</b></div>`, s[0], s[1])
	}
	b.WriteString(`</div>`)
	approvals, err := a.srv.ListApprovals(ApprovalStatusPending)
	switch {
	case err != nil:
		b.WriteString(`<h2>待处理</h2>` + alertCard("无法读取审批请求"))
	case len(approvals) > 0:
		fmt.Fprintf(&b, `<h2>待处理 %d</h2>`, len(approvals))
		b.WriteString(approvalCard(csrf, "/admin", approvals))
	}
	if t.members == 1 && t.devices == 0 {
		b.WriteString(`<h2>开始使用</h2>` + emptyCard("users", "还没有成员", `<div><a class="btn p" href="/admin/members#invite">`+adminIcon("plus")+`邀请成员</a></div>`))
	}
	cpu, disk := splitAdminResources(m.Resources)
	fmt.Fprintf(&b, `<h2>服务</h2><div class="card"><div class="row"><div class="t">版本</div><span class="val">%s · 协议 %s</span></div><div class="row"><div class="t">磁盘可用</div><span class="val">%s</span></div><div class="row"><div class="t">内存 · CPU 时间</div><span class="val">%.2f MB · %s</span></div>`,
		m.Version, m.Protocol, html.EscapeString(disk), float64(m.HeapBytes)/1e6, html.EscapeString(cpu))
	// The bottom tabs have no room for these two.
	b.WriteString(`<a class="row only-m" href="/admin/defaults"><div class="t">默认策略</div>` + chevron() + `</a>` +
		adminAction("logout", csrf, "", "row only-m bad", `<span class="t">退出登录</span>`) + `</div>`)
	return pageView("overview", b.String(), ""), nil
}

// --- approvals ---

func approvalCard(csrf, ret string, list []ApprovalRequest) string {
	var b strings.Builder
	b.WriteString(`<div class="card appr">`)
	for _, ap := range list {
		member := ap.Nickname
		if member == "" {
			member = ap.UserName
		}
		var parts []string
		switch ap.Kind {
		case ApprovalKindDeviceAuth:
			dev := ap.DeviceName
			if dev == "" {
				dev = "未命名设备"
			}
			parts = append(parts, "添加设备「"+dev+"」")
			if ap.Platform != "" {
				parts = append(parts, ap.Platform)
			}
		case ApprovalKindQuotaIncrease:
			parts = append(parts, "设备上限 "+limitNumber(ap.DeviceLimit)+" → "+limitNumber(ap.RequestedLimit))
		default:
			parts = append(parts, ap.Kind)
		}
		if ap.Reason != "" {
			parts = append(parts, "「"+ap.Reason+"」")
		}
		if ap.CreatedAt > 0 {
			parts = append(parts, relativeTime(ap.CreatedAt))
		}
		fmt.Fprintf(&b, `<div class="row">%s<div class="t"><b><bdi>%s</bdi></b><span><bdi>%s</bdi></span></div>%s%s</div>`,
			adminAvatar(ap.Owner, member, false), html.EscapeString(member), html.EscapeString(strings.Join(parts, " · ")),
			adminAction("approval/reject", csrf, ret, "btn s d", "拒绝", "id", ap.ID),
			adminAction("approval/approve", csrf, ret, "btn s p", "允许", "id", ap.ID))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func limitNumber(n int) string {
	if n <= 0 {
		return "不限"
	}
	return strconv.Itoa(n)
}

func (a *adminServer) approvalsView(csrf string) adminView {
	content := pageHead("审批", "")
	list, err := a.srv.ListApprovals(ApprovalStatusPending)
	switch {
	case err != nil:
		content += alertCard("无法读取审批请求")
	case len(list) == 0:
		content += emptyCard("check", "没有待处理请求", "")
	default:
		content += approvalCard(csrf, "/admin/approvals", list)
	}
	return pageView("approvals", content, "")
}

// --- shared form controls ---

func numberPill(name string, value int) string {
	return fmt.Sprintf(`<input class="num" type="number" inputmode="numeric" name="%s" min="0" max="1000" value="%d" aria-label="设备上限（0 为不限）" required>`, name, value)
}

func segmented(name, selected string, options [][2]string) string {
	var b strings.Builder
	b.WriteString(`<div class="seg" role="radiogroup">`)
	for _, o := range options {
		checked := ""
		if o[0] == selected {
			checked = " checked"
		}
		fmt.Fprintf(&b, `<label><input type="radio" name="%s" value="%s"%s><span>%s</span></label>`, name, o[0], checked, o[1])
	}
	b.WriteString(`</div>`)
	return b.String()
}

func switchRow(label, name string, on bool) string {
	checked := ""
	if on {
		checked = " checked"
	}
	return `<label class="row"><span class="t">` + label + `</span><input class="sw" type="checkbox" role="switch" name="` + name + `" value="1"` + checked + `></label>`
}

// policyRows are the four device rules shared by members and the defaults.
func policyRows(limitName string, limit int, modeName, mode, removeName string, remove bool, passwordName string, password bool) string {
	if !validApprovalMode(mode) {
		mode = ApprovalDevice
	}
	return `<div class="row"><div class="t">设备上限<span>0 为不限</span></div>` + numberPill(limitName, limit) + `</div>` +
		`<div class="row stack"><div class="t">新设备审批</div>` + segmented(modeName, mode, [][2]string{{ApprovalDevice, "已授权设备"}, {ApprovalAdmin, "管理员"}, {ApprovalSelf, "成员自主"}}) + `</div>` +
		switchRow("自行移除旧设备", removeName, remove) + switchRow("设置登录密码", passwordName, password)
}

// --- defaults ---

func (a *adminServer) defaultsView(csrf string) adminView {
	content := pageHead("默认策略", "")
	d, err := a.srv.ServerDefaults()
	if err != nil {
		return pageView("defaults", content+alertCard("无法读取默认策略"), "")
	}
	content += adminPostForm("defaults", csrf, "/admin/defaults", "") + `<div class="card">` +
		policyRows("default_device_limit", d.DefaultDeviceLimit, "default_approval_mode", d.DefaultApprovalMode,
			"default_allow_self_remove", d.DefaultAllowSelfRemove, "default_allow_password", d.DefaultAllowPassword) +
		`<div class="row"><div class="t">公开注册</div><span class="val">关闭 · 仅邀请</span></div></div><div class="foot-actions"><span class="sub">仅对新成员生效</span><button class="btn p">保存</button></div></form>`
	return pageView("defaults", content, "")
}

// --- members ---

func displayName(u adminUserRow) string {
	if u.Nickname != "" {
		return u.Nickname
	}
	return u.Name
}

func memberTags(u adminUserRow) string {
	tags := ""
	if u.Admin {
		tags += `<em class="tag">管理员</em>`
	}
	if !u.AllowPassword && !u.HasPassword {
		tags += `<em class="tag">仅配对</em>`
	}
	if u.Disabled {
		tags += `<em class="tag">已停用</em>`
	}
	return tags
}

func lastSeen(devices []adminUserDevice) (at int64) {
	for _, d := range devices {
		at = max(at, d.LastSeenAt)
	}
	return at
}

// presence is the one-line state under a member's name.
func presence(u adminUserRow, short bool) string {
	switch {
	case u.Disabled && short:
		return "已停用"
	case u.Disabled:
		return "访问已暂停"
	case len(u.Devices) == 0 && short:
		return "未添加设备"
	case len(u.Devices) == 0:
		return "尚未添加设备"
	case u.OnlineCount > 0:
		text := fmt.Sprintf("%d 台在线", u.OnlineCount)
		if !short {
			text = `<i class="dot"></i>` + text
		}
		return text
	}
	at := lastSeen(u.Devices)
	switch {
	case at == 0:
		return "离线"
	case short:
		return relativeTime(at)
	}
	return relativeTime(at) + "在线"
}

func usage(used, quota int64) (percent float64, class string) {
	if quota <= 0 {
		return 0, ""
	}
	percent = max(0, float64(used)*100/float64(quota))
	if percent >= 85 {
		class = " w"
	}
	return min(percent, 100), class
}

func memberPager(total, page int) string {
	pages := userPages(total)
	if pages <= 1 {
		return ""
	}
	b := `<nav class="pager" aria-label="用户分页">`
	if page > 1 {
		b += fmt.Sprintf(`<a class="btn s" href="%s%d">上一页</a>`, adminUsersPrefix, page-1)
	}
	b += fmt.Sprintf(`<span>共 %d 位 · 第 %d / %d 页</span>`, total, page, pages)
	if page < pages {
		b += fmt.Sprintf(`<a class="btn s" href="%s%d">下一页</a>`, adminUsersPrefix, page+1)
	}
	return b + `</nav>`
}

// memberRows is the phone member list.
func memberRows(users []adminUserRow) string {
	var b strings.Builder
	b.WriteString(`<div class="card">`)
	for _, u := range users {
		devices := fmt.Sprintf("%d 台", u.DeviceCount)
		devClass := "dev"
		if u.DeviceLimit > 0 {
			devices = fmt.Sprintf("%d / %d 台", u.DeviceCount, u.DeviceLimit)
			if u.DeviceCount > u.DeviceLimit {
				devClass += " warn"
			}
		}
		quota := megabytes(u.Used) + " MB"
		if u.Quota > 0 {
			pct, class := usage(u.Used, u.Quota)
			quota = fmt.Sprintf(`%s / %s MB<div class="bar%s"><i style="width:%.1f%%"></i></div>`, megabytes(u.Used), quotaMB(u.Quota), class, pct)
		}
		fmt.Fprintf(&b, `<a class="row" href="%s%s">%s<div class="t"><b><bdi>%s</bdi>%s</b><span>%s</span></div><div class="%s">%s</div><div class="quota">%s</div>%s</a>`,
			adminMemberPrefix, html.EscapeString(u.ID), adminAvatar(u.ID, displayName(u), u.Disabled), html.EscapeString(displayName(u)), memberTags(u), presence(u, false), devClass, devices, quota, chevron())
	}
	b.WriteString(`</div>`)
	return b.String()
}

// memberPane is the desktop list beside a member's details.
func memberPane(csrf, selected, query string, users []adminUserRow, total, page int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="list only-d"><div class="list-head">成员<a class="btn p ic" href="#invite" aria-label="邀请成员">%s</a></div>`, adminIcon("plus"))
	fmt.Fprintf(&b, `%s%s<input type="search" name="q" value="%s" placeholder="搜索" aria-label="搜索成员" maxlength="48"><button>搜索</button></form>`,
		adminPostForm("search", csrf, "/admin/members", `class="find"`), adminIcon("search"), html.EscapeString(query))
	for _, u := range users {
		on := ""
		if u.ID == selected {
			on = ` on" aria-current="page`
		}
		fmt.Fprintf(&b, `<a class="m%s" href="%s%s">%s<div><b><bdi>%s</bdi></b><span class="sub">%s</span></div></a>`,
			on, adminMemberPrefix, html.EscapeString(u.ID), adminAvatar(u.ID, displayName(u), u.Disabled), html.EscapeString(displayName(u)), presence(u, true))
	}
	if query != "" && len(users) == 0 {
		b.WriteString(`<p class="empty">没有匹配的成员</p>`)
	}
	if query == "" {
		b.WriteString(memberPager(total, page))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func (a *adminServer) inviteDialogs(csrf string) string {
	limit, mode := 2, "password"
	if d, err := a.srv.ServerDefaults(); err == nil {
		limit = d.DefaultDeviceLimit
		if !d.DefaultAllowPassword {
			mode = "pairOnly"
		}
	}
	invite := adminPostForm("invite-member", csrf, "/admin/members", "") +
		`<label class="field"><span>昵称</span><input class="input" type="text" name="nickname" placeholder="可选" maxlength="48"></label>` +
		`<div class="inline"><span>设备上限 <span class="sub">0 为不限</span></span>` + numberPill("device_limit", limit) + `</div>` +
		`<div class="inline">加入方式` + segmented("invite_mode", mode, [][2]string{{"password", "可设密码"}, {"pairOnly", "仅配对"}}) + `</div>` +
		`<div class="acts"><a class="btn" href="#">取消</a><button class="btn p">生成邀请</button></div></form><a class="textbtn" href="#create">只创建账号，稍后配对</a>`
	create := adminPostForm("users", csrf, "/admin/members", "") +
		`<label class="field"><span>名称</span><input class="input" name="name" required pattern=".*\S.*" title="请输入非空名称" maxlength="48"></label>` +
		`<div class="acts"><a class="btn" href="#">取消</a><button class="btn p">创建</button></div></form>`
	return adminDialog("invite", "邀请成员", "#", invite) + adminDialog("create", "只创建账号", "#", create)
}

// memberPage loads the list page holding id (or the given page when id is "").
func (a *adminServer) membersView(csrf string, page int) (adminView, *adminViewError) {
	users, total, err := a.loadAdminUsersPage(page)
	if err != nil {
		return adminView{}, &adminViewError{500, "无法读取用户列表", "/admin"}
	}
	if page > userPages(total) {
		return adminView{}, &adminViewError{http.StatusNotFound, "该用户页不存在。", "/admin/members"}
	}
	ret := "/admin/members"
	if page > 1 {
		ret = fmt.Sprintf("%s%d", adminUsersPrefix, page)
	}
	head := pageHead("成员", `<a class="btn ic" href="/admin/defaults" aria-label="默认策略">`+adminIcon("sliders")+`</a><a class="btn p" href="#invite">`+adminIcon("plus")+`邀请成员</a>`)
	content := `<div class="page only-m">` + head + memberRows(users) + memberPager(total, page) + `</div>`
	dialogs := a.inviteDialogs(csrf)
	if len(users) > 0 {
		detail, extra := memberDetail(csrf, ret, users[0])
		content += `<div class="split only-d">` + memberPane(csrf, users[0].ID, "", users, total, page) + `<div class="pane">` + detail + `</div></div>`
		dialogs += extra
	}
	return adminView{"members", content, dialogs}, nil
}

func (a *adminServer) memberView(csrf, id string) (adminView, *adminViewError) {
	missing := &adminViewError{http.StatusNotFound, "该成员不存在。", "/admin/members"}
	if !validMemberID(id) {
		return adminView{}, missing
	}
	var before int
	var found []adminUserRow
	a.srv.dbRW.RLock()
	err := a.srv.db.QueryRow("SELECT (SELECT COUNT(*) FROM users p WHERE p.rowid<u.rowid) FROM users u WHERE u.id=?", id).Scan(&before)
	if err == nil {
		found, err = a.queryAdminUsers("WHERE u.id=?", id)
	}
	a.srv.dbRW.RUnlock()
	if errors.Is(err, sql.ErrNoRows) || err == nil && len(found) == 0 {
		return adminView{}, missing
	}
	if err != nil {
		return adminView{}, &adminViewError{500, "无法读取用户列表", "/admin/members"}
	}
	page := before/usersPerPage + 1
	users, total, err := a.loadAdminUsersPage(page)
	if err != nil {
		return adminView{}, &adminViewError{500, "无法读取用户列表", "/admin/members"}
	}
	back := "/admin/members"
	if page > 1 {
		back = fmt.Sprintf("%s%d", adminUsersPrefix, page)
	}
	detail, dialogs := memberDetail(csrf, adminMemberPrefix+id, found[0])
	content := `<div class="split">` + memberPane(csrf, id, "", users, total, page) + `<div class="pane"><a class="back" href="` + back + `">` + adminIcon("left") + `成员</a>` + detail + `</div></div>`
	return adminView{"members", content, a.inviteDialogs(csrf) + dialogs}, nil
}

// searchMembers redraws the member page with the matching names in the list.
func (a *adminServer) searchMembers(w http.ResponseWriter, r *http.Request) {
	csrf, query := r.PostForm.Get("csrf"), strings.TrimSpace(r.PostForm.Get("q"))
	if query == "" {
		http.Redirect(w, r, "/admin/members", http.StatusSeeOther)
		return
	}
	a.srv.dbRW.RLock()
	users, err := a.queryAdminUsers("WHERE instr(lower(COALESCE(NULLIF(up.nickname,''), u.name)), lower(?))>0 ORDER BY u.rowid LIMIT 100", query)
	a.srv.dbRW.RUnlock()
	if err != nil {
		a.actionError(w, r, 500, "无法读取用户列表", "/admin/members")
		return
	}
	detail, dialogs, selected := "", "", ""
	if len(users) > 0 {
		selected = users[0].ID
		detail, dialogs = memberDetail(csrf, adminMemberPrefix+selected, users[0])
	}
	content := `<div class="split">` + memberPane(csrf, selected, query, users, len(users), 1) + `<div class="pane"><a class="back" href="/admin/members">` + adminIcon("left") + `成员</a>` + detail + `</div></div>`
	adminShell(w, csrf, "members", a.pendingCount(), content, a.inviteDialogs(csrf)+dialogs)
}

// memberDetail renders one member and the dialogs its buttons open.
func memberDetail(csrf, ret string, u adminUserRow) (string, string) {
	var b strings.Builder
	name := displayName(u)
	login := "未设密码"
	switch {
	case u.HasPassword:
		login = u.Username
		if login == "" {
			login = u.Name
		}
	case !u.AllowPassword:
		login = "仅配对"
	}
	state := presence(u, false)
	tags := ""
	if u.Admin {
		tags += `<em class="tag">管理员</em>`
	}
	if u.Disabled {
		tags += `<em class="tag">已停用</em>`
	}
	fmt.Fprintf(&b, `<div class="inner"><div class="hero">%s<div class="t"><h1><bdi>%s</bdi>%s</h1><span>%s · <bdi>%s</bdi></span></div>`,
		adminAvatar(u.ID, name, u.Disabled), html.EscapeString(name), tags, state, html.EscapeString(login))
	if u.Disabled {
		b.WriteString(adminAction("enable", csrf, ret, "btn p", "恢复使用", "id", u.ID))
	}
	fmt.Fprintf(&b, `<details class="menu"><summary class="btn ic" aria-label="更多操作">%s</summary><div class="pop">`, adminIcon("more"))
	if !u.Disabled {
		b.WriteString(adminAction("reset-password", csrf, ret, "", adminIcon("key")+"重置密码", "id", u.ID))
	}
	b.WriteString(adminAction("space", csrf, ret, "", adminIcon("box")+"备份个人空间", "id", u.ID))
	if !u.Disabled && !u.Admin {
		b.WriteString(`<div class="d">` + adminAction("review", csrf, ret, "", adminIcon("stop")+"停用成员", "action", "disable", "id", u.ID) + `</div>`)
	}
	b.WriteString(`</div></details></div>`)

	count := strconv.Itoa(u.DeviceCount)
	if u.DeviceLimit > 0 {
		count = fmt.Sprintf("%d / %d", u.DeviceCount, u.DeviceLimit)
	}
	fmt.Fprintf(&b, `<div class="sec">设备<span class="sub">%s</span></div>`, count)
	if u.DeviceLimit > 0 && u.DeviceCount > u.DeviceLimit {
		fmt.Fprintf(&b, `<p class="note" style="margin:0 0 10px">%s当前已授权 %d 台，高于上限 %d 台。现有设备已保留，系统将阻止新增授权，可手动移除。</p>`, adminIcon("warn"), u.DeviceCount, u.DeviceLimit)
	}
	b.WriteString(`<div class="slots">`)
	for _, d := range u.Devices {
		label := d.Name
		if label == "" {
			label = "未命名设备"
		}
		platform := d.Platform
		lower := strings.ToLower(platform)
		icon := "pc"
		if strings.Contains(lower, "android") || strings.Contains(lower, "ios") || strings.Contains(lower, "iphone") {
			icon = "phone"
		}
		dot, note := `<i class="dot" role="img" aria-label="在线"></i>`, ""
		if !d.Online {
			dot, note = `<i class="dot off" role="img" aria-label="离线"></i>`, "离线"
			if d.LastSeenAt > 0 {
				note = relativeTime(d.LastSeenAt) + "在线"
			}
		}
		if platform != "" && note != "" {
			platform += " · "
		}
		if platform += note; platform == "" {
			platform = "在线"
		}
		fmt.Fprintf(&b, `<div class="slot"><span class="ico">%s</span>%s<div class="t"><b><bdi>%s</bdi></b><span>%s<bdi>%s</bdi></span></div></div>`,
			adminIcon(icon), adminPostForm("review", csrf, ret, `class="in"`, "action", "revoke", "hash", d.Hash)+
				`<button class="rm" aria-label="移除 `+html.EscapeString(label)+`" title="移除">`+adminIcon("x")+`</button></form>`,
			html.EscapeString(label), dot, html.EscapeString(platform))
	}
	if !u.Disabled {
		b.WriteString(adminAction("invite", csrf, ret, "slot add", adminIcon("plus")+"添加设备", "id", u.ID))
	}
	b.WriteString(`</div>`)

	used := megabytes(u.Used)
	amount := used + " MB"
	pct, class := usage(u.Used, u.Quota)
	bar := `<div class="t sub">未设上限</div>`
	if u.Quota > 0 {
		amount = used + " / " + quotaMB(u.Quota) + " MB"
		bar = fmt.Sprintf(`<div class="bar%s" role="progressbar" aria-label="存储空间使用率" aria-valuemin="0" aria-valuemax="100" aria-valuenow="%.0f"><i style="width:%.1f%%"></i></div>`, class, pct, pct)
	}
	fmt.Fprintf(&b, `<div class="sec">存储<span class="sub">%s</span></div><div class="box"><div class="store">%s<a class="btn s" href="#quota">调整上限</a></div></div>`, amount, bar)
	if u.Quota > 0 && u.Used >= u.Quota {
		fmt.Fprintf(&b, `<p class="err" role="alert">%s<span>已达到容量上限，新增同步数据可能无法保存。请检查容量设置。</span></p>`, adminIcon("warn"))
	}

	b.WriteString(adminPostForm("user-policy", csrf, ret, "", "id", u.ID) + `<div class="sec">权限<button class="btn s p">保存</button></div><div class="card perm">` +
		policyRows("device_limit", u.DeviceLimit, "approval_mode", u.ApprovalMode, "allow_self_remove", u.AllowSelfRemove, "allow_password", u.AllowPassword) + `</div></form>`)

	var sync []string
	if u.LibraryRev != 0 || u.OrderRev != 0 || u.ExtraRev != 0 || u.HasProfile {
		sync = append(sync, fmt.Sprintf("收藏与歌单修订 %d", u.LibraryRev), fmt.Sprintf("排序修订 %d", u.OrderRev))
		if u.ExtraRev != 0 {
			sync = append(sync, fmt.Sprintf("附加状态修订 %d", u.ExtraRev))
		}
		if u.HasProfile {
			sync = append(sync, "个人配置已保存")
		}
	} else {
		sync = []string{"尚无同步记录"}
	}
	fmt.Fprintf(&b, `<p class="sub" style="margin-top:14px">%s</p></div>`, strings.Join(sync, " · "))

	quota := adminPostForm("quota", csrf, ret, "", "id", u.ID) +
		`<label class="field"><span>上限（MB），0 为不限</span><input class="input" type="number" inputmode="decimal" min="0" step="any" required name="mb" value="` + quotaMB(u.Quota) + `"></label>` +
		`<div class="acts"><a class="btn" href="#">取消</a><button class="btn p">保存</button></div></form>`
	return b.String(), adminDialog("quota", "存储上限", "#", quota)
}

// --- shared source packages ---

func (a *adminServer) sourcesView(csrf string) adminView {
	upload := `<a class="btn p" href="#upload">` + adminIcon("up") + `上传音源包</a>`
	content := pageHead("音源", upload)
	pkgs, err := a.srv.listValidPackageInfos()
	switch {
	case err != nil:
		content += alertCard("无法读取音源包")
	case len(pkgs) == 0:
		content += emptyCard("wave", "还没有音源包", "")
	default:
		var b strings.Builder
		b.WriteString(`<div class="card">`)
		for _, p := range pkgs {
			fmt.Fprintf(&b, `<div class="row"><span class="ico">%s</span><div class="t"><b><bdi>%s</bdi></b><span>v%s · %d 个音源 · %s</span></div>%s</div>`,
				adminIcon("wave"), html.EscapeString(p.ID), html.EscapeString(p.Version), len(p.Sources), kilobytes(int64(p.Size)),
				adminAction("review", csrf, "/admin/sources", "btn s d", "移除", "action", "packages/delete", "id", p.ID))
		}
		content += b.String() + `</div>`
	}
	form := adminPostForm("packages/upload", csrf, "/admin/sources", `enctype="multipart/form-data"`) +
		`<label class="field"><span>签名音源包（.cloudysource）</span><input class="input" type="file" name="pack" accept=".cloudysource" required></label>` +
		`<div class="note">` + adminIcon("warn") + `所有授权设备可访问，请勿上传个人凭据</div>` +
		`<div class="acts"><a class="btn" href="#">取消</a><button class="btn p">上传</button></div></form>`
	return pageView("sources", content, adminDialog("upload", "上传音源包", "#", form))
}

// --- backups ---

// backupsView shows one page of server snapshots; page 0 is the section root.
func (a *adminServer) backupsView(csrf string, page int) (adminView, *adminViewError) {
	ret := "/admin/backups"
	if page > 0 {
		ret = fmt.Sprintf("%s%d", adminBackupPrefix, page)
	}
	page = max(page, 1)
	content := pageHead("备份", adminAction("backup", csrf, ret, "btn p", adminIcon("plus")+"立即备份"))
	list, err := a.adminSnapshots()
	if err != nil {
		return pageView("backups", content+alertCard("无法读取备份列表"), ""), nil
	}
	pages := snapshotPages(len(list))
	// Check before multiplying an input page number by the page size.
	if page > pages {
		return adminView{}, &adminViewError{http.StatusNotFound, "该备份页不存在或已被清理。", "/admin/backups"}
	}
	if len(list) == 0 {
		return pageView("backups", content+emptyCard("box", "暂无备份", ""), ""), nil
	}
	var b strings.Builder
	b.WriteString(`<div class="card">`)
	first := (page - 1) * snapshotsPerPage
	for _, s := range list[first:min(first+snapshotsPerPage, len(list))] {
		name := filepath.Base(s.Path)
		fmt.Fprintf(&b, `<div class="row snapshot"><span class="ico">%s</span><div class="t" title="%s"><b>%s %s</b><span>%s · %s</span></div>%s</div>`,
			adminIcon("box"), html.EscapeString(name), calendarDay(s.ModifiedAt), s.ModifiedAt.Format("15:04:05"), kilobytes(s.SizeBytes), html.EscapeString(snapshotTail(name)),
			adminAction("verify", csrf, ret, "btn s", "验证", "id", name))
	}
	b.WriteString(`</div><nav class="pager" aria-label="备份分页">`)
	if page > 1 {
		fmt.Fprintf(&b, `<a class="btn s" href="%s%d">上一页</a>`, adminBackupPrefix, page-1)
	}
	fmt.Fprintf(&b, `<span>共 %d 份`, len(list))
	if pages > 1 {
		fmt.Fprintf(&b, ` · 第 %d / %d 页`, page, pages)
	}
	b.WriteString(` · 恢复需在服务器本机操作</span>`)
	if page < pages {
		fmt.Fprintf(&b, `<a class="btn s" href="%s%d">下一页</a>`, adminBackupPrefix, page+1)
	}
	b.WriteString(`</nav>`)
	return pageView("backups", content+b.String(), ""), nil
}
