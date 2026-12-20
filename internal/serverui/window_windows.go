package serverui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"
)

type state struct {
	disk         settingsFile
	diskErr      error
	firstRun     bool
	libraryFile  os.FileInfo
	migration    *cloud.MigrationPreview
	migrationErr error
	online       bool
	status       cloud.LocalStatus
	users        []cloud.User
	backups      []cloud.BackupInfo
	files        []string
	autorun      bool
}
type window struct {
	saved    settingsVersion
	diag     diagnostics
	location string
	win      *mygo.Window
	dir, exe string
	settings
	state
	page int
	appearance
	appearancePath                  string
	help, opaque                    bool
	busy                            bool
	password, name, notice, confirm string
	selected                        string
	space                           cloud.User
	usage                           cloud.SpaceUsage
	limit                           string
	devices                         []string
	deviceNames                     map[string]string
	invite                          cloud.Pairing
	code                            *ui.Bitmap
	preview                         cloud.BackupInfo
}

func Run(dir string, background bool) error {
	var root string
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		root = filepath.Join(base, "Cloudy Server")
	}
	dir, location, err := resolveLocation(dir, root)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	file, err := readSettingsFile(dir, background)
	if background && errors.Is(err, os.ErrNotExist) {
		return errors.New("请先在 Cloudy Server 中确认数据目录并启动服务")
	}
	if background && err != nil {
		return errors.New("无法读取数据目录中的 manager.json，请检查文件格式与权限")
	}
	w := &window{dir: dir, exe: exe, settings: file.cfg, saved: file.version, location: location, state: state{firstRun: true, disk: file, diskErr: err}}
	if background {
		if info, e := os.Stat(dir); e != nil || !info.IsDir() {
			return errors.New("请先在 Cloudy Server 中确认数据目录并启动服务")
		}
		if _, ok, _ := cloud.CallLocalStatus(dir); ok {
			return nil
		}
		return file.version.launch(dir, w.daemon(), file.cfg, "", nil, false)
	}
	if location == "" {
		root = dir
	}
	w.appearancePath = filepath.Join(root, "appearance.json")
	w.appearance = readAppearance(w.appearancePath)
	// This mostly static window needs no GPU swap chain. Keep an explicit
	// renderer override for diagnostics without changing the system setting.
	if os.Getenv("MYGO_GPU") == "" {
		_ = os.Setenv("MYGO_GPU", "0")
	}
	app := mygo.App
	app.SetName("Cloudy Server")
	app.WhenReady(func() {
		w.nativeTheme()
		w.opaque = mygo.Theme.Preferences().ReduceTransparency
		w.win = mygo.NewWindow(mygo.WindowOptions{Title: "Cloudy Server", Width: 680, Height: 648, MinWidth: 510, MinHeight: 450, Content: ui.View(w.view)})
		mygo.Theme.OnUpdated(func() {
			w.opaque = mygo.Theme.Preferences().ReduceTransparency
			w.win.Invalidate()
		})
		w.win.OnClose(func(e *mygo.CloseEvent) {
			if w.busy {
				e.PreventDefault()
				w.notice = "正在处理，请稍后关闭窗口"
				w.win.Invalidate()
			}
		})
		w.perform(nil)
	})
	return app.Run()
}
func (w *window) daemon() string { return filepath.Join(filepath.Dir(w.exe), "cloudyd.exe") }

func snapshot(dir, exe string) (s state, e error) {
	s.disk, s.diskErr = readSettingsFile(dir, false)
	s.firstRun = s.disk.version == (settingsVersion{})
	if s.firstRun {
		s.libraryFile, _ = setupDatabase(dir)
	}
	s.autorun = startup(exe, dir)
	s.files = sharedFiles(dir)
	s.backups, e = cloud.ListBackups(dir)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return s, e
	}
	s.status, s.online, e = cloud.CallLocalStatus(dir)
	if e != nil {
		// A failed JSON decode may still have populated the management URL.
		s.status = cloud.LocalStatus{}
		return s, e
	}
	if !s.online {
		s.migration, s.migrationErr = cloud.PreviewMigration(dir)
		return s, nil
	}
	// The control service can disappear after status but before users.
	// Never let a partially refreshed snapshot authorize opening a browser.
	s.users, s.online, e = cloud.LocalUsers(dir)
	if !s.online || e != nil {
		s.status.AdminAddr = ""
		s.users = nil
	}
	if !s.online {
		s.status = cloud.LocalStatus{}
		s.migration, s.migrationErr = cloud.PreviewMigration(dir)
	}
	return s, e
}

