package server_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func evalIntExpr(t *testing.T, expr ast.Expr) int64 {
	t.Helper()
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.INT {
			t.Fatalf("expected INT literal, got %v", e.Kind)
		}
		v, err := strconv.ParseInt(e.Value, 10, 64)
		if err != nil {
			t.Fatalf("parse int %q: %v", e.Value, err)
		}
		return v
	case *ast.BinaryExpr:
		if e.Op != token.SHL {
			t.Fatalf("unsupported binary op %v", e.Op)
		}
		left := evalIntExpr(t, e.X)
		right := evalIntExpr(t, e.Y)
		return left << uint(right)
	default:
		t.Fatalf("unsupported limit expression %T", expr)
		return 0
	}
}

func extractTunnelRoutes(t *testing.T) map[string]int64 {
	t.Helper()
	path := filepath.Join("..", "..", "internal", "privatecloud", "tunnel.go")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	routes := make(map[string]int64)
	ast.Inspect(file, func(n ast.Node) bool {
		sw, ok := n.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		for _, stmt := range sw.Body.List {
			cc, ok := stmt.(*ast.CaseClause)
			if !ok || len(cc.List) == 0 {
				continue
			}
			var limit int64
			for _, bodyStmt := range cc.Body {
				assign, ok := bodyStmt.(*ast.AssignStmt)
				if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
					continue
				}
				if ident, ok := assign.Lhs[0].(*ast.Ident); ok && ident.Name == "limit" {
					limit = evalIntExpr(t, assign.Rhs[0])
				}
			}
			for _, expr := range cc.List {
				lit, ok := expr.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				route, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote route %q: %v", lit.Value, err)
				}
				if strings.HasPrefix(route, "/v1/") {
					if limit <= 0 {
						t.Fatalf("route %q has invalid limit %d", route, limit)
					}
					routes[route] = limit
				}
			}
		}
		return true
	})
	if len(routes) != 14 {
		t.Fatalf("expected 14 /v1/* routes in tunnel.go, got %d: %v", len(routes), routes)
	}
	return routes
}

func extractServerV1Routes(t *testing.T) map[string]bool {
	t.Helper()
	path := filepath.Join("..", "..", "internal", "privatecloud", "server.go")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	routes := make(map[string]bool)
	var serveHTTP *ast.FuncDecl
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == "ServeHTTP" {
			serveHTTP = fn
			break
		}
	}
	if serveHTTP == nil {
		t.Fatalf("ServeHTTP not found in %s", path)
	}
	ast.Inspect(serveHTTP.Body, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err == nil && strings.HasPrefix(s, "/v1/") {
			routes[s] = true
		}
		return true
	})
	return routes
}

func assertNoForbiddenSubstrings(t *testing.T, name, content string) {
	t.Helper()
	for _, forbidden := range []string{"C:/certs/", "/healthz", "/admin", "/control"} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("%s must not contain %q", name, forbidden)
		}
	}
}

func assertRouteLimitsEqual(t *testing.T, name string, got, want map[string]int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s route count = %d, want %d\ngot:  %v\nwant: %v", name, len(got), len(want), got, want)
	}
	for route, wantLimit := range want {
		gotLimit, ok := got[route]
		if !ok {
			t.Fatalf("%s missing route %q", name, route)
		}
		if gotLimit != wantLimit {
			t.Fatalf("%s route %q limit = %d, want %d", name, route, gotLimit, wantLimit)
		}
	}
}

func parseNginxSize(t *testing.T, raw string) int64 {
	t.Helper()
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.HasSuffix(raw, "k"):
		n, err := strconv.ParseInt(strings.TrimSuffix(raw, "k"), 10, 64)
		if err != nil {
			t.Fatalf("parse nginx size %q: %v", raw, err)
		}
		return n << 10
	case strings.HasSuffix(raw, "m"):
		n, err := strconv.ParseInt(strings.TrimSuffix(raw, "m"), 10, 64)
		if err != nil {
			t.Fatalf("parse nginx size %q: %v", raw, err)
		}
		return n << 20
	default:
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			t.Fatalf("parse nginx size %q: %v", raw, err)
		}
		return n
	}
}

