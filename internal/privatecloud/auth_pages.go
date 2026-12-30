//go:build !android

// Server-rendered markup for the security features, built from the shared
// layout components. All data comes from loginView / securityView.
package privatecloud

import (
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"time"

	"rsc.io/qr"
)

func writeLoginFields(w io.Writer, v loginView) {
	fmt.Fprint(w, `<label class="field"><span>网页管理密码</span><input class="input" type="password" name="password" autocomplete="current-password" required autofocus></label>`)
	if v.NeedCode {
		fmt.Fprint(w, codeInput)
	}
	if v.ShowTrust {
		fmt.Fprint(w, `<label class="inline"><span>信任此设备 30 天 <span class="sub">期间只需密码</span></span><input class="sw" type="checkbox" role="switch" name="trust" value="1"></label>`)
	}
}

// securityForm opens a form posting to one of the /admin/security/ routes.
func securityForm(action, csrf, ret, attrs string, fields ...string) string {
	return adminPostForm(strings.TrimPrefix(adminSecurityPrefix, "/admin/")+action, csrf, ret, attrs, fields...)
}

// publicWarning is the dismissible banner at the top of the signed-in pages.
func publicWarning(csrf, ret string) string {
	return `<div class="banner"><div class="alert" role="alert"><div class="t"><b class="full">管理后台可从公网访问且未开启二次验证</b><b class="short">公网访问未开二次验证</b><span>建议开启，并使用至少 12 位的强密码</span></div>` +
		`<div class="banner-acts"><a class="btn s" href="` + adminSecurityPath + `">前往设置</a>` +
		securityForm("warning/dismiss", csrf, ret, `class="in"`) + `<button class="btn s">不再提醒</button></form></div></div></div>`
}

// securityRefused shows the dialog of a refused 2FA change again.
func (a *adminServer) securityRefused(w http.ResponseWriter, r *http.Request, disable bool, status int, msg string) {
	csrf, dialog := r.PostForm.Get("csrf"), totpOnDialog
	if disable {
		dialog = totpOffDialog
	}
	v, failed := a.securityPage(r, csrf)
	if failed != nil {
		adminError(w, status, msg, adminSecurityPath)
		return
	}
	w.WriteHeader(status)
	adminShell(w, csrf, v, a.pendingCount(), v.dialogs+dialog(csrf, "", msg))
}

func totpOffDialog(csrf, id, msg string) string {
	back := dialogClose(id, adminSecurityPath)
	return adminDialog(id, "关闭二次验证", back, `<p class="sub">关闭后备用码与全部信任设备一并失效。</p>`+
		securityForm("totp/disable", csrf, "", "")+passwordInput(id)+codeInput+fieldError(msg)+
		`<div class="acts"><a class="btn" href="`+back+`">取消</a><button class="btn p">关闭二次验证</button></div></form>`)
}

func totpOnDialog(csrf, id, msg string) string {
	back := dialogClose(id, adminSecurityPath)
	return adminDialog(id, "开启二次验证", back, `<p class="sub">登录时除密码外，再输入验证器 App 的一次性验证码。</p>`+
		securityForm("totp/begin", csrf, "", "")+passwordInput(id)+fieldError(msg)+
		`<div class="acts"><a class="btn" href="`+back+`">取消</a><button class="btn p">开始绑定</button></div></form>`)
}

func passwordInput(dialog string) string {
	return `<label class="field"><span>当前网页管理密码</span><input class="input" type="password" name="password" autocomplete="current-password" required` + dialogFocus(dialog) + `></label>`
}

const (
	codeInput = `<label class="field"><span>验证码或备用码</span><input class="input" type="text" name="code" autocomplete="one-time-code" autocapitalize="off" spellcheck="false" maxlength="20" required></label>`
	// Login records shown before the rest is folded away.
	recentLogins = 10
)

var loginViaLabels = map[string]string{"password": "密码", "totp": "密码 + 验证码", "backup": "密码 + 备用码", "trusted": "密码（信任设备）", "security": "安全设置验证", "code": "密码正确，验证码错误"}

// trustDialog confirms forgetting one or all trusted browsers.
func trustDialog(csrf, id, title, label, action string, fields ...string) string {
	return askDialog(id, "lock", title, "#", "", []fact{{"key", "下次在该浏览器登录需要重新验证"}, {"out", "其他已登录的浏览器会一并退出"}},
		`<div class="acts"><a class="btn" href="#">取消</a>`+securityForm(action, csrf, "", "", fields...)+`<button class="btn p">`+label+`</button></form></div>`)
}

