package serverui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	undo         []cloud.BackupInfo // made by restores, see cloud.ListRestorePoints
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
	closed                                  bool
	quitting, closeAfterTask, reviewOptions bool
	dir, exe                                string
	settings
	state
	page                      int
	hasReturn                 bool
	returnPage                int
	returnMember, returnQuery string
	returnInviting            bool
	proxyOpen, guideOpen      bool
	appearance
	appearancePath                  string
	help, opaque                    bool
	busy                            bool
	password, name, notice, confirm string
	noticeSeq, shownNoticeSeq       uint64
	setupErr                        string
	shownNotice                     string
	selected                        string
	editingBase                     bool
	baseDraft                       string
	editingProxies                  bool
	proxiesDraft                    string
	space                           cloud.User
	usage                           cloud.SpaceUsage
	limit                           string
	devices                         []string
	deviceNames                     map[string]string
	memberDevices                   []cloud.AccountDevice
	memberQuery, opening            string
	menuOpen, inviting              bool
	creating                        bool
	deleteID, deleteName            string
	renameDevID, renameDevName      string
	adapters                        []cloud.LANAdapter
	adaptersAt                      time.Time
	adaptersLoading                 bool
	adaptersRequest                 uint64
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
	settingsTab                     int
	invite                          cloud.Pairing
	inviteTimer                     *time.Timer
	code                            *ui.Bitmap
	preview                         cloud.BackupInfo

	// On-demand logs & diagnostics state (capped at 64 KB).
	logTail      string
	logTruncated bool
	logLoaded    bool
	logLoading   bool
	logErr       string
	logLevel     int

	// Deployment reverse-proxy template selection (0=Caddy, 1=Nginx).
	proxyTab  int
	packDraft *packDraft

	// startErr keeps why the service last failed to start, until it runs.
	startErr  string
	failed    bool // the running task ended in a failure
	upgrading bool // the running task upgrades an old database

	pollTimer, resetTimer *time.Timer
	polling               bool

	// The number being typed in the stepper named by stepKey.
	stepKey, stepText string
	memberRows        ui.ListState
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
		if _, ok, err := localStatus(dir); ok && err == nil {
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
	app.OnSecondInstance(func(args []string, cwd string) {
		mygo.RunOnMain(func() {
			w.showMain()
			if other := requestedDir(args, cwd); other != "" && !strings.EqualFold(other, w.dir) {
				w.setNotice("无法同时管理两个数据目录，此窗口仍在管理 " + w.dir)
			}
		})
	})
	app.SetWindowStateStore(windowSize{filepath.Join(root, "window.json")})
	app.WhenReady(func() {
		w.nativeTheme()
		w.opaque = mygo.Theme.Preferences().ReduceTransparency
		width, height := firstSize(mygo.Screen.PrimaryDisplay().WorkArea)
		w.win = mygo.NewWindow(mygo.WindowOptions{Title: "Cloudy Server", Width: width, Height: height, MinWidth: min(510, width), MinHeight: min(450, height), StateKey: "main", Content: ui.View(w.view)})
		w.syncTray()
		mygo.Theme.OnUpdated(func() {
			mygo.RunOnMain(func() {
				if w.closed || w.win == nil {
					return
				}
				w.opaque = mygo.Theme.Preferences().ReduceTransparency
				w.win.Invalidate()
			})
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
				w.releaseTransientMemory()
				w.win.Hide()
			}
		})
		w.win.OnClosed(w.cleanup)
		w.win.OnFocus(w.pollNow)
		w.win.OnShow(w.pollNow)
		w.win.OnRestore(w.pollNow)
		w.perform(nil)
	})
	app.OnQuit(w.cleanup)
	defer w.cleanup()
	return app.Run()
}

func (w *window) setNotice(msg string) {
	w.notice = msg
	if msg != "" {
		w.noticeSeq++
	}
}

func (w *window) effectivePort() string {
	if p := strings.TrimSpace(w.Port); p != "" {
		return p
	}
	return "19763"
}

func (w *window) stopInviteTimer() {
	if w.inviteTimer != nil {
		w.inviteTimer.Stop()
		w.inviteTimer = nil
	}
}

func (w *window) clearLogs() {
	w.logRequest++
	w.logTail = ""
	w.logTruncated = false
	w.logLoaded = false
	w.logLoading = false
	w.logErr = ""
}

func (w *window) releaseTransientMemory() {
	w.stopInviteTimer()
	w.clearLogs()
	w.code = nil
	w.invite = cloud.Pairing{}
	w.inviteMeta = ""
	w.passwordReset = nil
}

func (w *window) cleanup() {
	w.closed = true
	w.adaptersRequest++
	w.adaptersLoading = false
	w.stopInviteTimer()
	for _, t := range []*time.Timer{w.pollTimer, w.resetTimer} {
		if t != nil {
			t.Stop()
		}
	}
	if w.diag.cancel != nil {
		w.diag.cancel()
		w.diag.cancel = nil
	}
	if w.tray != nil {
		w.tray.Destroy()
		w.tray = nil
	}
}

