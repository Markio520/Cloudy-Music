//go:build !android

package privatecloud

import (
	"io"
	"net/http"
)

// Invitation and password reset links are pasted into the app; opened in a
// browser they reach the sync port, where this page says what to do. It is the
// only page that port serves. The one-time token sits after '#', so it is never
// sent here, and without scripts the page cannot read it either: the response
// is the same fixed text for every visitor.
func serveJoinPage(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	_, _ = io.WriteString(w, joinPage)
}

func isJoinPageRequest(r *http.Request) bool {
	return r.Method == http.MethodGet && r.URL.Path == "/" && r.URL.RawPath == "" && r.URL.RawQuery == "" && !r.URL.ForceQuery
}

const adminLogoMark = `<span class="logo"><svg viewBox="0 0 100 100" aria-hidden="true"><path fill="#4E54A0" d="M81.85 47A30 30 0 1 0 78.26 64.5L45 64.5A9 9 0 0 1 39 48.79A12 12 0 0 0 42.54 43.15A14 14 0 0 1 70 47Z"/></svg></span>`

const joinPage = `<!doctype html>
<html lang="zh-CN">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>打开 Cloudy 继续 · 私人云</title>
<style>
:root{color-scheme:light dark;--ink:#1D1D1F;--ink2:#66666E;--line:#E8E6E9;--bg:#F6F4F5;--surf:#fff;--sunk:#F2F0F2}
@media(prefers-color-scheme:dark){:root{--ink:#F5F5F7;--ink2:#A09DA6;--line:#302E33;--bg:#121113;--surf:#1D1C1F;--sunk:#27262A}}
*{box-sizing:border-box;margin:0;padding:0}
body{font:14px/1.5 "Noto Sans CJK SC",system-ui,"Microsoft YaHei UI",sans-serif;color:var(--ink);background:var(--bg);min-height:100vh;display:grid;place-items:center;padding:14px}
main{width:100%;max-width:360px;background:var(--surf);border:1px solid var(--line);border-radius:26px;padding:22px;text-align:center}
.logo{display:grid;place-items:center;width:64px;height:64px;border-radius:18px;margin:0 auto 12px;background:linear-gradient(150deg,#E9ECFF,#FFE4EA)}.logo svg{width:50px;height:50px}
h1{font-size:19px}p{color:var(--ink2);font-size:12.5px}
ol{list-style:none;margin-top:18px;border:1px solid var(--line);border-radius:14px;text-align:left}
li{display:flex;align-items:center;gap:12px;padding:11px 16px;min-height:56px;font-weight:700}li span{display:block;color:var(--ink2);font-size:12.5px;font-weight:400}.foot{margin-top:14px}li+li{border-top:1px solid var(--line)}
i{width:36px;height:36px;border-radius:10px;background:var(--sunk);display:grid;place-items:center;flex:none}
i svg{width:18px;height:18px;fill:none;stroke:currentColor;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round}
</style>
<main>` + adminLogoMark + `
<h1>打开 Cloudy 继续</h1>
<p>请先安装 Cloudy Music，再打开「私人云」（Windows：「私人云与同步」）</p>
<ol>
<li><i><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1"/><path d="M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1"/></svg></i><div>加入私人云或添加设备<span>粘贴收到的链接，或输入管理员给的数字码</span></div></li>
<li><i><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="8" cy="15" r="4"/><path d="m11 12 9-9M17 6l3 3"/></svg></i><div>重置密码<span>在登录页点「忘记密码」，输入 RST- 开头的重置码</span></div></li>
</ol>
<p class="foot">链接和数字码几分钟后失效，失效请向管理员重新要</p>
</main>
`
