//go:build !android

package core

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func decodeEnvelope(t *testing.T, raw []byte) Envelope {
	t.Helper()
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return env
}

func TestCancelEndsACall(t *testing.T) {
	arrived, gone := make(chan struct{}, 1), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // The server only sees the caller leave once this is read.
		arrived <- struct{}{}
		<-r.Context().Done()
		close(gone)
	}))
	defer srv.Close()
	payload, _ := json.Marshal(map[string]any{"device": deviceDTO{Base: srv.URL, Token: privatecloud.ID(), Library: privatecloud.ID()}})
	reply := make(chan []byte, 1)
	go func() { reply <- InvokeCall(7001, "cloud.my_devices", payload) }()
	<-arrived
	Cancel(7001)
	select {
	case raw := <-reply:
		if env := decodeEnvelope(t, raw); env.Code != "cancelled" {
			t.Fatalf("%+v", env)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the call went on after Cancel")
	}
	select {
	case <-gone:
	case <-time.After(3 * time.Second):
		t.Fatal("the request went on after Cancel")
	}
}

func TestCancelBeforeAndAfterACall(t *testing.T) {
	Cancel(7100)
	if env := decodeEnvelope(t, InvokeCall(7100, "version", nil)); env.Code != "cancelled" {
		t.Errorf("canceled before it started: %+v", env)
	}
	if env := decodeEnvelope(t, InvokeCall(7101, "version", nil)); !env.OK {
		t.Errorf("%+v", env)
	}
	Cancel(7101)
	for id := range int64(200) {
		Cancel(8000 + id)
	}
	calls.mu.Lock()
	defer calls.mu.Unlock()
	if len(calls.running) != 0 || len(calls.early) > maxEarlyCancels {
		t.Errorf("left behind: %d running, %d early", len(calls.running), len(calls.early))
	}
}

func TestLyricsOfAnyKind(t *testing.T) {
	type reply struct {
		Plain bool            `json:"plain"`
		Lines []lyricsLineDTO `json:"lines"`
	}
	parse := func(text string) reply {
		t.Helper()
		env := mustInvoke(t, "lyrics.parse", map[string]string{"text": text})
		var out reply
		if !env.OK || json.Unmarshal(env.Data, &out) != nil || len(out.Lines) == 0 {
			t.Fatalf("%q: %+v", text, env)
		}
		return out
	}
	if got := parse("[offset:500]\n[00:10.00]一"); got.Plain || got.Lines[0].StartMS != 9500 {
		t.Errorf("offset: %+v", got)
	}
	if got := parse("[00:10.00]出会った\n[00:10.00]相遇\n[00:20.00]空\n[00:20.00]天空"); len(got.Lines) != 2 || got.Lines[0].Text != "出会った" || got.Lines[0].Translation != "相遇" {
		t.Errorf("bilingual: %+v", got)
	}
	if got := parse("[00:12.00]<00:12.00>Why <00:12.40>do<00:13.00>"); got.Lines[0].Text != "Why do" || !got.Lines[0].Timed || len(got.Lines[0].Words) != 2 {
		t.Errorf("word times: %+v", got)
	}
	if got := parse("第一行\n第二行"); !got.Plain || len(got.Lines) != 2 || got.Lines[1].Text != "第二行" {
		t.Errorf("plain: %+v", got)
	}
	for _, text := range []string{
		"[1000,500]<0,500,0>甲",
		"[1000,500]甲(1000,500)",
		`<tt><body><p begin="1s" end="1.5s">甲</p></body></tt>`,
		"1\n00:00:01,000 --> 00:00:01,500\n甲",
	} {
		got := parse(text)
		if got.Plain || len(got.Lines) != 1 || got.Lines[0].Text != "甲" ||
			got.Lines[0].StartMS != 1000 || got.Lines[0].EndMS != 1500 || len(got.Lines[0].Words) != 1 {
			t.Errorf("lyrics.parse %q: %+v", text, got)
		}
	}
	if got := parse("{\"t\":0,\"c\":[{\"tx\":\"作词\"}]}\n[16210,3460](16210,670,0)云(16880,410,0)端"); got.Plain || got.Lines[0].Text != "云端" || !got.Lines[0].Timed {
		t.Errorf("YRC after JSON: %+v", got)
	}
	if got := parse("[00:01.00]一\n[00:05.00]二"); got.Plain || got.Lines[1].StartMS != 5000 {
		t.Errorf("LRC: %+v", got)
	}
}

