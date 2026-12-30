package serverui

import (
	"fmt"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func setupPort(t *testing.T) (net.Listener, string) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func TestFirstSetupViews(t *testing.T) {
	for _, size := range []struct {
		w, h  int
		dark  bool
		scale float32
	}{{680, 648, false, 1}, {510, 450, true, 2}, {510, 450, false, 1}} {
		style := fmt.Sprintf("%dx%d-dark%t", size.w, size.h, size.dark)
		t.Run(style, func(t *testing.T) {
			held, port := setupPort(t)
			w := &window{settings: settings{Port: port}, dir: "D:\\私人云 测试\\" + strings.Repeat("合成数据", 10), location: "synthetic", state: state{firstRun: true}}
			tt := ui.NewTester(w.view, size.w, size.h)
			tt.SetDark(size.dark)
			tt.SetScale(size.scale)
			tt.Advance(time.Second)
			capture := func(step string) {
				t.Helper()
				if root := os.Getenv("CLOUDY_SETUP_SHOTS"); root != "" {
					f, e := os.Create(filepath.Join(root, style+"-"+step+".png"))
					if e != nil {
						t.Fatal(e)
					}
					defer f.Close()
					if e := png.Encode(f, tt.Image()); e != nil {
						t.Fatal(e)
					}
				}
			}
			click := func(label string) {
				t.Helper()
				if r, ok := tt.Find(label); ok && r.Y+r.H > float32(size.h-48) {
					tt.Scroll(225, 285, 0, 600)
					tt.Advance(time.Second)
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err, tt.Texts())
				}
				tt.Advance(time.Second)
			}
			if !tt.HasText("首次配置 · 选择保存位置") || tt.HasText("1 / 2") || tt.HasText("启动服务") || w.busy || w.Base != "" {
				t.Fatal(tt.Texts())
			}
			capture("directory")
			click("自动备份开关")
			click("下一步")
			capture("options")
			if !tt.HasText("首次配置 · 连接与备份选项（可选）") || tt.HasText("2 / 3") || !tt.HasText("占用") || w.setupStep() != 2 || tt.HasText("确认启动服务") {
				t.Fatal(tt.Texts())
			}
			capture("occupied")
			held.Close()
			w.password = strings.Repeat("x", 257)
			tt.Frame()
			click("重新检查")
			if !tt.HasText("最多 256 字节") || tt.HasText("xxxxxxxx") {
				t.Fatal("missing validation or password leaked", tt.Texts())
			}
			w.password = "  "
			tt.Frame()
			click("重新检查")
			if !tt.HasText("不能全为空格") {
				t.Fatal("missing validation", tt.Texts())
			}
			w.password = "short"
			tt.Frame()
			if !tt.HasText("建议至少 12 位") || tt.HasText("short") {
				t.Fatal("missing length suggestion or password leaked", tt.Texts())
			}
			w.password = ""
			tt.Frame()
			click("重新检查")
			if !tt.HasText("首次配置 · 确认并启动") || tt.HasText("3 / 3") || tt.HasText("2 / 2") || !tt.HasText("确认启动服务") || !tt.HasText("127.0.0.1:"+port) || !tt.HasText("自动备份") || !tt.HasText("每 24 小时") || !tt.HasText("网页管理") || !tt.HasText("关闭") || w.busy {
				t.Fatal(tt.Texts())
			}
			capture("review")
			click("上一步")
			if w.Port != port || !w.Daily || w.setupStep() != 2 {
				t.Fatal("lost draft")
			}
			click("上一步")
			if w.setupStep() != 1 {
				t.Fatal("missing directory step")
			}
			click("下一步")
			if w.setupStep() != 3 {
				t.Fatal("quick setup did not reach final review")
			}
			l, err := net.Listen("tcp4", "127.0.0.1:"+port)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			click("确认启动服务")
			if w.busy || w.setupStep() != 2 || !tt.HasText("占用") {
				t.Fatal("port conflict during review")
			}
			l.Close()
			click("重新检查")
			click("暂不启动")
			if w.setupStep() != 1 || w.busy || w.password != "" {
				t.Fatal("cancel failed")
			}
			click("设置")
			if w.page != pageOverview || !tt.HasText("首次配置") {
				t.Fatal("unfinished setup allowed navigation")
			}
			// A running external instance has no saved startup settings yet.
			w.online = true
			tt.Frame()
			click("设置")
			click("数据与启动")
			if _, hasAutoButton := tt.Find("自动启动开关"); hasAutoButton || !tt.HasText("保存配置后") {
				t.Fatal(tt.Texts())
			}
		})
	}
}

func TestSetupRejectsUnconfirmedBackgroundAndStaleTarget(t *testing.T) {
	dir := t.TempDir()
	if err := Run(dir, true); err == nil || !strings.Contains(err.Error(), "确认数据目录") {
		t.Fatal("accepted unconfigured folder", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) > 0 {
		t.Fatal("unexpected background writes")
	}
	w := &window{state: state{firstRun: true}, settings: settings{Port: "19763"}, dir: dir, exe: filepath.Join(t.TempDir(), "Cloudy Server.exe")}
	if err := w.checkSetupTarget(); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"manager.json", "server.sqlite"} {
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := w.checkSetupTarget(); err == nil {
			t.Fatal("did not detect changed folder", file)
		}
		if file == "manager.json" {
			if _, err := readSettings(dir, true); err == nil {
				t.Fatal("background accepted settings without a port")
			}
		} else {
			w.libraryFile, _ = setupDatabase(dir)
			if err := w.checkSetupTarget(); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
			if w.checkSetupTarget() == nil {
				t.Fatal("accepted replacement database")
			}
			w.libraryFile = nil
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	w.password = "only-a-fixture"
	task := w.startTask(nil)
	if w.password != "" {
		t.Fatal("password retained")
	}
	apply, err := task()
	if err != nil || apply == nil {
		t.Fatal("missing daemon should allow retry", err)
	}
	apply()
	if w.setupStep() != 2 || !strings.Contains(w.notice, "密码已清除") || strings.Contains(w.notice, "only-a-fixture") {
		t.Fatal(w.notice)
	}
}

func TestSetupStartTask(t *testing.T) {
	exe := os.Getenv("CLOUDY_SERVER_TEST_DAEMON")
	if exe == "" {
		t.Skip("requires isolated cloudyd.exe")
	}
	dir := filepath.Join(t.TempDir(), "新目录")
	s, err := snapshot(dir, exe)
	if err != nil || !s.firstRun || s.libraryFile != nil || s.online {
		t.Fatal("unexpected new directory state", err)
	}
	held, port := setupPort(t)
	held.Close()
	w := &window{state: s, settings: settings{Port: port, Daily: true}, dir: dir, exe: filepath.Join(filepath.Dir(exe), "Cloudy Server.exe")}
	if !w.checkStartOptions() {
		t.Fatal(w.notice)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("review wrote to disk")
	}
	apply, err := w.startTask(nil)()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stop(dir); err != nil {
			t.Error(err)
		}
	}()
	if apply == nil {
		t.Fatal("missing save confirmation")
	}
	apply()
	if w.saved != w.settings.version() {
		t.Fatal(w.notice)
	}
	s, err = snapshot(dir, exe)
	if err != nil || s.firstRun || !s.online || s.status.AdminAddr != "" {
		t.Fatal("wrong runtime state", err)
	}
	w.state = s
	if w.settingsConflict() {
		t.Fatal("successful save looked like a competing manager")
	}
	if saved, e := readSettings(dir, true); e != nil || saved != w.settings {
		t.Fatal("incorrect settings", e)
	}
}

func TestSetupStep2ErrorPersistsPastToastAndTrimsInputs(t *testing.T) {
	held, port := setupPort(t)
	defer held.Close()
	w := &window{
		settings: settings{Port: "  " + port + "  ", Base: "  https://music.example.org  "},
		dir:      `D:\私人云 测试\数据`,
		location: "synthetic",
		state:    state{firstRun: true},
	}
	tt := ui.NewTester(w.view, 680, 648)
	tt.Frame()
	if err := tt.Click("下一步"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.Port != port || w.Base != "https://music.example.org" {
		t.Fatalf("inputs were not trimmed: port=%q base=%q", w.Port, w.Base)
	}
	if w.setupStep() != 2 || !tt.HasText("检查未通过") || !tt.HasText("占用") {
		t.Fatalf("missing inline error on step 2: %v", tt.Texts())
	}
	// Advance past the 4s toast timeout; inline warnRow must remain visible.
	tt.Advance(6 * time.Second)
	tt.Advance(time.Second)
	if !tt.HasText("检查未通过") || !tt.HasText("占用") || !tt.HasText("重新检查") {
		t.Fatalf("inline error vanished after toast timeout: %v", tt.Texts())
	}
}
