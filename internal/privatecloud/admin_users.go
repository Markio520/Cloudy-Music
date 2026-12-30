//go:build !android

package privatecloud

import (
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"
)

// renderCodeDialog shows a one-time grant over the page it was requested from.
// The grant is only ever written to this response.
func (a *adminServer) renderCodeDialog(w http.ResponseWriter, csrf, ret, title, who, code, link, qrAlt, hint string, expires int64) {
	minutes := max(1, (expires-time.Now().Unix()+30)/60)
	var b strings.Builder
	if who != "" {
		who = `<bdi>` + html.EscapeString(who) + `</bdi> · `
	}
	fmt.Fprintf(&b, `<p class="sub">%s%d 分钟内有效，仅一次</p>`, who, minutes)
	base, _, _ := strings.Cut(link, "#")
	local := isLoopbackBase(base)
	// What to scan or type comes first, then where to use it. A QR code is for
	// another device, which cannot use this computer's own address.
	if link != "" && !local {
		if image, e := qr.Encode(link, qr.M); e == nil {
			if Pinned(link) {
				b.WriteString(`<p class="connect-help">连接同一网络，扫码或粘贴完整链接。仅输入地址无法验证服务器证书。六位码不含证书指纹。</p>`)
			}
			fmt.Fprintf(&b, `<div class="qr"><img alt="%s" src="data:image/png;base64,%s"></div>`, html.EscapeString(qrAlt), base64.StdEncoding.EncodeToString(image.PNG()))
		}
	}
	switch {
	case Pinned(link) && len(code) == 6:
		// A typed address carries no fingerprint, so only the link works.
	case len(code) == 6:
		// One box per digit; copying still yields the six digits.
		b.WriteString(`<div class="code six" aria-label="配对码">`)
		for _, digit := range code {
			fmt.Fprintf(&b, `<span>%s</span>`, html.EscapeString(string(digit)))
		}
		b.WriteString(`</div>`)
	case code != "":
		fmt.Fprintf(&b, `<div class="code long">%s</div>`, html.EscapeString(code))
	}
	if hint != "" {
		fmt.Fprintf(&b, `<p class="center sub">%s</p>`, html.EscapeString(hint))
	}
	if link != "" {
		fmt.Fprintf(&b, `<div class="boxed"><span>服务器地址</span><b><bdi>%s</bdi></b></div>`, html.EscapeString(DisplayBase(base)))
		if local {
			b.WriteString(`<div class="alert"><b>当前地址仅限本机访问</b>`)
			if !strings.Contains(link, "#reset-") {
				b.WriteString(`<p>手机或其他电脑需先在服务端开启局域网访问或配置外部 HTTPS 地址，再重新生成邀请。</p>`)
			}
			b.WriteString(`</div>`)
		}
		fmt.Fprintf(&b, `<div class="link"><span>%s</span></div>`, html.EscapeString(link))
	}
	fmt.Fprintf(&b, `<div class="acts"><a class="btn p" href="%s">完成</a></div>`, html.EscapeString(ret))
	a.respond(w, csrf, ret, 200, adminDialog("", title, ret, b.String()))
}

func isLoopbackBase(raw string) bool {
	base, e := url.Parse(raw)
	if e != nil {
		return false
	}
	ip, _ := netip.ParseAddr(base.Hostname())
	return ip.IsLoopback() || base.Hostname() == "localhost"
}

