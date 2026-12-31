// cloudyd-ctl sends authenticated loopback management commands to a running
// cloudyd server without importing crypto/rand, net/http, or modernc.org/sqlite.
// Keeping this CLI free of Go 1.27's 32 MiB fips140 drbg.memory BSS keeps
// simultaneous server + CLI Private Bytes well under 100 MB on 2 GB Windows hosts.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const controlFileName = "control.json"

func init() {
	runtime.GOMAXPROCS(1)
	debug.SetGCPercent(10)
	debug.SetMemoryLimit(4 << 20)
}

func main() {
	os.Exit(runCtl(os.Args[1:], os.Stdout, os.Stderr))
}

func runCtl(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cloudyd-ctl", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "正在运行的 cloudyd 数据目录")
	backup := fs.Bool("backup", false, "请求运行中的 cloudyd 执行进程内热备份")
	backupKeep := fs.Int("backup-keep", 0, "保留最近备份数量（0 表示不自动清理；不填则按运行中服务器的设置）")
	status := fs.Bool("status", false, "查询运行中的 cloudyd 状态")
	devices := fs.Bool("devices", false, "列出运行中的 cloudyd 已授权设备指纹")
	revoke := fs.String("revoke", "", "撤销指定设备指纹授权")
	renameDevice := fs.String("rename-device", "", "重命名指定设备指纹（需配合 -device-name）")
	deviceName := fs.String("device-name", "", "与 -rename-device 配合指定新的设备名称")
	reset2FA := fs.Bool("reset-admin-2fa", false, "关闭运行中 cloudyd 管理页的二次验证并删除信任设备")
	unlock := fs.Bool("unlock-admin", false, "清除运行中 cloudyd 管理页的登录锁定，不改动口令和二次验证")
	stop := fs.Bool("stop", false, "优雅停止运行中的 cloudyd")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "无法识别的参数 %q；开关参数请写成 -名称=false\n", fs.Arg(0))
		return 2
	}
	keepSet := false
	fs.Visit(func(f *flag.Flag) { keepSet = keepSet || f.Name == "backup-keep" })

	if *dir == "" {
		fmt.Fprintln(stderr, "请指定 -dir")
		return 2
	}
	if *backupKeep < 0 {
		fmt.Fprintln(stderr, "-backup-keep 不能为负数")
		return 2
	}
	if *revoke != "" && !validHex64(*revoke) {
		fmt.Fprintln(stderr, "设备指纹格式无效（须为 64 位小写十六进制）")
		return 2
	}
	if *renameDevice != "" {
		if !validHex64(*renameDevice) {
			fmt.Fprintln(stderr, "设备指纹格式无效（须为 64 位小写十六进制）")
			return 2
		}
		if strings.TrimSpace(*deviceName) == "" {
			fmt.Fprintln(stderr, "请配合 -device-name 指定新的设备名称")
			return 2
		}
	} else if *deviceName != "" {
		fmt.Fprintln(stderr, "-device-name 需配合 -rename-device 使用")
		return 2
	}

	addr, token, err := readControl(*dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	switch {
	case *backup:
		body := "{}"
		if keepSet {
			body = `{"keep":` + strconv.Itoa(*backupKeep) + `}`
		}
		resp, err := postControl(addr, token, "/control/backup", body)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		path := unescapeJSON(extractJSONString(resp, `"path":"`))
		if path == "" {
			fmt.Fprintln(stderr, "本机管理通道未返回备份路径")
			return 1
		}
		fmt.Fprintln(stdout, path)
	case *status:
		resp, err := postControl(addr, token, "/control/status", "")
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, strings.TrimSpace(resp))
	case *devices:
		resp, err := postControl(addr, token, "/control/devices", "")
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, strings.TrimSpace(resp))
	case *revoke != "":
		if _, err := postControl(addr, token, "/control/revoke", `{"hash":"`+*revoke+`"}`); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "已撤销设备授权")
	case *renameDevice != "":
		body := `{"hash":"` + *renameDevice + `","name":` + quoteJSONString(*deviceName) + `}`
		if _, err := postControl(addr, token, "/control/rename-device", body); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "设备名称已更新")
	case *reset2FA:
		if _, err := postControl(addr, token, "/control/reset-admin-2fa", ""); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "已关闭管理页二次验证，备用码与信任设备已清除")
	case *unlock:
		if _, err := postControl(addr, token, "/control/unlock-admin", ""); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "已清除管理页登录锁定")
	case *stop:
		if _, err := postControl(addr, token, "/control/shutdown", ""); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if !waitControlRemoval(*dir, 5*time.Second) {
			fmt.Fprintln(stderr, "已发送停止请求，但等待本机实例退出超时")
			return 1
		}
		fmt.Fprintln(stdout, "已发送优雅停止请求")
	default:
		fmt.Fprintln(stderr, "请指定操作：-backup / -status / -devices / -revoke / -rename-device / -reset-admin-2fa / -unlock-admin / -stop")
		return 2
	}
	return 0
}

