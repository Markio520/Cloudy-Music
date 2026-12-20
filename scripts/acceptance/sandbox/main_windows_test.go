package main

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuestRefusal(t *testing.T) {
	fixture := inputs + `\acceptance.exe`
	valid := []string{guestFlag}
	if !allowed(valid, account, profile, fixture) {
		t.Fatal("dedicated guest fixture rejected")
	}
	for _, tc := range []struct {
		args            []string
		user, home, exe string
	}{
		{nil, account, profile, fixture},
		{[]string{guestFlag, "--force"}, account, profile, fixture},
		{valid, "Alice", profile, fixture},
		{valid, account, `C:\Users\Alice`, fixture},
		{valid, account, profile, `D:\acceptance.exe`},
	} {
		if allowed(tc.args, tc.user, tc.home, tc.exe) {
			t.Fatal("unsafe guest guard")
		}
	}
}
func TestNSISArgumentsAndPaths(t *testing.T) {
	line := installerLine(`C:\CloudyCases\Installer\Cloudy-Music-Setup.exe`, `C:\test\安装 测试`)
	if line != `C:\CloudyCases\Installer\Cloudy-Music-Setup.exe /S /D=C:\test\安装 测试` {
		t.Fatal(line)
	}
	for _, path := range []string{`C:\real`, `..\folder`, `Player\..\example`, `x:stream`, `a/b`, `a\\b`, `NUL`, `\\host\file`, ""} {
		if safeName(path) {
			t.Fatal("unsafe archive entry", path)
		}
	}
	for _, raw := range []string{"", strings.Repeat("x", 64) + "  a", strings.Repeat("a", 64) + "  ..\\override"} {
		if _, e := parse(raw); e == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
}
func TestSandboxTemplate(t *testing.T) {
	data, e := os.ReadFile("Cloudy.wsb.in")
	if e != nil {
		t.Fatal(e)
	}
	var cfg struct {
		Networking, ClipboardRedirection, AudioInput, VideoInput, PrinterRedirection string
		LogonCommand                                                                 *struct{}
		Folders                                                                      []struct{ HostFolder, SandboxFolder, ReadOnly string } `xml:"MappedFolders>MappedFolder"`
	}
	if e = xml.Unmarshal(data, &cfg); e != nil {
		t.Fatal(e)
	}
	if cfg.Networking != "Disable" || cfg.ClipboardRedirection != "Disable" || cfg.AudioInput != "Disable" || cfg.VideoInput != "Disable" || cfg.PrinterRedirection != "Disable" || cfg.LogonCommand != nil || len(cfg.Folders) != 1 || cfg.Folders[0].ReadOnly != "true" || cfg.Folders[0].SandboxFolder != inputs || cfg.Folders[0].HostFolder != "@STAGE@" {
		t.Fatal("unsafe guest mapping")
	}
}
func TestReadOnlyCandidate(t *testing.T) {
	root := os.Getenv("CLOUDY_SANDBOX_CHECK")
	if root == "" {
		t.Skip("optional read-only candidate validation")
	}
	files := checkReadOnly(t, root)
	if previous := os.Getenv("CLOUDY_SANDBOX_PREVIOUS"); previous != "" {
		oldFiles := checkReadOnly(t, previous)
		old := inspectRelease(previous, filepath.Join(previous, "Player"), oldFiles)
		next := inspectRelease(root, filepath.Join(root, "Player"), files)
		var report strings.Builder
		describePair(&report, old, next)
		t.Log("static upgrade pair (no installer executed)\n" + report.String())
	}
}

func checkReadOnly(t *testing.T, root string) manifest {
	t.Helper()
	files := inputFiles(root)
	portableCheck(root, "", files)
	raw, e := os.ReadFile(root + "\\" + setup)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.HasPrefix(raw, []byte("MZ")) || !bytes.Contains(raw, []byte("NullsoftInst")) {
		t.Fatal("missing PE or NSIS marker")
	}
	t.Logf("static only: NSIS marker, setup SHA256 %s, portable SHA256 %s, portable files match Player; no program executed", files[setup], files[portable])
	return files
}
