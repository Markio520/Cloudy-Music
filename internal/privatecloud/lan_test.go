//go:build !android

package privatecloud

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// lanTest keeps the LAN listener on loopback and stands in for the adapters
// and the broadcast addresses.
func lanTest(t *testing.T, adapters []LANAdapter) {
	t.Helper()
	host, list, targets := lanListenHost, listLANAdapters, discoveryTargets
	lanListenHost = "127.0.0.1"
	listLANAdapters = func() ([]LANAdapter, error) { return adapters, nil }
	discoveryTargets = func(string) []netip.Addr { return []netip.Addr{netip.MustParseAddr("127.0.0.1")} }
	t.Cleanup(func() { lanListenHost, listLANAdapters, discoveryTargets = host, list, targets })
}

var loopbackAdapter = []LANAdapter{{Name: "eth", IP: "127.0.0.1", Gateway: true}}

func TestLANDiscoveryStopsOnCancellation(t *testing.T) {
	lanTest(t, loopbackAdapter)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// Cancel after the socket has been opened, without sending a broadcast.
	discoveryTargets = func(string) []netip.Addr {
		cancel()
		return nil
	}
	start := time.Now()
	if got := discover(ctx, "19763", "127.0.0.1"); len(got) != 0 || time.Since(start) >= lanSearchTime/2 {
		t.Fatalf("discovery after cancellation: %v, %s", got, time.Since(start))
	}
}

func startLANServer(t *testing.T, dir string) *Server {
	t.Helper()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", LAN: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestLANInvitationPairsOverPinnedHTTPS(t *testing.T) {
	lanTest(t, loopbackAdapter)
	s := startLANServer(t, t.TempDir())
	link, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(link, "https://127.0.0.1:") || !Pinned(link) {
		t.Fatalf("link = %q", link)
	}
	d, err := Pair(context.Background(), link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exchange(context.Background(), Batch{}); err != nil {
		t.Fatal(err)
	}
	if got := DisplayBase(d.Base); strings.Contains(got, "pin") {
		t.Fatalf("display = %q", got)
	}
	member, err := s.InviteMember(MemberInviteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RegistrationBase(member.Link); err != nil {
		t.Fatal(err)
	}
	// This computer keeps its plain loopback address.
	res, err := http.Get("http://" + s.ListenAddr() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.Status)
	}
}

func TestLANWrongFingerprintIsRefusedBeforeAnyRequest(t *testing.T) {
	lanTest(t, loopbackAdapter)
	s := startLANServer(t, t.TempDir())
	link, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	impostor := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer impostor.Close()
	_, code, _ := strings.Cut(link, "#")
	base, _, _ := strings.Cut(link, "#")
	pin := base[strings.Index(base, pinPrefix):]
	// Nobody answers discovery, so the impostor is all there is.
	discoveryTargets = func(string) []netip.Addr { return nil }
	_, err = Pair(context.Background(), impostor.URL+pin+"#"+code)
	if !errors.Is(err, ErrCertificate) {
		t.Fatalf("impostor: %v", err)
	}
	_, err = LoginDetailed(context.Background(), impostor.URL+pin, "someone", "password-123", "phone", "android")
	if !errors.Is(err, ErrCertificate) {
		t.Fatalf("login: %v", err)
	}
	if requests.Load() != 0 {
		t.Fatal("a request reached a server with another certificate")
	}
	// A real server is refused too when the invitation names another certificate.
	other := pinPrefix + fingerprint([]byte("another certificate"))
	_, err = Pair(context.Background(), "https://"+s.ListenAddr()+other+"#"+code)
	if !errors.Is(err, ErrCertificate) {
		t.Fatalf("real server, wrong pin: %v", err)
	}
	// Without a fingerprint the self-signed certificate is not trusted at all.
	_, err = Pair(context.Background(), "https://"+s.ListenAddr()+"#"+code)
	if !errors.Is(err, ErrUntrusted) {
		t.Fatalf("unpinned: %v", err)
	}
}

func TestLANServerIsFoundAgainByFingerprintAfterAddressChange(t *testing.T) {
	lanTest(t, loopbackAdapter)
	s := startLANServer(t, t.TempDir())
	link, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	d, err := Pair(context.Background(), link)
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(s.ListenAddr())
	// The saved address now belongs to another server with its own certificate.
	ln, err := net.Listen("tcp4", "127.0.0.2:"+port)
	if err != nil {
		t.Skip("second loopback address unavailable:", err)
	}
	var requests atomic.Int32
	impostor := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	impostor.Listener.Close()
	impostor.Listener = ln
	impostor.StartTLS()
	defer impostor.Close()
	for _, old := range []string{"127.0.0.2", "127.0.0.3"} {
		moved := d
		moved.Base = strings.Replace(d.Base, "127.0.0.1", old, 1)
		if _, err := moved.Exchange(context.Background(), Batch{}); err != nil {
			t.Fatalf("%s: %v", old, err)
		}
		if got := CurrentBase(moved.Base); got != d.Base {
			t.Fatalf("current = %q, want %q", got, d.Base)
		}
	}
	if requests.Load() != 0 {
		t.Fatal("the device key reached the impostor")
	}
	s.Close()
	gone := d
	gone.Base = strings.Replace(d.Base, "127.0.0.1", "127.0.0.4", 1)
	if _, err := gone.Exchange(context.Background(), Batch{}); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("stopped server: %v", err)
	}
}

