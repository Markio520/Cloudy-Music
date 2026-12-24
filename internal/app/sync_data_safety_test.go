package app

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// 这里的用例对应审计条目 SYNC-01～SYNC-04：导入歌单的条目关联、手动加删
// 在重导与同步后的保留、恢复备份后的歌单编号、音乐库来回切换。

func safetyDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	db, path := round2DB(t)
	if _, err := migrateLibrary(db, path); err != nil {
		t.Fatal(err)
	}
	return db, path
}

func safetyDo(t *testing.T, db *sql.DB, c libraryCommand) []model.Playlist {
	t.Helper()
	lists, err := transactLibrary(db, c)
	if err != nil {
		t.Fatalf("%s: %v", c.kind, err)
	}
	return lists
}

func safetyImport(t *testing.T, db *sql.DB, csv string) int64 {
	t.Helper()
	cmd := &playlistImportCommand{Op: "create", Name: "Imported", Kind: "csv"}
	playlistImportRevSave(t, db, cmd, csv)
	return cmd.Playlist
}

func safetyReimport(t *testing.T, db *sql.DB, id int64, csv string) {
	t.Helper()
	playlistImportRevSave(t, db, &playlistImportCommand{Op: "reimport", Playlist: id, Kind: "csv"}, csv)
}

func safetyTracks(t *testing.T, db *sql.DB, id int64) []model.Track {
	t.Helper()
	lists, err := libraryAllRows(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lists {
		if l.ID == id {
			return l.Tracks
		}
	}
	t.Fatalf("playlist %d missing", id)
	return nil
}

func safetyNames(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	return strings.Join(playlistImportSyncTrackNames(safetyTracks(t, db, id)), ",")
}

func safetyTrack(t *testing.T, db *sql.DB, id int64, name string) model.Track {
	t.Helper()
	for _, tr := range safetyTracks(t, db, id) {
		if tr.Name == name {
			return tr
		}
	}
	t.Fatalf("track %q missing from %d", name, id)
	return model.Track{}
}

func safetySong(name string) model.Track {
	tr := round2bTrack("manual-" + name)
	tr.Name = name
	tr.Artists = []model.Artist{{Name: "Someone"}}
	tr.Duration = 200000
	return tr
}

func safetyMatch(pos int, key, title string) playlistImportMatchUpdate {
	return playlistImportMatchUpdate{Pos: pos, Status: playlistImportMatched, Playable: true,
		Candidates: []playlistImportCandidate{{SourceID: "demo", SourceKey: key, Title: title,
			Artists: []string{"Lee"}, Album: "Album", DurationMS: 180000, Playable: true, Score: 900}},
		ChosenSourceID: "demo", ChosenSourceKey: key}
}

func safetyImportCmd(t *testing.T, db *sql.DB, cmd *playlistImportCommand) error {
	t.Helper()
	_, err := transactLibrary(db, libraryCommand{kind: "playlist_import", importCmd: cmd})
	return err
}

// SYNC-01：重新匹配、改选、还原占位三条写入路径都不能改到别的歌。
func TestImportRewriteTouchesOnlyItsOwnEntry(t *testing.T) {
	type rewrite struct {
		name string
		run  func(t *testing.T, db *sql.DB, id int64, pos int)
	}
	rewrites := []rewrite{
		{"match", func(t *testing.T, db *sql.DB, id int64, pos int) {
			if err := safetyImportCmd(t, db, &playlistImportCommand{Op: "match", Playlist: id,
				Matches: []playlistImportMatchUpdate{safetyMatch(pos, "new", "Rematched")}}); err != nil {
				t.Fatal(err)
			}
		}},
		{"reset", func(t *testing.T, db *sql.DB, id int64, pos int) {
			if err := safetyImportCmd(t, db, &playlistImportCommand{Op: "match", Playlist: id,
				Matches: []playlistImportMatchUpdate{{Pos: pos, Status: playlistImportUnmatched}}}); err != nil {
				t.Fatal(err)
			}
		}},
		{"choose", func(t *testing.T, db *sql.DB, id int64, pos int) {
			// 已被移出歌单的条目可以拒绝改选，但不能写到别处。
			_ = safetyImportCmd(t, db, &playlistImportCommand{Op: "choose", Playlist: id, Pos: pos,
				SourceID: "demo", SourceKey: "pick"})
		}},
	}
	for _, rw := range rewrites {
		t.Run(rw.name+"/liked", func(t *testing.T) {
			db, _ := safetyDB(t)
			id := safetyImport(t, db, playlistImportRevMoonSun)
			m := safetyMatch(2, "pick", "Picked")
			m.Status, m.ChosenSourceID, m.ChosenSourceKey = playlistImportPending, "", ""
			playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{m}})
			safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: []model.Track{safetyTrack(t, db, id, "Sun")}})
			round2Like(t, db, safetySong("My Favourite"))
			rw.run(t, db, id, 2)
			if got := safetyNames(t, db, likedCollection); got != "My Favourite" {
				t.Fatalf("liked songs changed: %s", got)
			}
			if got := safetyNames(t, db, id); got != "Moon" {
				t.Fatalf("imported list changed: %s", got)
			}
		})
		t.Run(rw.name+"/other-list", func(t *testing.T) {
			db, _ := safetyDB(t)
			id := safetyImport(t, db, playlistImportRevMoonSun)
			m := safetyMatch(2, "pick", "Picked")
			m.Status, m.ChosenSourceID, m.ChosenSourceKey = playlistImportPending, "", ""
			playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{m}})
			safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: []model.Track{safetyTrack(t, db, id, "Sun")}})
			run := safetyDo(t, db, libraryCommand{kind: "create", name: "跑步", tracks: []model.Track{safetySong("Run")}})[0].ID
			rw.run(t, db, id, 2)
			if got := safetyNames(t, db, run); got != "Run" {
				t.Fatalf("other list changed: %s", got)
			}
		})
		t.Run(rw.name+"/same-list-reused-row", func(t *testing.T) {
			db, _ := safetyDB(t)
			id := safetyImport(t, db, playlistImportRevMoonSun)
			m := safetyMatch(2, "pick", "Picked")
			m.Status, m.ChosenSourceID, m.ChosenSourceKey = playlistImportPending, "", ""
			playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{m}})
			safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: []model.Track{safetyTrack(t, db, id, "Sun")}})
			safetyDo(t, db, libraryCommand{kind: "add", id: id, tracks: []model.Track{safetySong("Added")}})
			rw.run(t, db, id, 2)
			if got := safetyNames(t, db, id); got != "Moon,Added" {
				t.Fatalf("hand-added song changed: %s", got)
			}
		})
	}
}

