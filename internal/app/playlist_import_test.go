package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func playlistImportTestHit(source, key, title string, artists []string, album string, dur int64) customsource.Track {
	return customsource.Track{ID: customsource.GlobalID(source, key), SourceID: source, Key: key,
		Title: title, Artists: artists, Album: album, DurationMS: dur}
}

// 1) 预览是只读的：解析之后 step 到 1，但本地歌单没变。
func TestPlaylistImportPreviewDoesNotWrite(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	before := len(a.localPlaylists())
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,4:29\n稻香,周杰伦,魔杰座,223000\n"
	if !a.playlistImportPrepare() {
		t.Fatalf("prepare: %s", a.playlistImport.previewErr)
	}
	if a.playlistImport.step != 1 || a.playlistImport.preview.Count() != 2 {
		t.Fatalf("step %d count %d", a.playlistImport.step, a.playlistImport.preview.Count())
	}
	if len(a.localPlaylists()) != before {
		t.Fatal("preview wrote the library")
	}
	if a.playlistImport.preview.Entries[0].Pos != 1 || a.playlistImport.preview.Entries[1].Pos != 2 {
		t.Fatal("preview order lost")
	}
	if a.playlistImport.preview.Entries[0].DurationMS != 269000 {
		t.Fatalf("duration %d", a.playlistImport.preview.Entries[0].DurationMS)
	}
}

// 2) 确认后创建一个歌单，原序进入本地曲库。
func TestPlaylistImportConfirmCreatesPlaylist(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.name = "测试导入"
	a.playlistImport.text = "title,artist,album,duration\n晴天,周杰伦,叶惠美,269000\n稻香,周杰伦,魔杰座,223000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(a.playlistImport.previewErr)
	}
	a.playlistImportConfirm()
	next()
	if a.playlistImport.step != 2 || a.playlistImport.playlistID == 0 {
		t.Fatalf("state %d id %d", a.playlistImport.step, a.playlistImport.playlistID)
	}
	pl := a.localPlaylist(a.playlistImport.playlistID)
	if pl == nil || pl.Name != "测试导入" || len(pl.Tracks) != 2 {
		t.Fatalf("playlist %+v", pl)
	}
	if pl.Tracks[0].Name != "晴天" || pl.Tracks[1].Name != "稻香" || pl.Tracks[0].Artists[0].Name != "周杰伦" {
		t.Fatalf("tracks %+v", pl.Tracks)
	}
	if len(a.playlistImport.rows) != 2 || a.playlistImport.rows[0].Status != playlistImportUnmatched {
		t.Fatalf("rows %+v", a.playlistImport.rows)
	}
}

// 3) 重复的条目不能被 UNIQUE(playlist,track_key) 静默丢掉。
func TestPlaylistImportKeepsDuplicates(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手\n晴天,周杰伦\n晴天,周杰伦\n晴天,周杰伦\n"
	if !a.playlistImportPrepare() {
		t.Fatal(a.playlistImport.previewErr)
	}
	if a.playlistImport.preview.DuplicateCount() != 2 {
		t.Fatalf("duplicate count %d", a.playlistImport.preview.DuplicateCount())
	}
	a.playlistImportConfirm()
	next()
	pl := a.localPlaylist(a.playlistImport.playlistID)
	if pl == nil || len(pl.Tracks) != 3 || pl.TrackCount != 3 {
		t.Fatalf("duplicates were dropped: %+v", pl)
	}
	if pl.Tracks[0].Name != "晴天" || pl.Tracks[1].Name != "晴天" || pl.Tracks[2].Name != "晴天" {
		t.Fatalf("order wrong: %+v", pl.Tracks)
	}
	// 重复条目仍能重排（reorder 不许静默删）。
	tracks := append([]model.Track(nil), pl.Tracks...)
	tracks[0], tracks[2] = tracks[2], tracks[0]
	a.changeLibrary(libraryCommand{kind: "reorder", id: pl.ID, tracks: tracks})
	next()
	if got := a.localPlaylist(pl.ID); got == nil || len(got.Tracks) != 3 {
		t.Fatalf("reorder dropped duplicates: %+v", got)
	}
}

