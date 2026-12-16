package privatecloud

import (
	"strings"
	"testing"
)

func TestValidateChangeSourceKeys(t *testing.T) {
	change := func(source, key string) Change {
		return Change{ID: ID(), Kind: "add", List: "likes", Song: Song{Source: source, Key: key, Title: "t", Artist: "a", Album: "b", Duration: 1}}
	}
	valid := []struct{ source, key string }{
		{"demo", "101"},
		{"local-a", "local-a:1330348068"},
		{"source", strings.Repeat("k", 512)},
		{strings.Repeat("s", 128), "key"},
	}
	for _, v := range valid {
		if err := ValidateChange(change(v.source, v.key)); err != nil {
			t.Errorf("valid change rejected: %v %v: %v", v.source, v.key, err)
		}
	}
	invalid := []struct{ source, key string }{
		{"", "k"},
		{"s", ""},
		{"s", strings.Repeat("k", 513)},
		{strings.Repeat("s", 129), "k"},
		{"s", "a?b"},
		{"s", "a\\b"},
		{"s", "https://x"},
		{"s", "a\x00b"},
	}
	for _, v := range invalid {
		if err := ValidateChange(change(v.source, v.key)); err == nil {
			t.Errorf("invalid change accepted: %q %q", v.source, v.key)
		}
	}
	if err := ValidateChange(Change{ID: "not-hex", Kind: "add", List: "likes"}); err == nil {
		t.Error("invalid operation id accepted")
	}
}
