package app

import (
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

const lxFixture = `/**
 * @name 自制示例
 * @cloudy-origin https://music.example
 */
const { EVENT_NAMES, on, send } = lx;
on(EVENT_NAMES.request, async () => []);
send(EVENT_NAMES.inited, {status:true, sources:{demo:{name:'Demo',type:'music',actions:['search','musicUrl'],qualitys:['flac']}}});`

func TestLXImportMetadata(t *testing.T) {
	parsed, err := readLXImport(strings.NewReader(lxFixture))
	if err != nil || parsed.spec.Name != "自制示例" || parsed.spec.Endpoint != "https://music.example" || !parsed.fixedOrigin || parsed.spec.Enabled || parsed.digest != fmt.Sprintf("%x", sha256.Sum256([]byte(lxFixture))) {
		t.Fatal("wrong metadata")
	}
	bare, err := readLXImport(strings.NewReader("const a=1;\n// @cloudy-origin https://example.invalid"))
	if err != nil || bare.fixedOrigin || bare.spec.Endpoint != "" {
		t.Fatal("derived permissions from script body")
	}
	for _, bad := range []string{"", string([]byte{0xff}), "\x00", strings.Repeat("a", lxScriptBytes+1), "// @cloudy-origin https://u:p@host", "// @cloudy-origin https://host/path", "// @cloudy-origin https://one\n// @cloudy-origin https://two"} {
		if _, err := readLXImport(strings.NewReader(bad)); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
	for _, bad := range []string{`{"type":"lx","script":"hello"}`, `[{"type":"http","script":"hello"}]`, `{"version":1,"sources":[{"type":"lx"}]}`} {
		if _, err := parseImportedSources([]byte(bad)); err == nil {
			t.Fatal("script via JSON")
		}
	}
	cfg := customsource.Config{Sources: []customsource.SourceConfig{{Type: "lx", Script: "secret"}, {Type: "http"}}}
	s := sourceSettings{config: cfg}
	if len(s.importCandidates([]customsource.SourceConfig{parsed.spec})) != 0 {
		t.Fatal("manual import accepted script")
	}
	if exported := s.exportConfig(); len(exported.Sources) != 1 || exported.Sources[0].Type != "http" || cfg.Sources[0].Script != "secret" {
		t.Fatal("export leaked or mutated script")
	}
}

func TestLXImportCannotHideInPack(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	const src = `{"type":"http","name":"Studio","endpoint":"https://studio.example/resolve","script":"local-only"}`
	for _, manifest := range []string{
		`{"format":1,"id":"studio","version":"1.0.0","minClient":"1.0.0","origin":"https://studio.example","permissions":["network"],"source":` + src + `}`,
		`{"format":2,"id":"studio","version":"1.0.0","minClient":"1.0.0","sources":[{"id":"demo","origin":"https://studio.example","permissions":["network","resolve"],"codecs":["WAV"],"source":` + src + `}]}`,
	} {
		if _, err := sourcepack.Sign([]byte(strings.ReplaceAll(manifest, `,"script":"local-only"`, "")), key); err != nil {
			t.Fatal("invalid control fixture", err)
		}
		if _, err := sourcepack.Sign([]byte(manifest), key); err == nil {
			t.Fatal("script in a signed declaration")
		}
	}
}

func TestLXImportTLS(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/", 302)
			return
		}
		if r.URL.Path == "/large" {
			fmt.Fprint(w, strings.Repeat("A", lxScriptBytes+1))
			return
		}
		fmt.Fprint(w, lxFixture)
	}))
	defer srv.Close()
	for _, url := range []string{srv.URL, "https://10.0.0.1/s.js", "https://127.0.0.1:8080/a.js", "https://[::1]:8080"} {
		if _, err := fetchLXImport(t.Context(), url, nil); err == nil || !strings.Contains(err.Error(), "公网") {
			t.Fatal("non-public HTTPS download accepted")
		}
	}
	for _, address := range []string{"http://example.invalid", srv.URL + "?token=no", srv.URL + "/redirect", srv.URL + "/large"} {
		if _, err := fetchLXImport(t.Context(), address, srv.Client().Transport); err == nil {
			t.Fatal("unsafe fetch")
		}
	}
	r, err := fetchLXImport(t.Context(), srv.URL, srv.Client().Transport)
	if err != nil || r.spec.Endpoint != "https://music.example" || r.spec.Script != lxFixture || hits.Load() != 3 {
		t.Fatal("unexpected download")
	}
}

