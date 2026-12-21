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
	w := &window{appearancePath: filepath.Join(t.TempDir(), "本机", "appearance.json"), dir: "D:\\数据 " + strings.Repeat("隔离样本", 18), page: pageSettings, settings: settings{Port: "19763"}}
	tt := ui.NewTester(w.view, 880, 620)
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
	click("外网与部署")
	if w.activePage() != pageHelp || w.hasReturn || tt.HasText("返回") || !tt.HasText("离线部署 Cloudy Server") {
		t.Fatal("top-level pageHelp should not show back button", w.activePage(), w.hasReturn, tt.Texts())
	}
	capture("help-dark")
	if tt.HasText("复制配置") || tt.HasText("跨设备访问") {
		t.Fatal("deployment details should start collapsed")
	}
	click("配置模板")
	if !tt.HasText("复制配置") || !tt.HasText("19764") {
		t.Fatal("missing proxy actions or warning")
	}
	click("Nginx")
	if w.proxyTab != 1 || !tt.HasText("proxy_pass") {
		t.Fatal("wrong proxy template")
	}
	capture("proxy")
	click("配置模板")
	click("使用与升级说明")
	if tt.HasText("复制配置") || !tt.HasText("跨设备访问") {
		t.Fatal("guide and template should expand independently")
	}
	click("使用与升级说明")
	// Escape on top-level 外网与部署 must NOT jump away to overview.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(500 * time.Millisecond)
	if w.activePage() != pageHelp {
		t.Fatal("escape unexpectedly left top-level help page")
	}
	click("设置")
	click("浅色")
	click("精简")
	tt.SetSize(510, 450)
	tt.SetScale(2)
	capture("glass-light-2x")
	click("外网与部署")
	capture("help-light-2x")
	if tt.HasText("返回") {
		t.Fatal("top-level compactNav help should not show back button")
	}
	// Shortcut entry from another page shows 返回 and returns to the origin page.
	click("设置")
	w.openHelpShortcut()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	if w.activePage() != pageHelp || !w.hasReturn || !tt.HasText("返回") {
		t.Fatal("shortcut help entry missing back button", tt.Texts())
	}
	click("返回")
	if w.activePage() != pageSettings || w.hasReturn {
		t.Fatal("back button did not return to source page", w.activePage())
	}
	click("关闭")
	click("玻璃效果")
	if w.Motion != 0 || w.Glass || w.Theme != 1 || readAppearance(w.appearancePath) != w.appearance {
		t.Fatal("failed to switch effects off")
	}
	if tt.FramePending() {
		t.Fatal("idle view still requesting frames")
	}
}

func TestServerNoticeOverlay(t *testing.T) {
	w := &window{page: pageSettings, appearance: appearance{Motion: 1}}
	tt := ui.NewTester(w.view, 880, 620)
	tt.SetFocused(true)
	tt.Advance(time.Second)
	before, ok := tt.Find("玻璃效果")
	if !ok {
		t.Fatal("missing glass toggle")
	}
	tt.Move(before.X+before.W/2, before.Y+before.H/2)
	tt.Frame()
	if tt.Cursor() != ui.CursorPointer {
		t.Fatal("switch is missing its hand cursor")
	}
	w.notice = "启动设置已更新"
	tt.Frame()
	tt.Advance(time.Second)
	after, _ := tt.Find("玻璃效果")
	if before.Y != after.Y || !tt.HasText(w.notice) || tt.HasText("知道了") {
		t.Fatal("notice missing or page shifted", tt.Texts())
	}
	adminFrame(t, tt, "settings-notice")
	tt.Advance(5 * time.Second)
	tt.Advance(time.Second)
	if tt.HasText("启动设置已更新") {
		t.Fatal("notice did not time out")
	}
	w.notice = "请填写用户名称"
	tt.Frame()
	tt.Advance(time.Second)
	if err := tt.Click("关闭提示"); err != nil || w.notice != "" {
		t.Fatal("notice cannot be dismissed", err)
	}
}

func TestBackupRetentionMenu(t *testing.T) {
	w := &window{page: pageBackup}
	tt := ui.NewTester(w.view, 510, 450)
	for _, label := range []string{"备份保留份数", "14 份"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	if w.BackupKeep != 14 || tt.HasText("30 份") {
		t.Fatal("retention choice did not commit and close", w.BackupKeep)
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

func TestDeploymentEscapeAndNoDuplicateCancel(t *testing.T) {
	w := &window{
		settings:    settings{Port: "19763", Base: "https://music.example.org"},
		state:       state{online: true},
		page:        pageHelp,
		help:        true,
		hasReturn:   true,
		returnPage:  pagePeople,
		editingBase: true,
		baseDraft:   "https://next.example.org",
	}
	tt := ui.NewTester(w.view, 880, 620)
	tt.Frame()
	if err := tt.Click("保存并重启"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.confirm != "restart-base" {
		t.Fatalf("confirm = %q, want restart-base", w.confirm)
	}
	// Each action button contributes both its accessibility Label and Text child (2 entries per button).
	cancels, confirms := 0, 0
	for _, txt := range tt.Texts() {
		switch txt {
		case "取消":
			cancels++
		case "确认保存并重启":
			confirms++
		}
	}
	if confirms == 0 || cancels != confirms {
		t.Fatalf("expected 1 取消 button matching 确认保存并重启 during restart-base confirmation, got cancels=%d confirms=%d (%v)", cancels, confirms, tt.Texts())
	}
	// First Escape cancels confirmation only.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.confirm != "" || !w.editingBase || w.activePage() != pageHelp {
		t.Fatalf("first escape should cancel confirm only: confirm=%q editing=%v page=%d", w.confirm, w.editingBase, w.activePage())
	}
	// Second Escape cancels editingBase without closing the page.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.editingBase || w.activePage() != pageHelp {
		t.Fatalf("second escape should cancel editingBase only: editing=%v page=%d", w.editingBase, w.activePage())
	}
	// Third Escape exits shortcut-opened help back to returnPage.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.activePage() != pagePeople || w.hasReturn || w.help {
		t.Fatalf("third escape should return to pagePeople: page=%d hasReturn=%v help=%v", w.activePage(), w.hasReturn, w.help)
	}
	// Top-level navigation to pageHelp must stay on pageHelp when Escape is pressed.
	w.selectPage(pageHelp)
	tt.Frame()
	if tt.HasText("返回") {
		t.Fatal("top-level pageHelp must not show 返回")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.activePage() != pageHelp {
		t.Fatalf("escape left top-level pageHelp: page=%d", w.activePage())
	}
}
