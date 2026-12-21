package playlistimport

import (
	"bytes"
	"strings"
	"unicode"
)

// ParseBytes 按文件扩展名与内容/魔数识别歌单文件格式并解析成预览。
// filename 可以为空：此时只看内容（.xlsx 的 ZIP 魔数、JSON 的 '{'/'[' 开头、
// M3U 的 #EXTM3U/#EXTINF 开头，或回退到 Detect 的文本探测）。
//
// 这个函数不读文件：data 是调用方读好的字节，一切都只是数据。
func ParseBytes(data []byte, filename string) (Preview, error) {
	ext := strings.ToLower(strings.TrimPrefix(fileExt(filename), "."))

	if len(data) == 0 {
		return Preview{Format: formatFromExt(ext)}, errEmptyInput
	}

	// 内容/魔数优先：这几类内容看一眼就能定，比扩展名更可信。
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return ParseXLSX(data)
	}
	text := string(data)
	trimmed := trimLeadingSpaceAndBOM(text)
	if hasPrefixFold(trimmed, "#EXTM3U") || hasPrefixFold(trimmed, "#EXTINF") {
		return ParseM3U8(text)
	}
	// 明确为 .txt / .csv 扩展名时，避免首行 "[01] 歌名 - 歌手" 被误判为 JSON。
	if ext != "txt" && ext != "csv" && len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return ParseJSON(text)
	}

	switch ext {
	case "xlsx":
		return ParseXLSX(data)
	case "json":
		return ParseJSON(text)
	case "txt":
		return ParseTXT(text)
	case "m3u", "m3u8":
		return ParseM3U8(text)
	case "csv":
		return ParseCSV(text)
	}

	// 没有可知的扩展名：沿用 Detect 的文本探测（M3U8/链接/CSV/TXT/分享文本）。
	return Parse(text)
}

func trimLeadingSpaceAndBOM(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	return strings.TrimLeftFunc(s, unicode.IsSpace)
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// fileExt 取出文件名里的扩展名（不含点）。同时认得 Windows 与 Unix 分隔符。
func fileExt(filename string) string {
	name := filename
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i+1:]
	}
	return ""
}

// formatFromExt 给扩展名一个 Preview.Format 的初值（解析失败时也会带上）。
func formatFromExt(ext string) Format {
	switch ext {
	case "xlsx":
		return FormatXLSX
	case "json":
		return FormatJSON
	case "txt":
		return FormatTXT
	case "m3u", "m3u8":
		return FormatM3U8
	case "csv":
		return FormatCSV
	}
	return ""
}
