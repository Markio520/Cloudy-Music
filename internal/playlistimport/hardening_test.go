package playlistimport

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestXLSXColIndexBoundsAndOverflow(t *testing.T) {
	if got, ok := xlsxColIndex("A1"); !ok || got != 0 {
		t.Fatalf("A1 = (%d, %v), want (0, true)", got, ok)
	}
	if got, ok := xlsxColIndex("AMJ1"); !ok || got != xlsxMaxCols-1 {
		t.Fatalf("AMJ1 = (%d, %v), want (%d, true)", got, ok, xlsxMaxCols-1)
	}
	for _, bad := range []string{"", "123", "AMK1", "XFD1", "ZZZZZZZZZZZZZ1"} {
		if got, ok := xlsxColIndex(bad); ok {
			t.Fatalf("xlsxColIndex(%q) = (%d, true), want rejected", bad, got)
		}
	}
}

func TestXLSXTotalDecompressBudgetAndEntryLimit(t *testing.T) {
	// Exceeding xlsxMaxZipEntries must be rejected immediately.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i < xlsxMaxZipEntries+5; i++ {
		w, err := zw.Create("f" + itoa(i) + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("x"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseXLSX(buf.Bytes()); err == nil {
		t.Fatal("expected zip with too many entries to be rejected")
	}

	// Huge column ref inside a sheet must be skipped rather than triggering OOM.
	var sbuf bytes.Buffer
	szw := zip.NewWriter(&sbuf)
	writePart := func(name, body string) {
		w, err := szw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	writePart("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	writePart("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	writePart("xl/worksheets/sheet1.xml", `<worksheet><sheetData>`+
		`<row r="1"><c r="A1" t="inlineStr"><is><t>歌名</t></is></c><c r="B1" t="inlineStr"><is><t>歌手</t></is></c><c r="ZZZZZZZ1" t="inlineStr"><is><t>boom</t></is></c></row>`+
		`<row r="2"><c r="A2" t="inlineStr"><is><t>晴天</t></is></c><c r="B2" t="inlineStr"><is><t>周杰伦</t></is></c></row>`+
		`</sheetData></worksheet>`)
	if err := szw.Close(); err != nil {
		t.Fatal(err)
	}
	p, err := ParseXLSX(sbuf.Bytes())
	if err != nil || p.Count() != 1 || p.Entries[0].Title != "晴天" {
		t.Fatalf("unexpected parse result with huge col ref: %v %+v", err, p)
	}
}

func TestXLSXIsTimeFmtStripsQuotesAndBrackets(t *testing.T) {
	for _, wantTrue := range []string{"h:mm:ss", "mm:ss", "[h]:mm:ss", "[mm]:ss", "[s]", "m/d/yy h:mm", `[Red]mm:ss`} {
		if !xlsxIsTimeFmt(wantTrue) {
			t.Errorf("xlsxIsTimeFmt(%q) = false, want true", wantTrue)
		}
	}
	for _, wantFalse := range []string{"", "0.00", `0" hours"`, `0\h`, `[White]#,##0`, `[$-409]yyyy-mm-dd`, `#,##0"m:s"`} {
		if xlsxIsTimeFmt(wantFalse) {
			t.Errorf("xlsxIsTimeFmt(%q) = true, want false", wantFalse)
		}
	}
}

func TestParseDurationRejectsNaNInfNegAndRounds(t *testing.T) {
	for _, bad := range []string{"NaN", "Inf", "+Inf", "-Inf", "-10", "-1:20", "1:-20", "NaN:00", "Inf:00", "1e309"} {
		if got := parseDuration(bad, false, false); got != 0 {
			t.Errorf("parseDuration(%q) = %d, want 0", bad, got)
		}
	}
	// Rounding check (269.0/86400 days may have floating point 268999.99999...)
	if got := parseDuration("1.9999", false, true); got != 2000 {
		t.Errorf("parseDuration(1.9999s) = %d, want 2000", got)
	}
	if got := parseDuration("0:01.9996", false, false); got != 2000 {
		t.Errorf("parseDuration(0:01.9996) = %d, want 2000", got)
	}
	// xlsxCellText rejects NaN/Inf/negative on time style and rounds valid days.
	timeXfs := map[int]bool{1: true}
	for _, bad := range []string{"NaN", "Inf", "-0.5", "1e20"} {
		if got := xlsxCellText("", "1", bad, "", nil, nil, timeXfs); got != "" {
			t.Errorf("xlsxCellText(time, %q) = %q, want empty", bad, got)
		}
	}
	if got := xlsxCellText("", "1", "0.0031134259259259255", "", nil, nil, timeXfs); got != "4:29" {
		t.Errorf("xlsxCellText rounded = %q, want 4:29", got)
	}
}

func TestClassifyLinkFragmentAndCaseNormalization(t *testing.T) {
	l1 := classifyLink("https://music.163.com/#/playlist?id=123456")
	if l1.Platform != "netease" || l1.Kind != "playlist" || l1.ID != "123456" {
		t.Fatalf("netease hash playlist = %+v", l1)
	}
	l2 := classifyLink("https://music.163.com/#/song?id=186016")
	if l2.Platform != "netease" || l2.Kind != "track" || l2.ID != "186016" {
		t.Fatalf("netease hash song = %+v", l2)
	}
	l3 := classifyLink("https://music.163.com/m/#/PLAYLIST?ID=98765")
	if l3.Platform != "netease" || l3.Kind != "playlist" || l3.ID != "98765" {
		t.Fatalf("netease uppercase query = %+v", l3)
	}
	l4 := classifyLink("https://open.spotify.com/PLAYLIST/37i9dQZF1DXcBWIGoYBM5M")
	if l4.Platform != "spotify" || l4.Kind != "playlist" || l4.ID != "37i9dQZF1DXcBWIGoYBM5M" {
		t.Fatalf("spotify uppercase path = %+v", l4)
	}
}

func TestM3U8ConsecutiveExtinfAndCapEntries(t *testing.T) {
	input := "#EXTM3U\n#EXTINF:180,周杰伦 - 晴天\n#EXTINF:200,周杰伦 - 稻香\n/b.mp3\n"
	p, err := ParseM3U8(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 2 || p.Entries[0].Title != "晴天" || p.Entries[1].Title != "稻香" {
		t.Fatalf("consecutive #EXTINF dropped entry: %+v", p.Entries)
	}

	// capEntries enforced for M3U8, TXT, Share.
	var bm, bt, bs strings.Builder
	bm.WriteString("#EXTM3U\n")
	for i := 0; i < MaxEntries+5; i++ {
		bm.WriteString("#EXTINF:10,A - S\n/a.mp3\n")
		bt.WriteString("S - A\n")
		bs.WriteString("1. S - A\n")
	}
	if pm, err := ParseM3U8(bm.String()); err != nil || pm.Count() != MaxEntries || len(pm.Warnings) == 0 {
		t.Fatalf("M3U8 cap failed: err=%v count=%d warnings=%v", err, pm.Count(), pm.Warnings)
	}
	if pt, err := ParseTXT(bt.String()); err != nil || pt.Count() != MaxEntries || len(pt.Warnings) == 0 {
		t.Fatalf("TXT cap failed: err=%v count=%d warnings=%v", err, pt.Count(), pt.Warnings)
	}
	if ps, err := ParseShare(bs.String()); err != nil || ps.Count() != MaxEntries || len(ps.Warnings) == 0 {
		t.Fatalf("Share cap failed: err=%v count=%d warnings=%v", err, ps.Count(), ps.Warnings)
	}
}

func TestParseBytesExplicitTxtCsvNotHijackedAsJSON(t *testing.T) {
	txtData := []byte("[01] 晴天 - 周杰伦\n[02] 稻香 - 周杰伦\n")
	p, err := ParseBytes(txtData, "my.txt")
	if err != nil || p.Format != FormatTXT || p.Count() != 2 {
		t.Fatalf("txt with [01] misparsed: err=%v format=%q count=%d", err, p.Format, p.Count())
	}

	csvData := []byte("[01],周杰伦\n[02],林俊杰\n")
	p, err = ParseBytes(csvData, "my.csv")
	if err != nil || p.Format != FormatCSV || p.Count() != 2 {
		t.Fatalf("csv with [01] misparsed: err=%v format=%q count=%d", err, p.Format, p.Count())
	}
}

func TestAnnotateUsesFoldSetForArtistOrderAndDedup(t *testing.T) {
	input := "歌名,歌手\n珊瑚海,周杰伦 / 梁心颐\n珊瑚海,梁心颐 / 周杰伦 / 周杰伦\n"
	p, err := ParseCSV(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.DuplicateCount() != 1 {
		t.Fatalf("expected reordered/dup artists to be detected as duplicate, got %+v", p.Duplicates)
	}
}

func TestMatchBlankArtistNotStrongEvidence(t *testing.T) {
	entry := Entry{Title: "晴天", Artists: []string{"   "}}
	cand := MatchCandidate{SourceID: "s1", SourceKey: "1", Title: "晴天", Artists: []string{"\t"}, DurationMS: 269000}
	score, ok := ScoreCandidate(entry, cand)
	if !ok || score != 50 {
		t.Fatalf("blank artists should not get artist bonus: score=%d ok=%v", score, ok)
	}
	status, _ := Classify(entry, []MatchCandidate{cand}, nil)
	if status != StatusPending {
		t.Fatalf("blank artists must stay pending, got %q", status)
	}
}

func TestIsSharePreambleDoesNotDropRealSongs(t *testing.T) {
	input := "分享歌单: 夜晚精选\n1. 分享 - 伍思凯\n2. 歌单里的秘密 - 张三\n3. My Playlist - Coldplay\n"
	p, err := ParseShare(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "夜晚精选" {
		t.Fatalf("name = %q, want 夜晚精选", p.Name)
	}
	if p.Count() != 3 {
		t.Fatalf("real songs dropped by isSharePreamble: %+v", p.Entries)
	}
	if p.Entries[0].Title != "分享" || p.Entries[1].Title != "歌单里的秘密" || p.Entries[2].Title != "My Playlist" {
		t.Fatalf("unexpected titles: %+v", p.Entries)
	}
}

func TestJSONKeysPreNormalized(t *testing.T) {
	check := func(name string, keys []string) {
		for _, k := range keys {
			if normHeader(k) != k {
				t.Errorf("%s contains non-normalized key %q (norm=%q)", name, k, normHeader(k))
			}
		}
	}
	check("jsonNameKeys", jsonNameKeys)
	check("jsonTrackKeys", jsonTrackKeys)
	check("jsonTitleKeys", jsonTitleKeys)
	check("jsonArtistKeys", jsonArtistKeys)
	check("jsonAlbumKeys", jsonAlbumKeys)
	check("jsonSourceKeys", jsonSourceKeys)
	check("jsonKeyKeys", jsonKeyKeys)
	for _, a := range jsonDurationKeys {
		if normHeader(a.key) != a.key {
			t.Errorf("jsonDurationKeys contains non-normalized key %q", a.key)
		}
	}
}
