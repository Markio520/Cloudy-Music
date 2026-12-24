package serverui

import (
	"path/filepath"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestMemberPanesDialogsAndMissingAddress(t *testing.T) {
	w := &window{
		settings: settings{Port: "19763"},
		state:    state{online: true, users: []cloud.User{{ID: "u1", Name: "小雨", DeviceLimit: 2}}},
		page:     pagePeople,
		selected: "u1",
	}
	tt := ui.NewTester(w.view, 1040, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if tt.HasText("全部成员") || !tt.HasText("搜索成员") || !tt.HasText("权限") {
		t.Fatal("wide window shows the list beside the detail", tt.Texts())
	}

	// Escape closes a dialog and leaves the member on screen.
	w.code, _ = inviteBitmap("http://127.0.0.1:19763#123456")
	w.invite = cloud.Pairing{Code: "123456", Link: "http://127.0.0.1:19763#123456", Expires: time.Now().Add(time.Minute).Unix()}
	tt.Frame()
	if !tt.HasText("邀请已生成") {
		t.Fatal("missing invitation dialog", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.code != nil || w.invite.Link != "" || w.selected != "u1" {
		t.Fatal("escape must only close the dialog")
	}

	// Without an external address the add slot leads to its configuration.
	if err := tt.Click("配置外网"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.activePage() != pageHelp || !w.hasReturn {
		t.Fatal("add slot did not open the address settings", w.activePage())
	}
	w.returnFromHelp()
	w.selected = "u1"
	tt.SetSize(510, 450)
	tt.Frame()
	if !tt.HasText("全部成员") || tt.HasText("搜索成员") {
		t.Fatal("narrow window shows one column", tt.Texts())
	}
	w.selected, w.users = "", nil
	tt.Frame()
	if !tt.HasText("暂无成员记录") {
		t.Fatal("missing empty state", tt.Texts())
	}
}

func TestSidebarCollapseIsRememberedAndAutoRailUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "appearance.json")
	w := &window{settings: settings{Port: "19763"}, appearancePath: path}
	tt := ui.NewTester(w.view, 1040, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("收起导航"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.NavCollapsed || !readAppearance(path).NavCollapsed || w.navWidth(1040) != railWidth || tt.HasText("收起导航") {
		t.Fatal("collapse not applied or not saved")
	}
	// The narrow window folds the sidebar itself and offers nothing to expand.
	tt.SetSize(880, 620)
	tt.Frame()
	if tt.HasText("展开导航") || tt.HasText("收起导航") {
		t.Fatal("automatic rail must not show the toggle", tt.Texts())
	}
	tt.SetSize(1040, 700)
	tt.Frame()
	if err := tt.Click("展开导航"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.NavCollapsed || readAppearance(path).NavCollapsed || w.navWidth(1040) != 224 || !tt.HasText("收起导航") {
		t.Fatal("expand not applied or not saved")
	}
}
