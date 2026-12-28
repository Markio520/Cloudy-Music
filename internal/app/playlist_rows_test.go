package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 一张导入歌单里同一首歌可以有多份。每份的歌词、来源覆盖和锁定都不同，
// 用来分辨拖动、撤销和同步之后哪一份到了哪里。

const rowsABA = "Aaa,Lee,X,180\nBbb,Lee,X,180\nAaa,Lee,X,180\n"

// rowsDB 建一张导入歌单，第 n 条的歌词是 Ln、来源覆盖是 pn，第 1 条锁定。
// 后建的歌单占住更大的行号，之后整张重写时行号一定会变。
func rowsDB(t *testing.T, csv string) (db *sql.DB, path string, id int64) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "library.sqlite")
	db, err := library.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := library.Migrate(db, path, nil); err != nil {
		t.Fatal(err)
	}
	id = safetyImport(t, db, csv)
	safetyDo(t, db, libraryCommand{kind: "create", name: "其他", tracks: []model.Track{safetySong("Other")}})
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rows, err := readPlaylistImportRows(tx, id)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := readPlaylistImportStoredTx(tx, id)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		tr := stored[i].track()
		tr.CustomLyrics, tr.PinnedSource = fmt.Sprintf("L%d", r.Pos), fmt.Sprintf("p%d", r.Pos)
		raw, _ := json.Marshal(tr)
		if _, err := tx.Exec("UPDATE entries SET track=? WHERE seq=?", raw, stored[i].seq); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec("UPDATE playlist_import_entries SET locked=1 WHERE playlist=? AND pos=1", id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return db, path, id
}

// rowsStored 读出歌单各行：歌名、歌词、来源覆盖，以及关联到它的导入条目。
func rowsStored(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rows, err := readPlaylistImportRows(tx, id)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := readPlaylistImportStoredTx(tx, id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range stored {
		tr, link := e.track(), "-"
		for _, r := range rows {
			if r.EntrySeq == e.seq {
				link = fmt.Sprintf("#%d", r.Pos)
				if r.Locked {
					link += "锁"
				}
			}
		}
		out = append(out, tr.Name[:1]+strings.TrimPrefix(tr.CustomLyrics, "L")+tr.PinnedSource+link)
	}
	return strings.Join(out, " ")
}

func rowsShown(tracks []model.Track) string {
	var out []string
	for _, tr := range tracks {
		out = append(out, tr.Name[:1]+strings.TrimPrefix(tr.CustomLyrics, "L"))
	}
	return strings.Join(out, " ")
}

func rowsApp(t *testing.T, path string, id int64) (*app, func(), *ui.Tester) {
	t.Helper()
	a, next := openTestLibrary(t, path)
	next()
	a.settings, a.restored, a.motion = defaultSettings(), true, motionOff
	a.settings.Motion = "off"
	a.route = route{page: pagePlaylist, id: id}
	a.startOrder(a.localPlaylist(id))
	tt := ui.NewTester(a.view, 1200, 900)
	for range 6 {
		settle(tt)
	}
	return a, next, tt
}

// rowsLift 提起第 from 行并移到第 to 行的位置，不松手；返回松手的动作。
func rowsLift(t *testing.T, a *app, tt *ui.Tester, from, to int) (x, y float32) {
	t.Helper()
	b, ok := tt.Find("Bbb")
	at := -1
	for i, tr := range a.localPlaylist(a.route.id).Tracks {
		if tr.Name == "Bbb" {
			at = i
		}
	}
	if !ok || at < 0 {
		t.Fatalf("no row to measure from: %q", tt.Texts())
	}
	x = b.X + 4
	start := b.Y + b.H/2 + float32(from-at)*songRowH
	y = start + float32(to-from)*songRowH
	tt.Press(x, start)
	tt.Move(x, start+10)
	for k := 1; k <= 4; k++ {
		tt.Move(x, start+(y-start)*float32(k)/4)
	}
	tt.Frame()
	tt.Frame()
	if !a.songDrag.moving() {
		t.Fatal("the row did not lift")
	}
	return x, y
}

func rowsDrag(t *testing.T, a *app, tt *ui.Tester, from, to int) {
	t.Helper()
	x, y := rowsLift(t, a, tt, from, to)
	tt.Release(x, y)
	settle(tt)
}

// 界面拖动、写库、重新打开，三处的顺序一致，每一行带着自己的资料。
func TestDragRepeatedSongRows(t *testing.T) {
	for _, tc := range []struct {
		name, csv    string
		from, to     int
		choose       string // 先选中这首（各份一起选中）
		shown, saved string
	}{
		{"对照：三首都不同", "Aaa,Lee,X,180\nBbb,Lee,X,180\nCcc,Lee,X,180\n", 1, 2, "",
			"A1 C3 B2", "A1p1#1锁 C3p3#3 B2p2#2"},
		{"唯一的B到末尾", rowsABA, 1, 2, "", "A1 A3 B2", "A1p1#1锁 A3p3#3 B2p2#2"},
		{"第一份A到末尾", rowsABA, 0, 2, "", "B2 A3 A1", "B2p2#2 A3p3#3 A1p1#1锁"},
		{"第一份A下移一行", rowsABA, 0, 1, "", "B2 A1 A3", "B2p2#2 A1p1#1锁 A3p3#3"},
		{"第二份A到开头", rowsABA, 2, 0, "", "A3 A1 B2", "A3p3#3 A1p1#1锁 B2p2#2"},
		{"选中的两份A一起到末尾", rowsABA + "Ccc,Lee,X,180\n", 0, 3, "Aaa",
			"B2 C4 A1 A3", "B2p2#2 C4p4#4 A1p1#1锁 A3p3#3"},
		{"选中多份时单独拖B", rowsABA, 1, 0, "Aaa", "B2 A1 A3", "B2p2#2 A1p1#1锁 A3p3#3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, path, id := rowsDB(t, tc.csv)
			a, next, tt := rowsApp(t, path, id)
			if tc.choose != "" {
				for i, tr := range a.localPlaylist(id).Tracks {
					if tr.Name == tc.choose {
						a.clickBatch(a.localPlaylist(id).Tracks, i, 0)
						break
					}
				}
				settle(tt)
			}
			rowsDrag(t, a, tt, tc.from, tc.to)
			if got := rowsShown(a.localPlaylist(id).Tracks); got != tc.shown {
				t.Fatalf("shown %s, want %s (toast %q)", got, tc.shown, a.toast)
			}
			next()
			if got := rowsShown(a.localPlaylist(id).Tracks); got != tc.shown {
				t.Errorf("after the write %s", got)
			}
			if got := rowsStored(t, db, id); got != tc.saved {
				t.Errorf("stored %s, want %s", got, tc.saved)
			}
			again, load := openTestLibrary(t, path)
			load()
			if got := rowsShown(again.localPlaylist(id).Tracks); got != tc.shown {
				t.Errorf("reopened %s", got)
			}
		})
	}
}