// 4) 确认前取消不写库；确认后取消匹配保留已导入的条目。
func TestPlaylistImportCancelBeforeConfirmNoWrite(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手\n晴天,周杰伦\n"
	if !a.playlistImportPrepare() {
		t.Fatal(a.playlistImport.previewErr)
	}
	a.playlistImport.open = false // 取消
	if n := len(a.localPlaylists()); n != 0 {
		t.Fatalf("cancel before confirm wrote %d playlists", n)
	}
	// 确认之后取消匹配：条目还在。
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手\n晴天,周杰伦\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	id := a.playlistImport.playlistID
	if a.localPlaylist(id) == nil || len(a.localPlaylist(id).Tracks) != 1 {
		t.Fatal("confirm failed")
	}
	a.playlistImportCancelMatch()
	if a.localPlaylist(id) == nil || len(a.localPlaylist(id).Tracks) != 1 {
		t.Fatal("cancelling matching dropped imported tracks")
	}
}

// 5) 四种状态分列；多解或证据不足 → 待确认，不取搜索首项。
func TestPlaylistMatchStatusesAndNoFirstPick(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n" +
		"晴天,周杰伦,叶惠美,269000\n" +
		"夜曲,周杰伦,十一月的萧邦,226000\n" +
		"不存在的歌,某人,某专辑,100000\n" +
		"查询失败,某人,某专辑,100000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(a.playlistImport.previewErr)
	}
	a.playlistImportConfirm()
	next()

	queries := map[string]int{}
	var queriesMu sync.Mutex
	a.playlistImport.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		queriesMu.Lock()
		queries[q]++
		queriesMu.Unlock()
		switch {
		case strings.Contains(q, "晴天"):
			return []customsource.Track{playlistImportTestHit("a", "1", "晴天", []string{"周杰伦"}, "叶惠美", 269000)}, nil
		case strings.Contains(q, "夜曲"):
			return []customsource.Track{
				playlistImportTestHit("a", "2", "夜曲", []string{"周杰伦"}, "十一月的萧邦", 226000),
				playlistImportTestHit("b", "3", "夜曲", []string{"周杰伦"}, "精选集", 226000),
			}, nil
		case strings.Contains(q, "查询失败"):
			return nil, errors.New("boom")
		}
		return nil, nil
	}
	a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows))
	st := playlistImportStatsOf(a.playlistImport.rows, a.playlistImport.candidates)
	if st.Matched != 1 || st.Pending != 1 || st.Unmatched != 1 || st.QueryFailed != 1 {
		t.Fatalf("stats %+v", st)
	}
	if st.CandidateHits != 2 || st.Playable != 1 {
		t.Fatalf("candidate/playable split %+v", st)
	}
	// 待确认的不取搜索首项：它没有 chosen。
	for _, r := range a.playlistImport.rows {
		if r.Title == "夜曲" {
			if r.Status != playlistImportPending || r.ChosenSourceKey != "" {
				t.Fatalf("pending row chosen: %+v", r)
			}
			if len(a.playlistImport.candidates[r.Pos]) != 2 {
				t.Fatalf("pending candidates %+v", a.playlistImport.candidates[r.Pos])
			}
		}
		if r.Title == "晴天" && (r.Status != playlistImportMatched || r.ChosenSourceKey != "1") {
			t.Fatalf("matched row %+v", r)
		}
	}
	next()
}

