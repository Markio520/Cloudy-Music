package serverui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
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
	defaults     cloud.ServerDefaults
	defaultsOK   bool
	approvals    []cloud.ApprovalRequest
	backups      []cloud.BackupInfo
	files        []string
	autorun      bool
	usageBytes   diskUsage
	freeBytes    uint64
	freeBytesOK  bool
	daemonWS     uint64
	daemonPriv   uint64
	daemonMemOK  bool
	recentErrors int
	recentWarns  int
}

type window struct {
	selectionID, logRequest                 uint64
	saved                                   settingsVersion
	diag                                    diagnostics
	location                                string
	win                                     *mygo.Window
	tray                                    *mygo.Tray
	quitting, closeAfterTask, reviewOptions bool
	dir, exe                                string
	settings
	state
	page                 int
	proxyOpen, guideOpen bool
	appearance
	appearancePath                  string
	help, opaque                    bool
	busy                            bool
	password, name, notice, confirm string
	setupErr                        string
	shownNotice                     string
	selected                        string
	editingBase                     bool
	baseDraft                       string
	space                           cloud.User
	usage                           cloud.SpaceUsage
	limit                           string
	devices                         []string
	deviceNames                     map[string]string
	memberDevices                   []cloud.AccountDevice
	policyUserID                    string
	policyLimit                     int
	policyUnlimited                 bool
	policyMode                      int
	policySelfRem                   bool
	policyAllowPwd                  bool
	passwordReset                   *cloud.PasswordReset
	inviteName                      string
	inviteLimit                     int
	inviteUnlimited                 bool
	inviteMode                      int
	inviteInit                      bool
	inviteMeta                      string
	defaultsDraftInit               bool
	defaultsDraftLimit              int
	defaultsDraftUnlimited          bool
	defaultsDraftMode               int
	defaultsDraftSelfRem            bool
	defaultsDraftAllowPwd           bool
	invite                          cloud.Pairing
	code                            *ui.Bitmap
	preview                         cloud.BackupInfo

	// On-demand logs & diagnostics state (capped at 64 KB).
	logTail      string
	logTruncated bool
	logLoaded    bool
	logErr       string
	logLevel     int

	// Deployment reverse-proxy template selection (0=Caddy, 1=Nginx).
	proxyTab  int
	packDraft *packDraft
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
	w := &window{dir: dir, exe: exe, settings: file.cfg, saved: file.version, location: location, state: state{firstRun: file.version == (settingsVersion{}), disk: file, diskErr: err}}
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
	if !app.RequestSingleInstanceLock() {
		return nil
	}
	app.OnSecondInstance(func(_ []string, _ string) {
		mygo.RunOnMain(w.showMain)
	})
	app.WhenReady(func() {
		w.nativeTheme()
		w.opaque = mygo.Theme.Preferences().ReduceTransparency
		w.win = mygo.NewWindow(mygo.WindowOptions{Title: "Cloudy Server", Width: 880, Height: 620, MinWidth: 510, MinHeight: 450, Content: ui.View(w.view)})
		w.syncTray()
		mygo.Theme.OnUpdated(func() {
			w.opaque = mygo.Theme.Preferences().ReduceTransparency
			w.win.Invalidate()
		})
		w.win.OnClose(func(e *mygo.CloseEvent) {
			if w.busy && w.diag.cancel == nil {
				e.PreventDefault()
				w.closeAfterTask = w.quitting || !w.MinimizeToTray || w.tray == nil
				w.win.Hide()
				return
			}
			if w.diag.cancel != nil {
				w.diag.cancel()
			}
			// Whether MinimizeToTray is enabled or disabled, closing the window
			// or quitting the tray NEVER stops background cloudyd.exe.
			if w.MinimizeToTray && !w.quitting && w.tray != nil {
				e.PreventDefault()
				w.win.Hide()
			}
		})
		w.perform(nil)
	})
	return app.Run()
}

func (w *window) showMain() {
	if w.win == nil {
		return
	}
	if w.win.IsMinimized() {
		w.win.Restore()
	}
	w.win.Show()
	w.win.Focus()
	mygo.App.Focus()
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
	s.usageBytes = measureDiskUsage(dir)
	s.freeBytes, s.freeBytesOK = queryFreeDiskSpace(dir)
	s.recentErrors, s.recentWarns = countRecentLogAlerts(dir)
	s.backups, e = cloud.ListBackups(dir)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return s, e
	}
	s.status, s.online, e = cloud.CallLocalStatus(dir)
	if e != nil {
		// A failed JSON decode may still have populated the management URL.
		s.status = cloud.LocalStatus{}
		s.online = false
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
		return s, e
	}
	if e == nil {
		if def, ok, err := cloud.LocalServerDefaults(dir); ok && err == nil {
			s.defaults = def
			s.defaultsOK = true
		}
		if list, ok, err := cloud.LocalApprovals(dir, cloud.ApprovalStatusPending); ok && err == nil {
			s.approvals = list
		}
	}
	s.daemonWS, s.daemonPriv, s.daemonMemOK = queryDaemonMemory(dir)
	return s, e
}

// A task runs away from the render thread. Only its completion closure mutates the window.
type task func() (func(), error)

func (w *window) perform(job task) {
	if job == nil {
		w.performSwitch(nil)
		return
	}
	w.performSwitch(func() (string, func(), error) {
		apply, err := job()
		return "", apply, err
	})
}