// 连着拖两次，第二次在第一次写完之前发出，也各自落到正确的行。
func TestDragRepeatedSongTwiceQueued(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	a, next, tt := rowsApp(t, path, id)
	rowsDrag(t, a, tt, 0, 2) // B2 A3 A1
	rowsDrag(t, a, tt, 1, 0) // A3 B2 A1
	next()
	next()
	if got := rowsShown(a.localPlaylist(id).Tracks); got != "A3 B2 A1" {
		t.Errorf("shown %s", got)
	}
	if got := rowsStored(t, db, id); got != "A3p3#3 B2p2#2 A1p1#1锁" {
		t.Errorf("stored %s", got)
	}
}

func TestDragRepeatedSongCancelled(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	a, _, tt := rowsApp(t, path, id)
	x, y := rowsLift(t, a, tt, 0, 2)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Release(x, y)
	settle(tt)
	if got := rowsShown(a.localPlaylist(id).Tracks); got != "A1 B2 A3" || a.library.dragSeq != 0 {
		t.Errorf("shown %s, %d moves sent", got, a.library.dragSeq)
	}
	if got := rowsStored(t, db, id); got != "A1p1#1锁 B2p2#2 A3p3#3" {
		t.Errorf("stored %s", got)
	}
}

func TestDragRepeatedSongWriteFails(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	a, next, tt := rowsApp(t, path, id)
	for _, on := range []string{"INSERT", "UPDATE"} {
		if _, err := db.Exec("CREATE TRIGGER full_" + on + " BEFORE " + on + " ON entries BEGIN SELECT RAISE(ABORT,'disk full'); END"); err != nil {
			t.Fatal(err)
		}
	}
	rowsDrag(t, a, tt, 0, 2)
	if got := rowsShown(a.localPlaylist(id).Tracks); got != "B2 A3 A1" {
		t.Fatalf("preview %s", got)
	}
	next()
	if got := rowsShown(a.localPlaylist(id).Tracks); got != "A1 B2 A3" || !strings.Contains(a.toast, "未能保存歌单顺序") {
		t.Errorf("shown %s, toast %q", got, a.toast)
	}
	if got := rowsStored(t, db, id); got != "A1p1#1锁 B2p2#2 A3p3#3" {
		t.Errorf("stored %s", got)
	}
}

