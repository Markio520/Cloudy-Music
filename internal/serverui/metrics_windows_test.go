package serverui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestCheckDirectoryWritableAndSpace(t *testing.T) {
	dir := t.TempDir()
	freeBytes, err := checkDirectoryWritableAndSpace(dir)
	if err != nil {
		t.Fatalf("expected writable temp dir, got err: %v", err)
	}
	if freeBytes == 0 {
		t.Fatalf("expected non-zero freeBytes on temp volume")
	}

	// Non-existent child under a writable parent should succeed without creating the child.
	child := filepath.Join(dir, "not-yet-created")
	freeChild, err := checkDirectoryWritableAndSpace(child)
	if err != nil {
		t.Fatalf("expected non-existent child under writable parent to pass: %v", err)
	}
	if freeChild == 0 {
		t.Fatalf("expected non-zero freeBytes for child")
	}
	if _, statErr := os.Stat(child); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("preflight probe must not create target directory")
	}

	// A regular file path (not a directory) must fail with a 3-part message and errDirPreflight.
	filePath := filepath.Join(dir, "plain.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := checkDirectoryWritableAndSpace(filePath); err == nil {
		t.Fatal("expected file path to fail preflight")
	} else {
		if !errors.Is(err, errDirPreflight) {
			t.Fatalf("expected errDirPreflight, got %v", err)
		}
		msg := err.Error()
		if !strings.Contains(msg, "无法写入") || !strings.Contains(msg, "保持不变") || !strings.Contains(msg, "选择") {
			t.Fatalf("expected 3-part error message, got %q", msg)
		}
	}

	// UNC / non-local path must fail.
	if _, err := checkDirectoryWritableAndSpace(`\\server\share\data`); err == nil || !errors.Is(err, errDirPreflight) {
		t.Fatalf("expected UNC path to fail with errDirPreflight, got %v", err)
	}
}

func TestFormatBytesGigabytesAndEdgeCases(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{-5, "0 字节"},
		{0, "0 字节"},
		{512, "512 字节"},
		{1500, "1.5 KB"},
		{2_500_000, "2.50 MB"},
		{1_000_000_000, "1.00 GB"},
		{12_345_000_000, "12.35 GB"},
	}
	for _, tc := range cases {
		if got := formatBytes(tc.in); got != tc.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCountRecentLogAlertsAndStaleControlCleanup(t *testing.T) {
	dir := t.TempDir()
	logsDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logsDir, 0700); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().Add(-time.Hour).Format(time.RFC3339)
	content := strings.Join([]string{
		stamp + " INFO started",
		stamp + " WARN rate limit reached",
		stamp + " ERROR disk flush failed",
		stamp + " WARN request rejected",
		stamp + " FATAL panic recovered",
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(logsDir, "cloudyd.log"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	errs, warns := countRecentLogAlerts(dir)
	if errs != 2 || warns != 2 {
		t.Fatalf("countRecentLogAlerts = (%d, %d), want (2, 2)", errs, warns)
	}

	// Stale control.json with a dead/invalid PID should be cleaned up by stop().
	raw, _ := json.Marshal(map[string]any{"addr": "127.0.0.1:1", "token": "stale", "pid": 99999999})
	ctrlPath := filepath.Join(dir, "control.json")
	if err := os.WriteFile(ctrlPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := stop(dir); err != nil {
		t.Fatalf("stop() should clean up stale control.json, got err: %v", err)
	}
	if _, err := os.Stat(ctrlPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected stale control.json to be removed, stat err: %v", err)
	}
}

func TestSetupDirectoryErrorReturnsToStep1(t *testing.T) {
	w := &window{
		state:    state{firstRun: true},
		settings: settings{Port: "19763"},
		confirm:  setupReview,
	}
	w.setupFailure(errors.New("无法锁定启动设置，请检查目录权限或等待其他管理窗口完成操作"), false)
	if w.setupStep() != 1 {
		t.Fatalf("expected directory/lock error to return to step 1, got step %d (confirm=%q)", w.setupStep(), w.confirm)
	}
	if !strings.Contains(w.setupErr, "无法锁定启动设置") {
		t.Fatalf("expected setupErr to preserve message, got %q", w.setupErr)
	}
}

func TestOverviewMetricsAndCompactNavStatusPill(t *testing.T) {
	backupTime := time.Date(2026, 12, 21, 9, 30, 0, 0, time.Local)
	w := &window{
		dir:      `D:\CloudyTest\Data`,
		settings: settings{Port: "19763", Base: "https://music.example.org"},
		state: state{
			online: true,
			status: cloud.LocalStatus{Devices: 3, Backups: 2, Revision: 42},
			users:  []cloud.User{{ID: "admin", Name: "管理员", Admin: true}},
			backups: []cloud.BackupInfo{
				{Path: "backup-1.sqlite", ModifiedAt: backupTime.Add(-time.Hour), SizeBytes: 1024},
				{Path: "backup-2.sqlite", ModifiedAt: backupTime, SizeBytes: 2048},
			},
			usageBytes:   diskUsage{dataBytes: 2_500_000, backupBytes: 1_500_000},
			freeBytes:    25_000_000_000,
			freeBytesOK:  true,
			daemonWS:     18_500_000,
			daemonPriv:   12_300_000,
			daemonMemOK:  true,
			recentErrors: 1,
			recentWarns:  3,
		},
	}

	// Desktop width: verify all new overview metrics and jump to logs.
	tt := ui.NewTester(w.view, 880, 720)
	tt.Frame()
	for _, want := range []string{
		"v" + cloud.ServerVersion,
		"127.0.0.1:19763", "外部 https://music.example.org",
		`D:\CloudyTest\Data`,
		"12-21 09:30",
		"25.00 GB",
		"工作集 18.50 MB", "私有 12.30 MB",
		"最近日志中有 1 条错误、3 条警告",
	} {
		if !tt.HasText(want) {
			t.Fatalf("overview missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("查看日志"); err != nil {
		t.Fatalf("failed to click 查看日志: %v", err)
	}
	tt.Frame()
	if w.activePage() != pageLogs {
		t.Fatalf("expected quick jump to pageLogs, got %d", w.activePage())
	}

	// Compact width (<600px): verify compact status pill is visible for running/stopped/busy.
	w.selectPage(pageOverview)
	tt.SetSize(510, 500)
	tt.Frame()
	if _, ok := tt.Find("运行中"); !ok && !tt.HasText("运行中 · v"+cloud.ServerVersion) {
		t.Fatalf("narrow window missing 运行中 status; texts=%v", tt.Texts())
	}
	w.online = false
	tt.Frame()
	if _, ok := tt.Find("已停止"); !ok {
		t.Fatalf("narrow window missing 已停止 status; texts=%v", tt.Texts())
	}
	w.busy = true
	tt.Frame()
	if _, ok := tt.Find("处理中…"); !ok {
		t.Fatalf("narrow window missing 处理中… status; texts=%v", tt.Texts())
	}
}
