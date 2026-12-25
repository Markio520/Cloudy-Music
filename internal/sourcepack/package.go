package sourcepack

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/netproxy"
)

const MaxSize = 1 << 20
const ClientVersion = "1.0.0"
const domain = "cloudymusic.source.v1\x00"

type Manifest struct {
	Format      int                       `json:"format"`
	ID          string                    `json:"id"`
	Version     string                    `json:"version"`
	MinClient   string                    `json:"minClient"`
	Origin      string                    `json:"origin"`
	Permissions []string                  `json:"permissions"`
	Source      customsource.SourceConfig `json:"source"`
}

type envelope struct {
	Payload   []byte `json:"payload"`
	PublicKey []byte `json:"publicKey"`
	Signature []byte `json:"signature"`
}

type Preview struct {
	Manifest
	Sources                   []Child
	Fingerprint, Subscription string
	raw                       []byte
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

// Both operands have already passed versionPattern.
func compare(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		if len(x[i]) != len(y[i]) {
			return len(x[i]) - len(y[i])
		}
		if d := strings.Compare(x[i], y[i]); d != 0 {
			return d
		}
	}
	return 0
}

func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#\\") || strings.HasSuffix(u.Host, ":") {
		return ""
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return ""
		}
	}
	if strings.IndexFunc(u.Host, func(r rune) bool { return r >= 128 }) >= 0 {
		return ""
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (ip.IsLoopback() || u.Hostname() == "localhost")) {
		return ""
	}
	if strings.ContainsAny(u.Path, "\\%") || slices.Contains(strings.Split(u.Path, "/"), "..") || strings.IndexFunc(u.Path, unicode.IsControl) >= 0 {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (m Manifest) validate() error {
	switch {
	case m.Format != 1 || !validID.MatchString(m.ID):
		return errors.New("音源包格式或标识无效")
	case !versionPattern.MatchString(m.Version) || !versionPattern.MatchString(m.MinClient):
		return errors.New("版本号应为三段数字")
	case compare(m.MinClient, ClientVersion) > 0:
		return errors.New("请先升级客户端")
	case !slices.Equal(m.Permissions, []string{"network"}):
		return errors.New("仅支持同源网络权限")
	}
	s := m.Source
	if s.Type == "lx" || s.HasScriptData() {
		return errors.New("音源包不能带 LX 脚本，脚本音源请在电脑端单独导入")
	}
	if m.Origin == "" || origin(s.Endpoint) != m.Origin || s.SearchEndpoint != "" && origin(s.SearchEndpoint) != m.Origin || s.HealthEndpoint != "" && origin(s.HealthEndpoint) != m.Origin {
		return errors.New("音源接口须使用同源 HTTPS 或本机回环 HTTP")
	}
	if strings.ContainsFunc(s.Name+s.Description, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) {
		return errors.New("音源名称和说明不能含控制字符")
	}
	if s.Enabled || s.Icon != "" || len(s.Name) > 160 || len(s.Description) > 1024 || (s.Type != "http" && s.Type != "mapped") || (s.Mapping != nil && (s.Mapping.Bearer || s.Type != "mapped")) {
		return errors.New("音源包仅允许默认停用、无凭据和图标的 HTTP 或 mapped 音源")
	}
	return customsource.ValidateSource(s)
}

var errTooLarge = errors.New("音源包超过 1 MB")

func decode(data []byte, out any) error {
	if len(data) > MaxSize {
		return errTooLarge
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if !utf8.Valid(data) || d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("音源包 JSON 无效或含未知字段")
	}
	return nil
}

// Sign validates the publisher's input and signs the exact compact representation.
func Sign(data []byte, key ed25519.PrivateKey) ([]byte, error) {
	payload, prefix, err := signingInput(data)
	if err != nil {
		return nil, err
	}
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("无效的签名密钥")
	}
	b, err := json.Marshal(envelope{payload, key.Public().(ed25519.PublicKey), ed25519.Sign(key, append([]byte(prefix), payload...))})
	if err != nil || len(b) > MaxSize {
		return nil, errors.New("签名包超过 1 MiB")
	}
	return b, nil
}

func verify(raw []byte, sub string) (Preview, error) {
	var e envelope
	if err := decode(raw, &e); err != nil {
		return Preview{}, err
	}
	wire, err := json.Marshal(e)
	if err != nil || !bytes.Equal(wire, bytes.TrimSpace(raw)) {
		return Preview{}, errors.New("音源包编码不规范")
	}
	raw = wire
	if len(e.PublicKey) != ed25519.PublicKeySize {
		return Preview{}, errors.New("音源包签名无效")
	}
	var p Preview
	if ed25519.Verify(e.PublicKey, append([]byte(domain), e.Payload...), e.Signature) {
		var m Manifest
		if err := decode(e.Payload, &m); err != nil {
			return Preview{}, err
		}
		canonical, err := json.Marshal(m)
		if err != nil || !bytes.Equal(e.Payload, canonical) {
			return Preview{}, errors.New("清单编码不规范")
		}
		if err = m.validate(); err != nil {
			return Preview{}, err
		}
		p.Manifest = m
		p.Sources = []Child{legacy(m)}
	} else if ed25519.Verify(e.PublicKey, append([]byte(domainV2), e.Payload...), e.Signature) {
		var m ManifestV2
		if err := decode(e.Payload, &m); err != nil {
			return Preview{}, err
		}
		canonical, err := json.Marshal(m)
		if err != nil || !bytes.Equal(e.Payload, canonical) {
			return Preview{}, errors.New("清单编码不规范")
		}
		if err = m.validate(); err != nil {
			return Preview{}, err
		}
		p.Manifest = Manifest{Format: 2, ID: m.ID, Version: m.Version, MinClient: m.MinClient}
		p.Sources = m.Sources
	} else {
		return Preview{}, errors.New("音源包签名无效")
	}
	if sub != "" && origin(sub) == "" {
		return Preview{}, errors.New("订阅地址无效")
	}
	p.Fingerprint, p.Subscription, p.raw = fmt.Sprintf("%x", sha256.Sum256(e.PublicKey)), sub, raw
	return p, nil
}

