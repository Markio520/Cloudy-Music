package app

import (
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// 并列候选要按听者配置的音源顺序选，而不是按 SourceID 的字典序；没有配置
// 顺序时才退回 SourceID 的稳定排序。
func TestPlaylistImportClassifySourceOrder(t *testing.T) {
	e := playlistimport.Entry{Pos: 1, Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000}
	hits := []customsource.Track{
		playlistImportTestHit("z", "1", "晴天", []string{"周杰伦"}, "叶惠美", 269000),
		playlistImportTestHit("a", "2", "晴天", []string{"周杰伦"}, "叶惠美", 269000),
	}
	st, cs := playlistImportClassify(e, hits, map[string]int{"z": 0, "a": 1})
	if st != playlistImportMatched || len(cs) != 2 || cs[0].SourceID != "z" {
		t.Fatalf("source order not honoured: %s %+v", st, cs)
	}
	_, cs2 := playlistImportClassify(e, hits, nil)
	if cs2[0].SourceID != "a" {
		t.Fatalf("fallback order changed: %+v", cs2)
	}
}

// 重导入口：状态页 → 重新贴一份 → 预览带差异 → 确认走 reimport，锁定/人工
// 改选的行保留。
func TestPlaylistImportReimportFlow(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n稻香,周杰伦,魔杰座,223000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(a.playlistImport.previewErr)
	}
	a.playlistImportConfirm()
	next()
	id := a.playlistImport.playlistID
	a.playlistImportStartReimport()
	if a.playlistImport.step != 0 || a.playlistImport.reimport != id {
		t.Fatalf("start reimport: step %d reimport %d", a.playlistImport.step, a.playlistImport.reimport)
	}
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n新歌,周杰伦,新专辑,200000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(a.playlistImport.previewErr)
	}
	d := playlistImportDiffOf(a.playlistImport.rows, a.playlistImport.preview.Entries)
	if len(d.Added) != 1 || len(d.Removed) != 1 || d.Kept != 1 {
		t.Fatalf("diff: %+v", d)
	}
	a.playlistImportReimportConfirm()
	next()
	pl := a.localPlaylist(id)
	if pl == nil || len(pl.Tracks) != 2 {
		t.Fatalf("reimport left %+v", pl)
	}
	arr := 0
	for _, r := range a.playlistImport.rows {
		if r.Title == "新歌" {
			arr++
		}
	}
	if arr != 1 {
		t.Fatalf("rows after reimport: %+v", a.playlistImport.rows)
	}
}

// 私人云同步重写导入歌单的 entries 时，本地的重复条目按原序保留，只把云端
// 独有（本地没有）的歌追加在后面。
func TestPlaylistImportSyncFinalKeepsDuplicates(t *testing.T) {
	t1 := model.Track{SourceID: "s", SourceKey: "1", Name: "晴天", Duration: 1000}
	t2 := model.Track{SourceID: "s", SourceKey: "2", Name: "稻香", Duration: 2000}
	cloudOnly := model.Track{SourceID: "s", SourceKey: "9", Name: "云端独有", Duration: 3000}
	local := []model.Track{t1, t1, t2}
	got := playlistImportSyncFinal(local, []model.Track{t1, t2, cloudOnly}, nil)
	if len(got) != 4 || got[0].SourceKey != "1" || got[1].SourceKey != "1" || got[2].SourceKey != "2" || got[3].SourceKey != "9" {
		t.Fatalf("duplicates lost or order changed: %+v", got)
	}
}