func quoteJSONString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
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

func waitControlRemoval(dir string, timeout time.Duration) bool {
	ctrlPath := filepath.Join(dir, controlFileName)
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

func readControl(dir string) (string, string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, controlFileName))
	if err != nil {
		return "", "", fmt.Errorf("未找到运行中的 cloudyd 本机管理通道 (%s): %w", controlFileName, err)
	}
	s := string(raw)
	addr := extractJSONString(s, `"addr":"`)
	token := extractJSONString(s, `"token":"`)
	if addr == "" || token == "" || !strings.HasPrefix(addr, "127.0.0.1:") {
		return "", "", errors.New("本机管理通道配置无效")
	}
	return addr, token, nil
}

func postControl(addr, token, endpoint, body string) (string, error) {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return "", fmt.Errorf("无法连接运行中的 cloudyd (%s): %w", addr, err)
	}
	defer conn.Close()
	timeout := 45 * time.Second
	if endpoint == "/control/backup" {
		timeout = 5 * time.Minute
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))

	req := "POST " + endpoint + " HTTP/1.0\r\nHost: " + addr +
		"\r\nConnection: close\r\nContent-Type: application/json\r\nX-Cloudy-Control-Token: " + token +
		"\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
	if _, err := io.WriteString(conn, req); err != nil {
		return "", err
	}
	const maxResponse = 256 << 10
	raw, err := io.ReadAll(io.LimitReader(conn, maxResponse+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxResponse {
		return "", errors.New("本机管理通道响应过大")
	}
	head, respBody, ok := strings.Cut(string(raw), "\r\n\r\n")
	if !ok {
		return "", errors.New("本机管理通道响应格式无效")
	}
	statusLine, _, _ := strings.Cut(head, "\r\n")
	fields := strings.SplitN(statusLine, " ", 3)
	if len(fields) < 2 || !strings.HasPrefix(fields[0], "HTTP/1.") || fields[1] != "200" {
		if msg := unescapeJSON(extractJSONString(respBody, `"error":"`)); msg != "" {
			return "", errors.New(msg)
		}
		return "", fmt.Errorf("本机管理通道返回异常: %s", statusLine)
	}
	return respBody, nil
}

func extractJSONString(s, prefix string) string {
	i := strings.Index(s, prefix)
	if i < 0 {
		return ""
	}
	rest := s[i+len(prefix):]
	var out strings.Builder
	escaped := false
	for idx := 0; idx < len(rest); idx++ {
		ch := rest[idx]
		if escaped {
			out.WriteByte('\\')
			out.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			return out.String()
		}
		out.WriteByte(ch)
	}
	return ""
}

func unescapeJSON(s string) string {
	// The daemon's JSON encoder also escapes '&' in Windows paths as \u0026.
	value, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		return ""
	}
	return value
}