// SYNC-01：旧版本已经写进库里的失效行号（不经过本次的清理）也不能写错歌。
func TestImportStaleLinkFromOlderVersionIsNotWritten(t *testing.T) {
	db, _ := safetyDB(t)
	id := safetyImport(t, db, playlistImportRevMoonSun)
	round2Like(t, db, safetySong("My Favourite"))
	var liked int64
	if err := db.QueryRow("SELECT seq FROM entries WHERE playlist=?", likedCollection).Scan(&liked); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM entries WHERE playlist=? AND seq=(SELECT entry_seq FROM playlist_import_entries WHERE playlist=? AND pos=2)", id, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE playlist_import_entries SET entry_seq=? WHERE playlist=? AND pos=2", liked, id); err != nil {
		t.Fatal(err)
	}
	playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{safetyMatch(2, "new", "Rematched")}})
	if got := safetyNames(t, db, likedCollection); got != "My Favourite" {
		t.Fatalf("liked songs changed: %s", got)
	}
}

// SYNC-01 情形 2：拖动后只改目标条目，顺序与另一首都不变。
func TestImportRematchAfterReorder(t *testing.T) {
	db, _ := safetyDB(t)
	id := safetyImport(t, db, playlistImportRevMoonSun)
	tracks := safetyTracks(t, db, id)
	safetyDo(t, db, libraryCommand{kind: "reorder", id: id, tracks: []model.Track{tracks[1], tracks[0]}})
	playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{safetyMatch(1, "moon2", "Moon2")}})
	if got := safetyNames(t, db, id); got != "Sun,Moon2" {
		t.Fatalf("after reorder: %s", got)
	}
	playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{safetyMatch(2, "sun2", "Sun2")}})
	if got := safetyNames(t, db, id); got != "Sun2,Moon2" {
		t.Fatalf("second rematch: %s", got)
	}
}

