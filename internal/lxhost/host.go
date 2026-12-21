// Package lxhost mediates one permission-scoped script action in a fresh
// worker. The player never evaluates JavaScript in its own process.
package lxhost

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/lxwire"
)

var (
	ErrPolicy      = errors.New("脚本请求超出许可地址或用量")
	ErrWorker      = errors.New("脚本不兼容或超出运行限制")
	ErrUnsupported = errors.New("当前系统不支持隔离运行 LX 脚本")
	slots          = make(chan struct{}, 3)
	workerLauncher = startWorker
)

const dialIPTimeout = 2500 * time.Millisecond

func public(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.Zone() != "" {
		return false
	}
	if addr.Is6() && !globalIPv6.Contains(addr) {
		return false
	}
	for _, prefix := range excluded {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")
var excluded = []netip.Prefix{
	netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2001:2::/48"), netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}

func ValidateOrigin(raw string) error {
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 256 || u.Hostname() == "" || u.User != nil || raw != u.Scheme+"://"+u.Host || strings.ContainsAny(u.Host, "%\\") || strings.HasSuffix(u.Host, ":") || strings.IndexFunc(raw, func(c rune) bool { return c <= 32 || c >= 127 }) != -1 {
		return ErrPolicy
	}
	addr, _ := netip.ParseAddr(u.Hostname())
	port := 0
	if p := u.Port(); p != "" {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || n == 0 {
			return ErrPolicy
		}
		port = int(n)
	}
	if addr.IsLoopback() {
		if u.Scheme != "http" || port < 1024 {
			return ErrPolicy
		}
		return nil
	}
	if u.Scheme != "https" || addr.IsValid() && !public(addr) || !addr.IsValid() && (!strings.Contains(u.Hostname(), ".") || strings.HasSuffix(u.Hostname(), ".")) {
		return ErrPolicy
	}
	return nil
}

func Allowed(origin, raw string) bool {
	if len(raw) > lxwire.MaxURL || strings.ContainsAny(raw, "#\\\r\n\x00") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Scheme+"://"+u.Host == origin && ValidateOrigin(origin) == nil
}

// Resolve at dial time and dial the exact address checked. Do not inherit
// ambient proxy credentials, redirects, compression or browser state.
func Client(origin string) *http.Client {
	tr := &http.Transport{DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10, ResponseHeaderTimeout: 6 * time.Second, TLSHandshakeTimeout: 5 * time.Second}
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, ErrPolicy
		}
		literal, _ := netip.ParseAddr(host)
		ips := []netip.Addr{literal}
		if !literal.IsValid() {
			ips, e = net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if e != nil {
				return nil, ErrPolicy
			}
		}
		dialer := net.Dialer{Timeout: dialIPTimeout}
		var dialErr error
		allowed := false
		for _, ip := range ips {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !public(ip) && !(literal.IsLoopback() && ip == literal) {
				continue
			}
			allowed = true
			conn, e := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
			if e == nil {
				return conn, nil
			}
			dialErr = e
		}
		if allowed && dialErr != nil {
			return nil, dialErr
		}
		return nil, ErrPolicy
	}
	return &http.Client{Transport: restrictedTransport{origin, tr}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

type restrictedTransport struct {
	origin string
	tr     *http.Transport
}

func (r restrictedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !Allowed(r.origin, req.URL.String()) || req.Host != "" && req.Host != req.URL.Host || req.Method != "GET" && req.Method != "HEAD" {
		return nil, ErrPolicy
	}
	if req.Body != nil && req.Body != http.NoBody {
		return nil, ErrPolicy
	}
	for key := range req.Header {
		switch strings.ToLower(key) {
		case "cookie", "authorization", "proxy-authorization", "cookie2", "x-cloudy-control-token", "x-api-key":
			return nil, ErrPolicy
		}
	}
	return r.tr.RoundTrip(req)
}

func request(ctx context.Context, client *http.Client, raw string) (lxwire.Reply, error) {
	if err := ctx.Err(); err != nil {
		return lxwire.Reply{}, err
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if e != nil {
		return lxwire.Reply{}, ErrPolicy
	}
	resp, e := client.Do(req)
	if e != nil {
		if err := ctx.Err(); err != nil {
			return lxwire.Reply{}, err
		}
		if errors.Is(e, ErrPolicy) {
			return lxwire.Reply{}, ErrPolicy
		}
		return lxwire.Reply{Failed: true}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return lxwire.Reply{Failed: true, Status: resp.StatusCode}, nil
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, lxwire.MaxResponse+1))
	if err := ctx.Err(); err != nil {
		return lxwire.Reply{}, err
	}
	if e != nil || len(b) > lxwire.MaxResponse || !utf8.Valid(b) {
		return lxwire.Reply{}, ErrPolicy
	}
	return lxwire.Reply{Status: resp.StatusCode, Body: string(b)}, nil
}

func Run(parent context.Context, job lxwire.Job) (json.RawMessage, error) {
	if ValidateOrigin(job.Origin) != nil || len(job.Script) == 0 || len(job.Script) > lxwire.MaxScript || len(job.Keyword) > 4096 || len(job.ID) > 1024 || len(job.Source) > 128 || len(job.Quality) > 64 {
		return nil, ErrPolicy
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-slots }()
	process, err := workerLauncher(ctx)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			return nil, err
		}
		return nil, ErrWorker
	}
	defer process.Close()
	enc := json.NewEncoder(process.In)
	enc.SetEscapeHTML(false)
	if enc.Encode(job) != nil {
		return nil, ErrWorker
	}
	scanner := bufio.NewScanner(process.Out)
	scanner.Buffer(nil, lxwire.MaxResult+8192)
	client := Client(job.Origin)
	for count := 0; scanner.Scan(); count++ {
		var msg lxwire.Message
		if json.Unmarshal(scanner.Bytes(), &msg) != nil {
			return nil, ErrWorker
		}
		switch msg.Kind {
		case "result":
			if len(msg.Data) == 0 || len(msg.Data) > lxwire.MaxResult {
				return nil, ErrWorker
			}
			return msg.Data, nil
		case "request":
			if job.Action == "init" || count >= lxwire.MaxRequests || !Allowed(job.Origin, msg.URL) {
				return nil, ErrPolicy
			}
			reply, e := request(ctx, client, msg.URL)
			if e != nil {
				return nil, e
			}
			if enc.Encode(reply) != nil {
				return nil, ErrWorker
			}
		default:
			return nil, ErrWorker
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, ErrWorker
}
