//go:build !android

// Minimal server-rendered markup for the security features. All data comes from
// loginView / securityView, so restyling only needs to touch this file.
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
	fmt.Fprint(w, `<label>管理口令<input type="password" name="password" placeholder="请输入管理口令" autocomplete="current-password" required autofocus></label>`)
	if v.NeedCode {
		fmt.Fprint(w, `<label>验证码或备用码<input type="text" name="code" autocomplete="one-time-code" maxlength="20" required></label>`)
	}
	if v.ShowTrust {
		fmt.Fprint(w, `<label class="check-row"><span>信任此设备（30 天内只输口令）</span><input type="checkbox" name="trust" value="1"></label>`)
	}
}

func securityForm(w io.Writer, csrf, action, body, button, class string) {
	fmt.Fprintf(w, `<form method="post" action="%s%s" class="policy-form">%s%s<div class="actions"><button class="%s">%s</button></div></form>`, adminSecurityPrefix, action, csrf, body, class, button)
}

// renderPublicWarning is the dismissible banner at the top of the dashboard.
func renderPublicWarning(w io.Writer, csrf string) {
	fmt.Fprintf(w, `<section class="glass-card panel public-warning" role="alert"><p>管理后台可从公网访问且未开启二次验证。建议开启二次验证并使用至少 12 位的强口令。<a href="%s">前往设置</a></p>`, adminSecurityPath)
	securityForm(w, csrf, "warning/dismiss", "", "不再提醒", "secondary")
	fmt.Fprint(w, `</section>`)
}

const (
	passwordInput = `<label>当前管理口令<input type="password" name="password" autocomplete="current-password" required></label>`
	codeInput     = `<label>验证码或备用码<input type="text" name="code" autocomplete="one-time-code" maxlength="20" required></label>`
)

func securityPageOpen(w io.Writer, title string) {
	fmt.Fprintf(w, `%s<main class="dash-wrap"><header class="topbar glass-card"><div class="brand">%s<div class="brand-text"><h1>%s</h1><span>Cloudy Server</span></div></div><div class="topbar-actions"><a class="btn-link" href="/admin">返回管理页</a></div></header>`, adminHeader, adminBrandIcon(32, "se"), title)
}

var loginViaLabels = map[string]string{"password": "口令", "totp": "口令 + 验证码", "backup": "口令 + 备用码", "trusted": "口令（信任设备）", "security": "安全设置验证"}

func (a *adminServer) renderSecurity(w http.ResponseWriter, r *http.Request, sess adminSession) {
	v, err := a.securityData(r)
	if err != nil {
		adminError(w, 500, err.Error(), "/admin")
		return
	}
	csrf := adminCSRF(sess)
	securityPageOpen(w, "登录安全")
	if notice, ok := adminFlashes.LoadAndDelete(sess.csrf); ok {
		renderAdminFlash(w, *notice.(*string))
	}
	if v.Message != "" {
		fmt.Fprintf(w, `<p role="alert">%s</p>`, html.EscapeString(v.Message))
	}
	fmt.Fprint(w, `<section class="glass-card panel"><h2>二次验证</h2>`)
	if v.TOTPEnabled {
		fmt.Fprintf(w, `<p>已启用。剩余备用码 %d 个。验证器丢失时可用备用码登录，或在服务器本机执行 cloudyd -dir &lt;数据目录&gt; -reset-admin-2fa。</p>`, v.BackupLeft)
		securityForm(w, csrf, "totp/disable", passwordInput+codeInput, "关闭二次验证", "danger")
	} else {
		fmt.Fprint(w, `<p>未启用。使用验证器 App 生成一次性验证码。</p>`)
		securityForm(w, csrf, "totp/begin", passwordInput, "开始绑定", "primary")
	}
	fmt.Fprint(w, `</section><section class="glass-card panel"><h2>信任设备</h2>`)
	if len(v.Trusted) == 0 {
		fmt.Fprint(w, `<p>暂无信任设备。</p>`)
	}
	for _, d := range v.Trusted {
		current := ""
		if d.Current {
			current = "（当前浏览器）"
		}
		fmt.Fprintf(w, `<div class="device-item"><div class="device-meta"><strong>%s%s</strong><span>%s · 最近使用 %s · 到期 %s</span></div>`,
			html.EscapeString(d.Label), current, html.EscapeString(d.IP), d.Used.Format("01-02 15:04"), d.Expires.Format("2006-01-02"))
		securityForm(w, csrf, "trusted/delete", `<input type="hidden" name="id" value="`+html.EscapeString(d.ID)+`">`, "删除", "danger")
		fmt.Fprint(w, `</div>`)
	}
	if len(v.Trusted) > 0 {
		securityForm(w, csrf, "trusted/clear", "", "全部删除", "danger")
	}
	fmt.Fprintf(w, `</section><section class="glass-card panel"><h2>登录记录</h2><p>最近 %d 条。</p><ul>`, maxLoginRecords)
	for _, l := range v.Logins {
		result := "失败"
		if l.OK {
			result = "成功"
		}
		fmt.Fprintf(w, `<li>%s · %s · %s · %s</li>`, time.Unix(l.Time, 0).Format("2006-01-02 15:04:05"), html.EscapeString(l.IP), result, html.EscapeString(loginViaLabels[l.Via]))
	}
	fmt.Fprint(w, `</ul></section></main></body></html>`)
}

func (a *adminServer) renderTOTPEnroll(w http.ResponseWriter, sess adminSession, secret, msg string) {
	code, err := qr.Encode(totpURI(secret), qr.M)
	if err != nil {
		adminError(w, 500, "无法生成二维码", adminSecurityPath)
		return
	}
	var groups []string
	for i := 0; i < len(secret); i += 4 {
		groups = append(groups, secret[i:min(i+4, len(secret))])
	}
	securityPageOpen(w, "绑定验证器")
	fmt.Fprint(w, `<section class="glass-card panel">`)
	if msg != "" {
		fmt.Fprintf(w, `<p role="alert">%s</p>`, html.EscapeString(msg))
	}
	fmt.Fprintf(w, `<p>用验证器 App 扫描二维码，或手动输入密钥（基于时间，SHA-1，6 位，30 秒）。</p><img alt="验证器绑定二维码" width="240" height="240" src="data:image/png;base64,%s"><p><code>%s</code></p><p>输入 App 显示的验证码后才会启用。</p>`,
		base64.StdEncoding.EncodeToString(code.PNG()), strings.Join(groups, " "))
	securityForm(w, adminCSRF(sess), "totp/confirm", `<label>验证码<input type="text" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required></label>`, "验证并启用", "primary")
	fmt.Fprint(w, `</section></main></body></html>`)
}

func (a *adminServer) renderBackupCodes(w http.ResponseWriter, codes []string) {
	securityPageOpen(w, "备用码")
	fmt.Fprint(w, `<section class="glass-card panel"><p role="alert">二次验证已启用。下列备用码只显示这一次，每个只能用一次，请离线保存。</p><ul>`)
	for _, c := range codes {
		fmt.Fprintf(w, `<li><code>%s</code></li>`, c)
	}
	fmt.Fprintf(w, `</ul><p><a href="%s">我已保存</a></p></section></main></body></html>`, adminSecurityPath)
}