func read(r io.Reader, sub string) (Preview, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return Preview{}, errors.New("读取音源包失败")
	}
	return verify(b, sub)
}

// Raw is the signed package itself, to keep and verify again before each use.
func (p Preview) Raw() []byte { return p.raw }

// Parse validates a package received over an authenticated transport.
func Parse(raw []byte) (Preview, error) { return verify(raw, "") }

func ReadFile(path string) (Preview, error) {
	f, err := os.Open(path)
	if err != nil {
		return Preview{}, errors.New("打开音源包失败")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return Preview{}, errors.New("请选择普通文件")
	}
	return read(f, "")
}

func Fetch(ctx context.Context, rawURL string) (Preview, error) {
	data, err := FetchImport(ctx, rawURL)
	if err != nil {
		return Preview{}, err
	}
	return verify(data, rawURL)
}

var (
	errBlockedImportAddr = errors.New("订阅地址指向不允许的内网或保留地址")
	importGlobalIPv6     = netip.MustParsePrefix("2000::/3")
	importExcluded       = []netip.Prefix{
		netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2001:2::/48"), netip.MustParsePrefix("3fff::/20"),
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
		netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	}
	importClient = newImportClient(nil)
)

func isPublicImportAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() ||
		addr.IsUnspecified() || addr.Zone() != "" {
		return false
	}
	if addr.Is6() && !importGlobalIPv6.Contains(addr) {
		return false
	}
	for _, prefix := range importExcluded {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func importDialContext(lookup func(context.Context, string, string) ([]netip.Addr, error)) func(context.Context, string, string) (net.Conn, error) {
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, errBlockedImportAddr
		}
		literal, parseErr := netip.ParseAddr(host)
		isLiteral := parseErr == nil
		allowLoopback := (isLiteral && literal.IsLoopback()) || strings.EqualFold(host, "localhost")
		var ips []netip.Addr
		if isLiteral {
			ips = []netip.Addr{literal}
		} else {
			ips, err = lookup(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
		}
		dialer := net.Dialer{Timeout: 5 * time.Second}
		var dialErr error
		allowed := false
		for _, ip := range ips {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if allowLoopback {
				if !ip.IsLoopback() {
					continue
				}
			} else if !isPublicImportAddr(ip) {
				continue
			}
			allowed = true
			target := net.JoinHostPort(ip.String(), port)
			var conn net.Conn
			var e error
			if proxy := netproxy.For(host); proxy != nil {
				conn, e = dialThrough(ctx, dialer, proxy.Host, target)
			} else {
				conn, e = dialer.DialContext(ctx, "tcp", target)
			}
			if e == nil {
				return conn, nil
			}
			dialErr = e
		}
		if allowed && dialErr != nil {
			return nil, dialErr
		}
		return nil, errBlockedImportAddr
	}
}

// dialThrough opens a tunnel to target. The proxy gets the address that was
// checked, not the name, which it might resolve to something in its network.
func dialThrough(ctx context.Context, dialer net.Dialer, proxy, target string) (net.Conn, error) {
	conn, err := dialer.DialContext(ctx, "tcp", proxy)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: http.Header{}}
	if err = req.Write(conn); err == nil {
		// The server says nothing before the TLS handshake, so no byte of it is left in the buffer.
		var res *http.Response
		if res, err = http.ReadResponse(bufio.NewReader(io.LimitReader(conn, 64<<10)), req); err == nil && res.StatusCode != http.StatusOK {
			err = fmt.Errorf("代理拒绝连接 HTTP %d", res.StatusCode)
		}
	}
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, conn.SetDeadline(time.Time{})
}

func newImportClient(lookup func(context.Context, string, string) ([]netip.Addr, error)) *http.Client {
	tr := &http.Transport{
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: 64 << 10,
		ResponseHeaderTimeout:  10 * time.Second,
		TLSHandshakeTimeout:    5 * time.Second,
		DialContext:            importDialContext(lookup),
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// FetchImport applies the same bounded, no-redirect transport to signed packs
// and manual JSON imports. The caller must validate the downloaded bytes.
func FetchImport(ctx context.Context, rawURL string) ([]byte, error) {
	return fetchImportWithClient(ctx, rawURL, importClient)
}

func fetchImportWithClient(ctx context.Context, rawURL string, client *http.Client) ([]byte, error) {
	if origin(rawURL) == "" {
		return nil, errors.New("订阅须使用 HTTPS 或本机回环 HTTP，不含凭据、参数或片段")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errors.New("订阅地址无效")
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errBlockedImportAddr) {
			return nil, errBlockedImportAddr
		}
		return nil, errors.New("下载音源包失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("订阅请求失败 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxSize+1))
	if err != nil {
		return nil, errors.New("下载音源包时连接中断")
	}
	if len(data) > MaxSize {
		return nil, errTooLarge
	}
	return data, nil
}