func (w *window) showMain() {
	// Asking for the window takes back an earlier close that is still waiting.
	w.closeAfterTask, w.quitting = false, false
	if w.closed || w.win == nil {
		return
	}
	if w.win.IsMinimized() {
		w.win.Restore()
	}
	w.win.Show()
	w.win.Focus()
	mygo.App.Focus()
	if !w.busy {
		if w.activePage() == pageLogs {
			w.loadLogs()
		}
		w.refreshCurrentView()
	}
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
	s.undo, _ = cloud.ListRestorePoints(dir)
	s.status, s.online, e = localStatus(dir)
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
	w.performSwitch(func() (string, *state, func(), error) {
		apply, err := job()
		return "", nil, apply, err
	})
}

func (w *window) performSwitch(job func() (string, *state, func(), error)) {
	if w.busy {
		return
	}
	w.busy, w.upgrading = true, false
	if w.confirm != setupOptions && w.confirm != setupReview {
		w.confirm = ""
	}
	w.notice = ""
	w.failed = false
	oldDir := w.dir
	go func() {
		var nextDir string
		var preState *state
		var apply func()
		var err error
		if job != nil {
			nextDir, preState, apply, err = job()
		}
		targetDir := oldDir
		if err == nil && nextDir != "" {
			targetDir = nextDir
		}
		var s state
		var refreshErr error
		if err == nil && preState != nil {
			s = *preState
		} else {
			s, refreshErr = snapshot(targetDir, w.exe)
		}
		if !s.online && s.migrationErr == nil {
			s.migrationErr = w.checkLocationFor(targetDir)
		}
		mygo.RunOnMain(func() {
			if w.closed {
				return
			}
			w.busy = false
			if err != nil {
				w.updateState(s)
				w.fail(cloud.ErrorText(err))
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
			leave, reveal := w.afterTask()
			if leave && w.win != nil {
				w.win.Close()
				return
			}
			if refreshErr != nil {
				w.setNotice(strings.TrimSpace(w.notice + " 无法读取完整状态，请检查服务版本及数据目录"))
			}
			if reveal && w.win != nil {
				w.win.Show()
			}
			if w.win != nil {
				w.win.Invalidate()
			}
		})
	}()
}

// fail reports a failed task and keeps a waiting close from hiding it.
func (w *window) fail(msg string) {
	w.failed = true
	w.setNotice(msg)
}

// afterTask settles a close that waited for the task: the window leaves, or
// comes back to show what went wrong.
func (w *window) afterTask() (leave, reveal bool) {
	if !w.closeAfterTask {
		return false, false
	}
	w.closeAfterTask = false
	if w.failed {
		w.quitting = false
		return false, true
	}
	return true, false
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
	w.logLoaded = true
	w.logLoading = true
	request, dir := w.logRequest, w.dir
	go func() {
		text, trunc, err := readLogTail(dir)
		errMsg := ""
		if err != nil {
			errMsg = "无法读取日志文件，请检查数据目录权限"
		}
		mygo.RunOnMain(func() {
			if w.closed || request != w.logRequest || dir != w.dir {
				return
			}
			w.logTail = text
			w.logTruncated = trunc
			w.logErr = errMsg
			w.logLoaded = true
			w.logLoading = false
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
	if w.passwordReset != nil && w.passwordReset.Expires > 0 && time.Now().Unix() >= w.passwordReset.Expires {
		w.passwordReset = nil
	}
	if w.online != next.online || w.status.Library != next.status.Library {
		w.resetSelection()
		w.returnMember, w.returnQuery, w.returnInviting = "", "", false
	}
	if w.preview.Path != "" {
		valid := false
		for _, b := range slices.Concat(next.backups, next.undo) {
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
	if next.online {
		w.startErr = ""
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
				w.setNotice("本机网页管理当前不可用，请核对服务状态。")
			case previous.AdminAddr != webAddr || previous.Library == "" || previous.Library != w.status.Library:
				w.setNotice("服务对应的曲库已变化，请核对后重新打开网页管理。")
			case open("http://"+webAddr+"/admin") != nil:
				w.setNotice("无法打开浏览器")
			}
		}, nil
	}
}

func (w *window) resetSelection() {
	w.selectionID++
	w.stopInviteTimer()
	if w.firstRun {
		w.password = ""
	}
	w.diag.local, w.diag.remote = "", ""
	w.diag.localErr, w.diag.remoteErr = false, false
	w.notice = ""
	w.setupErr = ""
	w.confirm = ""
	w.editingBase = false
	w.baseDraft = ""
	w.editingProxies = false
	w.proxiesDraft = ""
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
	w.opening = ""
	w.menuOpen = false
	w.inviting = false
	w.creating = false
	w.deleteID, w.deleteName = "", ""
	w.renameDevID, w.renameDevName = "", ""
	w.stepKey = ""
}

func (w *window) do(message string, fn func() error) {
	w.perform(func() (func(), error) { return func() { w.setNotice(message) }, fn() })
}

func (w *window) copyWithNotice(text, msg string) {
	mygo.Clipboard.WriteText(text)
	w.setNotice(msg)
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
		w.setNotice(err.Error())
		return
	}
	w.editingBase = false
	w.baseDraft = ""
	w.editingProxies = false
	w.proxiesDraft = ""
	w.perform(func() (func(), error) {
		if err := version.check(dir); err != nil {
			return nil, err
		}
		if err := stop(dir); err != nil {
			return nil, err
		}
		if err := version.launch(dir, exe, cfg, "", nil, true); err != nil {
			return func() {
				w.startErr = err.Error()
				w.fail("原服务已停止，重新启动失败")
			}, nil
		}
		return func() {
			w.resetSelection()
			w.settings, w.saved = cfg, cfg.version()
			w.setNotice("服务已重启。网页管理需重新填写密码开启。")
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
	t.Radius = 8
	t.Background, t.Text, t.Accent = p.bg, p.text, p.accent
	t.AccentHover, t.AccentPressed, t.Focus = p.accent.Alpha(.90), p.accent.Alpha(.78), p.accent
	t.AccentText = white
	t.TextMuted = p.muted
	t.Border = p.hairline
	c.SetTheme(&t)

	width, _ := c.Size()
	narrow := width < 600
	nonSetupConfirm := w.confirm != "" && w.confirm != setupOptions && w.confirm != setupReview
	single := width < twoPaneWidth
	inPeople := w.activePage() == pagePeople
	overlay := w.code != nil || w.inviting || w.creating || w.deleteID != "" || w.renameDevID != "" || w.passwordReset != nil || w.menuOpen
	canEscape := overlay || !w.busy && (nonSetupConfirm ||
		w.editingBase || w.editingProxies ||
		(w.page == pageShare && w.packDraft != nil) ||
		(inPeople && (w.space.ID != "" || single && w.selected != "")) ||
		(w.activePage() == pageHelp && w.hasReturn))
	if canEscape && c.Shortcut(0, ui.KeyEscape) {
		switch {
		case w.menuOpen:
			w.menuOpen = false
		case w.code != nil:
			w.closeInvite()
		case w.creating:
			w.creating = false
		case w.deleteID != "":
			w.deleteID, w.deleteName = "", ""
		case w.renameDevID != "":
			w.renameDevID, w.renameDevName = "", ""
		case w.inviting:
			w.inviting = false
		case w.passwordReset != nil:
			w.passwordReset = nil
		case nonSetupConfirm:
			w.confirm = ""
		case w.editingBase:
			w.editingBase = false
			w.baseDraft = ""
		case w.editingProxies:
			w.editingProxies = false
			w.proxiesDraft = ""
		case w.page == pageShare && w.packDraft != nil:
			w.packDraft = nil
		case inPeople && w.space.ID != "":
			w.space = cloud.User{}
			w.confirm = ""
			w.notice = ""
		case inPeople && w.selected != "":
			w.resetSelection()
		case w.activePage() == pageHelp && w.hasReturn:
			w.returnFromHelp()
		}
	}

	root := ui.Box(c).Fill().Background(p.pane).TextColor(p.text)
	if w.useGlass(c) {
		alpha := float32(0.055)
		if p.dark {
			alpha = 0.10
		}
		root.LinearGradient(ui.LinearGradient{From: p.accent.Alpha(alpha), To: p.pane, Angle: 145, End: .55})
	}
	root.Children(func() {
		// A narrow window keeps the icon rail, so that the page keeps its height.
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			w.sidebar(c, p)
			w.contentPane(c, p, narrow)
		})
	})
	w.dialogs(c, p)
	w.noticeOverlay(c, p)
}

func noticeDotColor(msg string, p palette) ui.Color {
	for _, kw := range []string{"失败", "无法", "错误", "占用", "超时", "无效", "未通过", "异常"} {
		if strings.Contains(msg, kw) {
			return p.dangerFill
		}
	}
	for _, kw := range []string{"注意", "不足", "请先", "请填写", "请输入", "已过期", "已停止", "已拒绝", "已变化", "不可用", "高于"} {
		if strings.Contains(msg, kw) {
			return p.warn
		}
	}
	for _, kw := range []string{"已复制", "已完成", "已更新", "已保存", "已应用", "已允许", "已创建", "已恢复", "已重启", "已撤销", "已共享", "已导出", "已校验", "已生成", "已切换", "已载入", "已签名", "验证通过", "一致"} {
		if strings.Contains(msg, kw) {
			return p.ok
		}
	}
	return p.accent
}

// A status message floats at the bottom without occluding navigation or shifting controls.
func (w *window) noticeOverlay(c *ui.Context, p palette) {
	const id = "server-status"
	if w.notice != w.shownNotice || w.noticeSeq != w.shownNoticeSeq {
		w.shownNotice = w.notice
		w.shownNoticeSeq = w.noticeSeq
		if w.notice == "" {
			c.CloseToast(id)
		} else {
			msg, seq := w.notice, w.noticeSeq
			c.AddToast(ui.Toast{ID: id, Title: msg, Timeout: 4 * time.Second, OnClose: func() {
				if w.notice == msg && w.noticeSeq == seq {
					w.notice, w.shownNotice = "", ""
				}
			}})
		}
	}
	k := w.newKit(c, p)
	defer k.release()
	width, _ := c.Size()
	sideW := w.navWidth(width)
	shadowCol := ui.RGBA(0, 0, 0, 0.16)
	if p.dark {
		shadowCol = ui.RGBA(0, 0, 0, 0.44)
	}
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(16, 16, 18, sideW+16).AlignItems(ui.Center).Justify(ui.End)
		maxW := min(width-sideW-32, 480)
		for _, t := range toasts {
			toast := ui.ToastBase(c, t)
			root := toast.Root.Row().PassThrough().Gap(10).AlignItems(ui.Center).MaxWidth(maxW).
				Padding(10, 12, 10, 16).Radius(20).Background(p.surface).Border(1, p.toastEdge).
				Shadow(0, 8, 24, -4, shadowCol)
			if w.Motion != 0 && !c.Preferences().ReduceMotion {
				root.Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Enter: &ui.Motion{Y: 8}, Exit: &ui.Motion{Y: 6}})
			}
			root.Children(func() {
				ui.Box(c).Size(8, 8).Radius(999).Shrink(0).Background(noticeDotColor(t.Title, p))
				ui.Text(c, t.Title).FontSize(13.5).TextColor(p.text).Shrink(1).MinWidth(0).LineHeight(1.4)
				closeBtn := toast.CloseButton().Label("关闭提示").Cursor(ui.CursorPointer).Size(24, 24).Center().Radius(999)
				bg := ui.Transparent
				if closeBtn.Hovered() {
					bg = p.press
				}
				closeBtn.Background(k.tint(closeBtn, "hover", bg)).Children(func() {
					ui.Icon(c, iconClose).Size(13, 13).TextColor(p.muted)
				})
			})
		}
	})
}

