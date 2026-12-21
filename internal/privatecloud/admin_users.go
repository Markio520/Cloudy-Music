//go:build !android

package privatecloud

import (
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"
)

func userPageError(w http.ResponseWriter, msg, ret string) {
	back := safeAdminReturn(ret)
	w.WriteHeader(http.StatusBadRequest)
	fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card danger-card"><h1>无法生成邀请</h1><p role="alert">%s</p><div class="actions"><a href="%s">返回用户列表重试</a>`, adminHeader, html.EscapeString(msg), html.EscapeString(back))
	if back != "/admin" {
		fmt.Fprint(w, `<a href="/admin">返回管理页</a>`)
	}
	fmt.Fprint(w, `</div></section></main></body></html>`)
}

func renderLoopbackNote(w io.Writer, rawBase string) {
	if base, e := url.Parse(rawBase); e == nil {
		ip, _ := netip.ParseAddr(base.Hostname())
		if ip.IsLoopback() || base.Hostname() == "localhost" {
			fmt.Fprint(w, `<p class="local-note">当前地址仅供服务器本机使用。连接其他电脑前，请配置可访问的 HTTPS 入口并重新生成邀请。</p>`)
		}
	}
}

func renderQRBox(w io.Writer, alt, link string) {
	if code, e := qr.Encode(link, qr.M); e == nil {
		fmt.Fprintf(w, `<div class="qr-box"><img alt="%s" src="data:image/png;base64,%s"></div>`, html.EscapeString(alt), base64.StdEncoding.EncodeToString(code.PNG()))
	}
}

// A registration link has no existing owner. A device invitation must have
// exactly one explicit owner, including when issued for the administrator.
func (a *adminServer) userInvitation(w http.ResponseWriter, r *http.Request) {
	ret := adminReturnFor(r, "/admin#users")
	register := r.URL.Path == "/admin/register-invite"
	var pair Pairing
	var name string
	var err error
	if register {
		pair, err = a.srv.InviteRegistration()
	} else {
		ids := r.PostForm["id"]
		if len(ids) != 1 || ids[0] == "" {
			userPageError(w, "请在用户列表中选择一位用户，再添加设备。", ret)
			return
		}
		// Read the display name only. InviteUser independently checks that the
		// same owner is still enabled inside the issuing transaction.
		a.srv.dbRW.RLock()
		e := a.srv.db.QueryRowContext(r.Context(), "SELECT COALESCE(NULLIF(up.nickname,''), u.name) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.disabled=0", ids[0]).Scan(&name)
		a.srv.dbRW.RUnlock()
		if e != nil {
			userPageError(w, "所选用户不存在、已禁用或暂时无法读取。请刷新用户列表后重试。", ret)
			return
		}
		pair, err = a.srv.InviteUser(ids[0])
	}
	if err != nil {
		userPageError(w, "邀请未生成，请核对用户状态并稍后重试。", ret)
		return
	}
	// Never store the invitation in dashboard state, redirects or logs.
	expires := time.Unix(pair.Expires, 0).Format("15:04:05 MST")
	if register {
		fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card"><h1>邀请新用户</h1><p>请受邀者在播放器选择「私人云与同步 → 粘贴邀请链接」，核对地址并设置自己的用户名和密码。链接只能使用一次，有效至 %s（服务器时间）。</p>`, adminHeader, expires)
	} else {
		fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card"><h1>添加设备</h1><p class="target">目标用户 <bdi>%s</bdi></p><p>新设备将访问此用户的私人空间。请核对后再分享，切勿发给其他用户。此次生成会替换该用户此前的配对邀请。</p><p>仅可使用一次，有效至 %s（服务器时间）。</p><div class="pair-code-box"><p>服务器地址 <code>%s</code></p><p>配对码 <strong>%s</strong></p></div>`, adminHeader, html.EscapeString(name), expires, html.EscapeString(a.srv.Base), html.EscapeString(pair.Code))
	}
	renderLoopbackNote(w, a.srv.Base)
	renderQRBox(w, "一次性邀请二维码", pair.Link)
	fmt.Fprintf(w, `<label>一次性邀请链接<textarea readonly rows="4">%s</textarea></label><div class="actions"><a href="%s">返回用户列表</a></div></section></main></body></html>`, html.EscapeString(pair.Link), html.EscapeString(ret))
}

