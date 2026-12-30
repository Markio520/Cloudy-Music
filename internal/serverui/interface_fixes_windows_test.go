package serverui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

// The buttons of a row stay inside the window however long its value is.
func TestLongValuesLeaveRoomForButtons(t *testing.T) {
	const path = `C:\Users\Administrator\AppData\Local\Cloudy Server\data`
	base := "https://a-rather-long-host-name.music.example.org:8443"
	for _, width := range []int{510, 600, 700, 760, 880, 1040} {
		for _, tc := range []struct {
			name    string
			w       *window
			buttons []string
		}{
			{"settings", &window{dir: path, location: "x", page: pageSettings, settingsTab: 2, settings: settings{Port: "19763"}}, []string{"打开数据目录", "选择数据目录"}},
			{"address", &window{dir: path, page: pageHelp, settings: settings{Port: "19763", Base: base}}, []string{"修改"}},
			{"overview", &window{dir: path, settings: settings{Port: "19763", Base: base}, state: state{online: true, users: []cloud.User{{ID: "admin", Name: "管理员", Admin: true}}}}, []string{"停止服务", "一键连接"}},
			{"logs", &window{dir: path, page: pageLogs, logLoaded: true, settings: settings{Port: "19763"}}, []string{"刷新日志", "复制诊断摘要", "打开日志目录"}},
		} {
			tt := testerFor(tc.w, width, 1400)
			nav := tc.w.navWidth(float32(width))
			for _, label := range tc.buttons {
				r, ok := tt.Find(label)
				// The log actions sit on the page itself, the others inside a card.
				edge := float32(26)
				if tc.name == "logs" {
					edge = 14
				}
				if !ok || r.X < nav+14 || r.X+r.W > float32(width)-edge {
					t.Errorf("%s at %d: %s at %.0f..%.0f (found %t)", tc.name, width, label, r.X, r.X+r.W, ok)
				}
			}
			for _, text := range []string{path, "外部 " + base} {
				if r, ok := tt.Find(text); ok && r.X+r.W > float32(width)-14 {
					t.Errorf("%s at %d: value runs to %.0f", tc.name, width, r.X+r.W)
				}
			}
		}
	}
}

// The invitation form keeps its controls inside the dialog.
func TestInviteFormFitsDialog(t *testing.T) {
	w := &window{settings: settings{Port: "19763"}, page: pagePeople, inviting: true, inviteInit: true, inviteLimit: 2, state: state{online: true}}
	tt := testerFor(w, 880, 700)
	field, ok := tt.Find("成员名称")
	sw, found := tt.Find("不限设备数量")
	add, there := tt.Find("生成邀请")
	if !ok || !found || !there || sw.X+sw.W > add.X+add.W+14 {
		t.Fatal("the limit runs out of the card", field, sw, add)
	}
}

// contrastOf is the WCAG contrast ratio of two opaque colors.
func contrastOf(a, b ui.Color) float64 {
	light := func(c ui.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// Small text and button labels reach 4.5:1 in both themes.
func TestPaletteContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := paletteFor(dark)
		pane := p.surface
		if dark {
			pane = p.pane
		}
		over := func(top, below ui.Color) ui.Color { return top.Over(below) }
		card := over(p.cardFill, pane)
		check := func(name string, fg, bg ui.Color) {
			t.Helper()
			if got := contrastOf(over(fg, bg), bg); got < 4.5 {
				t.Errorf("dark=%t %s: %.2f", dark, name, got)
			}
		}
		for name, bg := range map[string]ui.Color{"pane": p.pane, "content": pane, "card": card} {
			check("muted on "+name, p.muted, bg)
			check("ok on "+name, p.ok, bg)
			check("warn on "+name, p.warn, bg)
			for _, alpha := range []float32{.10, .16} {
				check("soft danger on "+name, p.danger, over(p.dangerFill.Alpha(alpha), bg))
			}
			check("selected navigation on "+name, p.accentInk, over(p.accent.Alpha(.12), bg))
			row := over(p.accent.Alpha(.12), bg)
			check("badge in a selected row on "+name, p.accentInk, over(p.accent.Alpha(.12), row))
		}
		check("status pill", p.ok, over(p.hover, p.pane))
		check("primary button", p.onAccent, p.accentFill)
		check("danger button", white, p.dangerFill)
	}
}