func (w *window) refreshCurrentView() {
	if w.activePage() == pagePeople {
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
	if active == pagePeople && w.online {
		w.peoplePane(k, p)
		return
	}
	winW, _ := c.Size()
	padH := float32(28)
	padV := float32(20)
	padBottom := float32(88)
	if narrow {
		padH, padV = 14, 14
	} else if winW < 760 {
		padH, padV = 16, 18
	}
	scrollKey := fmt.Sprint("page", active, w.space.ID, w.selected, w.confirm == "upgrade", w.hasReturn, w.setupStep())
	body := ui.Scroll(c.Key(scrollKey)).Grow(1).MinWidth(0).MinHeight(0).Padding(padV, padH, padBottom, padH)
	w.paneBackground(c, p, body)
	w.transition(c, body)
	body.Children(func() {
		w.pageHead(k, active, narrow)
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

// contentWidth is the room a page has beside the navigation.
func (w *window) contentWidth(c *ui.Context) float32 {
	width, _ := c.Size()
	pad := float32(28)
	switch {
	case width < 600:
		pad = 14
	case width < 760:
		pad = 16
	}
	return width - w.navWidth(width) - 2*pad
}

// pageHead is the title row of a page with the actions that act on all of it.
func (w *window) pageHead(k *kit, active int, narrow bool) {
	c, p := k.ctx(), k.p
	title := navItems[active].label
	upgrading := active == pageOverview && !w.online && !w.settingsConflict() && w.confirm == "upgrade" && w.migration != nil
	if upgrading {
		title = "升级旧版数据库"
	}
	newPack := active == pageShare && w.packDraft != nil
	if newPack {
		title = "新建音源包"
	}
	titleSize := float32(24)
	if narrow {
		titleSize = 20
	}
	running := active == pageOverview && w.online
	ui.Row(c).AlignItems(ui.Center).Gap(8).Margin(0, 0, 0, 4).Children(func() {
		if newPack {
			if k.iconButton("pack-back", "返回音源列表", iconBack, w.busy).Clicked() {
				w.packDraft = nil
			}
		}
		if running {
			ui.Text(c, title).FontSize(titleSize).FontWeight(700).TextColor(p.text).SingleLine().Shrink(0)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Shrink(1).MinWidth(0).Margin(0, 0, 0, 4).Children(func() {
				ver := strings.TrimSpace(w.status.Version)
				if ver == "" {
					ver = cloud.ServerVersion
				}
				ui.Box(c).Size(8, 8).Radius(999).Shrink(0).Background(p.ok)
				ui.Text(c, "运行中 · v"+ver).FontSize(12.5).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
			})
			if w.confirm != "stop" {
				k.confirm("restart", "重启", w.busy, w.restartService)
			}
			if w.confirm != "restart" {
				k.confirm("stop", "停止服务", w.busy, func() {
					w.do("服务已停止", func() error { return stop(w.dir) })
				})
			}
		} else {
			ui.Text(c, title).FontSize(titleSize).FontWeight(700).TextColor(p.text).Grow(1).MinWidth(0).SingleLine()
		}
		if active == pageShare && !newPack {
			w.shareActions(k)
		}
		if active == pageHelp && w.hasReturn && k.toolAction("help-back", "返回", iconBack, false).Clicked() {
			w.returnFromHelp()
		}
		if newPack || upgrading {
			return
		}
		var refresh bool
		if running || active == pageShare {
			refresh = k.iconButton("refresh", "刷新", iconRefresh, w.busy).Clicked()
		} else {
			refresh = k.toolAction("refresh", "刷新", iconRefresh, w.busy).Clicked()
		}
		if refresh {
			if active == pageLogs {
				w.loadLogs()
			}
			w.refreshCurrentView()
		}
	})
	if running && w.confirm == "stop" {
		ui.Text(c, "停止后所有设备暂时无法同步").FontSize(13).TextColor(p.danger).Margin(6, 4, 0, 4)
	}
}

// paneBackground lifts a content column off the navigation; glass lets the
// window's tint show through it.
func (w *window) paneBackground(c *ui.Context, p palette, pane ui.Element) {
	bg := p.surface
	if p.dark {
		bg = p.pane
	}
	if w.useGlass(c) {
		bg = bg.Alpha(0.82)
	}
	pane.Background(bg)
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
	was, known := w.defaults, w.defaultsOK
	return func() (func(), error) {
		var err error
		if known {
			err = managed(cloud.LocalChangeServerDefaults(w.dir, was, d))
		} else {
			err = managed(cloud.LocalSetServerDefaults(w.dir, d))
		}
		if err != nil {
			return nil, err
		}
		return func() {
			if w.defaultsOK {
				w.syncDefaultsDraft(w.defaults)
			}
			w.inviteInit = false
			w.setNotice("新成员默认规则已保存")
		}, nil
	}
}

func (w *window) settingsView(k *kit) {
	ui.Box(k.ctx()).Height(14)
	k.pick("settings-tab", "设置分类", &w.settingsTab, false, "外观与窗口", "新成员规则", "数据与启动")
	ui.Box(k.ctx()).Height(14)
	switch w.settingsTab {
	case 1:
		w.defaultsView(k)
	case 2:
		w.dataView(k)
	default:
		w.appearanceView(k)
	}
}

func (w *window) defaultsView(k *kit) {
	if !w.online {
		k.card(func() {
			k.detailRow("服务未运行", "启动服务后，可修改新成员默认规则。", nil)
		})
		return
	}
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
	k.card(func() {
		k.stateRow("公开注册", "仅管理员邀请", func() {
			off := false
			k.toggle("defaults-public-reg", "公开注册开关", &off, true)
		})
		k.row("默认设备上限", "", func() {
			k.stepper("defaults-limit", &w.defaultsDraftLimit, 1, 1000, &w.defaultsDraftUnlimited, w.busy)
		})
		k.row("默认新设备审批", "", func() {
			k.pick("defaults-approval", "默认新设备审批", &w.defaultsDraftMode, w.busy, "管理员审批", "已授权设备", "成员自主")
		})
		k.row("允许自行移除旧设备", "", func() {
			k.toggle("defaults-self-remove", "默认允许自行移除旧设备", &w.defaultsDraftSelfRem, w.busy)
		})
		k.row("允许密码登录", "", func() {
			k.toggle("defaults-allow-pwd", "默认允许密码登录", &w.defaultsDraftAllowPwd, w.busy)
		})
	})
	c := k.ctx()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Margin(12, 4, 0, 4).Children(func() {
		ui.Text(c, "只影响之后加入的成员").FontSize(12.5).TextColor(k.p.muted).Grow(1).Shrink(1).MinWidth(0)
		if k.primaryAction("save-defaults", "保存默认规则", nil, w.busy || !dirty).Clicked() {
			w.perform(w.saveDefaultsTask(draft))
		}
	})
}

func (w *window) dataView(k *kit) {
	k.card(func() {
		w.settingsDirectory(k)
		k.row("运行日志", "", func() {
			w.folder(k, "logs", "查看日志")
		})
		if !w.autorun && (w.settingsConflict() || w.firstRun) {
			status := "保存配置后可用"
			if w.settingsConflict() {
				status = "请先核对启动设置"
			}
			k.stateRow("随 Windows 登录启动", status, nil)
			return
		}
		k.row("随 Windows 登录启动", "按上次启动配置运行，网页管理保持关闭", func() {
			on := w.autorun
			if k.toggle("auto", "自动启动开关", &on, w.busy) {
				w.do("启动设置已更新", func() error { return setStartup(w.exe, w.dir, on) })
			}
		})
	})
}

func (w *window) folder(k *kit, sub, label string) {
	if k.action("folder"+sub, label, nil, w.busy, false).Clicked() {
		w.openFolder(sub)
	}
}

func (w *window) openFolder(sub string) {
	path := filepath.Join(w.dir, sub)
	if os.MkdirAll(path, 0700) != nil || mygo.Shell.OpenPath(path) != nil {
		w.setNotice("无法打开目录，请检查权限")
	}
}

func (w *window) overview(k *kit) {
	if w.online {
		w.onlineOverview(k)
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
	if w.upgrading && w.busy {
		k.group("", func() {
			k.detailRow("正在升级数据库", "可能需要几分钟，请勿关机", func() {
				ui.Spinner(k.ctx()).Size(18, 18)
			})
		})
		return
	}
	if w.migrationErr != nil {
		k.group("存储", func() {
			w.directory(k)
			k.warnRow("启动前检查", w.migrationErr.Error(), nil)
		})
		return
	}
	// The one thing to do here comes first; the settings follow.
	ui.Box(k.ctx()).Height(14)
	k.card(func() {
		if w.migration != nil {
			k.detailRow("检测到旧版单用户数据库", "升级前请先预览并确认", func() {
				if k.primaryAction("migration", "预览旧库升级", nil, w.busy).Clicked() {
					w.confirm = "upgrade"
				}
			})
		} else {
			k.detailRow("服务未启动", "关闭管理窗口后服务继续在后台运行", func() {
				if k.primaryAction("start", "启动服务", nil, w.busy).Clicked() {
					w.startService(nil)
				}
			})
		}
		if w.startErr != "" {
			k.warnRow("上次启动失败", w.startErr, func() {
				if k.action("start-logs", "查看日志", iconTerminal, false, false).Clicked() {
					w.selectPage(pageLogs)
				}
			})
		}
		if w.unsavedSettings() {
			k.row("设置尚未保存", "", func() {
				if k.action("save-settings", "保存", nil, w.busy, false).Clicked() {
					w.saveSettings(w.settings, "启动设置已保存")
				}
			})
		}
	})
	k.group("数据与备份", func() {
		w.directory(k)
		w.dailyRow(k, "")
		w.retentionRow(k, "backup-keep", "自动和手动备份超出后清理旧快照")
	})
	k.group("连接设置", func() {
		w.connectionRows(k, true)
	})
	w.remoteCheck(k)
}

func (w *window) dailyRow(k *kit, desc string) {
	k.row("每 24 小时自动备份", desc, func() {
		k.toggle("daily", "自动备份开关", &w.Daily, w.busy)
	})
}

func (w *window) serviceOptions(k *kit) {
	k.group("连接与备份", func() {
		w.connectionRows(k, false)
		w.dailyRow(k, "在后台定期生成并校验数据库快照")
		w.retentionRow(k, "backup-keep", "自动和手动备份均按此数量清理旧快照")
	})
	w.remoteCheck(k)
}

// connectionRows are the start settings that say who can reach the service.
// brief keeps only the explanations that change what one would type.
func (w *window) connectionRows(k *kit, brief bool) {
	explain := func(full, short string) string {
		if brief {
			return short
		}
		return full
	}
	k.row("本机端口", explain("同步服务监听端口（1024–65535，不可用 19764）", "1024–65535，不可用 19764"), func() {
		if k.input("port", "同步端口", "19763", &w.Port, 96, false) {
			w.diag.local = ""
			w.diag.localErr = false
			w.setupErr = ""
		}
		if k.action("checkPort", "检查端口", nil, w.busy, false).Clicked() {
			text, e := checkPorts(w.Port, w.password != "")
			if e != nil {
				w.diag.local = e.Error()
				w.diag.localErr = true
			} else {
				w.diag.local = text
				w.diag.localErr = false
				w.setupErr = ""
			}
		}
	})
	if w.diag.local != "" {
		if w.diag.localErr {
			k.warnRow("端口检查", w.diag.local, nil)
		} else {
			k.okRow("端口检查", w.diag.local, nil)
		}
	}
	k.row("外部 HTTPS 地址", explain("跨网络访问需配置 HTTPS 反向代理，可留空", ""), func() {
		if k.input("base", "外部 HTTPS 根地址", "留空仅限本机", &w.Base, 240, false) {
			w.diag.remote = ""
			w.diag.remoteErr = false
			w.setupErr = ""
		}
	})
	k.row("可信代理", explain("反向代理来源 IP 或 CIDR，逗号分隔，留空不信任转发头", "IP 或 CIDR，逗号分隔"), func() {
		if k.input("trusted-proxies-opt", "可信代理", "留空关闭 · 如 127.0.0.1", &w.TrustedProxies, 240, false) {
			w.setupErr = ""
		}
	})
	if rawProxies := strings.TrimSpace(w.TrustedProxies); rawProxies != "" {
		if err := cloud.ValidateTrustedProxies(rawProxies); err != nil {
			k.warnRow("可信代理格式有误", err.Error(), nil)
		}
	}
	k.row("网页管理密码", explain("仅允许本机访问，密码仅本次运行有效", "仅本机可访问，本次运行有效"), func() {
		if k.input("pass", "网页管理密码", "留空关闭 · 建议至少 12 位", &w.password, 220, true) {
			w.diag.local = ""
			w.diag.localErr = false
			w.setupErr = ""
		}
	})
	if n := len([]rune(w.password)); n > 0 && n < 12 {
		k.warnRow("密码较短", "建议至少 12 位，仍可继续使用。", nil)
	}
}

var backupKeepChoices = [...]int{3, 7, 14, 30}

func (w *window) retentionRow(k *kit, key, desc string) {
	k.row("保留份数", desc, func() {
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
			panel.Width(132).Padding(6).Gap(1).Radius(14).Margin(6, 0, 0, 0).
				Background(k.p.surface).Border(0.5, k.p.cardEdge).
				Shadow(0, 10, 28, -6, ui.RGBA(0, 0, 0, 0.28)).Children(func() {
				for _, count := range backupKeepChoices {
					opt := sel.Item(count).Cursor(ui.CursorPointer).Height(34).PaddingX(10).Radius(8).AlignItems(ui.Center)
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

// people covers the stopped service; peoplePane draws the running one.
func (w *window) people(k *kit) {
	k.group("", func() {
		k.detailRow("服务未运行", "启动服务后，可连接其他设备或邀请家人与朋友注册。", nil)
	})
}

func (w *window) inviteAction(k *kit, key, id, label string) {
	hasBase := w.reachable()
	if !hasBase {
		label = "连接方式"
	}
	if k.action(key, label, nil, w.busy || id == "", false).Clicked() {
		if !hasBase {
			w.openHelpShortcut()
			return
		}
		w.pair(id)
	}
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
			w.inviting = false
			w.invite = p
			w.code = code
			w.inviteMeta = meta
			w.inviteName = ""
			w.scheduleInviteExpiry(p)
		}, nil
	}
}

func (w *window) pairMember(opts cloud.MemberInviteOptions) {
	w.closeInvite()
	w.performSelection(w.inviteMemberTask(opts))
}

func (w *window) scheduleInviteExpiry(p cloud.Pairing) {
	w.stopInviteTimer()
	if w.win == nil || w.closed {
		return
	}
	d := time.Until(time.Unix(p.Expires, 0))
	if d < 0 {
		d = 0
	}
	w.inviteTimer = time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			if w.closed {
				return
			}
			if w.invite.Link == p.Link {
				w.inviteTimer = nil
				w.code = nil
				w.invite = cloud.Pairing{}
				w.inviteMeta = ""
				w.setNotice("邀请已过期，请重新生成")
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

// pair issues a device invitation and keeps the page behind it as it was.
func (w *window) pair(id string) {
	w.closeInvite()
	w.confirm = ""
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
			w.invite = p
			w.code = code
			w.inviteMeta = ""
			if u, ok := w.memberByID(id); ok {
				w.inviteMeta = "添加设备 · " + userDisplayName(u)
			}
			w.scheduleInviteExpiry(p)
		}, nil
	})
}

func restoredNotice(info cloud.BackupInfo) string {
	if !info.StaleDevices {
		return "已恢复，启动服务后生效"
	}
	return "已恢复，启动服务后生效。在该备份之后同步过的设备会停止同步，本机歌单不受影响；如需撤销，请恢复列表中的「恢复前副本」"
}

func (w *window) backup(k *kit) {
	if w.settingsConflict() {
		if w.online {
			k.group("启动设置提醒", func() {
				k.warnRow("设置已变化", "启动设置已在其他窗口更改或无法读取。停止服务后可重新核对并保存备份策略。", nil)
			})
		} else {
			w.settingsConflictView(k)
		}
	}
	k.group("快照", func() {
		if len(w.backups) == 0 {
			k.detailRow("暂无备份记录", "服务运行时可点击下方「立即备份」生成完整快照。", nil)
		}
		for i, b := range slices.Concat(w.backups, w.undo) {
			label := dayTime(b.ModifiedAt, "15:04:05", "2006-01-02 15:04:05")
			size := formatBytes(b.SizeBytes)
			if i >= len(w.backups) {
				size = "恢复前副本 · " + size
			}
			k.plainRow(rowSpec{label: label, desc: size}, func() {
				if k.action("verify"+b.Path, "验证", nil, w.busy, false).Clicked() {
					w.preview = cloud.BackupInfo{}
					dir, online := w.dir, w.online
					w.performSelection(func() (func(), error) {
						info, e := cloud.VerifyBackup(b.Path)
						if e == nil && !online {
							if p, err := cloud.RestoreServerBackup(dir, b.Path, false); err == nil {
								info.MissingRecord = p.MissingRecord
							}
						}
						return func() {
							w.preview = info
							w.setNotice(fmt.Sprintf("验证通过 · 修订 %d · %d 台设备 · %d 条变更", info.Revision, info.Devices, info.Changes))
						}, e
					})
				}
				// While the service runs nothing can be restored; the footnote says how.
				if w.online {
					return
				}
				if w.preview.Path != b.Path {
					k.action("restore"+b.Path, "恢复", nil, true, false).Tooltip("停止服务并验证备份后可恢复")
				} else if k.softDangerAction("restore"+b.Path, "恢复", nil, w.busy).Clicked() {
					w.confirm = "restore" + b.Path
				}
			})
		}
	})
	if len(w.backups)+len(w.undo) > 0 && (w.online || w.preview.Path == "") {
		k.foot("停止服务并验证备份后可恢复")
	}
	k.group("自动备份", func() {
		daily, keep := w.Daily, w.BackupKeep
		k.row("每 24 小时自动备份", "", func() {
			k.toggle("backup-daily", "自动备份开关", &w.Daily, w.busy)
		})
		w.retentionRow(k, "backup-keep-page", "自动和手动备份均按此数量清理旧快照")
		if w.backupPending() {
			k.detailRow("重启服务后生效", "", func() {
				k.confirm("restart-backup", "重启", w.busy || w.settingsConflict(), w.restartService)
			})
		}
		if daily != w.Daily || keep != w.BackupKeep {
			w.saveBackupChoice(daily, keep)
		}
		k.stateRow("备份占用空间", formatBytes(w.usageBytes.backupBytes), nil)
		if w.firstRun {
			k.detailRow("尚未生成启动配置文件", "备份设置在首次启动服务时写入。", nil)
		}
		if w.online {
			k.row("手动备份", "", func() {
				label := "立即备份"
				if w.busy {
					label = "处理中…"
				}
				if k.primaryAction("backup", label, nil, w.busy).Clicked() {
					keep := w.backupKeep()
					w.do("备份已完成", func() error {
						_, ok, e := cloud.CallLocalBackup(w.dir, keep)
						if err := managed(ok, e); err != nil {
							return err
						}
						invalidateDiskUsageCache(w.dir)
						return nil
					})
				}
			})
		}
	})
}

// saveBackupChoice writes a backup preference as soon as it changes. Before
// the first start, or with a settings conflict, it stays a draft in the window.
func (w *window) saveBackupChoice(daily bool, keep int) {
	if w.firstRun || w.settingsConflict() {
		return
	}
	job := w.saveBackupTask()
	w.perform(func() (func(), error) {
		apply, err := job()
		if err != nil {
			return func() {
				w.Daily, w.BackupKeep = daily, keep
				w.fail(err.Error())
			}, nil
		}
		return apply, nil
	})
}

func (w *window) logsView(k *kit) {
	if !w.logLoaded && !w.logLoading {
		w.loadLogs()
	}
	c := k.ctx()
	ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Margin(16, 0, 0, 0).Children(func() {
		k.pick("log-level", "日志级别筛选", &w.logLevel, false, "全部", "警告/错误", "仅错误")
		ui.Box(c).Grow(1)
		if k.action("log-refresh", "刷新日志", iconRefresh, w.logLoading, false).Clicked() {
			w.loadLogs()
		}
		if lines := filterLogLines(w.logTail, w.logLevel); w.logErr == "" && len(lines) > 0 {
			if k.action("copy-logs", "复制当前日志", iconCopy, false, false).Clicked() {
				w.copyWithNotice(strings.Join(lines[max(0, len(lines)-120):], "\n"), "已复制运行日志")
			}
		}
		if k.action("log-copy-summary", "复制诊断摘要", iconCopy, false, false).Clicked() {
			w.copyWithNotice(w.diagnosticSummary(), "已复制诊断摘要")
		}
		w.folder(k, "logs", "打开日志目录")
	})
	k.foot("按需查看最新 64 KB 运行日志，敏感信息已自动隐藏。诊断摘要不包含密码、配对码或登录凭据。")
	title := "运行日志 · 已隐藏敏感信息"
	if w.logTruncated {
		title = "运行日志 · 最近 64 KB · 已隐藏敏感信息"
	}
	k.group(title, func() {
		if w.logLoading && w.logTail == "" {
			k.stateRow("正在读取日志…", filepath.Join("logs", "cloudyd.log"), nil)
			return
		}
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
				k.codeBlock("log-tail", strings.Join(lines, "\n"))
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
				w.setNotice("请在播放器核对曲库，确认后才会同步。")
				return
			}
		}
	}
	w.pair(adminID)
}
