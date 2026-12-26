package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

type downloadDelete struct {
	open  bool
	track model.Track
	path  string
	items []download.Item
	busy  bool // files are being deleted
}

// confirmDeleteDownload asks before a file the listener downloaded leaves
// the disk. A file playing is left until another song is chosen.
func (a *app) confirmDeleteDownload(tr model.Track) {
	path := tr.LocalPath
	if path == "" {
		a.loadDownloads(false)
		for _, it := range a.dl.items {
			if it.Track.SameRecording(&tr) {
				path = it.Path
				break
			}
		}
	}
	if path == "" {
		a.toast = "没有找到这首歌的本地文件"
		a.redraw()
		return
	}
	if !a.inDownloads(path) {
		a.toast = "文件不在当前下载文件夹，已保留"
		a.redraw()
		return
	}
	if a.playingFile() == downloadPathKey(path) {
		a.toast = "这首歌正在播放，请先切歌再删除"
		a.redraw()
		return
	}
	if a.dl.deletion.busy {
		a.toast = "正在删除，请稍候"
		a.redraw()
		return
	}
	a.dl.deletion = downloadDelete{open: true, track: tr, path: path}
	a.redraw()
}

func (a *app) confirmDeleteSelectedDownloads() {
	items := a.downloadBatchItems()
	if len(items) == 0 {
		return
	}
	if a.dl.deletion.busy {
		a.toast = "正在删除，请稍候"
		a.redraw()
		return
	}
	a.dl.deletion = downloadDelete{open: true, items: items}
	a.redraw()
}

func (a *app) deleteDownload() {
	d := &a.dl.deletion
	if len(d.items) > 0 {
		a.deleteDownloadItems(d.items)
		return
	}
	if d.path == "" {
		d.open = false
		return
	}
	path, name := d.path, d.track.Name
	a.removeDownloads([]string{path}, func(_ map[string]bool, kept []error) {
		switch err := a.keepDownloads(); {
		case len(kept) > 0:
			a.toast = "没有删除“" + name + "”：" + deleteReason(kept[0])
		case err != nil:
			a.toast = "已删除文件，但下载记录没有保存"
		default:
			a.toast = "已从本地删除：" + name
		}
	})
}

// deleteDownloadItems deletes the chosen files, keeping one that is playing
// and any one the file system refuses. Its index entries go with the files.
func (a *app) deleteDownloadItems(items []download.Item) {
	paths := make([]string, len(items))
	for i := range items {
		paths[i] = items[i].Path
	}
	a.batch = batchSelection{}
	a.removeDownloads(paths, func(removed map[string]bool, kept []error) {
		n := len(removed)
		if err := a.keepDownloads(); err != nil {
			a.toast = fmt.Sprintf("已删除 %d 首，但下载记录没有保存", n)
		} else if len(kept) > 0 {
			a.toast = fmt.Sprintf("已删除 %d 首，%d 首未删除：%s", n, len(kept), deleteReasons(kept))
		} else {
			a.toast = fmt.Sprintf("已从本地删除 %d 首", n)
		}
	})
}

// playingFile is the file that plays, by downloadPathKey, or "": an online
// song may play from the one it was downloaded to.
func (a *app) playingFile() string {
	cur := a.pl.Current()
	if cur == nil {
		return ""
	}
	if cur.LocalPath != "" {
		return downloadPathKey(cur.LocalPath)
	}
	if st := a.pl.Stream(); st != nil && st.Path != "" {
		return downloadPathKey(st.Path)
	}
	return ""
}

