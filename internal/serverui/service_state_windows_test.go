package serverui

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// liveWindow is a window over a real service in its own data directory.
func liveWindow(t *testing.T, opts cloud.Options) (*window, *cloud.Server) {
	t.Helper()
	opts.Dir, opts.Addr, opts.EnableLocalControl = t.TempDir(), "127.0.0.1:0", true
	srv, err := cloud.StartWithOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	w := &window{dir: opts.Dir, exe: filepath.Join(t.TempDir(), "Cloudy Server.exe"), settings: settings{Port: "19763"}}
	w.reload(t)
	return w, srv
}

func (w *window) reload(t *testing.T) {
	t.Helper()
	s, err := snapshot(w.dir, w.exe)
	if err != nil {
		t.Fatal(err)
	}
	// These windows did not read their settings from the data directory.
	s.disk, s.firstRun = w.disk, false
	w.updateState(s)
}

func runTask(t *testing.T, w *window, job task) {
	t.Helper()
	apply, err := job()
	if err != nil {
		t.Fatal(err)
	}
	w.reload(t)
	if apply != nil {
		apply()
	}
}

func testerFor(w *window, width, height int) *ui.Tester {
	tt := ui.NewTester(w.view, width, height)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	return tt
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out: " + what)
		}
	}
}

// N-04: a switch thrown over an old view writes that switch and nothing else.
func TestMemberSwitchKeepsRulesChangedElsewhere(t *testing.T) {
	w, srv := liveWindow(t, cloud.Options{})
	u, err := srv.CreateUser("小雨")
	if err != nil {
		t.Fatal(err)
	}
	w.page = pagePeople
	w.reload(t)
	u, _ = w.memberByID(u.ID)
	runTask(t, w, w.loadMember(u))
	if !u.AllowPassword || !u.AllowSelfRemove {
		t.Fatal("unexpected default rules")
	}
	closed := userSavedPolicy(u)
	closed.AllowPassword = false
	if err := srv.SetUserPolicy(u.ID, closed); err != nil {
		t.Fatal(err)
	}
	tt := testerFor(w, 1040, 1200)
	row, ok := tt.Find("允许自行移除旧设备")
	if !ok {
		t.Fatal("no switch", tt.Texts())
	}
	tt.ClickAt(1040-28-16-22, row.Y+row.H/2)
	waitUntil(t, "the switch to be saved", func() bool {
		p, err := srv.UserPolicyOf(u.ID)
		return err == nil && !p.AllowSelfRemove
	})
	if p, _ := srv.UserPolicyOf(u.ID); p.AllowPassword {
		t.Fatal("password sign-in was turned on again")
	}

	// The same rule changed on both sides is refused, not overwritten.
	pol := closed
	pol.DeviceLimit = 9
	save := w.saveMemberPolicyTask(u.ID, pol)
	pol.DeviceLimit = 3
	if err := srv.SetUserPolicy(u.ID, pol); err != nil {
		t.Fatal(err)
	}
	if _, err := save(); err == nil || !strings.Contains(err.Error(), "别处") {
		t.Fatal("stale limit accepted", err)
	}
	if p, _ := srv.UserPolicyOf(u.ID); p.DeviceLimit != 3 {
		t.Fatal("limit overwritten", p)
	}
}

func TestDefaultsKeepRulesChangedElsewhere(t *testing.T) {
	w, srv := liveWindow(t, cloud.Options{})
	other := w.defaults
	other.DefaultAllowPassword = !other.DefaultAllowPassword
	if err := srv.SetServerDefaults(other); err != nil {
		t.Fatal(err)
	}
	draft := w.defaults
	draft.DefaultDeviceLimit = 7
	runTask(t, w, w.saveDefaultsTask(draft))
	other.DefaultDeviceLimit = 7
	if got, _ := srv.ServerDefaults(); got != other {
		t.Fatalf("defaults = %+v, want %+v", got, other)
	}
	if w.currentDefaultsDraft() != other {
		t.Fatal("the form still shows the old rules")
	}
}

// N-03: refreshing a member brings its controls along.
func TestRefreshUpdatesMemberControls(t *testing.T) {
	w, srv := liveWindow(t, cloud.Options{})
	u, err := srv.CreateUser("小雨")
	if err != nil {
		t.Fatal(err)
	}
	w.reload(t)
	u, _ = w.memberByID(u.ID)
	runTask(t, w, w.loadMember(u))
	if err := srv.SetUserPolicy(u.ID, cloud.UserPolicy{DeviceLimit: 5, ApprovalMode: cloud.ApprovalAdmin}); err != nil {
		t.Fatal(err)
	}
	runTask(t, w, w.loadMember(u))
	if w.policyLimit != 5 || w.policyAllowPwd || w.policySelfRem || w.policyMode != 0 {
		t.Fatalf("stale controls: limit=%d password=%t remove=%t mode=%d", w.policyLimit, w.policyAllowPwd, w.policySelfRem, w.policyMode)
	}
}

