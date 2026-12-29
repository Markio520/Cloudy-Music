package lyrics

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"testing"
	"time"
)

func TestFromTextSubtitleFormats(t *testing.T) {
	for _, input := range []string{
		"\ufeff[1500,900]<0,400,0>甲<400,500,0>乙",
		"[1500,900]甲(1500,400)乙(1900,500)",
		`<?xml version="1.0"?><Lyrics><Lyric_1 LyricContent="[ti:测试]&#10;[1500,900]甲(1500,400)乙(1900,500)"/></Lyrics>`,
		`<tt><body><p begin="1.5s" end="2.4s"><span begin="1.5s" end="1.9s">甲</span><span begin="1.9s" end="2.4s">乙</span></p></body></tt>`,
	} {
		lines := FromText(input)
		if len(lines) != 1 || lines[0].Text != "甲乙" || !lines[0].Timed || lines[0].At != msec(1500) ||
			lines[0].End != msec(2400) || len(lines[0].Words) != 2 || lines[0].Words[1].Start != msec(1900) {
			t.Errorf("timed format %q: %+v", input, lines)
		}
	}
}

func TestFromTextSRTBoundaries(t *testing.T) {
	text := "\ufeff1\r\n01:02:03,456 --> 01:02:04,002\r\n示例\r\nSample\r\n\r\n" +
		"2\n00:00:02.100 --> 00:00:02.500\n测试\n\n3\n00:00:09,000 --> 00:00:07,000\n无效"
	lines := FromText(text)
	if len(lines) != 2 || IsPlain(lines) || lines[0].Timed || lines[0].At != msec(2100) ||
		lines[1].At != msec(3723456) || lines[1].End != msec(3724002) ||
		lines[1].Text != "示例" || lines[1].Translation != "Sample" || len(lines[1].Words) != 2 {
		t.Fatalf("SRT cues: %+v", lines)
	}
	for _, input := range []string{"标题 --> 说明", "序号 (1,2)", "<tt>普通文本</tt>", "[12,34]示例"} {
		if got := FromText(input); len(got) != 1 || !IsPlain(got) || got[0].Text != input {
			t.Errorf("lost plain text %q: %+v", input, got)
		}
	}
}

func TestParseTTML(t *testing.T) {
	ttml := `<tt xmlns="http://www.w3.org/ns/ttml" xmlns:ttm="http://www.w3.org/ns/ttml#metadata"><body><div>` +
		`<p begin="00:20.686" end="00:22.460"><span begin="00:20.686" end="00:20.904">Hello</span> <span begin="00:20.904" end="00:21.500">world</span>` +
		`<span ttm:role="x-translation" xml:lang="zh-CN">你好世界</span><span ttm:role="x-roman">ha</span>` +
		`<span ttm:role="x-bg"><span begin="00:21.6" end="00:22">(ooh)</span></span></p>` +
		`<p begin="1:00:01.000" end="1:00:02.000"><span begin="1:00:01.000" end="1:00:02.000">晚</span></p>` +
		`</div></body></tt>`
	lines := ParseTTML([]byte(ttml))
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2: %+v", len(lines), lines)
	}
	l := lines[0]
	if l.Text != "Hello world" || l.Translation != "你好世界" || !l.Timed || len(l.Words) != 2 {
		t.Fatalf("line = %+v", l)
	}
	if l.Words[0].Text != "Hello " || l.Words[1].Start != 20904*time.Millisecond || l.At != 20686*time.Millisecond {
		t.Fatalf("words = %+v", l.Words)
	}
	if lines[1].At != time.Hour+time.Second {
		t.Fatalf("hour time = %v", lines[1].At)
	}
}

func encodeKRC(text string) string {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte(text))
	w.Close()
	b := z.Bytes()
	for i := range b {
		b[i] ^= krcKey[i%len(krcKey)]
	}
	return base64.StdEncoding.EncodeToString(append([]byte("krc1"), b...))
}

func TestKRC(t *testing.T) {
	lang := base64.StdEncoding.EncodeToString([]byte(`{"content":[{"type":0,"lyricContent":[["a"],["b"]]},{"type":1,"lyricContent":[["故事"],["译二"]]}]}`))
	text := "[ti:晴天]\n[language:" + lang + "]\n[1000,2000]<0,500,0>故<500,700,0>事\n[3000,1000]<0,300,0>二<300,700,0>行\n"
	got, err := DecodeKRC(encodeKRC(text))
	if err != nil || got != text {
		t.Fatalf("decode = %q, %v", got, err)
	}
	lines := ParseKRC(got)
	if len(lines) != 2 || lines[0].Text != "故事" || lines[0].Translation != "故事" || lines[1].Translation != "译二" {
		t.Fatalf("lines = %+v", lines)
	}
	if w := lines[0].Words[1]; w.Start != 1500*time.Millisecond || w.End != 2200*time.Millisecond {
		t.Fatalf("word = %+v", w)
	}
	if _, err := DecodeKRC(base64.StdEncoding.EncodeToString([]byte("nope"))); err == nil {
		t.Fatal("a file that is no KRC decoded")
	}
}

func TestUneven(t *testing.T) {
	even := Build("[00:01.00]一二三四\n[00:05.00]五六七八\n", "", "")
	if Uneven(even) {
		t.Fatal("words spread evenly count as timed")
	}
	timed := []Line{{Words: []Word{{"a", 0, 100 * time.Millisecond}, {"b", 100 * time.Millisecond, 600 * time.Millisecond}, {"c", 600 * time.Millisecond, 700 * time.Millisecond}}}}
	if !Uneven(timed) {
		t.Fatal("timed words count as even")
	}
}

func TestKeepTranslations(t *testing.T) {
	from := []Line{{At: time.Second, Translation: "网易"}}
	more := []Line{{At: 1100 * time.Millisecond, Translation: "机器"}, {At: 5 * time.Second}}
	got := KeepTranslations(more, from)
	if got[0].Translation != "网易" || got[1].Translation != "" {
		t.Fatalf("NetEase's translation not kept: %+v", got)
	}
	own := KeepTranslations([]Line{{At: 0, Translation: "自带"}}, []Line{{At: 0}})
	if own[0].Translation != "自带" {
		t.Fatal("a source's own translation dropped though NetEase has none")
	}
}
