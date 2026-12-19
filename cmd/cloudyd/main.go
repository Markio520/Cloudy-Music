// cloudyd serves one private library behind a local HTTPS reverse proxy.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

const (
	serverVersion    = "1.1.0"
	minClientVersion = "1.0.0"
	protocolSummary  = "v1 (/v1/pair,/v1/sync,/v1/packages) + order-v1 + extras-v1"
)

func init() {
	for _, arg := range os.Args[1:] {
		if arg == "-backup" || arg == "-status" || arg == "-devices" || arg == "-revoke" || arg == "-stop" ||
			strings.HasPrefix(arg, "-revoke=") {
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
	keep := 7
	isBackup := false
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-backup" || a == "--backup":
			isBackup = true
		case a == "-dir" || a == "--dir":
			if i+1 < len(args) {
				i++
				dir = args[i]
			}
		case strings.HasPrefix(a, "-dir="):
			dir = strings.TrimPrefix(a, "-dir=")
		case a == "-backup-keep" || a == "--backup-keep":
			if i+1 < len(args) {
				i++
				if v, err := strconv.Atoi(args[i]); err == nil {
					keep = v
				}
			}
		case strings.HasPrefix(a, "-backup-keep="):
			if v, err := strconv.Atoi(strings.TrimPrefix(a, "-backup-keep=")); err == nil {
				keep = v
			}
		default:
			// Other flags present (e.g. -restore, -verify-backup, -invite); use full flag.Parse().
			return
		}
	}
	if !isBackup || dir == "" {
		return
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

func main() {
	tryFastLocalBackup()
	dir := flag.String("dir", "", "专用数据目录")
	addr := flag.String("listen", "127.0.0.1:19763", "回环监听地址")
	tunnel := flag.Bool("tunnel", false, "直连本机 Tunnel，严格限制 HTTPS 域名、路径和请求大小")
	base := flag.String("base", "", "外部 HTTPS 地址")
	invite := flag.Bool("invite", false, "生成五分钟有效的单次配对链接并写入数据目录")
	backup := flag.Bool("backup", false, "备份服务器数据后退出")
	backupKeep := flag.Int("backup-keep", 7, "保留最近备份数量（0 表示不自动清理）")
	backupInterval := flag.Duration("backup-interval", 0, "后台定时备份间隔（如 12h，0 表示关闭）")
	verifyBackup := flag.String("verify-backup", "", "校验指定备份快照完整性并退出")
	restore := flag.String("restore", "", "预览恢复指定备份快照（加 -confirm 执行替换）")
	confirm := flag.Bool("confirm", false, "确认执行恢复等危险操作")
	status := flag.Bool("status", false, "查看服务器库标识、设备数与备份状态后退出")
	devices := flag.Bool("devices", false, "列出设备授权指纹后退出")
	revoke := flag.String("revoke", "", "撤销设备指纹后退出")
	stopRunning := flag.Bool("stop", false, "优雅停止正在运行的本机实例后退出")
	enableLog := flag.Bool("log", true, "记录脱敏轮转日志到数据目录 logs/")
	adminListen := flag.String("admin-listen", "", "可选本机管理页监听地址（默认关闭，仅限 127.0.0.1）")
	adminPassHash := flag.String("admin-password-hash", "", "管理员口令 SHA-256 十六进制摘要")
	memLimitMB := flag.Int("mem-limit", 10, "Go 运行时软内存上限 (MiB)")
	showVersion := flag.Bool("version", false, "显示版本与协议兼容范围后退出")
	flag.Parse()

	if *showVersion {
		fmt.Printf("cloudyd %s | 兼容客户端 >= %s | 协议 %s\n", serverVersion, minClientVersion, protocolSummary)
		return
	}
	if *memLimitMB > 0 {
		debug.SetGCPercent(10)
		debug.SetMemoryLimit(int64(*memLimitMB) << 20)
	}
	if *verifyBackup != "" {
		info, err := privatecloud.VerifyBackup(*verifyBackup)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("integrity=%s library=%s revision=%d devices=%d changes=%d size=%d\n",
			info.Integrity, info.Library, info.Revision, info.Devices, info.Changes, info.SizeBytes)
		return
	}
	if *dir == "" {
		log.Fatal("请指定 -dir")
	}
	if *restore != "" {
		info, err := privatecloud.RestoreServerBackup(*dir, *restore, *confirm)
		if err != nil {
			log.Fatal(err)
		}
		if !*confirm {
			fmt.Printf("PREVIEW integrity=%s library=%s revision=%d devices=%d changes=%d (加 -confirm 执行恢复)\n",
				info.Integrity, info.Library, info.Revision, info.Devices, info.Changes)
			return
		}
		fmt.Printf("RESTORED library=%s revision=%d devices=%d changes=%d\n",
			info.Library, info.Revision, info.Devices, info.Changes)
		return
	}

	if *stopRunning {
		ok, err := privatecloud.CallLocalShutdown(*dir)
		if err != nil {
			log.Fatal(err)
		}
		if !ok {
			fmt.Println("未发现正在运行的本机实例")
			return
		}
		fmt.Println("已发送优雅停止请求")
		return
	}

	// For one-shot management commands against a running server, route through the
	// authenticated local control channel so we never open a second SQLite instance.
	if *backup || *status || *devices || *revoke != "" || *stopRunning {
		runtime.GOMAXPROCS(1)
		debug.SetGCPercent(5)
		debug.FreeOSMemory()
	}
	switch {
	case *backup:
		if path, ok, err := privatecloud.CallLocalBackup(*dir, *backupKeep); ok {
			if err != nil {
				log.Fatal(err)
			}
			fmt.Println(path)
			return
		}
	case *status:
		if st, ok, err := privatecloud.CallLocalStatus(*dir); ok {
			if err != nil {
				log.Fatal(err)
			}
			fmt.Printf("version=%s library=%s devices=%d backups=%d\n", serverVersion, st.Library, st.Devices, st.Backups)
			return
		}
	case *devices:
		if ids, ok, err := privatecloud.CallLocalDevices(*dir); ok {
			if err != nil {
				log.Fatal(err)
			}
			for _, id := range ids {
				fmt.Println(id)
			}
			return
		}
	case *revoke != "":
		if ok, err := privatecloud.CallLocalRevoke(*dir, *revoke); ok {
			if err != nil {
				log.Fatal(err)
			}
			return
		}
	}

	oneShot := *backup || *devices || *revoke != "" || *status
	if oneShot {
		*addr = "127.0.0.1:0"
		*adminListen = ""
		*backupInterval = 0
		*enableLog = false
	}

	passHash := strings.TrimSpace(*adminPassHash)
	if *adminListen != "" && passHash == "" {
		secret := privatecloud.ID()
		secretFile := filepath.Join(*dir, "admin-secret.txt")
		if err := os.MkdirAll(*dir, 0700); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(secretFile, []byte(secret+"\n"), 0600); err != nil {
			log.Fatal(err)
		}
		sum := sha256.Sum256([]byte(secret))
		passHash = hex.EncodeToString(sum[:])
		fmt.Println("管理页一次性口令已写入", secretFile)
	}

	srv, err := privatecloud.StartWithOptions(privatecloud.Options{
		Dir:                *dir,
		Addr:               *addr,
		Base:               *base,
		Tunnel:             *tunnel,
		BackupKeep:         *backupKeep,
		BackupInterval:     *backupInterval,
		AdminAddr:          *adminListen,
		AdminPasswordHash:  passHash,
		EnableLogs:         *enableLog,
		EnableLocalControl: !oneShot,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	switch {
	case *backup:
		path, err := srv.BackupWithRetention(*backupKeep)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(path)
		return
	case *status:
		devs, err := srv.Devices()
		if err != nil {
			log.Fatal(err)
		}
		backups, _ := privatecloud.ListBackups(*dir)
		fmt.Printf("version=%s library=%s devices=%d backups=%d\n", serverVersion, srv.Library, len(devs), len(backups))
		return
	case *devices:
		ids, err := srv.Devices()
		if err != nil {
			log.Fatal(err)
		}
		for _, id := range ids {
			fmt.Println(id)
		}
		return
	case *revoke != "":
		if err := srv.Revoke(*revoke); err != nil {
			log.Fatal(err)
		}
		return
	}

	if *invite {
		text, err := srv.Invite()
		if err != nil {
			log.Fatal(err)
		}
		file := filepath.Join(*dir, "invite.txt")
		if err = os.WriteFile(file, []byte(text), 0600); err != nil {
			log.Fatal(err)
		}
		defer os.Remove(file)
		fmt.Println("单次配对链接已写入", file)
	}
	fmt.Println("私人云已启动", *addr)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case <-stop:
	case <-srv.ShutdownCh():
	}
}
