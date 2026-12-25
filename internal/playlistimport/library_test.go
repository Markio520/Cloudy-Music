package playlistimport

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestM3UTakesTitleFromFileName(t *testing.T) {
	for line, want := range map[string]Entry{
		`D:\Music\周杰伦\01 - 周杰伦 - 晴天.flac`:                                   {Title: "晴天", Artists: []string{"周杰伦"}},
		`Music/07. Re: Zero.mp3`:                                            {Title: "Re: Zero"},
		`https://cdn.example/a/%E6%99%B4%E5%A4%A9.mp3?sign=1#x`:             {Title: "晴天"},
		`content://com.android.providers/document/primary%3AMusic%2F稻香.mp3`: {Title: "稻香"},
		`1999.mp3`: {},
		`content://media/external/audio/media/123`: {},
	} {
		p, err := ParseM3U8("#EXTM3U\n" + line)
		if err != nil || len(p.Entries) != 1 {
			t.Fatalf("%s: %v %+v", line, err, p)
		}
		e := p.Entries[0]
		if e.Title != want.Title || !equalStrings(e.Artists, want.Artists) || e.Path != line {
			t.Errorf("%s = %+v", line, e)
		}
	}
}

func TestSplitArtistsKeepsNamesWithSeparators(t *testing.T) {
	for in, want := range map[string][]string{
		"AC/DC":                      {"AC/DC"},
		"ac/dc、周杰伦":                  {"ac/dc", "周杰伦"},
		"周杰伦/费玉清":                    {"周杰伦", "费玉清"},
		"周杰伦 & Lara":                 {"周杰伦", "Lara"},
		"A / B & C":                  {"A", "B", "C"},
		"Daft Punk/Pharrell":         {"Daft Punk/Pharrell"},
		"Tyler, The Creator, Kali":   {"Tyler, The Creator", "Kali"},
		"Simon & Garfunkel; Someone": {"Simon & Garfunkel", "Someone"},
		"":                           nil,
	} {
		if got := SplitArtists(in); !equalStrings(got, want) {
			t.Errorf("SplitArtists(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTXTLineReadings(t *testing.T) {
	p, err := ParseTXT("Stand By Me - Ben E. King\nStand By Me\n稻香 by 周杰伦\n晴天-周杰伦\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []Reading{{"Stand By Me", []string{"Ben E. King"}}, {"Stand By Me", nil}, {"稻香", []string{"周杰伦"}}, {"晴天-周杰伦", nil}}
	for i, w := range want {
		if e := p.Entries[i]; e.Title != w.Title || !equalStrings(e.Artists, w.Artists) {
			t.Errorf("entry %d = %+v, want %+v", i, e, w)
		}
	}
	if alt := p.Entries[1].Alternates; len(alt) != 1 || alt[0].Title != "Stand" {
		t.Errorf("the other reading is kept for matching: %+v", p.Entries[1])
	}
}

func matchOne(t *testing.T, e Entry, tracks ...LibraryTrack) LibraryMatch {
	t.Helper()
	return NewLibraryIndex(tracks).Match(e)
}

func TestMatchLibrary(t *testing.T) {
	song := func(title string, artists ...string) LibraryTrack {
		return LibraryTrack{SourceID: "local", SourceKey: title, Title: title, Artists: artists}
	}
	line := func(text string) Entry { return readTextLine(text) }
	dated := func(l LibraryTrack, ms int64) LibraryTrack { l.DurationMS = ms; return l }
	for _, tt := range []struct {
		name   string
		e      Entry
		lib    []LibraryTrack
		status string
		tracks []int
	}{
		{"整名比歌手", Entry{Title: "Palette", Artists: []string{"IU"}}, []LibraryTrack{song("Palette", "Liu")}, StatusUnmatched, nil},
		{"繁简一样", Entry{Title: "愛在西元前", Artists: []string{"周傑倫"}}, []LibraryTrack{song("爱在西元前", "周杰伦")}, StatusMatched, []int{0}},
		{"全角现场版", Entry{Title: "晴天 （ＬＩＶＥ）", Artists: []string{"周杰伦"}}, []LibraryTrack{song("晴天(Live)", "周杰伦")}, StatusMatched, []int{0}},
		{"时长差太多", Entry{Title: "晴天", Artists: []string{"周杰伦"}, DurationMS: 269000}, []LibraryTrack{dated(song("晴天", "周杰伦"), 240000)}, StatusUnmatched, nil},
		{"歌手在前", line("周杰伦 - 晴天"), []LibraryTrack{song("晴天", "周杰伦")}, StatusMatched, []int{0}},
		{"连字符没空格", line("周杰伦-晴天"), []LibraryTrack{song("晴天", "周杰伦")}, StatusMatched, []int{0}},
		{"歌手名带连字符", line("有一种悲伤 - A-Lin"), []LibraryTrack{song("有一种悲伤", "A-Lin")}, StatusMatched, []int{0}},
		{"带 by 的歌名", line("stand by me"), []LibraryTrack{song("Stand By Me", "Ben E. King")}, StatusPending, []int{0}},
		{"歌手拆法不同", Entry{Title: "Thunderstruck", Artists: []string{"AC/DC"}}, []LibraryTrack{song("Thunderstruck", "AC", "DC")}, StatusMatched, []int{0}},
		{"占位歌手不算", Entry{Title: "晴天", Artists: []string{"周杰伦"}}, []LibraryTrack{song("晴天", "未知艺术家")}, StatusPending, []int{0}},
		{"只写了主唱", Entry{Title: "千里之外", Artists: []string{"周杰伦"}}, []LibraryTrack{song("千里之外", "周杰伦", "费玉清")}, StatusPending, []int{0}},
		{"只写了主唱但时长对", Entry{Title: "千里之外", Artists: []string{"周杰伦"}, DurationMS: 255000}, []LibraryTrack{dated(song("千里之外", "周杰伦", "费玉清"), 255400)}, StatusMatched, []int{0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := matchOne(t, tt.e, tt.lib...)
			if got.Status != tt.status || !reflect.DeepEqual(got.Tracks, tt.tracks) {
				t.Fatalf("got %+v, want %s %v", got, tt.status, tt.tracks)
			}
		})
	}

	albums := []LibraryTrack{
		{SourceID: "a", SourceKey: "1", Title: "稻香", Artists: []string{"周杰伦"}, Album: "精选"},
		{SourceID: "a", SourceKey: "2", Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座"},
	}
	if got := matchOne(t, Entry{Title: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座"}, albums...); got.Status != StatusMatched || got.Tracks[0] != 1 {
		t.Errorf("album picks the release: %+v", got)
	}
	if got := matchOne(t, Entry{Title: "稻香", Artists: []string{"周杰伦"}}, albums...); got.Status != StatusPending || len(got.Tracks) != 2 {
		t.Errorf("two releases need the listener: %+v", got)
	}
	if got := matchOne(t, Entry{Title: "改过名", SourceID: "a", SourceKey: "2"}, albums...); got.Status != StatusMatched || got.Tracks[0] != 1 {
		t.Errorf("the source key is enough: %+v", got)
	}
}

func TestMatchLibraryByFileName(t *testing.T) {
	lib := []LibraryTrack{
		{Title: "一", Path: "Music/A/01.mp3"},
		{Title: "二", Path: "Music/B/01.mp3"},
		{Title: "晴天", Path: "Music/周杰伦/晴天.flac", DurationMS: 269000},
	}
	for path, want := range map[string]int{`D:\Music\B\01.flac`: 1, "../01.mp3": -1, "晴天.mp3": 2, "没有.mp3": -1} {
		p, _ := ParseM3U8("#EXTM3U\n" + path)
		got := matchOne(t, p.Entries[0], lib...)
		if want < 0 && got.Status == StatusMatched || want >= 0 && (got.Status != StatusMatched || got.Tracks[0] != want) {
			t.Errorf("%s: %+v, want %d", path, got, want)
		}
	}
	if got := matchOne(t, Entry{Title: "别的", Path: "晴天.mp3", DurationMS: 100000}, lib...); got.Status != StatusUnmatched {
		t.Errorf("a different length is a different song: %+v", got)
	}
}

func TestOwnExportsRoundTrip(t *testing.T) {
	tracks := []ExportTrack{
		{Title: "Back In Black", Artists: []string{"AC/DC"}, Album: "BIB", DurationMS: 255000, SourceID: "pack-a.b", SourceKey: "9", Path: "Music/bib.flac"},
		{Title: "本地歌", Path: "Music/本地歌.mp3"},
	}
	raw, _ := json.Marshal(ExportDocument{Format: ExportFormatName, Version: ExportVersion, Name: "我的", Tracks: tracks})
	p, err := Parse(string(raw))
	if err != nil || p.Name != "我的" || len(p.Entries) != 2 {
		t.Fatalf("%v %+v", err, p)
	}
	for i, e := range p.Entries {
		if got := (ExportTrack{e.Title, e.Artists, e.Album, e.DurationMS, e.SourceID, e.SourceKey, e.Path}); !reflect.DeepEqual(got, tracks[i]) {
			t.Errorf("track %d = %+v, want %+v", i, got, tracks[i])
		}
	}

	p, err = ParseCSV("Title,Artist\n'-Remix,'@You\n'Til Dawn,'=\n")
	if err != nil || p.Entries[0].Title != "-Remix" || p.Entries[0].Artists[0] != "@You" || p.Entries[1].Title != "'Til Dawn" {
		t.Fatalf("%v %+v", err, p.Entries)
	}
	for _, s := range []string{"-Remix", "@You", "'Til Dawn", "=1+1"} {
		p, err := ParseCSV("Title,Album\n" + QuoteCSVText(s) + ",x\n")
		if err != nil || p.Entries[0].Title != s {
			t.Errorf("%q came back as %+v (%v)", s, p.Entries, err)
		}
	}
}
