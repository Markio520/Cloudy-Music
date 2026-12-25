//go:build !android

package core

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func pairPhone(t *testing.T, srv *privatecloud.Server) privatecloud.Device {
	t.Helper()
	code, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	env := mustInvoke(t, "cloud.pair", map[string]string{"invite": code, "deviceName": "phone", "platform": "android"})
	var dev deviceDTO
	if !env.OK || json.Unmarshal(env.Data, &dev) != nil {
		t.Fatal(env.Error)
	}
	return dev.toDevice()
}

type importsReply struct {
	Lists     map[string]privatecloud.PlaylistImportList `json:"lists"`
	Revisions map[string]importManifest                  `json:"revisions"`
	Notice    string                                     `json:"notice"`
	Cursor    *importCursor                              `json:"cursor"`
}

// A phone and a computer keep the same rows of an imported playlist, whoever
// changes them, by the revision rules of the computer.
func TestImportsBetweenPhoneAndComputer(t *testing.T) {
	srv, err := privatecloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	phone, computer := pairPhone(t, srv), pairPhone(t, srv)
	list, unfit := privatecloud.ID(), privatecloud.ID()
	mine := map[string]privatecloud.PlaylistImportList{list: {Kind: "txt", Entries: []privatecloud.PlaylistImportEntry{
		{Pos: 1, Title: "晴天", Artists: []string{"周杰伦"}}, {Pos: 2, Title: "晴天", Artists: []string{"周杰伦"}},
	}}}
	var cursor *importCursor
	sync := func() importsReply {
		t.Helper()
		env := mustInvoke(t, "cloud.sync_imports", map[string]any{
			"device": phone, "playlists": []string{list, unfit}, "lists": mine, "cursor": cursor,
		})
		var out importsReply
		if !env.OK || json.Unmarshal(env.Data, &out) != nil {
			t.Fatal(env.Error)
		}
		if out.Cursor != nil {
			cursor = out.Cursor
		}
		for id, r := range out.Revisions {
			li := mine[id]
			li.Rev, li.Hash = r.Rev, r.Hash
			mine[id] = li
		}
		return out
	}
	r := &syncclient.Replica{Library: computer.Library, Lists: map[string]*syncclient.SharedList{list: {Local: 1}, unfit: {Local: 2}}}
	desktop := func(local map[string]privatecloud.PlaylistImportList) syncclient.PlaylistImportSyncOutcome {
		t.Helper()
		v := privatecloud.PlaylistImportExtra{Lists: local}
		out := syncclient.PlaylistImportSyncNetwork(t.Context(), computer, r, syncclient.PlaylistImportSnapshot{Local: v, LocalHash: syncclient.PlaylistImportExtraHash(v)})
		if out.AuthErr != nil || out.Notice != "" {
			t.Fatal(out.AuthErr, out.Notice)
		}
		return out
	}

	if out := sync(); out.Notice != "" || out.Revisions[list].Rev != 1 {
		t.Fatalf("first: %+v", out)
	}
	got := desktop(nil).Remote.Lists[list]
	if got.Rev != 1 || got.Kind != "txt" || !reflect.DeepEqual(got.Entries, mine[list].Entries) {
		t.Fatalf("the computer got %+v", got)
	}

	// The computer adds a row. The phone takes it and does not send its own back.
	got.Entries = append(got.Entries, privatecloud.PlaylistImportEntry{Pos: 3, Title: "稻香", Artists: []string{"周杰伦"}})
	got.Rev, got.Hash = 2, syncclient.PlaylistImportListHash(got)
	desktop(map[string]privatecloud.PlaylistImportList{list: got})
	out := sync()
	if len(out.Lists[list].Entries) != 3 {
		t.Fatalf("the phone got %+v", out)
	}
	mine[list] = out.Lists[list]
	if out := sync(); len(out.Lists) != 0 || out.Notice != "" || out.Revisions[list].Rev != 2 {
		t.Fatalf("a second time: %+v", out)
	}

	// A row the server would refuse holds back its own playlist only.
	li := mine[list]
	li.Entries = slices.Clone(li.Entries[:2])
	mine[list] = li
	mine[unfit] = privatecloud.PlaylistImportList{Kind: "txt", Entries: []privatecloud.PlaylistImportEntry{{Pos: 1, Title: "/storage/emulated/0/a.mp3"}}}
	if out := sync(); out.Notice == "" || out.Revisions[list].Rev != 3 {
		t.Fatalf("with an unfit one: %+v", out)
	}
	lists := desktop(nil).Remote.Lists
	if len(lists) != 1 || len(lists[list].Entries) != 2 || lists[list].Rev != 3 {
		t.Fatalf("the computer has %+v", lists)
	}
}

// Whose content it is and how old comes from the server, not from a clock.
func TestExtrasTellOwnAndAge(t *testing.T) {
	srv, err := privatecloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	a, b := pairPhone(t, srv), pairPhone(t, srv)
	payload, _ := json.Marshal(privatecloud.ProgressExtra{Song: privatecloud.Song{Source: "demo", Key: "k", Title: "晴天"}, PositionMS: 1000, UpdatedAt: 1})
	read := func(d privatecloud.Device, items ...privatecloud.ExtraItem) syncclient.ExtraOrigin {
		t.Helper()
		env := mustInvoke(t, "cloud.exchange_extras", map[string]any{"device": d, "after": 0, "items": items})
		var out struct {
			Origin map[string]syncclient.ExtraOrigin `json:"origin"`
		}
		if !env.OK || json.Unmarshal(env.Data, &out) != nil {
			t.Fatal(env.Error)
		}
		o, ok := out.Origin["progress"]
		if !ok {
			t.Fatalf("no origin in %s", env.Data)
		}
		return o
	}
	// The clock of the sender is wrong by decades.
	read(a, privatecloud.ExtraItem{Kind: "progress", UpdatedAt: 1, Payload: payload})
	if o := read(a); !o.Own || o.Age > 60 {
		t.Errorf("to its sender: %+v", o)
	}
	if o := read(b); o.Own || o.Age > 60 {
		t.Errorf("to another device: %+v", o)
	}
}
