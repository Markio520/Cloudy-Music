package library

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestMoveRows(t *testing.T) {
	for _, tc := range []struct {
		n      int
		rows   []int
		before int
		want   []int // nil：没有移动
	}{
		{3, []int{1}, 3, []int{0, 2, 1}},
		{3, []int{0}, 3, []int{1, 2, 0}},
		{3, []int{2}, 0, []int{2, 0, 1}},
		{4, []int{2, 0}, 4, []int{1, 3, 0, 2}},
		{4, []int{0, 3}, 2, []int{1, 0, 3, 2}},
		{3, []int{1}, 2, nil},
		{3, []int{2}, 3, nil},
		{3, []int{0, 1, 2}, 3, nil},
		{3, []int{1}, 1, nil},
		{3, []int{3}, 0, nil},
		{3, []int{-1}, 0, nil},
		{3, []int{0}, 4, nil},
		{0, nil, 0, nil},
	} {
		got, ok := MoveRows(tc.n, tc.rows, tc.before)
		if ok != (tc.want != nil) || !slices.Equal(got, tc.want) {
			t.Errorf("MoveRows(%d, %v, %d) = %v, %t", tc.n, tc.rows, tc.before, got, ok)
		}
	}
}

// 按歌曲标识移动仍然拒绝含糊的列表；A、B、C 的对照组照常。
func TestReorderTracksStillRefusesRepeats(t *testing.T) {
	for _, tc := range []struct {
		ids  []int64
		want []int64
	}{{[]int64{1, 2, 3}, []int64{1, 3, 2}}, {[]int64{1, 2, 1}, nil}} {
		pl := model.Playlist{}
		for _, id := range tc.ids {
			pl.Tracks = append(pl.Tracks, model.Track{ID: id})
		}
		moved := ReorderTracks(&pl, []int64{2}, model.AtEnd)
		if moved != (tc.want != nil) {
			t.Errorf("%v moved %t", tc.ids, moved)
		}
		for i, id := range tc.want {
			if pl.Tracks[i].ID != id {
				t.Errorf("%v became %+v", tc.ids, pl.Tracks)
			}
		}
	}
}

func TestReorderPlaylistRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := Migrate(db, path, nil); err != nil {
		t.Fatal(err)
	}
	var songs []model.Track
	for i := range 4 {
		songs = append(songs, model.Track{ID: int64(i + 1), Name: fmt.Sprint(i), SourceID: "fixture", SourceKey: fmt.Sprint(i)})
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	mine, err := CreatePlaylist(tx, "一")
	if err != nil {
		t.Fatal(err)
	}
	// 自建歌单按添加顺序存放，“我喜欢的”倒序存放。
	for _, id := range []int64{mine, LikedCollection} {
		if err := ReorderPlaylist(tx, id, songs); err != nil {
			t.Fatal(err)
		}
		read := func() []model.Track {
			lists, err := Rows(tx, id)
			if err != nil {
				t.Fatal(err)
			}
			return lists[0].Tracks
		}
		before := read()
		names := func(ts []model.Track) (s string) {
			for _, tr := range ts {
				s += tr.Name
			}
			return s
		}
		if err := ReorderPlaylistRows(tx, id, before, []int{2, 0, 1, 3}); err != nil || names(read()) != "2013" {
			t.Fatalf("list %d: %s %v", id, names(read()), err)
		}
		// 旧快照、缺行、重复行、越界都拒绝，一行不改。
		for _, bad := range []struct {
			original []model.Track
			rows     []int
		}{{before, []int{1, 0, 2, 3}}, {read(), []int{1, 0, 2}}, {read(), []int{1, 1, 2, 3}}, {read(), []int{0, 1, 2, 4}}, {nil, nil}} {
			if err := ReorderPlaylistRows(tx, id, bad.original, bad.rows); !errors.Is(err, ErrPlaylistChanged) {
				t.Errorf("list %d accepted %v: %v", id, bad.rows, err)
			}
		}
		if names(read()) != "2013" {
			t.Errorf("list %d changed by a refused move: %s", id, names(read()))
		}
	}
}
