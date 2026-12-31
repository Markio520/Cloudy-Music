package serverui

import (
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
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel failed: %v", err)
	}
	tt.Frame()
	if w.renameDevID != "" {
		t.Fatalf("rename dialog should close on cancel, got %q", w.renameDevID)
	}
}
