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
	return w.checkLocationFor(w.dir)
}

func (w *window) checkLocationFor(expected string) error {
	if w.location == "" {
		return nil
	}
	dir, _, e := resolveLocation("", filepath.Dir(w.location))
	if e != nil || !strings.EqualFold(dir, expected) {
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
	_, apply, err := w.selectDirectoryWithState(dir)
	return apply, err
}

func (w *window) selectDirectoryWithState(dir string) (state, func(), error) {
	if w.location == "" || !localPath(dir) {
		return state{}, nil, errors.New("请选择本机专用数据目录")
	}
	// Only block switching if the old directory actually has a live, authenticated
	// service running (ok && e == nil) or autostart registered. A stale/corrupt
	// control channel or unreadable old directory must not trap the user.
	if _, ok, e := localStatus(w.dir); (ok && e == nil) || startup(w.exe, w.dir) {
		return state{}, nil, errors.New("请先停止服务并关闭自动启动")
	}
	dir = filepath.Clean(dir)
	if err := outsideInstall(dir, w.exe); err != nil {
		return state{}, nil, err
	}
	info, e := os.Stat(dir)
	if e != nil || !info.IsDir() {
		return state{}, nil, errors.New("无法读取所选目录")
	}
	freeBytes, e := checkDirectoryWritableAndSpace(dir)
	if e != nil {
		return state{}, nil, e
	}
	s, e := snapshot(dir, w.exe)
	if e != nil {
		return state{}, nil, e
	}
	if s.diskErr != nil {
		return state{}, nil, errors.New("所选目录的启动设置无效")
	}
	if s.migrationErr != nil {
		return state{}, nil, s.migrationErr
	}
	if e = os.MkdirAll(filepath.Dir(w.location), 0700); e != nil {
		return state{}, nil, e
	}
	data, e := json.Marshal(dir)
	if e != nil {
		return state{}, nil, e
	}
	tmp := w.location + "." + cloud.ID()
	defer os.Remove(tmp)
	if e = os.WriteFile(tmp, data, 0600); e != nil {
		return state{}, nil, e
	}
	if e = os.Rename(tmp, w.location); e != nil {
		return state{}, nil, e
	}
	return s, func() {
		w.resetSelection()
		w.help = false
		w.hasReturn = false
		w.clearLogs()
		w.defaultsDraftInit = false
		w.inviteInit = false
		w.packDraft = nil
		w.dir = dir
		w.settings, w.saved = s.disk.cfg, s.disk.version
		w.state = s
		w.name, w.password, w.startErr = "", "", ""
		w.page = 0
		msg := "已切换数据目录，原目录保持不变"
		if freeBytes < lowDiskSpaceBytes {
			msg = fmt.Sprintf("已切换数据目录，原目录保持不变。注意：所在磁盘可用空间不足 100 MB（剩余 %s），建议预留空间或更换目录。", formatBytes(int64(freeBytes)))
		}
		w.setNotice(msg)
	}, nil
}

func (w *window) directory(k *kit) {
	locked := w.online || w.autorun
	dir := rowSpec{label: "数据目录", value: w.dir}
	if locked {
		dir.desc = "更换前请先停止服务并关闭自动启动"
	}
	k.plainRow(dir, func() {
		if locked || w.location == "" {
			return
		}
		w.chooseDirectory(k)
	})
}

// settingsDirectory is the data folder on the settings page: the path under the
// name, with the middle left out when it is too long.
func (w *window) settingsDirectory(k *kit) {
	locked := w.online || w.autorun
	tail := ""
	if locked {
		tail = " · 更换前先停服务并关闭自启"
	}
	path := middleEllipsis(k.ctx(), w.dir, 12, max(120, w.contentWidth(k.ctx())-150-150*b2f(!locked && w.location != "")))
	k.detailRow("数据目录", path+tail, func() {
		if k.action("folder", "打开", nil, w.busy, false).Label("打开数据目录").Clicked() {
			w.openFolder("")
		}
		if !locked && w.location != "" {
			w.chooseDirectory(k)
		}
	})
}

func (w *window) chooseDirectory(k *kit) {
	if k.action("dir", "选择数据目录", nil, w.busy, false).Clicked() {
		w.performSwitch(func() (string, *state, func(), error) {
			paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.win, Title: "选择本机专用目录，原数据不会移动", Directory: true, CreateDirectories: true})
			if e != nil || len(paths) == 0 {
				return "", nil, nil, e
			}
			s, apply, e := w.selectDirectoryWithState(paths[0])
			if e != nil {
				return "", nil, nil, e
			}
			return filepath.Clean(paths[0]), &s, apply, nil
		})
	}
}

func (w *window) migrationView(k *kit) {
	p := w.migration
	c, tone := k.ctx(), k.p
	ui.Box(c).Height(14)
	k.card(func() {
		k.infoRow("数据目录", w.contentWidth(c), false, w.dir)
		k.infoRow("曲库标识", w.contentWidth(c), false, p.Library)
	})
	columns := 4
	if w.contentWidth(c) < 520 {
		columns = 2
	}
	ui.Grid(c.Key("migration-figures")).Columns(columns).Margin(12, 0, 0, 0).Padding(8, 0).Radius(14).Background(tone.hover).Children(func() {
		for _, s := range [...][2]string{{"修订", fmt.Sprint(p.Revision)}, {"变更", fmt.Sprintf("%d 条", p.Changes)}, {"设备", fmt.Sprintf("%d 台", p.Devices)}, {"大小", formatBytes(p.SizeBytes)}} {
			ui.Column(c.Key(s[0])).MinWidth(0).Padding(4, 16).Gap(2).Children(func() {
				ui.Text(c, s[0]).FontSize(12).TextColor(tone.muted).SingleLine()
				ui.Text(c, s[1]).FontSize(19).FontWeight(700).TextColor(tone.text).SingleLine()
			})
		}
	})
	k.section("升级说明", "")
	k.boxed(tone.hover, func() {
		k.fact(iconUsers, "原曲库和设备授权将归入管理员空间")
		k.fact(iconArchive, "升级前会在原目录保存并校验 pre-users-*.sqlite 备份")
	})
	ui.Box(c).Height(10)
	k.boxed(tone.warn.Alpha(0.10), func() {
		ui.Text(c, "升级后旧版服务无法直接打开新库").FontSize(13.5).FontWeight(700).TextColor(tone.warn)
		ui.Text(c, "需要回退时，请停止服务，在空目录还原升级前备份。").FontSize(13).TextColor(tone.warn).LineHeight(1.45)
	})
	ui.Row(c).Gap(8).Justify(ui.End).Margin(14, 0, 0, 0).Children(func() {
		if k.action("cancelUpgrade", "取消", nil, w.busy, false).Clicked() {
			w.confirm = ""
			w.password = ""
		}
		if k.primaryAction("confirmUpgrade", "确认升级并启动", nil, w.busy).Clicked() {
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
	w.upgrading = approved != nil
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
		if !first && password == "" && errors.Is(err, errSettingsChanged) {
			// Nothing was started; the page asks to reload the settings.
			return nil, err
		}
		return func() {
			if !w.firstRun {
				w.startErr = err.Error()
			}
			if first || password != "" {
				w.setupFailure(err, password != "")
				return
			}
			w.fail(err.Error())
		}, nil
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