// 6) 人工改选 + 锁定：锁定之后重试/重新匹配不覆盖。
func TestPlaylistMatchChooseAndLock(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n夜曲,周杰伦,十一月的萧邦,226000\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	a.playlistImport.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		return []customsource.Track{
			playlistImportTestHit("a", "2", "夜曲", []string{"周杰伦"}, "十一月的萧邦", 226000),
			playlistImportTestHit("b", "3", "夜曲", []string{"周杰伦"}, "精选集", 226000),
		}, nil
	}
	a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows))
	if a.playlistImport.rows[0].Status != playlistImportPending {
		t.Fatalf("want pending: %+v", a.playlistImport.rows[0])
	}
	next() // the match transaction's reply
	a.playlistImportChoose(1, "b", "3")
	next()
	r := a.playlistImport.rows[0]
	if r.Status != playlistImportMatched || r.ChosenSourceID != "b" || r.ChosenSourceKey != "3" {
		t.Fatalf("choose failed: %+v", r)
	}
	a.playlistImportSetLocked(1, true)
	next()
	if !a.playlistImport.rows[0].Locked {
		t.Fatal("lock not saved")
	}
	// 锁定后，即使匹配结果说 unmatched，也不能覆盖。
	if a.playlistImportApplyOutcomes(a.playlistImport.gen, a.playlistImport.cloudGen,
		[]playlistImportOutcome{{Pos: 1, Status: playlistImportUnmatched}}) {
		// applyOutcomes returns true when gen valid (it filters the pos) - just check unchanged row.
	}
	if a.playlistImport.rows[0].Status != playlistImportMatched || a.playlistImport.rows[0].ChosenSourceKey != "3" {
		t.Fatal("locked row was overwritten")
	}
	if pos := playlistImportUnresolved(a.playlistImport.rows); len(pos) != 0 {
		t.Fatalf("locked row in unresolved: %v", pos)
	}
	if pos := playlistImportRematchable(a.playlistImport.rows); len(pos) != 0 {
		t.Fatalf("locked row in rematchable: %v", pos)
	}
}

// 7) 仅重试未解决项：已匹配的不再请求，同一查询去重。
func TestPlaylistMatchRetryUnresolvedOnly(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手\n晴天,周杰伦\n稻香,周杰伦\n稻香,周杰伦\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	var calls int32
	seen := map[string]bool{}
	var seenMu sync.Mutex
	a.playlistImport.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		atomic.AddInt32(&calls, 1)
		seenMu.Lock()
		seen[q] = true
		seenMu.Unlock()
		return nil, nil
	}
	a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows))
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("queries not deduped: %d (%v)", got, seen)
	}
	// 把晴天标成 matched（模拟已经解决），再重试未解决项只应当查余下的。
	for i := range a.playlistImport.rows {
		if a.playlistImport.rows[i].Title == "晴天" {
			a.playlistImport.rows[i].Status = playlistImportMatched
		}
	}
	atomic.StoreInt32(&calls, 0)
	seen = map[string]bool{}
	a.playlistImportRetryUnresolved()
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("retry unresolved called %d", calls)
	}
	if _, ok := seen["晴天 周杰伦"]; ok {
		t.Fatal("retry touched the matched entry")
	}
	next()
}

