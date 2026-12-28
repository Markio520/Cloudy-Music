package app

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 重复歌曲按行移除：只走界面手势（右键菜单、批量加 Delete 键、撤销提示）。

const rowsAAAB = "Aaa,Lee,X,180\nAaa,Lee,X,180\nAaa,Lee,X,180\nBbb,Lee,X,180\n"

type removeUI struct {
	t    *testing.T
	a    *app
	next func()
	tt   *ui.Tester
	db   *sql.DB
	path string
	id   int64
}

func removeApp(t *testing.T, csv string) *removeUI {
	t.Helper()
	db, path, id := rowsDB(t, csv)
	return removeOpen(t, db, path, id)
}

func removeOpen(t *testing.T, db *sql.DB, path string, id int64) *removeUI {
	t.Helper()
	a, next := openTestLibrary(t, path)
	next()
	a.settings, a.restored, a.motion = defaultSettings(), true, motionOff
	a.settings.Motion = "off"
	a.route = route{page: pagePlaylist, id: id}
	tt := ui.NewTester(a.view, 1200, 900)
	for range 6 {
		settle(tt)
	}
	return &removeUI{t, a, next, tt, db, path, id}
}

// row 是屏幕上第 i 行中间的一点。
func (r *removeUI) row(i int) (float32, float32) {
	r.t.Helper()
	b, ok := r.tt.Find("Bbb")
	at := slices.IndexFunc(r.a.shownTracks, func(s model.Track) bool { return s.Name == "Bbb" })
	if !ok || at < 0 {
		r.t.Fatalf("no row to measure from: %q", r.tt.Texts())
	}
	return b.X + 4, b.Y + b.H/2 + float32(i-at)*songRowH
}

func (r *removeUI) menuRemove(i int) {
	r.t.Helper()
	x, y := r.row(i)
	r.tt.RightClickAt(x, y)
	settle(r.tt)
	if err := r.tt.Click("从歌单中移除"); err != nil {
		r.t.Fatalf("%v: %q", err, r.tt.Texts())
	}
	settle(r.tt)
}

func (r *removeUI) click(i int) {
	x, y := r.row(i)
	r.tt.ClickAt(x, y)
	settle(r.tt)
}

func (r *removeUI) deleteKey() {
	r.t.Helper()
	r.tt.Key(0, ui.KeyDelete)
	settle(r.tt)
	if err := r.tt.Click("确认移除"); err != nil {
		r.t.Fatalf("%v: %q", err, r.tt.Texts())
	}
	settle(r.tt)
}

func (r *removeUI) batch(rows ...int) {
	r.t.Helper()
	r.a.startBatch(r.a.localPlaylist(r.id))
	settle(r.tt)
	for _, i := range rows {
		r.click(i)
	}
}

func (r *removeUI) write() {
	r.next()
	settle(r.tt)
}

// check 核对界面、数据库与重新打开后的结果。
func (r *removeUI) check(shown, saved string) {
	r.t.Helper()
	if got := rowsShown(r.a.localPlaylist(r.id).Tracks); got != shown {
		r.t.Errorf("shown %q, want %q (toast %q)", got, shown, r.a.toast)
	}
	if got := rowsStored(r.t, r.db, r.id); got != saved {
		r.t.Errorf("stored %q, want %q", got, saved)
	}
	again, load := openTestLibrary(r.t, r.path)
	load()
	if got := rowsShown(again.localPlaylist(r.id).Tracks); got != shown {
		r.t.Errorf("reopened %q, want %q", got, shown)
	}
}

var removeCases = []struct {
	name, csv    string
	rows         []int
	shown, saved string
}{
	{"第一份", rowsABA, []int{0}, "B2 A3", "B2p2#2 A3p3#3"},
	{"末尾份", rowsABA, []int{2}, "A1 B2", "A1p1#1锁 B2p2#2"},
	{"中间份", rowsAAAB, []int{1}, "A1 A3 B4", "A1p1#1锁 A3p3#3 B4p4#4"},
}

func TestRemoveOneCopyByMenu(t *testing.T) {
	for _, tc := range removeCases {
		t.Run(tc.name, func(t *testing.T) {
			r := removeApp(t, tc.csv)
			r.menuRemove(tc.rows[0])
			r.write()
			r.check(tc.shown, tc.saved)
		})
	}
}

