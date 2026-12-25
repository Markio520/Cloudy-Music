// Package netproxy holds the HTTP proxy of the network a phone is on. Android
// has no proxy variables in the environment, so the app passes it in. Nothing
// sets it on a computer, where every client keeps connecting as before.
package netproxy

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
)

type setting struct {
	proxy  *url.URL
	bypass []string
}

var current atomic.Pointer[setting]

// Set makes later connections use the proxy at address (host:port), except to
// the hosts in bypass, given as names or patterns like *.example.com. An empty
// address goes back to direct connections.
func Set(address string, bypass []string) error {
	if address == "" {
		current.Store(nil)
		return nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return errors.New("代理地址无效")
	}
	s := &setting{proxy: &url.URL{Scheme: "http", Host: address}}
	for _, b := range bypass {
		if b = strings.ToLower(strings.TrimSpace(b)); b != "" {
			s.bypass = append(s.bypass, b)
		}
	}
	current.Store(s)
	return nil
}

// Loopback reports whether host is this device itself.
func Loopback(host string) bool {
	ip, _ := netip.ParseAddr(host)
	return ip.IsLoopback() || strings.EqualFold(host, "localhost")
}

// For is the proxy to reach host with, or nil for a direct connection.
func For(host string) *url.URL {
	s := current.Load()
	if s == nil || Loopback(host) {
		return nil
	}
	host = strings.ToLower(host)
	for _, b := range s.bypass {
		if ok, _ := path.Match(b, host); ok || strings.HasSuffix(host, "."+strings.TrimLeft(b, "*.")) {
			return nil
		}
	}
	return s.proxy
}

// Proxy is For as http.Transport.Proxy.
func Proxy(r *http.Request) (*url.URL, error) { return For(r.URL.Hostname()), nil }

// ProxyOrEnvironment is Proxy, but follows the proxy variables of the
// environment while none is set.
func ProxyOrEnvironment(r *http.Request) (*url.URL, error) {
	if current.Load() == nil {
		return http.ProxyFromEnvironment(r)
	}
	return Proxy(r)
}
