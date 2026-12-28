package server_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func readText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func section(t *testing.T, text, from, to string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, from)
	body, _, ok2 := strings.Cut(rest, to)
	if !ok || !ok2 {
		t.Fatalf("section %q not found", from)
	}
	return body
}

// PowerShell is not available on every build machine, so the script's safety
// relevant settings are pinned as text.
func TestWindowsManageScript(t *testing.T) {
	ps := readText(t, "manage-server.ps1")
	install := section(t, ps, "'install-autostart' {", "'uninstall-autostart' {")
	for _, want := range []string{"Register-ScheduledTask", "-AtStartup", "-LogonType S4U", "-RunLevel Limited", "-ExecutionTimeLimit ([TimeSpan]::Zero)", "-AllowStartIfOnBatteries", "-DontStopIfGoingOnBatteries", "-RestartCount", "New-ProtectedDirectory"} {
		if !strings.Contains(install, want) {
			t.Errorf("install-autostart misses %s", want)
		}
	}
	if !strings.Contains(section(t, ps, "'start' {", "'stop' {"), "$ctrlPid -eq $proc.Id") {
		t.Error("start accepts another instance as ready")
	}
	// R4-SRV-01: upgrades and backups take minutes; see upgradeLimit in serverui
	// and backupTimeout in privatecloud.
	if !strings.Contains(section(t, ps, "'start' {", "'stop' {"), "AddMinutes(10)") || !strings.Contains(section(t, ps, "'backup' {", "'verify' {"), "-TimeoutSec 300") {
		t.Error("start or backup gives up too early")
	}
	if !strings.Contains(section(t, ps, "'stop' {", "'restart' {"), "Get-ControlledServerPid") {
		t.Error("stop ignores servers it did not start")
	}
	// .NET resolves relative paths against the directory PowerShell started in.
	if strings.Contains(ps, "GetFullPath($") || strings.Count(ps, "GetUnresolvedProviderPathFromPSPath($Path)") != 1 || strings.Contains(ps, "Join-Path $DataDir") {
		t.Error("relative paths ignore Set-Location")
	}
	if !strings.HasPrefix(ps, "\ufeff") {
		t.Error("Windows PowerShell needs the BOM")
	}
	if strings.Count(ps, "{") != strings.Count(ps, "}") || strings.Count(ps, "(") != strings.Count(ps, ")") {
		t.Error("unbalanced brackets")
	}
	if doc := readText(t, "../../docs/deployment/windows.md"); strings.Contains(doc, "'Machine')") {
		t.Error("guide still asks for machine-wide settings")
	}
}

func TestDockerFiles(t *testing.T) {
	for _, name := range []string{"docker/Dockerfile", "docker/Dockerfile.prebuilt"} {
		text := readText(t, name)
		if strings.Contains(text, "ARG TARGETARCH=") || !strings.Contains(text, "RUN cloudyd -version") {
			t.Errorf("%s can mix architectures unnoticed", name)
		}
	}
	for _, name := range []string{"docker/docker-compose.example.yml", "docker/docker-compose.build.yml"} {
		text := readText(t, name)
		if !strings.Contains(text, "${CLOUDYD_BASE:?") {
			t.Errorf("%s starts without a public address", name)
		}
		// The setting must reach the server, and trust nobody by default.
		if !strings.Contains(text, `CLOUDYD_TRUSTED_PROXIES: "${CLOUDYD_TRUSTED_PROXIES:-}"`) {
			t.Errorf("%s does not pass the trusted proxies on", name)
		}
	}
	if !strings.Contains(readText(t, "docker/.env.example"), "\nCLOUDYD_TRUSTED_PROXIES=\n") {
		t.Error("the example must trust no proxy")
	}
}

func TestLinuxManageScript(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs bash")
	}
	bin, data := t.TempDir(), t.TempDir()
	tool := func(name, body string) string {
		path := filepath.Join(bin, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	env := append(os.Environ(), "CLOUDYD_ENV_FILE=/nonexistent", "CLOUDYD_DIR="+data,
		"CLOUDYD_BIN="+tool("cloudyd", `echo "offline $*"`), "CLOUDYD_CTL_BIN="+tool("ctl", "exit 1"))
	run := func(arg string, extra ...string) (string, error) {
		cmd := exec.Command(bash, "linux/manage-server.sh", arg)
		cmd.Env = append(env, extra...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	control := func(pid int) {
		raw, _ := json.Marshal(map[string]any{"addr": "127.0.0.1:1", "token": "t", "pid": pid})
		if err := os.WriteFile(filepath.Join(data, "control.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := run("backup"); err != nil || !strings.Contains(out, "-backup\n") || strings.Contains(out, "keep") {
		t.Fatal("offline backup", out, err)
	}
	if out, err := run("backup", "CLOUDYD_BACKUP_KEEP=3"); err != nil || !strings.Contains(out, "-backup-keep 3") {
		t.Fatal("explicit retention", out, err)
	}
	control(os.Getpid())
	if out, err := run("backup"); err == nil || strings.Contains(out, "offline") {
		t.Fatal("offline backup next to a live process", out)
	}
	for _, arg := range []string{"status", "upgrade-check"} {
		if out, err := run(arg); err == nil || !strings.Contains(out, "control.json") ||
			strings.Contains(out, "stopped") || strings.Contains(out, "Safe to verify") {
			t.Fatalf("%s reported an unresponsive live process as stopped: %s", arg, out)
		}
	}
	if err := os.WriteFile(filepath.Join(data, "control.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"status", "upgrade-check", "backup"} {
		if out, err := run(arg); err == nil || !strings.Contains(out, "control.json") {
			t.Fatalf("%s treated an unknown PID as stopped: %s", arg, out)
		}
	}
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	control(gone.Process.Pid)
	if out, err := run("backup"); err != nil || !strings.Contains(out, "offline") {
		t.Fatal("crash leftover blocks the backup", out, err)
	}
	for _, arg := range []string{"status", "upgrade-check"} {
		if out, err := run(arg); err != nil || !strings.Contains(out, "stopped") {
			t.Fatalf("%s after a crash: %s (%v)", arg, out, err)
		}
	}
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	if err := os.Chmod(data, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(data, 0700)
	for _, arg := range []string{"status", "upgrade-check", "backup"} {
		out, err := run(arg)
		if err == nil || !strings.Contains(out, "sudo -u cloudy") || strings.Contains(out, "stopped") {
			t.Error(fmt.Sprintf("%s without permission: %v", arg, err), out)
		}
	}
}
