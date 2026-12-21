package lyrics

import (
	"strings"
	"testing"
	"time"
)

func TestParseLRCFracNoOverflow(t *testing.T) {
	// 12 fractional digits previously overflowed int64 when multiplied by time.Second.
	lines := FromText("[00:01.123456789999]Hi\n[00:02.500000000000]Bye\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines: %+v", len(lines), lines)
	}
	want0 := time.Second + 123456789*time.Nanosecond
	if lines[0].At != want0 {
		t.Fatalf("line 0 At = %v, want %v", lines[0].At, want0)
	}
	want1 := 2*time.Second + 500*time.Millisecond
	if lines[1].At != want1 {
		t.Fatalf("line 1 At = %v, want %v", lines[1].At, want1)
	}
}

func TestParseKRCSortsByTime(t *testing.T) {
	text := "[5000,1000]<0,500,0>后<500,500,0>唱\n[1000,1000]<0,500,0>先<500,500,0>唱\n"
	lines := ParseKRC(text)
	if len(lines) != 2 {
		t.Fatalf("got %d lines", len(lines))
	}
	if lines[0].Text != "先唱" || lines[1].Text != "后唱" {
		t.Fatalf("ParseKRC not sorted: %+v", lines)
	}
}

func TestParseTTMLPlainNestedSortAndNaN(t *testing.T) {
	ttml := `<tt xmlns="http://www.w3.org/ns/ttml" xmlns:ttm="http://www.w3.org/ns/ttml#metadata"><body><div>` +
		`<p begin="00:10.000" end="00:13.000">Plain line<span ttm:role="x-translation"><span>纯文本翻译</span></span></p>` +
		`<p begin="00:05.000" end="00:08.000"><span begin="00:05.000" end="00:06.000">Hel<span>lo</span>!</span> ` +
		`<span begin="00:06.000" end="00:08.000"><span begin="00:06.000" end="00:07.000">big</span> <span begin="00:07.000" end="00:08.000">world</span></span></p>` +
		`<p begin="NaN" end="Inf"><span begin="NaN" end="Inf">bad</span></p>` +
		`</div></body></tt>`
	lines := ParseTTML([]byte(ttml))
	// Check sorting and plain/nested handling.
	if len(lines) < 2 {
		t.Fatalf("lines = %+v", lines)
	}
	// Verify ttmlTime rejects NaN/Inf/negative.
	for _, bad := range []string{"NaN", "Inf", "+Inf", "-Inf", "-1s", "999999999999999s"} {
		if _, ok := ttmlTime(bad); ok {
			t.Errorf("ttmlTime(%q) should be rejected", bad)
		}
	}
	var timedLine, plainLine *Line
	for i := range lines {
		if lines[i].Text == "Hello! big world" {
			timedLine = &lines[i]
		}
		if lines[i].Text == "Plain line" {
			plainLine = &lines[i]
		}
	}
	if timedLine == nil {
		t.Fatalf("nested span line missing or mangled: %+v", lines)
	}
	if !timedLine.Timed || len(timedLine.Words) != 3 || timedLine.Words[0].Text != "Hello! " {
		t.Fatalf("nested span words = %+v", timedLine.Words)
	}
	if plainLine == nil {
		t.Fatalf("plain <p> line missing: %+v", lines)
	}
	if plainLine.Timed || plainLine.Translation != "纯文本翻译" || len(plainLine.Words) == 0 {
		t.Fatalf("plain <p> line = %+v", plainLine)
	}
	for i := 1; i < len(lines); i++ {
		if lines[i].At < lines[i-1].At {
			t.Fatalf("ParseTTML not sorted at %d: %v < %v", i, lines[i].At, lines[i-1].At)
		}
	}
}

func TestFoldSameTimeSkipsEmptyLineBetweenGroup(t *testing.T) {
	text := "[00:10.00]出会った\n[00:10.00]\n[00:10.00]从相遇那一刻起\n" +
		"[00:15.00]みんな\n[00:15.00]\n[00:15.00]大家\n"
	lines := FromText(text)
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %+v", len(lines), lines)
	}
	if lines[0].Text != "出会った" || lines[0].Translation != "从相遇那一刻起" {
		t.Fatalf("line 0 = %+v", lines[0])
	}
	if lines[1].Text != "みんな" || lines[1].Translation != "大家" {
		t.Fatalf("line 1 = %+v", lines[1])
	}
}

func TestParseYRCParenthesesAndCRLF(t *testing.T) {
	yrc := "[1000,3000](1000,1000,0)爱(Love)(2000,500,0) (2500,500,0)(yeah)\r\n"
	lines := Build("", "", yrc)
	if len(lines) != 1 {
		t.Fatalf("got %d lines: %+v", len(lines), lines)
	}
	if lines[0].Text != "爱(Love) (yeah)" {
		t.Fatalf("Text = %q, want %q", lines[0].Text, "爱(Love) (yeah)")
	}
	for i, w := range lines[0].Words {
		if strings.Contains(w.Text, "\r") {
			t.Fatalf("word %d contains CR: %q", i, w.Text)
		}
	}
	if len(lines[0].Words) != 2 || lines[0].Words[0].Text != "爱(Love) " || lines[0].Words[1].Text != "(yeah)" {
		t.Fatalf("Words = %+v", lines[0].Words)
	}
}

func TestKeepTranslationsAndRomanSingleAlign(t *testing.T) {
	from := []Line{
		{At: 1 * time.Second, Text: "君の名は", Translation: "你的名字", Roman: "kimi no na wa"},
		{At: 5 * time.Second, Text: "夢", Translation: "梦", Roman: "yume"},
	}
	more := []Line{
		{At: 3 * time.Second, Text: "君の名は"},
		{At: 7 * time.Second, Text: "夢"},
	}
	got := KeepTranslations(more, from)
	if got[0].Translation != "你的名字" || got[0].Roman != "kimi no na wa" {
		t.Fatalf("line 0 = %+v", got[0])
	}
	if got[1].Translation != "梦" || got[1].Roman != "yume" {
		t.Fatalf("line 1 = %+v", got[1])
	}
}