// 8) 重导差异：新增 / 删除 / 变化，并保护锁定与人工选择。
func TestPlaylistImportReimportDiff(t *testing.T) {
	rows := []playlistImportRow{
		{Pos: 1, Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000, Status: playlistImportMatched},
		{Pos: 2, Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座", DurationMS: 223000, Status: playlistImportUnmatched},
		{Pos: 3, Title: "七里香", Artists: []string{"周杰伦"}, Album: "七里香", DurationMS: 299000, Status: playlistImportUnmatched},
	}
	next := []playlistimport.Entry{
		{Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000},
		{Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座", DurationMS: 224000},
		{Title: "新歌", Artists: []string{"周杰伦"}, Album: "新专辑", DurationMS: 200000},
	}
	d := playlistImportDiffOf(rows, next)
	if len(d.Added) != 1 || d.Added[0].Title != "新歌" {
		t.Fatalf("added %+v", d.Added)
	}
	if len(d.Removed) != 1 || d.Removed[0].Title != "七里香" {
		t.Fatalf("removed %+v", d.Removed)
	}
	if len(d.Changed) != 1 || d.Changed[0].Pos != 2 || len(d.Changed[0].Fields) != 1 || d.Changed[0].Fields[0] != "duration" {
		t.Fatalf("changed %+v", d.Changed)
	}
	if d.Kept != 1 {
		t.Fatalf("kept %d", d.Kept)
	}

	// 实际重导：保留锁定与人工改选。
	a, nextLib := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	nextLib()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n稻香,周杰伦,魔杰座,223000\n七里香,周杰伦,七里香,299000\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	nextLib()
	id := a.playlistImport.playlistID
	// 把第 3 条人工改选（manual）并锁定第 1 条。
	a.playlistImport.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		if strings.Contains(q, "七里香") {
			return []customsource.Track{playlistImportTestHit("x", "9", "七里香", []string{"周杰伦"}, "七里香", 299000)}, nil
		}
		return nil, nil
	}
	a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows))
	nextLib()
	a.playlistImportChoose(3, "x", "9")
	nextLib()
	a.playlistImportSetLocked(1, true)
	nextLib()
	// 新预览：删掉 3（改选过要保留），改 2 的时长，加新歌。
	newEntries := []playlistimport.Entry{
		{Title: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", DurationMS: 269000},
		{Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座", DurationMS: 224001},
		{Title: "新歌", Artists: []string{"周杰伦"}, Album: "新专辑", DurationMS: 200000},
	}
	old := a.playlistImport.rows
	d2 := playlistImportDiffOf(old, newEntries)
	if len(d2.Added) != 1 || len(d2.Changed) != 1 || len(d2.Removed) != 1 {
		t.Fatalf("diff2 %+v", d2)
	}
	a.playlistImportReimport(id, newEntries)
	nextLib()
	got := a.localPlaylist(id)
	if got == nil || len(got.Tracks) != 4 {
		t.Fatalf("reimport tracks %+v", got)
	}
	var seenTitles []string
	for _, r := range a.playlistImport.rows {
		seenTitles = append(seenTitles, r.Title)
	}
	if strings.Join(seenTitles, ",") != "晴天,稻香,新歌,七里香" {
		t.Fatalf("reimport order %v", seenTitles)
	}
	var keptChosen bool
	for _, r := range a.playlistImport.rows {
		if r.Title == "七里香" && r.ChosenSourceKey == "9" && r.Manual {
			keptChosen = true
		}
		if r.Title == "晴天" && !r.Locked {
			t.Fatal("locked flag lost on reimport")
		}
	}
	if !keptChosen {
		t.Fatal("manual choice lost on reimport")
	}
}

// 9) 1000 首：预览与确认都不丢。
func TestPlaylistImportThousandEntries(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	var b strings.Builder
	b.WriteString("歌名,歌手,专辑,时长\n")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&b, "song-%04d,artist,album,200000\n", i)
	}
	a.openPlaylistImport()
	a.playlistImport.text = b.String()
	if !a.playlistImportPrepare() || a.playlistImport.preview.Count() != 1000 {
		t.Fatalf("preview %d %s", a.playlistImport.preview.Count(), a.playlistImport.previewErr)
	}
	a.playlistImportConfirm()
	next()
	pl := a.localPlaylist(a.playlistImport.playlistID)
	if pl == nil || len(pl.Tracks) != 1000 || pl.Tracks[999].Name != "song-0999" {
		t.Fatalf("confirmed playlist: %d", len(pl.Tracks))
	}
}