func (a *adminServer) memberInvitation(w http.ResponseWriter, r *http.Request) {
	ret := adminReturnFor(r, "/admin#users")
	nickname := strings.TrimSpace(r.PostForm.Get("nickname"))
	opts := MemberInviteOptions{Nickname: nickname}

	defaults, defErr := a.srv.ServerDefaults()
	effectiveLimit := 2
	effectiveAllowPwd := true
	if defErr == nil {
		effectiveLimit = defaults.DefaultDeviceLimit
		effectiveAllowPwd = defaults.DefaultAllowPassword
	}
	if rawLimit := strings.TrimSpace(r.PostForm.Get("device_limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 0 || n > 1000 {
			userPageError(w, "设备上限须为 0（不限）到 1000 之间的整数。", ret)
			return
		}
		opts.DeviceLimit = &n
		effectiveLimit = n
	}
	switch mode := strings.TrimSpace(r.PostForm.Get("invite_mode")); mode {
	case "":
		// Inherit server default.
	case "password":
		v := true
		opts.AllowPassword = &v
		effectiveAllowPwd = true
	case "pairOnly":
		v := false
		opts.AllowPassword = &v
		effectiveAllowPwd = false
	default:
		userPageError(w, "无效的邀请模式，请选择可设密码或仅配对。", ret)
		return
	}
	if am := strings.TrimSpace(r.PostForm.Get("approval_mode")); am != "" {
		if !validApprovalMode(am) {
			userPageError(w, "无效的审批方式。", ret)
			return
		}
		opts.ApprovalMode = am
	}

	pair, err := a.srv.InviteMember(opts)
	if err != nil {
		userPageError(w, err.Error(), ret)
		return
	}
	expires := time.Unix(pair.Expires, 0).Format("15:04:05 MST")
	modeText := "仅设备配对"
	hintText := "此次邀请为仅设备配对模式，受邀者可通过邀请码或二维码直接连接私人云。"
	if effectiveAllowPwd {
		modeText = "可设登录密码"
		hintText = "受邀者连接后可自行设置登录账号与密码，也可暂时跳过稍后在「我的账号」中补设。"
	}
	limitText := deviceLimitLabel(effectiveLimit)
	fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card"><h1>邀请新成员</h1>`, adminHeader)
	if nickname != "" {
		fmt.Fprintf(w, `<p class="target">目标成员 <bdi>%s</bdi> · 设备上限 %s · %s</p>`, html.EscapeString(nickname), html.EscapeString(limitText), modeText)
	} else {
		fmt.Fprintf(w, `<p class="target">新成员邀请 · 设备上限 %s · %s</p>`, html.EscapeString(limitText), modeText)
	}
	fmt.Fprintf(w, `<p>%s 仅可使用一次，有效至 %s（服务器时间）。</p><div class="pair-code-box"><p>服务器地址 <code>%s</code></p><p>短期邀请码 <strong>%s</strong></p></div>`,
		hintText, expires, html.EscapeString(a.srv.Base), html.EscapeString(pair.Code))
	renderLoopbackNote(w, a.srv.Base)
	renderQRBox(w, "一次性邀请二维码", pair.Link)
	fmt.Fprintf(w, `<label>一次性邀请链接<textarea readonly rows="4">%s</textarea></label><div class="actions"><a href="%s">返回用户列表</a></div></section></main></body></html>`,
		html.EscapeString(pair.Link), html.EscapeString(ret))
}

func (a *adminServer) passwordResetPage(w http.ResponseWriter, r *http.Request) {
	ret := adminReturnFor(r, "/admin#users")
	ids := r.PostForm["id"]
	if len(ids) != 1 || strings.TrimSpace(ids[0]) == "" {
		adminError(w, http.StatusBadRequest, "请在用户列表中选择一位成员，再生成密码重置码。", ret)
		return
	}
	rst, err := a.srv.IssuePasswordReset(ids[0])
	if err != nil {
		adminError(w, http.StatusBadRequest, err.Error(), ret)
		return
	}
	expires := time.Unix(rst.Expires, 0).Format("15:04:05 MST")
	fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card"><h1>重置登录密码</h1><p class="target">目标成员 <bdi>%s</bdi></p><p>请将该一次性重置码或链接发送给成员本人。成员在客户端输入重置码后可设置新密码，仅可使用一次，有效至 %s（服务器时间）。</p><div class="pair-code-box"><p>服务器地址 <code>%s</code></p><p>一次性重置码 <strong>%s</strong></p></div>`,
		adminHeader, html.EscapeString(rst.UserName), expires, html.EscapeString(a.srv.Base), html.EscapeString(rst.Code))
	renderLoopbackNote(w, a.srv.Base)
	renderQRBox(w, "一次性密码重置二维码", rst.Link)
	fmt.Fprintf(w, `<label>一次性重置链接<textarea readonly rows="4">%s</textarea></label><div class="actions"><a href="%s">返回用户列表</a></div></section></main></body></html>`,
		html.EscapeString(rst.Link), html.EscapeString(ret))
}

// Keep the independent sync cursors separate. Query only metadata, never
// the user's playlists, song identifiers, extra payloads or preferences.
func (a *adminServer) userSyncSummary(w io.Writer, id string) {
	var library, order, extra int64
	var profile bool
	a.srv.dbRW.RLock()
	err := a.srv.db.QueryRow(`SELECT
  COALESCE((SELECT MAX(seq) FROM changes WHERE owner=?1),0),
  COALESCE((SELECT MAX(version) FROM playlist_orders WHERE owner=?1),0),
  COALESCE((SELECT MAX(version) FROM extras WHERE owner=?1),0),
  EXISTS(SELECT 1 FROM profiles WHERE owner=?1)`, id).Scan(&library, &order, &extra, &profile)
	a.srv.dbRW.RUnlock()
	if err != nil {
		fmt.Fprint(w, `<p role="alert">暂时无法读取同步状态，请刷新重试。</p>`)
		return
	}
	renderUserSyncSummary(w, library, order, extra, profile)
}
