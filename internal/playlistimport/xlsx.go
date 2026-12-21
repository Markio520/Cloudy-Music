package playlistimport

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
)

// xlsxPartLimit 是单个 XML 部件解压后的读取上限，防止压缩炸弹。
const (
	xlsxPartLimit     = 32 << 20
	xlsxTotalLimit    = 64 << 20
	xlsxMaxCols       = 1024
	xlsxMaxZipEntries = 2048
	xlsxMaxSheets     = 64
	xlsxMaxRows       = MaxEntries + 1024
)

var errXLSXTooLarge = errors.New("XLSX 文件解压体积或条目数超过安全上限")

type xlsxBudget struct {
	remaining int64
}

func (b *xlsxBudget) readFile(f *zip.File) ([]byte, error) {
	if b.remaining <= 0 {
		return nil, errXLSXTooLarge
	}
	limit := int64(xlsxPartLimit)
	if b.remaining < limit {
		limit = b.remaining
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		b.remaining = 0
		return nil, errXLSXTooLarge
	}
	b.remaining -= int64(len(data))
	return bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), nil
}

func (b *xlsxBudget) readPart(parts map[string]*zip.File, name string) ([]byte, error) {
	f, ok := parts[strings.ToLower(name)]
	if !ok {
		return nil, errors.New("缺少部件 " + name)
	}
	return b.readFile(f)
}

// ParseXLSX 用标准库（archive/zip + encoding/xml）读最小 XLSX：
// xl/workbook.xml 的 sheet 名与关系、xl/_rels/workbook.xml.rels 的 sheet 路径、
// xl/sharedStrings.xml 共享字符串、xl/worksheets/sheet*.xml 的单元格值。
//
// 只读单元格的“值”，不求值公式、不解析批注/图片/条件格式。多 sheet 时取
// 第一个能解析出曲目行的 sheet。超过 MaxEntries 截断并写警告。
func ParseXLSX(data []byte) (Preview, error) {
	p := Preview{Format: FormatXLSX}
	if len(data) == 0 {
		return p, errEmptyInput
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return p, errors.New("不是有效的 XLSX 文件（ZIP 读取失败）")
	}
	if len(zr.File) > xlsxMaxZipEntries {
		return p, errXLSXTooLarge
	}
	parts := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		parts[strings.ToLower(strings.TrimPrefix(f.Name, "/"))] = f
	}
	if _, ok := parts["xl/workbook.xml"]; !ok {
		return p, errors.New("不是有效的 XLSX 文件（缺少 xl/workbook.xml）")
	}

	budget := &xlsxBudget{remaining: xlsxTotalLimit}
	sheets, err := xlsxSheets(parts, budget)
	if err != nil {
		return p, err
	}
	if len(sheets) == 0 {
		return p, errors.New("XLSX 里没有工作表")
	}
	shared, err := xlsxSharedStrings(parts, budget)
	if err != nil {
		return p, err
	}
	timeXfs, err := xlsxTimeStyles(parts, budget)
	if err != nil {
		return p, err
	}

	var used *Preview
	var skipped []string
	scannedSheets := 0
	for _, sh := range sheets {
		if scannedSheets >= xlsxMaxSheets {
			break
		}
		scannedSheets++
		f, ok := parts[strings.ToLower(sh.target)]
		if !ok {
			skipped = append(skipped, sh.name)
			continue
		}
		rows, err := xlsxSheetRows(f, shared, timeXfs, budget)
		if err != nil {
			if errors.Is(err, errXLSXTooLarge) {
				return p, err
			}
			skipped = append(skipped, sh.name)
			continue
		}
		cand := Preview{Format: FormatXLSX}
		rows, titleName := xlsxDropTitleRow(rows)
		if err := tableToPreview(&cand, rows, tableOptions{
			rawSep:       " | ",
			skipBlankRow: true,
			noHeaderWarn: "工作表没有可识别的表头，按 歌名, 歌手, 专辑, 时长 的列序解析",
		}); err != nil {
			skipped = append(skipped, sh.name)
			continue
		}
		if cand.Count() == 0 {
			skipped = append(skipped, sh.name)
			continue
		}
		// 无表头时只按列位置猜；要求至少有一行有 2 列以上像曲目行的内容，
		// 免得把只有一句说明文字的工作表当成歌单。
		if !xlsxRowHasHeader(rows) && !xlsxRowsLookLikeTracks(rows) {
			skipped = append(skipped, sh.name)
			continue
		}
		if name := xlsxSheetName(titleName, sh.name); name != "" {
			cand.Name = name
		}
		used = &cand
		break
	}
	if used == nil {
		return p, errNoEntries
	}
	p = *used
	if len(skipped) > 0 {
		p.Warnings = append(p.Warnings,
			"已忽略没有曲目行的工作表: "+truncateRunes(strings.Join(skipped, "、"), 120))
	}
	capEntries(&p)
	annotate(&p)
	return p, nil
}

