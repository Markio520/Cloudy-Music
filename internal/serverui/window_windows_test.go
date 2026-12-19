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
	for i, size := range [][2]int{{680, 648}, {510, 450}} {
		w := &window{settings: settings{Port: "19763"}, dir: "D:\\私人云 测试\\数据"}
		tester := ui.NewTester(w.view, size[0], size[1])
		tester.SetDark(i == 1)
		tester.SetScale(float32(i + 1))
		if !tester.HasText("启动服务") {
			t.Fatal(tester.Texts())
		}
		for j, tab := range []string{"概览", "用户与设备", "备份", "共享音源", "设置"} {
			if j == 1 {
				w.online = true
				w.users = []cloud.User{{Name: "管理员", ID: "admin", Admin: true}, {Name: strings.Repeat("试用用户", 15), ID: "user"}}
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
	if _, e = device.Exchange(t.Context(), cloud.Batch{}); e != nil {
		t.Fatal(e)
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
