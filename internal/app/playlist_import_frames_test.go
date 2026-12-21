package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// With NM_FRAMES set, saves the playlist-import dialog (input, preview and
// status steps) in both appearances at a wide and a narrow window, to see
// that it follows docs/desktop/ui.md.
func TestPlaylistImportFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	setup := func(a *app, step string) {
		a.settings = defaultSettings()
		a.restored = true
		a.openPlaylistImport()
		switch step {
		case "input":
			a.playlistImport.text = "1. 晴天 - 周杰伦\n2. 稻香 - 周杰伦\n3. 晴天 - 周杰伦\n"
		case "preview":
			a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n稻香,周杰伦,魔杰座,223000\n晴天,周杰伦,叶惠美,269000\n"
			a.playlistImportPrepare()
		case "status":
			a.playlistImport.step = 2
			a.playlistImport.playlistID = 1
			a.playlistImport.rows = []playlistImportRow{
				{Pos: 1, Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000, Status: playlistImportMatched, Playable: true},
				{Pos: 2, Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座", DurationMS: 223000, Status: playlistImportPending},
				{Pos: 3, Title: "不存在的歌", Artists: []string{"某人"}, Album: "某专辑", DurationMS: 100000, Status: playlistImportUnmatched},
				{Pos: 4, Title: "查询失败", Artists: []string{"某人"}, Album: "某专辑", DurationMS: 100000, Status: playlistImportQueryFailed},
			}
			a.playlistImport.candidates = map[int][]playlistImportCandidate{
				1: {{SourceID: "pack-cloudy-authorized-public.audius", SourceKey: "1", Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000, Playable: true, Score: 100}},
				2: {{SourceID: "a", SourceKey: "2", Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座", DurationMS: 223000}, {SourceID: "b", SourceKey: "3", Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座", DurationMS: 223000}},
			}
		}
	}
	for _, step := range []string{"input", "preview", "status"} {
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			for _, width := range []int{1180, 880} {
				a := newTestApp()
				setup(a, step)
				tt := ui.NewTester(a.view, width, 800)
				tt.SetDark(dark)
				tt.Advance(time.Second)
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				f, err := os.Create(filepath.Join(dir, "playlist-import-"+step+"-"+appearance+"-"+strconv.Itoa(width)+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, tt.Image()); err != nil {
					f.Close()
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}
