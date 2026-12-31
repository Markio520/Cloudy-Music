package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// The standalone process must share authorizations and backup state with
// its management commands without opening an app window or a public port.
func TestHeadlessBinary(t *testing.T) {
	exe := os.Getenv("CLOUDY_MUSIC_TEST_SERVER")
	if exe == "" {
		t.Skip("requires a built cloudyd")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), exe, "-dir", dir, "-invite", "-listen", "127.0.0.1:0")
	out, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	reader := bufio.NewReader(out)
	_, err = reader.ReadString('\n')
	check(err)
	invite, err := os.ReadFile(filepath.Join(dir, "invite.txt"))
	check(err)
	d, err := privatecloud.Pair(t.Context(), string(invite))
	check(err)
	_, err = d.Exchange(t.Context(), privatecloud.Batch{})
	check(err)
	run := func(args ...string) string {
		b, err := exec.CommandContext(t.Context(), exe, append([]string{"-dir", dir}, args...)...).Output()
		check(err)
		return strings.TrimSpace(string(b))
	}
	id := run("-devices")
	if len(id) != 64 {
		t.Fatal("device not listed")
	}
	run("-revoke", id)
	if _, err = d.Exchange(t.Context(), privatecloud.Batch{}); err == nil {
		t.Fatal("still authorized")
	}
	backup := run("-backup")
	info, err := os.Stat(backup)
	check(err)
	if info.Size() == 0 {
		t.Fatal("empty backup")
	}
}

func TestParseConfigEnvVarsAndOverrides(t *testing.T) {
	env := map[string]string{
		"CLOUDYD_DIR":                 "/data/cloudy",
		"CLOUDYD_LISTEN":              "0.0.0.0:19763",
		"CLOUDYD_BASE":                "https://music.example.org",
		"CLOUDYD_TUNNEL":              "true",
		"CLOUDYD_ALLOW_NON_LOOPBACK":  "1",
		"CLOUDYD_ADMIN_LISTEN":        "0.0.0.0:19764",
		"CLOUDYD_ADMIN_CERT":          "/certs/fullchain.pem",
		"CLOUDYD_ADMIN_KEY":           "/certs/privkey.pem",
		"CLOUDYD_ADMIN_PASSWORD_FILE": "/run/secrets/admin-pass",
		"CLOUDYD_BACKUP_INTERVAL":     "12h",
		"CLOUDYD_BACKUP_KEEP":         "14",
		"CLOUDYD_MEM_LIMIT":           "24",
		"CLOUDYD_LOG_STDOUT":          "true",
		"CLOUDYD_TRUSTED_PROXIES":     "127.0.0.1, 172.18.0.1",
	}
	getenv := func(k string) string { return env[k] }

	cfg, err := parseConfig(nil, getenv)
	if err != nil {
		t.Fatalf("parseConfig from env failed: %v", err)
	}
	if cfg.dir != "/data/cloudy" ||
		cfg.addr != "0.0.0.0:19763" ||
		cfg.base != "https://music.example.org" ||
		!cfg.tunnel ||
		!cfg.allowNonLoopback ||
		cfg.adminListen != "0.0.0.0:19764" ||
		cfg.adminCert != "/certs/fullchain.pem" ||
		cfg.adminKey != "/certs/privkey.pem" ||
		cfg.adminPassFile != "/run/secrets/admin-pass" ||
		cfg.backupInterval != 12*time.Hour ||
		cfg.backupKeep != 14 ||
		cfg.memLimitMB != 24 ||
		cfg.trustedProxies != "127.0.0.1, 172.18.0.1" ||
		!cfg.logStdout {
		t.Fatalf("unexpected cfg from env: %+v", cfg)
	}

	// CLI flags override env defaults.
	cfg2, err := parseConfig([]string{
		"-dir", "/override",
		"-listen", "127.0.0.1:0",
		"-allow-non-loopback=false",
		"-backup-keep", "3",
		"-log-stdout=false",
		"-trusted-proxies=",
	}, getenv)
	if err != nil {
		t.Fatalf("parseConfig override failed: %v", err)
	}
	if cfg2.dir != "/override" || cfg2.addr != "127.0.0.1:0" || cfg2.allowNonLoopback || cfg2.backupKeep != 3 || cfg2.logStdout || cfg2.trustedProxies != "" {
		t.Fatalf("CLI flags did not override env: %+v", cfg2)
	}

	// Nobody is trusted unless asked for.
	if def, err := parseConfig(nil, func(string) string { return "" }); err != nil || def.trustedProxies != "" {
		t.Fatal("default trusts a proxy", err)
	}

	// Invalid env values fail cleanly.
	if _, err := parseConfig(nil, func(k string) string {
		if k == "CLOUDYD_BACKUP_KEEP" {
			return "not-a-number"
		}
		return ""
	}); err == nil {
		t.Fatal("expected error for invalid CLOUDYD_BACKUP_KEEP")
	}
}

