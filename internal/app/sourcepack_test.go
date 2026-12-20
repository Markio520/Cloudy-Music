package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// Subscription previews must not install until confirmed, leak to JSON or activate paused sources.
func TestSourcePackSubscription(t *testing.T) {
	a, tt, posts := sourceTester(t, "", 980, 700)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	finish := func() {
		t.Helper()
		if !a.sources.saving {
			t.Fatal("expected pending operation")
		}
		wait(t, posts, "package operation")()
		settle(tt)
		if a.sources.failed {
			t.Fatal(a.sources.message)
		}
	}
	action := func(label string) {
		t.Helper()
		ver := ""
		if len(a.sources.packs.entries) > 0 {
			ver = a.sources.packs.entries[0].Version
		}
		if err := tt.RightClick("Demo · " + ver); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		click(label)
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var payload atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(payload.Load().([]byte)) }))
	defer server.Close()
	src := customsource.SourceConfig{Name: "Demo", Type: "http", Endpoint: "https://library.example/resolve"}
	publish := func(version string) {
		m := sourcepack.Manifest{Format: 1, ID: "demo", Version: version, MinClient: "1.0.0", Origin: "https://library.example", Permissions: []string{"network"}, Source: src}
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := sourcepack.Sign(b, key)
		if err != nil {
			t.Fatal(err)
		}
		payload.Store(raw)
	}
	publish("1.0.0")
	click("+ 添加")
	click("导入文件或订阅链接…")
	click("订阅音源包")
	click("订阅地址")
	tt.Type(server.URL)
	click("预览")
	finish()
	saveFixFrame(t, tt, "pack-preview.png")
	if rows, err := a.sources.packStore().List(); err != nil || len(rows) != 0 {
		t.Fatal("preview installed package")
	}
	publish("1.1.0")
	click("已核对指纹，安装")
	finish()
	if len(a.sources.packs.entries) != 1 || a.sources.packs.entries[0].Version != "1.0.0" || a.pl.CustomSources.Load() != nil {
		t.Fatal("did not install disabled preview snapshot")
	}
	saveFixFrame(t, tt, "pack-installed.png")
	action("启用")
	finish()
	if a.pl.CustomSources.Load() == nil {
		t.Fatal("manager missing")
	}
	click("+ 添加")
	click("手动添加接口…")
	a.sources.draft = src
	a.saveSourceDraft()
	if !a.sources.failed || a.sources.saving {
		t.Fatal("duplicate manual source accepted")
	}
	click("取消")
	a.sources.failed = false
	a.saveSources(a.sources.copyConfig())
	finish()
	if cfg, err := readSources(a.sources.path); err != nil || len(cfg.Sources) != 0 {
		t.Fatal("package exported")
	}
	a.reloadSources()
	wait(t, posts, "reload")()
	settle(tt)
	if a.pl.CustomSources.Load() == nil {
		t.Fatal("reload lost enabled source")
	}
	action("检查更新…")
	finish()
	click("已核对指纹，更新")
	finish()
	if !a.sources.packs.entries[0].CanRollback || a.pl.CustomSources.Load() == nil {
		t.Fatal("upgrade lost state")
	}
	action("回滚到上一版")
	finish()
	if a.sources.packs.entries[0].Version != "1.0.0" {
		t.Fatal("rollback failed")
	}
	action("停用")
	finish()
	if a.pl.CustomSources.Load() != nil {
		t.Fatal("still active")
	}
	action("卸载…")
	if len(a.sources.packs.entries) != 1 {
		t.Fatal("removed before confirmation")
	}
	click("确认卸载")
	finish()
	if len(a.sources.packs.entries) != 0 {
		t.Fatal("uninstall failed")
	}
}
