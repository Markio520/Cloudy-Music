package acceptance

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Keep the real manager and player on a desktop we never switch to. A
// suspended test helper inherits a fresh profile and is placed in a job
// before creating any windows. Its descendants cannot outlive the test.
func TestPackagedServerLaunch(t *testing.T) {
	exe := os.Getenv("CLOUDY_LAUNCH_PLAYER")
	if exe == "" {
		t.Skip("set CLOUDY_LAUNCH_PLAYER")
	}
	if os.Getenv("CLOUDY_LAUNCH_DESKTOP") != "" {
		checkManagerOnPrivateDesktop(t)
		return
	}
	root := t.TempDir()
	id := fmt.Sprintf("cloudy-launch-%d", time.Now().UnixNano())
	t.Setenv("CLOUDY_LAUNCH_DESKTOP", id)
	t.Setenv("CLOUDY_LAUNCH_ROOT", root)
	for _, key := range []string{"LOCALAPPDATA", "APPDATA", "USERPROFILE"} {
		t.Setenv(key, root)
	}
	t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", "")
	t.Setenv("CLOUDY_MCP_AUDIBLE", "0")
	app, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	u := windows.NewLazySystemDLL("user32.dll")
	name, err := windows.UTF16PtrFromString(id)
	if err != nil {
		t.Fatal(err)
	}
	desktop, _, e := u.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(name)), 0, 0, 0, 0x01ff, 0)
	if desktop == 0 {
		t.Fatal(e)
	}
	t.Cleanup(func() { u.NewProc("CloseDesktop").Call(desktop) })
	si := windows.StartupInfo{Desktop: name}
	si.Cb = uint32(unsafe.Sizeof(si))
	cmdline, err := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{app, "-test.run=^TestPackagedServerLaunch$", "-test.timeout=90s"}))
	if err != nil {
		t.Fatal(err)
	}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, cmdline, nil, nil, false, windows.CREATE_NO_WINDOW|windows.CREATE_SUSPENDED, nil, nil, &si, &pi); err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	resumed := false
	defer func() {
		if !resumed {
			windows.TerminateProcess(pi.Process, 1)
		}
	}()
	guardSoak(t, pi.ProcessId)
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		t.Fatal(err)
	}
	resumed = true
	event, err := windows.WaitForSingleObject(pi.Process, 100000)
	data, _ := os.ReadFile(filepath.Join(root, "events.txt"))
	t.Log(string(data))
	var code uint32
	if err != nil || event != windows.WAIT_OBJECT_0 || windows.GetExitCodeProcess(pi.Process, &code) != nil || code != 0 || !strings.Contains(string(data), "manager survived") {
		t.Fatalf("desktop test failed: event=%d exit=%d error=%v", event, code, err)
	}
}

func checkManagerOnPrivateDesktop(t *testing.T) {
	id := os.Getenv("CLOUDY_LAUNCH_DESKTOP")
	if !strings.HasPrefix(id, "cloudy-launch-") {
		t.Fatal("unexpected desktop name")
	}
	u := windows.NewLazySystemDLL("user32.dll")
	desk, _, _ := u.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	var buf [512]uint16
	var needed uint32
	ok, _, _ := u.NewProc("GetUserObjectInformationW").Call(desk, 2, uintptr(unsafe.Pointer(&buf[0])), unsafe.Sizeof(buf), uintptr(unsafe.Pointer(&needed)))
	if ok == 0 || windows.UTF16ToString(buf[:]) != id {
		t.Fatal("not on private desktop")
	}
	root := os.Getenv("CLOUDY_LAUNCH_ROOT")
	cache, err := os.UserCacheDir()
	if err != nil || cache != root || !filepath.IsAbs(root) {
		t.Fatal("unexpected manager data root")
	}
	log, err := os.Create(filepath.Join(root, "events.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	exe := os.Getenv("CLOUDY_LAUNCH_PLAYER")
	a := bootPackagedApp(t, exe, filepath.Join(root, "profile"))
	hello := a.call("hello", nil)
	if hello.App == nil || !hello.App.Isolated || hello.App.PID != a.cmd.Process.Pid || hello.State == nil || hello.State.Volume != 0 {
		t.Fatal("unexpected player profile")
	}
	fmt.Fprintln(log, "isolated muted player on private desktop")
	click := func(label, action string) {
		t.Helper()
		for until := time.Now().Add(10 * time.Second); time.Now().Before(until); {
			ui := a.call("ui", map[string]any{"window": "main", "ui": map[string]any{"action": "inspect"}}).UI
			if ui == nil || !ui.Background {
				t.Fatal("player not hidden")
			}
			for _, n := range ui.Nodes {
				if n.Label == label && !n.Disabled && !n.Offscreen {
					a.call("ui", map[string]any{"window": "main", "ui": map[string]any{"action": action, "element": n.ID}})
					fmt.Fprintln(log, "pressed", label)
					time.Sleep(350 * time.Millisecond)
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Fprintln(log, "missing", label)
		t.Fatal("missing control", label)
	}
	click("设置", "click")
	click("设置分类：私人云与同步", "activate")
	click("自建与部署服务端", "click")
	click("打开 Cloudy Server", "click")
	expected := filepath.Join(filepath.Dir(exe), "Server", "Cloudy Server.exe")
	var manager windows.Handle
	var window uintptr
	cb := windows.NewCallback(func(hwnd, arg uintptr) uintptr {
		var pid uint32
		windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
		visible, _, _ := u.NewProc("IsWindowVisible").Call(hwnd)
		if visible == 0 || pid == 0 {
			return 1
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
		if err != nil {
			return 1
		}
		size := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) == nil && strings.EqualFold(windows.UTF16ToString(buf[:size]), expected) {
			manager, window = h, hwnd
			return 0
		}
		windows.CloseHandle(h)
		return 1
	})
	for until := time.Now().Add(15 * time.Second); manager == 0 && time.Now().Before(until); {
		time.Sleep(150 * time.Millisecond)
		u.NewProc("EnumDesktopWindows").Call(desk, cb, 0)
	}
	if manager == 0 {
		fmt.Fprintln(log, "no bundled manager window")
		t.Fatal("manager not opened")
	}
	defer windows.CloseHandle(manager)
	a.quit()
	if event, err := windows.WaitForSingleObject(manager, 1500); err != nil || event != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("manager exited with player")
	}
	fmt.Fprintln(log, "bundled manager survived player exit")
	if ok, _, _ := u.NewProc("PostMessageW").Call(window, 0x10, 0, 0); ok == 0 {
		t.Fatal("close failed")
	}
	if event, err := windows.WaitForSingleObject(manager, 15000); err != nil || event != windows.WAIT_OBJECT_0 {
		t.Fatal("manager did not close")
	}
	var exit uint32
	if err := windows.GetExitCodeProcess(manager, &exit); err != nil || exit != 0 {
		t.Fatal("manager did not exit successfully")
	}
	for _, base := range []string{cache, a.profile} {
		if _, err := os.Stat(filepath.Join(base, "Cloudy Server", "data", "server.sqlite")); !os.IsNotExist(err) {
			t.Fatal("opening manager unexpectedly initialized a server library")
		}
	}
	fmt.Fprintln(log, "manager closed; no server library created")
}
