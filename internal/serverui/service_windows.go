package serverui

import (
	"errors"
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/serverbundle"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const webAddr = "127.0.0.1:19764"

type settings struct {
	Port, Base string
	Daily      bool
	BackupKeep int `json:"BackupKeep,omitempty"`
}

func (cfg settings) backupKeep() int {
	switch cfg.BackupKeep {
	case 3, 7, 14, 30:
		return cfg.BackupKeep
	default:
		return 7
	}
}

func load(dir string) (settings, error) {
	return readSettings(dir, false)
}

func readSettings(dir string, background bool) (settings, error) {
	f, err := readSettingsFile(dir, background)
	return f.cfg, err
}

func (cfg settings) arguments(dir, password string) ([]string, error) {
	addr, e := serviceAddress(strings.TrimSpace(cfg.Port))
	if e != nil {
		return nil, e
	}
	args := []string{"-dir", dir, "-listen", addr}
	if rawBase := strings.TrimSpace(cfg.Base); rawBase != "" {
		base, e := remoteBase(rawBase)
		if e != nil {
			return nil, e
		}
		args = append(args, "-base", base)
	}
	if password != "" {
		// Length is only recommended (12 or more); cloudyd refuses blank secrets.
		if strings.TrimSpace(password) == "" || len(password) > 256 || strings.ContainsAny(password, "\r\n") {
			return nil, errors.New("网页管理密码不能全为空格，最多 256 字节且不含换行")
		}
		args = append(args, "-admin-listen", webAddr, "-admin-password-stdin")
	}
	if cfg.Daily {
		args = append(args, "-backup-interval", "24h")
	}
	if cfg.BackupKeep > 0 {
		args = append(args, "-backup-keep", fmt.Sprint(cfg.backupKeep()))
	}
	return args, nil
}

func start(dir, exe string, cfg settings, password string) error {
	return startApproved(dir, exe, cfg, password, nil)
}
func startApproved(dir, exe string, cfg settings, password string, approved *cloud.MigrationPreview) error {
	f, err := readSettingsFile(dir, false)
	if err != nil {
		return err
	}
	return f.version.launch(dir, exe, cfg, password, approved, true)
}

func (v settingsVersion) launch(dir, exe string, cfg settings, password string, approved *cloud.MigrationPreview, save bool) error {
	if err := outsideInstall(dir, exe); err != nil {
		return err
	}
	args, err := cfg.arguments(dir, password)
	if err != nil {
		return err
	}
	guard, err := lockManager(dir)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(guard)
	if err = v.check(dir); err != nil {
		return err
	}
	if _, ok, err := cloud.CallLocalStatus(dir); ok || err != nil {
		return errors.New("服务已经运行或控制通道异常，请刷新状态")
	}
	current, err := cloud.PreviewMigration(dir)
	if err != nil {
		return err
	}
	if current != nil && approved == nil {
		return errors.New("请在 Cloudy Server 中预览并确认升级旧版数据库")
	}
	if approved != nil && (current == nil || current.Fingerprint != approved.Fingerprint || current.Path != approved.Path) {
		return errors.New("数据库已变化，请重新预览后确认")
	}
	installDir := filepath.Dir(exe)
	if _, statErr := os.Stat(filepath.Join(installDir, serverbundle.Manifest)); statErr == nil {
		if err := serverbundle.Verify(installDir); err != nil {
			return err
		}
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = daemonEnv(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stdin io.WriteCloser
	if password != "" {
		stdin, err = cmd.StdinPipe()
		if err != nil {
			return errors.New("无法启动，请检查同目录下的 cloudyd.exe 及运行权限")
		}
	}
	if err = cmd.Start(); err != nil {
		if stdin != nil {
			_ = stdin.Close()
		}
		return errors.New("无法启动，请检查同目录下的 cloudyd.exe 及运行权限")
	}
	if stdin != nil {
		pw := []byte(password)
		_, writeErr := stdin.Write(pw)
		clear(pw)
		closeErr := stdin.Close()
		if writeErr != nil || closeErr != nil {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			_ = cmd.Wait()
			return errors.New("启动失败，请检查端口占用、数据目录权限和服务日志")
		}
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-deadline.C:
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			_ = cmd.Wait()
			return errors.New("启动等待超时，已终止未响应的后台进程。请检查端口占用、安全软件拦截或服务日志后重试。")
		case <-tick.C:
			if _, ok, e := cloud.CallLocalStatus(dir); ok && e == nil {
				if cmd.Process != nil {
					_ = cmd.Process.Release()
				}
				if save {
					if err := v.save(dir, cfg); err != nil {
						if errors.Is(err, errSettingsChanged) {
							return errors.New("服务已启动，其他窗口的设置已保留。请停止服务后重新载入设置。")
						}
						return errors.New("已启动，但无法保存启动设置")
					}
				}
				return nil
			}
			if pid > 0 && !isProcessAlive(pid) {
				_ = cmd.Wait()
				return errors.New("启动失败，请检查端口占用、数据目录权限和服务日志")
			}
		}
	}
}
func cleanupStaleControl(dir string) bool {
	pid, ok := readControlPID(dir)
	if !ok || isProcessAlive(pid) {
		return false
	}
	_ = os.Remove(filepath.Join(dir, "control.json"))
	return true
}

func stop(dir string) error {
	ok, e := cloud.CallLocalShutdown(dir)
	if e != nil || !ok {
		if cleanupStaleControl(dir) {
			return nil
		}
		return errors.New("未能通知服务停止，请刷新状态")
	}
	for range 100 {
		time.Sleep(100 * time.Millisecond)
		if _, e := os.Stat(filepath.Join(dir, "control.json")); errors.Is(e, os.ErrNotExist) {
			return nil
		}
		if cleanupStaleControl(dir) {
			return nil
		}
	}
	return errors.New("仍在关闭，请稍后刷新")
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runName = "Cloudy Server"

func startupCommand(exe, dir string) string {
	return fmt.Sprintf("%s -background -dir %s", syscall.EscapeArg(exe), syscall.EscapeArg(dir))
}
func startup(exe, dir string) bool {
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if e != nil {
		return false
	}
	defer k.Close()
	value, _, _ := k.GetStringValue(runName)
	return value == startupCommand(exe, dir)
}
func setStartup(exe, dir string, enabled bool) error {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	value, _, e := k.GetStringValue(runName)
	if e != nil && !errors.Is(e, registry.ErrNotExist) {
		return e
	}
	if value != "" && value != startupCommand(exe, dir) {
		return errors.New("已有其他实例设置开机启动")
	}
	if enabled {
		return k.SetStringValue(runName, startupCommand(exe, dir))
	}
	return k.DeleteValue(runName)
}

// daemonEnv drops CLOUDYD_* variables. The manager passes every setting as an
// argument; inherited ones would change the server behind its back.
func daemonEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, v := range env {
		if !strings.HasPrefix(strings.ToUpper(v), "CLOUDYD_") {
			out = append(out, v)
		}
	}
	return out
}