func TestLXImportReview(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("LX integration requires Windows x64")
	}
	a, tt, posts := sourceTester(t, "", 880, 610)
	path := filepath.Join(t.TempDir(), "我的 音源.JS")
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(script), 0600); err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	finish := func() { t.Helper(); wait(t, posts, "script operation")(); settle(tt) }
	saveFixFrame(t, tt, "lx-sources.png")
	click("+ 添加")
	click("导入文件或订阅链接…")
	click("LX 脚本链接")
	click("脚本下载地址")
	tt.Type("http://example.invalid")
	click("预览")
	finish()
	if !a.sources.failed {
		t.Fatal("unsafe link accepted")
	}
	click("取消")
	// A configuration file cannot enter the separate script review path.
	disguised := filepath.Join(t.TempDir(), "script.json")
	if err := os.WriteFile(disguised, []byte(`{"version":1,"enabled":true,"sources":[{"type":"lx","name":"hidden","enabled":true,"script":"local-only","endpoint":"https://music.example"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.dropSource(disguised)
	finish()
	if a.sources.open || len(a.sources.config.Sources) != 0 || a.pl.CustomSources.Load() != nil {
		t.Fatal("JSON drop bypassed permission review")
	}
	write(lxFixture)
	a.dropSource(path)
	finish()
	if !a.sources.open || a.sources.packs.dialog.mode != "lx-review" || len(a.sources.config.Sources) != 0 {
		t.Fatal("missing preview")
	}
	saveFixFrame(t, tt, "lx-script-review.png")
	click("取消")
	if len(a.sources.config.Sources) != 0 {
		t.Fatal("cancel saved script")
	}
	script := strings.ReplaceAll(lxFixture, " * @cloudy-origin https://music.example", "")
	write(script)
	a.dropSource(path)
	finish()
	click("确认导入")
	if !a.sources.failed || !a.sources.open {
		t.Fatal("accepted without origin")
	}
	click("脚本许可地址")
	tt.Type("https://music.example")
	saveFixFrame(t, tt, "lx-script-origin.png")
	write("changed")
	click("确认导入")
	if !a.sources.saving {
		t.Fatal(a.sources.message)
	}
	finish()
	cfg, err := readSources(a.sources.path)
	if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0].Enabled || cfg.Sources[0].Script != script || a.pl.CustomSources.Load() != nil {
		t.Fatal("expected disabled reviewed bytes")
	}

	if err := tt.RightClick("1. 自制示例 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("查看脚本权限…")
	if !a.sources.packs.dialog.lx.fixedOrigin {
		t.Fatal("permission can be changed after installation")
	}
	saveFixFrame(t, tt, "lx-script-installed.png")
	click("关闭详情")
	if err := tt.RightClick("1. 自制示例 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("启用")
	finish()
	if !a.sources.config.Sources[0].Enabled || a.pl.CustomSources.Load() == nil {
		t.Fatal("not enabled")
	}
	// Simulate a clean app loading only its persisted config. No draft or
	// manager from the first instance is reused.
	restart := func(enabled bool) {
		t.Helper()
		fresh := customSourceApp(t, "")
		fresh.sources.path = a.sources.path
		fresh.sources.post = func(fn func()) { posts <- fn }
		fresh.reloadSources()
		wait(t, posts, "fresh player reload")()
		if fresh.sources.invalid || len(fresh.sources.config.Sources) != 1 {
			t.Fatal("failed restart")
		}
		src := fresh.sources.config.Sources[0]
		if src.Type != "lx" || src.Enabled != enabled || src.Endpoint != "https://music.example" || src.Script != script || (fresh.pl.CustomSources.Load() != nil) != enabled {
			t.Fatal("lost script permission or enablement")
		}
	}
	restart(true)
	if err := tt.RightClick("1. 自制示例 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("停用")
	finish()
	if a.sources.config.Sources[0].Enabled || a.pl.CustomSources.Load() != nil {
		t.Fatal("not disabled")
	}
	restart(false)
	if err := tt.RightClick("1. 自制示例 · LX"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("删除音源…")
	click("确认删除")
	finish()
	if len(a.sources.config.Sources) != 0 {
		t.Fatal("script not removed")
	}
}

func TestLXRejectWebPage(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "login required")
	}))
	defer srv.Close()
	if _, err := fetchLXImport(t.Context(), srv.URL, srv.Client().Transport); err == nil {
		t.Error("accepted HTML response")
	}
	for _, body := range []string{"<html>login</html>", "\ufeff  <!DoCtYpE html>", "// @name fake\n<body>failed", "/* name */ <html>error"} {
		if _, err := readLXImport(strings.NewReader(body)); err == nil {
			t.Errorf("accepted markup: %q", body)
		}
	}
	if _, err := readLXImport(strings.NewReader("const example = '<html>';")); err != nil {
		t.Fatal(err)
	}
}

func TestLXEnableRequiresInitialization(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires LX host")
	}
	for _, script := range []string{"throw Error('sensitive')", "const x=1;"} {
		a, _, posts := sourceTester(t, "", 880, 610)
		s := &a.sources
		s.config.Sources = []customsource.SourceConfig{{Type: "lx", Name: "Test", Script: script, Endpoint: "https://music.example"}}
		if err := writeSources(s.path, s.config); err != nil {
			t.Fatal(err)
		}
		a.setSourceEnabled(0, true)
		wait(t, posts, "failed script activation")()
		disk, err := readSources(s.path)
		if err != nil || len(disk.Sources) != 1 || disk.Sources[0].Enabled || s.config.Sources[0].Enabled || a.pl.CustomSources.Load() != nil || s.saving {
			t.Error("invalid script published or saved")
		}
		if !strings.Contains(s.status[0], "初始化失败") || strings.Contains(s.status[0], "sensitive") {
			t.Errorf("bad status %q", s.status[0])
		}
	}
}
