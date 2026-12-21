package app

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestSourcePackPresentation(t *testing.T) {
	a, tt, _ := sourceTester(t, "", 1060, 1010)
	tt.SetScale(1.5)
	for i, id := range []string{"cloudy-authorized-public", "cloudy-lx", "cloudy-sample-studio"} {
		p := sourcepack.Preview{Manifest: sourcepack.Manifest{ID: id, Format: 2, Version: []string{"1.0.0", "1.0.0", "1.1.0"}[i]}, Fingerprint: strings.Repeat("a1b2c3d4", 8)}
		for j := 0; j < []int{7, 10, 3}[i]; j++ {
			p.Sources = append(p.Sources, sourcepack.Child{ID: fmt.Sprintf("sample-%d", j+1), Origin: "http://127.0.0.1:18100", Source: customsource.SourceConfig{Name: []string{"自制示例曲库（无损）", "自制示例曲库（有损）", "自制示例曲库（字段映射）"}[j%3], Enabled: j < []int{1, 6, 0}[i]}, Permissions: []string{"network", "search", "resolve", "check", "lyrics", "cover", "download"}, Codecs: []string{"FLAC", "WAV"}})
		}
		a.sources.packs.entries = append(a.sources.packs.entries, sourcepack.Entry{Preview: p, Enabled: i != 2})
	}
	a.settings.BridgePath = "C:/example/1.4.0/cloudy-sources-bridge.exe"
	a.settings.BridgeSHA256 = strings.Repeat("a", 64)
	a.settings.BridgeAutoStart = true
	a.bridge.status = bridgeRunningManaged
	a.bridge.version = "1.4.0"
	settle(tt)
	saveFixFrame(t, tt, "polish-sources.png")
	if err := tt.RightClick("cloudy-lx · 1.0.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	saveFixFrame(t, tt, "polish-menu.png")
	var prev float32
	for i, name := range []string{"查看子源（10）", "查看权限…", "停用", "卸载…"} {
		r, ok := tt.Find(name)
		wantGap := float64(menuRowHeight)
		if name == "卸载…" {
			wantGap += float64(menuLineHeight)
		}
		if !ok || i > 0 && math.Abs(float64(r.Y-prev)-wantGap) > 1 {
			t.Fatalf("menu spacing %s: %v after %v (want gap %.1f)", name, r, prev, wantGap)
		}
		prev = r.Y
	}
	if err := tt.Click("卸载…"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("确认卸载") || tt.HasText("SHA-256") || tt.HasText("sample-1") {
		t.Fatal(tt.Texts())
	}
	saveFixFrame(t, tt, "polish-remove.png")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	a.sources.openPack("details", a.sources.packs.entries[2].Preview)
	settle(tt)
	saveFixFrame(t, tt, "polish-permissions.png")
	if err := tt.Click("关闭详情"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("cloudy-sample-studio · 1.1.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("自制示例曲库（无损）") {
		t.Fatal(tt.Texts())
	}
	saveFixFrame(t, tt, "polish-expanded.png")
	if err := tt.Click("cloudy-sample-studio · 1.1.0"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.SetDark(true)
	if err := tt.Click("配置与维护"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("桥接程序") || tt.HasText("发布者公钥") {
		t.Fatal("bridge details exposed under general maintenance")
	}
	saveFixFrame(t, tt, "polish-maintenance.png")
	if err := tt.Click("配置与维护"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("本机辅助程序"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Wheel(650, 540, 0, 900)
	settle(tt)
	if tt.HasText("未通过私人云安装") || tt.HasText("发布者公钥") || tt.HasText("请先在") || tt.HasText(a.settings.BridgeSHA256) {
		t.Fatal("irrelevant bridge details")
	}
	saveFixFrame(t, tt, "polish-bridge.png")
	if err := tt.Click("程序与授权详情"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("已授权程序指纹") || !tt.HasText(strings.Repeat("a", 32)+"\n"+strings.Repeat("a", 32)) {
		t.Fatal("full authorized fingerprint not available")
	}
}