func TestChangeChecksRepairAndExplain(t *testing.T) {
	song := func(key, title string) privatecloud.Change {
		return privatecloud.Change{ID: privatecloud.ID(), Kind: "add", List: "likes", Song: privatecloud.Song{Source: "local", Key: key, Title: title, Duration: -1}}
	}
	long := strings.Repeat("长", 3000)
	env := mustInvoke(t, "cloud.check_changes", map[string]any{"changes": []privatecloud.Change{
		song("a", "第一行\n第二行\u202e"), song("b?x", "坏键"), song("c", long),
		{ID: privatecloud.ID(), Kind: "create", List: privatecloud.ID(), Name: long},
	}})
	var out struct {
		Changes []checkedChange `json:"results"`
	}
	if !env.OK || json.Unmarshal(env.Data, &out) != nil || len(out.Changes) != 4 {
		t.Fatalf("%+v", env)
	}
	if c := out.Changes[0]; c.Reason != "" || c.Change.Song.Title != "第一行 第二行" || c.Change.Song.Duration != 0 {
		t.Errorf("repaired: %+v", c)
	}
	if c := out.Changes[1]; c.Reason == "" || c.Change.Song.Key != "b?x" {
		t.Errorf("a key is never changed: %+v", c)
	}
	if c := out.Changes[2]; c.Reason != "" || !strings.HasPrefix(long, c.Change.Song.Title) || c.Change.Song.Title == "" {
		t.Errorf("shortened: %q %d", c.Reason, len(c.Change.Song.Title))
	}
	if c := out.Changes[3]; c.Reason == "" || c.Change.Name != long {
		t.Errorf("a playlist name is never changed: %q", c.Reason)
	}

	env = mustInvoke(t, "cloud.new_ids", map[string]int{"count": 300})
	var ids struct{ IDs []string }
	_ = json.Unmarshal(env.Data, &ids)
	seen := map[string]bool{}
	for _, id := range ids.IDs {
		seen[id] = len(id) == 48
	}
	if len(seen) != 300 || seen[""] {
		t.Errorf("%d ids", len(seen))
	}
}

func TestOrdersGoUpInRequestsTheServerTakes(t *testing.T) {
	srv, err := privatecloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	code, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	var dev deviceDTO
	if env := mustInvoke(t, "cloud.pair", map[string]string{"invite": code, "deviceName": "T"}); json.Unmarshal(env.Data, &dev) != nil || dev.Token == "" {
		t.Fatalf("%+v", env)
	}
	songs := func(n int) []privatecloud.OrderSong {
		out := make([]privatecloud.OrderSong, n)
		for i := range out {
			out[i] = privatecloud.OrderSong{Source: "demo", Key: strings.Repeat("k", 54) + "-" + string(rune('a'+i%26)) + itoa(i)}
		}
		return out
	}
	update := func(n int) privatecloud.OrderUpdate {
		return privatecloud.OrderUpdate{ID: privatecloud.ID(), List: privatecloud.ID(), Songs: songs(n)}
	}
	huge := update(50000)
	odd := update(3)
	odd.Songs[1].Key = "a?b"
	odd.Songs = append(odd.Songs, odd.Songs[0])
	left := []privatecloud.OrderUpdate{huge, odd}
	for range 64 {
		left = append(left, update(1000))
	}
	after, requests := int64(0), 0
	records := map[string]int{}
	var blocked []string
	for len(left) > 0 {
		env := mustInvoke(t, "cloud.exchange_order", map[string]any{"device": dev, "after": after, "updates": left})
		var out struct {
			After   int64
			Used    int
			Records []privatecloud.OrderRecord
			Blocked []struct{ ID, Reason string }
		}
		if !env.OK || json.Unmarshal(env.Data, &out) != nil {
			t.Fatalf("request %d: %s %s", requests, env.Code, env.Error)
		}
		requests++
		if out.Used == 0 {
			t.Fatal("no progress")
		}
		for _, b := range out.Blocked {
			blocked = append(blocked, b.ID+b.Reason)
		}
		left = left[out.Used:]
		after = out.After
		for _, r := range out.Records {
			records[r.List] = len(r.Songs)
		}
	}
	for {
		env := mustInvoke(t, "cloud.exchange_order", map[string]any{"device": dev, "after": after})
		var out struct {
			After   int64
			Records []privatecloud.OrderRecord
		}
		if !env.OK || json.Unmarshal(env.Data, &out) != nil {
			t.Fatalf("%+v", env)
		}
		if len(out.Records) == 0 {
			break
		}
		after = out.After
		for _, r := range out.Records {
			records[r.List] = len(r.Songs)
		}
	}
	if requests < 2 || len(records) != 65 || records[odd.List] != 2 {
		t.Errorf("%d requests, %d lists, odd=%d", requests, len(records), records[odd.List])
	}
	if len(blocked) != 1 || !strings.HasPrefix(blocked[0], huge.ID) || !strings.Contains(blocked[0], "太大") {
		t.Errorf("blocked: %v", blocked)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }
