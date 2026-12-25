package privatecloud

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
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
	tr := client.Transport.(pinRouter).public.(*http.Transport)
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	defer func() { tr.CloseIdleConnections(); tr.TLSClientConfig = nil }()
	p := proxytest.Start(t, srv.Listener.Addr().String())
	d := Device{Base: "https://cloud.invalid", Token: ID()}
	out, err := d.Exchange(t.Context(), Batch{After: 7})
	if err != nil || out.After != 7 || !slices.Equal(p.Seen(), []string{"CONNECT cloud.invalid:443"}) {
		t.Fatalf("%+v, %v, proxy saw %v", out, err, p.Seen())
	}
	if err := netproxy.Set("", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exchange(t.Context(), Batch{After: 7}); err == nil || len(p.Seen()) != 1 {
		t.Fatalf("still through the proxy: %v, %v", err, p.Seen())
	}
}
