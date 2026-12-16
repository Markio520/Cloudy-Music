package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func round2Cloud(t *testing.T) (*cloud.Server, cloud.Device) {
	t.Helper()
	srv, err := cloud.Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := cloud.Pair(context.Background(), inv)
	if err != nil {
		t.Fatal(err)
	}
	return srv, dev
}

func round2Changes(t *testing.T, dev cloud.Device) []cloud.Change {
	t.Helper()
	var all []cloud.Change
	after := int64(0)
	for {
		out, err := dev.Exchange(context.Background(), cloud.Batch{After: after})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, out.Changes...)
		after = out.After
		if len(out.Changes) < 100 {
			return all
		}
	}
}

func round2HasKey(changes []cloud.Change, key string) bool {
	for _, c := range changes {
		if c.Song.Key == key {
			return true
		}
	}
	return false
}

func round2State(t *testing.T, db *sql.DB) replica {
	t.Helper()
	var b []byte
	if err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&b); err != nil {
		t.Fatal(err)
	}
	var r replica
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func round2StateWrite(t *testing.T, db *sql.DB, r replica) {
	t.Helper()
	b, err := json.Marshal(&r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT OR REPLACE INTO cloud_state VALUES(1,?)", b); err != nil {
		t.Fatal(err)
	}
}

func TestRound2SyncColonKeyAndNormal(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	normal := model.Track{ID: 101, Name: "OK", SourceID: "demo", SourceKey: "101"}
	colon := model.Track{ID: 102, Name: "冒号", SourceID: "local-a", SourceKey: "local-a:1330348068"}
	round2Like(t, db, normal)
	round2Like(t, db, colon)
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	changes := round2Changes(t, dev)
	if !round2HasKey(changes, "101") || !round2HasKey(changes, "local-a:1330348068") {
		t.Fatalf("colon or normal key did not sync: %+v", changes)
	}
}

func TestRound2OverlongKeyBlocked(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	bad := model.Track{ID: 5, Name: "超长", SourceID: "demo", SourceKey: strings.Repeat("x", 513)}
	round2Like(t, db, bad)
	_, err := syncLibrary(db, dev)
	var blocked *syncBlockedError
	if !errors.As(err, &blocked) || blocked.Count != 1 {
		t.Fatalf("overlong key not reported as blocked: %v", err)
	}
	if blocks := round2State(t, db).Blocked; len(blocks) != 1 || !strings.Contains(blocks[0].Reason, "512") {
		t.Fatalf("blocked record lacks reason: %+v", blocks)
	}
	good := model.Track{ID: 6, Name: "正常", SourceID: "demo", SourceKey: "6"}
	round2Like(t, db, good)
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatalf("blocked record should still be reported until it is removed: state=%+v", round2State(t, db))
	}
	if !round2HasKey(round2Changes(t, dev), "6") {
		t.Fatal("normal song did not reach server after blocked one")
	}
}

func TestRound2ExistingBadPendingQuarantined(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	round2Like(t, db, model.Track{ID: 9, Name: "正常", SourceID: "demo", SourceKey: "9"})
	round2Like(t, db, model.Track{ID: 8, Name: "旧异常", SourceID: "demo", SourceKey: strings.Repeat("z", 600)})
	if _, _, err := prepareReplica(db, dev.Library); err != nil {
		t.Fatal(err)
	}
	r := round2State(t, db)
	r.Pending = append(r.Pending, cloud.Change{ID: cloud.ID(), Kind: "add", List: "likes", Song: cloud.Song{Source: "demo", Key: strings.Repeat("z", 600), Title: "旧异常"}})
	round2StateWrite(t, db, r)
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("old invalid pending should yield a blocked report")
	}
	r = round2State(t, db)
	for _, p := range r.Pending {
		if len(p.Song.Key) > 512 {
			t.Fatalf("invalid old pending still in Pending: %+v", p)
		}
	}
	if len(r.Blocked) == 0 {
		t.Fatal("old invalid pending was dropped without a record")
	}
	if !round2HasKey(round2Changes(t, dev), "9") {
		t.Fatal("valid change was blocked by old pending")
	}
}

