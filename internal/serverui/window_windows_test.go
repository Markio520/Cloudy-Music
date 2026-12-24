package serverui

import (
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeViews(t *testing.T) {
	for i, size := range [][2]int{{880, 620}, {510, 450}} {
		w := &window{settings: settings{Port: "19763"}, dir: "D:\\私人云 测试\\数据"}
		tester := ui.NewTester(w.view, size[0], size[1])
		tester.SetDark(i == 1)
		tester.SetScale(float32(i + 1))
		if !tester.HasText("启动服务") {
			t.Fatal(tester.Texts())
		}
		for j, tab := range []string{"概览", "设备与成员", "审批请求", "备份", "共享音源", "日志与诊断", "设置", "外网与部署"} {
			if j == 1 {
				w.online = true
				w.users = []cloud.User{
					{Name: "管理员", Nickname: "管理员", Username: "admin", HasPassword: true, ID: "admin", Admin: true, DeviceCount: 2, DeviceLimit: 0, ApprovalMode: cloud.ApprovalSelf, AllowSelfRemove: true, AllowPassword: true},
					{Name: strings.Repeat("试用用户", 15), ID: "user", DeviceCount: 1, DeviceLimit: 2, ApprovalMode: cloud.ApprovalDevice, AllowSelfRemove: true, AllowPassword: true},
				}
				w.defaults = cloud.ServerDefaults{DefaultDeviceLimit: 2, DefaultApprovalMode: cloud.ApprovalDevice, DefaultAllowSelfRemove: true, DefaultAllowPassword: true}
				w.defaultsOK = true
				w.approvals = []cloud.ApprovalRequest{
					{ID: "req-1", Kind: cloud.ApprovalKindDeviceAuth, Owner: "user", Nickname: "小明", Status: cloud.ApprovalStatusPending, DeviceName: "小米 15", Platform: "Android", CurrentDevices: 1, DeviceLimit: 2},
				}
			}
			if err := tester.Click(tab); err != nil || w.page != j {
				t.Fatal(tab, w.page, err)
			}
			img := tester.Image()
			if img == nil || img.Bounds().Empty() {
				t.Fatal("no native frame")
			}
			if dir := os.Getenv("CLOUDY_SERVER_SHOTS"); dir != "" {
				f, e := os.Create(filepath.Join(dir, fmt.Sprintf("server-%d-%d.png", i, j)))
				if e != nil {
					t.Fatal(e)
				}
				if e = png.Encode(f, img); e != nil {
					t.Fatal(e)
				}
				f.Close()
			}
		}
		w.help = false
		w.page = pagePeople
		w.space = w.users[1]
		w.usage = cloud.SpaceUsage{Used: 12000000, Limit: 200000000}
		w.limit = "200"
		tester.Frame()
		if !tester.HasText("应用上限") || !tester.HasText("返回成员详情") {
			t.Fatal(tester.Texts())
		}
		if dir := os.Getenv("CLOUDY_SERVER_SHOTS"); dir != "" {
			f, e := os.Create(filepath.Join(dir, fmt.Sprintf("server-%d-space.png", i)))
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, tester.Image()); e != nil {
				t.Fatal(e)
			}
			f.Close()
		}
		w.limit = "-1"
		tester.Frame()
		if e := tester.Click("应用上限"); e != nil || w.notice == "" {
			t.Fatal("invalid quota accepted", e)
		}
		if e := tester.Click("返回成员详情"); e != nil || w.space.ID != "" {
			t.Fatal(e)
		}
	}
}