func (w *window) performSwitch(job func() (string, func(), error)) {
	if w.busy {
		return
	}
	w.busy = true
	if w.confirm != setupOptions && w.confirm != setupReview {
		w.confirm = ""
	}
	w.notice = ""
	oldDir := w.dir
	go func() {
		var nextDir string
		var apply func()
		var err error
		if job != nil {
			nextDir, apply, err = job()
		}
		targetDir := oldDir
		if err == nil && nextDir != "" {
			targetDir = nextDir
		}
		s, refreshErr := snapshot(targetDir, w.exe)
		if !s.online && s.migrationErr == nil {
			s.migrationErr = w.checkLocationFor(targetDir)
		}
		mygo.RunOnMain(func() {
			w.busy = false
			if err != nil {
				w.updateState(s)
				w.notice = err.Error()
			} else if apply != nil {
				if nextDir != "" {
					apply()
					w.state = s
				} else {
					w.updateState(s)
					apply()
				}
			} else {
				w.updateState(s)
			}
			if w.closeAfterTask && w.win != nil {
				w.closeAfterTask = false
				w.win.Close()
				return
			}
			if refreshErr != nil {
				w.notice += " 无法读取完整状态，请检查服务版本及数据目录"
			}
			if w.win != nil {
				w.win.Invalidate()
			}
		})
	}()
}

// Keep state refreshes, but discard page-specific results after navigation.
func (w *window) performSelection(job task) {
	id := w.selectionID
	w.perform(func() (func(), error) {
		apply, err := job()
		return func() {
			if id == w.selectionID && apply != nil {
				apply()
			}
		}, err
	})
}

func (w *window) loadLogs() {
	w.logRequest++
	request, dir := w.logRequest, w.dir
	go func() {
		text, trunc, err := readLogTail(dir)
		errMsg := ""
		if err != nil {
			errMsg = "无法读取日志文件，请检查数据目录权限"
		}
		mygo.RunOnMain(func() {
			if request != w.logRequest || dir != w.dir {
				return
			}
			w.logTail = text
			w.logTruncated = trunc
			w.logErr = errMsg
			w.logLoaded = true
			if w.win != nil {
				w.win.Invalidate()
			}
		})
	}()
}

// A different window may have started the service. The password draft
// belonged to the stopped state and must not reappear on the next stop.
func (w *window) updateState(next state) {
	if w.online || next.online {
		w.password = ""
	}
	if w.online != next.online || w.status.Library != next.status.Library {
		w.resetSelection()
	}
	if w.preview.Path != "" {
		valid := false
		for _, b := range next.backups {
			if w.preview.Path == b.Path && b.SizeBytes == w.preview.SizeBytes && b.ModifiedAt.Equal(w.preview.ModifiedAt) {
				valid = true
				break
			}
		}
		if !valid {
			w.preview = cloud.BackupInfo{}
			w.confirm = ""
		}
	}
	if !next.online {
		w.defaultsDraftInit = false
		w.inviteInit = false
	} else if next.defaultsOK && (!w.defaultsDraftInit || w.defaults != next.defaults) {
		w.syncDefaultsDraft(next.defaults)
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
	w.selectionID++
	if w.firstRun {
		w.password = ""
	}
	w.diag.local, w.diag.remote = "", ""
	w.notice = ""
	w.setupErr = ""
	w.confirm = ""
	w.editingBase = false
	w.baseDraft = ""
	w.code = nil
	w.invite = cloud.Pairing{}
	w.preview = cloud.BackupInfo{}
	w.selected = ""
	w.space = cloud.User{}
	w.devices = nil
	w.deviceNames = nil
	w.memberDevices = nil
	w.policyUserID = ""
	w.passwordReset = nil
	w.inviteMeta = ""
}

func (w *window) do(message string, fn func() error) {
	w.perform(func() (func(), error) { return func() { w.notice = message }, fn() })
}

func (w *window) copyWithNotice(text, msg string) {
	mygo.Clipboard.WriteText(text)
	w.notice = msg
}

func (w *window) adminUserID() string {
	for _, u := range w.users {
		if u.Admin && !u.Disabled {
			return u.ID
		}
	}
	if len(w.users) > 0 && !w.users[0].Disabled {
		return w.users[0].ID
	}
	return ""
}

func (w *window) restartService() {
	w.restartWith(w.settings)
}

func (w *window) restartWith(cfg settings) {
	dir, exe, version := w.dir, w.daemon(), w.saved
	if _, err := cfg.arguments(dir, ""); err != nil {
		w.notice = err.Error()
		return
	}
	w.perform(func() (func(), error) {
		if err := version.check(dir); err != nil {
			return nil, err
		}
		if err := stop(dir); err != nil {
			return nil, err
		}
		if err := version.launch(dir, exe, cfg, "", nil, true); err != nil {
			return nil, err
		}
		return func() {
			w.resetSelection()
			w.settings, w.saved = cfg, cfg.version()
			w.notice = "服务已重启。网页管理需重新填写密码开启。"
		}, nil
	})
}

func (w *window) view(c *ui.Context) {
	w.pollCheck()
	t := *c.Theme()
	if w.Theme == 1 {
		t = *ui.LightTheme()
	} else if w.Theme == 2 {
		t = *ui.DarkTheme()
	}
	p := paletteFor(t.Dark)
	t.Font = "Microsoft YaHei UI"
	t.FontSize = 14
	t.Radius = 12
	t.Background, t.Text, t.Accent = p.bg, p.text, p.accent
	t.AccentHover, t.AccentPressed, t.Focus = p.accent.Alpha(.90), p.accent.Alpha(.78), p.accent
	t.AccentText = white
	t.TextMuted = p.muted
	t.Border = p.hairline
	c.SetTheme(&t)

	width, _ := c.Size()
	narrow := width < 600
	nonSetupConfirm := w.confirm != "" && w.confirm != setupOptions && w.confirm != setupReview
	canEscape := !w.busy && (nonSetupConfirm || w.editingBase || (w.page == pagePeople && (w.selected != "" || w.space.ID != "" || w.code != nil)) || w.help)
	if canEscape && c.Shortcut(0, ui.KeyEscape) {
		switch {
		case nonSetupConfirm:
			w.confirm = ""
		case w.editingBase:
			w.editingBase = false
			w.baseDraft = ""
		case w.page == pagePeople && (w.selected != "" || w.space.ID != "" || w.code != nil):
			w.resetSelection()
		case w.help:
			w.selectPage(pageOverview)
		}
	}

	root := ui.Box(c).Fill().Background(p.pane).TextColor(p.text)
	if w.useGlass(c) {
		root.LinearGradient(ui.LinearGradient{From: p.accent.Alpha(.08), To: p.pane, Angle: 155, End: .42})
	}
	root.Children(func() {
		if narrow {
			ui.Column(c).Fill().Children(func() {
				w.compactNav(c, p)
				w.contentPane(c, p, true)
			})
		} else {
			ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
				w.sidebar(c, p)
				w.contentPane(c, p, false)
			})
		}
	})
	w.noticeOverlay(c, p)
}

