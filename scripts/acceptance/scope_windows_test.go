package acceptance

import (
	"os"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Exercise the packaged settings controls rather than seeding any local
// sync preferences. Only synthetic, loopback library data is used.
func TestPackagedRestoreScope(t *testing.T) {
	exe := os.Getenv("CLOUDY_SCOPE_PLAYER")
	if exe == "" {
		t.Skip("set CLOUDY_SCOPE_PLAYER")
	}
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	peer, err := cloud.Pair(t.Context(), mustInvite(t, srv))
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string) {
		t.Helper()
		_, err := peer.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{
			{ID: cloud.ID(), Kind: "add", List: "likes", Song: cloud.Song{Source: "demo", Key: name, Title: "Like-" + name}},
			{ID: cloud.ID(), Kind: "create", List: cloud.ID(), Name: "List-" + name},
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
	add("first")
	profile := t.TempDir()
	a := bootPackagedApp(t, exe, profile)
	ui := func(in map[string]any) packagedPCResponse {
		t.Helper()
		res := a.call("ui", map[string]any{"window": "main", "ui": in})
		if res.UI == nil || !res.UI.Background {
			t.Fatal("expected a hidden window")
		}
		return res
	}
	click := func(label string) {
		t.Helper()
		for until := time.Now().Add(10 * time.Second); time.Now().Before(until); {
			for _, n := range ui(map[string]any{"action": "inspect"}).UI.Nodes {
				if n.Label == label && !n.Offscreen && !n.Disabled {
					ui(map[string]any{"action": "click", "element": n.ID})
					t.Log("clicked", label)
					time.Sleep(300 * time.Millisecond)
					return
				}
			}
			time.Sleep(120 * time.Millisecond)
		}
		t.Fatal("control not available", label)
	}
	find := func(query, label string) {
		t.Helper()
		click("搜索设置")
		ui(map[string]any{"action": "key", "key": "a", "mods": []string{"ctrl"}})
		ui(map[string]any{"action": "type", "text": query})
		time.Sleep(300 * time.Millisecond)
		click(label)
	}
	check := func(likes, lists int) {
		t.Helper()
		state := a.cloudState("selection", 20*time.Second, func(s map[string]any) bool {
			return !stateTrue(s, "pending_bind") && !stateTrue(s, "busy") && stateTrue(s, "auto_sync") &&
				len(extraStrings(s, "likes")) == likes && len(extraStrings(s, "playlists")) == lists
		})
		for i, key := range []string{"first", "second"} {
			if i < likes && !containsString(extraStrings(state, "likes"), "Like-"+key) {
				t.Fatal("wrong recovered favorite")
			}
			if i < lists && !containsString(extraStrings(state, "playlists"), "List-"+key) {
				t.Fatal("wrong recovered playlist")
			}
		}
		t.Logf("confirmed likes=%d playlists=%d", likes, lists)
	}
	verify := func() {
		h := a.call("hello", nil)
		if h.App == nil || h.App.PID != a.cmd.Process.Pid || !h.App.Isolated || h.State == nil || h.State.Volume != 0 {
			t.Fatal("unexpected player identity or volume")
		}
	}
	verify()
	pair := a.call("cloud_pair", map[string]any{"args": map[string]any{"invite": mustInvite(t, srv)}})
	if !stateTrue(pair.Extra, "pending_bind") {
		t.Fatal("expected restore preview")
	}
	click("设置")
	find("同步歌单", "同步歌单开关")
	find("确认绑定", "先备份并确认绑定")
	check(1, 0)
	a.quit()
	add("second")
	a = bootPackagedApp(t, exe, profile)
	verify()
	a.cloudState("reconnected", 15*time.Second, func(s map[string]any) bool {
		return stateTrue(s, "paired") && !stateTrue(s, "pending_bind") && !stateTrue(s, "busy")
	})
	a.call("cloud_sync", nil)
	check(2, 0)
	click("设置")
	find("音乐库同步范围", "调整范围…")
	find("同步歌单", "同步歌单开关")
	find("保存同步范围", "备份并应用")
	check(2, 2)
	a.call("cloud_sync", nil)
	check(2, 2)
	if len(serverChanges(t, peer)) != 4 {
		t.Fatal("repeated restore uploaded extra changes")
	}
	a.quit()
}