// A task runs away from the render thread. Only its completion closure mutates the window.
type task func() (func(), error)

func (w *window) perform(job task) {
	if w.busy {
		return
	}
	w.busy = true
	w.resetSelection()
	go func() {
		var apply func()
		var err error
		if job != nil {
			apply, err = job()
		}
		s, refreshErr := snapshot(w.dir, w.exe)
		if !s.online && s.migrationErr == nil {
			s.migrationErr = w.checkLocation()
		}
		mygo.RunOnMain(func() {
			w.busy = false
			w.updateState(s)
			if err != nil {
				w.notice = err.Error()
			} else if apply != nil {
				apply()
			}
			if refreshErr != nil {
				w.notice += " 无法读取完整状态，请检查服务版本及数据目录"
			}
			w.win.Invalidate()
		})
	}()
}

// A different window may have started the service. The password draft
// belonged to the stopped state and must not reappear on the next stop.
func (w *window) updateState(next state) {
	if w.online || next.online {
		w.password = ""
	}
	w.state = next
}

// perform refreshes the authenticated local status before applying this
// callback. A stale window must not open a port now owned by another server.
func (w *window) adminPageTask(open func(string) error) task {
	previous := w.status
	return func() (func(), error) {
		if err := w.checkLocation(); err != nil {
			return nil, err
		}
		return func() {
			switch {
			case !w.online || w.status.AdminAddr != webAddr:
				w.notice = "本机网页管理当前不可用，请核对服务状态。"
			case previous.AdminAddr != webAddr || previous.Library == "" || previous.Library != w.status.Library:
				w.notice = "服务对应的曲库已变化，请核对后重新打开网页管理。"
			case open("http://"+webAddr+"/admin") != nil:
				w.notice = "无法打开浏览器"
			}
		}, nil
	}
}

