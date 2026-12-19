package playlistimport

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// ---- 测试用的最小 XLSX 构造器（在内存里用 zip.Writer 拼出来） ----

type fxCell struct {
	text  string
	kind  string // "s" 共享串 / "inline" inlineStr / "num" 数字 / "" 当共享串
	style int
}

type fxSheet struct {
	name string
	rows [][]fxCell
	bom  bool
}

func fxS(s string) fxCell          { return fxCell{text: s, kind: "s"} }
func fxI(s string) fxCell          { return fxCell{text: s, kind: "inline"} }
func fxN(s string) fxCell          { return fxCell{text: s, kind: "num"} }
func fxNS(s string, st int) fxCell { return fxCell{text: s, kind: "num", style: st} }

func fxColName(i int) string {
	n := i + 1
	var b []byte
	for n > 0 {
		n--
		b = append([]byte{byte('A' + n%26)}, b...)
		n /= 26
	}
	return string(b)
}

func fxEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// buildTestXLSX 在内存里拼一个最小 xlsx：workbook + rels + sharedStrings + worksheets。
func buildTestXLSX(t *testing.T, sheets ...fxSheet) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	shared := []string{}
	sharedIdx := map[string]int{}
	addShared := func(s string) int {
		if i, ok := sharedIdx[s]; ok {
			return i
		}
		i := len(shared)
		shared = append(shared, s)
		sharedIdx[s] = i
		return i
	}

	writeFile := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}

	var wbSheets, rels strings.Builder
	usedStyle := false
	for si, sh := range sheets {
		var rows strings.Builder
		for ri, row := range sh.rows {
			var cells strings.Builder
			for ci, c := range row {
				ref := fxColName(ci) + strconv.Itoa(ri+1)
				style := ""
				if c.style != 0 {
					style = fmt.Sprintf(` s="%d"`, c.style)
					usedStyle = true
				}
				switch c.kind {
				case "inline":
					cells.WriteString(fmt.Sprintf(`<c r="%s"%s t="inlineStr"><is><t>%s</t></is></c>`, ref, style, fxEscape(c.text)))
				case "num":
					cells.WriteString(fmt.Sprintf(`<c r="%s"%s><v>%s</v></c>`, ref, style, fxEscape(c.text)))
				default:
					idx := addShared(c.text)
					cells.WriteString(fmt.Sprintf(`<c r="%s"%s t="s"><v>%d</v></c>`, ref, style, idx))
				}
			}
			rows.WriteString(fmt.Sprintf(`<row r="%d">%s</row>`, ri+1, cells.String()))
		}
		prefix := ""
		if sh.bom {
			prefix = "\ufeff"
		}
		writeFile(fmt.Sprintf("xl/worksheets/sheet%d.xml", si+1),
			prefix+`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
				`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`+
				`<sheetData>`+rows.String()+`</sheetData></worksheet>`)
		wbSheets.WriteString(fmt.Sprintf(`<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, fxEscape(sh.name), si+1, si+1))
		rels.WriteString(fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, si+1, si+1))
	}

	writeFile("xl/workbook.xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" `+
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
			`<sheets>`+wbSheets.String()+`</sheets></workbook>`)
	writeFile("xl/_rels/workbook.xml.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			rels.String()+`</Relationships>`)

	var ss strings.Builder
	for _, s := range shared {
		ss.WriteString(`<si><t xml:space="preserve">` + fxEscape(s) + `</t></si>`)
	}
	writeFile("xl/sharedStrings.xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="`+strconv.Itoa(len(shared))+`" uniqueCount="`+strconv.Itoa(len(shared))+`">`+ss.String()+`</sst>`)
	if usedStyle {
		writeFile("xl/styles.xml",
			`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
				`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`+
				`<cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="46" applyNumberFormat="1"/></cellXfs></styleSheet>`)
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// ---- XLSX 用例 ----

func TestFormatsXLSXSharedAndInline(t *testing.T) {
	data := buildTestXLSX(t, fxSheet{name: "我的歌单", rows: [][]fxCell{
		{fxS("歌曲名称"), fxS("歌手"), fxS("专辑"), fxS("时长")},
		{fxS("晴天"), fxI("周杰伦"), fxS("叶惠美"), fxN("269000")},
		{fxI("稻香"), fxI("周杰伦"), fxI("魔杰座"), fxN("223000")},
	}})
	p, err := ParseXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatXLSX || p.Count() != 2 {
		t.Fatalf("format=%q count=%d", p.Format, p.Count())
	}
	if p.Name != "我的歌单" {
		t.Fatalf("name %q", p.Name)
	}
	e := p.Entries[0]
	if e.Pos != 1 || e.Title != "晴天" || e.Artists[0] != "周杰伦" || e.Album != "叶惠美" || e.DurationMS != 269000 {
		t.Fatalf("entry0 = %+v", e)
	}
	if p.Entries[1].Title != "稻香" || p.Entries[1].DurationMS != 223000 {
		t.Fatalf("entry1 = %+v", p.Entries[1])
	}
}

func TestFormatsXLSXNoHeaderPositional(t *testing.T) {
	data := buildTestXLSX(t, fxSheet{name: "Sheet1", rows: [][]fxCell{
		{fxI("晴天"), fxI("周杰伦"), fxI("叶惠美"), fxI("4:29")},
		{fxI("稻香"), fxI("周杰伦"), fxI("魔杰座"), fxI("223")},
	}})
	p, err := ParseXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 2 || p.Entries[0].Title != "晴天" || p.Entries[0].DurationMS != 269000 {
		t.Fatalf("positional parse: %+v", p.Entries)
	}
	if len(p.Warnings) == 0 || !strings.Contains(strings.Join(p.Warnings, " "), "表头") {
		t.Fatalf("missing no-header warning: %v", p.Warnings)
	}
	if p.Entries[1].DurationMS != 223000 {
		t.Fatalf("seconds duration = %d", p.Entries[1].DurationMS)
	}
}

func TestFormatsXLSXMultiSheetAndDuplicates(t *testing.T) {
	data := buildTestXLSX(t,
		fxSheet{name: "说明", rows: [][]fxCell{{fxI("没有数据的表")}}},
		fxSheet{name: "歌单", rows: [][]fxCell{
			{fxS("歌名"), fxS("歌手")},
			{fxS("晴天"), fxS("周杰伦")},
			{fxS(""), fxS("周杰伦")}, // 缺标题
			{fxS("晴天"), fxS("周杰伦")},
		}},
	)
	p, err := ParseXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 3 || p.DuplicateCount() != 1 || p.MissingCount() != 1 {
		t.Fatalf("count=%d dup=%d missing=%d", p.Count(), p.DuplicateCount(), p.MissingCount())
	}
	if p.Name != "歌单" {
		t.Fatalf("name %q", p.Name)
	}
	if p.Missing[0].Pos != 2 || p.Entries[2].Pos != 3 {
		t.Fatalf("missing %+v", p.Missing)
	}
}

func TestFormatsXLSXTimeStyle(t *testing.T) {
	// 0.0031134259... = 269 秒 = 一天的分数（Excel 时间格式的存法）
	data := buildTestXLSX(t, fxSheet{name: "时长", rows: [][]fxCell{
		{fxS("歌名"), fxS("时长")},
		{fxS("晴天"), fxNS("0.003113425925925926", 1)},
	}})
	p, err := ParseXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Entries[0].DurationMS != 269000 {
		t.Fatalf("time style duration = %d", p.Entries[0].DurationMS)
	}
}

func TestFormatsXLSXBadInput(t *testing.T) {
	if _, err := ParseXLSX([]byte("not a zip")); err == nil {
		t.Fatal("garbage not rejected")
	}
	// 合法 zip 但没有 workbook
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	_, _ = zw.Create("a.txt")
	_ = zw.Close()
	if _, err := ParseXLSX(buf.Bytes()); err == nil {
		t.Fatal("zip without workbook not rejected")
	}
}

func TestFormatsXLSXThousandRows(t *testing.T) {
	rows := [][]fxCell{{fxS("歌名"), fxS("歌手"), fxS("专辑"), fxS("时长")}}
	for i := 0; i < 1000; i++ {
		rows = append(rows, []fxCell{
			fxI("歌曲" + strconv.Itoa(i)), fxI("歌手"), fxI("专辑"), fxN("200000"),
		})
	}
	data := buildTestXLSX(t, fxSheet{name: "千首", rows: rows})
	p, err := ParseXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 1000 || p.Entries[999].Pos != 1000 {
		t.Fatalf("count %d last %d", p.Count(), p.Entries[999].Pos)
	}
}

func TestFormatsXLSXBOMAndEmptyRows(t *testing.T) {
	data := buildTestXLSX(t, fxSheet{name: "带BOM", bom: true, rows: [][]fxCell{
		{fxS("\ufeff歌名"), fxS("歌手")},
		{},
		{fxS("晴天"), fxS("周杰伦")},
	}})
	if p, err := ParseXLSX(data); err != nil || p.Count() != 1 {
		t.Fatalf("bom: %v %+v", err, p.Entries)
	}
}
