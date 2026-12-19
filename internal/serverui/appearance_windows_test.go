package serverui

import (
	"crypto/sha256"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDeploymentManifest(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	var list strings.Builder
	for _, f := range []string{"Cloudy Server.exe", "cloudyd.exe", "cloudyd-ctl.exe", "README.txt", "LICENSE"} {
		write(f, f)
		fmt.Fprintf(&list, "%X  %s\r\n", sha256.Sum256([]byte(f)), f)
	}
	for _, bad := range []string{"", list.String() + list.String(), strings.ReplaceAll(list.String(), "README.txt", "../README.txt")} {
		write("SHA256SUMS.txt", bad)
		if verifyDeployment(dir) == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
	write("SHA256SUMS.txt", list.String())
	if e := verifyDeployment(dir); e != nil {
		t.Fatal(e)
	}
	write("cloudyd.exe", "changed")
	if verifyDeployment(dir) == nil {
		t.Fatal("changed file accepted")
	}
	if root := os.Getenv("CLOUDY_SERVER_TEST_DEPLOYMENT"); root != "" {
		if e := verifyDeployment(root); e != nil {
			t.Fatal(e)
		}
	}
}

func TestServerAppearanceAndHelp(t *testing.T) {
	w := &window{appearancePath: filepath.Join(t.TempDir(), "本机", "appearance.json"), dir: "D:\\数据 " + strings.Repeat("隔离样本", 18), page: 4, settings: settings{Port: "19763"}}
	tt := ui.NewTester(w.view, 680, 680)
	click := func(label string) {
		t.Helper()
		if e := tt.Click(label); e != nil {
			t.Fatal(label, e, tt.Texts())
		}
		tt.Advance(500 * time.Millisecond)
	}
	capture := func(name string) {
		t.Helper()
		if root := os.Getenv("CLOUDY_SERVER_SHOTS"); root != "" {
			f, e := os.Create(filepath.Join(root, "server-"+name+".png"))
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, tt.Image()); e != nil {
				t.Fatal(e)
			}
			f.Close()
		}
	}
	click("深色")
	if w.Theme != 2 || readAppearance(w.appearancePath) != w.appearance {
		t.Fatal("theme not persisted", w.appearance, readAppearance(w.appearancePath))
	}
	click("完整")
	click("玻璃效果")
	if w.Motion != 2 || !w.Glass || readAppearance(w.appearancePath) != w.appearance {
		t.Fatal("glass or motion not persisted", w.appearance)
	}
	capture("glass-dark")
	click("部署帮助")
	if !w.help || !tt.HasText("离线部署 Cloudy Server") {
		t.Fatal("missing help", tt.Texts())
	}
	capture("help-dark")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(500 * time.Millisecond)
	if w.help {
		t.Fatal("escape did not exit help")
	}
	click("浅色")
	click("精简")
	tt.SetSize(510, 450)
	tt.SetScale(2)
	capture("glass-light-2x")
	click("部署帮助")
	capture("help-light-2x")
	click("返回")
	click("关闭")
	click("玻璃效果")
	if w.Motion != 0 || w.Glass || w.Theme != 1 || readAppearance(w.appearancePath) != w.appearance {
		t.Fatal("failed to switch effects off")
	}
	if tt.FramePending() {
		t.Fatal("idle view still requesting frames")
	}
}

func TestRemoteSettingsValidation(t *testing.T) {
	for _, raw := range []string{"https://cloud.example", "https://music.example:443/", "https://192.168.1.10:8443", "https://[fd00::1]:8443", ""} {
		if _, e := remoteBase(raw); e != nil {
			t.Errorf("%q: %v", raw, e)
		}
	}
	for _, raw := range []string{"http://cloud.example", "https://user@cloud.example", "https://cloud.example/management", "https://cloud.example/?", "https://cloud.example/#", "https://cloud.example:", "https://cloud.example:0", "https://cloud.example:70000", "https://127.0.0.1", "https://[::1]", "https://[::]", "https://localhost", "https://cloud.example/%2F", "https://foo..example", "https://-a", "https://example\\foo"} {
		if _, e := (settings{Port: "19763", Base: raw}).arguments("tmp", ""); e == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
