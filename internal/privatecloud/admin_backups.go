//go:build !android

package privatecloud

import (
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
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

func snapshotPages(n int) int { return max(1, (n+snapshotsPerPage-1)/snapshotsPerPage) }

// The distinguishing tail of a snapshot name; the full name is the tooltip.
func snapshotTail(name string) string {
	stem := []rune(strings.TrimSuffix(name, ".sqlite"))
	if len(stem) <= 8 {
		return name
	}
	return "…" + string(stem[len(stem)-8:]) + ".sqlite"
}

func (a *adminServer) verifySnapshot(w http.ResponseWriter, r *http.Request, id string) {
	ret := adminReturnFor(r, "/admin/backups")
	csrf := r.PostForm.Get("csrf")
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
				page := fmt.Sprintf("%s%d", adminBackupPrefix, i/snapshotsPerPage+1)
				a.respond(w, csrf, page, 200, adminToast(fmt.Sprintf("备份校验通过 · 修订 %d", info.Revision), false))
				return
			}
			break
		}
	}
	inner := `<p class="err" role="alert">` + adminIcon("warn") + `<span>备份不存在、已损坏或不属于当前曲库。</span></p><div class="acts"><a class="btn" href="` + html.EscapeString(ret) + `">返回备份列表</a>`
	if foundInList {
		// Safe idempotent retry only for a regular snapshot listed in adminSnapshots.
		inner += adminPostForm("verify", csrf, ret, "", "id", id) + `<button class="btn p">重新验证</button></form>`
	}
	a.respond(w, csrf, ret, http.StatusBadRequest, adminDialog("", "无法验证备份", ret, inner+`</div>`))
}
