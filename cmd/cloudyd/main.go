// cloudyd serves one private library behind a local HTTPS reverse proxy.
package main

import (
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

const (
	serverVersion    = privatecloud.ServerVersion
	minClientVersion = "1.0.0"
	protocolSummary  = "v1 (/v1/pair,/v1/sync,/v1/order,/v1/extras,/v1/profile,/v1/capabilities,/v1/packages,/v1/package-info,/v1/bridge,/v1/login,/v1/register,/v1/account,/v1/account-recovery,/v1/my-devices) + order-v1 + extras-v1 + profile-v1"
)

func init() {
	for _, arg := range os.Args[1:] {
		if !strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "---") {
			continue
		}
		trimmed := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
		if trimmed == "backup" || trimmed == "status" || trimmed == "devices" || trimmed == "revoke" || trimmed == "rename-device" || trimmed == "stop" ||
			strings.HasPrefix(trimmed, "revoke=") || strings.HasPrefix(trimmed, "rename-device=") {
			runtime.GOMAXPROCS(1)
			debug.SetGCPercent(5)
			debug.SetMemoryLimit(4 << 20)
			debug.FreeOSMemory()
			return
		}
	}
}

// tryFastLocalBackup handles the common `-dir <d> -backup [-backup-keep N]` invocation
// before flag.Parse() allocates flag tables, keeping short-lived CLI memory minimal.
func tryFastLocalBackup() {
	var dir string
	keep, explicit := -1, false
	isBackup := false
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-backup" || a == "--backup":
			isBackup = true
		case a == "-dir" || a == "--dir":
			if i+1 >= len(args) {
				return
			}
			i++
			dir = args[i]
		case strings.HasPrefix(a, "-dir="):
			dir = strings.TrimPrefix(a, "-dir=")
		case strings.HasPrefix(a, "--dir="):
			dir = strings.TrimPrefix(a, "--dir=")
		case a == "-backup-keep" || a == "--backup-keep":
			if i+1 >= len(args) {
				return
			}
			i++
			v, err := strconv.Atoi(args[i])
			if err != nil || v < 0 {
				return
			}
			keep, explicit = v, true
		case strings.HasPrefix(a, "-backup-keep="):
			v, err := strconv.Atoi(strings.TrimPrefix(a, "-backup-keep="))
			if err != nil || v < 0 {
				return
			}
			keep, explicit = v, true
		case strings.HasPrefix(a, "--backup-keep="):
			v, err := strconv.Atoi(strings.TrimPrefix(a, "--backup-keep="))
			if err != nil || v < 0 {
				return
			}
			keep, explicit = v, true
		default:
			// Other flags present (e.g. -restore, -verify-backup, -invite); use full flag.Parse().
			return
		}
	}
	if !isBackup || dir == "" {
		return
	}
	if env := strings.TrimSpace(os.Getenv("CLOUDYD_BACKUP_KEEP")); !explicit && env != "" {
		v, err := strconv.Atoi(env)
		if err != nil || v < 0 {
			return // reported by the full parser
		}
		keep = v
	}
	path, ok, err := privatecloud.CallLocalBackup(dir, keep)
	if !ok {
		return
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(path)
	os.Exit(0)
}

func readAdminHash(r io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 257))
	if err != nil || len(raw) > 256 || !utf8.Valid(raw) || strings.TrimSpace(string(raw)) == "" {
		return "", errors.New("管理口令为空、过长或读取失败")
	}
	return privatecloud.HashAdminPassword(string(raw)), nil
}

func readAdminHashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("无法读取管理口令文件: %w", err)
	}
	defer f.Close()
	// Allow trailing CR/LF beyond the 256-byte secret limit.
	raw, err := io.ReadAll(io.LimitReader(f, 260))
	if err != nil {
		return "", errors.New("管理口令为空、过长或读取失败")
	}
	secret := strings.TrimRight(string(raw), "\r\n")
	if len(secret) > 256 || !utf8.ValidString(secret) || strings.TrimSpace(secret) == "" {
		return "", errors.New("管理口令为空、过长或读取失败")
	}
	return privatecloud.HashAdminPassword(secret), nil
}

