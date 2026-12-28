package app

import (
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// 只有一台设备：移动其中一份，再同步两轮，顺序与每份的资料不变。
func TestReviewABDragCopyThenSync(t *testing.T) {
	for _, tc := range []struct {
		row, before int
		want        string
	}{
		{0, 4, "B2p2#2 A3p3#3 C4p4#4 A1p1#1锁"}, {2, 0, "A3p3#3 A1p1#1锁 B2p2#2 C4p4#4"}, {1, 4, "A1p1#1锁 A3p3#3 C4p4#4 B2p2#2"},
	} {
		db, _, id := rowsDB(t, rowsABA+"Ccc,Lee,X,180\n")
		_, dev := round2Cloud(t)
		repairSync(t, db, dev)
		was := safetyTracks(t, db, id)
		order, _ := library.MoveRows(len(was), []int{tc.row}, tc.before)
		next := make([]model.Track, len(was))
		for i, j := range order {
			next[i] = was[j]
		}
		safetyDo(t, db, libraryCommand{kind: "reorder", id: id, tracks: next, original: was, rows: order})
		if got := rowsStored(t, db, id); got != tc.want {
			t.Fatalf("before the sync: %s, want %s", got, tc.want)
		}
		for i := range 2 {
			repairSync(t, db, dev)
			if got := rowsStored(t, db, id); got != tc.want {
				t.Errorf("row %d moved, sync %d: %s, want %s", tc.row, i+1, got, tc.want)
				break
			}
		}
	}
}