func TestRemoveOneCopyByBatch(t *testing.T) {
	for _, tc := range removeCases {
		t.Run(tc.name, func(t *testing.T) {
			r := removeApp(t, tc.csv)
			r.batch(tc.rows...)
			if !r.tt.HasText("已选 1 首") {
				t.Errorf("chose one row: %q", r.tt.Texts())
			}
			r.deleteKey()
			r.write()
			r.check(tc.shown, tc.saved)
		})
	}
}

func TestRemoveTwoOfThreeCopies(t *testing.T) {
	r := removeApp(t, rowsAAAB)
	r.batch(0, 2)
	r.deleteKey()
	r.write()
	r.check("A2 B4", "A2p2#2 B4p4#4")
}

// Shift 连选只含选到的行。
func TestRemoveShiftRange(t *testing.T) {
	r := removeApp(t, rowsAAAB)
	r.batch(1)
	x, y := r.row(2)
	r.tt.ClickAtWith(ui.Shift, x, y)
	settle(r.tt)
	r.deleteKey()
	r.write()
	r.check("A1 B4", "A1p1#1锁 B4p4#4")
}

func TestRemoveCopiesOneAfterAnother(t *testing.T) {
	r := removeApp(t, rowsAAAB)
	r.menuRemove(0)
	r.write()
	r.menuRemove(1)
	r.write()
	r.check("A2 B4", "A2p2#2 B4p4#4")
}

// 按歌名倒序排着时，移除的仍是点到的那一份。
func TestRemoveCopyFromSortedView(t *testing.T) {
	r := removeApp(t, rowsABA)
	r.a.plView.sort, r.a.plView.desc = sortTitle, true // B A1 A3
	settle(r.tt)
	r.menuRemove(2)
	r.write()
	r.check("A1 B2", "A1p1#1锁 B2p2#2")
}

func TestUndoRemovedCopy(t *testing.T) {
	for _, tc := range removeCases {
		t.Run(tc.name, func(t *testing.T) {
			r := removeApp(t, tc.csv)
			before, shown := rowsStored(t, r.db, r.id), rowsShown(r.a.localPlaylist(r.id).Tracks)
			r.menuRemove(tc.rows[0])
			r.write()
			if err := r.tt.Click("撤销"); err != nil {
				t.Fatalf("%v: %q", err, r.tt.Texts())
			}
			settle(r.tt)
			r.write()
			r.check(shown, before)
		})
	}
}

// 移除一份后同步：云端与另一台设备仍有这首歌（另一台设备的各份也都还在，
// 移除不传过去），本机其余各份不串、不复活；对方改了导入清单也一样。
func TestRemoveOneCopyThenSync(t *testing.T) {
	for _, tc := range []struct {
		row        int
		saved, far string
	}{
		{0, "B2p2#2 A3p3#3 C4p4#4", "BAAC"},
		{2, "A1p1#1锁 B2p2#2 C4p4#4", "ABAC"},
	} {
		srv, dev := round2Cloud(t)
		db, path, id := rowsDB(t, rowsABA+"Ccc,Lee,X,180\n")
		other, _ := safetyDB(t)
		far := round2bPair(t, srv)
		repairSync(t, db, dev)
		ido := safetyFind(t, repairSync(t, other, far))
		t.Logf("before: here %s | far %s", rowsStored(t, db, id), farRows(t, other, ido))
		r := removeOpen(t, db, path, id)
		r.menuRemove(tc.row)
		r.write()
		for range 2 {
			repairSync(t, db, dev)
			repairSync(t, other, far)
		}
		if got := rowsStored(t, db, id); got != tc.saved {
			t.Errorf("row %d: stored %q, want %q", tc.row, got, tc.saved)
		}
		t.Logf("after: far %s", farRows(t, other, ido))
		if got := farRows(t, other, ido); got != tc.far {
			t.Errorf("row %d: other device %q, want %q", tc.row, got, tc.far)
		}
		safetyReimport(t, other, ido, rowsABA+"Ccc,Lee,X,180\nDdd,Lee,X,180\n")
		for range 2 {
			repairSync(t, other, far)
			repairSync(t, db, dev)
		}
		got := farRows(t, db, id)
		if strings.Count(got, "A") != 1 || !strings.Contains(got, "D") {
			t.Errorf("row %d: after the manifest changed here holds %q", tc.row, got)
		}
		// 锁定仍只在原来那一份上（未匹配占位行的歌词在清单更新时会重置，
		// 不移除也一样，这里不核对）。
		if s := rowsAnyStored(t, db, id); strings.Contains(s, "锁") != (tc.row == 2) {
			t.Errorf("row %d: lock moved: %s", tc.row, s)
		}
	}
}

