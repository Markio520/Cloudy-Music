package lyrics

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type ttmlSpan struct {
	role    string
	wordIdx int
}

// ParseTTML reads word-timed lyrics in the TTML of the AMLL TTML database
// (what Apple Music serves too): a <p> a line, a <span> with begin and end
// a word, the spaces between them text of their own. A span of role
// x-translation is the line's translation; romanizations and background
// vocals (x-roman, x-bg) are left out.
func ParseTTML(data []byte) []Line {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	var (
		out   []Line
		line  *Line
		spans []ttmlSpan
		plain strings.Builder
		trans strings.Builder
	)
	hasRole := func(name string) bool {
		for _, s := range spans {
			if s.role == name {
				return true
			}
		}
		return false
	}
	for {
		tok, err := d.Token()
		if err == io.EOF || err != nil && tok == nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				begin, _ := ttmlTime(attr(t, "begin"))
				end, _ := ttmlTime(attr(t, "end"))
				line = &Line{At: begin, End: end, Timed: true}
				spans = spans[:0]
				plain.Reset()
				trans.Reset()
			case "span":
				if line == nil {
					continue
				}
				role := attr(t, "role")
				activeWord := -1
				if len(spans) > 0 {
					activeWord = spans[len(spans)-1].wordIdx
				}
				spans = append(spans, ttmlSpan{role: role, wordIdx: activeWord})
				if hasRole("x-roman") || hasRole("x-bg") || hasRole("x-translation") {
					spans[len(spans)-1].wordIdx = -1
					continue
				}
				start, ok1 := ttmlTime(attr(t, "begin"))
				end, ok2 := ttmlTime(attr(t, "end"))
				if ok1 && ok2 {
					// Preserve non-whitespace leading text before the first timed span.
					if len(line.Words) == 0 && strings.TrimSpace(plain.String()) != "" {
						lead := strings.TrimLeftFunc(plain.String(), unicode.IsSpace)
						leadEnd := max(start, line.At)
						line.Words = append(line.Words, Word{Text: lead, Start: line.At, End: leadEnd})
						plain.Reset()
					}
					// If nested inside an outer timed span, detach ancestor word targets so
					// inter-span text after this child attaches in order rather than retroactively.
					for i := 0; i < len(spans)-1; i++ {
						spans[i].wordIdx = -1
					}
					line.Words = append(line.Words, Word{Start: start, End: end})
					spans[len(spans)-1].wordIdx = len(line.Words) - 1
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				if line != nil {
					if tr := strings.TrimSpace(trans.String()); tr != "" {
						line.Translation = tr
					}
					finishTTMLLine(line, plain.String())
					if line.Text != "" {
						out = append(out, *line)
					}
				}
				line = nil
				spans = spans[:0]
			case "span":
				if len(spans) > 0 {
					spans = spans[:len(spans)-1]
				}
			}
		case xml.CharData:
			if line == nil {
				continue
			}
			if hasRole("x-roman") || hasRole("x-bg") {
				continue
			}
			text := string(t)
			if hasRole("x-translation") {
				trans.WriteString(text)
				continue
			}
			wordIdx := -1
			if len(spans) > 0 {
				wordIdx = spans[len(spans)-1].wordIdx
			}
			switch {
			case wordIdx >= 0:
				line.Words[wordIdx].Text += text
			case len(line.Words) > 0:
				// Space between words belongs to the word before it.
				if strings.TrimSpace(text) == "" {
					if !strings.HasSuffix(line.Words[len(line.Words)-1].Text, " ") {
						line.Words[len(line.Words)-1].Text += " "
					}
				} else {
					line.Words[len(line.Words)-1].Text += text
				}
			default:
				plain.WriteString(text)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	for i := range out {
		l := &out[i]
		if l.Timed {
			continue
		}
		if l.End <= l.At {
			end := l.At + 6*time.Second
			if i+1 < len(out) {
				end = min(end, out[i+1].At)
			}
			l.End = max(end, l.At)
		}
		l.Words = SpreadWords(l.Text, l.At, l.End)
	}
	return out
}

// finishTTMLLine sets the line's text from its words, dropping empty ones,
// and its times from theirs where the <p> gave none.
func finishTTMLLine(l *Line, plain string) {
	words := l.Words[:0]
	for _, w := range l.Words {
		if strings.TrimSpace(w.Text) != "" {
			words = append(words, w)
		}
	}
	l.Words = words
	if len(words) == 0 {
		l.Text = strings.TrimSpace(plain)
		l.Timed = false
		return
	}
	var b strings.Builder
	for _, w := range words {
		b.WriteString(w.Text)
	}
	l.Text = strings.TrimSpace(b.String())
	if l.At == 0 || words[0].Start < l.At {
		l.At = words[0].Start
	}
	if last := words[len(words)-1].End; l.End < last {
		l.End = last
	}
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// ttmlTime reads a TTML clock time: "1:02:03.456", "02:03.456",
// "3.456" or "3.456s".
func ttmlTime(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	s = strings.TrimSuffix(s, "s")
	parts := strings.Split(s, ":")
	var total float64
	for _, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return 0, false
		}
		total = total*60 + v
	}
	ns := total * float64(time.Second)
	if math.IsNaN(ns) || math.IsInf(ns, 0) || ns < 0 || ns > float64(math.MaxInt64) {
		return 0, false
	}
	return time.Duration(ns), true
}