// SYNC-01 情形 3：删歌并同步后重新匹配被删的那首，剩下的歌不变。
func TestImportRematchAfterRemoveAndSync(t *testing.T) {
	db, _ := safetyDB(t)
	_, dev := round2Cloud(t)
	id := safetyImport(t, db, playlistImportRevMoonSun)
	repairSync(t, db, dev)
	safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: []model.Track{safetyTrack(t, db, id, "Moon")}})
	repairSync(t, db, dev)
	playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{safetyMatch(1, "moon2", "Moon2")}})
	if got := safetyNames(t, db, id); got != "Sun" {
		t.Fatalf("remaining song changed: %s", got)
	}
	playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{safetyMatch(2, "sun2", "Sun2")}})
	if got := safetyNames(t, db, id); got != "Sun2" {
		t.Fatalf("own row no longer matches: %s", got)
	}
}

// 撤销删除后，条目重新关联，仍可匹配。
func TestImportUndoRemoveRestoresLink(t *testing.T) {
	db, _ := safetyDB(t)
	id := safetyImport(t, db, playlistImportRevMoonSun)
	before := safetyTracks(t, db, id)
	safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: []model.Track{before[0]}})
	safetyDo(t, db, libraryCommand{kind: "undo_remove", id: id, tracks: []model.Track{before[0]}, original: before})
	playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{safetyMatch(1, "moon2", "Moon2")}})
	if got := safetyNames(t, db, id); got != "Moon2,Sun" {
		t.Fatalf("after undo: %s", got)
	}
}

// 用户给导入条目换了来源（relink）后，仍可在管理页改选回来。
func TestImportChooseAfterRelink(t *testing.T) {
	db, _ := safetyDB(t)
	id := safetyImport(t, db, playlistImportRevMoonSun)
	playlistImportRevRun(t, db, &playlistImportCommand{Op: "match", Playlist: id, Matches: []playlistImportMatchUpdate{safetyMatch(1, "a", "Moon")}})
	safetyDo(t, db, libraryCommand{kind: "relink", tracks: []model.Track{safetyTrack(t, db, id, "Moon")}, relinkTarget: safetySong("Moon other")})
	if got := safetyNames(t, db, id); got != "Moon other,Sun" {
		t.Fatalf("relink: %s", got)
	}
	if err := safetyImportCmd(t, db, &playlistImportCommand{Op: "choose", Playlist: id, Pos: 1, SourceID: "demo", SourceKey: "a"}); err != nil {
		t.Fatal(err)
	}
	if got := safetyNames(t, db, id); got != "Moon,Sun" {
		t.Fatalf("choose after relink: %s", got)
	}
}

// SYNC-02 情形 4：单机重导保留手动加的歌，不恢复手动删的歌。
func TestImportReimportKeepsManualEdits(t *testing.T) {
	db, _ := safetyDB(t)
	id := safetyImport(t, db, playlistImportRevMoonSun)
	safetyDo(t, db, libraryCommand{kind: "add", id: id, tracks: []model.Track{safetySong("Added")}})
	safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: []model.Track{safetyTrack(t, db, id, "Moon")}})
	for i := 0; i < 3; i++ {
		safetyReimport(t, db, id, playlistImportRevMoonSun+"Star,Lee,Album,170000\n")
		if got := safetyNames(t, db, id); got != "Sun,Star,Added" {
			t.Fatalf("reimport %d: %s", i+1, got)
		}
	}
	// 文件里去掉的导入条目照常删除，手动加的仍在。
	safetyReimport(t, db, id, "Star,Lee,Album,170000\n")
	if got := safetyNames(t, db, id); got != "Star,Added" {
		t.Fatalf("shrunk reimport: %s", got)
	}
}

