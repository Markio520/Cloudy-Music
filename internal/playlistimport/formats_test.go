package playlistimport

import (
	"errors"
	"strings"
	"testing"
)

// ---- JSON ----

func TestFormatsJSONTopArray(t *testing.T) {
	input := `[
 {"title":"晴天","artist":"周杰伦","album":"叶惠美","duration":269000},
 {"name":"稻香","artists":["周杰伦"],"duration":"3:43"},
 {"songName":"七里香","singer":"周杰伦","时长":"4:59"}
]`
	p, err := ParseJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatJSON || p.Count() != 3 {
		t.Fatalf("format=%q count=%d", p.Format, p.Count())
	}
	e := p.Entries[0]
	if e.Title != "晴天" || e.Artists[0] != "周杰伦" || e.Album != "叶惠美" || e.DurationMS != 269000 {
		t.Fatalf("e0 = %+v", e)
	}
	if p.Entries[1].Title != "稻香" || p.Entries[1].DurationMS != 223000 {
		t.Fatalf("e1 = %+v", p.Entries[1])
	}
	if p.Entries[2].Title != "七里香" || p.Entries[2].DurationMS != 299000 {
		t.Fatalf("e2 = %+v", p.Entries[2])
	}
}

func TestFormatsJSONPlaylistObjects(t *testing.T) {
	a := `{"name":"我的通勤","tracks":[{"title":"晴天","artist":"周杰伦"}]}`
	p, err := ParseJSON(a)
	if err != nil || p.Name != "我的通勤" || p.Count() != 1 {
		t.Fatalf("flat: %v %+v", err, p)
	}
	b := `{"playlist":{"name":"夜跑","tracks":[{"title":"稻香","artist":"周杰伦"}]}}`
	p, err = ParseJSON(b)
	if err != nil || p.Name != "夜跑" || p.Count() != 1 {
		t.Fatalf("nested: %v %+v", err, p)
	}
	c := `{"songs":[{"title":"七里香"}]}`
	if p, err = ParseJSON(c); err != nil || p.Count() != 1 {
		t.Fatalf("songs: %v %+v", err, p)
	}
}

func TestFormatsJSONPlatformShapes(t *testing.T) {
	netease := `{"result":{"tracks":[{"name":"晴天","ar":[{"name":"周杰伦"}],"al":{"name":"叶惠美"},"dt":269000,"id":186016}]}}`
	p, err := ParseJSON(netease)
	if err != nil {
		t.Fatal(err)
	}
	e := p.Entries[0]
	if e.Title != "晴天" || e.Artists[0] != "周杰伦" || e.Album != "叶惠美" || e.DurationMS != 269000 || e.SourceKey != "186016" {
		t.Fatalf("netease = %+v", e)
	}

	spotify := `{"tracks":[{"Track Name":"Shape of You","Artist Name(s)":"Ed Sheeran","Album Name":"Divide","Duration (ms)":"234000","Track URI":"spotify:track:7qiZfU4dY1lWllzX7mPBI3"}]}`
	p, err = ParseJSON(spotify)
	if err != nil {
		t.Fatal(err)
	}
	e = p.Entries[0]
	if e.Title != "Shape of You" || e.Artists[0] != "Ed Sheeran" || e.Album != "Divide" ||
		e.DurationMS != 234000 || e.SourceKey != "spotify:track:7qiZfU4dY1lWllzX7mPBI3" {
		t.Fatalf("spotify = %+v", e)
	}

	apple := `{"items":[{"Name":"晴天","Artist":"周杰伦","Album":"叶惠美","Duration":"4:29"}]}`
	p, err = ParseJSON(apple)
	if err != nil || p.Entries[0].Title != "晴天" || p.Entries[0].DurationMS != 269000 {
		t.Fatalf("apple: %v %+v", err, p.Entries)
	}

	saved := `{"items":[{"added_at":"2020-01-01","track":{"name":"晴天","artists":[{"name":"周杰伦"}],"album":{"name":"叶惠美"},"duration_ms":269000,"id":"abc"}}]}`
	p, err = ParseJSON(saved)
	if err != nil || p.Entries[0].Title != "晴天" || p.Entries[0].Artists[0] != "周杰伦" || p.Entries[0].DurationMS != 269000 {
		t.Fatalf("saved track: %v %+v", err, p.Entries)
	}
}