// 10) generation 过期就丢弃（切库/切换账号后的迟到响应）。
func TestPlaylistImportGenerationDropsStale(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手\n晴天,周杰伦\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	gen, cloudGen := a.playlistImport.gen, a.playlistImport.cloudGen
	out := []playlistImportOutcome{{Pos: 1, Status: playlistImportMatched, ChosenSourceID: "a", ChosenSourceKey: "1"}}
	if a.playlistImportApplyOutcomes(gen-1, cloudGen, out) {
		t.Fatal("stale gen accepted")
	}
	if a.playlistImportApplyOutcomes(gen, cloudGen+1, out) {
		t.Fatal("stale cloud gen accepted")
	}
	if a.playlistImport.rows[0].Status != playlistImportUnmatched {
		t.Fatal("stale outcome changed the row")
	}
	if !a.playlistImportApplyOutcomes(gen, cloudGen, out) {
		t.Fatal("current gen rejected")
	}
	if a.playlistImport.rows[0].Status != playlistImportMatched {
		t.Fatal("current outcome not applied")
	}
	// 切库/切账号：invalidate 之后旧的 gen 不再接受。
	a.playlistImportInvalidate()
	if a.playlistImportApplyOutcomes(gen, cloudGen, out) {
		t.Fatal("invalidated gen accepted")
	}
	next()
}

// 11) 迁移：v3 → v4 保数据、可重复插入、失败整体回滚、可重迁。
func TestPlaylistImportMigrationAndRollback(t *testing.T) {
	db, path := round2DB(t)
	tr := model.Track{ID: 1, Name: "保留歌", SourceID: "demo", SourceKey: "keep-1"}
	raw, _ := json.Marshal(persistentTrack(tr))
	if _, err := db.Exec("INSERT INTO playlists(id,name) VALUES(7,'旧歌单')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,7,?,?)", "src:10:demo:keep-1", raw); err != nil {
		t.Fatal(err)
	}
	cover2bSetVersion(t, db, 3)
	backup, err := migrateLibrary(db, path)
	if err != nil {
		t.Fatal(err)
	}
	if backup == "" {
		t.Fatal("no pre-migration backup")
	}
	if v := cover2bVersion(t, db); v != librarySchemaVersion {
		t.Fatalf("version %d", v)
	}
	var got []byte
	if err := db.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if string(got) != string(raw) {
		t.Fatal("pre-migration data lost")
	}
	// imported=1 的重复条目允许；imported=0 仍去重。
	if _, err := db.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(7,?,?,1)", "src:10:demo:keep-1", raw); err != nil {
		t.Fatalf("duplicate imported entry refused: %v", err)
	}
	if _, err := db.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(7,?,?,0)", "src:10:demo:keep-1", raw); err == nil {
		t.Fatal("ordinary duplicate accepted")
	}
	if again, err := migrateLibrary(db, path); err != nil || again != "" {
		t.Fatalf("second migrate: %q %v", again, err)
	}

	// 注入失败 → 整体回滚，user_version 仍 3，原数据在。
	db2, path2 := round2DB(t)
	if _, err := db2.Exec("INSERT INTO playlists(id,name) VALUES(7,'旧歌单')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db2.Exec("INSERT INTO entries(seq,playlist,track_key,track) VALUES(1,7,?,?)", "src:10:demo:keep-1", raw); err != nil {
		t.Fatal(err)
	}
	cover2bSetVersion(t, db2, 3)
	libraryImportMigrationHook = func() error { return errors.New("injected") }
	defer func() { libraryImportMigrationHook = nil }()
	b2, err := migrateLibrary(db2, path2)
	if err == nil {
		t.Fatal("injected failure did not fail")
	}
	if b2 == "" {
		t.Fatal("failed migration lost its backup name")
	}
	if v := cover2bVersion(t, db2); v != 3 {
		t.Fatalf("rollback left version %d", v)
	}
	if err := db2.QueryRow("SELECT track FROM entries WHERE seq=1").Scan(&got); err != nil || string(got) != string(raw) {
		t.Fatal("rollback lost data")
	}
	libraryImportMigrationHook = nil
	// 从备份副本重新迁移成功。
	data, err := os.ReadFile(b2)
	if err != nil {
		t.Fatal(err)
	}
	restore := filepath.Join(t.TempDir(), "restore.sqlite")
	if err := os.WriteFile(restore, data, 0600); err != nil {
		t.Fatal(err)
	}
	rdb, err := sql.Open("sqlite", restore)
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()
	rdb.SetMaxOpenConns(1)
	if v := cover2bVersion(t, rdb); v != 3 {
		t.Fatalf("backup version %d", v)
	}
	if _, err := migrateLibrary(rdb, restore); err != nil {
		t.Fatalf("re-migrate backup: %v", err)
	}
}