func TestReverseProxyConfigsConsistentWithPrivateCloud(t *testing.T) {
	wantLimits := extractTunnelRoutes(t)
	serverRoutes := extractServerV1Routes(t)
	if len(serverRoutes) != len(wantLimits) {
		t.Fatalf("server.go /v1/* route count = %d, tunnel.go = %d (server=%v, tunnel=%v)",
			len(serverRoutes), len(wantLimits), serverRoutes, wantLimits)
	}
	for route := range wantLimits {
		if !serverRoutes[route] {
			t.Fatalf("tunnel.go route %q not handled in server.go ServeHTTP", route)
		}
	}

	t.Run("Caddyfile.example", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("reverse-proxy", "Caddyfile.example"))
		if err != nil {
			t.Fatalf("read Caddyfile.example: %v", err)
		}
		text := string(raw)
		assertNoForbiddenSubstrings(t, "Caddyfile.example", text)

		// The only GET is the exact root, for the invitation explanation page.
		join := "@cloudy_join {\n        method GET\n        path /\n        expression `{http.request.uri} == \"/\"`\n    }"
		if !strings.Contains(strings.ReplaceAll(text, "\r\n", "\n"), join) || strings.Count(text, "method GET") != 1 {
			t.Fatal("Caddyfile.example must allow exactly GET /")
		}

		for _, required := range []string{
			"method POST",
			"header_up -X-Forwarded-Authorization",
			"header_up -X-Cloudy-Control-Token",
			"header_up -Cookie",
			`respond "Not Found" 404`,
		} {
			if !strings.Contains(text, required) {
				t.Fatalf("Caddyfile.example missing %q", required)
			}
		}

		// Parse named matchers: @name { ... path /v1/... ... }
		matcherRe := regexp.MustCompile(`(?ms)^\s*@([a-zA-Z0-9_]+)\s*\{\r?\n(.*?)\r?\n\s*\}`)
		pathRe := regexp.MustCompile(`(?m)^\s*path\s+(.+)$`)
		matcherRoutes := make(map[string][]string)
		for _, mm := range matcherRe.FindAllStringSubmatch(text, -1) {
			name, body := mm[1], mm[2]
			if name == "cloudy_join" {
				continue
			}
			if !strings.Contains(body, "method POST") {
				t.Fatalf("Caddyfile.example matcher @%s missing method POST", name)
			}
			if !strings.Contains(body, `!{http.request.uri}.contains("?")`) {
				t.Fatalf("Caddyfile.example matcher @%s missing query-string rejection", name)
			}
			pm := pathRe.FindStringSubmatch(body)
			if pm == nil {
				t.Fatalf("Caddyfile.example matcher @%s missing path directive", name)
			}
			matcherRoutes[name] = strings.Fields(pm[1])
		}

		// Parse handle @name blocks and their request_body max_size.
		handleRe := regexp.MustCompile(`(?s)handle\s+@([a-zA-Z0-9_]+)\s*\{\s*request_body\s*\{\s*max_size\s+([0-9]+)\s*\}`)
		gotLimits := make(map[string]int64)
		for _, hm := range handleRe.FindAllStringSubmatch(text, -1) {
			name := hm[1]
			maxSize, err := strconv.ParseInt(hm[2], 10, 64)
			if err != nil {
				t.Fatalf("parse max_size %q: %v", hm[2], err)
			}
			routes, ok := matcherRoutes[name]
			if !ok {
				t.Fatalf("Caddyfile.example handle @%s references unknown matcher", name)
			}
			for _, route := range routes {
				if prev, dup := gotLimits[route]; dup {
					t.Fatalf("Caddyfile.example duplicate route %q (prev=%d, cur=%d)", route, prev, maxSize)
				}
				gotLimits[route] = maxSize
			}
		}
		assertRouteLimitsEqual(t, "Caddyfile.example", gotLimits, wantLimits)
	})

	t.Run("nginx.conf.example", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("reverse-proxy", "nginx.conf.example"))
		if err != nil {
			t.Fatalf("read nginx.conf.example: %v", err)
		}
		text := string(raw)
		assertNoForbiddenSubstrings(t, "nginx.conf.example", text)

		if strings.Contains(text, "listen 443 ssl http2;") {
			t.Fatalf("nginx.conf.example must use `http2 on;` instead of deprecated `listen 443 ssl http2;`")
		}
		for _, required := range []string{
			"http2 on;",
			"proxy_pass_request_headers off;",
			"proxy_set_header X-Forwarded-For $remote_addr;",
			`proxy_set_header X-Cloudy-Control-Token "";`,
			`proxy_set_header Cookie "";`,
			"location / { return 404; }",
			"location = / {",
			`if ($cloudy_request !~ "^(POST /v1/.*|GET /)$") { return 405; }`,
		} {
			if !strings.Contains(text, required) {
				t.Fatalf("nginx.conf.example missing %q", required)
			}
		}

		guardRe := regexp.MustCompile(`if \(\$request_uri !~ "\^\(/\|/v1/\(([^)]+)\)\)\$"\)`)
		gm := guardRe.FindStringSubmatch(text)
		if gm == nil {
			t.Fatalf("nginx.conf.example missing $request_uri guard")
		}
		guardRoutes := make(map[string]bool)
		for _, seg := range strings.Split(gm[1], "|") {
			guardRoutes["/v1/"+seg] = true
		}
		if len(guardRoutes) != len(wantLimits) {
			t.Fatalf("nginx.conf.example guard route count = %d, want %d: %v", len(guardRoutes), len(wantLimits), guardRoutes)
		}
		for route := range wantLimits {
			if !guardRoutes[route] {
				t.Fatalf("nginx.conf.example guard missing route %q", route)
			}
		}

		serverDefaultRe := regexp.MustCompile(`(?m)^    client_max_body_size\s+([0-9]+[km]);`)
		dm := serverDefaultRe.FindStringSubmatch(text)
		if dm == nil {
			t.Fatalf("nginx.conf.example missing server-level client_max_body_size")
		}
		defaultLimit := parseNginxSize(t, dm[1])

		locBlockRe := regexp.MustCompile(`(?s)location\s+(?:~\s+\^/v1/\(([^)]+)\)\$|=\s+(/v1/[^\s{]+))\s*\{([^}]*)\}`)
		sizeRe := regexp.MustCompile(`client_max_body_size\s+([0-9]+[km]);`)
		gotLimits := make(map[string]int64)
		for _, lm := range locBlockRe.FindAllStringSubmatch(text, -1) {
			limit := defaultLimit
			if sm := sizeRe.FindStringSubmatch(lm[3]); sm != nil {
				limit = parseNginxSize(t, sm[1])
			}
			if lm[1] != "" {
				for _, seg := range strings.Split(lm[1], "|") {
					route := "/v1/" + seg
					if prev, dup := gotLimits[route]; dup {
						t.Fatalf("nginx.conf.example duplicate location for %q (prev=%d, cur=%d)", route, prev, limit)
					}
					gotLimits[route] = limit
				}
			} else if lm[2] != "" {
				route := lm[2]
				if prev, dup := gotLimits[route]; dup {
					t.Fatalf("nginx.conf.example duplicate location for %q (prev=%d, cur=%d)", route, prev, limit)
				}
				gotLimits[route] = limit
			}
		}
		assertRouteLimitsEqual(t, "nginx.conf.example", gotLimits, wantLimits)
	})

	t.Run("rehearsal/proxy.py", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("rehearsal", "proxy.py"))
		if err != nil {
			t.Fatalf("read rehearsal/proxy.py: %v", err)
		}
		text := string(raw)
		assertNoForbiddenSubstrings(t, "rehearsal/proxy.py", text)

		dictRe := regexp.MustCompile(`(?s)limits\s*=\s*\{"/v1/"\s*\+\s*k:\s*n\s+for\s+k,\s*n\s+in\s*\{([^}]*)\}\.items\(\)\}`)
		dm := dictRe.FindStringSubmatch(text)
		if dm == nil {
			t.Fatalf("rehearsal/proxy.py missing limits dictionary")
		}
		entryRe := regexp.MustCompile(`"([a-z0-9-]+)"\s*:\s*([0-9]+(?:\s*<<\s*[0-9]+)?)`)
		gotLimits := make(map[string]int64)
		for _, em := range entryRe.FindAllStringSubmatch(dm[1], -1) {
			route := "/v1/" + em[1]
			valStr := strings.TrimSpace(em[2])
			var val int64
			if strings.Contains(valStr, "<<") {
				parts := strings.Split(valStr, "<<")
				left, err1 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
				right, err2 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
				if err1 != nil || err2 != nil {
					t.Fatalf("parse shift expr %q in proxy.py", valStr)
				}
				val = left << uint(right)
			} else {
				var err error
				val, err = strconv.ParseInt(valStr, 10, 64)
				if err != nil {
					t.Fatalf("parse int %q in proxy.py: %v", valStr, err)
				}
			}
			if prev, dup := gotLimits[route]; dup {
				t.Fatalf("rehearsal/proxy.py duplicate route %q (prev=%d, cur=%d)", route, prev, val)
			}
			gotLimits[route] = val
		}
		assertRouteLimitsEqual(t, "rehearsal/proxy.py", gotLimits, wantLimits)
	})
}
