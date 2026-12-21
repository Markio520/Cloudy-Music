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
		e := a.srv.db.QueryRowContext(r.Context(), "SELECT name FROM users WHERE id=? AND disabled=0", ids[0]).Scan(&name)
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
	if base, e := url.Parse(a.srv.Base); e == nil {
		ip, _ := netip.ParseAddr(base.Hostname())
		if ip.IsLoopback() || base.Hostname() == "localhost" {
			fmt.Fprint(w, `<p class="local-note">当前地址仅供服务器本机使用。连接其他电脑前，请配置可访问的 HTTPS 入口并重新生成邀请。</p>`)
		}
	}
	if code, e := qr.Encode(pair.Link, qr.M); e == nil {
		fmt.Fprintf(w, `<div class="qr-box"><img alt="一次性邀请二维码" src="data:image/png;base64,%s"></div>`, base64.StdEncoding.EncodeToString(code.PNG()))
	}
	fmt.Fprintf(w, `<label>一次性邀请链接<textarea readonly rows="4">%s</textarea></label><div class="actions"><a href="%s">返回用户列表</a></div></section></main></body></html>`, html.EscapeString(pair.Link), html.EscapeString(ret))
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