func (w *window) resetSelection() {
	if w.firstRun {
		w.password = ""
	}
	w.diag.local, w.diag.remote = "", ""
	w.notice = ""
	w.confirm = ""
	w.code = nil
	w.invite = cloud.Pairing{}
	w.preview = cloud.BackupInfo{}
	w.selected = ""
	w.space = cloud.User{}
	w.devices = nil
	w.deviceNames = nil
}
func (w *window) do(message string, fn func() error) {
	w.perform(func() (func(), error) { return func() { w.notice = message }, fn() })
}
func (w *window) pressed(c *ui.Context, id, label string, primary bool) bool {
	f := ui.Button
	if primary {
		f = ui.PrimaryButton
	}
	return f(c.Key(id), label).Radius(999).Height(36).Disabled(w.busy).Clicked()
}
func (w *window) confirmed(c *ui.Context, id, label string) bool {
	if w.confirm == id {
		if w.pressed(c, id, "确认"+label, false) {
			w.confirm = ""
			return true
		}
		if w.pressed(c, "cancel", "取消", false) {
			w.confirm = ""
		}
	} else if w.pressed(c, id, label, false) {
		w.confirm = id
	}
	return false
}
func hint(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(13).TextColor(c.Theme().TextMuted)
}
func heading(c *ui.Context, s string)  { ui.Text(c, s).FontSize(19).Bold().Padding(8, 0, 2, 0) }
func line(c *ui.Context, build func()) { ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(build) }
func (w *window) view(c *ui.Context) {
	w.pollCheck()
	t := *c.Theme()
	if w.Theme == 1 {
		t = *ui.LightTheme()
	} else if w.Theme == 2 {
		t = *ui.DarkTheme()
	}
	t.Font = "Microsoft YaHei UI"
	t.FontSize = 14
	t.Radius = 12
	t.Background, t.Text, t.Accent = ui.Hex("#ffffff"), ui.Hex("#1d1d1f"), ui.Oklch(0.6, 0.21, 24)
	if t.Dark {
		t.Background, t.Text, t.Accent = ui.Hex("#141416"), ui.Hex("#f5f5f7"), ui.Oklch(0.66, 0.2, 22)
	}
	t.AccentHover, t.AccentPressed, t.Focus = t.Accent.Alpha(.90), t.Accent.Alpha(.78), t.Accent
	t.AccentText = ui.Hex("#ffffff")
	c.SetTheme(&t)
	width, height := c.Size()
	padding, gap := float32(24), float32(14)
	if width < 600 || height < 550 {
		padding, gap = 14, 8
	}
	if w.help && c.Shortcut(0, ui.KeyEscape) {
		w.help = false
	}
	root := ui.Column(c).Fill().Padding(padding).Gap(gap)
	if w.useGlass(c) {
		root.LinearGradient(ui.LinearGradient{From: t.Accent.Alpha(.11), To: t.Background, Angle: 155, End: .45})
	}
	root.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "Cloudy Server").FontSize(24).Bold().Grow(1)
			status := "已停止"
			if w.online {
				status = "运行中"
			}
			if w.busy {
				status = "处理中…"
			}
			ui.Text(c, status).TextColor(t.TextMuted)
			if w.pressed(c, "refresh", "刷新", false) {
				w.perform(nil)
			}
			label := "部署帮助"
			if w.help {
				label = "返回"
			}
			if w.pressed(c, "help", label, false) {
				w.help = !w.help
				w.resetSelection()
			}
		})
		w.navigation(c)
		if w.notice != "" {
			ui.Text(c, w.notice).MaxLines(3).TextColor(t.Text).FontSize(13)
		}
		body := ui.Scroll(c.Key(fmt.Sprint("tab", w.page, w.space.ID, w.confirm == "upgrade", w.help, w.setupStep()))).Grow(1).MinHeight(0).Gap(gap).Padding(2, 8, 12, 2)
		w.transition(c, body)
		body.Children(func() {
			if w.help {
				w.deployment(c)
				return
			}
			switch w.page {
			case 0:
				w.overview(c)
			case 1:
				w.people(c)
			case 2:
				w.backup(c)
			case 3:
				w.share(c)
			case 4:
				w.appearanceView(c)
				heading(c, "数据与诊断")
				w.directory(c)
				line(c, func() {
					w.folder(c, "", "打开数据目录")
					w.folder(c, "logs", "查看日志")
				})
				heading(c, "开机启动")
				hint(c, "登录 Windows 后使用最近一次成功启动的配置，仅运行后台服务。网页管理将保持关闭。")
				label := "开启自动启动"
				if w.autorun {
					label = "关闭自动启动"
				}
				if w.settingsConflict() && !w.autorun {
					hint(c, "请先在概览中核对启动设置。")
				} else if w.firstRun && !w.autorun {
					hint(c, "成功启动一次并保存配置后，即可开启自动启动。")
				} else if w.pressed(c, "auto", label, false) {
					enabled := !w.autorun
					w.do("开机启动设置已更新", func() error { return setStartup(w.exe, w.dir, enabled) })
				}
				hint(c, "Windows 候选版  ·  协议 v1  ·  与安装包一同更新")
			}
		})
		hint(c, "关闭管理窗口后，已启动的服务会继续运行。")
	})
}
func (w *window) folder(c *ui.Context, sub, label string) {
	if w.pressed(c, "folder"+sub, label, false) {
		path := filepath.Join(w.dir, sub)
		if os.MkdirAll(path, 0700) != nil || mygo.Shell.OpenPath(path) != nil {
			w.notice = "无法打开目录，请检查权限"
		}
	}
}
func (w *window) overview(c *ui.Context) {
	if w.online {
		heading(c, "私人云正在运行")
		hint(c, fmt.Sprintf("%d 位用户   ·   %d 台设备   ·   %d 份备份", len(w.users), w.status.Devices, w.status.Backups))
		hint(c, "管理员曲库  "+w.status.Library)
		hint(c, fmt.Sprintf("同步记录共 %d 条   ·   各空间最高修订号 %d", w.status.Changes, w.status.Revision))
		line(c, func() {
			if w.confirmed(c, "stop", "停止服务") {
				w.do("服务已停止", func() error { return stop(w.dir) })
			}
			if w.status.AdminAddr == webAddr && w.pressed(c, "open", "打开网页管理", true) {
				w.perform(w.adminPageTask(mygo.Shell.OpenExternal))
			}
		})
		if w.status.AdminAddr == webAddr {
			hint(c, "本机网页管理已开启。停止服务后登录失效，重新启用需再次填写密码。")
		} else {
			hint(c, "当前没有本机网页管理入口。请先停止服务，填写管理密码后重新启动。")
		}
		if w.settingsConflict() {
			hint(c, "启动设置已在其他窗口更改或无法读取。停止服务后可重新核对。")
		} else {
			w.remoteCheck(c)
		}
		return
	}
	if w.settingsConflict() {
		w.settingsConflictView(c)
		return
	}
	if w.confirm == "upgrade" && w.migration != nil {
		w.migrationView(c)
		return
	}
	if w.firstRun && w.migration == nil {
		w.setupView(c)
		return
	}
	heading(c, "在本机启动私人云")
	if w.notice == "" {
		hint(c, "默认仅此电脑可连接，跨设备使用需先配置 HTTPS 反向代理。")
	}
	w.directory(c)
	if w.migrationErr != nil {
		hint(c, w.migrationErr.Error())
		return
	}
	w.serviceOptions(c)
	if w.migration != nil {
		if w.pressed(c, "migration", "预览旧库升级", true) {
			w.confirm = "upgrade"
		}
	} else if w.pressed(c, "start", "启动服务", true) {
		w.startService(nil)
	}
}
func (w *window) serviceOptions(c *ui.Context) {
	line(c, func() {
		ui.Text(c, "本机端口")
		if ui.TextInput(c.Key("port"), &w.Port).Label("同步端口").Width(90).Disabled(w.busy).Changed() {
			w.diag.local = ""
		}
		if w.pressed(c, "checkPort", "检查端口", false) {
			text, e := checkPorts(w.Port, w.password != "")
			if e != nil {
				text = e.Error()
			}
			w.diag.local = text
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "每 24 小时备份")
			ui.Switch(c.Key("daily"), &w.Daily).Label("自动备份开关").Disabled(w.busy)
		})
	})
	if w.diag.local != "" {
		hint(c, w.diag.local)
	}
	if ui.TextInput(c.Key("base"), &w.Base).Label("外部 HTTPS 根地址").Placeholder("可选 · 外部 HTTPS 根地址").Disabled(w.busy).Changed() {
		w.diag.remote = ""
	}
	w.remoteCheck(c)
	if ui.TextInput(c.Key("pass"), &w.password).Label("网页管理密码").Password().Placeholder("网页管理密码 · 留空关闭，启用需至少 12 个字符").Disabled(w.busy).Changed() {
		w.diag.local = ""
	}
	hint(c, "网页管理仅允许本机访问。密码只用于本次运行。")
}