func farRows(t *testing.T, db *sql.DB, id int64) (names string) {
	t.Helper()
	for _, tr := range safetyTracks(t, db, id) {
		names += tr.Name[:1]
	}
	return names
}

// rowsAnyStored 同 rowsStored，容许没有歌词的行。
func rowsAnyStored(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	return reviewStored(t, db, id)
}

// 移除、同步、撤销、再同步：补回的是原来那一份。
func TestUndoRemovedCopyAcrossSync(t *testing.T) {
	_, dev := round2Cloud(t)
	db, path, id := rowsDB(t, rowsABA)
	repairSync(t, db, dev)
	r := removeOpen(t, db, path, id)
	r.menuRemove(0)
	r.write()
	repairSync(t, db, dev)
	if err := r.tt.Click("撤销"); err != nil {
		t.Fatalf("%v: %q", err, r.tt.Texts())
	}
	settle(r.tt)
	r.write()
	for range 2 {
		repairSync(t, db, dev)
		if got := rowsStored(t, db, id); got != "A1p1#1锁 B2p2#2 A3p3#3" {
			t.Errorf("stored %q", got)
		}
	}
}

// 菜单开着时列表变了：不移除任何一份，并说明原因。
func TestRemoveCopyMeetsChangedList(t *testing.T) {
	r := removeApp(t, rowsABA)
	x, y := r.row(0)
	r.tt.RightClickAt(x, y)
	settle(r.tt)
	rowsSwapLinks(t, r.db, r.id)
	if err := r.tt.Click("从歌单中移除"); err != nil {
		t.Fatal(err)
	}
	r.write()
	if got := rowsStored(t, r.db, r.id); got != "A3p3#3 B2p2#2 A1p1#1锁" {
		t.Errorf("stored %q", got)
	}
	if !r.tt.HasText("歌单已更新，请重新选择要移除的歌曲") {
		t.Errorf("no reason shown: %q", r.tt.Texts())
	}
}

// 选中一份后两份换了位置：放弃这个选择，不能换成另一份。
func TestChosenCopyDroppedWhenListChanges(t *testing.T) {
	r := removeApp(t, rowsABA)
	r.batch(0)
	rowsSwapLinks(t, r.db, r.id)
	for _, pl := range safetyDo(t, r.db, libraryCommand{kind: "load"}) {
		if pl.ID == r.id {
			*r.a.localPlaylist(r.id) = pl
		}
	}
	r.a.library.revision++
	settle(r.tt)
	if n := r.a.batchCount(r.a.localPlaylist(r.id)); n != 0 || !r.tt.HasText("已选 0 首") {
		t.Errorf("%d still chosen: %q", n, r.tt.Texts())
	}
}

// 全选后去掉一份，移除其余：只剩没选的那份。
func TestRemoveAllButOneCopy(t *testing.T) {
	r := removeApp(t, rowsAAAB)
	r.batch()
	r.tt.Key(ui.Cmd, ui.KeyA)
	settle(r.tt)
	r.click(1)
	if !r.tt.HasText("已选 3 首") {
		t.Errorf("chosen: %q", r.tt.Texts())
	}
	r.deleteKey()
	r.write()
	r.check("A2", "A2p2#2")
}

// 批量栏的“移除”按钮、按歌手分组的视图，同样只移除选中的那份。
func TestRemoveCopyByBatchButtonInArtistView(t *testing.T) {
	r := removeApp(t, rowsABA)
	r.a.plView.sort = sortArtist
	settle(r.tt)
	r.a.startBatch(r.a.localPlaylist(r.id))
	settle(r.tt)
	at := -1
	for i, tr := range r.a.shownTracks {
		if tr.CustomLyrics == "L3" {
			at = i
		}
	}
	r.a.clickBatch(r.a.shownTracks, at, 0)
	settle(r.tt)
	if err := r.tt.Click("移除"); err != nil {
		t.Fatal(err)
	}
	settle(r.tt)
	if err := r.tt.Click("确认移除"); err != nil {
		t.Fatal(err)
	}
	settle(r.tt)
	r.write()
	r.check("A1 B2", "A1p1#1锁 B2p2#2")
}