// 手还没松，同步换了歌单内容：放弃这次拖动并说明，之后可以重新拖。
func TestDragMeetsSyncedChange(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	a, next, tt := rowsApp(t, path, id)
	x, y := rowsLift(t, a, tt, 0, 2)
	added := safetySong("Ccc")
	added.CustomLyrics, added.PinnedSource = "L9", "p9"
	lists := safetyDo(t, db, libraryCommand{kind: "add", id: id, tracks: []model.Track{added}})
	*a.localPlaylist(id) = lists[0]
	a.library.revision++
	tt.Frame()
	tt.Move(x, y-4)
	tt.Frame()
	tt.Release(x, y-4)
	settle(tt)
	if a.library.dragSeq != 0 || !tt.HasText("歌单已更新，请重新调整顺序") {
		t.Fatalf("%d moves sent, no reason shown: %q", a.library.dragSeq, tt.Texts())
	}
	if got := rowsStored(t, db, id); got != "A1p1#1锁 B2p2#2 A3p3#3 C9p9-" {
		t.Fatalf("stored %s", got)
	}
	rowsDrag(t, a, tt, 0, 2)
	next()
	if got := rowsStored(t, db, id); got != "B2p2#2 A3p3#3 A1p1#1锁 C9p9-" {
		t.Errorf("dragged again: %s", got)
	}
}

// 行数没变、只是两份 A 换了位置，歌曲标识看不出区别，也要放弃。
func TestDragMeetsTradedCopies(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	a, _, tt := rowsApp(t, path, id)
	x, y := rowsLift(t, a, tt, 0, 2)
	pl := a.localPlaylist(id)
	pl.Tracks = []model.Track{pl.Tracks[2], pl.Tracks[1], pl.Tracks[0]}
	tt.Release(x, y) // 新列表还没画出来就松手
	settle(tt)
	if a.library.dragSeq != 0 || a.songDrag.on || !tt.HasText("歌单已更新，请重新调整顺序") {
		t.Fatalf("%d moves sent, %q", a.library.dragSeq, tt.Texts())
	}
	if got := rowsStored(t, db, id); got != "A1p1#1锁 B2p2#2 A3p3#3" {
		t.Errorf("stored %s", got)
	}
}

// 只有歌曲资料刷新、各行没变时，拖动照常完成，并保留新资料。
func TestDragSurvivesMetadataRefresh(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	a, next, tt := rowsApp(t, path, id)
	x, y := rowsLift(t, a, tt, 0, 2)
	if _, err := db.Exec(`UPDATE entries SET track=json_set(CAST(track AS TEXT),'$.al.name','新专辑') WHERE playlist=?`, id); err != nil {
		t.Fatal(err)
	}
	for _, pl := range safetyDo(t, db, libraryCommand{kind: "load"}) {
		if pl.ID == id {
			*a.localPlaylist(id) = pl
		}
	}
	tt.Frame()
	tt.Release(x, y)
	settle(tt)
	next()
	if got := rowsStored(t, db, id); got != "B2p2#2 A3p3#3 A1p1#1锁" {
		t.Errorf("stored %s", got)
	}
	for _, tr := range safetyTracks(t, db, id) {
		if tr.Album.Name != "新专辑" {
			t.Errorf("metadata rolled back: %+v", tr.Album)
		}
	}
}

// 界面还没收到的改动：写入时核对出来，不覆盖，换上库里的顺序并说明。
func TestDragStaleRowsRefused(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	a, next, tt := rowsApp(t, path, id)
	// 两份 A 的歌词在库里换了位置：歌曲标识逐行相同，只有行的资料不同。
	if _, err := db.Exec(`UPDATE entries SET track=json_set(CAST(track AS TEXT),'$.customLyrics',
		CASE json_extract(CAST(track AS TEXT),'$.customLyrics') WHEN 'L1' THEN 'L3' WHEN 'L3' THEN 'L1' ELSE 'L2' END) WHERE playlist=?`, id); err != nil {
		t.Fatal(err)
	}
	was := rowsStored(t, db, id)
	rowsDrag(t, a, tt, 0, 1)
	next()
	if got := rowsStored(t, db, id); got != was {
		t.Errorf("overwritten: %s, was %s", got, was)
	}
	if got := rowsShown(a.localPlaylist(id).Tracks); got != "A3 B2 A1" || !strings.Contains(a.toast, "歌单已更新") {
		t.Errorf("shown %s, toast %q", got, a.toast)
	}
}