// 先手动加了一首，之后导入文件里也出现同一首：不重复，也不因以后重导被删。
func TestImportReimportClaimsManualSong(t *testing.T) {
	db, _ := safetyDB(t)
	id := safetyImport(t, db, playlistImportRevMoonSun)
	star := safetySong("Star")
	star.Artists = []model.Artist{{Name: "Lee"}}
	star.Duration = 170000
	safetyDo(t, db, libraryCommand{kind: "add", id: id, tracks: []model.Track{star}})
	safetyReimport(t, db, id, playlistImportRevMoonSun+"Star,Lee,Album,170000\n")
	if got := safetyNames(t, db, id); got != "Moon,Sun,Star" {
		t.Fatalf("claimed: %s", got)
	}
	safetyReimport(t, db, id, playlistImportRevMoonSun)
	if got := safetyTracks(t, db, id); len(got) != 3 || got[2].SourceKey != star.SourceKey {
		t.Fatalf("hand-added song lost: %+v", got)
	}
}

// 预览差异要说明已移除的条目不会恢复。
func TestImportDiffCountsRemovedRows(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\n" + playlistImportRevMoonSun
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	id := s.playlistID
	a.changeLibrary(libraryCommand{kind: "remove", id: id, tracks: a.localPlaylist(id).Tracks[:1]})
	next()
	a.openPlaylistImportManage(id)
	next()
	if len(s.rows) != 1 || s.rows[0].Title != "Sun" || len(s.removed) != 1 {
		t.Fatalf("rows=%+v removed=%+v", s.rows, s.removed)
	}
	d := playlistImportDiffFor(s.rows, s.removed, []playlistimport.Entry{
		{Pos: 1, Title: "Moon", Artists: []string{"Lee"}, Album: "Album", DurationMS: 180000},
		{Pos: 2, Title: "Sun", Artists: []string{"Lee"}, Album: "Album", DurationMS: 210000},
	})
	if d.Skipped != 1 || len(d.Added) != 0 || d.Kept != 1 {
		t.Fatalf("diff=%+v", d)
	}
}

type safetyPair struct {
	a, b   *sql.DB
	da, db cloud.Device
	ida    int64
	srv    *cloud.Server
}

func newSafetyPair(t *testing.T) *safetyPair {
	t.Helper()
	p := &safetyPair{}
	p.a, _ = safetyDB(t)
	p.b, _ = safetyDB(t)
	p.srv, p.da = round2Cloud(t)
	p.db = round2bPair(t, p.srv)
	p.ida = safetyImport(t, p.a, playlistImportRevMoonSun)
	return p
}

func safetyFind(t *testing.T, lists []model.Playlist) int64 {
	t.Helper()
	pl := round2bFindList(lists, "Imported")
	if pl == nil {
		t.Fatal("imported list missing")
	}
	return pl.ID
}

// rounds 交替同步多轮：两端内容固定为 want，云端不再产生新的增删与顺序。
func (p *safetyPair) rounds(t *testing.T, want string) {
	t.Helper()
	repairSync(t, p.a, p.da)
	idb := safetyFind(t, repairSync(t, p.b, p.db))
	repairSync(t, p.a, p.da)
	changes := len(round2Changes(t, p.da))
	order := round2State(t, p.a).OrderRevision
	for i := 0; i < 4; i++ {
		repairSync(t, p.b, p.db)
		repairSync(t, p.a, p.da)
		if got := safetyNames(t, p.a, p.ida); got != want {
			t.Fatalf("round %d A: %s, want %s", i+1, got, want)
		}
		if got := safetyNames(t, p.b, idb); got != want {
			t.Fatalf("round %d B: %s, want %s", i+1, got, want)
		}
		if n := len(round2Changes(t, p.da)); n != changes {
			t.Fatalf("round %d: cloud changes kept growing: %d -> %d", i+1, changes, n)
		}
		if n := round2State(t, p.a).OrderRevision; n != order {
			t.Fatalf("round %d: order kept changing: %d -> %d", i+1, order, n)
		}
	}
}

