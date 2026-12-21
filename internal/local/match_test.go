package local

import "testing"

func TestFoldAndMatchKey(t *testing.T) {
	if got := Fold("　Ｈｅｌｌｏ  World！ "); got != "helloworld!" {
		t.Fatalf("Fold() = %q, want %q", got, "helloworld!")
	}
	if got := MatchKey("晴天", "周杰伦"); got != "晴天\x00周杰伦" {
		t.Fatalf("MatchKey() = %q, want %q", got, "晴天\x00周杰伦")
	}
	if got := MatchKey("晴天", "未知歌手"); got != "" {
		t.Fatalf("MatchKey(unknown artist) = %q, want empty", got)
	}
	if got := MatchKey("   ", "周杰伦"); got != "" {
		t.Fatalf("MatchKey(empty title) = %q, want empty", got)
	}
	if got := MatchKey("晴天", ""); got != "" {
		t.Fatalf("MatchKey(empty artist) = %q, want empty", got)
	}
}

func TestMatchIndexIDAndNameLookup(t *testing.T) {
	idx := NewMatchIndex(true)
	idx.AddByID(101, "/music/by-id-first.flac")
	idx.AddByID(101, "/music/by-id-second.flac") // first wins
	idx.AddByID(0, "/music/ignored-zero.flac")
	idx.AddByName(0, "Ｑｉｎｇ Ｔｉａｎ", "Ｊａｙ", 269000, "/music/qingtian.flac")
	idx.AddByName(202, "Should Skip Positive ID", "Jay", 200000, "/music/skip.flac")

	if got := idx.Lookup(101, "Other", "Other", 1000); got != "/music/by-id-first.flac" {
		t.Fatalf("Lookup by ID = %q, want first ID path", got)
	}
	if got := idx.Lookup(0, "qing tian", "jay", 271000); got != "/music/qingtian.flac" {
		t.Fatalf("Lookup within slack = %q, want /music/qingtian.flac", got)
	}
	if got := idx.Lookup(0, "qing tian", "jay", 271001); got != "" {
		t.Fatalf("Lookup outside slack = %q, want empty", got)
	}
	if got := idx.Lookup(0, "qing tian", "jay", 0); got != "" {
		t.Fatalf("Lookup with zero duration = %q, want empty", got)
	}
	if got := idx.Lookup(0, "Should Skip Positive ID", "Jay", 200000); got != "" {
		t.Fatalf("AddByName should ignore positive ID, got %q", got)
	}
}

func TestMatchIndexPreferLocalDisabled(t *testing.T) {
	idx := NewMatchIndex(false)
	idx.AddByID(55, "/music/55.flac")
	idx.AddByName(0, "晴天", "周杰伦", 269000, "/music/qingtian.flac")

	if got := idx.Lookup(55, "", "", 0); got != "/music/55.flac" {
		t.Fatalf("Lookup by ID = %q, want /music/55.flac", got)
	}
	if got := idx.Lookup(0, "晴天", "周杰伦", 269000); got != "" {
		t.Fatalf("Lookup by name when preferLocal=false = %q, want empty", got)
	}
	var nilIdx *MatchIndex
	if got := nilIdx.Lookup(55, "晴天", "周杰伦", 269000); got != "" {
		t.Fatalf("nil Lookup = %q, want empty", got)
	}
}
