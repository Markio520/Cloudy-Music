package serverui

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func serviceAddress(port string) (string, error) {
	n, e := strconv.Atoi(port)
	if e != nil || n < 1024 || n > 65535 || n == 19764 || strconv.Itoa(n) != port {
		return "", errors.New("请输入 1024 至 65535 之间的端口，19764 留给网页管理")
	}
	return "127.0.0.1:" + port, nil
}

// Probe the same loopback bind as cloudyd, without accepting any connections.
// The OS remains authoritative when the service eventually starts.
func checkPorts(port string, web bool) (string, error) {
	addr, e := serviceAddress(port)
	if e != nil {
		return "", e
	}
	bind := func(address string) bool {
		l, e := net.Listen("tcp4", address)
		if e != nil {
			return false
		}
		return l.Close() == nil
	}
	if !bind(addr) {
		return "", fmt.Errorf("端口 %s 已被占用或系统不允许使用。请更换本机端口。", port)
	}
	if web {
		if !bind(webAddr) {
			return "", errors.New("网页管理端口 19764 不可用。可留空管理密码，仅启动同步服务。")
		}
		return fmt.Sprintf("检查时本机端口 %s 和网页管理端口 19764 均可用。", port), nil
	}
	return fmt.Sprintf("检查时本机端口 %s 可用。", port), nil
}

const endpointTimeout = 4 * time.Second

type endpointProbe struct {
	roots *x509.CertPool
	dial  func(context.Context, string, string) (net.Conn, error)
}

var errLocalEntry = errors.New("入口解析到本机或不可路由的地址。请检查域名配置。")

// Apply the literal IP policy after DNS resolution as well. The dialer passes
// the actual numeric destination to ControlContext before connecting.
func dialEntry(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{ControlContext: func(_ context.Context, _, addr string, _ syscall.RawConn) error {
		target, e := netip.ParseAddrPort(addr)
		if e != nil || !target.Addr().Unmap().IsGlobalUnicast() {
			return errLocalEntry
		}
		return nil
	}}
	return d.DialContext(ctx, network, address)
}

func (p endpointProbe) check(parent context.Context, raw string) (string, error) {
	base, e := remoteBase(raw)
	if e != nil {
		return "", e
	}
	if base == "" {
		return "", errors.New("本机使用无需检查外部地址")
	}
	ctx, cancel := context.WithTimeout(parent, endpointTimeout)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, http.MethodHead, base+"/", nil)
	if e != nil {
		return "", errors.New("地址格式错误，请检查 HTTPS 根地址")
	}
	dial := p.dial
	if dial == nil {
		dial = dialEntry
	}
	// A new direct transport with no proxy, cookies, client identity or
	// redirects. Only HEAD / is permitted; never send a Cloudy protocol call.
	tr := &http.Transport{
		DialContext: dial, DisableKeepAlives: true, DisableCompression: true,
		MaxResponseHeaderBytes: 16 << 10,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: p.roots},
	}
	defer tr.CloseIdleConnections()
	resp, e := tr.RoundTrip(req)
	if e != nil {
		var cert *tls.CertificateVerificationError
		var name *net.DNSError
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return "", errors.New("已取消入口检查")
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return "", errors.New("入口检查超时，请核对地址和网络连接。")
		case errors.As(e, &cert):
			return "", errors.New("证书验证失败，请检查域名、证书有效期和信任链。")
		case errors.Is(e, errLocalEntry):
			return "", errLocalEntry
		case errors.As(e, &name):
			return "", errors.New("无法解析入口域名，请检查地址。")
		default:
			return "", errors.New("无法连接 HTTPS 入口，请检查端口、证书与反向代理。")
		}
	}
	resp.Body.Close()
	if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 || len(resp.TLS.PeerCertificates) == 0 {
		return "", errors.New("未能验证入口证书")
	}
	note := ""
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		note = "，未跟随跳转"
	}
	return fmt.Sprintf("本机收到 HTTP %d%s，证书有效至 %s。未验证同步接口或公网可用性。", resp.StatusCode, note, resp.TLS.PeerCertificates[0].NotAfter.Local().Format("2006-01-02")), nil
}

type diagnostics struct {
	probe         endpointProbe
	pending       chan string
	cancel        context.CancelFunc
	remote, local string
}

func (w *window) beginCheck(base string) {
	if w.busy || base == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan string, 1)
	w.busy = true
	w.diag.pending, w.diag.cancel = ch, cancel
	w.diag.remote = "正在检查入口…"
	probe, win := w.diag.probe, w.win
	go func() {
		defer cancel()
		result, e := probe.check(ctx, base)
		if e != nil {
			result = e.Error()
		}
		ch <- result
		if win != nil {
			mygo.RunOnMain(win.Invalidate)
		}
	}()
}
func (w *window) pollCheck() {
	select {
	case result := <-w.diag.pending:
		w.diag.pending = nil
		w.diag.cancel = nil
		w.diag.remote = result
		w.busy = false
	default:
	}
}

func (w *window) remoteCheck(c *ui.Context) {
	if w.Base == "" {
		return
	}
	base, e := remoteBase(w.Base)
	if e != nil {
		ui.Text(c, e.Error()).FontSize(13).TextColor(ui.Hex("#e5484d"))
		return
	}
	if w.online {
		hint(c, "已保存的外部地址  "+base)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		if w.diag.pending != nil {
			if ui.Button(c.Key("cancelCheck"), "取消检查").Radius(999).Height(36).Clicked() {
				w.diag.cancel()
			}
		} else if w.pressed(c, "checkEntry", "检查 HTTPS", false) {
			w.beginCheck(base)
		}
		note := w.diag.remote
		if note == "" {
			note = "未验证。点击后仅访问根地址，不发送凭据，不跟随跳转。"
		}
		ui.Text(c, note).Grow(1).MinWidth(0).FontSize(13).TextColor(c.Theme().TextMuted)
	})
}
