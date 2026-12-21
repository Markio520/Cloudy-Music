package bridgecomponent

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func testKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func testManifestJSON(version string, binary []byte) []byte {
	sum := sha256.Sum256(binary)
	m := Manifest{
		Schema: 1, Component: Component, Version: version, OS: "windows", Arch: "amd64",
		Protocol: Protocol, Size: int64(len(binary)), SHA256: hex.EncodeToString(sum[:]),
		MinClient: "1.0.0", Notes: "test build",
	}
	b, _ := json.Marshal(m)
	return b
}

func fakeBinary(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*31 + 7)
	}
	return b
}

func TestSignParseVerifyTrusted(t *testing.T) {
	pub, priv := testKey(t)
	bin := fakeBinary(MinBinary)
	raw, err := Sign(testManifestJSON("1.3.0", bin), priv)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Component != Component || p.Version != "1.3.0" || p.OS != "windows" || p.Arch != "amd64" || p.Protocol != Protocol {
		t.Fatalf("unexpected manifest: %+v", p.Manifest)
	}
	if p.Size != int64(len(bin)) || p.SHA256 != hex.EncodeToString(func() []byte { s := sha256.Sum256(bin); return s[:] }()) {
		t.Fatalf("size/sha not bound: %+v", p.Manifest)
	}
	if p.Fingerprint != FingerprintOf(pub) {
		t.Fatalf("fingerprint mismatch: %s", p.Fingerprint)
	}
	trusted, err := VerifyTrusted(raw, pub)
	if err != nil {
		t.Fatal(err)
	}
	if trusted.Version != "1.3.0" || !bytes.Equal(trusted.Raw(), p.Raw()) {
		t.Fatal("trusted preview differs")
	}
	// A validly signed manifest from another key must be rejected.
	other, _ := testKey(t)
	if _, err := VerifyTrusted(raw, other); err == nil || !strings.Contains(err.Error(), "可信发布者") {
		t.Fatalf("untrusted signer accepted: %v", err)
	}
	if _, err := VerifyTrusted(raw, nil); err == nil {
		t.Fatal("missing trusted key accepted")
	}
}

func TestTamperedManifestRejected(t *testing.T) {
	pub, priv := testKey(t)
	bin := fakeBinary(MinBinary)
	raw, err := Sign(testManifestJSON("1.3.0", bin), priv)
	if err != nil {
		t.Fatal(err)
	}
	// Re-encode with a changed payload (new version) but the old signature.
	var e envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(e.Payload, &m); err != nil {
		t.Fatal(err)
	}
	m.Version = "9.9.9"
	tamperedPayload, _ := json.Marshal(m)
	e.Payload = tamperedPayload
	forged, _ := json.Marshal(e)
	if _, err := Parse(forged); err == nil {
		t.Fatal("tampered payload accepted")
	}
	if _, err := VerifyTrusted(forged, pub); err == nil {
		t.Fatal("tampered payload accepted by trusted key")
	}
	// Flip one byte of the signature.
	var e2 envelope
	_ = json.Unmarshal(raw, &e2)
	e2.Signature[0] ^= 0xff
	badSig, _ := json.Marshal(e2)
	if _, err := Parse(badSig); err == nil {
		t.Fatal("tampered signature accepted")
	}
	// Non-canonical encoding (extra whitespace inside) is rejected rather
	// than silently accepted.
	pretty := bytes.Replace(raw, []byte(`"payload":`), []byte(`"payload": `), 1)
	if bytes.Equal(pretty, raw) {
		t.Fatal("test setup: replacement did not change the envelope")
	}
	if _, err := Parse(pretty); err == nil {
		t.Fatal("non-canonical encoding accepted")
	}
}

func TestValidationRejects(t *testing.T) {
	bin := fakeBinary(MinBinary)
	base := Manifest{Schema: 1, Component: Component, Version: "1.0.0", OS: "windows", Arch: "amd64", Protocol: Protocol, Size: int64(len(bin)), SHA256: strings.Repeat("a", 64)}
	bad := []struct {
		name string
		mod  func(m *Manifest)
	}{
		{"schema", func(m *Manifest) { m.Schema = 2 }},
		{"component", func(m *Manifest) { m.Component = "other-tool" }},
		{"version", func(m *Manifest) { m.Version = "1.0" }},
		{"minClient", func(m *Manifest) { m.MinClient = "next" }},
		{"os", func(m *Manifest) { m.OS = "Windows" }},
		{"arch", func(m *Manifest) { m.Arch = "amd64; rm" }},
		{"protocol", func(m *Manifest) { m.Protocol = "http-v2" }},
		{"size-small", func(m *Manifest) { m.Size = MinBinary - 1 }},
		{"size-large", func(m *Manifest) { m.Size = MaxBinary + 1 }},
		{"sha", func(m *Manifest) { m.SHA256 = "ABCDEF" }},
		{"notes", func(m *Manifest) { m.Notes = "bad\nline" }},
	}
	for _, c := range bad {
		m := base
		c.mod(&m)
		b, _ := json.Marshal(m)
		if _, err := Sign(b, ed25519.NewKeyFromSeed(make([]byte, 32))); err == nil {
			t.Fatalf("%s: invalid manifest accepted", c.name)
		}
	}
	// Unknown fields (for example a command or argument injected into a
	// manifest) are rejected: a manifest can only describe a binary, never
	// how to run it.
	var raw map[string]any
	_ = json.Unmarshal(testManifestJSON("1.0.0", bin), &raw)
	raw["command"] = "evil.exe"
	b, _ := json.Marshal(raw)
	if _, err := Sign(b, ed25519.NewKeyFromSeed(make([]byte, 32))); err == nil {
		t.Fatal("manifest with unknown command field accepted")
	}
}