// SYNC-02 情形 1、2：新设备首次同步得到当前成员，之后多轮不反复。
func TestImportSyncNewDeviceKeepsManualEdits(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		edit       func(t *testing.T, p *safetyPair)
	}{
		{"add", "Moon,Sun,Added", func(t *testing.T, p *safetyPair) {
			safetyDo(t, p.a, libraryCommand{kind: "add", id: p.ida, tracks: []model.Track{safetySong("Added")}})
		}},
		{"remove", "Sun", func(t *testing.T, p *safetyPair) {
			safetyDo(t, p.a, libraryCommand{kind: "remove", id: p.ida, tracks: []model.Track{safetyTrack(t, p.a, p.ida, "Moon")}})
		}},
		{"both", "Moon,Added", func(t *testing.T, p *safetyPair) {
			safetyDo(t, p.a, libraryCommand{kind: "add", id: p.ida, tracks: []model.Track{safetySong("Added")}})
			safetyDo(t, p.a, libraryCommand{kind: "remove", id: p.ida, tracks: []model.Track{safetyTrack(t, p.a, p.ida, "Sun")}})
		}},
		{"matched", "Moon Live,Sun,Added", func(t *testing.T, p *safetyPair) {
			playlistImportRevRun(t, p.a, &playlistImportCommand{Op: "match", Playlist: p.ida, Matches: []playlistImportMatchUpdate{safetyMatch(1, "m", "Moon Live")}})
			safetyDo(t, p.a, libraryCommand{kind: "add", id: p.ida, tracks: []model.Track{safetySong("Added")}})
		}},
	} {
		for _, syncedFirst := range []bool{false, true} {
			name := tc.name
			if syncedFirst {
				name += "/synced-first"
			}
			t.Run(name, func(t *testing.T) {
				p := newSafetyPair(t)
				if syncedFirst {
					repairSync(t, p.a, p.da)
				}
				tc.edit(t, p)
				p.rounds(t, tc.want)
			})
		}
	}
}

// 两端都已有歌单时，一端的增删要到达另一端，且不会被另一端传回来。
func TestImportSyncExistingPeersPropagateEdits(t *testing.T) {
	p := newSafetyPair(t)
	repairSync(t, p.a, p.da)
	idb := safetyFind(t, repairSync(t, p.b, p.db))
	safetyDo(t, p.a, libraryCommand{kind: "remove", id: p.ida, tracks: []model.Track{safetyTrack(t, p.a, p.ida, "Moon")}})
	safetyDo(t, p.b, libraryCommand{kind: "add", id: idb, tracks: []model.Track{safetySong("Added")}})
	p.rounds(t, "Sun,Added")
}

// SYNC-02 情形 3：甲重新导入，乙手动加的歌两端都还在；甲删过的歌不复活。
func TestImportSyncReimportKeepsPeerManualEdits(t *testing.T) {
	p := newSafetyPair(t)
	repairSync(t, p.a, p.da)
	idb := safetyFind(t, repairSync(t, p.b, p.db))
	safetyDo(t, p.b, libraryCommand{kind: "add", id: idb, tracks: []model.Track{safetySong("Added")}})
	safetyDo(t, p.b, libraryCommand{kind: "remove", id: idb, tracks: []model.Track{safetyTrack(t, p.b, idb, "Moon")}})
	repairSync(t, p.b, p.db)
	repairSync(t, p.a, p.da)
	safetyReimport(t, p.a, p.ida, playlistImportRevMoonSun+"Star,Lee,Album,170000\n")
	p.rounds(t, "Sun,Star,Added")
	// 乙再重导一次也一样。
	safetyReimport(t, p.b, idb, playlistImportRevMoonSun+"Star,Lee,Album,170000\n")
	p.rounds(t, "Sun,Star,Added")
}

// 一端的匹配结果要替换另一端的占位曲，不能两份并存；之后双方仍能改选自己的条目。
func TestImportSyncMatchReplacesPeerPlaceholder(t *testing.T) {
	p := newSafetyPair(t)
	repairSync(t, p.a, p.da)
	idb := safetyFind(t, repairSync(t, p.b, p.db))
	playlistImportRevRun(t, p.b, &playlistImportCommand{Op: "match", Playlist: idb, Matches: []playlistImportMatchUpdate{safetyMatch(1, "m", "Moon")}})
	p.rounds(t, "Moon,Sun")
	tr := safetyTracks(t, p.a, p.ida)
	if tr[0].SourceKey != "m" {
		t.Fatalf("A still has the placeholder: %+v", tr[0])
	}
	// 甲端第 1 条现在就是这首歌，重导后仍只有一份。
	safetyReimport(t, p.a, p.ida, playlistImportRevMoonSun)
	p.rounds(t, "Moon,Sun")
}