// N-14: a second Enter lands on 取消.
func TestEnterTwiceDoesNotConfirm(t *testing.T) {
	w := &window{settings: settings{Port: "19763"}, state: state{online: true}}
	tt := testerFor(w, 1040, 900)
	for i := 0; i < 60 && !tt.Focused("停止服务"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("停止服务") {
		t.Fatal("cannot reach the button by keyboard")
	}
	tt.Key(0, ui.KeyEnter)
	if w.confirm != "stop" || !tt.Focused("取消") {
		t.Fatal("no question asked, or 取消 is not focused", w.confirm)
	}
	tt.Key(0, ui.KeyEnter)
	if w.busy || w.confirm != "" {
		t.Fatal("the second Enter ran the action")
	}
}

// N-15: Enter in a form's text field is its main button.
func TestEnterSubmitsForms(t *testing.T) {
	user := cloud.User{ID: "u1", Name: "小雨"}
	open := func() *window {
		return &window{dir: t.TempDir(), settings: settings{Port: "19763"}, page: pagePeople, state: state{online: true, users: []cloud.User{user}}}
	}
	enter := func(w *window, field, text string) *ui.Tester {
		t.Helper()
		tt := testerFor(w, 1040, 900)
		if err := tt.Click(field); err != nil {
			t.Fatal(err)
		}
		tt.Type(text)
		tt.Key(0, ui.KeyEnter)
		return tt
	}
	w := open()
	w.inviting = true
	if enter(w, "成员名称", "小明"); !w.busy {
		t.Error("invitation not requested")
	}
	w = open()
	w.creating = true
	if enter(w, "新用户名称", "小明"); !w.busy {
		t.Error("member not created")
	}
	w = open()
	w.space = user
	if enter(w, "存储上限（MB）", "x"); w.notice != "请输入 0 到 104857600 MB 之间的容量（最多 6 位小数），0 表示不限" {
		t.Error("limit not submitted", w.notice)
	}
}

// N-16, N-17: the limit can be typed, and leaves with 不限.
func TestDeviceLimitCanBeTyped(t *testing.T) {
	user := cloud.User{ID: "u1", Name: "小雨", DeviceLimit: 2}
	w := &window{settings: settings{Port: "19763"}, page: pagePeople, selected: "u1", state: state{online: true, users: []cloud.User{user}}}
	w.usage.Used = 12_300_000
	tt := testerFor(w, 1040, 1000)
	if err := tt.Click("设备上限"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("250")
	if w.policyLimit != 250 {
		t.Fatal("typed limit ignored", w.policyLimit)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("99999")
	tt.Frame()
	if w.policyLimit > 1000 {
		t.Fatal("out of range", w.policyLimit)
	}
	if err := tt.Click("增加设备上限"); err != nil {
		t.Fatal(err)
	}
	if w.policyLimit > 1000 || w.stepKey != "" {
		t.Fatal(w.policyLimit, w.stepKey)
	}
	if !tt.HasText("已用 12.30 MB") {
		t.Fatal("used storage missing", tt.Texts())
	}
	if err := tt.Click("不限设备数量"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("增加设备上限"); ok || !w.policyUnlimited {
		t.Fatal("a stepper without a limit")
	}
}

// N-13, N-18, N-19: devices tell themselves apart, and a member of a local
// service can still be paired.
func TestDeviceSlotsAndLocalPairing(t *testing.T) {
	now := time.Now()
	w := &window{
		dir: t.TempDir(), settings: settings{Port: "19763"}, page: pagePeople, selected: "u1",
		state: state{online: true, users: []cloud.User{{ID: "u1", Name: "小雨"}}},
		memberDevices: []cloud.AccountDevice{
			{Hash: "a04b11ff22", Platform: "windows", LastSeenAt: now.Add(-49 * time.Hour).Unix()},
			{Hash: "c77e33ff44", Name: "手机", Platform: "android", Online: true, LastSeenAt: now.Unix()},
		},
	}
	tt := testerFor(w, 1040, 900)
	for _, want := range []string{"未命名设备 a04b11", "Windows · 2 天前在线", "手机", "Android", "设置设备连接"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	if joined := strings.Join(tt.Texts(), "\n"); !strings.Contains(joined, "未设登录密码") {
		t.Error("account state wording", joined)
	}
	if err := tt.Click("更多操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("本机配对"); err != nil {
		t.Fatal(err)
	}
	if !w.busy || w.menuOpen {
		t.Fatal("no pairing requested")
	}
	w.busy, w.menuOpen, w.Base = false, true, "https://music.example.org"
	tt.Frame()
	if tt.HasText("本机配对") || !tt.HasText("添加设备") {
		t.Fatal("with an address the slot itself adds devices")
	}
}

// N-21: a code that no longer works leaves the screen by itself.
func TestExpiredResetCodeIsRemoved(t *testing.T) {
	w := &window{passwordReset: &cloud.PasswordReset{Code: "RESET-1"}}
	w.expireReset("RESET-0")
	if w.passwordReset == nil {
		t.Fatal("the timer of an earlier code removed the current one")
	}
	w.expireReset("RESET-1")
	if w.passwordReset != nil || w.notice != "重置码已过期，请重新生成" {
		t.Fatal("expired code still shown", w.notice)
	}
}

// N-22: an old problem stops counting after a week.
func TestLogAlertsForgetOldProblems(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	at := func(days int) string { return time.Now().AddDate(0, 0, -days).Format(time.RFC3339) }
	log := at(90) + " ERROR old\n  failed again\n" + at(8) + " WARN old\n" + at(6) + " ERROR recent\n  failed again\n" + at(0) + " WARN recent\n"
	if err := os.WriteFile(filepath.Join(dir, "logs", "cloudyd.log"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	if errs, warns := countRecentLogAlerts(dir); errs != 2 || warns != 1 {
		t.Fatalf("counted %d errors, %d warnings", errs, warns)
	}
}

// N-23: the last contact comes with the members, and only visible rows are built.
func TestLongMemberList(t *testing.T) {
	w := &window{settings: settings{Port: "19763"}, page: pagePeople, state: state{online: true}}
	seen := time.Now().Add(-3 * time.Hour).Unix()
	for i := range 1000 {
		w.users = append(w.users, cloud.User{ID: fmt.Sprint("u", i), Name: fmt.Sprintf("成员%04d", i), DeviceCount: 1, LastSeenAt: seen})
	}
	tt := testerFor(w, 1040, 700)
	rows := 0
	for _, text := range tt.Texts() {
		if text == "3 小时前在线" {
			rows++
		}
	}
	if rows < 8 || rows > 40 || !tt.HasText("成员0000") {
		t.Fatalf("%d rows built", rows)
	}
	// Heights are learned as rows come into view.
	for range 10 {
		tt.Scroll(330, 400, 0, 1e5)
		tt.Advance(time.Second)
	}
	last, ok := tt.Find("成员0999")
	// Manual creation is pinned below the list; the last row ends above it.
	manual, pinned := tt.Find("手动创建成员")
	if !ok || !pinned || last.Y+last.H > manual.Y {
		t.Fatal("the last member is out of reach", last, ok)
	}
}

// A second tooltip on one element panics as soon as the pointer rests on it.
func TestIconButtonTooltipsShowOnce(t *testing.T) {
	user := cloud.User{ID: "u1", Name: "小雨", DeviceLimit: 2}
	people := &window{settings: settings{Port: "19763"}, page: pagePeople, selected: "u1", state: state{online: true, users: []cloud.User{user}}}
	people.memberDevices = []cloud.AccountDevice{{Hash: "a", Name: "手机", Platform: "android"}}
	dialog := &window{settings: settings{Port: "19763"}, page: pagePeople, selected: "u1", creating: true, state: state{online: true, users: []cloud.User{user}}}
	setup := &window{settings: settings{Port: "19763"}, firstRun: true}
	for _, tc := range []struct {
		w     *window
		width int
		label string
	}{{people, 1040, "移除"}, {dialog, 880, "关闭对话框"}, {setup, 510, "成员"}} {
		tt := testerFor(tc.w, tc.width, 700)
		r, ok := tt.Find(tc.label)
		if !ok {
			t.Fatal("missing", tc.label, tt.Texts())
		}
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Advance(2 * time.Second)
		tt.Frame()
	}
}
