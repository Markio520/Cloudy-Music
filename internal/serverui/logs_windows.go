package serverui

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

const (
	maxLogTailBytes   = 64 << 10 // 64 KB hard cap, read on-demand only
	diskUsageCacheTTL = 10 * time.Second
)

type diskUsage struct {
	dataBytes   int64
	backupBytes int64
}

type diskUsageCacheEntry struct {
	at    time.Time
	usage diskUsage
}

var (
	diskUsageMu    sync.Mutex
	diskUsageCache = map[string]diskUsageCacheEntry{}
)

func diskUsageCacheKey(dir string) string {
	return strings.ToLower(filepath.Clean(dir))
}

func invalidateDiskUsageCache(dir string) {
	if dir == "" {
		return
	}
	diskUsageMu.Lock()
	delete(diskUsageCache, diskUsageCacheKey(dir))
	diskUsageMu.Unlock()
}

func measureDiskUsage(dir string) diskUsage {
	var u diskUsage
	if dir == "" {
		return u
	}
	key := diskUsageCacheKey(dir)
	now := time.Now()
	diskUsageMu.Lock()
	if entry, ok := diskUsageCache[key]; ok && now.Sub(entry.at) < diskUsageCacheTTL {
		diskUsageMu.Unlock()
		return entry.usage
	}
	diskUsageMu.Unlock()

	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, e := filepath.Rel(dir, path)
		if e != nil {
			return nil
		}
		rel = filepath.ToSlash(strings.ToLower(rel))
		name := strings.ToLower(d.Name())
		isBackup := strings.HasPrefix(rel, "backups/") ||
			strings.HasPrefix(name, "space-") ||
			strings.HasPrefix(name, "pre-users-") ||
			(strings.HasPrefix(name, "backup-") && strings.HasSuffix(name, ".sqlite")) ||
			(strings.HasPrefix(name, "pre-restore-") && strings.HasSuffix(name, ".sqlite"))
		if isBackup {
			u.backupBytes += info.Size()
		} else {
			u.dataBytes += info.Size()
		}
		return nil
	})
	diskUsageMu.Lock()
	if len(diskUsageCache) >= 8 {
		clear(diskUsageCache)
	}
	diskUsageCache[key] = diskUsageCacheEntry{at: now, usage: u}
	diskUsageMu.Unlock()
	return u
}

var (
	secretBearerRe = regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9._~+/-]+`)
	secretParamRe  = regexp.MustCompile(`(?i)((?:token|password|secret|authorization|cookie|csrf|api[_-]?key)=)[^\s&;,"']+`)
	secretHashRe   = regexp.MustCompile(`(?i)(#(?:register-|reset-)?)[a-z0-9_-]{6,}`)
)

func sanitizeLogText(raw string) string {
	s := secretBearerRe.ReplaceAllString(raw, "$1[REDACTED]")
	s = secretParamRe.ReplaceAllString(s, "$1[REDACTED]")
	s = secretHashRe.ReplaceAllString(s, "$1[REDACTED]")
	return s
}

func readLogTail(dir string) (string, bool, error) {
	path := filepath.Join(dir, "logs", "cloudyd.log")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	truncated := false
	offset := int64(0)
	if info.Size() > maxLogTailBytes {
		offset = info.Size() - maxLogTailBytes
		truncated = true
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return "", false, err
		}
	}
	buf, err := io.ReadAll(io.LimitReader(f, maxLogTailBytes))
	if err != nil {
		return "", false, err
	}
	text := string(buf)
	if truncated {
		if idx := strings.IndexByte(text, '\n'); idx >= 0 {
			text = text[idx+1:]
		}
	}
	clean := sanitizeLogText(text)
	if len(clean) > maxLogTailBytes {
		clean = clean[len(clean)-maxLogTailBytes:]
		if idx := strings.IndexByte(clean, '\n'); idx >= 0 {
			clean = clean[idx+1:]
		}
		truncated = true
	}
	return clean, truncated, nil
}

func filterLogLines(raw string, level int) []string {
	if raw == "" {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out []string
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if level == 0 {
			out = append(out, t)
			continue
		}
		upper := strings.ToUpper(t)
		isErr := strings.Contains(upper, "ERR") || strings.Contains(upper, "FAIL") || strings.Contains(upper, "PANIC") || strings.Contains(upper, "FATAL")
		isWarn := strings.Contains(upper, "WARN") || strings.Contains(upper, "DENY") || strings.Contains(upper, "REJECT") || strings.Contains(upper, "LIMIT")
		switch level {
		case 1: // 警告及错误
			if isWarn || isErr {
				out = append(out, t)
			}
		case 2: // 仅错误
			if isErr {
				out = append(out, t)
			}
		}
	}
	return out
}