func TestArgs(t *testing.T) {
	pass := "synthetic-only"
	cfg := settings{Port: "19763", Base: "https://example.invalid"}
	args, e := cfg.arguments(t.TempDir(), pass)
	if e != nil || strings.Contains(strings.Join(args, " "), pass) {
		t.Fatal("password must be passed privately")
	}
	for _, bad := range []settings{{Port: "19764"}, {Port: "19763", Base: "http://example.invalid"}, {Port: "19763", Base: "https://abc@example.invalid"}} {
		if _, e := bad.arguments("", ""); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestManagerLifecycle(t *testing.T) {
	exe := os.Getenv("CLOUDY_SERVER_TEST_DAEMON")
	if exe == "" {
		t.Skip("set CLOUDY_SERVER_TEST_DAEMON to the built cloudyd.exe")
	}
	dir := filepath.Join(t.TempDir(), "隔离 数据")
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cfg := settings{Port: fmt.Sprint(port)}
	if e = start(dir, exe, cfg, ""); e != nil {
		t.Fatal(e)
	}
	defer cloud.CallLocalShutdown(dir)
	if e = start(dir, exe, cfg, ""); e == nil {
		t.Fatal("duplicate start")
	}
	if saved, e := load(dir); e != nil || saved != cfg {
		t.Fatal(e)
	}
	u, ok, e := cloud.LocalCreateUser(dir, "测试用户")
	if !ok || e != nil {
		t.Fatal(ok, e)
	}
	p, ok, e := cloud.LocalInviteUser(dir, u.ID)
	if !ok || e != nil || len(p.Code) != 6 {
		t.Fatal(ok, e)
	}
	base, _, _ := strings.Cut(p.Link, "#")
	device, e := cloud.PairNamed(t.Context(), base+"#"+p.Code, "测试设备")
	if e != nil || device.Library != u.Library {
		t.Fatal("pairing failed", e)
	}
	if _, e = cloud.Pair(t.Context(), p.Link); e == nil {
		t.Fatal("replayed link")
	}
	if _, e = device.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{{ID: cloud.ID(), Kind: "create", List: cloud.ID(), Name: "隔离备份"}}}); e != nil {
		t.Fatal(e)
	}
	if e = managed(cloud.LocalSetUserQuota(dir, u.ID, 3000000)); e != nil {
		t.Fatal(e)
	}
	w := &window{dir: dir}
	apply, e := w.loadSpace(u, "")()
	if e != nil {
		t.Fatal(e)
	}
	apply()
	if w.limit != "3" || w.usage.Used == 0 {
		t.Fatal("wrong quota or usage")
	}
	if e = managed(cloud.LocalSetUserQuota(dir, u.ID, -1)); e == nil {
		t.Fatal("negative quota")
	}
	path, ok, e := cloud.LocalBackupUser(dir, u.ID)
	if !ok || e != nil {
		t.Fatal(e)
	}
	info, e := cloud.VerifyBackup(path)
	if e != nil || info.Library != u.Library || info.Devices != 0 || info.Changes != 1 {
		t.Fatal("incorrect personal snapshot", e)
	}
	if e = managed(cloud.LocalSetUserDisabled(dir, u.ID, true)); e != nil {
		t.Fatal(e)
	}
	if _, e = device.Exchange(t.Context(), cloud.Batch{}); e == nil {
		t.Fatal("disabled device synced")
	}
	if e = managed(cloud.LocalSetUserDisabled(dir, u.ID, false)); e != nil {
		t.Fatal(e)
	}
	ids, ok, e := cloud.LocalUserDevices(dir, u.ID)
	if !ok || e != nil || len(ids) != 1 {
		t.Fatal("device lookup failed")
	}
	names, ok, e := cloud.LocalDeviceNames(dir)
	if !ok || e != nil || names[ids[0]] != "测试设备" {
		t.Fatal("device label unavailable", e)
	}
	if e = managed(cloud.CallLocalRevoke(dir, ids[0])); e != nil {
		t.Fatal(e)
	}
	if _, e = device.Exchange(t.Context(), cloud.Batch{}); e == nil {
		t.Fatal("revoked device synced")
	}
	if _, ok, e = cloud.CallLocalBackup(dir, 0); !ok || e != nil {
		t.Fatal(ok, e)
	}
	s, e := snapshot(dir, exe)
	if e != nil || !s.online || len(s.users) != 2 || len(s.backups) != 1 {
		t.Fatal(e, s.online, len(s.users), len(s.backups))
	}
	if e = stop(dir); e != nil {
		t.Fatal(e)
	}
	if _, ok, _ = cloud.CallLocalStatus(dir); ok {
		t.Fatal("still running")
	}
	if _, e = cloud.VerifyBackup(s.backups[0].Path); e != nil {
		t.Fatal(e)
	}
}

func TestMemberDetailView(t *testing.T) {
	for _, dark := range []bool{false, true} {
		w := &window{state: state{online: true, users: []cloud.User{{ID: "admin", Name: "管理员", Admin: true, DeviceCount: 2}, {ID: "other", Name: "aa", Disabled: true}}}, page: pagePeople, selected: "admin", devices: []string{"a04b89c71f20", "b3011db03569"}, deviceNames: map[string]string{"a04b89c71f20": "书房电脑"}, usage: cloud.SpaceUsage{Used: 14200000}}
		tt := ui.NewTester(w.view, 880, 620)
		tt.SetDark(dark)
		tt.SetScale(1.5)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		for _, want := range []string{"书房电脑", "未命名设备", "设备标识  a04b89c71f20", "设备标识  b3011db03569", "调整上限"} {
			if !tt.HasText(want) {
				t.Fatal(want, tt.Texts())
			}
		}
		if tt.HasText("查看连接方式") || tt.HasText("停用成员") {
			t.Fatal("unexpected device action")
		}
		snap := func(name string) {
			if dir := os.Getenv("CLOUDY_SERVER_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("polish-%s-dark%t.png", name, dark)))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err = png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
			}
		}
		snap("devices")
		if err := tt.Click("移除"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if w.busy || !tt.HasText("确认移除") {
			t.Fatal("missing explicit removal confirmation")
		}
		if err := tt.Click("取消"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.SetSize(700, 620)
		tt.Frame()
		if err := tt.Click("全部成员"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("aa") || tt.HasText("书房电脑") {
			t.Fatal(tt.Texts())
		}
		snap("members")
		// Disabled non-admin member should render normal 启用成员 button without red confirm step.
		w.selected = "other"
		tt.Frame()
		if !tt.HasText("启用成员") || tt.HasText("确认启用成员") {
			t.Fatalf("disabled member should show direct 启用成员 action: %v", tt.Texts())
		}
	}
}