// 行分不清是哪首歌时，入口说明原因，也进不了排序模式。
func TestOrderLockedForUnknownRows(t *testing.T) {
	a := orderTestApp(t)
	a.cancelBatch()
	entry := func() menuAction {
		for _, group := range a.listMenu(10) {
			for _, act := range group {
				if act.label == "调整顺序" {
					return act
				}
			}
		}
		t.Fatal("no 调整顺序")
		return menuAction{}
	}
	if entry().locked != "" {
		t.Error("ordinary playlist locked")
	}
	a.localPlaylist(10).Tracks[2] = model.Track{Name: "没有标识"}
	if entry().locked == "" {
		t.Error("no reason given")
	}
	a.startOrder(a.localPlaylist(10))
	if a.batch.order || a.toast == "" {
		t.Errorf("ordering %t, toast %q", a.batch.order, a.toast)
	}
	a.toast = ""
	pl := a.localPlaylist(10)
	a.songDrag = songDrag{on: true, pid: 10, id: 1, ids: []int64{1}, from: 0, slot: 1}
	a.dropSongs(pl)
	if a.toast == "" || pl.Tracks[0].ID != 1 || len(a.library.commands) != 0 {
		t.Errorf("toast %q", a.toast)
	}
}

// rowsSwapLinks 让两份 A 换位（连同歌词与锁定），得到 A3 B2 A1。
func rowsSwapLinks(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	for _, q := range []string{
		`UPDATE entries SET track=json_set(CAST(track AS TEXT),'$.customLyrics',
			CASE json_extract(CAST(track AS TEXT),'$.customLyrics') WHEN 'L1' THEN 'L3' WHEN 'L3' THEN 'L1' ELSE 'L2' END,
			'$.pinnedSource', CASE json_extract(CAST(track AS TEXT),'$.pinnedSource') WHEN 'p1' THEN 'p3' WHEN 'p3' THEN 'p1' ELSE 'p2' END) WHERE playlist=?`,
		`UPDATE playlist_import_entries SET entry_seq=(SELECT MIN(seq)+MAX(seq) FROM entries e WHERE e.playlist=playlist_import_entries.playlist)-entry_seq WHERE playlist=?`,
	} {
		if _, err := db.Exec(q, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := rowsStored(t, db, id); got != "A3p3#3 B2p2#2 A1p1#1锁" {
		t.Fatalf("fixture: %s", got)
	}
}

// 排过序的重复曲目，移除别的歌再撤销、同步一轮、重新打开，关联都不串行。
func TestRepeatedRowsSurviveUndoAndSync(t *testing.T) {
	const want = "A3p3#3 B2p2#2 A1p1#1锁"
	t.Run("undo", func(t *testing.T) {
		db, _, id := rowsDB(t, rowsABA)
		rowsSwapLinks(t, db, id)
		before := safetyTracks(t, db, id)
		b := before[1:2]
		safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: b})
		safetyDo(t, db, libraryCommand{kind: "undo_remove", id: id, tracks: b, original: before})
		if got := rowsStored(t, db, id); got != want {
			t.Errorf("stored %s", got)
		}
	})
	t.Run("undo beside the second copy", func(t *testing.T) {
		db, _, id := rowsDB(t, "Aaa,Lee,X,180\nCcc,Lee,X,180\nAaa,Lee,X,180\nBbb,Lee,X,180\n")
		before := safetyTracks(t, db, id)
		b := before[3:4]
		safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: b})
		safetyDo(t, db, libraryCommand{kind: "undo_remove", id: id, tracks: b, original: before})
		if got := rowsStored(t, db, id); got != "A1p1#1锁 C2p2#2 A3p3#3 B4p4#4" {
			t.Errorf("stored %s", got)
		}
	})
	t.Run("sync", func(t *testing.T) {
		db, _, id := rowsDB(t, rowsABA)
		_, dev := round2Cloud(t)
		repairSync(t, db, dev)
		rowsSwapLinks(t, db, id)
		for range 2 {
			repairSync(t, db, dev)
			if got := rowsStored(t, db, id); got != want {
				t.Fatalf("stored %s", got)
			}
		}
	})
}