func waitControlRemoval(dir string, timeout time.Duration) bool {
	ctrlPath := filepath.Join(dir, "control.json")
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(ctrlPath); errors.Is(err, os.ErrNotExist) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func validHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

type cliConfig struct {
	dir              string
	addr             string
	tunnel           bool
	lan              bool
	lanAdapter       string
	allowNonLoopback bool
	trustedProxies   string
	base             string
	invite           bool
	backup           bool
	backupKeep       int
	backupKeepSet    bool // by flag or environment
	backupInterval   time.Duration
	verifyBackup     string
	restore          string
	confirm          bool
	status           bool
	devices          bool
	revoke           string
	renameDevice     string
	deviceName       string
	stopRunning      bool
	enableLog        bool
	logStdout        bool
	adminListen      string
	adminCert        string
	adminKey         string
	adminStdin       bool
	adminPassFile    string
	adminPassHash    string
	resetAdmin2FA    bool
	unlockAdmin      bool
	memLimitMB       int
	showVersion      bool
}

func envString(getenv func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(getenv func(string) string, key string, fallback bool) (bool, error) {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("环境变量 %s 值无效: %q", key, v)
	}
	return b, nil
}

func envInt(getenv func(string) string, key string, fallback int) (int, error) {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("环境变量 %s 值无效: %q", key, v)
	}
	return n, nil
}

func envDuration(getenv func(string) string, key string, fallback time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("环境变量 %s 值无效: %q", key, v)
	}
	return d, nil
}