// A status message floats above the page without moving the current control.
func (w *window) noticeOverlay(c *ui.Context, p palette) {
	const id = "server-status"
	if w.notice != w.shownNotice {
		w.shownNotice = w.notice
		if w.notice == "" {
			c.CloseToast(id)
		} else {
			msg := w.notice
			c.AddToast(ui.Toast{ID: id, Title: msg, Timeout: 4 * time.Second, OnClose: func() {
				if w.notice == msg {
					w.notice, w.shownNotice = "", ""
				}
			}})
		}
	}
	k := w.newKit(c, p)
	defer k.release()
	width, _ := c.Size()
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(16).AlignItems(ui.Center).Justify(ui.Start)
		for _, t := range toasts {
			toast := ui.ToastBase(c, t)
			root := toast.Root.Row().PassThrough().Gap(10).AlignItems(ui.Center).MaxWidth(min(width-32, 480)).
				Padding(10, 12, 10, 18).Radius(20).Background(p.pane).Border(0.5, p.cardEdge).
				Shadow(0, 6, 22, -4, ui.RGBA(0, 0, 0, 0.24))
			if w.Motion != 0 && !c.Preferences().ReduceMotion {
				root.Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Enter: &ui.Motion{Y: -6}, Exit: &ui.Motion{Y: -4}})
			}
			root.Children(func() {
				ui.Text(c, t.Title).FontSize(14).TextColor(p.text).Shrink(1).MinWidth(0).LineHeight(1.4)
				close := toast.CloseButton().Label("关闭提示").Cursor(ui.CursorPointer).Size(24, 24).Center().Radius(12)
				bg := ui.Transparent
				if close.Hovered() {
					bg = p.press
				}
				close.Background(k.tint(close, "hover", bg)).Children(func() {
					ui.Icon(c, iconClose).Size(13, 13).TextColor(p.muted)
				})
			})
		}
	})
}

func (w *window) refreshCurrentView() {
	if w.activePage() == pagePeople && w.code == nil {
		if w.space.ID != "" {
			draft := w.limit
			load := w.loadSpace(w.space, "")
			w.performSelection(func() (func(), error) {
				apply, err := load()
				return func() { apply(); w.limit = draft }, err
			})
			return
		}
		for _, u := range w.users {
			if u.ID == w.selected {
				w.performSelection(w.loadMember(u))
				return
			}
		}
	}
	w.perform(nil)
}

