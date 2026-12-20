package acceptance

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Exercise the packaged settings controls rather than seeding any local
// sync preferences. Only synthetic, loopback library data is used.
func TestPackagedRestoreScope(t *testing.T) {
	runPackagedRestore(t, false)
}

func TestPackagedRestoreConcurrent(t *testing.T) {
	runPackagedRestore(t, true)
}

func runPackagedRestore(t *testing.T, concurrent bool) {
	t.Helper()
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
	invite := mustInvite(t, srv)
	var changeQueue atomic.Bool
	if concurrent {
		invite = restoreQueueRelay(t, peer, invite, &changeQueue)
	}
	pair := a.call("cloud_pair", map[string]any{"args": map[string]any{"invite": invite}})
	if !stateTrue(pair.Extra, "pending_bind") {
		t.Fatal("expected restore preview")
	}
	click("设置")
	find("同步歌单", "同步歌单开关")
	if concurrent {
		find("恢复并同步队列", "恢复并同步队列开关")
		find("恢复外观和歌词", "恢复外观和歌词开关")
		changeQueue.Store(true)
		find("确认绑定", "先备份并确认绑定")
		a.cloudState("unconfirmed after concurrent edit", 15*time.Second, func(s map[string]any) bool {
			return !changeQueue.Load() && stateTrue(s, "pending_bind") && !stateTrue(s, "busy") && len(extraStrings(s, "likes")) == 0
		})
		if h := a.call("hello", nil); h.State == nil || h.State.QueueCount != 0 {
			t.Fatal("queue applied before reconfirmation")
		}
		find("恢复并同步队列", "恢复并同步队列开关")
	}
	find("确认绑定", "先备份并确认绑定")
	check(1, 0)
	if concurrent {
		h := a.call("hello", nil)
		if h.State == nil || h.State.QueueCount != 2 || h.State.Playing || len(serverChanges(t, peer)) != 2 {
			t.Fatal("expected exactly two restored songs, idle and no new changes")
		}
		t.Log("concurrent queue change held for review, two songs restored after confirmation")
		a.quit()
		return
	}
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

// Run the peer write synchronously before serving the profile read, after
// the player already fetched the one-song queue. No timing assumptions.
func restoreQueueRelay(t *testing.T, peer cloud.Device, invite string, change *atomic.Bool) string {
	t.Helper()
	songs := []cloud.Song{{Source: "demo", Key: "a", Title: "First", Duration: 90000}, {Source: "demo", Key: "b", Title: "Second", Duration: 90000}}
	setQueue := func(n int, after int64) (int64, error) {
		data, err := json.Marshal(cloud.QueueExtra{Songs: songs[:n]})
		if err != nil {
			return 0, err
		}
		out, _, err := peer.ExchangeExtras(t.Context(), cloud.ExtrasBatch{After: after, Items: []cloud.ExtraItem{{Kind: "queue", Payload: data}}})
		return out.After, err
	}
	version, err := setQueue(1, 0)
	if err != nil || version == 0 {
		t.Fatal("cannot seed queue", err)
	}
	if _, err := peer.SaveProfile(t.Context(), cloud.Profile{Preferences: &cloud.Preferences{Motion: "off"}}); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(peer.Base)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("expected loopback server")
	}
	proxy := httputil.NewSingleHostReverseProxy(u)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/profile" && change.Swap(false) {
			if next, err := setQueue(2, version); err != nil || next <= version {
				t.Error("concurrent write failed", err)
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		r.Host = u.Host
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return strings.Replace(invite, peer.Base, server.URL, 1)
}