// removeDownloads deletes the files at paths away from the window, which a
// slow disk would hold up, then takes those gone, by downloadPathKey, off
// the list and hands done what went and why the others stayed.
func (a *app) removeDownloads(paths []string, done func(removed map[string]bool, kept []error)) {
	d := &a.dl.deletion
	if d.busy {
		return
	}
	d.busy, d.open = true, false
	playing := a.playingFile()
	root := a.downloadFolder()
	a.redraw()
	a.offWindow(func() func() {
		removed := make(map[string]bool, len(paths))
		var kept []error
		folder, openErr := os.OpenRoot(root)
		if openErr == nil {
			defer folder.Close()
		}
		for _, path := range paths {
			key := downloadPathKey(path)
			if key == playing {
				kept = append(kept, errDownloadPlaying)
				continue
			}
			if openErr != nil {
				kept = append(kept, openErr)
				continue
			}
			if err := removeDownload(folder, path); err != nil {
				kept = append(kept, err)
				continue
			}
			removed[key] = true
		}
		return func() {
			d.busy = false
			if len(removed) > 0 {
				keep := make([]download.Item, 0, len(a.dl.items))
				for _, it := range a.dl.items {
					if !removed[downloadPathKey(it.Path)] {
						keep = append(keep, it)
					}
				}
				a.dl.items = keep
				a.dropOrigins(removed)
			}
			done(removed, kept)
			a.redraw()
		}
	})
}

// keepDownloads tells the player and the index of a.dl.items as changed.
func (a *app) keepDownloads() error {
	a.noteDownloads()
	return a.saveDownloads()
}

// runOffWindow, when set, stands in for a goroutine, for the tests.
var runOffWindow func(work func() func(), post func(func()))

// offWindow runs work away from the window, and what it returns back on it.
func (a *app) offWindow(work func() func()) {
	if runOffWindow != nil {
		runOffWindow(work, a.post)
		return
	}
	if a.win == nil {
		// No window to come back to (tests): at once.
		work()()
		return
	}
	go func() {
		done := work()
		a.post(done)
	}()
}

var errDownloadPlaying = errors.New("正在播放")
var errOutsideDownloads = errors.New("不属于当前下载文件夹中的音频")

// deleteReason says why a file could not be deleted.
func deleteReason(err error) string {
	switch {
	case errors.Is(err, errDownloadPlaying):
		return "正在播放"
	case errors.Is(err, errOutsideDownloads):
		return errOutsideDownloads.Error()
	case fileInUse(err):
		return "文件正被占用"
	case errors.Is(err, fs.ErrPermission):
		return "没有删除权限"
	case errors.Is(err, syscall.EROFS):
		return "磁盘只读"
	}
	return "系统拒绝删除"
}

// deleteReasons says why several could not, the most common first.
func deleteReasons(errs []error) string {
	count := map[string]int{}
	var order []string
	for _, err := range errs {
		r := deleteReason(err)
		if count[r]++; count[r] == 1 {
			order = append(order, r)
		}
	}
	if len(order) == 1 {
		return order[0]
	}
	slices.SortStableFunc(order, func(x, y string) int { return count[y] - count[x] })
	for i, r := range order {
		order[i] = fmt.Sprintf("%s %d 首", r, count[r])
	}
	return strings.Join(order, "，")
}

// fileInUse reports whether another program, or this one, holds the file:
// Windows' ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION and
// ERROR_USER_MAPPED_FILE.
func fileInUse(err error) bool {
	var no syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &no) && (no == 32 || no == 33 || no == 1224)
}

func (a *app) downloadDeleteDialog(c *ui.Context) {
	d := &a.dl.deletion
	a.dialog(c, "download-delete", 0.35, &d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(400).TextColor(ink.text)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			body := fmt.Sprintf("确定删除“%s”的本地文件吗？删除后需要重新下载。", d.track.Name)
			if len(d.items) > 0 {
				body = fmt.Sprintf("确定删除选中的 %d 首本地文件吗？删除后需要重新下载。", len(d.items))
			}
			dialogHeader(c, ink, "从本地删除", body, func() { d.open = false })
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					d.open = false
				}
				if dangerButton(c.Key("delete"), "删除", iconTrash, false).Clicked() {
					a.deleteDownload()
				}
			})
		})
	})
}