func parseConfig(args []string, getenv func(string) string) (cliConfig, error) {
	var cfg cliConfig
	var err error
	defTunnel, err := envBool(getenv, "CLOUDYD_TUNNEL", false)
	if err != nil {
		return cfg, err
	}
	defLAN, err := envBool(getenv, "CLOUDYD_LAN", false)
	if err != nil {
		return cfg, err
	}
	defAllowNonLoopback, err := envBool(getenv, "CLOUDYD_ALLOW_NON_LOOPBACK", false)
	if err != nil {
		return cfg, err
	}
	defBackupKeep, err := envInt(getenv, "CLOUDYD_BACKUP_KEEP", 7)
	if err != nil {
		return cfg, err
	}
	defBackupInterval, err := envDuration(getenv, "CLOUDYD_BACKUP_INTERVAL", 0)
	if err != nil {
		return cfg, err
	}
	defMemLimit, err := envInt(getenv, "CLOUDYD_MEM_LIMIT", 10)
	if err != nil {
		return cfg, err
	}
	defLogStdout, err := envBool(getenv, "CLOUDYD_LOG_STDOUT", false)
	if err != nil {
		return cfg, err
	}

	fs := flag.NewFlagSet("cloudyd", flag.ContinueOnError)
	fs.StringVar(&cfg.dir, "dir", envString(getenv, "CLOUDYD_DIR", ""), "专用数据目录")
	fs.StringVar(&cfg.addr, "listen", envString(getenv, "CLOUDYD_LISTEN", "127.0.0.1:19763"), "监听地址（默认仅回环）")
	fs.BoolVar(&cfg.tunnel, "tunnel", defTunnel, "直连本机 Tunnel，严格限制 HTTPS 域名、路径和请求大小")
	fs.BoolVar(&cfg.lan, "lan", defLAN, "局域网访问：同步端口以自签证书接受局域网的 HTTPS 连接")
	fs.StringVar(&cfg.lanAdapter, "lan-interface", envString(getenv, "CLOUDYD_LAN_INTERFACE", ""), "邀请中使用哪块网卡的地址（默认取有默认网关的物理网卡）")
	fs.BoolVar(&cfg.allowNonLoopback, "allow-non-loopback", defAllowNonLoopback, "允许监听非回环地址（需配合显式 HTTPS -base）")
	fs.StringVar(&cfg.trustedProxies, "trusted-proxies", envString(getenv, "CLOUDYD_TRUSTED_PROXIES", ""), "可信代理的地址或 CIDR，多个用逗号分隔；只采信它们转发的 X-Forwarded-For（默认都不信任）")
	fs.StringVar(&cfg.base, "base", envString(getenv, "CLOUDYD_BASE", ""), "外部 HTTPS 地址")
	fs.BoolVar(&cfg.invite, "invite", false, "生成五分钟有效的管理员单次配对链接并写入数据目录")
	fs.BoolVar(&cfg.backup, "backup", false, "备份服务器数据后退出")
	fs.IntVar(&cfg.backupKeep, "backup-keep", defBackupKeep, "保留最近备份数量（0 表示不自动清理）")
	fs.DurationVar(&cfg.backupInterval, "backup-interval", defBackupInterval, "后台定时备份间隔（如 12h，0 表示关闭）")
	fs.StringVar(&cfg.verifyBackup, "verify-backup", "", "校验指定备份快照完整性并退出")
	fs.StringVar(&cfg.restore, "restore", "", "预览恢复指定备份快照（加 -confirm 执行替换）")
	fs.BoolVar(&cfg.confirm, "confirm", false, "确认执行恢复等危险操作")
	fs.BoolVar(&cfg.status, "status", false, "查看服务器库标识、设备数与备份状态后退出")
	fs.BoolVar(&cfg.devices, "devices", false, "列出设备授权指纹后退出")
	fs.StringVar(&cfg.revoke, "revoke", "", "撤销设备指纹后退出")
	fs.StringVar(&cfg.renameDevice, "rename-device", "", "重命名指定设备指纹后退出（需配合 -device-name）")
	fs.StringVar(&cfg.deviceName, "device-name", "", "与 -rename-device 配合指定新的设备名称")
	fs.BoolVar(&cfg.stopRunning, "stop", false, "优雅停止正在运行的本机实例后退出")
	fs.BoolVar(&cfg.enableLog, "log", true, "记录脱敏轮转日志到数据目录 logs/")
	fs.BoolVar(&cfg.logStdout, "log-stdout", defLogStdout, "将脱敏运行日志同时输出到标准错误（适合容器/systemd）")
	fs.StringVar(&cfg.adminListen, "admin-listen", envString(getenv, "CLOUDYD_ADMIN_LISTEN", ""), "管理页监听地址（默认关闭，非回环需证书和私钥）")
	fs.StringVar(&cfg.adminCert, "admin-cert", envString(getenv, "CLOUDYD_ADMIN_CERT", ""), "管理页 HTTPS 证书链 PEM 文件")
	fs.StringVar(&cfg.adminKey, "admin-key", envString(getenv, "CLOUDYD_ADMIN_KEY", ""), "管理页 HTTPS 私钥 PEM 文件")
	fs.BoolVar(&cfg.adminStdin, "admin-password-stdin", false, "从标准输入读取管理口令直到 EOF，最多 256 字节，不去掉换行")
	fs.StringVar(&cfg.adminPassFile, "admin-password-file", envString(getenv, "CLOUDYD_ADMIN_PASSWORD_FILE", ""), "从 UTF-8 文件读取管理口令（自动去掉末尾换行）")
	fs.StringVar(&cfg.adminPassHash, "admin-password-hash", "", "管理员口令摘要（bcrypt-sha256$…；旧版 SHA-256 十六进制仍可用）")
	fs.BoolVar(&cfg.resetAdmin2FA, "reset-admin-2fa", false, "在本机关闭管理页二次验证并删除全部信任设备后退出")
	fs.BoolVar(&cfg.unlockAdmin, "unlock-admin", false, "清除运行中服务器管理页的登录锁定后退出，不改动口令和二次验证")
	fs.IntVar(&cfg.memLimitMB, "mem-limit", defMemLimit, "Go 运行时软内存上限 (MiB)")
	fs.BoolVar(&cfg.showVersion, "version", false, "显示版本与协议兼容范围后退出")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	// "-confirm false" would otherwise count as -confirm, and every option
	// behind the stray word would be ignored.
	if fs.NArg() > 0 {
		return cfg, fmt.Errorf("无法识别的参数 %q；开关参数请写成 -名称=false", fs.Arg(0))
	}
	cfg.backupKeepSet = strings.TrimSpace(getenv("CLOUDYD_BACKUP_KEEP")) != ""
	fs.Visit(func(f *flag.Flag) { cfg.backupKeepSet = cfg.backupKeepSet || f.Name == "backup-keep" })
	return cfg, nil
}

