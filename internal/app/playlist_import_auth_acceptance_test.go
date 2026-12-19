package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

func playlistImportFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

func playlistImportWaitBridge(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Get("http://" + addr + "/bridge-info")
		if err == nil {
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode == 200 {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("bridge at %s did not answer", addr)
}

// TestPlaylistImportAuthAcceptance 走“打包桥接 + 桌面端读取路径”的授权夹具：
// 设备端 -playlist-auth-file → 分页 → 部分结果 → 失效 → 撤销（needs_auth）→
// 重新配置 → 文件回退。夹具是本地回环授权端点（-playlist-allow-loopback-http
// 只在夹具用）；真实平台读取仍保持 needs_auth，未伪称已读。
func TestPlaylistImportAuthAcceptance(t *testing.T) {
	exe := os.Getenv("CLOUDY_BRIDGE_EXE")
	if exe == "" {
		t.Skip("set CLOUDY_BRIDGE_EXE to the packaged cloudy-sources-bridge.exe")
	}
	sampleDir := os.Getenv("CLOUDY_BRIDGE_SAMPLE_DIR")
	if sampleDir == "" {
		sampleDir = t.TempDir()
	}
	var tokenSeen int
	fx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/playlist" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("token") == "fixture-token" {
			tokenSeen++
		}
		id := r.URL.Query().Get("id")
		cur := r.URL.Query().Get("cursor")
		write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch id {
		case "plpage":
			if cur == "" {
				write(map[string]any{"title": "分页歌单", "total": 4, "nextCursor": "p2",
					"entries": []map[string]any{
						{"title": "第一首", "artists": []string{"甲"}, "album": "专辑", "durationMs": 1000, "sourceKey": "k1"},
						{"title": "第二首", "artists": []string{"乙"}, "album": "专辑", "durationMs": 2000, "sourceKey": "k2"},
					}})
			} else {
				write(map[string]any{"title": "分页歌单", "total": 4,
					"entries": []map[string]any{
						{"title": "第三首", "artists": []string{"丙"}, "album": "专辑", "durationMs": 3000, "sourceKey": "k3"},
						{"title": "第四首", "artists": []string{"丁"}, "album": "专辑", "durationMs": 4000, "sourceKey": "k4"},
					}})
			}
		case "plpart":
			write(map[string]any{"title": "部分歌单", "total": 10, "truncated": true,
				"limit": "来源只给前 2 条", "entries": []map[string]any{
					{"title": "部分一", "artists": []string{"甲"}, "durationMs": 1000, "sourceKey": "p1"},
					{"title": "部分二", "artists": []string{"乙"}, "durationMs": 2000, "sourceKey": "p2"},
				}})
		case "plexp":
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(`{"status":"expired"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fx.Close()

	port := playlistImportFreePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	authFile := filepath.Join(t.TempDir(), "playlist-auth.json")
	if err := os.WriteFile(authFile, []byte(fmt.Sprintf(`{"netease":{"endpoint":%q,"parameters":{"token":"fixture-token"}}}`,
		fx.URL+"/playlist")), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-listen", addr, "-sample-dir", sampleDir,
		"-playlist-auth-file", authFile, "-playlist-allow-loopback-http")
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	playlistImportWaitBridge(t, addr)

	a := newTestApp()
	a.sources.config.Sources = []customsource.SourceConfig{{Name: "bridge-fixture", Enabled: true, Endpoint: "http://" + addr + "/resolve"}}
	a.openPlaylistImport()
	link := func(id string) string { return "https://music.163.com/playlist?id=" + id }

	// 分页：两页读齐 4 条。
	a.playlistImport.text = link("plpage")
	if !a.playlistImportPrepare() {
		t.Fatalf("paged link read: %s", a.playlistImport.previewErr)
	}
	p := a.playlistImport.preview
	if p.Count() != 4 || p.Total != 4 || p.Entries[3].Title != "第四首" || p.Entries[3].SourceID != "netease" {
		t.Fatalf("paged preview: count=%d total=%d entries=%+v", p.Count(), p.Total, p.Entries)
	}
	if tokenSeen == 0 {
		t.Fatal("auth parameter was not passed to the authorized endpoint fixture")
	}
	t.Logf("paged: count=%d entries=%v", p.Count(), p.Entries)

	// 部分结果：不能当完整。
	a.playlistImport.text = link("plpart")
	if !a.playlistImportPrepare() {
		t.Fatalf("partial link read: %s", a.playlistImport.previewErr)
	}
	pp := a.playlistImport.preview
	if !pp.Partial || pp.Count() != 2 || pp.LimitNote == "" {
		t.Fatalf("partial preview: partial=%v count=%d limit=%q", pp.Partial, pp.Count(), pp.LimitNote)
	}
	t.Logf("partial: count=%d limit=%q", pp.Count(), pp.LimitNote)

	// 失效：expired 状态 → 可读错误。
	a.playlistImport.text = link("plexp")
	if a.playlistImportPrepare() {
		t.Fatal("expired link was accepted")
	}
	if !strings.Contains(a.playlistImport.previewErr, "失效") {
		t.Fatalf("expired error: %q", a.playlistImport.previewErr)
	}
	t.Logf("expired: %s", a.playlistImport.previewErr)

	// 撤销：POST /playlist/auth/revoke → 再读 needs_auth（且上游不再收到请求）。
	before := tokenSeen
	body := strings.NewReader(`{"platform":"netease"}`)
	res, err := http.Post("http://"+addr+"/playlist/auth/revoke", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	rb, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(rb), `"revoked"`) {
		t.Fatalf("revoke: %d %s", res.StatusCode, rb)
	}
	a.playlistImport.text = link("plpage")
	if a.playlistImportPrepare() {
		t.Fatal("link read after revoke succeeded")
	}
	if !strings.Contains(a.playlistImport.previewErr, "needs_auth") || !strings.Contains(a.playlistImport.previewErr, "CSV/M3U8") {
		t.Fatalf("needs_auth message: %q", a.playlistImport.previewErr)
	}
	if tokenSeen != before {
		t.Fatalf("revoked platform still called upstream: %d -> %d", before, tokenSeen)
	}
	t.Logf("revoked: %s", a.playlistImport.previewErr)

	// 文件回退：没有授权也能完全离线导入 CSV。
	a.playlistImport.text = "歌名,歌手,专辑,时长\n文件一,歌手甲,专辑,180000\n文件二,歌手乙,专辑,200000\n"
	if !a.playlistImportPrepare() || a.playlistImport.preview.Count() != 2 {
		t.Fatalf("csv file fallback: %s", a.playlistImport.previewErr)
	}
	if a.playlistImport.preview.Format != "csv" || a.playlistImport.preview.Partial {
		t.Fatalf("csv preview: %+v", a.playlistImport.preview)
	}
	t.Logf("file fallback: count=%d format=%s", a.playlistImport.preview.Count(), a.playlistImport.preview.Format)

	// 重新配置：POST /playlist/auth → 再读恢复；status 不含令牌值。
	setBody, _ := json.Marshal(map[string]any{"platform": "netease", "endpoint": fx.URL + "/playlist", "parameters": map[string]string{"token": "fixture-token"}})
	res2, err := http.Post("http://"+addr+"/playlist/auth", "application/json", strings.NewReader(string(setBody)))
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res2.Body)
	res2.Body.Close()
	if res2.StatusCode != 200 {
		t.Fatalf("auth set: %d", res2.StatusCode)
	}
	a.playlistImport.text = link("plpage")
	if !a.playlistImportPrepare() || a.playlistImport.preview.Count() != 4 {
		t.Fatalf("read after auth set: %s", a.playlistImport.previewErr)
	}
	for _, path := range []string{"/playlist/auth/status", "/playlist/platforms", "/bridge-info"} {
		r0, err := http.Get("http://" + addr + path)
		if err != nil {
			t.Fatal(err)
		}
		b0, _ := io.ReadAll(r0.Body)
		r0.Body.Close()
		if strings.Contains(string(b0), "fixture-token") {
			t.Fatalf("%s leaks the token", path)
		}
	}
	// cleanup: close dialog state
	a.playlistImportClose()
	_ = context.Background()
}
