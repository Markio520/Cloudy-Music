package playlistimport

import "strconv"

// MaxEntries 是单次导入接受的曲目上限。超过时截断并写一条明确的警告。
const MaxEntries = 20000

// capEntries 把条目截到 MaxEntries，并留下可读的警告。
func capEntries(p *Preview) {
	if len(p.Entries) <= MaxEntries {
		return
	}
	kept := MaxEntries
	over := len(p.Entries) - kept
	p.Entries = p.Entries[:kept]
	p.Warnings = append(p.Warnings,
		"曲目超过 "+itoa(MaxEntries)+" 条上限，已截断，丢弃 "+itoa(over)+" 条")
}

func itoa(n int) string { return strconv.Itoa(n) }

// trimFloat 把浮点数写成不带多余零的文本。
func trimFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
