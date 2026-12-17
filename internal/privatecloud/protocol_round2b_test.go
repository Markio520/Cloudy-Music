package privatecloud

import (
	"strings"
	"testing"
)

func replayTestChange(mutate func(*Change)) Change {
	c := Change{ID: ID(), Kind: "add", List: "likes", Song: Song{Source: "demo", Key: "one", Title: "example", Artist: "singer", Album: "record", Duration: 1000}}
	mutate(&c)
	return c
}

func TestReplayChangeNormalizesPresentationWhitespace(t *testing.T) {
	c := replayTestChange(func(c *Change) { c.Song.Title = "first\nsecond"; c.Song.Artist = "a\tb"; c.Song.Album = "x\ry" })
	if c.Validate() == nil {
		t.Fatal("new write validation must reject a newline title")
	}
	got, ok := replayChange(c)
	if !ok {
		t.Fatal("legacy whitespace title could not be replayed")
	}
	if got.Song.Title != "first second" || got.Song.Artist != "a b" || got.Song.Album != "x y" {
		t.Fatalf("whitespace not normalized: %+v", got.Song)
	}
	if got.ID != c.ID || got.Kind != c.Kind || got.List != c.List || got.Song.Source != c.Song.Source || got.Song.Key != c.Song.Key || got.Song.Duration != c.Song.Duration {
		t.Fatalf("replay changed identity fields: %+v", got)
	}
	if got.Validate() != nil {
		t.Fatalf("normalized change is invalid: %v", got.Validate())
	}
}

func TestReplayChangeRejectsIdentityFieldDamage(t *testing.T) {
	bad := []Change{
		replayTestChange(func(c *Change) { c.Song.Source = "de\nmo" }),
		replayTestChange(func(c *Change) { c.Song.Key = "a\tb" }),
		replayTestChange(func(c *Change) { c.Song.Title = "a\x00b" }),
		replayTestChange(func(c *Change) { c.Song.Title = "a\u202eb" }),
		replayTestChange(func(c *Change) { c.Song.Key = strings.Repeat("k", 513) }),
		replayTestChange(func(c *Change) { c.Kind = "rename"; c.Name = "ok\nname" }),
	}
	for i, c := range bad {
		if _, ok := replayChange(c); ok {
			t.Errorf("case %d: damaged legacy change accepted: %+v", i, c)
		}
	}
	good := replayTestChange(func(c *Change) {})
	if got, ok := replayChange(good); !ok || got != good {
		t.Fatalf("valid change was changed by replay: %+v %v", got, ok)
	}
}
