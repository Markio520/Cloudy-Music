package serverui

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestLogSanitizationAndTailCap(t *testing.T) {
	dir := t.TempDir()
	logsDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logsDir, 0700); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for range 2500 {
		b.WriteString("2026-12-20T15:00:00Z INFO sync ok Authorization: Bearer supersecret123 token=tok999 password=pass888 https://music.example/#register-abcdef123456\n")
	}
	if err := os.WriteFile(filepath.Join(logsDir, "cloudyd.log"), []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	tail, truncated, err := readLogTail(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(tail) > maxLogTailBytes {
		t.Fatalf("expected truncated <= %d, got trunc=%v len=%d", maxLogTailBytes, truncated, len(tail))
	}
	for _, secret := range []string{"supersecret123", "tok999", "pass888", "abcdef123456"} {
		if strings.Contains(tail, secret) {
			t.Fatalf("secret leaked in sanitized log tail: %s", secret)
		}
	}
}

func TestReverseProxyTemplatesForbidAdminPort(t *testing.T) {
	caddy := reverseProxyCaddy("20001", "https://cloud.example.org")
	nginx := reverseProxyNginx("20001", "https://cloud.example.org")
	for name, tmpl := range map[string]string{"caddy": caddy, "nginx": nginx} {
		if !strings.Contains(tmpl, "127.0.0.1:20001") || !strings.Contains(tmpl, "cloud.example.org") {
			t.Fatalf("%s template missing port or host:\n%s", name, tmpl)
		}
		if strings.Contains(tmpl, "proxy_pass http://127.0.0.1:19764") || strings.Contains(tmpl, "reverse_proxy 127.0.0.1:19764") {
			t.Fatalf("%s template must never forward 19764:\n%s", name, tmpl)
		}
		if !strings.Contains(tmpl, "19764") {
			t.Fatalf("%s template should explicitly warn against 19764", name)
		}
		for _, directive := range []string{"/v1/", "120s", "X-Cloudy-Control-Token"} {
			if !strings.Contains(tmpl, directive) {
				t.Fatalf("%s template missing hardened directive %q:\n%s", name, directive, tmpl)
			}
		}
	}
	if strings.Contains(nginx, "listen 443 ssl http2;") {
		t.Fatalf("nginx template must use modern `http2 on;` instead of deprecated `listen 443 ssl http2;`:\n%s", nginx)
	}
	if !strings.Contains(nginx, "http2 on;") || !strings.Contains(nginx, "client_max_body_size 2m;") {
		t.Fatalf("nginx template missing `http2 on;` or `client_max_body_size 2m;`:\n%s", nginx)
	}
	if !strings.Contains(nginx, "proxy_set_header X-Forwarded-For $remote_addr;") {
		t.Fatalf("nginx template hides the client address:\n%s", nginx)
	}
	if !strings.Contains(caddy, "max_size 2097152") {
		t.Fatalf("caddy template missing 2 MiB max_size:\n%s", caddy)
	}
}

func TestReverseProxyAllRoutesAndLimits(t *testing.T) {
	wantLimits := map[string]string{
		"/v1/login":            "4k",
		"/v1/register":         "4k",
		"/v1/account":          "4k",
		"/v1/account-recovery": "4k",
		"/v1/my-devices":       "1k",
		"/v1/pair":             "1k",
		"/v1/capabilities":     "1k",
		"/v1/packages":         "1k",
		"/v1/package-info":     "1k",
		"/v1/bridge":           "1k",
		"/v1/profile":          "1m",
		"/v1/extras":           "1m",
		"/v1/order":            "2m",
		"/v1/sync":             "2m",
	}

	caddy := reverseProxyCaddy("19763", "https://music.example.com")
	nginx := reverseProxyNginx("19763", "https://music.example.com")

	for name, tmpl := range map[string]string{"caddy": caddy, "nginx": nginx} {
		for _, forbidden := range []string{"C:/certs/", "/healthz", "/admin", "/control"} {
			if strings.Contains(tmpl, forbidden) {
				t.Fatalf("%s template must not contain %q:\n%s", name, forbidden, tmpl)
			}
		}
	}

	// The only GET either template lets through is the exact root.
	if !strings.Contains(caddy, "@cloudy_join {") || strings.Count(caddy, "method GET") != 1 {
		t.Fatalf("caddy template must allow exactly GET /:\n%s", caddy)
	}
	for _, want := range []string{"location = / {", `if ($cloudy_request !~ "^(POST /v1/.*|GET /)$") { return 405; }`} {
		if !strings.Contains(nginx, want) {
			t.Fatalf("nginx template missing %q:\n%s", want, nginx)
		}
	}

	// Verify Caddy matchers cover exact 14 routes across 4 body size tiers.
	wantBytes := map[string]int64{
		"1k": 1024,
		"4k": 4096,
		"1m": 1048576,
		"2m": 2097152,
	}
	matcherRe := regexp.MustCompile(`(?ms)^\s*@([a-zA-Z0-9_]+)\s*\{\r?\n(.*?)\r?\n\s*\}`)
	caddyPathRe := regexp.MustCompile(`(?m)^\s*path\s+(.+)$`)
	matcherRoutes := make(map[string][]string)
	for _, mm := range matcherRe.FindAllStringSubmatch(caddy, -1) {
		name, body := mm[1], mm[2]
		if name == "cloudy_join" {
			if !strings.Contains(body, "method GET") || !strings.Contains(body, `{http.request.uri} == "/"`) {
				t.Fatalf("caddy join matcher must be exactly GET /:\n%s", body)
			}
			continue
		}
		if !strings.Contains(body, "method POST") {
			t.Fatalf("caddy matcher @%s missing method POST", name)
		}
		if !strings.Contains(body, `!{http.request.uri}.contains("?")`) {
			t.Fatalf("caddy matcher @%s missing query-string guard", name)
		}
		pm := caddyPathRe.FindStringSubmatch(body)
		if pm == nil {
			t.Fatalf("caddy matcher @%s missing path directive", name)
		}
		matcherRoutes[name] = strings.Fields(pm[1])
	}
	handleRe := regexp.MustCompile(`(?s)handle\s+@([a-zA-Z0-9_]+)\s*\{\s*request_body\s*\{\s*max_size\s+([0-9]+)\s*\}`)
	caddyLimits := make(map[string]int64)
	for _, hm := range handleRe.FindAllStringSubmatch(caddy, -1) {
		name := hm[1]
		sz, err := strconv.ParseInt(hm[2], 10, 64)
		if err != nil {
			t.Fatalf("parse caddy max_size %q: %v", hm[2], err)
		}
		routes, ok := matcherRoutes[name]
		if !ok {
			t.Fatalf("caddy handle @%s references unknown matcher", name)
		}
		for _, route := range routes {
			if prev, dup := caddyLimits[route]; dup {
				t.Fatalf("duplicate caddy route %q (prev=%d, cur=%d)", route, prev, sz)
			}
			caddyLimits[route] = sz
		}
	}
	if len(caddyLimits) != len(wantLimits) {
		t.Fatalf("caddy route count = %d, want %d: %v", len(caddyLimits), len(wantLimits), caddyLimits)
	}
	for route, tier := range wantLimits {
		got, ok := caddyLimits[route]
		if !ok {
			t.Fatalf("caddy template missing route %q", route)
		}
		if got != wantBytes[tier] {
			t.Fatalf("caddy route %q max_size = %d, want %d", route, got, wantBytes[tier])
		}
	}

	// Verify Nginx hardening directives.
	for _, required := range []string{
		"access_log off;",
		"gzip off;",
		"if ($host != music.example.com) { return 404; }",
		"proxy_pass_request_headers off;",
		`proxy_set_header X-Cloudy-Control-Token "";`,
		`proxy_set_header Cookie "";`,
		"proxy_cache off;",
		"proxy_next_upstream off;",
		"location / { return 404; }",
	} {
		if !strings.Contains(nginx, required) {
			t.Fatalf("nginx template missing %q:\n%s", required, nginx)
		}
	}

	// Verify Nginx request_uri guard regex contains exact 14 routes.
	nginxGuardRe := regexp.MustCompile(`if \(\$request_uri !~ "\^\(/\|/v1/\(([^)]+)\)\)\$"\)`)
	gm := nginxGuardRe.FindStringSubmatch(nginx)
	if gm == nil {
		t.Fatalf("nginx template missing $request_uri guard:\n%s", nginx)
	}
	guardRoutes := make(map[string]bool)
	for _, seg := range strings.Split(gm[1], "|") {
		guardRoutes["/v1/"+seg] = true
	}
	if len(guardRoutes) != len(wantLimits) {
		t.Fatalf("nginx guard route count = %d, want %d: %v", len(guardRoutes), len(wantLimits), guardRoutes)
	}
	for route := range wantLimits {
		if !guardRoutes[route] {
			t.Fatalf("nginx guard missing route %q", route)
		}
	}

	// Verify Nginx location blocks cover exact 14 routes with exact body size tiers.
	serverDefaultRe := regexp.MustCompile(`(?m)^    client_max_body_size\s+([0-9]+[km]);`)
	dm := serverDefaultRe.FindStringSubmatch(nginx)
	if dm == nil {
		t.Fatalf("nginx template missing server-level client_max_body_size:\n%s", nginx)
	}
	defaultSize := dm[1]

	locBlockRe := regexp.MustCompile(`(?s)location\s+(?:~\s+\^/v1/\(([^)]+)\)\$|=\s+(/v1/[^\s{]+))\s*\{([^}]*)\}`)
	sizeRe := regexp.MustCompile(`client_max_body_size\s+([0-9]+[km]);`)
	gotLimits := make(map[string]string)
	for _, lm := range locBlockRe.FindAllStringSubmatch(nginx, -1) {
		size := defaultSize
		if sm := sizeRe.FindStringSubmatch(lm[3]); sm != nil {
			size = sm[1]
		}
		if lm[1] != "" {
			for _, seg := range strings.Split(lm[1], "|") {
				route := "/v1/" + seg
				if prev, dup := gotLimits[route]; dup {
					t.Fatalf("duplicate nginx location for %q (prev=%s, cur=%s)", route, prev, size)
				}
				gotLimits[route] = size
			}
		} else if lm[2] != "" {
			route := lm[2]
			if prev, dup := gotLimits[route]; dup {
				t.Fatalf("duplicate nginx location for %q (prev=%s, cur=%s)", route, prev, size)
			}
			gotLimits[route] = size
		}
	}
	if len(gotLimits) != len(wantLimits) {
		t.Fatalf("nginx location route count = %d, want %d: got=%v", len(gotLimits), len(wantLimits), gotLimits)
	}
	for route, want := range wantLimits {
		if got, ok := gotLimits[route]; !ok {
			t.Fatalf("nginx location missing route %q", route)
		} else if got != want {
			t.Fatalf("nginx route %q client_max_body_size = %q, want %q", route, got, want)
		}
	}
}

func TestBackupKeepAndTrayDefaults(t *testing.T) {
	cfg := settings{Port: "19763"}
	if cfg.backupKeep() != 7 {
		t.Fatalf("default backupKeep = %d, want 7", cfg.backupKeep())
	}
	cfg.BackupKeep = 14
	args, err := cfg.arguments(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-backup-keep 14") {
		t.Fatalf("missing -backup-keep 14 in %q", joined)
	}
	a := readAppearance(filepath.Join(t.TempDir(), "missing.json"))
	if a.MinimizeToTray {
		t.Fatal("MinimizeToTray must default to false")
	}
}

func TestMeasureDiskUsageClassifiesBackups(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string, size int) int64 {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
		return int64(size)
	}
	wantData := write("server.sqlite", 4096) + write("manager.json", 128)
	wantBackup := write("backup-20261221-120000-abcd1234.sqlite", 2048) +
		write("pre-restore-20261221-120100-ef5678.sqlite", 1024) +
		write("space-user1.sqlite", 512) +
		write("pre-users-legacy.sqlite", 256) +
		write(filepath.Join("backups", "extra.sqlite"), 64)

	u := measureDiskUsage(dir)
	if u.backupBytes != wantBackup {
		t.Fatalf("backupBytes = %d, want %d", u.backupBytes, wantBackup)
	}
	if u.dataBytes != wantData {
		t.Fatalf("dataBytes = %d, want %d", u.dataBytes, wantData)
	}
}

