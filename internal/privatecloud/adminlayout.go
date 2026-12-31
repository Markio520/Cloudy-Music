//go:build !android

package privatecloud

import (
	"fmt"
	"hash/fnv"
	"html"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Layout components shared by every server-rendered management page. All of
// them are static HTML: dialogs open with :target or are rendered by the server
// over the page they belong to, so no script is needed.

var adminIcons = map[string]string{
	"collapse": `<path d="M11 7l-5 5 5 5M18 7l-5 5 5 5"/>`,
	"expand":   `<path d="M13 7l5 5-5 5M6 7l5 5-5 5"/>`,
	"home":     `<path d="M3 11 12 4l9 7"/><path d="M5 10v10h14V10"/>`,
	"users":    `<circle cx="9" cy="8" r="3.5"/><path d="M3 20c0-3.5 2.7-5.5 6-5.5s6 2 6 5.5"/><path d="M16 5.2a3.5 3.5 0 0 1 0 6"/><path d="M18 15c2 .8 3 2.6 3 5"/>`,
	"check":    `<path d="M12 3 5 6v5c0 5 3 8.5 7 10 4-1.5 7-5 7-10V6z"/><path d="m9 12 2 2 4-4"/>`,
	"wave":     `<path d="M4 10v4M8 6v12M12 3v18M16 7v10M20 10v4"/>`,
	"box":      `<path d="M4 7h16v13H4z"/><path d="M3 4h18v3H3zM10 11h4"/>`,
	"sliders":  `<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>`,
	"out":      `<path d="M9 4H5v16h4M15 8l4 4-4 4M19 12H9"/>`,
	"plus":     `<path d="M12 5v14M5 12h14"/>`,
	"right":    `<path d="m9 5 7 7-7 7"/>`,
	"left":     `<path d="m15 5-7 7 7 7"/>`,
	"x":        `<path d="M6 6l12 12M18 6 6 18"/>`,
	"pc":       `<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>`,
	"phone":    `<rect x="7" y="3" width="10" height="18" rx="2.5"/><path d="M11 18h2"/>`,
	"up":       `<path d="M12 16V4M7 9l5-5 5 5M4 20h16"/>`,
	"ok":       `<path d="m5 12 5 5 9-10"/>`,
	"warn":     `<path d="M12 4 2.5 20h19z"/><path d="M12 10v4M12 17h.01"/>`,
	"link":     `<path d="M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1"/><path d="M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1"/>`,
	"more":     `<path d="M5 12h.01M12 12h.01M19 12h.01" stroke-width="3"/>`,
	"lock":     `<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>`,
	"key":      `<circle cx="8" cy="15" r="4"/><path d="m11 12 9-9M17 6l3 3"/>`,
	"pause":    `<path d="M9 5v14M15 5v14"/>`,
	"trash":    `<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5"/>`,
	"search":   `<circle cx="11" cy="11" r="6"/><path d="m20 20-4.5-4.5"/>`,
	"refresh":  `<path d="M20 12a8 8 0 1 1-2.3-5.6"/><path d="M20 4v5h-5"/>`,
	"edit":     `<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/>`,
}

func adminIcon(name string) string { return adminIconClass(name, "") }

func adminIconClass(name, class string) string {
	return `<svg class="i ` + class + `" viewBox="0 0 24 24" aria-hidden="true">` + adminIcons[name] + `</svg>`
}

// adminHead is the page head with a title that tells tabs and history entries
// apart. title is plain text.
func adminHead(title string) string {
	if title == "" || title == "Cloudy Server" {
		return adminHeader
	}
	return strings.Replace(adminHeader, "<title>", "<title>"+html.EscapeString(title)+" · ", 1)
}

// adminSoloPage writes a centred card without navigation. title is plain text,
// inner is trusted markup; callers escape anything they interpolate into it.
func adminSoloPage(w io.Writer, title, inner string) {
	fmt.Fprintf(w, `%s<main class="solo"><section class="dlg">%s<h3>%s</h3>%s</section></main></body></html>`, adminHead(title), adminLogoMark, html.EscapeString(title), inner)
}

// adminDialog wraps inner in a modal card. An empty id renders it open (a
// server response) with the keyboard inside; otherwise it stays hidden until a
// link targets #id.
// close is the address of the close button.
func adminDialog(id, title, close, inner string) string {
	return dialogHTML(id, "", title, close, inner)
}

// dialogHTML is adminDialog with something, such as an icon, above the title.
func dialogHTML(id, above, title, close, inner string) string {
	attr, focus := `class="veil"`, ""
	if id != "" {
		attr = `class="veil t" id="` + html.EscapeString(id) + `"`
	} else if !strings.Contains(inner, " autofocus") {
		focus = ` tabindex="-1" autofocus`
	}
	return `<div ` + attr + `><div class="dlg" role="dialog" aria-modal="true"` + focus + ` aria-label="` + html.EscapeString(title) + `">` + above + `<h3><bdi>` + html.EscapeString(title) +
		`</bdi><a class="x" href="` + html.EscapeString(close) + `" aria-label="关闭">` + adminIcon("x") + `</a></h3>` + inner + `</div></div>`
}

// fact is one consequence of an action, led by an icon. text is plain text.
type fact struct{ icon, text string }

// askDialog is the question before an action that takes something away: what is
// about to happen as a list, then more (fields, buttons). sub and more are
// trusted markup.
func askDialog(id, icon, title, close, sub string, facts []fact, more string) string {
	var b strings.Builder
	if sub != "" {
		b.WriteString(`<p class="sub">` + sub + `</p>`)
	}
	b.WriteString(`<ul class="facts">`)
	for _, f := range facts {
		b.WriteString(`<li>` + adminIcon(f.icon) + `<span>` + html.EscapeString(f.text) + `</span></li>`)
	}
	b.WriteString(`</ul>` + more)
	return dialogHTML(id, `<div class="badge">`+adminIcon(icon)+`</div>`, title, close, b.String())
}

// adminToast shows one notice; selecting it dismisses it.
func adminToast(msg string, failed bool) string {
	icon, class, role := "ok", "ok", "status"
	if failed {
		icon, class, role = "warn", "bad", "alert"
	}
	return `<input class="toast-toggle" type="checkbox" id="flash-dismiss" aria-label="关闭提示"><label class="toast" for="flash-dismiss" role="` + role + `">` +
		adminIconClass(icon, class) + `<span>` + html.EscapeString(msg) + `</span></label>`
}

// adminPostForm opens a POST form carrying the CSRF token, the page to come
// back to and the given name/value pairs. attrs is added to the form element.
func adminPostForm(action, csrf, ret, attrs string, fields ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<form method="post" action="/admin/%s" %s><input type="hidden" name="csrf" value="%s">`, action, attrs, html.EscapeString(csrf))
	b.WriteString(adminReturnHidden(ret))
	if adminOnce[action] {
		fmt.Fprintf(&b, `<input type="hidden" name="once" value="%s">`, ID())
	}
	for i := 0; i+1 < len(fields); i += 2 {
		fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s">`, html.EscapeString(fields[i]), html.EscapeString(fields[i+1]))
	}
	return b.String()
}