func (w *window) contentPane(c *ui.Context, p palette, narrow bool) {
	k := w.newKit(c, p)
	defer k.release()
	active := w.activePage()
	padH := float32(28)
	padV := float32(22)
	if narrow {
		padH, padV = 14, 14
	}
	scrollKey := fmt.Sprint("page", active, w.space.ID, w.selected, w.confirm == "upgrade", w.help, w.setupStep())
	body := ui.Scroll(c.Key(scrollKey)).Grow(1).MinWidth(0).MinHeight(0).Padding(padV, padH, padV, padH)
	w.transition(c, body)
	body.Children(func() {
		titleSize := float32(26)
		if narrow {
			titleSize = 20
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Margin(0, 0, 0, 4).Children(func() {
			ui.Text(c, navItems[active].label).FontSize(titleSize).FontWeight(700).TextColor(p.text).Grow(1).MinWidth(0).SingleLine()
			if w.help && k.action("help-back", "返回", iconBack, false, false).Clicked() {
				w.selectPage(pageOverview)
			}
			if k.action("refresh", "刷新", iconRefresh, w.busy, false).Clicked() {
				if active == pageLogs {
					w.loadLogs()
				}
				w.refreshCurrentView()
			}
		})
		if w.help {
			w.deployment(k)
			return
		}
		switch active {
		case pageOverview:
			w.overview(k)
		case pagePeople:
			w.people(k)
		case pageApprovals:
			w.approvalsView(k)
		case pageBackup:
			w.backup(k)
		case pageShare:
			w.share(k)
		case pageLogs:
			w.logsView(k)
		case pageSettings:
			w.settingsView(k)
		case pageHelp:
			w.deployment(k)
		}
	})
}

func (w *window) syncDefaultsDraft(d cloud.ServerDefaults) {
	w.defaultsDraftInit = true
	if d.DefaultDeviceLimit <= 0 {
		w.defaultsDraftUnlimited = true
		w.defaultsDraftLimit = 2
	} else {
		w.defaultsDraftUnlimited = false
		w.defaultsDraftLimit = d.DefaultDeviceLimit
	}
	w.defaultsDraftMode = approvalModeToIndex(d.DefaultApprovalMode)
	w.defaultsDraftSelfRem = d.DefaultAllowSelfRemove
	w.defaultsDraftAllowPwd = d.DefaultAllowPassword
}

func (w *window) currentDefaultsDraft() cloud.ServerDefaults {
	limit := w.defaultsDraftLimit
	if w.defaultsDraftUnlimited {
		limit = 0
	} else if limit < 1 {
		limit = 1
	}
	return cloud.ServerDefaults{
		PublicRegistration:     false,
		DefaultDeviceLimit:     limit,
		DefaultApprovalMode:    indexToApprovalMode(w.defaultsDraftMode),
		DefaultAllowSelfRemove: w.defaultsDraftSelfRem,
		DefaultAllowPassword:   w.defaultsDraftAllowPwd,
	}
}

func (w *window) saveDefaultsTask(d cloud.ServerDefaults) task {
	return func() (func(), error) {
		if err := managed(cloud.LocalSetServerDefaults(w.dir, d)); err != nil {
			return nil, err
		}
		return func() {
			w.defaults = d
			w.defaultsOK = true
			w.syncDefaultsDraft(d)
			w.inviteInit = false
			w.notice = "新成员默认规则已保存"
		}, nil
	}
}

func (w *window) settingsView(k *kit) {
	w.appearanceView(k)
	if w.online {
		if !w.defaultsDraftInit {
			if w.defaultsOK {
				w.syncDefaultsDraft(w.defaults)
			} else {
				w.syncDefaultsDraft(cloud.ServerDefaults{
					DefaultDeviceLimit:     2,
					DefaultApprovalMode:    cloud.ApprovalDevice,
					DefaultAllowSelfRemove: true,
					DefaultAllowPassword:   true,
				})
			}
		}
		draft := w.currentDefaultsDraft()
		dirty := !w.defaultsOK || draft != w.defaults
		k.group("新成员默认规则", func() {
			k.stateRow("公开注册", "仅管理员邀请", func() {
				off := false
				k.toggle("defaults-public-reg", "公开注册开关", &off, true)
			})
			k.row("默认设备上限", "", func() {
				k.stepper("defaults-limit", &w.defaultsDraftLimit, 1, 20, &w.defaultsDraftUnlimited, w.busy)
			})
			k.row("默认新设备审批", "", func() {
				k.pick("defaults-approval", "默认新设备审批", &w.defaultsDraftMode, "管理员审批", "已授权设备", "自主管理")
			})
			k.row("允许自行移除旧设备", "", func() {
				k.toggle("defaults-self-remove", "默认允许自行移除旧设备", &w.defaultsDraftSelfRem, w.busy)
			})
			k.row("允许自行设置密码", "", func() {
				k.toggle("defaults-allow-pwd", "默认允许自行设置密码", &w.defaultsDraftAllowPwd, w.busy)
			})
			k.detailRow("保存默认规则", "保存后立即应用于后续新加入的成员", func() {
				if k.primaryAction("save-defaults", "保存默认规则", nil, w.busy || !dirty).Clicked() {
					w.perform(w.saveDefaultsTask(draft))
				}
			})
		})
		k.foot("修改仅对后续新加入成员生效，已有成员保留各自设置。")
	}
	k.group("数据与诊断", func() {
		w.directory(k)
		k.row("日志文件夹", "在资源管理器中打开脱敏运行日志目录", func() {
			w.folder(k, "logs", "查看日志")
		})
	})
	k.group("启动", func() {
		if !w.autorun && (w.settingsConflict() || w.firstRun) {
			status := "保存配置后可用"
			if w.settingsConflict() {
				status = "请先核对启动设置"
			}
			k.stateRow("随 Windows 登录启动", status, nil)
			return
		}
		k.row("随 Windows 登录启动", "按上次成功启动的配置运行后台服务，网页管理保持关闭", func() {
			on := w.autorun
			if k.toggle("auto", "自动启动开关", &on, w.busy) {
				w.do("启动设置已更新", func() error { return setStartup(w.exe, w.dir, on) })
			}
		})
	})
}

func (w *window) folder(k *kit, sub, label string) {
	if k.action("folder"+sub, label, nil, w.busy, false).Clicked() {
		path := filepath.Join(w.dir, sub)
		if os.MkdirAll(path, 0700) != nil || mygo.Shell.OpenPath(path) != nil {
			w.notice = "无法打开目录，请检查权限"
		}
	}
}

func (w *window) overview(k *kit) {
	if w.online {

		adminID := w.adminUserID()
		port := strings.TrimSpace(w.Port)
		if port == "" {
			port = "19763"
		}
		syncScope := "127.0.0.1:" + port + " · 仅本机"
		if base, err := remoteBase(strings.TrimSpace(w.Base)); err == nil && base != "" {
			syncScope = "127.0.0.1:" + port + " · 外部 " + base
		}
		latestBackup := "暂无备份"
		var latestTime time.Time
		for _, b := range w.backups {
			if b.ModifiedAt.After(latestTime) {
				latestTime = b.ModifiedAt
			}
		}
		if !latestTime.IsZero() {
			latestBackup = latestTime.Format("2006-01-02 15:04:05")
		}
		ver := strings.TrimSpace(w.status.Version)
		if ver == "" {
			ver = cloud.ServerVersion
		}
		lastSync := "暂无同步"
		if raw := strings.TrimSpace(w.status.LastSyncAt); raw != "" {
			if ts, err := time.Parse(time.RFC3339, raw); err == nil {
				lastSync = ts.Local().Format("2006-01-02 15:04:05")
			} else {
				lastSync = raw
			}
		}
		k.group("运行状态", func() {
			k.stateRow("私人云正在运行", fmt.Sprintf("v%s · %d 位用户 · %d 台设备", ver, len(w.users), w.status.Devices), func() {
				k.confirm("restart", "重启", w.busy, w.restartService)
				k.confirm("stop", "停止服务", w.busy, func() {
					w.do("服务已停止", func() error { return stop(w.dir) })
				})
			})
			k.stateRow("同步地址", syncScope, nil)
			k.stateRow("数据目录", w.dir, nil)
			k.stateRow("数据与备份", fmt.Sprintf("%d 份备份 · %s · 修订 %d", w.status.Backups, formatBytes(w.usageBytes.dataBytes+w.usageBytes.backupBytes), w.status.Revision), nil)
			k.stateRow("最近同步", lastSync, nil)
			k.stateRow("最近备份", latestBackup, nil)
			if w.freeBytesOK {
				freeText := formatBytes(int64(w.freeBytes))
				if w.freeBytes < lowDiskSpaceBytes {
					k.warnRow("磁盘可用空间", fmt.Sprintf("剩余 %s（低于 100 MB，请及时清理）", freeText), nil)
				} else {
					k.stateRow("磁盘可用空间", freeText, nil)
				}
			}
			if w.daemonMemOK {
				k.stateRow("后台内存", fmt.Sprintf("工作集 %s · 私有 %s", formatBytes(int64(w.daemonWS)), formatBytes(int64(w.daemonPriv))), nil)
			}
			if w.recentErrors > 0 || w.recentWarns > 0 {
				k.warnRow("近期日志提醒", fmt.Sprintf("最近日志中有 %d 条错误、%d 条警告", w.recentErrors, w.recentWarns), func() {
					if k.action("jump-logs", "查看日志", iconTerminal, false, false).Clicked() {
						w.selectPage(pageLogs)
					}
				})
			}
		})
		k.group("常用操作", func() {
			k.row("本机播放器", "生成 5 分钟一次性凭证，客户端预览确认后再合并", func() {
				if k.action("pair-local-player", "一键连接", nil, w.busy || adminID == "", false).Clicked() {
					w.connectPlayer(adminID)
				}
			})
			k.row("添加手机或其他电脑", "在新设备扫码或粘贴完整链接", func() {
				w.inviteAction(k, "invite-overview", adminID, "扫码或复制链接")
			})
			if w.selected == adminID && adminID != "" && w.code != nil {
				k.block(func() { w.invitation(k) })
			}
		})
		k.group("网页管理", func() {
			if w.status.AdminAddr == webAddr {
				k.stateRow("本机地址", webAddr, func() {
					if k.action("open", "打开网页管理", nil, w.busy, false).Clicked() {
						w.perform(w.adminPageTask(mygo.Shell.OpenExternal))
					}
				})
			} else {
				k.plainRow(rowSpec{label: "本机访问", value: "未开启", desc: "停止服务后设置网页管理密码即可开启"}, nil)
			}
		})
		if w.settingsConflict() {
			k.group("启动设置提醒", func() {
				k.warnRow("设置已变化", "启动设置已在其他窗口更改或无法读取。停止服务后可重新核对。", nil)
			})
		}
		return
	}
	if w.settingsConflict() {
		w.settingsConflictView(k)
		return
	}
	if w.confirm == "upgrade" && w.migration != nil {
		w.migrationView(k)
		return
	}
	if w.firstRun && w.migration == nil {
		w.setupView(k)
		return
	}
	k.group("存储", func() {
		w.directory(k)
		if w.migrationErr != nil {
			k.warnRow("启动前检查", w.migrationErr.Error(), nil)
		}
	})
	if w.migrationErr != nil {
		return
	}
	w.serviceOptions(k)
	k.group("", func() {
		if w.migration != nil {
			k.detailRow("检测到旧版单用户数据库", "升级前请先预览并确认", func() {
				if k.action("migration", "预览旧库升级", nil, w.busy, false).Clicked() {
					w.confirm = "upgrade"
				}
			})
		} else {
			k.row("后台服务", "关闭管理窗口后服务将继续在后台运行", func() {
				if k.action("start", "启动服务", nil, w.busy, false).Clicked() {
					w.startService(nil)
				}
			})
		}
	})
}

func (w *window) serviceOptions(k *kit) {
	k.group("连接与备份", func() {
		k.row("本机端口", "同步服务监听端口（1024–65535，不可用 19764）", func() {
			if k.input("port", "同步端口", "19763", &w.Port, 96, false) {
				w.diag.local = ""
			}
			if k.action("checkPort", "检查端口", nil, w.busy, false).Clicked() {
				text, e := checkPorts(w.Port, w.password != "")
				if e != nil {
					text = e.Error()
				}
				w.diag.local = text
			}
		})
		if w.diag.local != "" {
			k.detailRow("端口检查", w.diag.local, nil)
		}
		k.row("外部 HTTPS 地址", "跨设备访问需配置 HTTPS 反向代理，留空仅限本机", func() {
			if k.input("base", "外部 HTTPS 根地址", "留空仅限本机", &w.Base, 240, false) {
				w.diag.remote = ""
			}
		})
		k.row("每 24 小时自动备份", "在后台定期生成并校验数据库快照", func() {
			k.toggle("daily", "自动备份开关", &w.Daily, w.busy)
		})
		w.retentionRow(k, "backup-keep")
		k.row("网页管理密码", "仅允许本机访问，密码仅本次运行有效", func() {
			if k.input("pass", "网页管理密码", "留空关闭 · 至少 12 位", &w.password, 220, true) {
				w.diag.local = ""
			}
		})
	})
	w.remoteCheck(k)
}

var backupKeepChoices = [...]int{3, 7, 14, 30}

func (w *window) retentionRow(k *kit, key string) {
	k.row("保留份数", "自动和手动备份均按此数量清理旧快照", func() {
		c := k.ctx()
		chosen := w.backupKeep()
		sel := ui.SelectBase(c.Key(key), &chosen)
		bg := ui.Transparent
		if sel.Open() || sel.Trigger.Hovered() {
			bg = k.p.hover
		}
		sel.Trigger.Cursor(ui.CursorPointer).Label("备份保留份数").Height(32).PaddingX(10).Gap(6).Radius(8).
			Background(bg).AlignItems(ui.Center).Disabled(w.busy).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 份", chosen)).FontSize(14).TextColor(k.p.muted)
			ui.Icon(c, iconDown).Size(13, 13).TextColor(k.p.muted).Rotate(180 * b2f(sel.Open()))
		})
		sel.Popup(func(panel ui.Element) {
			if !k.noMotion() {
				panel.Transition(ui.ElementTransition{Duration: 140 * time.Millisecond, Enter: &ui.Motion{Y: -4}})
			}
			panel.Width(132).Padding(6).Gap(1).Radius(16).Margin(6, 0, 0, 0).
				Background(k.p.pane).Border(0.5, k.p.cardEdge).
				Shadow(0, 10, 28, -6, ui.RGBA(0, 0, 0, 0.28)).Children(func() {
				for _, count := range backupKeepChoices {
					opt := sel.Item(count).Cursor(ui.CursorPointer).Height(34).PaddingX(10).Radius(10).AlignItems(ui.Center)
					fill := ui.Transparent
					if count == chosen {
						fill = k.p.accent.Alpha(0.10)
					} else if opt.Highlighted() {
						fill = k.p.hover
					}
					opt.Background(k.tint(opt, "item", fill))
					opt.Children(func() {
						ui.Text(c, fmt.Sprintf("%d 份", count)).FontSize(13).TextColor(k.p.text).Grow(1)
						if count == chosen {
							ui.Icon(c, iconCheck).Size(14, 14).TextColor(k.p.accent)
						}
					})
				}
			})
		})
		if sel.Trigger.Changed() {
			w.BackupKeep = chosen
		}
	})
}

