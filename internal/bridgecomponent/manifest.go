// Package bridgecomponent defines the signed manifest used to distribute the
// trusted local bridge component (cloudy-sources-bridge) independently of
// declarative source packs. A manifest binds component identity, version,
// operating system, architecture, protocol, size and the exact SHA-256 of the
// executable. Clients verify it against a pre-trusted Ed25519 public key
// pinned at build time; source packs can never name a program, command or
// execution argument.
package bridgecomponent

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Component is the only component identity this manifest describes.
	Component = "cloudy-sources-bridge"
	// Protocol is the loopback HTTP protocol version the client speaks.
	Protocol = "http-v1"
	// ClientVersion is the player version whose compatibility rules apply.
	ClientVersion = "1.0.0"
	// MaxManifest bounds a signed manifest envelope.
	MaxManifest = 64 << 10
	// MinBinary and MaxBinary bound the executable described by a manifest.
	MinBinary = 64 << 10
	MaxBinary = 64 << 20
	domain    = "cloudymusic.bridge.v1\x00"
)

// Manifest is the signed description of one bridge executable.
type Manifest struct {
	Schema    int    `json:"schema"`
	Component string `json:"component"`
	Version   string `json:"version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	Protocol  string `json:"protocol"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	MinClient string `json:"minClient,omitempty"`
	Notes     string `json:"notes,omitempty"`
}

type envelope struct {
	Payload   []byte `json:"payload"`
	PublicKey []byte `json:"publicKey"`
	Signature []byte `json:"signature"`
}

// Preview is a verified manifest together with the signer identity.
type Preview struct {
	Manifest
	// Fingerprint is the SHA-256 of the signer's raw public key.
	Fingerprint string
	// PublicKey is the signer's raw Ed25519 public key.
	PublicKey []byte
	raw       []byte
}

// Raw returns the canonical signed envelope bytes.
func (p Preview) Raw() []byte { return bytes.Clone(p.raw) }

var (
	versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
	sha256Pattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	osPattern      = regexp.MustCompile(`^[a-z][a-z0-9]{1,15}$`)
	archPattern    = regexp.MustCompile(`^[a-z0-9]{2,16}$`)
)

// ValidVersion reports whether v is a canonical three-part numeric version.
func ValidVersion(v string) bool { return versionPattern.MatchString(v) }

func parseNumericSegments(v string) ([]string, bool) {
	if v == "" {
		return nil, false
	}
	parts := strings.Split(v, ".")
	out := make([]string, len(parts))
	for i, part := range parts {
		if part == "" {
			return nil, false
		}
		for j := 0; j < len(part); j++ {
			if part[j] < '0' || part[j] > '9' {
				return nil, false
			}
		}
		trimmed := strings.TrimLeft(part, "0")
		if trimmed == "" {
			trimmed = "0"
		}
		out[i] = trimmed
	}
	return out, true
}

// CompareVersion compares two version strings without panicking on arbitrary
// segment counts or malformed inputs. Numeric dot-separated versions are
// compared segment-by-segment (missing trailing segments count as 0) and sort
// above malformed strings; two malformed strings fall back to lexical order.
func CompareVersion(a, b string) int {
	x, xOK := parseNumericSegments(a)
	y, yOK := parseNumericSegments(b)
	switch {
	case xOK && !yOK:
		return 1
	case !xOK && yOK:
		return -1
	case !xOK && !yOK:
		return strings.Compare(a, b)
	}
	n := max(len(x), len(y))
	for i := 0; i < n; i++ {
		sx, sy := "0", "0"
		if i < len(x) {
			sx = x[i]
		}
		if i < len(y) {
			sy = y[i]
		}
		if len(sx) != len(sy) {
			if len(sx) < len(sy) {
				return -1
			}
			return 1
		}
		if d := strings.Compare(sx, sy); d != 0 {
			return d
		}
	}
	return 0
}

func validVersion(v string) bool { return ValidVersion(v) }

func (m Manifest) validate() error {
	switch {
	case m.Schema != 1:
		return errors.New("组件清单格式无效")
	case m.Component != Component:
		return errors.New("不是受支持的桥接组件")
	case !validVersion(m.Version):
		return errors.New("组件版本号应为三段数字")
	case m.MinClient != "" && !validVersion(m.MinClient):
		return errors.New("最低客户端版本应为三段数字")
	case !osPattern.MatchString(m.OS) || !archPattern.MatchString(m.Arch):
		return errors.New("组件平台或架构无效")
	case m.Protocol != Protocol:
		return errors.New("桥接协议不兼容")
	case m.Size < MinBinary || m.Size > MaxBinary:
		return errors.New("组件大小超出允许范围")
	case !sha256Pattern.MatchString(m.SHA256):
		return errors.New("组件摘要无效")
	case len(m.Notes) > 512 || strings.ContainsFunc(m.Notes, func(r rune) bool { return unicode.IsControl(r) }):
		return errors.New("组件说明无效")
	}
	return nil
}

