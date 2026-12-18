package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 对话框状态机：输入 → 预览，能看到歌单名、曲数、重复/缺项与“自动匹配”选项。
func TestPlaylistImportDialogFlow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.restored = true
	a.openPlaylistImport()
	a.playlistImport.text = "1. 晴天 - 周杰伦\n2. 稻香 - 周杰伦\n3. 晴天 - 周杰伦\n"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("导入歌单") || !tt.HasText("预览") {
		t.Fatalf("input dialog texts: %v", tt.Texts())
	}
	if err := tt.Click("预览"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.playlistImport.step != 1 {
		t.Fatalf("step %d after preview", a.playlistImport.step)
	}
	texts := strings.Join(tt.Texts(), "|")
	if !strings.Contains(texts, "导入预览") || !strings.Contains(texts, "共 3 首") || !strings.Contains(texts, "重复 1") {
		t.Fatalf("preview texts: %v", tt.Texts())
	}
	if !tt.HasText("用已启用的音源自动匹配") || !tt.HasText("确认导入 3 首") {
		t.Fatalf("preview options missing: %v", tt.Texts())
	}
	// 默认勾选
	if !a.playlistImport.auto {
		t.Fatal("auto match not on by default")
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.playlistImport.step != 0 {
		t.Fatal("back did not return to input")
	}
}