func managed(ok bool, e error) error {
	if !ok {
		return errors.New("服务未运行，请刷新")
	}
	return e
}

func (w *window) people(k *kit) {
	if !w.online {
		k.group("", func() {
			k.detailRow("服务未运行", "启动服务后，可连接其他设备或邀请家人与朋友注册。", nil)
		})
		return
	}
	if w.space.ID != "" {
		w.spaceView(k)
		return
	}
	if w.selected != "" && w.code == nil {
		for _, u := range w.users {
			if u.ID == w.selected {
				w.memberDetails(k, u)
				return
			}
		}
	}
	adminID := w.adminUserID()
	hasBase := strings.TrimSpace(w.Base) != ""
	if !w.inviteInit {
		w.inviteInit = true
		if w.defaultsOK {
			if w.defaults.DefaultDeviceLimit <= 0 {
				w.inviteUnlimited = true
				w.inviteLimit = 2
			} else {
				w.inviteUnlimited = false
				w.inviteLimit = w.defaults.DefaultDeviceLimit
			}
			if w.defaults.DefaultAllowPassword {
				w.inviteMode = 0
			} else {
				w.inviteMode = 1
			}
		} else {
			w.inviteLimit = 2
			w.inviteUnlimited = false
			w.inviteMode = 0
		}
	}

	totalDevices := 0
	for _, u := range w.users {
		totalDevices += u.DeviceCount
	}
	k.group(fmt.Sprintf("家庭成员 · 共 %d 位，%d 台已授权设备", len(w.users), totalDevices), func() {
		for _, u := range w.users {
			u := u
			summary, warn := memberListSummary(u)
			k.memberRow(u.ID, userDisplayName(u), u.Admin, summary, warn, func() { w.openMember(u) })
		}
	})
	defaultLimitHint := "默认最多授权 2 台设备"
	if w.defaultsOK {
		if w.defaults.DefaultDeviceLimit <= 0 {
			defaultLimitHint = "默认不限设备数量"
		} else {
			defaultLimitHint = fmt.Sprintf("默认最多授权 %d 台设备", w.defaults.DefaultDeviceLimit)
		}
	}
	k.foot("新成员加入须经管理员邀请或同意，" + defaultLimitHint + "。")

	k.group("邀请新成员", func() {
		k.row("成员名称", "", func() {
			k.input("invite-name", "成员名称", "例如：小明（选填）", &w.inviteName, 200, false)
		})
		k.row("设备上限", "", func() {
			k.stepper("invite-limit", &w.inviteLimit, 1, 20, &w.inviteUnlimited, w.busy)
		})
		k.row("邀请方式", "", func() {
			k.pick("invite-mode", "邀请方式", &w.inviteMode, "可设密码", "仅配对")
		})
		desc := "生成 5 分钟有效的二维码、6 位配对码与一次性邀请链接"
		if !hasBase {
			desc = "当前仅配置本机地址；如需跨设备加入，请先在「外网与部署」配置外部 HTTPS 地址"
		}
		k.detailRow("一次性成员邀请", desc, func() {
			if !hasBase && k.action("setup-remote", "配置外网", iconExternal, w.busy, false).Clicked() {
				w.selectPage(pageHelp)
			}
			if k.primaryAction("invite-member", "生成邀请", iconPlus, w.busy).Clicked() {
				limit := w.inviteLimit
				if w.inviteUnlimited {
					limit = 0
				} else if limit < 1 {
					limit = 1
				}
				allowPwd := w.inviteMode == 0
				w.pairMember(cloud.MemberInviteOptions{
					Nickname:      strings.TrimSpace(w.inviteName),
					DeviceLimit:   &limit,
					AllowPassword: &allowPwd,
				})
			}
		})
	})

	if w.code != nil {
		title := "新成员邀请"
		if w.selected != "" {
			title = "设备邀请"
		}
		k.group(title, func() {
			k.block(func() { w.invitation(k) })
		})
	}

	k.group("更多操作", func() {
		k.row("连接我自己的其他设备", "生成当前管理员账号的一次性配对码与链接", func() {
			w.inviteAction(k, "invite-own", adminID, "邀请新设备")
		})
		k.row("手动添加", "创建成员空间后，可点开成员为其添加设备", func() {
			k.input("name", "新用户名称", "输入用户名", &w.name, 180, false)
			if k.action("add", "创建", iconPlus, w.busy, false).Clicked() {
				name := strings.TrimSpace(w.name)
				if name == "" {
					w.notice = "请填写用户名称"
					return
				}
				w.perform(func() (func(), error) {
					_, ok, e := cloud.LocalCreateUser(w.dir, name)
					return func() { w.name = ""; w.notice = "已创建，请点开成员后选择「添加设备」" }, managed(ok, e)
				})
			}
		})
	})
}
func (w *window) inviteAction(k *kit, key, id, label string) {
	hasBase := strings.TrimSpace(w.Base) != ""
	if !hasBase {
		label = "查看连接方式"
	}
	if k.action(key, label, nil, w.busy || id == "", false).Clicked() {
		if !hasBase {
			w.selectPage(pageHelp)
			return
		}
		w.pair(id)
	}
}
func (w *window) invitation(k *kit) {
	c := k.ctx()
	ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(156, 156).Radius(10).Background(white).Center().Shrink(0).Padding(6).Children(func() {
			ui.Image(c, w.code).Size(144, 144)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			if w.inviteMeta != "" {
				ui.Text(c, w.inviteMeta).FontSize(13.5).FontWeight(600).TextColor(k.p.text).SingleLine()
			}
			if w.invite.Code != "" {
				ui.Text(c, w.invite.Code).FontSize(26).FontWeight(700).TextColor(k.p.text)
			}
			ui.Text(c, "单次有效，截止 "+time.Unix(w.invite.Expires, 0).Format("15:04:05")).FontSize(12.5).TextColor(k.p.muted)
			ui.Text(c, strings.SplitN(w.invite.Link, "#", 2)[0]).FontSize(12).TextColor(k.p.faint).SingleLine()
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if w.invite.Code != "" && k.action("copy-code", "复制配对码", iconCopy, false, false).Clicked() {
					w.copyWithNotice(w.invite.Code, "已复制 6 位配对码")
				}
				if k.action("copy", "复制邀请链接", iconCopy, false, false).Clicked() {
					w.copyWithNotice(w.invite.Link, "已复制，请仅分享给受邀人")
				}
			})
		})
	})
}