// A registration link has no existing owner. A device invitation must have
// exactly one explicit owner, including when issued for the administrator.
func (a *adminServer) userInvitation(w http.ResponseWriter, r *http.Request) {
	ret := adminReturnFor(r, "/admin/members")
	register := r.URL.Path == "/admin/register-invite"
	var pair Pairing
	var name string
	var err error
	if register {
		if !a.firstSubmit(r) {
			a.repeated(w, r, codeRepeated, ret)
			return
		}
		pair, err = a.srv.InviteRegistration()
	} else {
		ids := r.PostForm["id"]
		if len(ids) != 1 || ids[0] == "" {
			a.actionError(w, r, 400, "请在用户列表中选择一位用户，再添加设备。", ret)
			return
		}
		// Read the display name only. InviteUser independently checks that the
		// same owner is still enabled inside the issuing transaction.
		a.srv.dbRW.RLock()
		e := a.srv.db.QueryRowContext(r.Context(), "SELECT COALESCE(NULLIF(up.nickname,''), u.name) FROM users u LEFT JOIN user_policies up ON up.owner=u.id WHERE u.id=? AND u.disabled=0", ids[0]).Scan(&name)
		a.srv.dbRW.RUnlock()
		if e != nil {
			a.actionError(w, r, 400, "所选用户不存在、已禁用或暂时无法读取。请刷新用户列表后重试。", ret)
			return
		}
		if !a.firstSubmit(r) {
			a.repeated(w, r, codeRepeated, ret)
			return
		}
		pair, err = a.srv.InviteUser(ids[0])
	}
	if err != nil {
		a.forgetSubmit(r)
		msg := "邀请未生成，请核对用户状态并稍后重试。"
		if errors.Is(err, ErrNoLANAddress) {
			msg = ErrNoLANAddress.Error()
		}
		a.actionError(w, r, 400, msg, ret)
		return
	}
	// Never store the invitation in dashboard state, redirects or logs.
	csrf := r.PostForm.Get("csrf")
	if register {
		a.renderCodeDialog(w, csrf, ret, "邀请新用户", "", "", pair.Link, "一次性邀请二维码", "", pair.Expires)
	} else {
		a.renderCodeDialog(w, csrf, ret, "添加设备", name, pair.Code, pair.Link, "一次性邀请二维码", "", pair.Expires)
	}
}

func (a *adminServer) memberInvitation(w http.ResponseWriter, r *http.Request) {
	ret := adminReturnFor(r, "/admin/members")
	nickname := strings.TrimSpace(r.PostForm.Get("nickname"))
	opts := MemberInviteOptions{Nickname: nickname}
	refuse := func(msg string) {
		csrf, mode := r.PostForm.Get("csrf"), r.PostForm.Get("invite_mode")
		if mode != "pairOnly" {
			mode = "password"
		}
		a.respond(w, csrf, ret, 400, inviteDialog(csrf, "", ret, nickname, r.PostForm.Get("device_limit"), mode, msg))
	}

	if rawLimit := strings.TrimSpace(r.PostForm.Get("device_limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 0 || n > 1000 {
			refuse("设备上限须为 0（不限）到 1000 之间的整数。")
			return
		}
		opts.DeviceLimit = &n
	}
	switch mode := strings.TrimSpace(r.PostForm.Get("invite_mode")); mode {
	case "":
		// Inherit server default.
	case "password":
		v := true
		opts.AllowPassword = &v
	case "pairOnly":
		v := false
		opts.AllowPassword = &v
	default:
		refuse("无效的邀请模式，请选择可设密码或仅配对。")
		return
	}
	if am := strings.TrimSpace(r.PostForm.Get("approval_mode")); am != "" {
		if !validApprovalMode(am) {
			a.actionError(w, r, 400, "无效的审批方式。", ret)
			return
		}
		opts.ApprovalMode = am
	}

	if !a.firstSubmit(r) {
		a.repeated(w, r, codeRepeated, ret)
		return
	}
	pair, err := a.srv.InviteMember(opts)
	if err != nil {
		a.forgetSubmit(r)
		refuse(a.publicError(err))
		return
	}
	a.renderCodeDialog(w, r.PostForm.Get("csrf"), ret, "邀请已生成", nickname, pair.Code, pair.Link, "一次性邀请二维码", "", pair.Expires)
}

func (a *adminServer) passwordResetPage(w http.ResponseWriter, r *http.Request) {
	ret := adminReturnFor(r, "/admin/members")
	ids := r.PostForm["id"]
	if len(ids) != 1 || strings.TrimSpace(ids[0]) == "" {
		a.actionError(w, r, http.StatusBadRequest, "请在用户列表中选择一位成员，再生成密码重置码。", ret)
		return
	}
	if !a.firstSubmit(r) {
		a.repeated(w, r, codeRepeated, ret)
		return
	}
	rst, err := a.srv.IssuePasswordReset(ids[0])
	if err != nil {
		a.forgetSubmit(r)
		a.actionError(w, r, http.StatusBadRequest, err.Error(), ret)
		return
	}
	a.renderCodeDialog(w, r.PostForm.Get("csrf"), ret, "重置密码", rst.UserName, rst.Code, rst.Link, "一次性密码重置二维码", "安卓请在登录页点「忘记密码」输入重置码", rst.Expires)
}