func (a *adminServer) securityPage(r *http.Request, csrf string) (adminView, *adminViewError) {
	v, err := a.securityData(r)
	if err != nil {
		return adminView{}, &adminViewError{500, err.Error(), "/admin"}
	}
	var b, dialogs strings.Builder
	b.WriteString(pageHead("安全", ""))
	if v.Message != "" {
		b.WriteString(alertCard(html.EscapeString(v.Message)))
	}

	state, toggle := "未开启", `<a class="btn s p" href="#totp-on">开启</a>`
	if v.TOTPEnabled {
		state, toggle = fmt.Sprintf("已开启 · 剩余备用码 %d 个", v.BackupLeft), `<a class="btn s d" href="#totp-off">关闭</a>`
		dialogs.WriteString(totpOffDialog(csrf, "totp-off", ""))
	} else {
		dialogs.WriteString(totpOnDialog(csrf, "totp-on", ""))
	}
	fmt.Fprintf(&b, `<h2>二次验证</h2><div class="card"><div class="row"><span class="ico">%s</span><div class="t"><b>验证器</b><span>%s</span></div>%s</div></div>`,
		adminIcon("key"), state, toggle)
	if v.TOTPEnabled {
		b.WriteString(`<p class="sub hint">备用码用完或丢失时，关闭后重新绑定即可换新。验证器丢失时用备用码登录，或在服务器本机执行 cloudyd -dir &lt;数据目录&gt; -reset-admin-2fa。</p>`)
	}

	b.WriteString(`<div class="group-head"><h2>信任设备</h2>`)
	if len(v.Trusted) > 0 {
		b.WriteString(`<a class="btn s d" href="#trust-all">全部删除</a>`)
		dialogs.WriteString(trustDialog(csrf, "trust-all", "删除全部信任设备？", "全部删除", "trusted/clear"))
	}
	b.WriteString(`</div>`)
	if len(v.Trusted) == 0 {
		b.WriteString(emptyCard("pc", "暂无信任设备", ""))
	} else {
		b.WriteString(`<div class="card">`)
		for _, d := range v.Trusted {
			current, icon := "", "pc"
			if d.Current {
				current = `<em class="tag">当前浏览器</em>`
			}
			if strings.Contains(d.Label, "Android") || strings.Contains(d.Label, "iPhone") {
				icon = "phone"
			}
			fmt.Fprintf(&b, `<div class="row wrap"><span class="ico">%s</span><div class="t"><b>%s%s</b><span>%s · 最近使用 %s · 到期 %s</span></div><a class="btn s d" href="#trust-%s">删除</a></div>`,
				adminIcon(icon), html.EscapeString(d.Label), current, html.EscapeString(d.IP), d.Used.Format("01-02 15:04"), d.Expires.Format("2006-01-02"), html.EscapeString(d.ID))
			dialogs.WriteString(trustDialog(csrf, "trust-"+d.ID, "删除信任设备「"+d.Label+"」？", "删除", "trusted/delete", "id", d.ID))
		}
		b.WriteString(`</div>`)
	}

	fmt.Fprintf(&b, `<div class="group-head"><h2>登录记录</h2><span class="sub">保留最近 %d 条</span></div>`, maxLoginRecords)
	rows := func(list []LoginRecord) {
		for _, l := range list {
			icon, result := adminIconClass("warn", "bad"), `<span class="bad">失败</span>`
			if l.OK {
				icon, result = adminIcon("ok"), "成功"
			}
			fmt.Fprintf(&b, `<div class="row"><span class="ico">%s</span><div class="t"><b>%s · %s</b><span>%s · %s</span></div></div>`,
				icon, result, html.EscapeString(loginViaLabels[l.Via]), time.Unix(l.Time, 0).Format("2006-01-02 15:04:05"), html.EscapeString(l.IP))
		}
	}
	if len(v.Logins) == 0 {
		b.WriteString(emptyCard("check", "暂无登录记录", ""))
	} else {
		b.WriteString(`<div class="card">`)
		n := min(recentLogins, len(v.Logins))
		rows(v.Logins[:n])
		if rest := v.Logins[n:]; len(rest) > 0 {
			fmt.Fprintf(&b, `<details class="more"><summary class="row">更早的 %d 条</summary>`, len(rest))
			rows(rest)
			b.WriteString(`</details>`)
		}
		b.WriteString(`</div>`)
	}
	return pageView("security", b.String(), dialogs.String()), nil
}

func (a *adminServer) renderTOTPEnroll(w http.ResponseWriter, csrf, secret, msg string) {
	code, err := qr.Encode(totpURI(secret), qr.M)
	if err != nil {
		adminError(w, 500, "无法生成二维码", adminSecurityPath)
		return
	}
	var groups []string
	for i := 0; i < len(secret); i += 4 {
		groups = append(groups, secret[i:min(i+4, len(secret))])
	}
	adminSoloPage(w, "绑定验证器", `<p class="sub">用验证器 App 扫描二维码，或手动输入密钥</p>`+
		`<div class="qr"><img alt="验证器绑定二维码" src="data:image/png;base64,`+base64.StdEncoding.EncodeToString(code.PNG())+`"></div>`+
		`<p><code class="secret">`+strings.Join(groups, " ")+`</code></p><p class="sub">基于时间 · SHA-1 · 6 位 · 30 秒</p>`+
		securityForm("totp/confirm", csrf, "", "")+
		`<label class="field"><span>App 显示的验证码（验证通过后才启用）</span><input class="input" type="text" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required></label>`+
		fieldError(msg)+`<div class="acts"><a class="btn" href="`+adminSecurityPath+`">取消</a><button class="btn p">验证并启用</button></div></form>`)
}

func (a *adminServer) renderBackupCodes(w http.ResponseWriter, codes []string) {
	var b strings.Builder
	b.WriteString(`<p class="note" role="alert">` + adminIcon("warn") + `只显示这一次，请离线保存</p><p class="sub">二次验证已启用。验证器不在身边时可用备用码登录，每个只能用一次。</p><ul class="codes">`)
	for _, c := range codes {
		b.WriteString(`<li><code>` + c + `</code></li>`)
	}
	b.WriteString(`</ul><div class="acts"><a class="btn p" href="` + adminSecurityPath + `">我已保存</a></div>`)
	adminSoloPage(w, "备用码", b.String())
}
