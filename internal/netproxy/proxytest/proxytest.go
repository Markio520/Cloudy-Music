// Package proxytest is an HTTP proxy for tests. It accepts any CONNECT and
// leads all of them to one address.
package proxytest

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/netproxy"
)

type Proxy struct {
	mu   sync.Mutex
	seen []string
}

// Seen lists what clients asked to connect to.
func (p *Proxy) Seen() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.seen...)
}

// Start sets up the proxy as the one of the current network until the test ends.
func Start(t testing.TB, target string) *Proxy {
	p := &Proxy{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.seen = append(p.seen, r.Method+" "+r.Host)
		p.mu.Unlock()
		out, err := net.Dial("tcp", target)
		if r.Method != http.MethodConnect || err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		in, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer in.Close()
		defer out.Close()
		_, _ = io.WriteString(in, "HTTP/1.1 200 OK\r\n\r\n")
		go func() { _, _ = io.Copy(out, in); out.Close() }()
		_, _ = io.Copy(in, out)
	}))
	if err := netproxy.Set(srv.Listener.Addr().String(), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = netproxy.Set("", nil); srv.Close() })
	return p
}