// 一端拖动导入歌单后，顺序到达另一端，不来回翻转。
func TestImportSyncReorderConverges(t *testing.T) {
	p := newSafetyPair(t)
	repairSync(t, p.a, p.da)
	idb := safetyFind(t, repairSync(t, p.b, p.db))
	tr := safetyTracks(t, p.b, idb)
	safetyDo(t, p.b, libraryCommand{kind: "reorder", id: idb, tracks: []model.Track{tr[1], tr[0]}})
	repairSync(t, p.b, p.db)
	p.rounds(t, "Sun,Moon")
}

// SYNC-03：用真实的备份与恢复函数，换新曲库恢复后新建的歌单不能消失。
func TestRestoredTombstoneDoesNotDeleteNewPlaylist(t *testing.T) {
	src, path := safetyDB(t)
	_, dev := round2Cloud(t)
	safetyDo(t, src, libraryCommand{kind: "create", name: "一", tracks: []model.Track{safetySong("One")}})
	two := safetyDo(t, src, libraryCommand{kind: "create", name: "二", tracks: []model.Track{safetySong("Two")}})[0].ID
	repairSync(t, src, dev)
	safetyDo(t, src, libraryCommand{kind: "delete", id: two})
	repairSync(t, src, dev)
	for _, old := range []bool{false, true} {
		if old {
			// 旧版本留下的记录：已删除标记仍带着本地编号。
			r := round2State(t, src)
			for _, l := range r.Lists {
				if l.Deleted {
					l.Local = two
				}
			}
			round2StateWrite(t, src, r)
		}
		snap, err := backupLibrary(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		dst, dstPath := safetyDB(t)
		if _, err := restoreLocalBackupOnDB(dst, filepath.Dir(dstPath), snap, ""); err != nil {
			t.Fatal(err)
		}
		both := libraryScope(1)
		plan, err := prepareScopedSyncPlan(dst, dev, false, 0, &both)
		if err != nil {
			t.Fatal(err)
		}
		if err := executeSyncPlan(t.Context(), plan); err != nil {
			t.Fatal(err)
		}
		if _, err := commitSyncPlan(dst, plan, false); err != nil {
			t.Fatal(err)
		}
		fresh := safetyDo(t, dst, libraryCommand{kind: "create", name: "新歌单", tracks: []model.Track{safetySong("Fresh")}})[0].ID
		if fresh <= two {
			t.Errorf("old=%v: restored library reused playlist id %d", old, fresh)
		}
		for i := 0; i < 2; i++ {
			repairSync(t, dst, dev)
			if got := safetyNames(t, dst, fresh); got != "Fresh" {
				t.Fatalf("old=%v: new playlist lost: %s", old, got)
			}
		}
		if !round2HasKey(round2Changes(t, dev), safetySong("Fresh").SourceKey) {
			t.Fatalf("old=%v: new playlist never uploaded", old)
		}
		safetyDo(t, dst, libraryCommand{kind: "delete", id: fresh})
		repairSync(t, dst, dev)
	}
}

// SYNC-03：编号已经撞上旧标记的库（没有经过恢复函数的修正）也不丢歌单。
func TestReusedPlaylistIDSurvivesOldTombstone(t *testing.T) {
	db, _ := safetyDB(t)
	_, dev := round2Cloud(t)
	repairSync(t, db, dev)
	id := safetyDo(t, db, libraryCommand{kind: "create", name: "新歌单", tracks: []model.Track{safetySong("Fresh")}})[0].ID
	r := round2State(t, db)
	r.Lists[cloud.ID()] = &sharedList{Local: id, Name: "旧歌单", Deleted: true, Confirmed: true}
	round2StateWrite(t, db, r)
	repairSync(t, db, dev)
	repairSync(t, db, dev)
	if got := safetyNames(t, db, id); got != "Fresh" {
		t.Fatalf("playlist changed: %s", got)
	}
}

// SYNC-04：在两个云端库之间来回切换，歌单不越来越多，也不删任何一边的内容。
func TestSwitchLibrariesDoesNotMultiplyPlaylists(t *testing.T) {
	db, _ := safetyDB(t)
	_, one := round2Cloud(t)
	_, two := round2Cloud(t)
	safetyDo(t, db, libraryCommand{kind: "create", name: "跑步", tracks: []model.Track{safetySong("Run")}})
	repairSync(t, db, one)
	for i, dev := range []cloud.Device{two, one, two, one, two} {
		if _, err := switchLibraryCtx(t.Context(), db, dev); err != nil {
			t.Fatal(err)
		}
		repairSync(t, db, dev)
		lists, err := libraryAllRows(db)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, l := range lists {
			if l.ID > 0 {
				names = append(names, l.Name)
			}
		}
		if !slices.Equal(names, []string{"跑步"}) {
			t.Fatalf("switch %d: %v", i+1, names)
		}
		if n := round2bCountKind(round2Changes(t, dev), "create"); n != 1 {
			t.Fatalf("switch %d: cloud has %d creates", i+1, n)
		}
	}
	// 在库二期间改名、加歌、删另一张歌单，回到库一后合并，不删除库一内容。
	pl := round2bFindList(mustRows(t, db), "跑步")
	safetyDo(t, db, libraryCommand{kind: "add", id: pl.ID, tracks: []model.Track{safetySong("More")}})
	safetyDo(t, db, libraryCommand{kind: "rename", id: pl.ID, name: "晨跑"})
	repairSync(t, db, two)
	if _, err := switchLibraryCtx(t.Context(), db, one); err != nil {
		t.Fatal(err)
	}
	repairSync(t, db, one)
	if got := safetyNames(t, db, pl.ID); got != "Run,More" {
		t.Fatalf("merged tracks: %s", got)
	}
	if round2bFindList(mustRows(t, db), "晨跑") == nil || round2bCountKind(round2Changes(t, one), "delete") != 0 {
		t.Fatal("rename lost or cloud content deleted")
	}
}

func mustRows(t *testing.T, db *sql.DB) []model.Playlist {
	t.Helper()
	lists, err := libraryAllRows(db)
	if err != nil {
		t.Fatal(err)
	}
	return lists
}

// SYNC-05：多张大歌单的顺序按字节分批；单张超限的只标出这一张，其余照常。
func TestLargeOrderDoesNotBlockSync(t *testing.T) {
	big := func(prefix string, n int) []model.Track {
		out := make([]model.Track, n)
		for i := range out {
			out[i] = round2bTrack(prefix + strings.Repeat("k", 480) + itoaTest(i))
		}
		return out
	}
	swap := func(tracks []model.Track) []model.Track {
		out := slices.Clone(tracks)
		out[0], out[1] = out[1], out[0]
		return out
	}
	db, _ := safetyDB(t)
	_, dev := round2Cloud(t)
	var ids []int64
	for _, p := range []string{"a", "b", "c"} {
		ids = append(ids, safetyDo(t, db, libraryCommand{kind: "create", name: p, tracks: big(p, 1500)})[0].ID)
	}
	huge := safetyDo(t, db, libraryCommand{kind: "create", name: "huge", tracks: big("h", 4500)})[0].ID
	for i := 0; i < 2; i++ {
		repairSync(t, db, dev)
	}
	for _, id := range ids {
		safetyDo(t, db, libraryCommand{kind: "reorder", id: id, tracks: swap(safetyTracks(t, db, id))})
	}
	repairSync(t, db, dev)
	if n := pendingSyncCount(db); n != 0 {
		t.Fatalf("pending after split upload: %d", n)
	}
	want := swap(safetyTracks(t, db, huge))
	safetyDo(t, db, libraryCommand{kind: "reorder", id: huge, tracks: want})
	round2Like(t, db, safetySong("Fav"))
	before := round2State(t, db).Revision
	for i := 0; i < 2; i++ {
		_, err := syncLibrary(db, dev)
		var blocked *syncBlockedError
		if !errors.As(err, &blocked) || !strings.Contains(err.Error(), "huge") {
			t.Fatalf("oversized order: %v", err)
		}
		if n := pendingSyncCount(db); n != 0 {
			t.Fatalf("pending stuck at %d", n)
		}
		if got := safetyTracks(t, db, huge); got[0].SourceKey != want[0].SourceKey || len(got) != len(want) {
			t.Fatal("local order lost")
		}
	}
	if round2State(t, db).Revision <= before || !round2HasKey(round2Changes(t, dev), safetySong("Fav").SourceKey) {
		t.Fatal("other changes were held back")
	}
}
