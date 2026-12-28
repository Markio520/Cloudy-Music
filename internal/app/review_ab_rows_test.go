package app

import (
	"database/sql"
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 独立复核 R03：随机操作序列，任何一步之后每一行的歌词、来源覆盖和导入条目
// 都必须属于同一份，顺序与模型一致。

var reviewRow = regexp.MustCompile(`^([A-Z])(\d+)(?:p(\d+))?#(\d+)(锁?)$`)

func reviewPaired(t *testing.T, step, stored string, n int) {
	t.Helper()
	seen := map[string]bool{}
	for _, f := range strings.Fields(stored) {
		m := reviewRow.FindStringSubmatch(f)
		if m == nil || m[3] != "" && m[2] != m[3] || m[2] != m[4] || (m[5] != "") != (m[2] == "1") {
			t.Fatalf("%s: row %q is mixed up in %s", step, f, stored)
		}
		seen[m[2]] = true
	}
	if len(seen) != n {
		t.Fatalf("%s: %d of %d rows in %s", step, len(seen), n, stored)
	}
}

const reviewCSV = "Aaa,Lee,X,180\nBbb,Lee,X,180\nAaa,Lee,X,180\nCcc,Lee,X,180\nBbb,Lee,X,180\nAaa,Lee,X,180\nDdd,Lee,X,180\n"

func reviewMove(t *testing.T, db *sql.DB, id int64, r *rand.Rand) bool {
	t.Helper()
	was := safetyTracks(t, db, id)
	pick := r.Perm(len(was))[:1+r.Intn(3)]
	order, ok := library.MoveRows(len(was), pick, r.Intn(len(was)+1))
	if !ok {
		return false
	}
	next := make([]model.Track, len(was))
	for i, j := range order {
		next[i] = was[j]
	}
	lists := safetyDo(t, db, libraryCommand{kind: "reorder", id: id, tracks: next, original: was, rows: order})
	if got, want := rowsShown(lists[0].Tracks), rowsShown(next); got != want {
		t.Fatalf("moved %v: %s, want %s", order, got, want)
	}
	return true
}

func TestReviewABRandomRowEdits(t *testing.T) {
	for seed := range int64(12) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewSource(seed))
			db, _, id := rowsDB(t, reviewCSV)
			for i := range 25 {
				step := fmt.Sprintf("step %d", i)
				switch r.Intn(4) {
				case 0, 1:
					reviewMove(t, db, id, r)
				case 2: // 移除一首唯一的歌再撤销，原地回来
					was := safetyTracks(t, db, id)
					name := []string{"Ccc", "Ddd"}[r.Intn(2)]
					at := slices.IndexFunc(was, func(tr model.Track) bool { return tr.Name == name })
					one := was[at : at+1]
					safetyDo(t, db, libraryCommand{kind: "remove", id: id, tracks: one})
					safetyDo(t, db, libraryCommand{kind: "undo_remove", id: id, tracks: one, original: was})
					if got := rowsShown(safetyTracks(t, db, id)); got != rowsShown(was) {
						t.Fatalf("%s: undo gave %s, want %s", step, got, rowsShown(was))
					}
				case 3: // 过期快照：拒绝且一行不变
					was := safetyTracks(t, db, id)
					before := rowsStored(t, db, id)
					bad := slices.Clone(was)
					bad[0], bad[len(bad)-1] = bad[len(bad)-1], bad[0]
					order, _ := library.MoveRows(len(was), []int{0}, len(was))
					if _, err := transactLibrary(db, libraryCommand{kind: "reorder", id: id, tracks: bad, original: bad, rows: order}); err == nil {
						t.Fatalf("%s: stale snapshot accepted", step)
					}
					if got := rowsStored(t, db, id); got != before {
						t.Fatalf("%s: refused move changed %s to %s", step, before, got)
					}
				}
				reviewPaired(t, step, rowsStored(t, db, id), 7)
			}
		})
	}
}

// 本机移动各份的同时，另一台设备也在移动整首歌。
func TestReviewABRowsThroughTwoDeviceSync(t *testing.T) {
	for seed := range int64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewSource(seed))
			db, _, id := rowsDB(t, reviewCSV)
			srv, dev := round2Cloud(t)
			other, _ := safetyDB(t)
			far := round2bPair(t, srv)
			repairSync(t, db, dev)
			for i := range 8 {
				step := fmt.Sprintf("round %d", i)
				ido := safetyFind(t, repairSync(t, other, far))
				if r.Intn(2) == 0 {
					list := safetyTracks(t, other, ido)
					if order, ok := library.MoveRows(len(list), []int{r.Intn(len(list))}, r.Intn(len(list)+1)); ok {
						next := make([]model.Track, len(list))
						for i, j := range order {
							next[i] = list[j]
						}
						safetyDo(t, other, libraryCommand{kind: "reorder", id: ido, tracks: next, original: list, rows: order})
					}
					repairSync(t, other, far)
				}
				if r.Intn(3) > 0 {
					reviewMove(t, db, id, r)
				}
				before := rowsStored(t, db, id)
				repairSync(t, db, dev)
				after := rowsStored(t, db, id)
				reviewPaired(t, step+" "+before+" =>", after, 7)
			}
		})
	}
}