func TestRound2BlockedThenCancelAndRetry(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	bad := model.Track{ID: 5, Name: "超长", SourceID: "demo", SourceKey: strings.Repeat("x", 513)}
	round2Like(t, db, bad)
	if _, err := syncLibrary(db, dev); err == nil {
		t.Fatal("expected blocked error")
	}
	round2Like(t, db, bad) // second click removes the favourite
	good := model.Track{ID: 7, Name: "正常", SourceID: "demo", SourceKey: "7"}
	round2Like(t, db, good)
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatalf("after removing blocked song sync should be clean: %v", err)
	}
	if !round2HasKey(round2Changes(t, dev), "7") {
		t.Fatal("normal song did not reach server after unliking blocked song")
	}
}

func TestRound2LostResponseRetry(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	round2Like(t, db, model.Track{ID: 33, Name: "丢响应", SourceID: "demo", SourceKey: "33"})
	r, _, err := prepareReplica(db, dev.Library)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Exchange(context.Background(), cloud.Batch{After: r.Revision, Changes: r.Pending}); err != nil {
		t.Fatalf("simulated first submit: %v", err)
	}
	// The client never saved the reply; the next attempt sends the same IDs.
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatalf("retry after lost response: %v", err)
	}
	if got := len(round2Changes(t, dev)); got != 1 {
		t.Fatalf("duplicate after lost response: %d changes", got)
	}
}

func TestRound2PagingCounts(t *testing.T) {
	for _, n := range []int{99, 100, 101, 201} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			db, _ := round2DB(t)
			_, dev := round2Cloud(t)
			for i := 0; i < n; i++ {
				round2Like(t, db, model.Track{ID: int64(1000 + i), Name: fmt.Sprintf("歌%d", i), SourceID: "demo", SourceKey: fmt.Sprintf("%d", i)})
			}
			if _, err := syncLibrary(db, dev); err != nil {
				t.Fatal(err)
			}
			if got := len(round2Changes(t, dev)); got != n {
				t.Fatalf("paging %d: server got %d changes", n, got)
			}
		})
	}
}

func TestRound2RevokedDeviceRefused(t *testing.T) {
	srv, dev := round2Cloud(t)
	db, _ := round2DB(t)
	round2Like(t, db, model.Track{ID: 11, Name: "撤", SourceID: "demo", SourceKey: "11"})
	devices, err := srv.Devices()
	if err != nil || len(devices) == 0 {
		t.Fatal(devices, err)
	}
	if err := srv.Revoke(devices[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLibrary(db, dev); !errors.Is(err, cloud.ErrUnauthorized) {
		t.Fatalf("revoked device: %v", err)
	}
}

func TestRound2PendingSurvivesRestart(t *testing.T) {
	db, path := round2DB(t)
	_, dev := round2Cloud(t)
	round2Like(t, db, model.Track{ID: 44, Name: "重启", SourceID: "demo", SourceKey: "44"})
	if _, _, err := prepareReplica(db, dev.Library); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db2, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	db2.SetMaxOpenConns(1)
	if _, err := syncLibrary(db2, dev); err != nil {
		t.Fatal(err)
	}
	if !round2HasKey(round2Changes(t, dev), "44") {
		t.Fatal("pending did not survive restart")
	}
}

func TestRound2SecondDeviceReceivesLaterNormalSong(t *testing.T) {
	srv, devA := round2Cloud(t)
	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	devB, err := cloud.Pair(context.Background(), inv)
	if err != nil {
		t.Fatal(err)
	}
	db, _ := round2DB(t)
	round2Like(t, db, model.Track{ID: 55, Name: "第二台", SourceID: "demo", SourceKey: "55"})
	if _, err := syncLibrary(db, devA); err != nil {
		t.Fatal(err)
	}
	if !round2HasKey(round2Changes(t, devB), "55") {
		t.Fatal("second device did not get the later normal song")
	}
}

func TestRound2BoundaryKeyAcrossTransactAndSync(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	key := strings.Repeat("k", 512)
	round2Like(t, db, model.Track{ID: 66, Name: "边界", SourceID: strings.Repeat("s", 128), SourceKey: key})
	if _, err := syncLibrary(db, dev); err != nil {
		t.Fatal(err)
	}
	if !round2HasKey(round2Changes(t, dev), key) {
		t.Fatal("boundary-length key did not sync")
	}
}