// xlsxSheetRef 是 workbook 里的一张表与它对应的 XML 路径。
type xlsxSheetRef struct {
	name   string
	rid    string
	target string
}

// xlsxSheets 从 workbook.xml + 关系表得到 sheet 顺序、名字与路径。
func xlsxSheets(parts map[string]*zip.File, budget *xlsxBudget) ([]xlsxSheetRef, error) {
	wb, err := budget.readPart(parts, "xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	var out []xlsxSheetRef
	dec := xml.NewDecoder(bytes.NewReader(wb))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "sheet" {
			continue
		}
		var ref xlsxSheetRef
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "name":
				ref.name = strings.TrimSpace(a.Value)
			case "id": // r:id（关系 id）
				if ref.rid == "" {
					ref.rid = a.Value
				}
			}
		}
		out = append(out, ref)
	}
	if len(out) == 0 {
		// 有的导出器只写 sheet 名而不写 sheets 包装；退回到 zip 里的 sheet 文件顺序。
		out = xlsxFallbackSheets(parts)
		return out, nil
	}
	rels, err := xlsxRels(parts, budget)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if t, ok := rels[out[i].rid]; ok {
			out[i].target = t
			continue
		}
		out[i].target = "xl/worksheets/sheet" + strconv.Itoa(i+1) + ".xml"
	}
	return out, nil
}

// xlsxFallbackSheets 在没有 sheet 清单时按文件名顺序兜底。
func xlsxFallbackSheets(parts map[string]*zip.File) []xlsxSheetRef {
	var names []string
	for n := range parts {
		if strings.HasPrefix(n, "xl/worksheets/") && strings.HasSuffix(n, ".xml") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	out := make([]xlsxSheetRef, 0, len(names))
	for i, n := range names {
		out = append(out, xlsxSheetRef{
			name:   "Sheet" + strconv.Itoa(i+1),
			target: n,
		})
	}
	return out
}

// xlsxRels 读 workbook 的关系表：rId → 相对 xl/ 的路径。
func xlsxRels(parts map[string]*zip.File, budget *xlsxBudget) (map[string]string, error) {
	out := map[string]string{}
	f, ok := parts["xl/_rels/workbook.xml.rels"]
	if !ok {
		return out, nil
	}
	raw, err := budget.readFile(f)
	if err != nil {
		if errors.Is(err, errXLSXTooLarge) {
			return nil, err
		}
		return out, nil
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			return out, nil
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		var id, target string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "Id":
				id = a.Value
			case "Target":
				target = a.Value
			}
		}
		if id != "" && target != "" {
			out[id] = xlsxResolveTarget(target)
		}
	}
}