// N-02: the light check notices a new request in place and a service that ended.
func TestPulseNoticesRequestsAndStops(t *testing.T) {
	w, srv := liveWindow(t, cloud.Options{})
	p := readPulse(w.dir)
	if !p.known || !p.online || w.applyPulse(p) {
		t.Fatal("an unchanged service needs no reload", p)
	}
	w.confirm, w.notice = "stop", "提示"
	p.approvals = []cloud.ApprovalRequest{{ID: "a1", Kind: cloud.ApprovalKindDeviceAuth, UserName: "小雨", DeviceName: "平板", Status: cloud.ApprovalStatusPending}}
	if w.applyPulse(p) || w.pendingApprovalCount() != 1 || w.confirm != "stop" || w.notice != "提示" {
		t.Fatal("a new request must arrive without disturbing the page")
	}
	w.page = pageApprovals
	if tt := testerFor(w, 1040, 700); !tt.HasText("添加设备「平板」") {
		t.Fatal("request not shown", tt.Texts())
	}
	if w.applyPulse(pulse{}) || !w.online {
		t.Fatal("a check that failed proves nothing")
	}
	srv.Close()
	if !w.applyPulse(readPulse(w.dir)) {
		t.Fatal("a stopped service went unnoticed")
	}
}

// N-06: what a crashed instance left behind is no running service, whoever
// listens on its port now.
func TestLeftoverControlFileIsNotAService(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	for name, pid := range map[string]int{"dead": 99999999, "reused": os.Getpid()} {
		dir := t.TempDir()
		raw, _ := json.Marshal(map[string]any{"addr": silent.Addr().String(), "token": "stale", "pid": pid})
		path := filepath.Join(dir, "control.json")
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		if _, ok, err := localStatus(dir); ok || err != nil || time.Since(began) > 8*time.Second {
			t.Fatalf("%s: online=%t err=%v after %v", name, ok, err, time.Since(began))
		}
		// Starting gets past the leftover and fails only for want of cloudyd.
		var v settingsVersion
		err := v.launch(dir, filepath.Join(t.TempDir(), "cloudyd.exe"), settings{Port: "19763"}, "", nil, false)
		if err == nil || strings.Contains(err.Error(), "已经运行") {
			t.Fatalf("%s: start blocked: %v", name, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s: leftover kept: %v", name, err)
		}
	}
}

// fakeDaemon puts a program that refuses every start where cloudyd belongs.
func fakeDaemon(t *testing.T) (manager string) {
	t.Helper()
	root := t.TempDir()
	raw, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cloudyd.exe"), raw, 0700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "Cloudy Server.exe")
}

// N-05: a failed start says why, stays on the overview and reaches the log.
func TestFailedStartStaysVisible(t *testing.T) {
	dir := t.TempDir()
	cfg := settings{Port: "19763"}
	if err := os.WriteFile(filepath.Join(dir, "manager.json"), cfg.encoded(), 0600); err != nil {
		t.Fatal(err)
	}
	disk, err := readSettingsFile(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	w := &window{dir: dir, exe: fakeDaemon(t), settings: cfg, saved: disk.version, state: state{disk: disk}}
	apply, err := w.startTask(nil)()
	if err != nil || apply == nil {
		t.Fatal("no result", err)
	}
	apply()
	if !strings.Contains(w.startErr, "原因：") {
		t.Fatalf("no reason in %q", w.startErr)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "logs", "cloudyd.log"))
	if err != nil || !strings.Contains(string(raw), "ERROR 启动失败：") {
		t.Fatalf("log = %q, %v", raw, err)
	}
	if errs, _ := countRecentLogAlerts(dir); errs != 1 {
		t.Fatal("the failure is not counted", errs)
	}
	tt := testerFor(w, 1040, 700)
	tt.Advance(time.Minute)
	tt.Frame()
	if !tt.HasText("上次启动失败") || !tt.HasText(w.startErr) {
		t.Fatal("the reason disappeared", tt.Texts())
	}
	w.updateState(state{online: true})
	if w.startErr != "" {
		t.Fatal("a running service has no failed start")
	}
}

func TestStartReasonIsShortAndClean(t *testing.T) {
	dir := t.TempDir()
	f := startOutput(dir)
	if f == nil {
		t.Fatal("no output file")
	}
	_, _ = f.WriteString("first\n2026/12/24 10:00:00 open x?token=abcdef " + strings.Repeat("长", 400) + "\n")
	f.Close()
	got := lastStartLine(dir)
	if strings.Contains(got, "abcdef") || strings.Contains(got, "2026/") || len([]rune(got)) > 201 || !strings.HasPrefix(got, "open x?token=") {
		t.Fatalf("reason = %q", got)
	}
}

// N-07: 应用 while stopped reaches the disk, and other drafts say they have not.
func TestAddressAppliedWhileStoppedIsSaved(t *testing.T) {
	dir := t.TempDir()
	cfg := settings{Port: "19763"}
	if err := os.WriteFile(filepath.Join(dir, "manager.json"), []byte(`{"Port":"19763","Base":"","future":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	disk, err := readSettingsFile(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	w := &window{dir: dir, settings: cfg, saved: disk.version, state: state{disk: disk}, page: pageHelp, editingBase: true, baseDraft: "https://music.example.org"}
	w.Port = "29763"
	tt := testerFor(w, 880, 620)
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the address to be written", func() bool {
		got, err := load(dir)
		return err == nil && got.Base == "https://music.example.org"
	})
	raw, _ := os.ReadFile(filepath.Join(dir, "manager.json"))
	if !strings.Contains(string(raw), `"future":1`) || !strings.Contains(string(raw), `"19763"`) {
		t.Fatalf("other settings changed: %s", raw)
	}

	disk, err = readSettingsFile(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	w = &window{dir: dir, settings: disk.cfg, saved: disk.version, state: state{disk: disk}}
	tt = testerFor(w, 880, 900)
	if tt.HasText("设置尚未保存") {
		t.Fatal("nothing is unsaved yet")
	}
	w.Port = "29763"
	tt.Frame()
	if !tt.HasText("设置尚未保存") {
		t.Fatal("an unsaved port goes unmentioned", tt.Texts())
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the port to be written", func() bool { got, err := load(dir); return err == nil && got.Port == "29763" })
}

// N-08: a policy the running service does not use yet says so for good.
func TestBackupPolicyWaitsForRestart(t *testing.T) {
	w, _ := liveWindow(t, cloud.Options{BackupKeep: 7})
	w.page = pageBackup
	tt := testerFor(w, 1040, 900)
	if w.status.BackupInterval == "" || tt.HasText("重启服务后生效") {
		t.Fatal("the running policy is the saved one", w.status)
	}
	w.disk.cfg.Daily, w.Daily = true, true
	tt.Frame()
	tt.Advance(time.Minute)
	if !tt.HasText("重启服务后生效") {
		t.Fatal("the pending policy is not shown", tt.Texts())
	}
	if err := tt.Click("重启"); err != nil {
		t.Fatal(err)
	}
	if w.confirm != "restart-backup" {
		t.Fatal("no restart offered")
	}
	w.status.BackupInterval = "24h0m0s"
	if w.backupPending() {
		t.Fatal("applied policy still pending")
	}
	w.status.BackupInterval = ""
	if w.backupPending() {
		t.Fatal("an older service says nothing about its policy")
	}
}

// N-09: asking for the window cancels a waiting close, and a failure is shown.
func TestCloseWaitingForTask(t *testing.T) {
	w := &window{closeAfterTask: true, quitting: true}
	w.showMain()
	if leave, reveal := w.afterTask(); leave || reveal || w.quitting {
		t.Fatal("the reopened window would close")
	}
	w = &window{closeAfterTask: true}
	if leave, _ := w.afterTask(); !leave {
		t.Fatal("a finished task must let the window close")
	}
	w = &window{closeAfterTask: true, quitting: true}
	w.fail("备份失败")
	if leave, reveal := w.afterTask(); leave || !reveal || w.quitting || w.notice != "备份失败" {
		t.Fatal("the failure would be lost with the window")
	}
}

// N-11: a high display scale leaves less room than the usual size.
func TestWindowFitsWorkAreaAndRemembersSize(t *testing.T) {
	for _, tc := range []struct{ w, h, width, height int }{{1920, 1032, 1040, 700}, {1280, 672, 1040, 672}, {1097, 590, 1040, 590}, {0, 0, 1040, 700}} {
		if width, height := firstSize(mygo.Rectangle{Width: tc.w, Height: tc.h}); width != tc.width || height != tc.height {
			t.Errorf("%dx%d: %dx%d", tc.w, tc.h, width, height)
		}
	}
	store := windowSize{filepath.Join(t.TempDir(), "new", "window.json")}
	if got, err := store.LoadWindowStates(); err != nil || got != nil {
		t.Fatal("no state yet", got, err)
	}
	want := mygo.WindowState{X: 5, Y: 6, Width: 800, Height: 600}
	for range 2 {
		if err := store.SaveWindowStates(map[string]mygo.WindowState{"main": want}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := store.LoadWindowStates(); err != nil || got["main"] != want {
		t.Fatal(got, err)
	}
}

// N-24: a second start for another data directory is told apart.
func TestRequestedDir(t *testing.T) {
	cwd := t.TempDir()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, ""}, {[]string{"-background"}, ""}, {[]string{"-dir"}, ""},
		{[]string{"-dir", cwd}, cwd}, {[]string{"x.exe", "--dir=" + cwd + string(filepath.Separator)}, cwd},
		{[]string{"-dir", "data"}, filepath.Join(cwd, "data")},
	} {
		if got := requestedDir(tc.args, cwd); got != tc.want {
			t.Errorf("%q = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// N-25: an upgrade gets minutes, not seconds, and says that it is running.
func TestUpgradeShowsProgress(t *testing.T) {
	if upgradeLimit < 5*time.Minute || startLimit != 30*time.Second {
		t.Fatal(upgradeLimit, startLimit)
	}
	w := &window{settings: settings{Port: "19763"}, busy: true, upgrading: true, state: state{migration: &cloud.MigrationPreview{}}}
	if tt := testerFor(w, 880, 620); !tt.HasText("正在升级数据库") || tt.HasText("预览旧库升级") {
		t.Fatal(tt.Texts())
	}
}
