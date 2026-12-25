package serverui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const firewallRule = "Cloudy Server LAN"

// firewallCommands are the netsh arguments for one change. Switching on first
// drops every inbound rule for the daemon, so that a block left behind by a
// Windows prompt cannot override the new ones.
func firewallCommands(daemon string, on bool) []string {
	program := `program="` + daemon + `"`
	if !on {
		return []string{`delete rule name="` + firewallRule + `" dir=in ` + program}
	}
	out := []string{"delete rule name=all dir=in " + program}
	for _, protocol := range []string{"TCP", "UDP"} {
		out = append(out, `add rule name="`+firewallRule+`" dir=in action=allow `+program+" protocol="+protocol+" profile=private remoteip=localsubnet")
	}
	return out
}

// ApplyFirewall runs in the elevated copy of the manager. It accepts only
// "on" or "off" and always names the daemon installed beside it.
func ApplyFirewall(mode string) error {
	if mode != "on" && mode != "off" {
		return errors.New("无效的防火墙操作")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	netsh := filepath.Join(system, "netsh.exe")
	for _, args := range firewallCommands(filepath.Join(filepath.Dir(exe), "cloudyd.exe"), mode == "on") {
		cmd := exec.Command(netsh)
		// netsh needs the quotes inside program="…", which the default quoting loses.
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: syscall.EscapeArg(netsh) + " advfirewall firewall " + args}
		// Deleting reports failure when there was nothing to delete.
		if err := cmd.Run(); err != nil && strings.HasPrefix(args, "add ") {
			return fmt.Errorf("添加防火墙规则失败: %w", err)
		}
	}
	return nil
}

type shellExecuteInfo struct {
	size                              uint32
	mask                              uint32
	hwnd                              windows.Handle
	verb, file, parameters, directory *uint16
	show                              int32
	instApp                           windows.Handle
	idList                            uintptr
	class                             *uint16
	keyClass                          windows.Handle
	hotKey                            uint32
	iconOrMonitor, process            windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// setFirewall asks Windows for administrator rights and waits for the change.
var setFirewall = func(mode string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	args, _ := windows.UTF16PtrFromString("-firewall " + mode)
	info := shellExecuteInfo{mask: 0x40 /* SEE_MASK_NOCLOSEPROCESS */, verb: verb, file: file, parameters: args}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 || info.process == 0 {
		return errors.New("未获得管理员授权，防火墙规则未更改")
	}
	defer windows.CloseHandle(info.process)
	if state, err := windows.WaitForSingleObject(info.process, 60000); err != nil || state != windows.WAIT_OBJECT_0 {
		return errors.New("防火墙设置超时")
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil || code != 0 {
		return errors.New("防火墙规则设置失败")
	}
	return nil
}
