package app

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/library"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type rowsSide struct {
	db   *sql.DB
	id   int64
	dev  cloud.Device
	sync func()
}

// rowsPair 是同一张导入歌单在两台设备上：第一台有重复歌曲，第二台每首一份。
func rowsPair(t *testing.T) (a, b rowsSide) {
	t.Helper()
	srv, dev := round2Cloud(t)
	a.db, _, a.id = rowsDB(t, rowsABA+"Ccc,Lee,X,180\n")
	b.db, _ = safetyDB(t)
	a.sync = func() { repairSync(t, a.db, dev) }
	far := round2bPair(t, srv)
	a.sync()
	b.id = safetyFind(t, repairSync(t, b.db, far))
	b.sync = func() { repairSync(t, b.db, far) }
	a.dev = dev
	return a, b
}

// rowsRemote 在另一台设备上给一首歌换源，歌名和地址都跟着变。
func rowsRemote(t *testing.T, b rowsSide, song string, to model.Track) {
	t.Helper()
	list := safetyTracks(t, b.db, b.id)
	at := slices.IndexFunc(list, func(tr model.Track) bool { return tr.Name == song })
	if at < 0 {
		t.Fatalf("no %s in %+v", song, list)
	}
	safetyDo(t, b.db, libraryCommand{kind: "relink", tracks: list[at : at+1], relinkTarget: to})
	b.sync()
}

// 另一台设备真的改了歌的来源和标题：要合入本机，不因保留本机行而丢掉；
// 没改的重复歌曲仍各归各行。本机先移动过一份时也一样。
func TestRowsRemoteUpdateStillMerged(t *testing.T) {
	for _, drag := range []bool{false, true} {
		for _, title := range []string{"Ccc", "Ccc (Live)"} {
			a, b := rowsPair(t)
			fresh := safetySong("Ccc-new")
			fresh.Name = title
			if drag {
				rowsMove(t, a, 0, 4)
			}
			rowsRemote(t, b, "Ccc", fresh)
			for range 2 {
				a.sync()
				b.sync()
			}
			list := safetyTracks(t, a.db, a.id)
			var found []string
			for _, tr := range list {
				if strings.HasPrefix(tr.Name, "Ccc") {
					found = append(found, tr.Name+" "+tr.SourceKey)
				}
			}
			if want := []string{title + " " + fresh.SourceKey}; !slices.Equal(found, want) {
				t.Errorf("drag %t: %q, want %q", drag, found, want)
			}
			got := rowsStored(t, a.db, a.id)
			for _, want := range []string{"A1p1#1锁", "B2p2#2", "A3p3#3"} {
				if !slices.Contains(strings.Fields(got), want) {
					t.Errorf("drag %t, %s: %s lost %s", drag, title, got, want)
				}
			}
		}
	}
}

// 换掉的正是有重复的那首：新来源要进来，旧来源一份不留，旧歌词不粘到新来源上。
func TestRowsRemoteUpdateOfRepeatedSong(t *testing.T) {
	a, b := rowsPair(t)
	fresh := safetySong("Aaa-new")
	fresh.Name = "Aaa"
	old := safetySong("Aaa").SourceKey
	rowsRemote(t, b, "Aaa", fresh)
	for range 2 {
		a.sync()
		b.sync()
	}
	n := 0
	for _, tr := range safetyTracks(t, a.db, a.id) {
		if tr.SourceKey == old {
			t.Errorf("the old source stayed: %+v", tr)
		}
		if tr.SourceKey == fresh.SourceKey {
			n++
			if tr.CustomLyrics != "" {
				t.Errorf("lyrics %q on the new source", tr.CustomLyrics)
			}
		}
	}
	if n == 0 {
		t.Error("the new source did not arrive")
	}
	t.Logf("%d copies of the new source; %s", n, rowsStored(t, a.db, a.id))
}

// 同步途中本机又移动了一份，另一台设备同时换了一首的来源：两边都要留下。
func TestRowsMoveDuringSync(t *testing.T) {
	a, b := rowsPair(t)
	fresh := safetySong("Ccc-new")
	fresh.Name = "Ccc"
	rowsRemote(t, b, "Ccc", fresh)
	integrationSync(t, a.db, a.dev, nil, false, func() { rowsMove(t, a, 0, 4) })
	a.sync()
	got := rowsStored(t, a.db, a.id)
	last := -1
	for _, want := range []string{"B2p2#2", "A3p3#3", "A1p1#1锁"} {
		at := slices.Index(strings.Fields(got), want)
		if at <= last {
			t.Errorf("%s lost or out of place in %s", want, got)
		}
		last = at
	}
	if !slices.ContainsFunc(safetyTracks(t, a.db, a.id), func(tr model.Track) bool { return tr.SourceKey == fresh.SourceKey }) {
		t.Error("the remote source was lost")
	}
}

func rowsMove(t *testing.T, a rowsSide, row, before int) {
	t.Helper()
	was := safetyTracks(t, a.db, a.id)
	order, _ := library.MoveRows(len(was), []int{row}, before)
	next := make([]model.Track, len(was))
	for i, j := range order {
		next[i] = was[j]
	}
	safetyDo(t, a.db, libraryCommand{kind: "reorder", id: a.id, tracks: next, original: was, rows: order})
}
