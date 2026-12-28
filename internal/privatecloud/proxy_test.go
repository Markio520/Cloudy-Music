package privatecloud

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/netproxy"
	"github.com/Markio520/Cloudy-Music/internal/netproxy/proxytest"
)

func TestServerAddresses(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://cloud.invalid": true, "https://cloud.invalid/cloud": true, "https://192.168.1.9:8443": true,
		"http://127.0.0.1:8080": true, "http://localhost:8080": true, "http://LOCALHOST": true, "http://[::1]:8080": true,
		"https://": false, "https://user@cloud.invalid": false, "https://cloud.invalid?x": false, "https://cloud.invalid#x": false,
		"http://cloud.invalid": false, "http://192.168.1.9:8080": false, "http://localhost.example": false, "cloud.invalid": false, "": false,
	} {
		if validBase(raw) != want {
			t.Errorf("validBase(%q) is not %v", raw, want)
		}
		if want {
			continue
		}
		if _, err := Login(t.Context(), raw, "user", "password", ""); !errors.Is(err, ErrAddress) {
			t.Errorf("Login(%q) = %v", raw, err)
		}
	}
}

func TestSyncFollowsTheProxyOfTheNetwork(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"After":7}`))
	}))
	defer srv.Close()
	// Only the loopback proxy may be dialled. Check the direct route after
	// removing the proxy without resolving the synthetic hostname.
	original := client.Transport
	tr := original.(pinRouter).public.(*http.Transport).Clone()
	var direct atomic.Bool
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == "cloud.invalid:443" {
			direct.Store(true)
			return nil, errors.New("direct route selected")
		}
		host, _, err := net.SplitHostPort(addr)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			return nil, errors.New("non-loopback route")
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	client.Transport = pinRouter{tr}
	defer func() { tr.CloseIdleConnections(); client.Transport = original }()
	p := proxytest.Start(t, srv.Listener.Addr().String())
	d := Device{Base: "https://cloud.invalid", Token: ID()}
	out, err := d.Exchange(t.Context(), Batch{After: 7})
	if err != nil || out.After != 7 || !slices.Equal(p.Seen(), []string{"CONNECT cloud.invalid:443"}) {
		t.Fatalf("%+v, %v, proxy saw %v", out, err, p.Seen())
	}
	if err := netproxy.Set("", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exchange(t.Context(), Batch{After: 7}); !errors.Is(err, ErrUnreachable) || !direct.Load() || len(p.Seen()) != 1 {
		t.Fatalf("still through the proxy: %v, %v", err, p.Seen())
	}
}
