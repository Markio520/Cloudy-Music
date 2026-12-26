package privatecloud

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/netproxy"
)

// A server on the local network has a certificate of its own that no system
// store knows. Its address therefore carries the certificate's fingerprint:
//
//	https://192.168.1.5:19763/pin/<base64url SHA-256 of the certificate>
//
// The fingerprint is the server's identity. It travels with the base address
// through invitations and saved credentials; requests to such a base accept
// exactly that certificate, and look for it again when the address changed.
const pinPrefix = "/pin/"

// Discovery carries no identity or secret: a reply only says that some Cloudy
// server answers at the sender's address. The fingerprint decides which one.
const (
	lanQuery = "CLOUDY-LAN1?"
	lanReply = "CLOUDY-LAN1!"
)

var (
	// ErrCertificate marks a server that is not the one the invitation named.
	ErrCertificate = errors.New("服务器证书与邀请中的指纹不一致")
	// ErrUntrusted marks an ordinary HTTPS address whose certificate the system rejects.
	ErrUntrusted   = errors.New("服务器证书不受信任")
	ErrUnreachable = errors.New("无法连接私人云")
)

func fingerprint(cert []byte) string {
	h := sha256.Sum256(cert)
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// cutPin splits "/pin/<fingerprint>/rest" into the fingerprint and "/rest".
func cutPin(path string) (pin, rest string, ok bool) {
	v, found := strings.CutPrefix(path, pinPrefix)
	if !found {
		return "", "", false
	}
	pin, rest, more := strings.Cut(v, "/")
	if b, err := base64.RawURLEncoding.DecodeString(pin); err != nil || len(b) != sha256.Size {
		return "", "", false
	}
	if more {
		rest = "/" + rest
	}
	return pin, rest, true
}

func lanAddr(ip netip.Addr) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

// Pinned reports whether a base address or invitation link names a server by
// its certificate fingerprint.
func Pinned(raw string) bool {
	base, _, _ := strings.Cut(strings.TrimSpace(raw), "#")
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	_, rest, ok := cutPin(u.Path)
	return ok && rest == ""
}

// CurrentBase is base at the address where its server was last found.
func CurrentBase(base string) string {
	u, err := url.Parse(base)
	if err != nil || !Pinned(base) {
		return base
	}
	pin, _, _ := cutPin(u.Path)
	if found, ok := lanFound.Load(pin + "@" + u.Host); ok {
		u.Host = found.(string)
		return u.String()
	}
	return base
}

// DisplayBase is the address to show: the fingerprint means nothing to a reader.
func DisplayBase(base string) string {
	u, err := url.Parse(CurrentBase(base))
	if err != nil || !Pinned(base) {
		return base
	}
	return u.Scheme + "://" + u.Host
}

var (
	lanFound      sync.Map // pin@saved host -> host where it answers now
	lanTransports sync.Map // pin@saved host -> *http.Transport
)

// pinRouter sends pinned requests over a connection that checks the
// fingerprint and everything else over the ordinary transport.
type pinRouter struct{ public http.RoundTripper }

func newTransport() http.RoundTripper {
	return pinRouter{&http.Transport{Proxy: netproxy.Proxy, TLSHandshakeTimeout: 8 * time.Second}}
}

func (t pinRouter) RoundTrip(req *http.Request) (*http.Response, error) {
	pin, rest, ok := cutPin(req.URL.Path)
	if !ok {
		return t.public.RoundTrip(req)
	}
	ip, err := netip.ParseAddr(req.URL.Hostname())
	if req.URL.Scheme != "https" || err != nil || !lanAddr(ip) {
		return nil, ErrAddress
	}
	out := req.Clone(req.Context())
	out.URL.Path, out.URL.RawPath = rest, ""
	key := pin + "@" + req.URL.Host
	tr, found := lanTransports.Load(key)
	if !found {
		tr, _ = lanTransports.LoadOrStore(key, &http.Transport{
			// The local network is reached directly, never through a proxy.
			DialTLSContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
				return dialPinned(ctx, pin, addr)
			},
			IdleConnTimeout: 20 * time.Second,
		})
	}
	return tr.(*http.Transport).RoundTrip(out)
}

