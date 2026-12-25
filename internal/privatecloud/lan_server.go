//go:build !android

package privatecloud

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"
)

// ErrNoLANAddress stops an invitation that no other device could use.
var ErrNoLANAddress = errors.New("没有可用的局域网地址，请检查网络连接或所选网卡")

const lanIdentityFile = "lan-identity.pem"

// lanListenHost is where LAN access listens; tests keep it on loopback.
var lanListenHost = "0.0.0.0"

// LANAdapter is a physical network adapter with a private IPv4 address.
type LANAdapter struct {
	Name, IP string
	Gateway  bool // has a default route
}

// PickLANAdapter takes the adapter called name or, without a name, the first
// one with a default route. A named adapter that is gone is not replaced:
// another network may not be one the owner wants to be reached on.
func PickLANAdapter(list []LANAdapter, name string) (LANAdapter, bool) {
	i := slices.IndexFunc(list, func(a LANAdapter) bool {
		return name == "" && a.Gateway || name != "" && a.Name == name
	})
	if i < 0 {
		return LANAdapter{}, false
	}
	return list[i], true
}

var listLANAdapters = LANAdapters

// lanCandidate keeps the addresses a phone on the same network can reach.
func lanCandidate(ip net.IP) (string, bool) {
	a, ok := netip.AddrFromSlice(ip.To4())
	return a.String(), ok && a.IsPrivate()
}

// loadLANIdentity returns the server's certificate, creating it once. It is
// never replaced on its own: paired devices know the server only by it.
func loadLANIdentity(dir string) (tls.Certificate, error) {
	path := filepath.Join(dir, lanIdentityFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if raw, err = newLANIdentity(); err != nil {
			return tls.Certificate{}, err
		}
		err = writeLANIdentity(path, raw)
	} else if err == nil {
		err = restrictPrivateKey(path)
	}
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("无法保存或保护局域网证书 %s: %w", lanIdentityFile, err)
	}
	cert, err := tls.X509KeyPair(raw, raw)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("局域网证书 %s 已损坏。移走该文件后重新启动会生成新证书，已连接的设备需要重新扫码", lanIdentityFile)
	}
	return cert, nil
}

func newLANIdentity() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	tpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Cloudy Server"},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().AddDate(30, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	cert, err := x509.CreateCertificate(rand.Reader, &tpl, &tpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})...), nil
}

func writeLANIdentity(path string, raw []byte) error {
	tmp := path + ".tmp"
	_ = os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	// Access is narrowed while the file is still empty.
	err = restrictPrivateKey(tmp)
	if err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

type lanState struct {
	on          bool
	adapter     string
	port        string
	fingerprint string
	discovery   *net.UDPConn
}

// LANAddress is the address other devices on the network use now, or "" when
// LAN access is off or no usable adapter is connected.
func (s *Server) LANAddress() string {
	if !s.lan.on {
		return ""
	}
	list, err := listLANAdapters()
	if err != nil {
		return ""
	}
	a, ok := PickLANAdapter(list, s.lan.adapter)
	if !ok {
		return ""
	}
	return net.JoinHostPort(a.IP, s.lan.port)
}

// linkBase is the address written into invitations.
func (s *Server) linkBase() (string, error) {
	if !s.lan.on {
		return s.Base, nil
	}
	host := s.LANAddress()
	if host == "" {
		return "", ErrNoLANAddress
	}
	return (&url.URL{Scheme: "https", Host: host, Path: pinPrefix + s.lan.fingerprint}).String(), nil
}

// startLAN wraps the sync listener so that the same port serves HTTPS to the
// local network and keeps plain HTTP for this computer, and answers discovery.
func (s *Server) startLAN(ln net.Listener, cert tls.Certificate) net.Listener {
	_, s.lan.port, _ = net.SplitHostPort(ln.Addr().String())
	s.lan.fingerprint = fingerprint(cert.Certificate[0])
	port, _ := strconv.Atoi(s.lan.port)
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(lanListenHost), Port: port})
	if err != nil {
		s.logf("WARN LAN discovery unavailable: %v", err)
	} else {
		s.lan.discovery = udp
		go answerDiscovery(udp)
	}
	return newLANListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}})
}

func answerDiscovery(conn *net.UDPConn) {
	buf := make([]byte, 64)
	var second int64
	var sent int
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil || string(buf[:n]) != lanQuery || !lanAddr(from.Addr().Unmap()) {
			if err != nil {
				time.Sleep(100 * time.Millisecond)
			}
			continue
		}
		// Bounds what a flood of queries can make this computer send.
		if now := time.Now().Unix(); now != second {
			second, sent = now, 0
		}
		if sent++; sent <= 50 {
			_, _ = conn.WriteToUDPAddrPort([]byte(lanReply), from)
		}
	}
}

// lanListener tells TLS from plain HTTP by the first byte.
type lanListener struct {
	net.Listener
	config *tls.Config
	ready  chan net.Conn
	done   chan struct{}
	close  sync.Once
}

func newLANListener(ln net.Listener, config *tls.Config) *lanListener {
	l := &lanListener{Listener: ln, config: config, ready: make(chan net.Conn), done: make(chan struct{})}
	go l.accept()
	return l
}

func (l *lanListener) accept() {
	// Connections that have not sent anything yet are bounded.
	waiting := make(chan struct{}, 64)
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			select {
			case <-l.done:
				return
			case <-time.After(50 * time.Millisecond):
				continue
			}
		}
		from, err := netip.ParseAddrPort(conn.RemoteAddr().String())
		if err != nil || !lanAddr(from.Addr().Unmap()) {
			_ = conn.Close()
			continue
		}
		select {
		case waiting <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		go func() {
			c := l.sort(conn, from.Addr().Unmap().IsLoopback())
			<-waiting
			if c == nil {
				return
			}
			select {
			case l.ready <- c:
			case <-l.done:
				_ = c.Close()
			}
		}()
	}
}

type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c peekedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// sort returns the connection to serve. Plain HTTP from another computer is
// closed: passwords and device keys never cross the network unencrypted.
func (l *lanListener) sort(conn net.Conn, local bool) net.Conn {
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReaderSize(conn, 512)
	first, err := r.Peek(1)
	_ = conn.SetReadDeadline(time.Time{})
	switch {
	case err == nil && first[0] == 0x16: // TLS handshake record
		return tls.Server(peekedConn{conn, r}, l.config)
	case err == nil && local:
		return peekedConn{conn, r}
	}
	_ = conn.Close()
	return nil
}

func (l *lanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ready:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *lanListener) Close() error {
	l.close.Do(func() { close(l.done) })
	return l.Listener.Close()
}
