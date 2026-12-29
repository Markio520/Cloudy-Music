package serverui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestInvitationConnectionGuidance(t *testing.T) {
	for _, mode := range []string{"local", "lan"} {
		t.Run(mode, func(t *testing.T) {
			w := &window{
				dir:      t.TempDir(),
				settings: settings{Port: "19763"},
				state:    state{online: true, users: []cloud.User{{ID: "u1", Name: "小雨", DeviceLimit: 2}}},
				page:     pagePeople, selected: "u1", memberQuery: "小雨",
			}
			link := "http://127.0.0.1:19763#123456"
			if mode == "lan" {
				w.LAN, w.status.LANAddr = true, "192.168.1.5:19763"
				link = "https://" + w.status.LANAddr + "/pin/" + strings.Repeat("A", 43) + "#123456"
			}
			var err error
			w.code, err = inviteBitmap(link)
			if err != nil {
				t.Fatal(err)
			}
			w.invite = cloud.Pairing{Code: "123456", Link: link, Expires: time.Now().Add(5 * time.Minute).Unix()}
			tt := testerFor(w, 880, 620)
			if mode == "lan" {
				tt.SetDark(true)
				tt.SetSize(510, 450)
				tt.SetScale(2)
			}
			tt.Frame()
			if dir := os.Getenv("CLOUDY_SERVER_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, "invite-"+mode+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "lan" {
				if !tt.HasText("邀请二维码") || !tt.HasText("连接同一网络，扫码或粘贴完整链接") || tt.HasText("复制配对码") {
					t.Fatal(tt.Texts())
				}
				return
			}
			if !tt.HasText("复制配对码") || tt.HasText("邀请二维码") {
				t.Fatal(tt.Texts())
			}
			if err := tt.Click("设置连接方式"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if w.activePage() != pageHelp || w.code != nil || !tt.HasText("局域网访问") {
				t.Fatal(tt.Texts())
			}
			if err := tt.Click("返回"); err != nil {
				t.Fatal(err)
			}
			if w.activePage() != pagePeople || w.memberQuery != "小雨" || w.opening != "u1" {
				t.Fatal("member context lost")
			}
		})
	}
}

func TestMemberPanesDialogsAndMissingAddress(t *testing.T) {
	w := &window{
		dir:      t.TempDir(),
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
	if err := tt.Click("设置设备连接"); err != nil {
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

func TestMemberDeleteDialogRequiresExactName(t *testing.T) {
	u := cloud.User{ID: "u-delete", Name: "小满", DeviceLimit: 2}
	w := &window{dir: t.TempDir(), page: pagePeople, selected: u.ID, state: state{online: true, users: []cloud.User{u}}}
	tt := testerFor(w, 1100, 1250)
	if err := tt.Click("删除成员"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("确认成员昵称") || w.deleteID != u.ID {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("确认成员昵称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("其他人")
	tt.Frame()
	_ = tt.Click("确认删除")
	if w.busy || w.deleteID != u.ID {
		t.Fatal("wrong name submitted")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.deleteID != "" || w.deleteName != "" || w.selected != u.ID {
		t.Fatal("dismiss left stale draft")
	}
	if err := tt.Click("删除成员"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认成员昵称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("小满")
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil || !w.busy {
		t.Fatal("confirmed deletion not submitted", err)
	}
}

func TestInviteFormAndCodeLayout(t *testing.T) {
	w := &window{dir: t.TempDir(), page: pagePeople, settings: settings{Port: "19763", Base: "https://cloud.example.org"}, state: state{online: true, users: []cloud.User{{ID: "demo", Name: "小满", DeviceLimit: 2}}}, selected: "demo"}
	w.openInviteForm()
	tt := testerFor(w, 1040, 700)
	shot := func(name string) {
		if dir := os.Getenv("CLOUDY_SERVER_SHOTS"); dir != "" {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !tt.HasText("生成邀请") || tt.HasText("新用户名称") {
		t.Fatal(tt.Texts())
	}
	shot("invite-form")
	w.inviting = false
	w.invite = cloud.Pairing{Code: "123456", Link: "https://cloud.example.org#123456", Expires: time.Now().Add(5 * time.Minute).Unix()}
	w.code, _ = inviteBitmap(w.invite.Link)
	tt.Frame()
	addr, ok := tt.Find("服务器地址")
	code, found := tt.Find("六位配对码")
	if !ok || !found || code.Y <= addr.Y || !tt.HasText("邀请二维码") {
		t.Fatal(addr, code, tt.Texts())
	}
	shot("invite-external")
}
