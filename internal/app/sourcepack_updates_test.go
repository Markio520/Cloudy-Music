package app

import (
	"crypto/ed25519"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// A delayed auto check must not interleave with manual checks, bypass review, or revive an uninstalled pack.
func TestSourcePackAuto(t *testing.T) {
	a, tt, posts := sourceTester(t, "", 1100, 880)
	s := &a.sources
	defer s.packs.stop()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	post := func() { t.Helper(); wait(t, posts, "update")(); settle(tt) }
	var calls atomic.Int32
	var body atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			w.WriteHeader(204)
			return
		}
		calls.Add(1)
		if b := body.Load().([]byte); len(b) > 0 {
			w.Write(b)
		} else {
			w.WriteHeader(503)
		}
	}))
	defer server.Close()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	publish := func(version, extra string) {
		raw, err := sourcepack.Sign([]byte(fmt.Sprintf(`{"format":2,"id":"test","version":"%s","minClient":"1.0.0","sources":[{"id":"a","origin":"%s","permissions":["network","search","resolve","check"%s],"codecs":["WAV"],"source":{"name":"较长的音源显示名称用于核对在窄窗口下仍然可以管理","type":"http","endpoint":"%s/a"}},{"id":"b","origin":"%s","permissions":["network","resolve"],"codecs":["FLAC"],"source":{"name":"第二曲库","type":"http","endpoint":"%s/b"}}]}`, version, server.URL, extra, server.URL, server.URL, server.URL)), key)
		if err != nil {
			t.Fatal(err)
		}
		body.Store(raw)
	}
	publish("1.0.0", "")
	click("+ 添加")
	click("导入文件或订阅链接…")
	click("订阅音源包")
	click("订阅地址")
	tt.Type(server.URL)
	click("预览")
	post()
	click("已核对指纹，安装")
	post()
	saveFixFrame(t, tt, "pack-v2-light.png")
	if err := tt.RightClick("test · 1.0.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("查看子源（2）")
	click("管理子源 test.a")
	click("启用子源")
	post()
	manager := a.pl.CustomSources.Load()
	if manager == nil || len(s.runtimeConfig().Sources) != 1 {
		t.Fatal("bad child selection")
	}
	// Move back from the enable action to the child row before reopening its menu.
	r, ok := tt.Find("管理子源 test.a")
	if !ok {
		t.Fatal("missing child after enable")
	}
	tt.Move(r.X+60, r.Y+r.H/2)
	settle(tt)
	if err := tt.RightClick("管理子源 test.a"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("测试连接")
	post()
	now := time.Unix(s.packs.entries[0].LastSuccess, 0).Add(48 * time.Hour)
	a.checkDuePacks(now)
	if s.packs.timer != nil || calls.Load() != 1 {
		t.Fatal("implicit auto check")
	}
	click("自动检查 test")
	post()
	if !s.packs.entries[0].Auto || manager != a.pl.CustomSources.Load() {
		t.Fatal("auto switch disturbed playback")
	}
	body.Store([]byte{})
	a.checkDuePacks(now)
	a.checkDuePacks(now)
	a.previewPack(false, server.URL, "test")
	post()
	check := s.packs.checks["test"]
	if check.failures != 1 || calls.Load() != 2 || s.saving {
		t.Fatal("single flight failed")
	}
	a.checkDuePacks(now.Add(14 * time.Minute))
	if check.cancel != nil {
		t.Fatal("backoff ignored")
	}
	publish("1.0.0", "")
	a.checkDuePacks(now.Add(16 * time.Minute))
	post()
	post()
	if manager != a.pl.CustomSources.Load() {
		t.Fatal("same-version check rebuilt playback")
	}
	publish("1.1.0", `,"lyrics"`)
	a.checkDuePacks(now)
	post()
	if check.pending.ID == "" || s.packs.entries[0].Version != "1.0.0" {
		t.Fatal("permission expansion not paused")
	}
	tt.SetDark(true)
	settle(tt)
	if err := tt.RightClick("test · 1.0.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("审核更新…")
	saveFixFrame(t, tt, "pack-v2-review-dark.png")
	click("拒绝更新")
	if s.packs.entries[0].Version != "1.0.0" || check.pending.ID != "" {
		t.Fatal("rejection failed")
	}
	if err := tt.RightClick("test · 1.0.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("检查更新…")
	post()
	click("同意权限并更新")
	post()
	if s.packs.entries[0].Version != "1.1.0" || !s.packs.entries[0].Auto {
		t.Fatal("approval failed")
	}
	publish("1.2.0", `,"lyrics"`)
	a.checkDuePacks(now)
	late := wait(t, posts, "paused reply")
	if err := tt.RightClick("test · 1.1.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	click("卸载…")
	click("确认卸载")
	post()
	late()
	if len(s.packs.entries) != 0 || s.saving || s.packs.timer != nil {
		t.Fatal("uninstalled pack resurrected")
	}
}