const (
	lanDialTimeout = 3 * time.Second
	lanSearchTime  = 1200 * time.Millisecond
)

// pinConfig replaces the chain and host name checks, which a self-signed
// certificate cannot pass, with an exact match of the certificate. The
// handshake still proves that the server holds its private key.
func pinConfig(pin string) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 0 || subtle.ConstantTimeCompare([]byte(fingerprint(s.PeerCertificates[0].Raw)), []byte(pin)) != 1 {
				return ErrCertificate
			}
			return nil
		},
	}
}

func dialOne(ctx context.Context, pin, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, lanDialTimeout)
	defer cancel()
	d := tls.Dialer{Config: pinConfig(pin)}
	return d.DialContext(ctx, "tcp", addr)
}

// dialPinned connects to the saved address and, when the pinned server is not
// there, asks the local network where it went.
func dialPinned(ctx context.Context, pin, addr string) (net.Conn, error) {
	key, current := pin+"@"+addr, addr
	if v, ok := lanFound.Load(key); ok {
		current = v.(string)
	}
	conn, first := dialOne(ctx, pin, current)
	if first == nil {
		return conn, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, first
	}
	for _, ip := range discover(ctx, port, host) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		next := net.JoinHostPort(ip, port)
		if next == current {
			continue
		}
		if conn, err := dialOne(ctx, pin, next); err == nil {
			lanFound.Store(key, next)
			return conn, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, first
}

// discoveryTargets are the broadcast addresses to ask. Android does not let an
// application list its interfaces, so the limited broadcast and the previous
// /24 are always included.
var discoveryTargets = func(last string) []netip.Addr {
	out := []netip.Addr{netip.AddrFrom4([4]byte{255, 255, 255, 255})}
	if ip, err := netip.ParseAddr(last); err == nil && ip.Is4() && ip.IsPrivate() {
		b := ip.As4()
		b[3] = 255
		out = append(out, netip.AddrFrom4(b))
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip4, mask := n.IP.To4(), n.Mask
		if ip4 == nil || !ip4.IsPrivate() || len(mask) != net.IPv4len {
			continue
		}
		var b [4]byte
		for i := range b {
			b[i] = ip4[i] | ^mask[i]
		}
		out = append(out, netip.AddrFrom4(b))
	}
	return out
}

// discover returns the local addresses of Cloudy servers listening on port.
func discover(ctx context.Context, port, last string) []string {
	if ctx.Err() != nil {
		return nil
	}
	number, err := net.LookupPort("udp", port)
	if err != nil {
		return nil
	}
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil
	}
	defer conn.Close()
	// A canceled connection attempt must also wake a blocked discovery read.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	for _, ip := range discoveryTargets(last) {
		if ctx.Err() != nil {
			return nil
		}
		_, _ = conn.WriteToUDPAddrPort([]byte(lanQuery), netip.AddrPortFrom(ip, uint16(number)))
	}
	deadline := time.Now().Add(lanSearchTime)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	var out []string
	seen := map[netip.Addr]bool{}
	buf := make([]byte, 64)
	for len(out) < 8 {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			break
		}
		ip := from.Addr().Unmap()
		if string(buf[:n]) == lanReply && lanAddr(ip) && !seen[ip] {
			seen[ip] = true
			out = append(out, ip.String())
		}
	}
	return out
}

type lanUnreachable struct{}

func (lanUnreachable) Error() string {
	return "找不到局域网中的电脑，请确认在同一网络；仍连不上请重新扫码"
}
func (lanUnreachable) Is(target error) bool { return target == ErrUnreachable }

// connectError tells a wrong certificate from a server that cannot be reached.
func connectError(base string, err error) error {
	var verify *tls.CertificateVerificationError
	switch {
	case errors.Is(err, ErrCertificate):
		return ErrCertificate
	case errors.As(err, &verify):
		return ErrUntrusted
	case Pinned(base):
		return lanUnreachable{}
	}
	return ErrUnreachable
}