func managed(ok bool, e error) error {
	if !ok {
		return errors.New("服务未运行，请刷新")
	}
	return e
}
func (w *window) people(c *ui.Context) {
	if !w.online {
		hint(c, "启动服务后，可邀请用户或为已有用户添加设备。")
		return
	}
	if w.space.ID != "" {
		w.spaceView(c)
		return
	}
	line(c, func() {
		if w.pressed(c, "register", "邀请新用户", true) {
			w.pair("")
		}
		hint(c, "对方可自行设置用户名和密码。")
	})
	if w.selected == "" && w.code != nil {
		hint(c, "请在播放器选择「私人云与同步 → 粘贴邀请链接」，再输入用户名和密码。")
		w.invitation(c)
	}
	heading(c, "直接创建用户")
	ui.Row(c).Gap(8).Children(func() {
		ui.TextInput(c.Key("name"), &w.name).Grow(1).MinWidth(0).Placeholder("新用户名称").Disabled(w.busy)
		if w.pressed(c, "add", "创建用户", false) {
			name := strings.TrimSpace(w.name)
			if name == "" {
				w.notice = "请填写用户名称"
				return
			}
			w.perform(func() (func(), error) {
				_, ok, e := cloud.LocalCreateUser(w.dir, name)
				return func() { w.name = ""; w.notice = "已创建，请在用户旁选择添加设备并分享邀请" }, managed(ok, e)
			})
		}
	})
	for _, u := range w.users {
		ui.Row(c.Key("user" + u.ID)).AlignItems(ui.Center).Gap(8).Children(func() {
			name := u.Name
			if u.Admin && u.Name != "管理员" {
				name += " · 管理员"
			}
			ui.Text(c, name).Grow(1).MinWidth(0).SingleLine().Tooltip(name)
			if w.pressed(c, "storage"+u.ID, "空间", false) {
				w.perform(w.loadSpace(u, ""))
			}
			if !u.Disabled {
				if w.pressed(c, "invite"+u.ID, "添加设备", false) {
					w.pair(u.ID)
				}
				if w.pressed(c, "devices"+u.ID, "设备", false) {
					w.perform(func() (func(), error) {
						ids, ok, e := cloud.LocalUserDevices(w.dir, u.ID)
						names, _, _ := cloud.LocalDeviceNames(w.dir)
						return func() { w.selected = u.ID; w.devices = ids; w.deviceNames = names }, managed(ok, e)
					})
				}
			}
			label := "禁用"
			if u.Disabled {
				label = "恢复"
			}
			if !u.Admin && w.confirmed(c, "disable"+u.ID, label) {
				w.do("用户状态已更新", func() error { return managed(cloud.LocalSetUserDisabled(w.dir, u.ID, !u.Disabled)) })
			}
		})
		if w.selected != u.ID {
			continue
		}
		if w.code != nil {
			w.invitation(c)
		} else if len(w.devices) == 0 {
			hint(c, "尚无授权设备")
		}
		for _, id := range w.devices {
			line(c, func() {
				name := w.deviceNames[id]
				if name == "" {
					name = "设备"
				}
				ui.Text(c, fmt.Sprintf("%.18s  %.12s…", name, id)).SingleLine().Tooltip(name)
				if w.confirmed(c, "revoke"+id, "撤销授权") {
					w.do("设备授权已撤销", func() error { return managed(cloud.CallLocalRevoke(w.dir, id)) })
				}
			})
		}
	}
}
func (w *window) invitation(c *ui.Context) {
	line(c, func() {
		ui.Image(c, w.code).Size(176, 176)
		ui.Column(c).Gap(8).Children(func() {
			if w.invite.Code != "" {
				ui.Text(c, w.invite.Code).Bold().FontSize(26)
			}
			hint(c, "单次有效，截止 "+time.Unix(w.invite.Expires, 0).Format("15:04:05"))
			if w.pressed(c, "copy", "复制邀请链接", true) {
				mygo.Clipboard.WriteText(w.invite.Link)
				w.notice = "已复制，请仅分享给受邀人"
			}
		})
	})
	hint(c, strings.SplitN(w.invite.Link, "#", 2)[0])
}

