package serverui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogSanitizationAndTailCap(t *testing.T) {
	dir := t.TempDir()
	logsDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logsDir, 0700); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for range 2500 {
		b.WriteString("2026-12-20T15:00:00Z INFO sync ok Authorization: Bearer supersecret123 token=tok999 password=pass888 https://music.example/#register-abcdef123456\n")
	}
	if err := os.WriteFile(filepath.Join(logsDir, "cloudyd.log"), []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	tail, truncated, err := readLogTail(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(tail) > maxLogTailBytes {
		t.Fatalf("expected truncated <= %d, got trunc=%v len=%d", maxLogTailBytes, truncated, len(tail))
	}
	for _, secret := range []string{"supersecret123", "tok999", "pass888", "abcdef123456"} {
		if strings.Contains(tail, secret) {
			t.Fatalf("secret leaked in sanitized log tail: %s", secret)
		}
	}
}

func TestReverseProxyTemplatesForbidAdminPort(t *testing.T) {
	caddy := reverseProxyCaddy("20001", "https://cloud.example.org")
	nginx := reverseProxyNginx("20001", "https://cloud.example.org")
	for name, tmpl := range map[string]string{"caddy": caddy, "nginx": nginx} {
		if !strings.Contains(tmpl, "127.0.0.1:20001") || !strings.Contains(tmpl, "cloud.example.org") {
			t.Fatalf("%s template missing port or host:\n%s", name, tmpl)
		}
		if strings.Contains(tmpl, "proxy_pass http://127.0.0.1:19764") || strings.Contains(tmpl, "reverse_proxy 127.0.0.1:19764") {
			t.Fatalf("%s template must never forward 19764:\n%s", name, tmpl)
		}
		if !strings.Contains(tmpl, "19764") {
			t.Fatalf("%s template should explicitly warn against 19764", name)
		}
		for _, directive := range []string{"/v1/", "120s", "X-Cloudy-Control-Token"} {
			if !strings.Contains(tmpl, directive) {
				t.Fatalf("%s template missing hardened directive %q:\n%s", name, directive, tmpl)
			}
		}
	}
	if strings.Contains(nginx, "listen 443 ssl http2;") {
		t.Fatalf("nginx template must use modern `http2 on;` instead of deprecated `listen 443 ssl http2;`:\n%s", nginx)
	}
	if !strings.Contains(nginx, "http2 on;") || !strings.Contains(nginx, "client_max_body_size 2m;") {
		t.Fatalf("nginx template missing `http2 on;` or `client_max_body_size 2m;`:\n%s", nginx)
	}
	if !strings.Contains(caddy, "max_size 2097152") {
		t.Fatalf("caddy template missing 2 MiB max_size:\n%s", caddy)
	}
}

func TestBackupKeepAndTrayDefaults(t *testing.T) {
	cfg := settings{Port: "19763"}
	if cfg.backupKeep() != 7 {
		t.Fatalf("default backupKeep = %d, want 7", cfg.backupKeep())
	}
	cfg.BackupKeep = 14
	args, err := cfg.arguments(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-backup-keep 14") {
		t.Fatalf("missing -backup-keep 14 in %q", joined)
	}
	a := readAppearance(filepath.Join(t.TempDir(), "missing.json"))
	if a.MinimizeToTray {
		t.Fatal("MinimizeToTray must default to false")
	}
}

func TestMeasureDiskUsageClassifiesBackups(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string, size int) int64 {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
		return int64(size)
	}
	wantData := write("server.sqlite", 4096) + write("manager.json", 128)
	wantBackup := write("backup-20261221-120000-abcd1234.sqlite", 2048) +
		write("pre-restore-20261221-120100-ef5678.sqlite", 1024) +
		write("space-user1.sqlite", 512) +
		write("pre-users-legacy.sqlite", 256) +
		write(filepath.Join("backups", "extra.sqlite"), 64)

	u := measureDiskUsage(dir)
	if u.backupBytes != wantBackup {
		t.Fatalf("backupBytes = %d, want %d", u.backupBytes, wantBackup)
	}
	if u.dataBytes != wantData {
		t.Fatalf("dataBytes = %d, want %d", u.dataBytes, wantData)
	}
}
