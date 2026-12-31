package serverui

import (
	"errors"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestRenameDeviceDialog(t *testing.T) {
	hash := "b055890123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	w := &window{
		dir:  t.TempDir(),
		page: pagePeople,
		state: state{
			online: true,
			users:  []cloud.User{{ID: "admin", Name: "管理员", Admin: true, DeviceCount: 1}},
		},
		selected: "admin",
		memberDevices: []cloud.AccountDevice{
			{Hash: hash, Name: "", Platform: "windows", Online: true},
		},
	}
	tt := testerFor(w, 880, 620)
	tt.Frame()
	if !tt.HasText("未命名设备 b05589") {
		t.Fatalf("expected unnamed device row, got: %v", tt.Texts())
	}
	if err := tt.Click("改名"); err != nil {
		t.Fatalf("click rename failed: %v", err)
	}
	tt.Frame()
	if w.renameDevID != hash {
		t.Fatalf("renameDevID=%q want %q", w.renameDevID, hash)
	}
	if w.renameDevName != "" {
		t.Fatalf("unnamed device should start with blank draft, got %q", w.renameDevName)
	}
	if !tt.HasText("重命名设备") || !tt.HasText("保存") {
		t.Fatalf("rename dialog not rendered: %v", tt.Texts())
	}

	// Inline validation: over 48 runes and Bidi/control characters.
	w.renameDevName = strings.Repeat("音", 49)
	tt.Frame()
	if !tt.HasText("设备名称不能超过 48 个字符") {
		t.Fatalf("expected over-48 inline validation message, got: %v", tt.Texts())
	}
	w.renameDevName = "客厅\u202e电脑"
	tt.Frame()
	if !tt.HasText("设备名称不能包含控制字符或方向控制符") {
		t.Fatalf("expected bidi inline validation message, got: %v", tt.Texts())
	}

	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel failed: %v", err)
	}
	tt.Frame()
	if w.renameDevID != "" {
		t.Fatalf("rename dialog should close on cancel, got %q", w.renameDevID)
	}
}

func TestRenameDeviceReloadFailureClosesDialogAndWarns(t *testing.T) {
	hash := "b055890123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	u := cloud.User{ID: "admin", Name: "管理员", Admin: true}
	w := &window{
		dir:           t.TempDir(),
		renameDevID:   hash,
		renameDevName: "新设备名",
	}
	run := w.renameDeviceTask(u, hash, "新设备名",
		func(dir, id, name string) (bool, error) { return true, nil },
		func(cloud.User) task {
			return func() (func(), error) { return nil, errors.New("连接已断开") }
		},
	)
	apply, err := run()
	if err != nil {
		t.Fatalf("expected nil task error when save succeeded, got %v", err)
	}
	if apply == nil {
		t.Fatal("expected UI callback to close dialog and show warning")
	}
	apply()
	if w.renameDevID != "" || w.renameDevName != "" {
		t.Fatalf("expected dialog closed after reload failure, got id=%q name=%q", w.renameDevID, w.renameDevName)
	}
	if !strings.Contains(w.notice, "设备名称已保存，但刷新列表失败") {
		t.Fatalf("expected saved-but-reload-failed warning, got %q", w.notice)
	}
}