// The QR package's PNG renderer includes module scaling and the quiet zone.
// Code.Image exposes raw module coordinates even at the scaled bounds.
func inviteBitmap(link string) (*ui.Bitmap, error) {
	code, e := qr.Encode(link, qr.M)
	if e != nil {
		return nil, e
	}
	return ui.DecodeBitmap(code.PNG())
}
func (w *window) pair(id string) {
	w.perform(func() (func(), error) {
		var p cloud.Pairing
		var ok bool
		var e error
		if id == "" {
			p, ok, e = cloud.LocalInviteRegistration(w.dir)
			if ok && e == nil {
				if _, err := cloud.RegistrationBase(p.Link); err != nil {
					return nil, errors.New("用户邀请需要服务器根地址，请检查外部 HTTPS 地址")
				}
			}
		} else {
			p, ok, e = cloud.LocalInviteUser(w.dir, id)
		}
		if err := managed(ok, e); err != nil {
			return nil, err
		}
		code, e := inviteBitmap(p.Link)
		if e != nil {
			return nil, e
		}
		return func() {
			w.selected = id
			w.invite = p
			w.code = code
			time.AfterFunc(time.Until(time.Unix(p.Expires, 0)), func() {
				mygo.RunOnMain(func() {
					if w.invite.Link == p.Link {
						w.code = nil
						w.invite = cloud.Pairing{}
						w.selected = ""
						w.notice = "邀请已过期，请重新生成"
						w.win.Invalidate()
					}
				})
			})
		}, nil
	})
}
func (w *window) backup(c *ui.Context) {
	heading(c, "服务器备份")
	hint(c, "备份包含所有用户的数据库。停止服务后可恢复。恢复将替换现有数据，系统会先保存恢复前的副本。")
	if w.online && w.pressed(c, "backup", "立即备份", true) {
		w.do("备份已完成", func() error { _, ok, e := cloud.CallLocalBackup(w.dir, 0); return managed(ok, e) })
	}
	if len(w.backups) == 0 {
		hint(c, "还没有备份")
	}
	for _, b := range w.backups {
		line(c, func() {
			ui.Textf(c, "%s    %.1f MB", b.ModifiedAt.Format("2006-01-02 15:04:05"), float64(b.SizeBytes)/1e6)
			if w.pressed(c, "verify"+b.Path, "验证", false) {
				w.perform(func() (func(), error) {
					info, e := cloud.VerifyBackup(b.Path)
					return func() {
						w.preview = info
						w.notice = fmt.Sprintf("验证通过 · 修订 %d · %d 台设备 · %d 条变更", info.Revision, info.Devices, info.Changes)
					}, e
				})
			}
			if !w.online && w.preview.Path == b.Path && w.confirmed(c, "restore"+b.Path, "恢复") {
				w.do("已恢复，启动服务后生效", func() error {
					if _, ok, e := cloud.CallLocalStatus(w.dir); ok || e != nil {
						return errors.New("请先停止服务")
					}
					_, e := cloud.RestoreServerBackup(w.dir, b.Path, true)
					return e
				})
			}
		})
	}
}
