package serverui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func resolveLocation(dir, root string) (string, string, error) {
	if dir != "" {
		abs, e := filepath.Abs(dir)
		return abs, "", e
	}
	file := filepath.Join(root, "location.json")
	raw, e := os.ReadFile(file)
	if errors.Is(e, os.ErrNotExist) {
		return filepath.Join(root, "data"), file, nil
	}
	if e != nil || json.Unmarshal(raw, &dir) != nil || !localPath(dir) {
		return "", file, errors.New("无法读取 Cloudy Server 数据目录设置，请检查 location.json")
	}
	return filepath.Clean(dir), file, nil
}
func localPath(dir string) bool {
	return filepath.IsAbs(dir) && !strings.HasPrefix(dir, `\\`) && len(filepath.VolumeName(dir)) == 2
}

// Never replace a missing custom volume with an empty library, or start a
// detached service from a window whose saved location has since changed.
func (w *window) checkLocation() error {
	if w.location == "" {
		return nil
	}
	dir, _, e := resolveLocation("", filepath.Dir(w.location))
	if e != nil || !strings.EqualFold(dir, w.dir) {
		return errors.New("数据目录设置已变化，请重新打开管理窗口")
	}
	if _, e = os.Stat(w.location); errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if info, e := os.Stat(dir); e != nil || !info.IsDir() {
		return errors.New("所选数据目录不可用，请检查磁盘或重新选择目录")
	}
	return nil
}

func (w *window) selectDirectory(dir string) (func(), error) {
	if w.location == "" || !localPath(dir) {
		return nil, errors.New("请选择本机专用数据目录")
	}
	if _, ok, e := cloud.CallLocalStatus(w.dir); ok || e != nil || startup(w.exe, w.dir) {
		return nil, errors.New("请先停止服务并关闭自动启动")
	}
	dir = filepath.Clean(dir)
	if err := outsideInstall(dir, w.exe); err != nil {
		return nil, err
	}
	info, e := os.Stat(dir)
	if e != nil || !info.IsDir() {
		return nil, errors.New("无法读取所选目录")
	}
	s, e := snapshot(dir, w.exe)
	if e != nil {
		return nil, e
	}
	if s.diskErr != nil {
		return nil, errors.New("所选目录的启动设置无效")
	}
	if s.migrationErr != nil {
		return nil, s.migrationErr
	}
	if e = os.MkdirAll(filepath.Dir(w.location), 0700); e != nil {
		return nil, e
	}
	data, e := json.Marshal(dir)
	if e != nil {
		return nil, e
	}
	tmp := w.location + "." + cloud.ID()
	defer os.Remove(tmp)
	if e = os.WriteFile(tmp, data, 0600); e != nil {
		return nil, e
	}
	if e = os.Rename(tmp, w.location); e != nil {
		return nil, e
	}
	return func() {
		w.dir = dir
		w.settings, w.saved = s.disk.cfg, s.disk.version
		w.state = s
		w.name, w.password = "", ""
		w.page = 0
		w.notice = "已切换数据目录，原目录保持不变"
	}, nil
}
func (w *window) directory(c *ui.Context) {
	hint(c, "数据目录  "+w.dir)
	if w.location == "" {
		return
	}
	if w.online || w.autorun {
		hint(c, "更换目录前，请先停止服务并关闭自动启动。")
		return
	}
	line(c, func() {
		if w.pressed(c, "dir", "选择数据目录", false) {
			w.perform(func() (func(), error) {
				paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.win, Title: "选择本机专用目录，原数据不会移动", Directory: true, CreateDirectories: true})
				if e != nil || len(paths) == 0 {
					return nil, e
				}
				return w.selectDirectory(paths[0])
			})
		}
		hint(c, "选择后立即保存目录，取消配置也会保留。原文件不移动。")
	})
}
func (w *window) migrationView(c *ui.Context) {
	p := w.migration
	heading(c, "旧版单用户数据库 · 升级预览")
	hint(c, w.dir)
	hint(c, "曲库  "+p.Library)
	hint(c, fmt.Sprintf("当前修订 %d   ·   %d 条变更   ·   %d 台授权设备   ·   %s", p.Revision, p.Changes, p.Devices, formatBytes(p.SizeBytes)))
	hint(c, "原曲库和设备授权将归入管理员空间。升级前会在原目录保存并校验 pre-users-*.sqlite 备份。")
	hint(c, "升级后旧版服务无法直接打开新库。需要回退时，请停止服务，在空目录还原升级前备份。")
	line(c, func() {
		if w.pressed(c, "cancelUpgrade", "取消", false) {
			w.confirm = ""
			w.password = ""
		}
		if w.pressed(c, "confirmUpgrade", "确认升级并启动", true) {
			w.startService(p)
		}
	})
}

func (w *window) startService(approved *cloud.MigrationPreview) {
	// Validate the draft before handing the one-run password to the worker.
	if w.busy || !w.checkStartOptions() {
		return
	}
	w.perform(w.startTask(approved))
}

func (w *window) startTask(approved *cloud.MigrationPreview) task {
	cfg, password, version := w.settings, w.password, w.saved
	w.password = ""
	first := w.firstRun && approved == nil
	return func() (func(), error) {
		err := w.checkLocation()
		if err == nil && first {
			err = w.checkSetupTarget()
		}
		if err == nil {
			err = version.launch(w.dir, w.daemon(), cfg, password, approved, true)
			if err == nil {
				return func() { w.saved = cfg.version() }, nil
			}
		}
		if err != nil && (first || password != "") {
			return func() { w.setupFailure(err, password != "") }, nil
		}
		return nil, err
	}
}

// The uninstaller removes the complete installation tree. Check filesystem
// identities as well as the selected path so junctions and 8.3 names cannot
// accidentally point user data inside that tree.
func outsideInstall(dir, exe string) error {
	root := filepath.Dir(exe)
	if strings.EqualFold(filepath.Base(root), "Server") {
		if info, err := os.Stat(filepath.Join(filepath.Dir(root), "Cloudy Music.exe")); err == nil && info.Mode().IsRegular() {
			root = filepath.Dir(root)
		}
	}
	unsafe := errors.New("请选择程序安装目录以外的数据目录，避免升级或卸载时丢失私人云数据")
	rootInfo, err := os.Stat(root)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for current := abs; ; current = filepath.Dir(current) {
		info, e := os.Stat(current)
		if e == nil {
			if os.SameFile(rootInfo, info) {
				return unsafe
			}
			real, e := filepath.EvalSymlinks(current)
			if e != nil {
				return e
			}
			for path := real; ; path = filepath.Dir(path) {
				actual, e := os.Stat(path)
				if e != nil {
					return e
				}
				if os.SameFile(rootInfo, actual) {
					return unsafe
				}
				if filepath.Dir(path) == path {
					break
				}
			}
			break
		}
		if !errors.Is(e, os.ErrNotExist) || filepath.Dir(current) == current {
			return e
		}
	}
	// Also reject a path lexically under the installation that resolves out
	// through an existing junction; cleanup could remove that entry.
	rel, e := filepath.Rel(root, abs)
	if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return unsafe
	}
	return nil
}
