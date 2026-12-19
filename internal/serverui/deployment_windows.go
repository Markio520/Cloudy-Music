package serverui

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The installation manifest only provides a consistency check. It is never
// a source of paths to open and is not a substitute for a release signature.
func verifyDeployment(dir string) error {
	files := map[string]bool{"Cloudy Server.exe": false, "cloudyd.exe": false, "cloudyd-ctl.exe": false, "README.txt": false, "LICENSE": false}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return errors.New("无法打开部署目录")
	}
	defer root.Close()
	open := func(name string) (*os.File, error) {
		stat, e := root.Lstat(name)
		if e != nil || !stat.Mode().IsRegular() {
			return nil, fmt.Errorf("缺少正常文件 %s，请重新解压完整部署包", name)
		}
		return root.Open(name)
	}
	list, e := open("SHA256SUMS.txt")
	if e != nil {
		return e
	}
	defer list.Close()
	scan := bufio.NewScanner(list)
	invalid := errors.New("摘要清单格式不正确或包含重复文件，请核对部署包")
	for scan.Scan() {
		hash, name, ok := strings.Cut(scan.Text(), "  ")
		done, known := files[name]
		if !ok || !known || done || len(hash) != 64 {
			return invalid
		}
		f, e := open(name)
		if e != nil {
			return e
		}
		sum := sha256.New()
		n, e := io.Copy(sum, f)
		f.Close()
		if e != nil || n == 0 || !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), hash) {
			return fmt.Errorf("%s 校验失败，请先核对原始部署包", name)
		}
		files[name] = true
	}
	if scan.Err() != nil {
		return invalid
	}
	for _, done := range files {
		if !done {
			return invalid
		}
	}
	return nil
}

// Remote configuration is checked locally. Do not contact a user-entered
// address, forward a token or silently expose a listener.
func remoteBase(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#%\\ \t\r\n") || strings.HasSuffix(u.Host, ":") || u.Path != "" && u.Path != "/" {
		return "", errors.New("请填写 HTTPS 根地址，不包含账号、路径、参数或邀请链接")
	}
	if port := u.Port(); port != "" {
		if n, e := strconv.ParseUint(port, 10, 16); e != nil || n == 0 {
			return "", errors.New("外部端口应为 1 到 65535")
		}
	}
	host := u.Hostname()
	if ip, e := netip.ParseAddr(host); e == nil {
		if !ip.IsGlobalUnicast() || ip.IsLoopback() {
			return "", errors.New("此地址无法供其他设备连接。本机使用请留空")
		}
	} else {
		if len(host) > 253 || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") || strings.Trim(host, "0123456789.") == "" {
			return "", errors.New("请填写其他设备可访问的域名")
		}
		for _, label := range strings.Split(host, ".") {
			if len(label) == 0 || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") || strings.IndexFunc(label, func(r rune) bool {
				return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-')
			}) >= 0 {
				return "", errors.New("域名格式无效，国际化域名请使用 Punycode")
			}
		}
	}
	return "https://" + u.Host, nil
}

func (w *window) deployment(c *ui.Context) {
	heading(c, "离线部署 Cloudy Server")
	hint(c, "将独立服务端压缩包完整解压到目标电脑，保留 Cloudy Server.exe、cloudyd.exe 和 cloudyd-ctl.exe。无需另装播放器。")
	line(c, func() {
		if w.pressed(c, "verifyDeployment", "校验部署文件", false) {
			w.do("五个文件均与随包 SHA-256 清单一致", func() error { return verifyDeployment(filepath.Dir(w.exe)) })
		}
		hint(c, "仅核对文件完整性，请另行确认来源可信。")
	})
	heading(c, "在这台电脑上使用")
	hint(c, "打开概览，选择专用数据目录。外部地址留空，启动后仅本机可用。管理窗口关闭后服务继续运行。")
	hint(c, "在「用户与设备」中添加设备。回到播放器的私人云设置，粘贴一次性链接，或输入服务器地址和六位配对码。核对曲库预览后再确认。")
	heading(c, "连接其他电脑")
	hint(c, "请先准备有可信证书的 HTTPS 根地址。由同机反向代理仅转发同步接口到 127.0.0.1 和概览中设置的端口，默认 19763。不要转发网页管理端口 19764 或本机控制通道。")
	hint(c, "将外部地址填入概览，例如 https://music.example.com。这里只检查地址格式，不会修改防火墙、域名、证书或反向代理。请先在目标网络验证证书和可达性，再发出邀请。")
	hint(c, "邀请新用户时，对方在播放器选择「接受用户邀请」，自行设置用户名和密码。为已有用户添加设备时，选择对应用户旁的「添加设备」。邀请五分钟内仅能使用一次。")
	heading(c, "备份和升级")
	hint(c, "先执行服务器备份并验证，再停止服务。升级程序前，另外保存整个数据目录。完整备份含账号验证数据，须限制访问。")
	hint(c, "个人空间备份仅含该用户数据，需在空目录恢复并重新配对。异机恢复全库后，应复核备份之后的撤权和禁用记录。")
	hint(c, "导出包内的 README.txt 包含完整离线步骤和排障说明。")
}
