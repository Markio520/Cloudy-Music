package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// TestAutomationPlaylistManageRematchChooseLockPlay 覆盖 C3 验收用到的自动化
// 动作：进入管理导入、读条目、重新匹配、人工改选、锁定、从歌单条目播放。
func TestAutomationPlaylistManageRematchChooseLockPlay(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n" +
		"Cloudy Resonance,Synthetic Lab,Round 4B Fixtures,0:05\n" +
		"Pulse Horizon,Studio Synth,Round 4B Fixtures,0:10\n" +
		"Cloudy Resonance,Synthetic Lab,Round 4B Fixtures,0:05\n" +
		"Cloudy Resonance,,,0:05\n" +
		"Nonexistent Song,Nobody,Nowhere,0:03\n"
	if !a.playlistImportPrepare() {
		t.Fatalf("prepare: %s", a.playlistImport.previewErr)
	}
	a.playlistImportConfirm()
	next()
	id := a.playlistImport.playlistID
	pl := a.localPlaylist(id)
	if pl == nil || pl.Name == "" || len(pl.Tracks) != 5 {
		t.Fatalf("playlist after import: %+v", pl)
	}
	a.playlistImport.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		switch {
		case strings.Contains(q, "Synthetic Lab"):
			return []customsource.Track{playlistImportTestHit("sample-lossless", "1001", "Cloudy Resonance", []string{"Synthetic Lab"}, "Round 4B Fixtures", 5000)}, nil
		case strings.Contains(q, "Studio Synth"):
			return []customsource.Track{playlistImportTestHit("sample-lossless", "1002", "Pulse Horizon", []string{"Studio Synth"}, "Round 4B Fixtures", 10000)}, nil
		case strings.Contains(q, "Cloudy Resonance"):
			return []customsource.Track{
				playlistImportTestHit("sample-lossless", "1001", "Cloudy Resonance", []string{"Synthetic Lab"}, "Round 4B Fixtures", 5000),
				playlistImportTestHit("sample-lossless", "1003", "Cloudy Resonance", []string{"Cover Ensemble"}, "Tribute Sessions", 4000),
			}, nil
		}
		return nil, nil
	}
	// 进入管理导入（按歌单名）。
	if err := a.automationPlaylistAction(automationRequest{Action: "playlist_import_manage", Args: map[string]any{"name": pl.Name}}); err != nil {
		t.Fatalf("manage: %v", err)
	}
	next() // the read transaction reply
	state := a.playlistImportExtra()
	rows := state["rows"].([]map[string]any)
	if len(rows) != 5 {
		t.Fatalf("rows after manage: %v", rows)
	}
	for _, r := range rows {
		if r["status"] != playlistImportUnmatched || r["chosen_key"] != "" {
			t.Fatalf("row before rematch: %v", r)
		}
	}
	// 重新匹配：未锁定且非人工选择的条目全部重算。
	if err := a.automationPlaylistAction(automationRequest{Action: "playlist_import_rematch"}); err != nil {
		t.Fatalf("rematch: %v", err)
	}
	next() // the match transaction reply
	rows = a.playlistImportExtra()["rows"].([]map[string]any)
	if rows[0]["status"] != playlistImportMatched || rows[0]["chosen_key"] != "1001" {
		t.Fatalf("row 1 after rematch: %v", rows[0])
	}
	if rows[1]["status"] != playlistImportMatched || rows[1]["chosen_key"] != "1002" {
		t.Fatalf("row 2 after rematch: %v", rows[1])
	}
	if rows[2]["status"] != playlistImportMatched || rows[2]["chosen_key"] != "1001" {
		t.Fatalf("duplicate row after rematch: %v", rows[2])
	}
	if rows[3]["status"] != playlistImportPending || len(rows[3]["candidates"].([]map[string]any)) != 2 {
		t.Fatalf("pending row after rematch: %v", rows[3])
	}
	if rows[4]["status"] != playlistImportUnmatched {
		t.Fatalf("unmatched row after rematch: %v", rows[4])
	}
	// 人工改选第 4 条为 Cover Ensemble（1003），并锁定。
	if err := a.automationPlaylistAction(automationRequest{Action: "playlist_import_choose", Args: map[string]any{"pos": float64(4), "source": "sample-lossless", "key": "1003"}}); err != nil {
		t.Fatalf("choose: %v", err)
	}
	next()
	if err := a.automationPlaylistAction(automationRequest{Action: "playlist_import_lock", Args: map[string]any{"pos": float64(4), "locked": true}}); err != nil {
		t.Fatalf("lock: %v", err)
	}
	next()
	rows = a.playlistImportExtra()["rows"].([]map[string]any)
	if rows[3]["status"] != playlistImportMatched || rows[3]["chosen_key"] != "1003" || rows[3]["manual"] != true || rows[3]["locked"] != true {
		t.Fatalf("chosen row: %v", rows[3])
	}
	// 再重新匹配一次：锁定/人工选择的条目不变，其它条目照旧匹配。
	if err := a.automationPlaylistAction(automationRequest{Action: "playlist_import_rematch"}); err != nil {
		t.Fatalf("rematch 2: %v", err)
	}
	next()
	rows = a.playlistImportExtra()["rows"].([]map[string]any)
	if rows[3]["chosen_key"] != "1003" || rows[3]["manual"] != true || rows[3]["locked"] != true {
		t.Fatalf("locked row changed after rematch: %v", rows[3])
	}
	if rows[0]["chosen_key"] != "1001" || rows[2]["chosen_key"] != "1001" {
		t.Fatalf("duplicate rows changed: %v %v", rows[0], rows[2])
	}
	// 从歌单条目播放第 1 条：与点击行同一路径（playPicked → PlayQueue）。
	pl = a.localPlaylist(id)
	if err := a.automationPlaylistAction(automationRequest{Action: "playlist_play", Args: map[string]any{"name": pl.Name, "index": float64(0)}}); err != nil {
		t.Fatalf("playlist_play: %v", err)
	}
	cur := a.pl.Current()
	if cur == nil || cur.SourceID != "sample-lossless" || cur.SourceKey != "1001" || cur.Name != "Cloudy Resonance" {
		t.Fatalf("current track after playlist_play: %+v", cur)
	}
	// 未匹配的条目不可播：走 playGrey 的失败路径，不开始播放，当前曲目不变。
	before := a.pl.Current()
	beforeQueue := len(a.pl.Queue())
	if err := a.automationPlaylistAction(automationRequest{Action: "playlist_play", Args: map[string]any{"name": pl.Name, "index": float64(4)}}); err != nil {
		t.Fatalf("playlist_play unmatched: %v", err)
	}
	if a.autoExtra["failure"] != "unplayable" || a.autoExtra["played"] != false {
		t.Fatalf("unmatched entry: %v", a.autoExtra)
	}
	if a.pl.Current() != before || len(a.pl.Queue()) != beforeQueue {
		t.Fatal("an unmatched entry changed what plays")
	}
	// 没有已启用来源时 check_full 报错，而不是假装成功。
	if err := a.automationPlaylistAction(automationRequest{Action: "check_full"}); err == nil {
		t.Fatal("check_full without a source should fail")
	}
}