// 换源后来源覆盖按既有规则失效，只核对歌词与条目。（全库同曲各份一起换）再移动与同步，仍各归各行。
func TestReviewABRowsAfterRelink(t *testing.T) {
	db, _, id := rowsDB(t, reviewCSV)
	r := rand.New(rand.NewSource(7))
	reviewMove(t, db, id, r)
	song := safetyTracks(t, db, id)
	at := slices.IndexFunc(song, func(tr model.Track) bool { return tr.Name == "Aaa" })
	target := safetySong("Aaa")
	safetyDo(t, db, libraryCommand{kind: "relink", tracks: song[at : at+1], relinkTarget: target})
	reviewPaired(t, "relink", rowsStored(t, db, id), 7)
	for i := range 6 {
		reviewMove(t, db, id, r)
		reviewPaired(t, fmt.Sprint("after relink ", i), rowsStored(t, db, id), 7)
	}
}

// “我喜欢的音乐”在库里倒序存放：真实拖动后，屏幕、库、重新打开一致，别的歌单不动。
func TestReviewABDragLikedList(t *testing.T) {
	db, path, id := rowsDB(t, rowsABA)
	for _, n := range []string{"Ddd", "Ccc", "Bbb", "Aaa"} { // 最新在前：A B C D
		safetyDo(t, db, libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{safetySong(n)}})
	}
	imported := rowsStored(t, db, id)
	names := func(ts []model.Track) (s string) {
		for _, tr := range ts {
			s += tr.Name[:1]
		}
		return s
	}
	if got := names(safetyTracks(t, db, likedCollection)); got != "ABCD" {
		t.Fatalf("fixture %s", got)
	}
	a, next, tt := rowsApp(t, path, likedCollection)
	for _, tc := range []struct {
		from, to int
		want     string
	}{{0, 3, "BCDA"}, {3, 1, "BACD"}, {0, 1, "ABCD"}} {
		rowsDrag(t, a, tt, tc.from, tc.to)
		if got := names(a.localLikes()); got != tc.want {
			t.Fatalf("shown %s, want %s, toast %q", got, tc.want, a.toast)
		}
		next()
		if got := names(safetyTracks(t, db, likedCollection)); got != tc.want || names(a.localLikes()) != tc.want {
			t.Fatalf("stored %s, shown %s, want %s", got, names(a.localLikes()), tc.want)
		}
	}
	if got := rowsStored(t, db, id); got != imported {
		t.Errorf("another playlist changed: %s", got)
	}
}

// 拖动途中列表被删掉一行（行数变化）、被清空、被换走，都不能写库或崩溃。
func TestReviewABDragListShrinksUnderHand(t *testing.T) {
	for _, keep := range []int{1, 2} {
		_, path, id := rowsDB(t, rowsABA)
		a, _, tt := rowsApp(t, path, id)
		x, y := rowsLift(t, a, tt, 2, 0)
		pl := a.localPlaylist(id)
		pl.Tracks = slices.Clone(pl.Tracks[:keep])
		a.library.revision++
		tt.Frame()
		tt.Move(x, y+6)
		tt.Frame()
		tt.Release(x, y+6)
		settle(tt)
		if a.library.dragSeq != 0 || a.songDrag.on {
			t.Errorf("keep %d: %d moves sent, still on %t", keep, a.library.dragSeq, a.songDrag.on)
		}
	}
}

// 最小反例：本机不动，另一台设备只移动或添加一首唯一的歌，同步后各份的歌词仍在。
// drag 组先在本机移动一份再同步。不依赖新增的按行接口，可在基线上原样运行。
func TestReviewABCopiesKeepLyricsAfterSync(t *testing.T) {
	for _, tc := range []string{"nothing", "remote adds", "remote moves C first", "remote removes C"} {
		t.Run(tc, func(t *testing.T) {
			db, _, id := rowsDB(t, rowsABA+"Ccc,Lee,X,180\n")
			srv, dev := round2Cloud(t)
			other, _ := safetyDB(t)
			far := round2bPair(t, srv)
			repairSync(t, db, dev)
			ido := safetyFind(t, repairSync(t, other, far))
			list := safetyTracks(t, other, ido)
			at := slices.IndexFunc(list, func(tr model.Track) bool { return tr.Name == "Ccc" })
			switch tc {
			case "remote adds":
				safetyDo(t, other, libraryCommand{kind: "add", id: ido, tracks: []model.Track{safetySong("Zzz")}})
			case "remote moves C first":
				next := slices.Insert(slices.Delete(slices.Clone(list), at, at+1), 0, list[at])
				safetyDo(t, other, libraryCommand{kind: "reorder", id: ido, tracks: next, original: list})
			case "remote removes C":
				safetyDo(t, other, libraryCommand{kind: "remove", id: ido, tracks: list[at : at+1]})
			}
			repairSync(t, other, far)
			before := reviewStored(t, db, id)
			repairSync(t, db, dev)
			after := reviewStored(t, db, id)
			t.Logf("%s => %s", before, after)
			for _, want := range []string{"A1p1#1锁", "B2p2#2", "A3p3#3"} {
				if !slices.Contains(strings.Fields(after), want) {
					t.Errorf("row %s lost: %s => %s", want, before, after)
				}
			}
		})
	}
}

// reviewStored 与 rowsStored 相同，但容许没有歌词的行（另一台设备加进来的歌）。
func reviewStored(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	if _, err := db.Exec(`UPDATE entries SET track=json_set(CAST(track AS TEXT),'$.customLyrics','L-') WHERE playlist=? AND COALESCE(json_extract(CAST(track AS TEXT),'$.customLyrics'),'')=''`, id); err != nil {
		t.Fatal(err)
	}
	return rowsStored(t, db, id)
}
