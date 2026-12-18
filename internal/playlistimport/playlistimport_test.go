package playlistimport

import (
	"strings"
	"testing"
)

func TestPlaylistImportParseCSV(t *testing.T) {
	input := "\ufeff歌名,歌手,专辑,时长,平台,曲目id\r\n" +
		"\"晴天, 现场\",周杰伦,叶惠美,4:29,netease,123\r\n" +
		"稻香,周杰伦,魔杰座,223000,,\r\n"
	p, err := ParseCSV(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatCSV || p.Count() != 2 {
		t.Fatalf("format=%q count=%d", p.Format, p.Count())
	}
	e := p.Entries[0]
	if e.Pos != 1 || e.Title != "晴天, 现场" || len(e.Artists) != 1 || e.Artists[0] != "周杰伦" || e.Album != "叶惠美" {
		t.Fatalf("entry 0 = %+v", e)
	}
	if e.DurationMS != 269000 {
		t.Fatalf("4:29 duration = %d", e.DurationMS)
	}
	if e.SourceID != "netease" || e.SourceKey != "123" {
		t.Fatalf("source pair = %q %q", e.SourceID, e.SourceKey)
	}
	if p.Entries[1].DurationMS != 223000 {
		t.Fatalf("ms duration = %d", p.Entries[1].DurationMS)
	}
	if p.Entries[1].Pos != 2 {
		t.Fatalf("pos %d", p.Entries[1].Pos)
	}
}

func TestPlaylistImportParseCSVEnglishHeader(t *testing.T) {
	input := "title,artist(s),album,duration_ms,source,key\n" +
		"Song A,\"Artist 1 / Artist 2\",Album,201000,qq,999\n"
	p, err := ParseCSV(input)
	if err != nil {
		t.Fatal(err)
	}
	e := p.Entries[0]
	if e.Title != "Song A" || len(e.Artists) != 2 || e.Artists[1] != "Artist 2" || e.DurationMS != 201000 {
		t.Fatalf("entry = %+v", e)
	}
	if e.SourceID != "qq" || e.SourceKey != "999" {
		t.Fatalf("source = %q %q", e.SourceID, e.SourceKey)
	}
}

func TestPlaylistImportParseM3U8(t *testing.T) {
	input := "#EXTM3U\r\n#PLAYLIST:我的通勤\r\n" +
		"#EXTINF:245,周杰伦 - 晴天\r\n/music/1.mp3\r\n" +
		"#EXTINF:-1,稻香\r\nhttps://example.invalid/2.mp3\r\n"
	p, err := ParseM3U8(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "我的通勤" {
		t.Fatalf("name %q", p.Name)
	}
	if p.Count() != 2 {
		t.Fatalf("count %d", p.Count())
	}
	if p.Entries[0].Title != "晴天" || p.Entries[0].Artists[0] != "周杰伦" || p.Entries[0].DurationMS != 245000 {
		t.Fatalf("entry0 = %+v", p.Entries[0])
	}
	if p.Entries[1].Title != "稻香" || p.Entries[1].DurationMS != 0 {
		t.Fatalf("entry1 = %+v", p.Entries[1])
	}
	// 地址原文只在 Raw 里；绝不读取。
	if !strings.Contains(p.Entries[0].Raw, "1.mp3") {
		t.Fatalf("raw = %q", p.Entries[0].Raw)
	}
}

func TestPlaylistImportParseShareText(t *testing.T) {
	input := "分享歌单: 周杰伦精选 https://music.163.com/playlist?id=123456\n" +
		"1. 稻香 - 周杰伦\n" +
		"2. 晴天 - 周杰伦\n" +
		"3、《七里香》周杰伦\n"
	p, err := ParseShare(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatShare {
		t.Fatalf("format %q", p.Format)
	}
	if p.Name != "周杰伦精选" {
		t.Fatalf("name %q", p.Name)
	}
	if p.Count() != 3 {
		t.Fatalf("count %d: %+v", p.Count(), p.Entries)
	}
	if p.Entries[0].Title != "稻香" || p.Entries[0].Artists[0] != "周杰伦" {
		t.Fatalf("entry0 %+v", p.Entries[0])
	}
	if p.Entries[2].Title != "七里香" || p.Entries[2].Artists[0] != "周杰伦" {
		t.Fatalf("entry2 %+v", p.Entries[2])
	}
	if len(p.Links) != 1 || p.Links[0].Platform != "netease" || p.Links[0].ID != "123456" {
		t.Fatalf("links %+v", p.Links)
	}
}

func TestPlaylistImportParseLinks(t *testing.T) {
	input := "https://music.163.com/playlist?id=42\nhttps://y.qq.com/n/ryqq/playlist/123\n"
	p, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatLinks || len(p.Links) != 2 {
		t.Fatalf("format %q links %+v", p.Format, p.Links)
	}
	if p.Links[0].Platform != "netease" || p.Links[1].Platform != "qq" {
		t.Fatalf("platforms %+v", p.Links)
	}
	if p.Count() != 0 {
		t.Fatalf("links turned into entries: %+v", p.Entries)
	}
}

func TestPlaylistImportDuplicatesMissingKept(t *testing.T) {
	input := "歌名,歌手,专辑,时长\n" +
		"晴天,周杰伦,叶惠美,269000\n" +
		",,,\n" +
		"晴天,周杰伦,叶惠美,269000\n" +
		"晴天,周杰伦,叶惠美,269000\n"
	p, err := ParseCSV(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 4 {
		t.Fatalf("duplicate entries were dropped: %d", p.Count())
	}
	if p.DuplicateCount() != 2 || len(p.Duplicates) != 1 {
		t.Fatalf("duplicates %+v", p.Duplicates)
	}
	if got := p.Duplicates[0].Positions; len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 4 {
		t.Fatalf("positions %v", got)
	}
	if p.MissingCount() != 1 || p.Missing[0].Pos != 2 {
		t.Fatalf("missing %+v", p.Missing)
	}
	if p.Entries[1].Title != "" || p.Entries[1].Pos != 2 {
		t.Fatalf("missing entry %+v", p.Entries[1])
	}
	if p.Entries[2].Pos != 3 {
		t.Fatalf("original order lost: %+v", p.Entries[2])
	}
}

func TestPlaylistImportThousand(t *testing.T) {
	var b strings.Builder
	b.WriteString("title,artist,album,duration\n")
	for i := 0; i < 1000; i++ {
		b.WriteString("song")
		b.WriteString(strings.Repeat("x", i%3))
		b.WriteString(" - ")
		b.WriteString(strings.TrimSpace(strings.Join([]string{"artist"}, "")))
		b.WriteString(",artist,album,200000\n")
	}
	p, err := ParseCSV(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 1000 {
		t.Fatalf("count %d", p.Count())
	}
	if p.Entries[999].Pos != 1000 {
		t.Fatalf("last pos %d", p.Entries[999].Pos)
	}
}

func TestPlaylistImportMaliciousContentIsOnlyText(t *testing.T) {
	payload := "x; rm -rf / && echo hit $(touch /tmp/pwned) file:///etc/passwd"
	p, err := ParseShare("1. " + payload + " - someone\n")
	if err != nil {
		t.Fatal(err)
	}
	got := p.Entries[0].Title
	if !strings.Contains(got, "rm -rf") || !strings.Contains(got, "$(touch") {
		t.Fatalf("malicious text was not preserved as text: %q", got)
	}
	// A link-looking token is only recorded, never fetched.
	if len(p.Links) != 0 {
		t.Fatalf("non-http link captured: %+v", p.Links)
	}
	if p.Links == nil {
		// fine
	}
	// 文件路径只是文字，不按它读文件。
	p2, _ := ParseCSV("title,artist\n/etc/passwd,root\n")
	if p2.Entries[0].Title != "/etc/passwd" {
		t.Fatalf("path not kept as text: %+v", p2.Entries[0])
	}
}

func TestPlaylistImportNoDangerousImports(t *testing.T) {
	// 包内非测试源码不得 import 文件/网络/命令执行相关包。
	entries, err := packageFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		for _, imp := range e.imports {
			switch imp {
			case "os", "os/exec", "net", "net/http", "io/ioutil", "syscall":
				t.Errorf("%s imports %q — playlistimport must stay pure", e.name, imp)
			}
		}
	}
}

func TestPlaylistImportVersionTags(t *testing.T) {
	cases := []struct {
		title string
		want  []string
	}{
		{"晴天", nil},
		{"晴天 (Live)", []string{"live"}},
		{"晴天 - 现场版", []string{"live"}},
		{"晴天 (Cover)", []string{"cover"}},
		{"晴天 (伴奏)", []string{"instrumental"}},
		{"晴天 (Remix)", []string{"remix"}},
		{"晴天 (Remastered)", []string{"remaster"}},
		{"晴天 (Preview)", []string{"preview"}},
		{"deliver", nil},
	}
	for _, c := range cases {
		got := VersionTags(c.title)
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%q -> %v want %v", c.title, got, c.want)
		}
	}
}

func TestPlaylistImportAutoDetect(t *testing.T) {
	if Detect("#EXTM3U\n#EXTINF:1,a - b\nx") != FormatM3U8 {
		t.Error("m3u8 not detected")
	}
	if Detect("https://music.163.com/playlist?id=1\n") != FormatLinks {
		t.Error("links not detected")
	}
	if Detect("歌名,歌手\n晴天,周杰伦\n") != FormatCSV {
		t.Error("csv not detected")
	}
	if Detect("1. 晴天 - 周杰伦\n2. 稻香 - 周杰伦\n") != FormatShare {
		t.Error("share not detected")
	}
}