func TestDiagnosticSummaryIncludesServerVersionAndDefaultPort(t *testing.T) {
	w := &window{}
	summary := w.diagnosticSummary()
	if !strings.Contains(summary, "v"+cloud.ServerVersion) {
		t.Fatalf("diagnosticSummary missing ServerVersion v%s:\n%s", cloud.ServerVersion, summary)
	}
	if !strings.Contains(summary, "127.0.0.1:19763") {
		t.Fatalf("diagnosticSummary missing fallback default port 19763:\n%s", summary)
	}
}

func TestReverseProxyUsesPublicAddress(t *testing.T) {
	nginx := reverseProxyNginx("19763", "https://Music.Example.com:8443/")
	for _, want := range []string{"listen 8443 ssl;", "server_name music.example.com;", "if ($host != music.example.com)", "proxy_pass http://127.0.0.1:19763;"} {
		if !strings.Contains(nginx, want) {
			t.Errorf("nginx template misses %q", want)
		}
	}
	if caddy := reverseProxyCaddy("19763", "https://Music.Example.com:8443"); !strings.Contains(caddy, "\nmusic.example.com:8443 {") {
		t.Error("caddy template ignores the public port")
	}
	if strings.Contains(nginx, "%!") {
		t.Error("format arguments")
	}
}

func TestDaemonEnvironmentHasNoServerSettings(t *testing.T) {
	got := daemonEnv([]string{"PATH=x", "CLOUDYD_ADMIN_LISTEN=0.0.0.0:19764", "cloudyd_base=y", "CLOUDY_SERVER_TEST=1"})
	if strings.Join(got, "|") != "PATH=x|CLOUDY_SERVER_TEST=1" {
		t.Fatal(got)
	}
}
