//go:build !android

package privatecloud

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	adminBackupPrefix = "/admin/backups/"
	snapshotsPerPage  = 10
)

// Only regular server snapshots belong in web management. Never offer the
// personal space exports, recovery copies, temporary files or symbolic links.
func (a *adminServer) adminSnapshots() ([]BackupInfo, error) {
	entries, err := ListBackups(a.srv.dir)
	if err != nil {
		return nil, err
	}
	out := entries[:0]
	for _, b := range entries {
		info, e := os.Lstat(b.Path)
		if e == nil && info.Mode().IsRegular() {
			out = append(out, b)
		}
	}
	return out, nil
}

func (a *adminServer) backupHistory(w http.ResponseWriter, r *http.Request, sess adminSession) {
	raw := strings.TrimPrefix(r.URL.Path, adminBackupPrefix)
	page, err := strconv.Atoi(raw)
	if err != nil || page < 1 || strconv.Itoa(page) != raw || r.URL.RawPath != "" || r.URL.ForceQuery {
		adminError(w, http.StatusNotFound, "找不到该备份页。", "/admin#backups")
		return
	}
	snapshots, err := a.adminSnapshots()
	if err != nil {
		adminError(w, 500, "无法读取备份列表", "/admin#backups")
		return
	}
	// Check before multiplying an input page number by the page size.
	if page > snapshotPages(len(snapshots)) {
		adminError(w, http.StatusNotFound, "该备份页不存在或已被清理。", "/admin#backups")
		return
	}
	fmt.Fprintf(w, `%s<main class="dash-wrap"><header class="topbar glass-card"><div class="brand">%s<div class="brand-text"><h1>备份快照</h1><span>Cloudy Server</span></div></div><div class="topbar-actions"><a class="btn-link" href="/admin#backups">返回管理页</a></div></header><section class="glass-card panel">`, adminHeader, adminBrandIcon(32, "pg"))
	renderSnapshots(w, adminCSRF(sess), snapshots, page, fmt.Sprintf("%s%d", adminBackupPrefix, page))
	fmt.Fprint(w, `</section></main></body></html>`)
}

func snapshotPages(n int) int { return max(1, (n+snapshotsPerPage-1)/snapshotsPerPage) }

func renderSnapshots(w io.Writer, csrf string, list []BackupInfo, page int, returnTo string) {
	if len(list) == 0 {
		fmt.Fprint(w, `<div class="empty-state"><p>暂无备份</p><small>点击右上角「立即备份」即可生成并校验当前曲库的完整快照。</small></div>`)
		return
	}
	pages := snapshotPages(len(list))
	fmt.Fprintf(w, `<p class="muted-line">共 %d 份 · 第 %d / %d 页。仅显示服务器快照。恢复时请先停止服务，再使用本机管理窗口或命令行 -restore 参数。</p>`, len(list), page, pages)
	first := (page - 1) * snapshotsPerPage
	for _, b := range list[first:min(first+snapshotsPerPage, len(list))] {
		name := filepath.Base(b.Path)
		fmt.Fprintf(w, `<article class="snapshot"><div><span class="snap-name">%s</span><p>%s · %.1f KB</p></div>`, html.EscapeString(name), b.ModifiedAt.Format("2006-01-02 15:04:05 MST"), float64(b.SizeBytes)/1024)
		adminButton(w, csrf, "verify", "id", name, "验证", returnTo)
		fmt.Fprint(w, "</article>")
	}
	if pages > 1 {
		fmt.Fprint(w, `<nav class="pager" aria-label="备份分页">`)
		if page > 1 {
			fmt.Fprintf(w, `<a href="%s%d">上一页</a>`, adminBackupPrefix, page-1)
		}
		if page < pages {
			fmt.Fprintf(w, `<a href="%s%d">下一页</a>`, adminBackupPrefix, page+1)
		}
		fmt.Fprint(w, "</nav>")
	}
}

func (a *adminServer) verifySnapshot(w http.ResponseWriter, r *http.Request, id string) {
	ret := adminReturnFor(r, "/admin#backups")
	// Re-resolve the submitted name against the current directory listing. A
	// concurrent backup/prune may have changed the page since it was displayed.
	foundInList := false
	list, e := a.adminSnapshots()
	if e == nil {
		for i, b := range list {
			if filepath.Base(b.Path) != id {
				continue
			}
			foundInList = true
			info, e := VerifyBackup(b.Path)
			a.srv.maybeReleaseMem()
			if e == nil && info.Library == a.srv.Library {
				fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card ok-card"><h1>备份校验通过</h1><p class="target">%s · 修订 %d</p><div class="actions"><a href="%s%d">返回备份列表</a><a href="/admin">返回管理页</a></div></section></main></body></html>`, adminHeader, html.EscapeString(id), info.Revision, adminBackupPrefix, i/snapshotsPerPage+1)
				return
			}
			break
		}
	}
	w.WriteHeader(http.StatusBadRequest)
	fmt.Fprintf(w, `%s<main class="dialog-wrap"><section class="glass-dialog dialog-card danger-card"><h1>无法验证备份</h1><p role="alert">备份不存在、已损坏或不属于当前曲库。</p><div class="actions">`, adminHeader)
	if foundInList {
		// Safe idempotent retry only for a regular snapshot listed in adminSnapshots.
		adminButton(w, adminCSRF(adminSession{csrf: r.PostForm.Get("csrf")}), "verify", "id", id, "重新验证", ret)
	}
	fmt.Fprintf(w, `<a href="%s">返回备份列表</a>`, html.EscapeString(ret))
	if ret != "/admin" {
		fmt.Fprint(w, `<a href="/admin">返回管理页</a>`)
	}
	fmt.Fprint(w, `</div></section></main></body></html>`)
}
