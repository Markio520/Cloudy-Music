package privatecloud

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func playlistImportExtraForTest() PlaylistImportExtra {
	id := strings.Repeat("a", 48)
	return PlaylistImportExtra{
		Lists: map[string]PlaylistImportList{
			id: {
				Kind: "csv", Platform: "netease", OriginID: "12345",
				Entries: []PlaylistImportEntry{
					{Pos: 1, Title: "Moon", Artists: []string{"Lee"}, Album: "Album", DurationMS: 180000},
					{Pos: 2, Title: "Sun", Artists: []string{"Lee"}, Album: "Album", DurationMS: 210000,
						SourceID: "demo", SourceKey: "55"},
				},
			},
		},
		UpdatedAt: 123,
	}
}

func playlistImportTestPayload(t *testing.T, raw []byte) json.RawMessage {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]string{"data": base64.StdEncoding.EncodeToString(buf.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func playlistImportTestJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return playlistImportTestPayload(t, raw)
}

func TestValidateExtraPlaylistImportAccepts(t *testing.T) {
	x := playlistImportExtraForTest()
	payload, err := EncodePlaylistImportExtra(x)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "://") || strings.Contains(string(payload), `\`) {
		t.Fatalf("payload carries raw path-like text: %s", payload)
	}
	if err := ValidateExtra(ExtraItem{Kind: "playlist_import", Payload: payload}); err != nil {
		t.Fatalf("valid playlist_import rejected: %v", err)
	}
	got, err := DecodePlaylistImportExtra(payload)
	if err != nil || len(got.Lists) != 1 || len(got.Lists[strings.Repeat("a", 48)].Entries) != 2 {
		t.Fatalf("decode = %+v, err=%v", got, err)
	}
	// 旧的 extras kind 仍然可用。
	old := json.RawMessage(`{"songs":[],"updatedAt":1}`)
	if err := ValidateExtra(ExtraItem{Kind: "history", Payload: old}); err != nil {
		t.Fatalf("history extra broken: %v", err)
	}
}

func TestValidateExtraPlaylistImportRejects(t *testing.T) {
	id := strings.Repeat("a", 48)
	base := func() PlaylistImportExtra { return playlistImportExtraForTest() }
	cases := []struct {
		name string
		make func() json.RawMessage
	}{
		{"unknown field", func() json.RawMessage {
			return playlistImportTestJSON(t, map[string]any{"lists": base().Lists, "updatedAt": 1, "secret": "x"})
		}},
		{"bad pos", func() json.RawMessage {
			x := base()
			l := x.Lists[id]
			l.Entries[0].Pos = 2
			x.Lists[id] = l
			p, _ := EncodePlaylistImportExtra(x)
			return p
		}},
		{"control char in title", func() json.RawMessage {
			x := base()
			l := x.Lists[id]
			l.Entries[0].Title = "bad\x01title"
			x.Lists[id] = l
			p, _ := EncodePlaylistImportExtra(x)
			return p
		}},
		{"path in title", func() json.RawMessage {
			x := base()
			l := x.Lists[id]
			l.Entries[0].Title = `C:\Music\song.mp3`
			x.Lists[id] = l
			p, _ := EncodePlaylistImportExtra(x)
			return p
		}},
		{"url in title", func() json.RawMessage {
			x := base()
			l := x.Lists[id]
			l.Entries[0].Title = "https://example.com/song"
			x.Lists[id] = l
			p, _ := EncodePlaylistImportExtra(x)
			return p
		}},
		{"source pair incomplete", func() json.RawMessage {
			x := base()
			l := x.Lists[id]
			l.Entries[0].SourceID = "demo"
			x.Lists[id] = l
			p, _ := EncodePlaylistImportExtra(x)
			return p
		}},
		{"source url", func() json.RawMessage {
			x := base()
			l := x.Lists[id]
			l.Entries[0].SourceID = "https://x"
			l.Entries[0].SourceKey = "1"
			x.Lists[id] = l
			p, _ := EncodePlaylistImportExtra(x)
			return p
		}},
		{"bad list id", func() json.RawMessage {
			x := base()
			x.Lists["not-an-id"] = x.Lists[id]
			p, _ := EncodePlaylistImportExtra(x)
			return p
		}},
		{"too many entries", func() json.RawMessage {
			entries := make([]PlaylistImportEntry, 20001)
			for i := range entries {
				entries[i] = PlaylistImportEntry{Pos: i + 1, Title: "x"}
			}
			p, _ := EncodePlaylistImportExtra(PlaylistImportExtra{Lists: map[string]PlaylistImportList{id: {Entries: entries}}})
			return p
		}},
		{"bad base64", func() json.RawMessage {
			return json.RawMessage(`{"data":"@@@not-base64@@@"}`)
		}},
		{"not gzip", func() json.RawMessage {
			b, _ := json.Marshal(map[string]string{"data": base64.StdEncoding.EncodeToString([]byte("plain text"))})
			return b
		}},
		{"trailing json", func() json.RawMessage {
			p, _ := EncodePlaylistImportExtra(base())
			return append(append([]byte{}, p...), []byte(`{}`)...)
		}},
		{"oversize payload", func() json.RawMessage {
			return bytes.Repeat([]byte("a"), 256<<10+1)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := ValidateExtra(ExtraItem{Kind: "playlist_import", Payload: c.make()}); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestValidateExtraPlaylistImportRoundTrip(t *testing.T) {
	x := playlistImportExtraForTest()
	p, err := EncodePlaylistImportExtra(x)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodePlaylistImportExtra(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.UpdatedAt != x.UpdatedAt || got.Lists[strings.Repeat("a", 48)].OriginID != "12345" {
		t.Fatalf("round trip lost data: %+v", got)
	}
	if e := got.Lists[strings.Repeat("a", 48)].Entries[1]; e.SourceID != "demo" || e.SourceKey != "55" {
		t.Fatalf("round trip source: %+v", e)
	}
}

func TestValidateExtraPlaylistImportRevHash(t *testing.T) {
	id := strings.Repeat("a", 48)
	mk := func(rev int64, hash string) PlaylistImportExtra {
		x := playlistImportExtraForTest()
		l := x.Lists[id]
		l.Rev, l.Hash = rev, hash
		x.Lists[id] = l
		return x
	}
	// 合法：rev + sha256 hex 往返保留。
	ok := mk(3, strings.Repeat("0123456789abcdef", 4))
	p, err := EncodePlaylistImportExtra(ok)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodePlaylistImportExtra(p)
	if err != nil {
		t.Fatalf("valid rev/hash rejected: %v", err)
	}
	if got.Lists[id].Rev != 3 || got.Lists[id].Hash != ok.Lists[id].Hash {
		t.Fatalf("rev/hash lost: %+v", got.Lists[id])
	}
	bad := []struct {
		name string
		rev  int64
		hash string
	}{
		{"negative rev", -1, ""},
		{"hash not hex", 1, "zzzz"},
		{"hash too long", 1, strings.Repeat("a", 129)},
		{"hash uppercase", 1, "ABCDEF"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			p, err := EncodePlaylistImportExtra(mk(c.rev, c.hash))
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateExtra(ExtraItem{Kind: "playlist_import", Payload: p}); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}