// search 在页内筛选框里换成 q。
func (r *removeUI) search(q string) {
	r.a.plView.query = q
	settle(r.tt)
}

// 勾过的份被筛选排除后，这个勾选要一起丢掉，之后点另一份不能把它带回来。
func TestExcludedCopyStaysUnchosen(t *testing.T) {
	r := removeApp(t, rowsABA)
	r.batch(0)
	r.search("bbb")
	r.search("")
	r.click(2)
	if !r.tt.HasText("已选 1 首") {
		t.Errorf("chosen: %q", r.tt.Texts())
	}
	a := r.a
	// 批量下载、喜欢、加队列拿的也是 chosenOf。
	if got := rowsShown(a.chosenOf(a.shownTracks)); got != "A3" {
		t.Errorf("batch actions would take %q", got)
	}
	r.deleteKey()
	r.write()
	r.check("A1 B2", "A1p1#1锁 B2p2#2")
}

// 全选后筛到只剩一份（两份专辑名不同），被挡住的那份同样退出勾选。
func TestFilteredCopyLeavesSelectAll(t *testing.T) {
	r := removeApp(t, "Aaa,Lee,X,180\nBbb,Lee,X,180\nAaa,Lee,X,180\n")
	if _, err := r.db.Exec(`UPDATE entries SET track=json_set(CAST(track AS TEXT),'$.al.name','Other') WHERE playlist=? AND json_extract(CAST(track AS TEXT),'$.customLyrics')='L3'`, r.id); err != nil {
		t.Fatal(err)
	}
	for _, pl := range safetyDo(t, r.db, libraryCommand{kind: "load"}) {
		if pl.ID == r.id {
			*r.a.localPlaylist(r.id) = pl
		}
	}
	r.a.library.revision++
	settle(r.tt)
	r.batch()
	r.tt.Key(ui.Cmd, ui.KeyA)
	settle(r.tt)
	r.search("other") // 只剩 A3
	r.search("")
	if got := rowsShown(r.a.chosenOf(r.a.shownTracks)); got != "A3" {
		t.Errorf("chosen %q: %q", got, r.tt.Texts())
	}
	r.deleteKey()
	r.write()
	r.check("A1 B2", "A1p1#1锁 B2p2#2")
}

// 菜单认不出点的是哪一行时，有多份就不移除。
func TestRemoveWithoutRowRefusesCopies(t *testing.T) {
	r := removeApp(t, rowsABA)
	tr := r.a.localPlaylist(r.id).Tracks[0]
	for _, act := range r.a.playlistActions(&tr, r.id) {
		if act.label == "从歌单中移除" {
			act.do()
		}
	}
	if n := len(r.a.library.commands); n != 0 {
		r.write()
	}
	settle(r.tt)
	if got := rowsStored(t, r.db, r.id); got != "A1p1#1锁 B2p2#2 A3p3#3" {
		t.Errorf("stored %q", got)
	}
	if !r.tt.HasText("无法确定要移除哪一份，请在歌单里右键那一行") {
		t.Errorf("no reason shown: %q", r.tt.Texts())
	}
}

// 歌单里有认不出的行时按行移除做不了，提示要说清原因。
func TestRemoveCopyWithUnidentifiedRow(t *testing.T) {
	r := removeApp(t, rowsABA)
	if _, err := r.db.Exec(`INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,'x','{"name":"Zzz"}',1)`, r.id); err != nil {
		t.Fatal(err)
	}
	for _, pl := range safetyDo(t, r.db, libraryCommand{kind: "load"}) {
		if pl.ID == r.id {
			*r.a.localPlaylist(r.id) = pl
		}
	}
	r.a.library.revision++
	settle(r.tt)
	r.menuRemove(0)
	r.write()
	if n := len(r.a.localPlaylist(r.id).Tracks); n != 4 {
		t.Errorf("%d rows left", n)
	}
	if !r.tt.HasText("歌单里有无法识别的歌曲，暂时不能单独移除其中一份") {
		t.Errorf("no reason shown: %q", r.tt.Texts())
	}
}
