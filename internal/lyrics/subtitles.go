package lyrics

import (
	"encoding/xml"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ttmlRoot    = regexp.MustCompile(`<(?:[\w.-]+:)?tt(?:\s|>)`)
	qrcWordTime = regexp.MustCompile(`\(\d{1,9},\d{1,9}\)`)
	srtCue      = regexp.MustCompile(`^(\d{1,3}:[0-5]\d:[0-5]\d[,.]\d{1,3})\s*-->\s*(\d{1,3}:[0-5]\d:[0-5]\d[,.]\d{1,3})(?:\s+.*)?$`)
)

// Plain QRC uses the same line clocks as YRC, but puts each absolute
// (start,duration) after its word. Some files wrap the text in XML.
func parseQRC(text string) []Line {
	if strings.HasPrefix(text, "<") {
		d := xml.NewDecoder(strings.NewReader(text))
		for {
			token, err := d.Token()
			if err != nil {
				return nil
			}
			if elem, ok := token.(xml.StartElement); ok {
				if content := attr(elem, "LyricContent"); content != "" {
					text = content
					break
				}
			}
		}
	}
	var yrc strings.Builder
	for raw := range strings.SplitSeq(text, "\n") {
		raw = strings.TrimSpace(raw)
		header := yrcLine.FindString(raw)
		if header == "" {
			continue
		}
		body := raw[len(header):]
		marks := qrcWordTime.FindAllStringIndex(body, -1)
		if len(marks) == 0 {
			continue
		}
		yrc.WriteString(header)
		at := 0
		for _, mark := range marks {
			yrc.WriteString(body[mark[0] : mark[1]-1])
			yrc.WriteString(",0)")
			yrc.WriteString(body[at:mark[0]])
			at = mark[1]
		}
		yrc.WriteString(body[at:])
		yrc.WriteByte('\n')
	}
	return parseYRC(yrc.String())
}

// SRT has line timing only. Cloudy's bilingual exports put the translation
// on a second line within the same cue.
func parseSRT(text string) []Line {
	var out []Line
	rows := strings.Split(text, "\n")
	for i := 0; i < len(rows); i++ {
		cue := srtCue.FindStringSubmatch(strings.TrimSpace(rows[i]))
		if cue == nil {
			continue
		}
		start, _ := ttmlTime(strings.ReplaceAll(cue[1], ",", "."))
		end, _ := ttmlTime(strings.ReplaceAll(cue[2], ",", "."))
		start, end = start.Round(time.Millisecond), end.Round(time.Millisecond)
		if end <= start {
			continue
		}
		first := i + 1
		for i = first; i < len(rows) && strings.TrimSpace(rows[i]) != ""; i++ {
		}
		if i == first {
			continue
		}
		line := Line{At: start, End: end, Text: strings.TrimSpace(rows[first])}
		line.Translation = strings.TrimSpace(strings.Join(rows[first+1:i], "\n"))
		line.Words = SpreadWords(line.Text, start, end)
		out = append(out, line)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}
