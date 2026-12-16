package customsource

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configPath(t *testing.T, cfg string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "custom-sources.json")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Invalid config must fail closed, and diagnostics must not quote secrets.
func TestLoadRejectsInvalidConfig(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing.json"), nil); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if m, err := Load(configPath(t, `{"enabled":false}`), nil); m != nil || err != nil {
		t.Fatal(m, err)
	}
	const good = `"sources":[{"name":"local","enabled":true,"type":"http","endpoint":"http://localhost:8080/resolve"}]}`
	for _, raw := range []string{
		"null",
		`{"enabled":true,"version":1,"secret":true,` + good,
		`{"enabled":false}{}`,
		`{"enabled":true,"version":2,` + good,
		`{"enabled":true,"version":1,"timeoutMs":-2,` + good,
		`{"enabled":true,"version":1,"sources":[{"name":"secret","enabled":true,"type":"http","endpoint":"http://example.org/secret"}]}`,
	} {
		if m, err := Load(configPath(t, raw), nil); m != nil || err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("m=%v err=%v", m, err)
		}
	}
}

// The service may use HTTPS anywhere or HTTP only on the local machine.
func TestHTTPServiceOrigins(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://example.org:443/resolve": true,
		"http://localhost:8080/resolve":   true,
		"http://[::1]/resolve":            true,
		"http://127.0.0.1:80":             true,
		"http://127.0.0.1.example.org":    false,
		"http://127.0.0.1:65536":          false,
		"http://192.0.2.3":                false,
		"http://localhost@evil.example":   false,
		"https://user:pass@example.org":   false,
		"file:///tmp":                     false,
	} {
		_, err := newHTTPSource(SourceConfig{Type: "http", Name: "test", Endpoint: raw})
		if (err == nil) != want {
			t.Errorf("%s: %v", raw, err)
		}
	}
}
