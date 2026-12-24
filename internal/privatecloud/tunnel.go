//go:build !android

package privatecloud

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

func tunnelHost(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || !validBase(base) || u.Scheme != "https" || (u.Path != "" && u.Path != "/") || u.RawPath != "" {
		return "", errors.New("Tunnel 需要 HTTPS 根地址")
	}
	return u.Host, nil
}

// tunnelGateway accepts only the fixed-length POSTs sent by the desktop client,
// plus GET / for the static page that explains an invitation link opened in a
// browser. Local-only routes such as GET /healthz are excluded and return 404.
// Check RequestURI before routing so escaped aliases and empty queries fail too.
func tunnelGateway(host string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		page := r.Method == http.MethodGet && r.RequestURI == "/"
		if (r.Method != http.MethodPost && !page) || !strings.EqualFold(r.Host, host) || r.RequestURI != r.URL.Path {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var limit int64
		switch r.URL.Path {
		case "/":
			if !page {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		case "/v1/login", "/v1/register", "/v1/account", "/v1/account-recovery":
			limit = 4096
		case "/v1/my-devices", "/v1/pair", "/v1/capabilities", "/v1/packages", "/v1/package-info", "/v1/bridge":
			limit = 1024
		case "/v1/sync", "/v1/order":
			limit = 2 << 20
		case "/v1/extras", "/v1/profile":
			limit = 1 << 20
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.ContentLength < 0 || len(r.TransferEncoding) > 0 {
			w.WriteHeader(http.StatusLengthRequired)
			return
		}
		if r.ContentLength > limit {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		r.Header.Del("Cookie")
		r.Header.Del("X-Forwarded-Authorization")
		r.Header.Del("X-Cloudy-Control-Token")
		next.ServeHTTP(w, r)
	})
}