// 12) 无包 / 来源被禁用时不发请求。
func TestPlaylistImportDisabledSourcesNotQueried(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手\n晴天,周杰伦\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	if a.pl.CustomSources.Load() != nil {
		t.Fatal("expected no manager")
	}
	if out := a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows)); out != nil {
		t.Fatalf("matched without sources: %+v", out)
	}
	if a.playlistImport.searchCalls != 0 {
		t.Fatalf("search called %d times without sources", a.playlistImport.searchCalls)
	}
	if a.playlistImport.rows[0].Status != playlistImportUnmatched {
		t.Fatalf("status %q", a.playlistImport.rows[0].Status)
	}
	// 有一个被禁用的来源：仍不算可搜索来源。
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Name: "禁用源", Type: "http", Endpoint: "http://127.0.0.1:1/resolve", Enabled: false}}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m != nil {
		t.Fatal("disabled source made a manager")
	}
	a.sources.config = cfg
	if names := a.playlistImportEnabledSourceNames(); len(names) != 0 {
		t.Fatalf("disabled source listed: %v", names)
	}
}

// 13) 桥接：detect → read（含分页），以及不可用时的提示。
func TestPlaylistImportBridgeDetectRead(t *testing.T) {
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/playlist/detect":
			json.NewEncoder(w).Encode(map[string]any{
				"links":      []map[string]any{{"platform": "netease", "kind": "playlist", "id": "77", "url": "https://music.163.com/playlist?id=77"}},
				"recognized": true, "platform": "netease", "playlistId": "77", "url": "https://music.163.com/playlist?id=77",
			})
		case "/playlist/read":
			n := reads.Add(1)
			if n == 1 {
				json.NewEncoder(w).Encode(map[string]any{
					"status": "partial", "platform": "netease", "title": "桥接歌单", "total": 2, "fetched": 1,
					"hasMore": true, "nextCursor": "20", "limit": "仅取到 1/2，来源限制", "limitCount": 1,
					"entries": []map[string]any{{"pos": 1, "title": "晴天", "artists": []string{"周杰伦"}, "album": "叶惠美", "durationMs": 269000, "sourceKey": "netease:track:1"}},
				})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"status": "ok", "platform": "netease", "title": "桥接歌单", "total": 2, "fetched": 2,
				"hasMore": false,
				"entries": []map[string]any{{"pos": 2, "title": "稻香", "artists": []string{"周杰伦"}, "album": "魔杰座", "durationMs": 223000, "sourceKey": "netease:track:2"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := newTestApp()
	a.sources.config = customsource.Config{Enabled: true, Sources: []customsource.SourceConfig{{Name: "桥", Type: "http", Endpoint: srv.URL + "/resolve", Enabled: true}}}
	a.openPlaylistImport()
	a.playlistImport.text = "https://music.163.com/playlist?id=77"
	if !a.playlistImportPrepare() {
		t.Fatalf("prepare: %s", a.playlistImport.previewErr)
	}
	if a.playlistImport.preview.Count() != 2 || a.playlistImport.preview.Name != "桥接歌单" {
		t.Fatalf("bridge preview %+v", a.playlistImport.preview)
	}
	if !a.playlistImport.preview.Partial || a.playlistImport.preview.LimitNote == "" {
		t.Fatalf("partial not shown: %+v", a.playlistImport.preview)
	}
	if reads.Load() != 2 {
		t.Fatalf("pages %d", reads.Load())
	}
}

func TestPlaylistImportBridgeUnavailableMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // 关掉 → 连接失败
	a := newTestApp()
	a.sources.config = customsource.Config{Enabled: true, Sources: []customsource.SourceConfig{{Name: "桥", Type: "http", Endpoint: url + "/resolve", Enabled: true}}}
	a.openPlaylistImport()
	a.playlistImport.text = "https://music.163.com/playlist?id=77"
	if a.playlistImportPrepare() {
		t.Fatal("prepare should fail when bridge is down")
	}
	if !strings.Contains(a.playlistImport.previewErr, "未检测到本机音源桥接组件，可使用 CSV/M3U8 文件导入") {
		t.Fatalf("message %q", a.playlistImport.previewErr)
	}
}

// 14) 跨设备同步只用兼容的歌单资料与稳定标识：不出现路径、URL、令牌。
func TestPlaylistImportSyncFieldsStaySafe(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长,平台,曲目id\n晴天,周杰伦,叶惠美,269000,netease,123\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	pl := a.localPlaylist(a.playlistImport.playlistID)
	for _, tr := range pl.Tracks {
		s := shareSong(tr)
		joined := s.Source + s.Key + s.Title + s.Artist + s.Album
		if strings.Contains(joined, "://") || strings.ContainsAny(s.Source+s.Key, "\\?#") {
			t.Fatalf("sync song carries a path/url: %+v", s)
		}
		c := cloud.Change{ID: cloud.ID(), Kind: "add", List: cloud.ID(), Song: s}
		if err := cloud.ValidateChange(c); err != nil {
			t.Fatalf("sync song rejected: %v %+v", err, s)
		}
	}
	// 导入表本身不参与 replica：私有云的共享只有 cloud.Song 的六个字段。
	type songFields struct {
		Source, Key, Title, Artist, Album string
		Duration                          int64
	}
	_ = songFields{}
}

// 15) 先本地：已有曲库里有同一录音时直接命中，不发网络请求。
func TestPlaylistMatchLocalFirst(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	like := model.Track{Name: "晴天", Artists: []model.Artist{{Name: "周杰伦"}}, Duration: 269000, SourceID: "a", SourceKey: "1"}
	a.toggleLike(&like)
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	a.playlistImport.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		t.Fatal("local match should not call the network")
		return nil, nil
	}
	a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows))
	r := a.playlistImport.rows[0]
	if r.Status != playlistImportMatched || r.ChosenSourceID != "a" || r.ChosenSourceKey != "1" {
		t.Fatalf("local match failed: %+v", r)
	}
	if a.playlistImport.searchCalls != 0 {
		t.Fatalf("search called %d times", a.playlistImport.searchCalls)
	}
	next()
}