func TestFormatsJSONDuplicatesMissing(t *testing.T) {
	input := `[{"title":"A","artist":"x"},{"title":"","artist":"x"},{"title":"A","artist":"x"}]`
	p, err := ParseJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 3 || p.DuplicateCount() != 1 || p.MissingCount() != 1 {
		t.Fatalf("count=%d dup=%d miss=%d", p.Count(), p.DuplicateCount(), p.MissingCount())
	}
	if p.Missing[0].Pos != 2 {
		t.Fatalf("missing = %+v", p.Missing)
	}
}

func TestFormatsJSONBadAndEmpty(t *testing.T) {
	if _, err := ParseJSON(`{"tracks": [`); err == nil {
		t.Fatal("bad json accepted")
	}
	if _, err := ParseJSON(`[]`); !errors.Is(err, errNoEntries) {
		t.Fatalf("empty array err = %v", err)
	}
	if _, err := ParseJSON(`{"tracks":[]}`); !errors.Is(err, errNoEntries) {
		t.Fatalf("empty tracks err = %v", err)
	}
}

func TestFormatsJSONThousand(t *testing.T) {
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < 1000; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"title":"song","artist":"artist","duration":200000}`)
	}
	b.WriteByte(']')
	p, err := ParseJSON(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 1000 || p.Entries[999].Pos != 1000 {
		t.Fatalf("count %d", p.Count())
	}
}

func TestFormatsJSONStringArray(t *testing.T) {
	p, err := ParseJSON(`["晴天 - 周杰伦","稻香 - 周杰伦"]`)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 2 || p.Entries[0].Title != "晴天" || p.Entries[0].Artists[0] != "周杰伦" {
		t.Fatalf("%+v", p.Entries)
	}
}

func TestFormatsJSONMaliciousText(t *testing.T) {
	p, err := ParseJSON(`[{"title":"; rm -rf / && echo $(id)","artist":"C:\\x"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Entries[0].Title, "rm -rf") || p.Entries[0].Artists[0] != `C:\x` {
		t.Fatalf("%+v", p.Entries[0])
	}
}

// ---- TXT ----