func decodeStrict(data []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if len(data) > MaxManifest || !utf8.Valid(data) || d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("组件清单 JSON 无效、超长或含未知字段")
	}
	return nil
}

// Sign validates the manifest JSON and signs its exact compact representation.
func Sign(data []byte, key ed25519.PrivateKey) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("无效的签名密钥")
	}
	var m Manifest
	if err := decodeStrict(data, &m); err != nil {
		return nil, err
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	pub := key.Public().(ed25519.PublicKey)
	sig := ed25519.Sign(key, append([]byte(domain), payload...))
	out, err := json.Marshal(envelope{Payload: payload, PublicKey: pub, Signature: sig})
	if err != nil || len(out) > MaxManifest {
		return nil, errors.New("签名组件清单超过大小限制")
	}
	return out, nil
}

// parse verifies the envelope's self-consistency and returns the canonical
// envelope bytes, the embedded public key, the signature and the manifest.
func parse(raw []byte) (wire, pub, sig []byte, m Manifest, err error) {
	var e envelope
	if err = decodeStrict(raw, &e); err != nil {
		return nil, nil, nil, Manifest{}, err
	}
	wire, err = json.Marshal(e)
	if err != nil || !bytes.Equal(wire, bytes.TrimSpace(raw)) {
		return nil, nil, nil, Manifest{}, errors.New("组件清单编码不规范")
	}
	if len(e.PublicKey) != ed25519.PublicKeySize || len(e.Signature) != ed25519.SignatureSize {
		return nil, nil, nil, Manifest{}, errors.New("组件清单签名无效")
	}
	if !ed25519.Verify(e.PublicKey, append([]byte(domain), e.Payload...), e.Signature) {
		return nil, nil, nil, Manifest{}, errors.New("组件清单签名无效")
	}
	if err = decodeStrict(e.Payload, &m); err != nil {
		return nil, nil, nil, Manifest{}, err
	}
	canonical, err := json.Marshal(m)
	if err != nil || !bytes.Equal(e.Payload, canonical) {
		return nil, nil, nil, Manifest{}, errors.New("组件清单编码不规范")
	}
	if err = m.validate(); err != nil {
		return nil, nil, nil, Manifest{}, err
	}
	return wire, bytes.Clone(e.PublicKey), bytes.Clone(e.Signature), m, nil
}

func fingerprint(pub []byte) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])
}

// Parse verifies a signed manifest against the public key embedded in it.
// It proves internal consistency only; a client must also call VerifyTrusted
// (or VerifyKey) against its pre-trusted key before trusting the contents.
func Parse(raw []byte) (Preview, error) {
	wire, pub, _, m, err := parse(raw)
	if err != nil {
		return Preview{}, err
	}
	return Preview{Manifest: m, Fingerprint: fingerprint(pub), PublicKey: pub, raw: wire}, nil
}

// VerifyTrusted accepts the manifest only when it is signed by exactly the
// pre-trusted public key. Any other signer, including a validly signed
// manifest from an unknown key, is rejected.
func VerifyTrusted(raw []byte, trusted ed25519.PublicKey) (Preview, error) {
	if len(trusted) != ed25519.PublicKeySize {
		return Preview{}, errors.New("未配置可信组件发布者公钥")
	}
	wire, pub, _, m, err := parse(raw)
	if err != nil {
		return Preview{}, err
	}
	// parse already verified the signature against the embedded key; requiring
	// that key to equal the pre-trusted one pins the signer identity.
	if !bytes.Equal(pub, trusted) {
		return Preview{}, errors.New("组件清单不是由可信发布者签发")
	}
	return Preview{Manifest: m, Fingerprint: fingerprint(pub), PublicKey: bytes.Clone(trusted), raw: wire}, nil
}

// Compatible reports whether this client build can run the described
// component: matching OS and architecture, the known protocol, and a minimum
// client version no newer than this client.
func Compatible(m Manifest, goos, goarch string) error {
	if m.OS != goos || m.Arch != goarch {
		return errors.New("组件平台或架构与本机不兼容")
	}
	if m.Protocol != Protocol {
		return errors.New("桥接协议版本不兼容")
	}
	if m.MinClient != "" {
		if !ValidVersion(m.MinClient) {
			return errors.New("最低客户端版本应为三段数字")
		}
		if CompareVersion(m.MinClient, ClientVersion) > 0 {
			return errors.New("需要先升级播放器")
		}
	}
	return nil
}

// KeyFromBase64 parses a base64 Ed25519 public key (standard or raw encoding).
func KeyFromBase64(s string) (ed25519.PublicKey, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("未配置可信组件发布者公钥")
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(s)
	}
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("可信组件发布者公钥无效")
	}
	return ed25519.PublicKey(b), nil
}

// FingerprintOf returns the SHA-256 hex fingerprint of a public key.
func FingerprintOf(pub ed25519.PublicKey) string { return fingerprint(pub) }