func TestCompatible(t *testing.T) {
	bin := fakeBinary(MinBinary)
	_, priv := testKey(t)
	raw, err := Sign(testManifestJSON("1.3.0", bin), priv)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compatible(p.Manifest, "windows", "amd64"); err != nil {
		t.Fatalf("expected compatible: %v", err)
	}
	if err := Compatible(p.Manifest, "windows", "arm64"); err == nil {
		t.Fatal("arm64 accepted on amd64 manifest")
	}
	if err := Compatible(p.Manifest, "linux", "amd64"); err == nil {
		t.Fatal("linux accepted on windows manifest")
	}
	m := p.Manifest
	m.Protocol = "http-v9"
	if err := Compatible(m, "windows", "amd64"); err == nil {
		t.Fatal("unknown protocol accepted")
	}
	m = p.Manifest
	m.MinClient = "9.0.0"
	if err := Compatible(m, "windows", "amd64"); err == nil {
		t.Fatal("newer minClient accepted")
	}
}

func TestKeyFromBase64AndVersionOrder(t *testing.T) {
	pub, _ := testKey(t)
	for _, enc := range []string{base64.StdEncoding.EncodeToString(pub), base64.RawStdEncoding.EncodeToString(pub)} {
		got, err := KeyFromBase64(enc)
		if err != nil || !bytes.Equal(got, pub) {
			t.Fatalf("key decode failed: %v", err)
		}
	}
	if _, err := KeyFromBase64(""); err == nil {
		t.Fatal("empty key accepted")
	}
	if _, err := KeyFromBase64("AAAA"); err == nil {
		t.Fatal("short key accepted")
	}
	if CompareVersion("1.10.0", "1.9.0") <= 0 || CompareVersion("1.3.0", "1.3.0") != 0 || CompareVersion("2.0.0", "10.0.0") >= 0 {
		t.Fatal("version comparison wrong")
	}
}

func TestCompareVersionArbitraryAndMalformed(t *testing.T) {
	for _, good := range []string{"0.0.0", "1.0.0", "1.10.25", "999999999.0.1"} {
		if !ValidVersion(good) {
			t.Fatalf("ValidVersion rejected %q", good)
		}
	}
	for _, bad := range []string{"", "1", "1.2", "1.2.3.4", "01.2.3", "1.a.0", "v1.0.0", "1..0", "1.0.0-alpha"} {
		if ValidVersion(bad) {
			t.Fatalf("ValidVersion accepted %q", bad)
		}
	}

	samples := []string{
		"", "0", "1", "1.0", "1.0.0", "1.0.0.0", "1.2", "1.2.0", "1.2.0.1",
		"1.9", "1.10.0", "01.2.0", "99999999999999999999.0.0",
		"bad", "1.a.0", "1..2", "v1.0.0", "1.0.0-alpha", "中文",
	}
	sign := func(v int) int {
		switch {
		case v < 0:
			return -1
		case v > 0:
			return 1
		default:
			return 0
		}
	}
	for _, a := range samples {
		if got := CompareVersion(a, a); got != 0 {
			t.Fatalf("CompareVersion(%q, %q) = %d, want 0", a, a, got)
		}
		for _, b := range samples {
			ab := sign(CompareVersion(a, b))
			ba := sign(CompareVersion(b, a))
			if ab != -ba {
				t.Fatalf("antisymmetry failed: CompareVersion(%q,%q)=%d vs CompareVersion(%q,%q)=%d", a, b, ab, b, a, ba)
			}
		}
	}

	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.0", "1.2", 0},
		{"1.2.0.1", "1.2.0", 1},
		{"1.2.0", "1.2.0.1", -1},
		{"1.10", "1.9.0", 1},
		{"01.2.0", "1.2.0", 0},
		{"99999999999999999999.0.0", "1.0.0", 1},
		{"1.0.0", "", 1},
		{"", "1.0.0", -1},
		{"1.0.0", "bad", 1},
		{"bad", "1.0.0", -1},
		{"1.0.0", "1.0.0-alpha", 1},
		{"1.0.0", "v1.0.0", 1},
	}
	for _, tc := range cases {
		if got := sign(CompareVersion(tc.a, tc.b)); got != tc.want {
			t.Errorf("CompareVersion(%q, %q) sign = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}

	// Compatible must safely reject malformed MinClient strings without panicking.
	for _, minClient := range []string{"1.0", "bad", "1.2.3.4", "1.0.0-rc1"} {
		m := Manifest{OS: "windows", Arch: "amd64", Protocol: Protocol, MinClient: minClient}
		if err := Compatible(m, "windows", "amd64"); err == nil {
			t.Errorf("Compatible accepted malformed MinClient %q", minClient)
		}
	}
}