func (w *window) inviteMemberTask(opts cloud.MemberInviteOptions) task {
	return func() (func(), error) {
		p, ok, e := cloud.LocalInviteMember(w.dir, opts)
		if ok && e == nil {
			if _, err := cloud.RegistrationBase(p.Link); err != nil {
				return nil, errors.New("用户邀请需要服务器根地址，请检查外部 HTTPS 地址")
			}
		}
		if err := managed(ok, e); err != nil {
			return nil, err
		}
		code, e := inviteBitmap(p.Link)
		if e != nil {
			return nil, e
		}
		limitLabel := "不限"
		if opts.DeviceLimit != nil && *opts.DeviceLimit > 0 {
			limitLabel = fmt.Sprintf("%d 台", *opts.DeviceLimit)
		}
		modeLabel := "可设密码"
		if opts.AllowPassword != nil && !*opts.AllowPassword {
			modeLabel = "仅配对"
		}
		meta := fmt.Sprintf("设备上限 %s · %s", limitLabel, modeLabel)
		if name := strings.TrimSpace(opts.Nickname); name != "" {
			meta = name + " · " + meta
		}
		return func() {
			w.selected = ""
			w.invite = p
			w.code = code
			w.inviteMeta = meta
			w.inviteName = ""
			w.scheduleInviteExpiry(p)
		}, nil
	}
}

