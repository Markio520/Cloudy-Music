package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func wait[T any](t *testing.T, ch chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(time.Second):
		t.Fatalf("%s wasn't asked for", what)
		panic("unreachable")
	}
}

// Each submission refreshes the same search and promotes it only once in history.
func TestSearchHistoryChoice(t *testing.T) {
	a := newTestApp()
	a.settings.SearchHistory = []string{"春日影", "迷星叫"}
	a.route = route{page: pageSearch, query: "迷星叫"}
	a.search(" 迷星叫 ")
	gen := a.catalog.searching.gen
	a.search("迷星叫")
	if gen == 0 || a.catalog.searching.gen <= gen || a.catalog.searching.query != "迷星叫" || !slices.Equal(a.settings.SearchHistory, []string{"迷星叫", "春日影"}) {
		t.Fatalf("search generation %d, history %q", a.catalog.searching.gen, a.settings.SearchHistory)
	}
}

func TestSearchHistoryRemoveOne(t *testing.T) {
	a := newTestApp()
	path := filepath.Join(t.TempDir(), "settings.json")
	a.settings = loadSettingsFrom(path)
	a.settings.SearchHistory = []string{"21", "3", "31"}
	a.query = "未提交"
	tt := ui.NewTester(a.view, 1100, 760)
	click := func(label string) {
		t.Helper()
		settle(tt)
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			shot(t, filepath.Join(dir, fmt.Sprintf("history-%d-%t.png", len(a.settings.SearchHistory), a.menu.open)), tt)
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("搜索历史")
	for _, term := range []string{"3", "21", "31"} {
		click("删除搜索记录「" + term + "」")
		if a.query != "未提交" || a.catalog.searching.gen != 0 || a.route.page == pageSearch {
			t.Fatal("removing a history item submitted a search or changed the input")
		}
		got := loadSettingsFrom(path).SearchHistory
		if slices.Contains(got, term) || !slices.Equal(got, a.settings.SearchHistory) {
			t.Fatalf("removed %q, persisted %q", term, got)
		}
		if term == "3" && !slices.Equal(got, []string{"21", "31"}) {
			t.Fatalf("other entries changed: %q", got)
		}
	}
	if a.menu.open || len(a.settings.SearchHistory) != 0 {
		t.Fatal("last deletion left an empty menu open or retained history")
	}
}

// Clicking the magnifier or pressing Enter with blank input does not search.
func TestSearchIgnoresBlank(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.librarySearchField, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("  ")
	if err := tt.Click("提交搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.route.page == pageSearch || a.catalog.searching.gen != 0 || len(a.settings.SearchHistory) != 0 {
		t.Fatalf("blank input navigated to %+v or changed the search history", a.route)
	}
}

// A cover can promote only an existing, unambiguous original from the same source.
func TestSearchPutsOriginalFirst(t *testing.T) {
	cover := func(id, of int64) model.Track {
		tr := model.Track{ID: id, Name: fmt.Sprint("翻唱 ", id)}
		tr.Origin = &struct {
			ID int64 `json:"songId"`
		}{of}
		return tr
	}
	ids := func(songs []model.Track) (out []int64) {
		for _, tr := range songs {
			out = append(out, tr.ID)
		}
		return out
	}

	songs := []model.Track{cover(1, 9), cover(2, 8), {ID: 8}, cover(3, 8)}
	a := newTestApp()
	a.catalog.original = originalFirst(songs)
	if !slices.Equal(ids(songs), []int64{8, 1, 2, 3}) || !a.isSearchOriginal(&songs[0]) || a.isSearchOriginal(&songs[1]) {
		t.Fatalf("ranked %v", ids(songs))
	}
	for _, tc := range [][]model.Track{
		{cover(1, 9), {ID: 2}},
		{cover(1, 9), {ID: 9, SourceID: "elsewhere"}},
		{cover(1, 9), {ID: 9, SourceKey: "A"}, {ID: 9, SourceKey: "B"}},
		{{ID: 1}, {ID: 2}},
	} {
		before := ids(tc)
		if originalFirst(tc) != nil || !slices.Equal(before, ids(tc)) {
			t.Fatalf("unexpected promotion %v -> %v", before, ids(tc))
		}
	}
}