// Forms whose answer is the result itself carry a number that is good for one
// submission, so that reloading the answer does not repeat the action.
var adminOnce = map[string]bool{"invite": true, "invite-member": true, "register-invite": true, "reset-password": true, "space": true}

// adminAction is a form that consists of one button.
func adminAction(action, csrf, ret, class, content string, fields ...string) string {
	return adminPostForm(action, csrf, ret, `class="in"`, fields...) + `<button class="` + class + `">` + content + `</button></form>`
}

func adminAvatar(id, name string, disabled bool) string {
	initial, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if initial == utf8.RuneError {
		initial = '?'
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	color := fmt.Sprintf("c%d", h.Sum32()%5+1)
	if id == "admin" {
		color = "c1"
	}
	if disabled {
		color = "c6"
	}
	return `<span class="av ` + color + `" aria-hidden="true">` + html.EscapeString(string(unicode.ToUpper(initial))) + `</span>`
}

var adminNav = []struct{ key, path, icon, label string }{
	{"overview", "/admin", "home", "概览"},
	{"members", "/admin/members", "users", "成员"},
	{"approvals", "/admin/approvals", "check", "审批"},
	{"sources", "/admin/sources", "wave", "音源"},
	{"backups", "/admin/backups", "box", "备份"},
	{"security", adminSecurityPath, "lock", "安全"},
	// Phones reach this one from the overview and member pages.
	{"defaults", "/admin/defaults", "sliders", "新成员默认规则"},
}

// The desktop sidebar can be collapsed to an icon rail. There is no script, so
// the choice lives in a cookie and the server renders whichever form it asks for.
const adminRailCookie = "cloudy_admin_rail"

// adminPage carries what adminShell needs from the request, so that every page
// renderer keeps writing to a plain io.Writer.
type adminPage struct {
	http.ResponseWriter
	rail bool
	ret  string
	warn func() bool // show the public access warning
}

// page is adminPrefs plus what only the server knows. The warning is decided
// when the page is written, after any change the request made.
func (a *adminServer) page(w http.ResponseWriter, r *http.Request) http.ResponseWriter {
	p := adminPrefs(w, r).(adminPage)
	p.warn = func() bool { return a.showPublicWarning(r) }
	return p
}

func (p adminPage) Unwrap() http.ResponseWriter { return p.ResponseWriter }

// adminPrefs wraps w with the sidebar choice and the page a toggle returns to.
func adminPrefs(w http.ResponseWriter, r *http.Request) http.ResponseWriter {
	p := adminPage{ResponseWriter: w}
	if c, err := r.Cookie(adminRailCookie); err == nil {
		p.rail = c.Value == "1"
	}
	if r.Method == http.MethodGet {
		p.ret = r.URL.Path
	} else {
		p.ret = r.PostForm.Get("return")
	}
	return p
}

// adminShell writes a signed-in page: sidebar, content, bottom tabs, overlays.
func adminShell(w io.Writer, csrf string, v adminView, pending int, overlay string) {
	page, _ := w.(adminPage)
	on, content, title := v.nav, v.content, v.title
	var side, tabs strings.Builder
	ret := ""
	for _, n := range adminNav {
		class, badge := "", ""
		if n.key == on {
			class, ret = " on", n.path
			if title == "" {
				title = n.label
			}
		}
		if n.key == "approvals" && pending > 0 {
			badge = fmt.Sprintf(`<em aria-label="%d 项待处理">%d</em>`, pending, pending)
		}
		fmt.Fprintf(&side, `<a class="nav%s" href="%s" title="%s">%s<span>%s</span>%s</a>`, class, n.path, n.label, adminIcon(n.icon), n.label, badge)
		if n.key != "defaults" {
			fmt.Fprintf(&tabs, `<a class="%s" href="%s">%s<span>%s</span>%s</a>`, strings.TrimSpace(class), n.path, adminIcon(n.icon), n.label, badge)
		}
	}
	if page.ret != "" && (page.ret == "/admin" || safeAdminReturn(page.ret) != "/admin") {
		ret = safeAdminReturn(page.ret)
	}
	if page.warn != nil && page.warn() {
		content = publicWarning(csrf, ret) + content
	}
	class, label, icon, next := "side", "收起侧栏", "collapse", "1"
	if page.rail {
		class, label, icon, next = "side rail", "展开侧栏", "expand", "0"
	}
	toggle := adminPostForm("sidebar", csrf, ret, `class="in toggle"`, "rail", next) +
		`<button class="nav" aria-label="` + label + `" title="` + label + `">` + adminIcon(icon) + `</button></form>`
	// The page behind an open dialog is out of reach for the keyboard too.
	inert := ""
	if strings.Contains(overlay, `class="veil"`) {
		inert = " inert"
	}
	fmt.Fprintf(w, `%s<aside class="%s"%s><div class="brand">%s<span>Cloudy Server</span>%s</div><nav aria-label="管理分区">%s</nav>%s</aside><main%s>%s</main><nav class="tabs" aria-label="管理分区"%s>%s</nav>%s</body></html>`,
		adminHead(title), class, inert, adminLogoMark, toggle, side.String(), adminAction("logout", csrf, "", "nav foot", adminIcon("out")+`<span>退出登录</span>`), inert, content, inert, tabs.String(), overlay)
}

// fieldError reports a refused value inside the form it belongs to.
func fieldError(msg string) string {
	if msg == "" {
		return ""
	}
	return `<p class="err" role="alert">` + adminIcon("warn") + `<span>` + html.EscapeString(msg) + `</span></p>`
}

func adminError(w http.ResponseWriter, status int, msg, ret string) {
	back := safeAdminReturn(ret)
	w.WriteHeader(status)
	if status == http.StatusNotFound {
		if msg == "找不到该页面。" {
			msg = "链接可能已失效或输入有误。"
		}
		adminSoloPage(w, "页面不存在", `<p class="sub">`+html.EscapeString(msg)+`</p><div class="acts"><a class="btn p" href="`+html.EscapeString(back)+`">返回管理页</a></div>`)
		return
	}
	inner := fieldError(msg) + `<div class="acts">`
	if back != "/admin" {
		inner += `<a class="btn" href="/admin">返回管理页</a>`
	}
	inner += `<a class="btn p" href="` + html.EscapeString(back) + `">返回重试</a></div>`
	adminSoloPage(w, "操作未完成", inner)
}