func (w *window) pairMember(opts cloud.MemberInviteOptions) {
	w.resetSelection()
	w.performSelection(w.inviteMemberTask(opts))
}

func (w *window) scheduleInviteExpiry(p cloud.Pairing) {
	if w.win == nil {
		return
	}
	time.AfterFunc(time.Until(time.Unix(p.Expires, 0)), func() {
		mygo.RunOnMain(func() {
			if w.invite.Link == p.Link {
				w.code = nil
				w.invite = cloud.Pairing{}
				w.inviteMeta = ""
				w.selected = ""
				w.notice = "邀请已过期，请重新生成"
				if w.win != nil {
					w.win.Invalidate()
				}
			}
		})
	})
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
	w.resetSelection()
	w.performSelection(func() (func(), error) {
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
			w.inviteMeta = ""
			w.scheduleInviteExpiry(p)
		}, nil
	})
}

func (w *window) backup(k *kit) {
	if w.settingsConflict() {
		w.settingsConflictView(k)
	}
	k.group("存储与自动备份", func() {
		w.directory(k)
		k.row("每 24 小时自动备份", "重启或下次启动时生效", func() {
			k.toggle("backup-daily", "自动备份开关", &w.Daily, w.busy)
		})
		w.retentionRow(k, "backup-keep-page")
		dirty := w.Daily != w.disk.cfg.Daily || w.backupKeep() != w.disk.cfg.backupKeep()
		policyDesc := "保存后，自动备份设置在下次启动服务时生效。"
		if w.firstRun {
			policyDesc = "尚未生成启动配置文件，请在概览启动一次服务后再单独保存策略。"
		}
		k.detailRow("备份策略", policyDesc, func() {
			if k.action("save-backup", "保存策略", nil, w.busy || !dirty || w.settingsConflict() || w.firstRun, false).Clicked() {
				w.perform(w.saveBackupTask())
			}
		})

		k.stateRow("备份占用空间", formatBytes(w.usageBytes.backupBytes), nil)
		if w.online {
			k.row("手动备份", fmt.Sprintf("立即生成完整快照并保留最近 %d 份", w.backupKeep()), func() {
				if k.action("backup", "立即备份", nil, w.busy, false).Clicked() {
					keep := w.backupKeep()
					w.do("备份已完成", func() error { _, ok, e := cloud.CallLocalBackup(w.dir, keep); return managed(ok, e) })
				}
			})
		}
	})
	k.group("最近快照", func() {
		if len(w.backups) == 0 {
			k.row("暂无备份", "服务运行时可立即备份", nil)
			return
		}
		for _, b := range w.backups {
			label := b.ModifiedAt.Format("2006-01-02 15:04:05")
			size := formatBytes(b.SizeBytes)
			k.stateRow(label, size, func() {
				if k.action("verify"+b.Path, "验证", nil, w.busy, false).Clicked() {
					w.preview = cloud.BackupInfo{}
					w.performSelection(func() (func(), error) {
						info, e := cloud.VerifyBackup(b.Path)
						return func() {
							w.preview = info
							w.notice = fmt.Sprintf("验证通过 · 修订 %d · %d 台设备 · %d 条变更", info.Revision, info.Devices, info.Changes)
						}, e
					})
				}
				if w.online || w.preview.Path != b.Path {
					k.action("restore"+b.Path, "恢复", nil, true, false).Tooltip("停止服务并验证备份后可恢复")
				} else {
					k.confirm("restore"+b.Path, "恢复", w.busy, func() {
						w.preview = cloud.BackupInfo{}
						w.do("已恢复，启动服务后生效", func() error {
							if _, ok, e := cloud.CallLocalStatus(w.dir); ok || e != nil {
								return errors.New("请先停止服务")
							}
							_, e := cloud.RestoreServerBackup(w.dir, b.Path, true)
							return e
						})
					})
				}
			})
		}
	})
	if len(w.backups) > 0 && (w.online || w.preview.Path == "") {
		k.foot("停止服务并验证备份后可恢复")
	}
	if !w.online && w.preview.Path != "" {
		k.foot("恢复会替换所有成员的数据，系统将先保存当前副本。")
	}
}