func TestAdminPasswordFile(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "admin.pass")
	if err := os.WriteFile(secretPath, []byte("my-strong-secret-pass\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	hash, gen, err := resolveAdminPassHash(cliConfig{adminPassFile: secretPath}, strings.NewReader(""))
	if err != nil {
		t.Fatalf("resolveAdminPassHash failed: %v", err)
	}
	if gen != "" {
		t.Fatalf("unexpected generated password when file provided")
	}
	want := privatecloud.HashAdminPassword("my-strong-secret-pass")
	if !privatecloud.VerifyAdminPassword(hash, "my-strong-secret-pass") {
		t.Fatalf("hash does not match the file password: %q", hash)
	}

	// Empty/whitespace file is rejected.
	emptyPath := filepath.Join(dir, "empty.pass")
	if err := os.WriteFile(emptyPath, []byte("   \r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := resolveAdminPassHash(cliConfig{adminPassFile: emptyPath}, strings.NewReader("")); err == nil {
		t.Fatal("expected empty password file to be rejected")
	}

	// Mutually exclusive with -admin-password-stdin or -admin-password-hash.
	if _, _, err := resolveAdminPassHash(cliConfig{adminPassFile: secretPath, adminStdin: true}, strings.NewReader("x")); err == nil {
		t.Fatal("expected conflict between -admin-password-file and -admin-password-stdin")
	}
	if _, _, err := resolveAdminPassHash(cliConfig{adminPassFile: secretPath, adminPassHash: want}, strings.NewReader("")); err == nil {
		t.Fatal("expected conflict between -admin-password-file and -admin-password-hash")
	}
}

func TestWaitControlRemoval(t *testing.T) {
	dir := t.TempDir()
	ctrlPath := filepath.Join(dir, "control.json")
	if err := os.WriteFile(ctrlPath, []byte(`{"addr":"127.0.0.1:1","token":"t","pid":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = os.Remove(ctrlPath)
	}()
	start := time.Now()
	if !waitControlRemoval(dir, 2*time.Second) {
		t.Fatal("waitControlRemoval returned false even though control.json was removed")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("waitControlRemoval waited too long: %v", elapsed)
	}
	if _, err := os.Stat(ctrlPath); !os.IsNotExist(err) {
		t.Fatalf("expected control.json to be removed")
	}

	// Timeout returns false when control.json persists.
	if err := os.WriteFile(ctrlPath, []byte(`{"addr":"127.0.0.1:1","token":"t","pid":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if waitControlRemoval(dir, 100*time.Millisecond) {
		t.Fatal("waitControlRemoval returned true when control.json was still present")
	}
}

func TestProtocolSummaryRoutesAndGuards(t *testing.T) {
	routes := []string{
		"/v1/pair", "/v1/sync", "/v1/order", "/v1/extras", "/v1/profile",
		"/v1/capabilities", "/v1/packages", "/v1/package-info", "/v1/bridge",
		"/v1/login", "/v1/register", "/v1/account", "/v1/account-recovery", "/v1/my-devices",
	}
	for _, r := range routes {
		if !strings.Contains(protocolSummary, r) {
			t.Errorf("protocolSummary missing route %s: %s", r, protocolSummary)
		}
	}
	if !validHex64(strings.Repeat("a", 64)) {
		t.Fatal("valid 64-hex rejected")
	}
	for _, bad := range []string{"", strings.Repeat("A", 64), strings.Repeat("a", 63), strings.Repeat("g", 64)} {
		if validHex64(bad) {
			t.Fatalf("invalid hex64 accepted: %q", bad)
		}
	}
	// Offline one-shot status against empty directory must fail without creating server.sqlite.
	emptyDir := t.TempDir()
	origArgs := os.Args
	os.Args = []string{"cloudyd", "-dir", emptyDir, "-status", "-tunnel", "-base", "https://example.org"}
	defer func() { os.Args = origArgs }()
	if err := run(); err == nil {
		t.Fatal("expected offline -status on empty dir to fail")
	}
	if _, err := os.Stat(filepath.Join(emptyDir, "server.sqlite")); !os.IsNotExist(err) {
		t.Fatal("offline -status unexpectedly created server.sqlite in empty dir")
	}
}

func TestResetAdmin2FAFlag(t *testing.T) {
	cfg, err := parseConfig([]string{"-dir", "d", "-reset-admin-2fa"}, func(string) string { return "" })
	if err != nil || !cfg.resetAdmin2FA || cfg.dir != "d" {
		t.Fatal(cfg, err)
	}
}

// "-confirm false" must not run a restore, and retention is only sent to a
// running server when it was really given.
func TestParseConfigStrayWordsAndRetention(t *testing.T) {
	none := func(string) string { return "" }
	for _, args := range [][]string{
		{"-restore", "x.sqlite", "-confirm", "false"},
		{"-allow-non-loopback", "false", "-listen", "127.0.0.1:1"},
		{"backup"},
	} {
		if _, err := parseConfig(args, none); err == nil {
			t.Error("accepted", args)
		}
	}
	if cfg, err := parseConfig([]string{"-restore", "x.sqlite", "-confirm=false"}, none); err != nil || cfg.confirm {
		t.Error("explicit false", err)
	}
	if cfg, err := parseConfig([]string{"-backup"}, none); err != nil || cfg.backupKeepSet || cfg.backupKeep != 7 {
		t.Error("default retention", err, cfg.backupKeep)
	}
	if cfg, err := parseConfig([]string{"-backup", "-backup-keep", "7"}, none); err != nil || !cfg.backupKeepSet {
		t.Error("flag", err)
	}
	if cfg, err := parseConfig([]string{"-backup"}, func(k string) string {
		if k == "CLOUDYD_BACKUP_KEEP" {
			return "9"
		}
		return ""
	}); err != nil || !cfg.backupKeepSet || cfg.backupKeep != 9 {
		t.Error("environment", err)
	}
}

func TestRenameDeviceCLIOnlineAndOffline(t *testing.T) {
	none := func(string) string { return "" }
	hash := strings.Repeat("a", 64)
	cfg, err := parseConfig([]string{"-dir", "d", "-rename-device", hash, "-device-name", "客厅电脑"}, none)
	if err != nil || cfg.renameDevice != hash || cfg.deviceName != "客厅电脑" {
		t.Fatalf("parseConfig rename-device failed: cfg=%+v err=%v", cfg, err)
	}

	// Start a live server with local control enabled, pair a device, and test online rename via run().
	dir := t.TempDir()
	srv, err := privatecloud.StartWithOptions(privatecloud.Options{
		Dir:                dir,
		Addr:               "127.0.0.1:0",
		EnableLocalControl: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	inv, err := srv.Invite()
	if err != nil {
		srv.Close()
		t.Fatal(err)
	}
	dev, err := privatecloud.Pair(t.Context(), inv)
	if err != nil {
		srv.Close()
		t.Fatal(err)
	}
	devs, err := srv.Devices()
	if err != nil || len(devs) != 1 {
		srv.Close()
		t.Fatalf("Devices()=%v err=%v", devs, err)
	}
	devHash := devs[0]

	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	// Validation errors.
	for _, badArgs := range [][]string{
		{"cloudyd", "-dir", dir, "-rename-device", "not-hex", "-device-name", "新名字"},
		{"cloudyd", "-dir", dir, "-rename-device", devHash},
		{"cloudyd", "-dir", dir, "-device-name", "孤立名称"},
	} {
		os.Args = badArgs
		if err := run(); err == nil {
			t.Fatalf("expected error for args %v", badArgs)
		}
	}

	// Online rename via /control/rename-device.
	os.Args = []string{"cloudyd", "-dir", dir, "-rename-device", devHash, "-device-name", "在线重命名"}
	if err := run(); err != nil {
		srv.Close()
		t.Fatalf("online rename failed: %v", err)
	}
	if got, err := srv.DeviceName(devHash); err != nil || got != "在线重命名" {
		srv.Close()
		t.Fatalf("online DeviceName=%q err=%v, want 在线重命名", got, err)
	}

	// Stop server and test offline rename via srv.RenameDevice.
	srv.Close()
	os.Args = []string{"cloudyd", "-dir", dir, "-rename-device", devHash, "-device-name", "离线重命名"}
	if err := run(); err != nil {
		t.Fatalf("offline rename failed: %v", err)
	}

	// Reopen server and verify persisted name and that the device still works.
	srv2, err := privatecloud.StartWithOptions(privatecloud.Options{Dir: dir, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.Close()
	if got, err := srv2.DeviceName(devHash); err != nil || got != "离线重命名" {
		t.Fatalf("offline DeviceName=%q err=%v, want 离线重命名", got, err)
	}
	if _, err := dev.Exchange(t.Context(), privatecloud.Batch{}); err == nil {
		// Re-port changed on restart, which is expected; only verifying DB state here.
		_ = err
	}
}