func resolveAdminPassHash(cfg cliConfig, stdin io.Reader) (passHash string, generated string, err error) {
	passHash = strings.TrimSpace(cfg.adminPassHash)
	sources := 0
	if passHash != "" {
		sources++
	}
	if cfg.adminStdin {
		sources++
	}
	if cfg.adminPassFile != "" {
		sources++
	}
	if sources > 1 {
		return "", "", errors.New("请只指定一种管理口令来源")
	}
	switch {
	case cfg.adminStdin:
		passHash, err = readAdminHash(stdin)
		if err != nil {
			return "", "", err
		}
	case cfg.adminPassFile != "":
		passHash, err = readAdminHashFile(cfg.adminPassFile)
		if err != nil {
			return "", "", err
		}
	case passHash == "":
		generated = privatecloud.ID()
		passHash = privatecloud.HashAdminPassword(generated)
	}
	return passHash, generated, nil
}

func main() {
	tryFastLocalBackup()
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := parseConfig(os.Args[1:], os.Getenv)
	if err != nil {
		return err
	}

	if cfg.showVersion {
		fmt.Printf("cloudyd %s | 兼容客户端 >= %s | 协议 %s\n", serverVersion, minClientVersion, protocolSummary)
		return nil
	}
	if cfg.backupKeep < 0 {
		return errors.New("-backup-keep 不能为负数")
	}
	if cfg.memLimitMB > 0 {
		debug.SetGCPercent(10)
		debug.SetMemoryLimit(int64(cfg.memLimitMB) << 20)
	}
	if cfg.verifyBackup != "" {
		info, err := privatecloud.VerifyBackup(cfg.verifyBackup)
		if err != nil {
			return err
		}
		fmt.Printf("integrity=%s library=%s revision=%d devices=%d changes=%d size=%d\n",
			info.Integrity, info.Library, info.Revision, info.Devices, info.Changes, info.SizeBytes)
		return nil
	}
	if cfg.dir == "" {
		return errors.New("请指定 -dir")
	}
	if cfg.restore != "" {
		info, err := privatecloud.RestoreServerBackup(cfg.dir, cfg.restore, cfg.confirm)
		if err != nil {
			return err
		}
		if !cfg.confirm {
			fmt.Printf("PREVIEW integrity=%s library=%s revision=%d devices=%d changes=%d (加 -confirm 执行恢复)\n",
				info.Integrity, info.Library, info.Revision, info.Devices, info.Changes)
			fmt.Printf("成员数：当前 %d，恢复后 %d\n", info.CurrentUsers, info.Users)
			if info.MissingRecord != "" {
				fmt.Printf("缺少恢复保护记录 %s：请先从原数据目录或备份归档中找回，放进数据目录后再恢复；否则已配对的设备可能都会停止同步\n", info.MissingRecord)
			}
			return nil
		}
		fmt.Printf("RESTORED library=%s revision=%d devices=%d changes=%d\n",
			info.Library, info.Revision, info.Devices, info.Changes)
		if info.StaleDevices {
			fmt.Println("在该备份之后同步过的设备会停止同步并提示“云端同步版本早于本机”，本机歌单不受影响，处理方法见备份恢复说明")
		}
		return nil
	}

	if cfg.revoke != "" && !validHex64(cfg.revoke) {
		return errors.New("设备指纹格式无效（须为 64 位小写十六进制）")
	}
	if cfg.renameDevice != "" {
		if !validHex64(cfg.renameDevice) {
			return errors.New("设备指纹格式无效（须为 64 位小写十六进制）")
		}
		if strings.TrimSpace(cfg.deviceName) == "" {
			return errors.New("请配合 -device-name 指定新的设备名称")
		}
	} else if cfg.deviceName != "" {
		return errors.New("-device-name 需配合 -rename-device 使用")
	}
	if cfg.resetAdmin2FA {
		if err := privatecloud.ResetAdminTwoFactor(cfg.dir); err != nil {
			return err
		}
		fmt.Println("已关闭管理页二次验证，备用码与信任设备已清除")
		return nil
	}
	if cfg.unlockAdmin {
		if err := privatecloud.UnlockAdminLogin(cfg.dir); err != nil {
			return err
		}
		fmt.Println("已清除管理页登录锁定")
		return nil
	}
	if cfg.stopRunning {
		ok, err := privatecloud.CallLocalShutdown(cfg.dir)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Println("未发现正在运行的本机实例")
			return nil
		}
		if !waitControlRemoval(cfg.dir, 5*time.Second) {
			return errors.New("已发送停止请求，但等待本机实例退出超时")
		}
		fmt.Println("已发送优雅停止请求")
		return nil
	}

	// For one-shot management commands against a running server, route through the
	// authenticated local control channel so we never open a second SQLite instance.
	if cfg.backup || cfg.status || cfg.devices || cfg.revoke != "" || cfg.renameDevice != "" || cfg.stopRunning {
		runtime.GOMAXPROCS(1)
		debug.SetGCPercent(5)
		debug.FreeOSMemory()
	}
	switch {
	case cfg.backup:
		keep := cfg.backupKeep
		if !cfg.backupKeepSet {
			keep = -1
		}
		if path, ok, err := privatecloud.CallLocalBackup(cfg.dir, keep); ok {
			if err != nil {
				return err
			}
			fmt.Println(path)
			return nil
		}
	case cfg.status:
		if st, ok, err := privatecloud.CallLocalStatus(cfg.dir); ok {
			if err != nil {
				return err
			}
			fmt.Printf("version=%s library=%s devices=%d backups=%d\n", serverVersion, st.Library, st.Devices, st.Backups)
			return nil
		}
	case cfg.devices:
		if ids, ok, err := privatecloud.CallLocalDevices(cfg.dir); ok {
			if err != nil {
				return err
			}
			for _, id := range ids {
				fmt.Println(id)
			}
			return nil
		}
	case cfg.revoke != "":
		if ok, err := privatecloud.CallLocalRevoke(cfg.dir, cfg.revoke); ok {
			return err
		}
	case cfg.renameDevice != "":
		if ok, err := privatecloud.LocalRenameDevice(cfg.dir, cfg.renameDevice, cfg.deviceName); ok {
			if err != nil {
				return err
			}
			fmt.Println("设备名称已更新")
			return nil
		}
	}

	oneShot := cfg.backup || cfg.devices || cfg.revoke != "" || cfg.renameDevice != "" || cfg.status
	if oneShot {
		dbPath := filepath.Join(cfg.dir, "server.sqlite")
		if info, err := os.Stat(dbPath); err != nil || info.IsDir() {
			return fmt.Errorf("数据目录中未找到服务器数据库 (%s)，请核对 -dir", dbPath)
		}
		cfg.addr = "127.0.0.1:0"
		cfg.allowNonLoopback = false
		cfg.tunnel = false
		cfg.lan = false
		cfg.trustedProxies = ""
		cfg.base = ""
		cfg.adminListen = ""
		cfg.backupInterval = 0
		cfg.enableLog = false
		cfg.logStdout = false
	}

	var passHash, generated string
	var adminTLS *tls.Config
	if cfg.adminListen != "" {
		if cfg.adminCert != "" || cfg.adminKey != "" {
			pair, err := tls.LoadX509KeyPair(cfg.adminCert, cfg.adminKey)
			if err != nil {
				return errors.New("管理页 HTTPS 证书或私钥加载失败")
			}
			adminTLS = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
		}
		passHash, generated, err = resolveAdminPassHash(cfg, os.Stdin)
		if err != nil {
			return err
		}
	}

	srv, err := privatecloud.StartWithOptions(privatecloud.Options{
		Dir:                cfg.dir,
		Addr:               cfg.addr,
		Base:               cfg.base,
		Tunnel:             cfg.tunnel,
		LAN:                cfg.lan,
		LANAdapter:         cfg.lanAdapter,
		AllowNonLoopback:   cfg.allowNonLoopback,
		TrustedProxies:     cfg.trustedProxies,
		BackupKeep:         cfg.backupKeep,
		BackupInterval:     cfg.backupInterval,
		AdminAddr:          cfg.adminListen,
		AdminTLS:           adminTLS,
		AdminPasswordHash:  passHash,
		EnableLogs:         cfg.enableLog,
		LogStdout:          cfg.logStdout,
		EnableLocalControl: !oneShot,
	})
	if err != nil {
		return err
	}
	defer srv.Close()
	if name := srv.MissingRestoreRecord(); name != "" {
		fmt.Fprintf(os.Stderr, "缺少恢复保护记录 %s，已配对的设备会停止同步。请停止服务，把原文件放回数据目录后再启动\n", name)
	}
	if !oneShot {
		_ = os.Remove(filepath.Join(cfg.dir, "admin-secret.txt"))
		_ = os.Remove(filepath.Join(cfg.dir, "invite.txt"))
	}
	if generated != "" {
		secretFile := filepath.Join(cfg.dir, "admin-secret.txt")
		if err := os.WriteFile(secretFile, []byte(generated+"\n"), 0600); err != nil {
			return errors.New("无法保存本次启动的管理口令")
		}
		defer os.Remove(secretFile)
		fmt.Println("本次启动的管理口令已写入", secretFile)
	}

	switch {
	case cfg.backup:
		path, err := srv.BackupWithRetention(cfg.backupKeep)
		if err != nil {
			return err
		}
		fmt.Println(path)
		return nil
	case cfg.status:
		devs, err := srv.Devices()
		if err != nil {
			return err
		}
		backups, _ := privatecloud.ListBackups(cfg.dir)
		fmt.Printf("version=%s library=%s devices=%d backups=%d\n", serverVersion, srv.Library, len(devs), len(backups))
		return nil
	case cfg.devices:
		ids, err := srv.Devices()
		if err != nil {
			return err
		}
		for _, id := range ids {
			fmt.Println(id)
		}
		return nil
	case cfg.revoke != "":
		return srv.Revoke(cfg.revoke)
	case cfg.renameDevice != "":
		if err := srv.RenameDevice(cfg.renameDevice, cfg.deviceName); err != nil {
			return err
		}
		fmt.Println("设备名称已更新")
		return nil
	}

	if cfg.invite {
		text, err := srv.Invite()
		if err != nil {
			return err
		}
		file := filepath.Join(cfg.dir, "invite.txt")
		if err = os.WriteFile(file, []byte(text), 0600); err != nil {
			return err
		}
		defer os.Remove(file)
		fmt.Println("单次配对链接已写入", file)
	}
	fmt.Println("私人云已启动", srv.ListenAddr())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	select {
	case <-stop:
	case <-srv.ShutdownCh():
	}
	return nil
}
