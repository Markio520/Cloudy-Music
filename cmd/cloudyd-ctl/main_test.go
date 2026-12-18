package main

import (
	"testing"
)

func TestExtractAndUnescapeJSON(t *testing.T) {
	raw := `{"path":"C:\\Users\\test\\backup-20261218.sqlite","ok":true}`
	got := unescapeJSON(extractJSONString(raw, `"path":"`))
	want := `C:\Users\test\backup-20261218.sqlite`
	if got != want {
		t.Fatalf("want %q, got %q", want, got)
	}
	ctrl := `{"addr":"127.0.0.1:54321","token":"abcdef123456","pid":1234}`
	if a := extractJSONString(ctrl, `"addr":"`); a != "127.0.0.1:54321" {
		t.Fatalf("bad addr: %q", a)
	}
	if tok := extractJSONString(ctrl, `"token":"`); tok != "abcdef123456" {
		t.Fatalf("bad token: %q", tok)
	}
}