// xlsxResolveTarget 把关系里的 Target 变成 zip 内的路径。
func xlsxResolveTarget(target string) string {
	t := strings.TrimSpace(strings.ReplaceAll(target, `\`, "/"))
	switch {
	case strings.HasPrefix(t, "/"):
		return strings.TrimPrefix(t, "/")
	case strings.HasPrefix(t, "../"):
		return strings.TrimPrefix(t, "../")
	case strings.HasPrefix(t, "xl/"):
		return t
	default:
		return "xl/" + t
	}
}

// xlsxSharedStrings 读共享字符串表（含富文本的多个 <r><t>）。
func xlsxSharedStrings(parts map[string]*zip.File, budget *xlsxBudget) ([]string, error) {
	f, ok := parts["xl/sharedstrings.xml"]
	if !ok {
		// 没有共享串表是合法的（全 inlineStr 的工作簿）。
		return nil, nil
	}
	raw, err := budget.readFile(f)
	if err != nil {
		return nil, err
	}
	var sst struct {
		SI []struct {
			T string `xml:"t"`
			R []struct {
				T string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	if err := xml.Unmarshal(raw, &sst); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(sst.SI))
	for _, si := range sst.SI {
		var b strings.Builder
		b.WriteString(si.T)
		for _, r := range si.R {
			b.WriteString(r.T)
		}
		out = append(out, b.String())
	}
	return out, nil
}

// xlsxTimeStyles 返回“是时间/时长格式”的 cellXfs 下标集合。
func xlsxTimeStyles(parts map[string]*zip.File, budget *xlsxBudget) (map[int]bool, error) {
	out := map[int]bool{}
	f, ok := parts["xl/styles.xml"]
	if !ok {
		return out, nil
	}
	raw, err := budget.readFile(f)
	if err != nil {
		if errors.Is(err, errXLSXTooLarge) {
			return nil, err
		}
		return out, nil
	}
	var st struct {
		NumFmts struct {
			NumFmt []struct {
				ID   string `xml:"numFmtId,attr"`
				Code string `xml:"formatCode,attr"`
			} `xml:"numFmt"`
		} `xml:"numFmts"`
		CellXfs struct {
			Xf []struct {
				NumFmtID string `xml:"numFmtId,attr"`
			} `xml:"xf"`
		} `xml:"cellXfs"`
	}
	if err := xml.Unmarshal(raw, &st); err != nil {
		return out, nil
	}
	custom := map[string]string{}
	for _, nf := range st.NumFmts.NumFmt {
		custom[nf.ID] = nf.Code
	}
	for i, xf := range st.CellXfs.Xf {
		code, ok := custom[xf.NumFmtID]
		if !ok {
			code = xlsxBuiltinFmt(xf.NumFmtID)
		}
		if xlsxIsTimeFmt(code) {
			out[i] = true
		}
	}
	return out, nil
}

// xlsxBuiltinFmt 给内置 numFmtId 一个等价格式串（只列与时间有关的）。
func xlsxBuiltinFmt(id string) string {
	switch id {
	case "18", "19", "20", "21":
		return "h:mm:ss"
	case "45", "46", "47":
		return "mm:ss"
	case "22":
		return "m/d/yy h:mm"
	case "14", "15", "16", "17":
		return "m/d/yy"
	}
	return ""
}

// xlsxIsTimeFmt 判断一个数字格式是不是时间/时长（而不是纯日期或纯数字）。
// 真正剥离双引号字面量、反斜杠/下划线/星号转义字符以及颜色/地区/条件 [...] 段，
// 仅保留累计时长标记（[h]/[hh]/[m]/[mm]/[s]/[ss]）与有效时间格式字符。
func xlsxIsTimeFmt(code string) bool {
	if code == "" {
		return false
	}
	var b strings.Builder
	b.Grow(len(code))
	inQuote := false
	for i := 0; i < len(code); i++ {
		ch := code[i]
		if inQuote {
			if ch == '"' {
				inQuote = false
			}
			continue
		}
		switch ch {
		case '"':
			inQuote = true
		case '\\', '_', '*':
			// 跳过紧随其后的单个字面字符
			i++
		case '[':
			end := strings.IndexByte(code[i+1:], ']')
			if end < 0 {
				// 未闭合的括号，丢弃剩余部分
				i = len(code)
				break
			}
			inner := strings.ToLower(strings.TrimSpace(code[i+1 : i+1+end]))
			if xlsxIsElapsedUnit(inner) {
				return true
			}
			i += 1 + end
		default:
			if ch >= 'A' && ch <= 'Z' {
				ch += 'a' - 'A'
			}
			b.WriteByte(ch)
		}
	}
	c := b.String()
	return strings.Contains(c, "h") || strings.Contains(c, ":m") || strings.Contains(c, "m:s") || strings.Contains(c, ":s")
}

func xlsxIsElapsedUnit(s string) bool {
	switch s {
	case "h", "hh", "m", "mm", "s", "ss":
		return true
	}
	return false
}

// xlsxSheetRows 把一张工作表读成二维字符串表。空单元格补空串，
// 合并单元格造成的缺格按列号留空。
func xlsxSheetRows(f *zip.File, shared []string, timeXfs map[int]bool, budget *xlsxBudget) ([][]string, error) {
	raw, err := budget.readFile(f)
	if err != nil {
		return nil, err
	}
	var sheet struct {
		SheetData struct {
			Row []struct {
				R string `xml:"r,attr"`
				C []struct {
					R  string `xml:"r,attr"`
					T  string `xml:"t,attr"`
					S  string `xml:"s,attr"`
					V  string `xml:"v"`
					IS struct {
						T string `xml:"t"`
						R []struct {
							T string `xml:"t"`
						} `xml:"r"`
					} `xml:"is"`
				} `xml:"c"`
			} `xml:"row"`
		} `xml:"sheetData"`
	}
	if err := xml.Unmarshal(raw, &sheet); err != nil {
		return nil, err
	}
	rowLimit := len(sheet.SheetData.Row)
	if rowLimit > xlsxMaxRows {
		rowLimit = xlsxMaxRows
	}
	rows := make([][]string, 0, rowLimit)
	for _, row := range sheet.SheetData.Row[:rowLimit] {
		var cells []string
		for i, c := range row.C {
			col := i
			if c.R != "" {
				n, ok := xlsxColIndex(c.R)
				if !ok {
					continue
				}
				col = n
			}
			if col < 0 || col >= xlsxMaxCols {
				continue
			}
			for len(cells) <= col {
				cells = append(cells, "")
			}
			cells[col] = xlsxCellText(c.T, c.S, c.V, c.IS.T, c.IS.R, shared, timeXfs)
		}
		for len(cells) > 0 && strings.TrimSpace(cells[len(cells)-1]) == "" {
			cells = cells[:len(cells)-1]
		}
		rows = append(rows, cells)
	}
	return rows, nil
}

// xlsxCellText 求一个单元格的文本值。
func xlsxCellText(typ, style, v, inlineT string, inlineR []struct {
	T string `xml:"t"`
}, shared []string, timeXfs map[int]bool) string {
	switch typ {
	case "s": // 共享字符串索引
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n < len(shared) {
			return xlsxClean(shared[n])
		}
		return ""
	case "inlineStr":
		var b strings.Builder
		b.WriteString(inlineT)
		for _, r := range inlineR {
			b.WriteString(r.T)
		}
		if b.Len() > 0 {
			return xlsxClean(b.String())
		}
		return xlsxClean(v)
	case "str", "d":
		return xlsxClean(v)
	case "b":
		if strings.TrimSpace(v) == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "e":
		return ""
	}
	// 数字：时间/时长格式按“一天的分数”换算成 h:mm:ss。
	num := strings.TrimSpace(v)
	if num == "" {
		return ""
	}
	if idx, err := strconv.Atoi(style); err == nil && timeXfs[idx] {
		if days, err := strconv.ParseFloat(num, 64); err == nil && isFiniteNonNeg(days) && days <= 1e7 {
			return xlsxClock(int64(days*86400*1000 + 0.5))
		}
		return ""
	}
	return xlsxClean(num)
}

// xlsxClock 把毫秒写成 h:mm:ss（有毫秒时补 .mmm）。
func xlsxClock(ms int64) string {
	if ms <= 0 {
		return "0:00"
	}
	h := ms / 3600000
	m := (ms % 3600000) / 60000
	s := (ms % 60000) / 1000
	frac := ms % 1000
	var b strings.Builder
	if h > 0 {
		b.WriteString(strconv.FormatInt(h, 10))
		b.WriteString(":")
		if m < 10 {
			b.WriteString("0")
		}
	}
	b.WriteString(strconv.FormatInt(m, 10))
	b.WriteString(":")
	if s < 10 {
		b.WriteString("0")
	}
	b.WriteString(strconv.FormatInt(s, 10))
	if frac > 0 {
		f := strconv.FormatInt(frac, 10)
		for len(f) < 3 {
			f = "0" + f
		}
		b.WriteString(".")
		b.WriteString(strings.TrimRight(f, "0"))
	}
	return b.String()
}

// xlsxClean 去掉首尾空白与 BOM。
func xlsxClean(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
}

// xlsxColIndex 把 "B7" 这样的单元格引用转成 0 起的列号，限制合理列上限并拦截乘法溢出。
func xlsxColIndex(ref string) (int, bool) {
	n, seen := 0, false
	for _, r := range ref {
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if r < 'A' || r > 'Z' {
			break
		}
		d := int(r - 'A' + 1)
		if n > (xlsxMaxCols-d)/26 {
			return 0, false
		}
		n = n*26 + d
		seen = true
	}
	if !seen || n <= 0 || n > xlsxMaxCols {
		return 0, false
	}
	return n - 1, true
}

// xlsxDropTitleRow 处理“第一行是合并标题”的常见导出：第一行只有一个非空格，
// 第二行有多个格时，把第一行当表名取出并从数据里去掉。
func xlsxDropTitleRow(rows [][]string) ([][]string, string) {
	if len(rows) < 2 {
		return rows, ""
	}
	first, second := rows[0], rows[1]
	nonEmpty := 0
	text := ""
	for _, c := range first {
		if strings.TrimSpace(c) != "" {
			nonEmpty++
			text = strings.TrimSpace(c)
		}
	}
	if nonEmpty != 1 {
		return rows, ""
	}
	n2 := 0
	for _, c := range second {
		if strings.TrimSpace(c) != "" {
			n2++
		}
	}
	if n2 < 2 {
		return rows, ""
	}
	if _, ok := csvColumns[normHeader(text)]; ok {
		// 第一行其实是表头，不能当标题。
		return rows, ""
	}
	return rows[1:], text
}

// xlsxSheetName 决定用哪个名字作为预览名：优先工作表内的标题行，
// 否则用 sheet 名（不含 # / \ 之类可疑字符时）。
func xlsxSheetName(titleRow, sheet string) string {
	if n := strings.TrimSpace(titleRow); n != "" && xlsxNameOK(n) {
		return n
	}
	if n := strings.TrimSpace(sheet); n != "" && xlsxNameOK(n) {
		return n
	}
	return ""
}

// xlsxNameOK 判断一个名字是否适合当歌单名。
func xlsxNameOK(s string) bool {
	if s == "" || len([]rune(s)) > 80 {
		return false
	}
	return !strings.ContainsAny(s, "#/\\")
}

// xlsxRowHasHeader 看首行是否是能被 csvColumns 认出的表头。
func xlsxRowHasHeader(rows [][]string) bool {
	if len(rows) == 0 {
		return false
	}
	for _, f := range rows[0] {
		if c, ok := csvColumns[normHeader(f)]; ok && c != "ignore" {
			return true
		}
	}
	return false
}

// xlsxRowsLookLikeTracks 看有没有一行是“多列、像曲目”的行（无表头时的门槛）。
func xlsxRowsLookLikeTracks(rows [][]string) bool {
	for _, r := range rows {
		n := 0
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				n++
			}
		}
		if n >= 2 {
			return true
		}
	}
	return false
}