func TestFormatsTXTNumberedAndSeparators(t *testing.T) {
	input := "歌曲列表\n" +
		"1. 晴天 - 周杰伦\n" +
		"2、稻香 - 周杰伦\n" +
		"03 七里香 — 周杰伦\n" +
		"04\t夜曲\t周杰伦\n" +
		"5. 说好的幸福呢 by 周杰伦\n" +
		"共 5 首\n"
	p, err := ParseTXT(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatTXT || p.Count() != 5 {
		t.Fatalf("format=%q count=%d", p.Format, p.Count())
	}
	want := []string{"晴天", "稻香", "七里香", "夜曲", "说好的幸福呢"}
	for i, w := range want {
		if p.Entries[i].Title != w || p.Entries[i].Artists[0] != "周杰伦" {
			t.Fatalf("entry %d = %+v", i, p.Entries[i])
		}
	}
	if len(p.Warnings) != 2 {
		t.Fatalf("warnings = %v", p.Warnings)
	}
}

func TestFormatsTXTNoArtistAndSpaces(t *testing.T) {
	input := "  晴天   -   周杰伦  \n\n纯音乐\n晴天 - 周杰伦\n"
	p, err := ParseTXT(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 3 {
		t.Fatalf("count %d", p.Count())
	}
	if p.Entries[0].Title != "晴天" || p.Entries[0].Artists[0] != "周杰伦" {
		t.Fatalf("e0 = %+v", p.Entries[0])
	}
	if p.Entries[1].Title != "纯音乐" || len(p.Entries[1].Artists) != 0 {
		t.Fatalf("no artist = %+v", p.Entries[1])
	}
	if p.DuplicateCount() != 1 {
		t.Fatalf("dup = %d", p.DuplicateCount())
	}
}

func TestFormatsTXTMaliciousText(t *testing.T) {
	input := "x; rm -rf / && echo hit $(touch /tmp/pwned) - 某人\n" +
		"http://evil.example/x - 某人\n" +
		"C:\\x\\y - 某人\n"
	p, err := ParseTXT(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 3 {
		t.Fatalf("count %d", p.Count())
	}
	if !strings.Contains(p.Entries[0].Title, "rm -rf") || !strings.Contains(p.Entries[0].Title, "$(touch") {
		t.Fatalf("malicious text lost: %q", p.Entries[0].Title)
	}
	if p.Entries[1].Title != "http://evil.example/x" {
		t.Fatalf("url should stay text: %q", p.Entries[1].Title)
	}
}

func TestFormatsTXTThousand(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 1000; i++ {
		b.WriteString("1. song - artist\n")
	}
	p, err := ParseTXT(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 1000 || p.Entries[999].Pos != 1000 {
		t.Fatalf("count %d", p.Count())
	}
}

func TestFormatsTXTEmptyAndHeaderOnly(t *testing.T) {
	if _, err := ParseTXT(""); !errors.Is(err, errEmptyInput) {
		t.Fatalf("empty err = %v", err)
	}
	if _, err := ParseTXT("歌曲列表\n共 0 首\n"); !errors.Is(err, errNoEntries) {
		t.Fatalf("header only err = %v", err)
	}
}

// ---- M3U ----

func TestFormatsM3UBothOrders(t *testing.T) {
	// 约定：M3U/ID3 的「歌手 - 歌名」，原实现保持不变。
	input := "#EXTM3U\n#EXTINF:-1,周杰伦 - 晴天\n/a.mp3\n#EXTINF:180,稻香 - 周杰伦\n/b.mp3\n"
	p, err := ParseM3U8(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 2 {
		t.Fatalf("count %d", p.Count())
	}
	if p.Entries[0].Artists[0] != "周杰伦" || p.Entries[0].Title != "晴天" {
		t.Fatalf("e0 = %+v", p.Entries[0])
	}
	// “歌名 - 歌手” 这种写法语法上和上一种不可分，按同一约定读：左=歌手，右=歌名。
	if p.Entries[1].Artists[0] != "稻香" || p.Entries[1].Title != "周杰伦" {
		t.Fatalf("e1 = %+v", p.Entries[1])
	}
	if p.Entries[1].DurationMS != 180000 {
		t.Fatalf("duration = %d", p.Entries[1].DurationMS)
	}
}

func TestFormatsM3UNoCommaFormAndEmptyTitle(t *testing.T) {
	input := "#EXTM3U\n#EXTINF:180 周杰伦 - 晴天\n/a.mp3\n#EXTINF:-1,\n/b.mp3\n#EXTINF:-1,\ncontent://media/external/audio/media/42\n"
	p, err := ParseM3U8(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 3 {
		t.Fatalf("count %d", p.Count())
	}
	if p.Entries[0].Title != "晴天" || p.Entries[0].Artists[0] != "周杰伦" || p.Entries[0].DurationMS != 180000 {
		t.Fatalf("e0 = %+v", p.Entries[0])
	}
	// 标题空着时用文件名；地址里只有编号的仍算缺标题。
	if p.Entries[1].Title != "b" || p.Entries[1].Path != "/b.mp3" {
		t.Fatalf("e1 = %+v", p.Entries[1])
	}
	if p.MissingCount() != 1 || p.Missing[0].Pos != 3 {
		t.Fatalf("missing %+v", p.Missing)
	}
}

// ---- CSV 平台列名 ----

func TestFormatsCSVPlatformHeaders(t *testing.T) {
	netease := "歌曲名称,歌手名称,专辑名称,时长\n晴天,周杰伦,叶惠美,4:29\n"
	p, err := ParseCSV(netease)
	if err != nil || p.Count() != 1 || p.Entries[0].Title != "晴天" || p.Entries[0].Artists[0] != "周杰伦" {
		t.Fatalf("netease csv: %v %+v", err, p.Entries)
	}
	spotify := "Track Name,Artist Name(s),Album Name,Duration (ms),Track URI\nShape of You,Ed Sheeran,Divide,234000,spotify:track:abc\n"
	p, err = ParseCSV(spotify)
	if err != nil || p.Count() != 1 || p.Entries[0].Title != "Shape of You" || p.Entries[0].DurationMS != 234000 || p.Entries[0].SourceKey != "spotify:track:abc" {
		t.Fatalf("spotify csv: %v %+v", err, p.Entries)
	}
	apple := "Name,Artist,Album,Duration\n晴天,周杰伦,叶惠美,4:29\n"
	p, err = ParseCSV(apple)
	if err != nil || p.Entries[0].Title != "晴天" {
		t.Fatalf("apple csv: %v %+v", err, p.Entries)
	}
}

func TestFormatsCSVIgnoredColumns(t *testing.T) {
	input := "曲序,歌曲名称,歌手名称,专辑名称,时长,#\n1,晴天,周杰伦,叶惠美,4:29,7\n"
	p, err := ParseCSV(input)
	if err != nil || p.Count() != 1 || p.Entries[0].Title != "晴天" {
		t.Fatalf("%v %+v", err, p.Entries)
	}
}

// ---- Detect / Parse / ParseBytes ----

func TestFormatsDetectNewFormats(t *testing.T) {
	if Detect(`[{"title":"x"}]`) != FormatJSON {
		t.Error("json array not detected")
	}
	if Detect(`{"name":"x","tracks":[]}`) != FormatJSON {
		t.Error("json object not detected")
	}
	if Detect("晴天 - 周杰伦\n稻香 - 周杰伦\n") != FormatTXT {
		t.Error("txt not detected")
	}
	// 兼容旧行为：带编号的分享文案仍是 FormatShare。
	if Detect("1. 晴天 - 周杰伦\n2. 稻香 - 周杰伦\n") != FormatShare {
		t.Error("numbered share text changed")
	}
	if Detect("#EXTM3U\n#EXTINF:1,a - b\nx") != FormatM3U8 {
		t.Error("m3u8 not detected")
	}
}

func TestFormatsParseRoutesJSONAndTXT(t *testing.T) {
	p, err := Parse(`{"tracks":[{"title":"晴天","artist":"周杰伦"}]}`)
	if err != nil || p.Format != FormatJSON || p.Count() != 1 {
		t.Fatalf("Parse json: %v %+v", err, p)
	}
	p, err = Parse("晴天 - 周杰伦\n稻香 - 周杰伦\n")
	if err != nil || p.Format != FormatTXT || p.Count() != 2 {
		t.Fatalf("Parse txt: %v %+v", err, p)
	}
}

func TestFormatsParseBytesByExtensionAndMagic(t *testing.T) {
	xlsx := buildTestXLSX(t, fxSheet{name: "表", rows: [][]fxCell{
		{fxS("歌名"), fxS("歌手")}, {fxS("晴天"), fxS("周杰伦")},
	}})
	if p, err := ParseBytes(xlsx, "list.xlsx"); err != nil || p.Format != FormatXLSX || p.Count() != 1 {
		t.Fatalf("xlsx by ext: %v %+v", err, p)
	}
	if p, err := ParseBytes(xlsx, "noext"); err != nil || p.Format != FormatXLSX {
		t.Fatalf("xlsx by magic: %v %v", err, p.Format)
	}
	if p, err := ParseBytes([]byte(`[{"title":"晴天"}]`), ""); err != nil || p.Format != FormatJSON {
		t.Fatalf("json by content: %v %v", err, p.Format)
	}
	if p, err := ParseBytes([]byte("晴天 - 周杰伦\n稻香 - 周杰伦\n"), "list.txt"); err != nil || p.Format != FormatTXT {
		t.Fatalf("txt by ext: %v %v", err, p.Format)
	}
	if p, err := ParseBytes([]byte("#EXTM3U\n#EXTINF:1,歌手 - 歌名\n/a.mp3\n"), "list.m3u"); err != nil || p.Format != FormatM3U8 {
		t.Fatalf("m3u by ext: %v %v", err, p.Format)
	}
	if p, err := ParseBytes([]byte("歌名,歌手\n晴天,周杰伦\n"), "list.csv"); err != nil || p.Format != FormatCSV {
		t.Fatalf("csv by ext: %v %v", err, p.Format)
	}
	if p, err := ParseBytes([]byte("https://music.163.com/playlist?id=1\n"), ""); err != nil || p.Format != FormatLinks {
		t.Fatalf("links content: %v %v", err, p.Format)
	}
	if _, err := ParseBytes(nil, "x.txt"); !errors.Is(err, errEmptyInput) {
		t.Fatalf("empty: %v", err)
	}
}

func TestFormatsParseBytesNameDefaultEmpty(t *testing.T) {
	p, err := ParseBytes([]byte("歌名,歌手\n晴天,周杰伦\n"), "我的歌单.csv")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "" {
		t.Fatalf("ParseBytes should not invent a name from filename, got %q", p.Name)
	}
}

func TestFormatsCapEntries(t *testing.T) {
	p := Preview{}
	for i := 0; i < MaxEntries+3; i++ {
		p.Entries = append(p.Entries, Entry{Title: "x"})
	}
	capEntries(&p)
	if len(p.Entries) != MaxEntries {
		t.Fatalf("len %d", len(p.Entries))
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "截断") {
		t.Fatalf("warnings %v", p.Warnings)
	}
}
