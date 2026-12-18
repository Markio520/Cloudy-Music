package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// 验收矩阵补测：多源同一录音 → 一组候选，按音源顺序取第一。
func TestPlaylistImportAcceptanceMultiSourceSameRecording(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	a.playlistImport.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{
			playlistImportTestHit("s1", "1", "晴天", []string{"周杰伦"}, "叶惠美", 269000),
			playlistImportTestHit("s2", "7", "晴天", []string{"周杰伦"}, "叶惠美", 269500),
		}, nil
	}
	a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows))
	r := a.playlistImport.rows[0]
	if r.Status != playlistImportMatched || len(a.playlistImport.candidates[1]) != 2 {
		t.Fatalf("multi-source same recording: %+v / %+v", r, a.playlistImport.candidates[1])
	}
	if r.ChosenSourceID != "s1" {
		t.Fatalf("chosen %s, want s1", r.ChosenSourceID)
	}
}

// 验收矩阵补测：相同数字 ID 的两个来源不能互相替代（不同录音）。
func TestPlaylistImportAcceptanceSameNumericIDNotMixed(t *testing.T) {
	e := playlistimportEntryForTest("晴天", "周杰伦", "叶惠美", 269000)
	hits := []customsource.Track{
		playlistImportTestHit("src-a", "42", "晴天", []string{"周杰伦"}, "叶惠美", 269000),
		playlistImportTestHit("src-b", "42", "晴天", []string{"另一位歌手"}, "别的专辑", 269000),
	}
	st, cs := playlistImportClassify(e, hits, nil)
	if st != playlistImportMatched || len(cs) != 1 || cs[0].SourceID != "src-a" {
		t.Fatalf("same numeric id mixed: %s %+v", st, cs)
	}
}

// 验收矩阵补测：错误版本（live / 伴奏）不得当原版。
func TestPlaylistImportAcceptanceWrongVersionRejected(t *testing.T) {
	e := playlistimportEntryForTest("晴天", "周杰伦", "叶惠美", 269000)
	hits := []customsource.Track{
		playlistImportTestHit("s1", "1", "晴天 (Live)", []string{"周杰伦"}, "叶惠美", 269000),
		playlistImportTestHit("s1", "2", "晴天 (伴奏)", []string{"周杰伦"}, "叶惠美", 269000),
	}
	st, cs := playlistImportClassify(e, hits, nil)
	if st != playlistImportUnmatched || len(cs) != 0 {
		t.Fatalf("wrong version accepted: %s %+v", st, cs)
	}
	// 目标本身是 live 时才要那一个。
	eLive := playlistimportEntryForTest("晴天 (Live)", "周杰伦", "叶惠美", 269000)
	if st, _ := playlistImportClassify(eLive, hits, nil); st != playlistImportMatched {
		t.Fatalf("live target rejected: %s", st)
	}
}

// 验收矩阵补测：装好音源后“重新匹配”能把未匹配的条目补上。
func TestPlaylistImportAcceptanceRematchAfterSourceInstalled(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	if a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows)) != nil {
		t.Fatal("matched without a source")
	}
	if a.playlistImport.rows[0].Status != playlistImportUnmatched {
		t.Fatalf("status %q", a.playlistImport.rows[0].Status)
	}
	a.playlistImport.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("pack-x", "9", "晴天", []string{"周杰伦"}, "叶惠美", 269000)}, nil
	}
	a.playlistImportRematch()
	r := a.playlistImport.rows[0]
	if r.Status != playlistImportMatched || r.ChosenSourceID != "pack-x" {
		t.Fatalf("rematch after source installed: %+v", r)
	}
}

func playlistimportEntryForTest(title, artist, album string, dur int64) playlistimport.Entry {
	e := playlistimport.Entry{Title: title, Artists: []string{artist}, Album: album, DurationMS: dur}
	return e
}