func TestLANDiscoveryReplyCarriesNothing(t *testing.T) {
	lanTest(t, loopbackAdapter)
	s := startLANServer(t, t.TempDir())
	conn, err := net.Dial("udp4", s.ListenAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	buf := make([]byte, 512)
	conn.Write([]byte("hello"))
	conn.Write([]byte(lanQuery))
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := conn.Read(buf)
	if err != nil || string(buf[:n]) != lanReply {
		t.Fatalf("reply %q %v", buf[:n], err)
	}
}

func TestLANWithoutAdapterIssuesNoInvitation(t *testing.T) {
	lanTest(t, []LANAdapter{{Name: "eth", IP: "192.168.1.5"}})
	s := startLANServer(t, t.TempDir())
	if _, err := s.Invite(); !errors.Is(err, ErrNoLANAddress) {
		t.Fatal(err)
	}
	if _, err := s.InviteMember(MemberInviteOptions{}); !errors.Is(err, ErrNoLANAddress) {
		t.Fatal(err)
	}
	if s.LANAddress() != "" {
		t.Fatal(s.LANAddress())
	}
}

func TestLANIdentityPersistsAndStaysPrivate(t *testing.T) {
	lanTest(t, loopbackAdapter)
	dir := t.TempDir()
	pin := func() string {
		s := startLANServer(t, dir)
		defer s.Close()
		return s.lan.fingerprint
	}
	first := pin()
	path := filepath.Join(dir, lanIdentityFile)
	if runtime.GOOS != "windows" {
		os.Chmod(path, 0644)
	}
	if second := pin(); second != first {
		t.Fatal("certificate changed across restarts")
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(info.Mode(), err)
		}
	}
	// A damaged file is reported, never silently replaced.
	os.WriteFile(path, []byte("broken"), 0600)
	if _, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", LAN: true}); err == nil {
		t.Fatal("started with a damaged certificate")
	}
}

func TestLANListenerServesPlainHTTPOnlyToThisComputer(t *testing.T) {
	l := &lanListener{config: &tls.Config{}}
	for _, local := range []bool{true, false} {
		client, server := net.Pipe()
		go client.Write([]byte("POST /v1/pair HTTP/1.1\r\n"))
		got := l.sort(server, local)
		if (got != nil) != local {
			t.Fatalf("local=%v served=%v", local, got != nil)
		}
		if !local {
			if _, err := client.Read(make([]byte, 1)); err != io.EOF && !errors.Is(err, io.ErrClosedPipe) {
				t.Fatal("remote plain connection stayed open:", err)
			}
		}
		client.Close()
		server.Close()
	}
}

func TestPinnedBaseIsLimitedToTheLocalNetwork(t *testing.T) {
	pin := pinPrefix + fingerprint([]byte("x"))
	for base, want := range map[string]bool{
		"https://192.168.1.5:19763" + pin:        true,
		"https://10.0.0.2:19763" + pin:           true,
		"https://8.8.8.8:19763" + pin:            false,
		"https://music.example.com" + pin:        false,
		"http://192.168.1.5:19763" + pin:         false,
		"https://192.168.1.5:19763/pin/abc":      false,
		"https://192.168.1.5:19763" + pin + "/x": false,
		"https://music.example.com":              true,
		"http://192.168.1.5:19763":               false,
	} {
		if validBase(base) != want {
			t.Errorf("%s: want %v", base, want)
		}
	}
}

func TestPickLANAdapter(t *testing.T) {
	list := []LANAdapter{{Name: "以太网 2", IP: "10.0.0.9"}, {Name: "WLAN", IP: "192.168.1.5", Gateway: true}}
	if a, ok := PickLANAdapter(list, ""); !ok || a.Name != "WLAN" {
		t.Fatal(a)
	}
	if a, ok := PickLANAdapter(list, "以太网 2"); !ok || a.IP != "10.0.0.9" {
		t.Fatal(a)
	}
	if _, ok := PickLANAdapter(list, "已拔出"); ok {
		t.Fatal("a missing adapter was replaced")
	}
	for ip, want := range map[string]bool{"192.168.1.5": true, "172.20.1.1": true, "169.254.3.4": false, "100.64.0.1": false, "8.8.8.8": false, "127.0.0.1": false} {
		if _, ok := lanCandidate(net.ParseIP(ip)); ok != want {
			t.Error(ip)
		}
	}
}

func TestLANWebInvitationHasQRButNoTypedCode(t *testing.T) {
	lanTest(t, []LANAdapter{{Name: "eth", IP: "192.168.1.5", Gateway: true}})
	s, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "127.0.0.1:0", LAN: true, AdminAddr: "127.0.0.1:0", AdminPasswordHash: HashAdminPassword(ID())})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.InviteUser("admin")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.admin.renderCodeDialog(w, "csrf", "/admin/members", "添加设备", "", p.Code, p.Link, "二维码", "", p.Expires)
	page := w.Body.String()
	if !strings.Contains(page, "data:image/png") || !strings.Contains(page, ">https://192.168.1.5:") || !strings.Contains(page, "扫码或粘贴完整链接") {
		t.Fatal("LAN invitation without QR or address")
	}
	if strings.Contains(page, `<div class="code">`) {
		t.Fatal("a typed code cannot carry the fingerprint")
	}
}
