package serverui

import (
	"context"
	"crypto/x509"
	"errors"
	"image/png"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The fixture certificate has example.com as its DNS SAN. Bypass DNS and
// dial only the ephemeral test listener, even if a redirect is attempted.
func localEndpoint(t *testing.T, handler http.HandlerFunc) (endpointProbe, string) {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		if !strings.HasSuffix(address, ":443") {
			return nil, errors.New("unplanned endpoint")
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp4", server.Listener.Addr().String())
	}
	return endpointProbe{roots: roots, dial: dial}, "https://example.com"
}

func TestDeploymentEndpointTLS(t *testing.T) {
	var requests atomic.Int32
	probe, base := localEndpoint(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != "HEAD" || r.RequestURI != "/" || r.Host != "example.com" || r.ContentLength > 0 {
			t.Error("unexpected method or target")
		}
		for _, key := range []string{"Authorization", "Proxy-Authorization", "Cookie", "X-Cloudy-Control-Token", "Referer"} {
			if r.Header.Get(key) != "" {
				t.Error("unexpected credential header", key)
			}
		}
		http.Redirect(w, r, "https://example.com/control/status", 302)
	})
	for _, invalid := range []string{"", "http://example.com", "https://user:password@example.com", "https://example.com/admin", "https://example.com#token", "https://127.0.0.1"} {
		if _, e := probe.check(t.Context(), invalid); e == nil {
			t.Fatal("invalid endpoint accepted")
		}
	}
	if requests.Load() != 0 {
		t.Fatal("invalid input caused traffic")
	}
	msg, e := probe.check(t.Context(), base)
	if e != nil || !strings.Contains(msg, "HTTP 302") || !strings.Contains(msg, "未跟随跳转") || !strings.Contains(msg, "未验证同步接口或公网可用性") || requests.Load() != 1 {
		t.Fatal(msg, e)
	}
	if _, e = probe.check(t.Context(), "https://mismatch.invalid"); e == nil || !strings.Contains(e.Error(), "证书验证失败") {
		t.Fatal("wrong host accepted", e)
	}
	probe.roots = x509.NewCertPool()
	if _, e = probe.check(t.Context(), base); e == nil || !strings.Contains(e.Error(), "证书验证失败") {
		t.Fatal("unknown authority accepted", e)
	}
	if requests.Load() != 1 {
		t.Fatal("request sent before certificate verification")
	}
}

func TestDeploymentPortAvailability(t *testing.T) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	if _, e = checkPorts(port, false); e == nil || !strings.Contains(e.Error(), "占用") {
		t.Fatal("occupied port not detected", e)
	}
	if e = l.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = checkPorts(port, false); e != nil {
		t.Fatal(e)
	}
	again, e := net.Listen("tcp4", "127.0.0.1:"+port)
	if e != nil {
		t.Fatal("probe retained a listener", e)
	}
	again.Close()
	for _, port := range []string{"-1", "19764", "1", "0", "65536", "01000", "host:2000"} {
		if _, e = checkPorts(port, false); e == nil {
			t.Fatal("invalid service port accepted", port)
		}
	}
}

func TestDeploymentProbeTimeout(t *testing.T) {
	probe, base := localEndpoint(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	if _, e := probe.check(ctx, base); e == nil || !strings.Contains(e.Error(), "超时") {
		t.Fatal(e)
	}
	if endpointTimeout > 5*time.Second {
		t.Fatal("timeout too long")
	}
}

func TestDeploymentDiagnosticFrames(t *testing.T) {
	var hits atomic.Int32
	var stall atomic.Bool
	probe, base := localEndpoint(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if stall.Load() {
			<-r.Context().Done()
			return
		}
		w.WriteHeader(204)
	})
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	for _, style := range []string{"light", "dark"} {
		before := hits.Load()
		w := &window{settings: settings{Base: base, Port: strconv.Itoa(l.Addr().(*net.TCPAddr).Port)}, dir: "D:\\合成样本\\Cloudy 数据", location: "synthetic", diag: diagnostics{probe: probe}}
		tt := ui.NewTester(w.view, 680, 720)
		tt.SetDark(style == "dark")
		tt.Advance(time.Second)
		click := func(label string) {
			t.Helper()
			if e := tt.Click(label); e != nil {
				t.Fatal(label, e, tt.Texts())
			}
			tt.Frame()
		}
		wait := func() {
			t.Helper()
			until := time.Now().Add(5 * time.Second)
			for w.busy && time.Now().Before(until) {
				time.Sleep(5 * time.Millisecond)
				tt.Frame()
			}
			if w.busy {
				t.Fatal("diagnostic did not finish")
			}
			tt.Frame()
		}
		click("检查端口")
		if !strings.Contains(w.diag.local, "占用") || hits.Load() != before {
			t.Fatal("passive remote request or missed bind conflict", w.diag.local)
		}
		tt.Scroll(400, 400, 0, 1e5)
		tt.Advance(time.Second)
		click("检查 HTTPS")
		wait()
		if hits.Load() != before+1 || !strings.Contains(w.diag.remote, "HTTP 204") {
			t.Fatal("explicit TLS check failed", w.diag.remote)
		}
		if dir := os.Getenv("CLOUDY_SERVER_SHOTS"); dir != "" {
			f, e := os.Create(filepath.Join(dir, "deploy-rc8-"+style+".png"))
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, tt.Image()); e != nil {
				t.Fatal(e)
			}
			f.Close()
		}
		stall.Store(true)
		click("检查 HTTPS")
		click("取消检查")
		wait()
		if !strings.Contains(w.diag.remote, "已取消") {
			t.Fatal("cancellation not reflected", w.diag.remote)
		}
		stall.Store(false)
		w.Base = ""
		tt.Frame()
		if tt.HasText("检查 HTTPS") || !tt.HasText("启动服务") {
			t.Fatal("remote check became mandatory")
		}
	}
}