func (w *window) diagnosticSummary() string {
	stateLabel := "已停止"
	if w.online {
		stateLabel = "运行中"
	}
	ver := strings.TrimSpace(w.status.Version)
	if ver == "" {
		ver = cloud.ServerVersion
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Cloudy Server 诊断摘要（已脱敏，不含密码与 Token）\n")
	fmt.Fprintf(&b, "服务版本: v%s\n", ver)
	fmt.Fprintf(&b, "生成时间: %s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "服务状态: %s\n", stateLabel)
	fmt.Fprintf(&b, "同步端口: 127.0.0.1:%s\n", w.effectivePort())
	if rawBase := strings.TrimSpace(w.Base); rawBase != "" {
		if base, err := remoteBase(rawBase); err == nil && base != "" {
			fmt.Fprintf(&b, "外部入口: %s\n", base)
		} else {
			fmt.Fprintf(&b, "外部入口: (格式待修正)\n")
		}
	} else {
		fmt.Fprintf(&b, "外部入口: 仅本机\n")
	}
	fmt.Fprintf(&b, "局域网访问: %v\n", w.LAN)
	keep := w.backupKeep()
	fmt.Fprintf(&b, "自动备份: %v · 保留 %d 份\n", w.Daily, keep)
	fmt.Fprintf(&b, "开机启动: %v\n", w.autorun)
	if w.online {
		fmt.Fprintf(&b, "用户数: %d · 设备数: %d · 备份数: %d\n", len(w.users), w.status.Devices, w.status.Backups)
		fmt.Fprintf(&b, "修订号: %d · 变更数: %d\n", w.status.Revision, w.status.Changes)
		webState := "关闭"
		if w.status.AdminAddr == webAddr {
			webState = "本机已开启 (127.0.0.1:19764)"
		}
		fmt.Fprintf(&b, "网页管理: %s\n", webState)
	}
	fmt.Fprintf(&b, "数据占用: %s · 备份占用: %s\n", formatBytes(w.usageBytes.dataBytes), formatBytes(w.usageBytes.backupBytes))
	if w.logTail != "" {
		lines := filterLogLines(w.logTail, 1)
		if len(lines) > 12 {
			lines = lines[len(lines)-12:]
		}
		if len(lines) > 0 {
			fmt.Fprintf(&b, "\n最近警告/错误日志（脱敏）:\n%s\n", strings.Join(lines, "\n"))
		}
	}
	return b.String()
}

// proxyEntry returns the domain and public port of the external address. Nginx
// compares domains in lower case.
func proxyEntry(base string) (host, port string) {
	host, port = "music.example.com", "443"
	base = strings.TrimSpace(base)
	if !strings.Contains(base, "://") {
		base = "https://" + base
	}
	if parsed, err := url.Parse(base); err == nil && parsed.Hostname() != "" {
		host = strings.ToLower(parsed.Hostname())
		if parsed.Port() != "" {
			port = parsed.Port()
		}
	}
	return host, port
}

func reverseProxyCaddy(port, base string) string {
	host, public := proxyEntry(base)
	if public != "443" {
		host += ":" + public
	}
	port = strings.TrimSpace(port)
	if port == "" {
		port = "19763"
	}
	return fmt.Sprintf(`# 仅转发同步端口 127.0.0.1:%s，不转发网页管理端口 19764 与本机控制通道
# 网页管理如需放公网，按部署文档用命令行启动，由 cloudyd 自带 HTTPS 提供
%s {
    @cloudy_4k {
        method POST
        path /v1/login /v1/register /v1/account /v1/account-recovery
        expression `+"`!{http.request.uri}.contains(\"?\")`"+`
    }
    @cloudy_1k {
        method POST
        path /v1/my-devices /v1/pair /v1/capabilities /v1/packages /v1/package-info /v1/bridge
        expression `+"`!{http.request.uri}.contains(\"?\")`"+`
    }
    @cloudy_1m {
        method POST
        path /v1/profile /v1/extras
        expression `+"`!{http.request.uri}.contains(\"?\")`"+`
    }
    @cloudy_2m {
        method POST
        path /v1/order /v1/sync
        expression `+"`!{http.request.uri}.contains(\"?\")`"+`
    }

    # 只放行根路径的 GET：浏览器打开邀请链接时显示静态说明页。
    @cloudy_join {
        method GET
        path /
        expression `+"`{http.request.uri} == \"/\"`"+`
    }

    handle @cloudy_join {
        reverse_proxy 127.0.0.1:%s {
            header_up -Authorization
            header_up -X-Forwarded-Authorization
            header_up -X-Cloudy-Control-Token
            header_up -Cookie
        }
    }
    handle @cloudy_4k {
        request_body {
            max_size 4096
        }
        reverse_proxy 127.0.0.1:%s {
            header_up -X-Forwarded-Authorization
            header_up -X-Cloudy-Control-Token
            header_up -Cookie
            transport http {
                dial_timeout 3s
                response_header_timeout 120s
                read_timeout 120s
            }
        }
    }
    handle @cloudy_1k {
        request_body {
            max_size 1024
        }
        reverse_proxy 127.0.0.1:%s {
            header_up -X-Forwarded-Authorization
            header_up -X-Cloudy-Control-Token
            header_up -Cookie
            transport http {
                dial_timeout 3s
                response_header_timeout 120s
                read_timeout 120s
            }
        }
    }
    handle @cloudy_1m {
        request_body {
            max_size 1048576
        }
        reverse_proxy 127.0.0.1:%s {
            header_up -X-Forwarded-Authorization
            header_up -X-Cloudy-Control-Token
            header_up -Cookie
            transport http {
                dial_timeout 3s
                response_header_timeout 120s
                read_timeout 120s
            }
        }
    }
    handle @cloudy_2m {
        request_body {
            max_size 2097152
        }
        reverse_proxy 127.0.0.1:%s {
            header_up -X-Forwarded-Authorization
            header_up -X-Cloudy-Control-Token
            header_up -Cookie
            transport http {
                dial_timeout 3s
                response_header_timeout 120s
                read_timeout 120s
            }
        }
    }
    handle {
        respond "Not Found" 404
    }
}`, port, host, port, port, port, port, port)
}

func reverseProxyNginx(port, base string) string {
	host, public := proxyEntry(base)
	port = strings.TrimSpace(port)
	if port == "" {
		port = "19763"
	}
	return fmt.Sprintf(`# 仅转发同步端口 127.0.0.1:%s，不转发网页管理端口 19764 与本机控制通道
# 网页管理如需放公网，按部署文档用命令行启动，由 cloudyd 自带 HTTPS 提供
server {
    listen %s ssl;
    # http2 on 需要 Nginx 1.25.1 或更高版本；更旧的版本请删除下一行，并在上一行的 ssl 后加 http2
    http2 on;
    server_name %s;

    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    access_log off;
    gzip off;
    client_header_timeout 10s;
    client_body_timeout 15s;
    send_timeout 120s;
    client_max_body_size 1k;

    if ($host != %s) { return 404; }
    if ($request_uri !~ "^(/|/v1/(login|register|account|account-recovery|my-devices|pair|capabilities|packages|package-info|bridge|profile|extras|order|sync))$") { return 404; }
    # 业务接口只接受 POST；唯一的 GET 是根路径的邀请链接说明页。
    set $cloudy_request "$request_method $request_uri";
    if ($cloudy_request !~ "^(POST /v1/.*|GET /)$") { return 405; }

    proxy_http_version 1.1;
    proxy_pass_request_headers off;
    proxy_set_header Host 127.0.0.1:%s;
    proxy_set_header Authorization $http_authorization;
    proxy_set_header Content-Type application/json;
    proxy_set_header Connection "";
    # cloudyd 须设置 -trusted-proxies 127.0.0.1 才会采信
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Cloudy-Control-Token "";
    proxy_set_header Cookie "";
    proxy_connect_timeout 3s;
    proxy_send_timeout 15s;
    proxy_read_timeout 120s;
    proxy_request_buffering off;
    proxy_buffering off;
    proxy_cache off;
    proxy_next_upstream off;

    location ~ ^/v1/(login|register|account|account-recovery)$ {
        client_max_body_size 4k;
        proxy_pass http://127.0.0.1:%s;
    }
    location ~ ^/v1/(my-devices|pair|capabilities|packages|package-info|bridge)$ {
        proxy_pass http://127.0.0.1:%s;
    }
    location ~ ^/v1/(profile|extras)$ {
        client_max_body_size 1m;
        proxy_pass http://127.0.0.1:%s;
    }
    location ~ ^/v1/(order|sync)$ {
        client_max_body_size 2m;
        proxy_pass http://127.0.0.1:%s;
    }
    location = / {
        proxy_pass http://127.0.0.1:%s;
    }
    location / { return 404; }
}`, port, public, host, host, port, port, port, port, port, port)
}