// 16) 重启后导入状态与候选还在（从表里读回来）。
func TestPlaylistImportRestartPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	a, next := openTestLibrary(t, path)
	next()
	a.openPlaylistImport()
	a.playlistImport.text = "歌名,歌手,专辑,时长\n晴天,周杰伦,叶惠美,269000\n"
	a.playlistImportPrepare()
	a.playlistImportConfirm()
	next()
	a.playlistImport.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("a", "1", "晴天", []string{"周杰伦"}, "叶惠美", 269000)}, nil
	}
	a.playlistImportBeginMatch(playlistImportRematchable(a.playlistImport.rows))
	next()
	id := a.playlistImport.playlistID
	if a.playlistImport.rows[0].Status != playlistImportMatched {
		t.Fatal("not matched before restart")
	}
	a.flushLibrary()

	b, load := openTestLibrary(t, path)
	load()
	if b.localPlaylist(id) == nil {
		t.Fatal("playlist lost on restart")
	}
	b.playlistImportLoad(id)
	load()
	if len(b.playlistImport.rows) != 1 || b.playlistImport.rows[0].Status != playlistImportMatched {
		t.Fatalf("status lost on restart: %+v", b.playlistImport.rows)
	}
	if len(b.playlistImport.candidates[1]) != 1 {
		t.Fatalf("candidates lost: %+v", b.playlistImport.candidates)
	}
}
