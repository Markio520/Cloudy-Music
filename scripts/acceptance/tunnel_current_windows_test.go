package acceptance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// TestTunnelCurrent keeps the process-wide temporary fallback roots confined
// to a child test binary. No machine certificates, DNS or public routes.
func TestTunnelCurrent(t *testing.T) {
	exe := os.Getenv("CLOUDY_TEST_TUNNEL_SERVER")
	if exe == "" {
		t.Skip("set CLOUDY_TEST_TUNNEL_SERVER to a built cloudyd.exe")
	}
	requireD(t, filepath.IsAbs(exe) && strings.EqualFold(filepath.Base(exe), "cloudyd.exe"), "expected absolute cloudyd.exe path")
	if os.Getenv("CLOUDY_TUNNEL_CHILD") != "1" {
		self, e := os.Executable()
		requireD(t, e == nil, "test executable")
		cmd := exec.CommandContext(t.Context(), self, "-test.run=^TestTunnelCurrent$", "-test.v", "-test.timeout=50s")
		cmd.Env = append(os.Environ(), "CLOUDY_TUNNEL_CHILD=1", "GODEBUG=x509usefallbackroots=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		output, e := cmd.CombinedOutput()
		t.Logf("isolated TLS test process\n%s", output)
		requireD(t, e == nil && bytes.Contains(output, []byte("PASS: TestTunnelCurrent")), "subprocess did not pass")
		return
	}

	r := rehearsal{t: t, root: t.TempDir(), dir: t.TempDir()}
	r.certificates()
	leaf, e := tls.LoadX509KeyPair(filepath.Join(r.root, "leaf.pem"), filepath.Join(r.root, "leaf.key"))
	requireD(t, e == nil, "temporary TLS certificate")
	// The daemon requires a concrete backend address. Reserve an ephemeral
	// port until just before launch and verify the control PID before using it.
	reserved, e := net.Listen("tcp4", "127.0.0.1:0")
	requireD(t, e == nil, "reserve backend")
	backend := reserved.Addr().String()
	upstream := &url.URL{Scheme: "http", Host: backend}
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	proxy := httputil.NewSingleHostReverseProxy(upstream) // preserve incoming Host
	proxy.Transport = transport
	proxy.ErrorLog = log.New(io.Discard, "", 0)
	front := httptest.NewUnstartedServer(proxy)
	requireD(t, strings.HasPrefix(front.Listener.Addr().String(), "127.0.0.1:"), "TLS listener must be IPv4 loopback")
	front.Config.ErrorLog = proxy.ErrorLog
	front.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{leaf}}
	front.StartTLS()
	defer front.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	t.Logf("cloudyd SHA256=%X -tunnel, ephemeral IPv4 loopback TLS proxy with temporary CA", sha256.Sum256(readD(t, exe)))
	daemon := exec.CommandContext(ctx, exe, "-dir", r.dir, "-listen", backend, "-tunnel", "-base", front.URL)
	daemon.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	daemon.Dir = r.dir
	requireD(t, reserved.Close() == nil, "release backend")
	requireD(t, daemon.Start() == nil, "launch cloudyd")
	done := make(chan error, 1)
	go func() { done <- daemon.Wait(); close(done) }()
	ready := false
	defer func() {
		if ready {
			ok, e := cloud.CallLocalShutdown(r.dir)
			if !ok || e != nil {
				t.Error("control shutdown not acknowledged")
			}
		} else {
			cancel()
		}
		select {
		case e := <-done:
			if ready && e != nil {
				t.Error("unexpected cloudyd exit", e)
			}
		case <-time.After(5 * time.Second):
			cancel()
			<-done
			t.Error("shutdown timed out")
		}
	}()
	for range 200 {
		select {
		case <-done:
			t.Fatal("cloudyd exited before startup")
		default:
		}
		b, _ := os.ReadFile(filepath.Join(r.dir, "control.json"))
		var desc struct{ PID int }
		if json.Unmarshal(b, &desc) == nil && desc.PID == daemon.Process.Pid {
			if _, ok, e := cloud.CallLocalStatus(r.dir); ok && e == nil {
				ready = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	requireD(t, ready, "authenticated controller not ready")
	for _, bad := range []*tls.Config{{RootCAs: x509.NewCertPool()}, {ServerName: "wrong.invalid"}} {
		conn, e := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", front.Listener.Addr().String(), bad)
		if conn != nil {
			conn.Close()
		}
		var verify *tls.CertificateVerificationError
		requireD(t, errors.As(e, &verify), "unexpected certificate trust")
	}

	invite, ok, e := cloud.LocalInviteUser(r.dir, "admin")
	requireD(t, e == nil && ok && strings.HasPrefix(invite.Link, front.URL+"#"), "administrator invitation address")
	d, e := cloud.PairNamed(ctx, invite.Link, "测试设备甲")
	requireD(t, e == nil && d.Base == front.URL, "pair through tunnel")
	_, e = cloud.Pair(ctx, invite.Link)
	requireD(t, errors.Is(e, cloud.ErrUnauthorized), "pairing link replay")
	change := cloud.Change{ID: cloud.ID(), Kind: "create", List: cloud.ID(), Name: "回环歌单"}
	first, e := d.Exchange(ctx, cloud.Batch{Changes: []cloud.Change{change}})
	requireD(t, e == nil && first.After == 1 && len(first.Changes) == 1 && first.Changes[0].ID == change.ID, "first sync")
	short, e := d.InviteDevice(ctx)
	requireD(t, e == nil && len(short.Code) == 6, "self-service invite")
	second, e := cloud.PairNamed(ctx, front.URL+"#"+short.Code, "测试设备乙")
	requireD(t, e == nil && second.Library == d.Library, "short-code pairing")
	pulled, e := second.Exchange(ctx, cloud.Batch{})
	requireD(t, e == nil && pulled.After == 1 && len(pulled.Changes) == 1 && pulled.Changes[0].ID == change.ID, "second device pull")
	_, e = second.LoadProfile(ctx)
	requireD(t, e == nil, "profile route unavailable")
	reg, ok, e := cloud.LocalInviteRegistration(r.dir)
	requireD(t, e == nil && ok && strings.HasPrefix(reg.Link, front.URL+"#register-"), "registration address")
	password := cloud.ID()
	other, e := cloud.Register(ctx, reg.Link, "独立空间", password, "测试设备丙")
	requireD(t, e == nil && other.Library != d.Library, "registration route")
	empty, e := other.Exchange(ctx, cloud.Batch{})
	requireD(t, e == nil && empty.After == 0 && len(empty.Changes) == 0, "cross-user isolation")
	var pend *cloud.PendingApprovalError
	_, e = cloud.LoginDetailed(ctx, front.URL, "独立空间", password, "测试设备丁", "windows")
	requireD(t, errors.As(e, &pend) && pend.ApprovalMode == cloud.ApprovalDevice, "login route device approval")
	requireD(t, other.ResolveDeviceApproval(ctx, pend.ApprovalID, true) == nil, "account route device approval")
	poll, e := cloud.PollDeviceApproval(ctx, front.URL, pend.PollToken)
	requireD(t, e == nil && poll.Status == cloud.ApprovalStatusApproved && poll.Library == other.Library, "account-recovery route poll")
	logged := cloud.Device{Base: front.URL, Token: poll.Token, Library: poll.Library}
	requireD(t, logged.Logout(ctx) == nil, "logout route")
	t.Log("PASS pairing and replay refusal, authenticated sync, second-device short code, profile, registration, independent space, device-approved login (/v1/account + /v1/account-recovery) and logout")

	client := &http.Client{Transport: &http.Transport{}, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	for _, test := range []struct {
		method, path, host string
		auth               bool
		size, want         int
	}{
		{"POST", "/v1/sync", "wrong.invalid", true, 2, 404},
		{"POST", "/v1/sync", "127.0.0.1", true, 2, 404},
		{"POST", "/v1/sync", "", false, 2, 401},
		{"POST", "/v1/sync?ignored=1", "", true, 2, 404},
		{"GET", "/v1/sync", "", true, 0, 404},
		{"POST", "/admin", "", true, 2, 404},
		{"POST", "/control/status", "", true, 2, 404},
		{"POST", "/v1/pair", "", true, 1025, 413},
	} {
		req, e := http.NewRequestWithContext(ctx, test.method, front.URL+test.path, bytes.NewReader(bytes.Repeat([]byte(" "), test.size)))
		requireD(t, e == nil, "HTTP test request")
		if test.host != "" {
			req.Host = test.host
		}
		if test.auth {
			req.Header.Set("Authorization", "Bearer "+d.Token)
		}
		resp, e := client.Do(req)
		requireD(t, e == nil, "TLS gateway test")
		resp.Body.Close()
		requireD(t, resp.StatusCode == test.want, fmt.Sprintf("%s %s host=%q got %d want %d", test.method, test.path, test.host, resp.StatusCode, test.want))
	}
	t.Log("PASS unknown CA and wrong certificate name rejected; authenticated wrong Host and port, query, GET, admin and control denied 404; missing credentials 401; oversized pair 413")
	devices, ok, e := cloud.LocalUserDevices(r.dir, "admin")
	requireD(t, e == nil && ok && len(devices) == 2, "device list")
	revoke := fmt.Sprintf("%x", sha256.Sum256([]byte(d.Token)))
	ok, e = cloud.CallLocalRevoke(r.dir, revoke)
	requireD(t, e == nil && ok, "revoke")
	_, e = d.Exchange(ctx, cloud.Batch{})
	requireD(t, errors.Is(e, cloud.ErrUnauthorized), "revoked device synchronized")
	_, e = d.MyDevices(ctx)
	requireD(t, errors.Is(e, cloud.ErrUnauthorized), "revoked device accessed account")
	current, e := second.Exchange(ctx, cloud.Batch{After: 1})
	requireD(t, e == nil && current.After == 1 && len(current.Changes) == 0, "unrelated grant affected")
	t.Log("PASS revoked device denied on sync and account routes; other device still synchronized")
}
