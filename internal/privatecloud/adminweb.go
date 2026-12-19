//go:build !android

package privatecloud

import (
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"
)

//go:embed adminweb.html
var adminHeader string

func (a *adminServer) renderLogin(w http.ResponseWriter, msg string) {
	fmt.Fprint(w, adminHeader, `<main class="login"><h1>登录私人云</h1><p>请使用独立的管理口令。设备配对码仅用于播放器。</p><form method="post" action="/admin/login"><label>管理口令<input type="password" name="password" autocomplete="current-password" required autofocus></label><button>登录</button></form><p role="alert">`, html.EscapeString(msg), `</p></main></body></html>`)
}

func (a *adminServer) action(w http.ResponseWriter, r *http.Request) {
	id := r.PostForm.Get("id")
	var err error
	switch r.URL.Path {
	case "/admin/users":
		_, err = a.srv.CreateUser(strings.TrimSpace(r.PostForm.Get("name")))
	case "/admin/disable", "/admin/enable":
		err = a.srv.SetUserDisabled(id, r.URL.Path == "/admin/disable")
	case "/admin/invite", "/admin/register-invite":
		if id == "" {
			id = "admin"
		}
		var pair Pairing
		var e error
		if r.URL.Path == "/admin/register-invite" {
			pair, e = a.srv.InviteRegistration()
		} else {
			pair, e = a.srv.InviteUser(id)
		}
		if e != nil {
			err = e
			break
		}
		// Never store an invitation in shared dashboard state, redirects or logs.
		if pair.Code == "" {
			fmt.Fprintf(w, `%s<main><h1>邀请新用户</h1><p>请受邀者在播放器选择「接受用户邀请」，粘贴链接后核对地址并设置自己的用户名和密码。链接只能使用一次，有效至 %s（服务器时间）。</p>`, adminHeader, time.Unix(pair.Expires, 0).Format("15:04:05 MST"))
		} else {
			fmt.Fprintf(w, `%s<main><h1>添加设备</h1><p>仅交给受邀者。使用一次后失效，有效至 %s（服务器时间）。</p><p>服务器地址 <code>%s</code></p><p>配对码 <strong>%s</strong></p>`, adminHeader, time.Unix(pair.Expires, 0).Format("15:04:05 MST"), html.EscapeString(a.srv.Base), html.EscapeString(pair.Code))
		}
		if code, e := qr.Encode(pair.Link, qr.M); e == nil {
			fmt.Fprintf(w, `<img alt="一次性邀请二维码" src="data:image/png;base64,%s">`, base64.StdEncoding.EncodeToString(code.PNG()))
		}
		fmt.Fprintf(w, `<label>一次性邀请链接<textarea readonly rows="4">%s</textarea></label><a href="/admin">返回管理页</a></main></body></html>`, html.EscapeString(pair.Link))
		return
	case "/admin/revoke":
		hash := r.PostForm.Get("hash")
		if raw, e := hex.DecodeString(hash); e != nil || len(raw) != 32 {
			http.Error(w, "设备标识无效", 400)
			return
		}
		err = a.srv.Revoke(hash)
	case "/admin/quota":
		limit, e := strconv.ParseUint(r.PostForm.Get("mb"), 10, 42)
		if e != nil {
			http.Error(w, "请输入非负整数容量", 400)
			return
		}
		err = a.srv.SetUserQuota(id, int64(limit)*1_000_000)
	case "/admin/space":
		var path string
		path, err = a.srv.BackupUser(id)
		if err == nil {
			fmt.Fprintf(w, `%s<main><h1>个人空间备份已校验</h1><p>已保存到服务器数据目录的 %s。请妥善保管，恢复时使用全新目录并重新配对设备。</p><a href="/admin">返回管理页</a></main></body></html>`, adminHeader, html.EscapeString(filepath.Base(path)))
			return
		}
	case "/admin/backup":
		_, err = a.srv.BackupWithRetention(a.srv.backupKeep)
	case "/admin/verify":
		backups, e := ListBackups(a.srv.dir)
		if e == nil {
			for _, b := range backups {
				if filepath.Base(b.Path) != id {
					continue
				}
				info, e := VerifyBackup(b.Path)
				if e == nil && info.Library == a.srv.Library {
					fmt.Fprintf(w, `%s<main><h1>备份校验通过</h1><p>%s · 修订 %d</p><a href="/admin">返回管理页</a></main></body></html>`, adminHeader, html.EscapeString(id), info.Revision)
					return
				}
			}
		}
		http.Error(w, "备份不存在、已损坏或不属于当前曲库", 400)
		return
	case "/admin/packages/delete":
		ids, e := a.srv.listValidPackageIDs()
		if e != nil || !slices.Contains(ids, id) {
			http.Error(w, "音源包不存在", 404)
			return
		}
		err = os.Remove(filepath.Join(a.srv.PackageDir(), id+".cloudysource"))
		if err == nil {
			a.srv.invalidatePkgCache()
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "操作未完成，请检查输入、对象状态与存储空间后重试", 400)
		return
	}
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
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

func adminButton(w io.Writer, csrf, action, name, value, label string) {
	fmt.Fprintf(w, `<form method="post" action="/admin/%s">%s<input type="hidden" name="%s" value="%s"><button>%s</button></form>`, action, csrf, name, html.EscapeString(value), label)
}

func (a *adminServer) renderDashboard(w http.ResponseWriter, sess adminSession) {
	csrf := `<input type="hidden" name="csrf" value="` + html.EscapeString(sess.csrf) + `">`
	m := a.metrics()
	fmt.Fprint(w, adminHeader, `<main><header><h1>私人云管理</h1>`)
	adminButton(w, csrf, "logout", "", "", "退出")
	fmt.Fprintf(w, `</header><p>运行中 · Server %s · 协议 %s · 已运行 %s</p><p>Go 堆 %.2f MB · %s</p><a href="/admin">刷新状态</a>`, m.Version, m.Protocol, time.Duration(m.UptimeSeconds)*time.Second, float64(m.HeapBytes)/1e6, html.EscapeString(m.Resources))
	fmt.Fprintf(w, `<section><h2>用户与设备</h2><p>先建立独立空间，再为该用户生成一次性邀请。禁用用户会暂停其访问。</p><form method="post" action="/admin/users">%s<input aria-label="用户名称" placeholder="用户名称" name="name" required maxlength="48"><button>创建用户</button></form>`, csrf)
	adminButton(w, csrf, "register-invite", "id", "", "邀请新用户")
	users, err := a.srv.Users()
	if err != nil {
		fmt.Fprint(w, "无法读取用户列表")
	}
	for _, u := range users {
		fmt.Fprintf(w, `<article><b>%s</b> `, html.EscapeString(u.Name))
		if u.Admin {
			fmt.Fprint(w, "管理员")
		}
		if rev, e := a.srv.UserRevision(u.ID); e == nil {
			fmt.Fprintf(w, " · 同步修订 %d", rev)
		}
		if u.Disabled {
			fmt.Fprint(w, " · 已禁用")
			adminButton(w, csrf, "enable", "id", u.ID, "恢复使用")
		} else {
			adminButton(w, csrf, "invite", "id", u.ID, "邀请配对")
			if !u.Admin {
				adminButton(w, csrf, "disable", "id", u.ID, "禁用")
			}
		}
		if used, quota, e := a.srv.UserStorage(u.ID); e == nil {
			fmt.Fprintf(w, `<details><summary>容量与备份 · 已用 %.2f MB</summary><p>按同步数据和操作标识计量，不含数据库索引。当前上限 %d 字节，0 表示不限。</p>
 <form method="post" action="/admin/quota">%s<input type="hidden" name="id" value="%s"><label>新上限（MB）<input type="number" min="0" step="1" required name="mb"></label><button>应用上限</button></form>`, float64(used)/1e6, quota, csrf, html.EscapeString(u.ID))
			adminButton(w, csrf, "space", "id", u.ID, "备份个人空间")
			fmt.Fprint(w, "</details>")
		}
		devices, e := a.srv.UserDevices(u.ID)
		if e != nil {
			fmt.Fprint(w, "<p>无法读取设备</p>")
		} else if len(devices) == 0 {
			fmt.Fprint(w, "<p>尚未添加设备</p>")
		}
		for _, h := range devices {
			label, _ := a.srv.DeviceName(h)
			if label == "" {
				label = "设备"
			}
			fmt.Fprintf(w, `<details><summary>%s · %s</summary>确认撤销这台设备？`, html.EscapeString(label), html.EscapeString(h[:min(12, len(h))]))
			adminButton(w, csrf, "revoke", "hash", h, "撤销授权")
			fmt.Fprint(w, "</details>")
		}
		fmt.Fprint(w, "</article>")
	}
	fmt.Fprintf(w, `</section><section><h2>共享音源</h2><p>上传后，已授权设备可以获取此签名包。请勿上传个人凭据。</p><form method="post" action="/admin/packages/upload" enctype="multipart/form-data">%s<input aria-label="签名音源包" type="file" name="pack" accept=".cloudysource" required><button>上传签名包</button></form>`, csrf)
	pkgs, err := a.srv.listValidPackageIDs()
	if err != nil {
		fmt.Fprint(w, "无法读取音源包")
	} else if len(pkgs) == 0 {
		fmt.Fprint(w, "<p>暂无共享音源</p>")
	}
	for _, id := range pkgs {
		fmt.Fprintf(w, `<details><summary>%s</summary>确认从共享目录移除？`, html.EscapeString(id))
		adminButton(w, csrf, "packages/delete", "id", id, "移除")
		fmt.Fprint(w, "</details>")
	}
	fmt.Fprint(w, `</section><section><h2>备份快照</h2>`)
	adminButton(w, csrf, "backup", "", "", "立即备份")
	backups, err := ListBackups(a.srv.dir)
	if err != nil {
		fmt.Fprint(w, "无法读取备份列表")
	} else if len(backups) == 0 {
		fmt.Fprint(w, "暂无备份")
	}
	for _, b := range backups[:min(10, len(backups))] {
		name := filepath.Base(b.Path)
		fmt.Fprintf(w, `<article>%s · %.1f KB `, html.EscapeString(name), float64(b.SizeBytes)/1024)
		adminButton(w, csrf, "verify", "id", name, "验证")
		fmt.Fprint(w, "</article>")
	}
	fmt.Fprint(w, `</section></main></body></html>`)
}
