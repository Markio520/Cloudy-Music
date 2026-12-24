package lyrics

import (
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	utf16 "golang.org/x/text/encoding/unicode"
)

// PLAY-04：GBK、UTF-16 和带 BOM 的歌词文件都读得出中文。
func TestDecodeLyricsFiles(t *testing.T) {
	const text = "[00:10.00]晴天，你好\n"
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"utf-8": []byte(text), "utf-8 bom": append([]byte("\xef\xbb\xbf"), text...), "gbk": gbk}
	for name, e := range map[string]utf16.Endianness{"utf-16le": utf16.LittleEndian, "utf-16be": utf16.BigEndian} {
		b, err := utf16.UTF16(e, utf16.UseBOM).NewEncoder().Bytes([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = b
	}
	for name, b := range files {
		lines := FromText(Decode(b))
		if len(lines) != 1 || lines[0].Text != "晴天，你好" || lines[0].At != 10*time.Second {
			t.Errorf("%s: %+v", name, lines)
		}
	}
}

// PLAY-06：offset 为正歌词提前，为负推后，逐字时间一起移动，不早于 0。
func TestLRCOffset(t *testing.T) {
	lines := FromText("[offset:+2000]\n[00:01.00]first\n[00:10.00]<00:10.00>one <00:11.00>two<00:12.00>\n")
	if len(lines) != 2 || lines[0].At != 0 || lines[1].At != 8*time.Second || len(lines[1].Words) != 2 ||
		lines[1].Words[1].Start != 9*time.Second || lines[1].Words[1].End != 10*time.Second || lines[1].End != 10*time.Second {
		t.Fatalf("%+v", lines)
	}
	lines = FromText("[Offset: -500]\n[00:10.00]later")
	if len(lines) != 1 || lines[0].At != 10500*time.Millisecond {
		t.Fatalf("%+v", lines)
	}
}