func (w *window) logsView(k *kit) {
	if !w.logLoaded {
		w.logLoaded = true
		w.loadLogs()
	}
	k.group("诊断工具", func() {
		k.row("日志级别筛选", "仅按需读取最新 64 KB 脱敏日志尾部，不常驻大缓存", func() {
			k.pick("log-level", "日志级别筛选", &w.logLevel, "全部", "警告/错误", "仅错误")
		})
		k.row("操作", "复制摘要不含任何密码、配对码或 Token", func() {
			ui.Row(k.ctx()).Gap(6).Wrap().AlignItems(ui.Center).Justify(ui.End).Shrink(1).MinWidth(0).Children(func() {
				if k.action("log-refresh", "刷新日志", iconRefresh, false, false).Clicked() {
					w.loadLogs()
				}
				if k.action("log-copy-summary", "复制脱敏诊断摘要", iconCopy, false, false).Clicked() {
					w.copyWithNotice(w.diagnosticSummary(), "已复制脱敏诊断摘要")
				}
				w.folder(k, "logs", "打开日志目录")
			})
		})
	})
	title := "运行日志 · 已脱敏"
	if w.logTruncated {
		title = "运行日志 · 最近 64 KB · 已脱敏"
	}
	k.group(title, func() {
		if w.logErr != "" {
			k.warnRow("读取失败", w.logErr, nil)
			return
		}
		lines := filterLogLines(w.logTail, w.logLevel)
		if len(lines) == 0 {
			msg := "暂无日志记录"
			if w.logTail != "" {
				msg = "当前筛选级别下没有匹配日志"
			}
			k.stateRow(msg, filepath.Join("logs", "cloudyd.log"), nil)
			return
		}
		if len(lines) > 120 {
			lines = lines[len(lines)-120:]
		}
		k.block(func() {
			c := k.ctx()
			ui.Box(c).Padding(8).Children(func() {
				text := strings.Join(lines, "\n")
				ui.Column(c).Gap(6).Children(func() {
					if k.action("copy-logs", "复制当前日志", iconCopy, false, false).Clicked() {
						w.copyWithNotice(text, "已复制脱敏日志")
					}
					k.codeBlock("log-tail", text)
				})
			})
		})
	})
}

// A standalone server may have no adjacent player. Keep invitation pairing
// available in that case and for explicit non-default data directories.
func (w *window) connectPlayer(adminID string) {
	server := filepath.Dir(w.exe)
	player := filepath.Join(filepath.Dir(server), "Cloudy Music.exe")
	if w.location != "" && strings.EqualFold(filepath.Base(server), "Server") {
		if info, err := os.Lstat(player); err == nil && info.Mode().IsRegular() {
			cmd := exec.Command(player, "--preview-local-cloud")
			cmd.Dir = filepath.Dir(player)
			if err = cmd.Start(); err == nil {
				_ = cmd.Process.Release()
				w.notice = "请在播放器核对曲库，确认后才会同步。"
				return
			}
		}
	}
	w.pair(adminID)
}
