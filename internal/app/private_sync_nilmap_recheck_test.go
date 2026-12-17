package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// nilMapRecheckFingerprint is a deterministic digest of the playlists and
// entries tables. It catches any accidental write while a corrupted replica
// state is rejected.
func nilMapRecheckFingerprint(t *testing.T, db *sql.DB) string {
	t.Helper()
	var b strings.Builder
	rows, err := db.Query("SELECT id, name FROM playlists ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "p:%d:%q\n", id, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	rows, err = db.Query("SELECT seq, playlist, track_key, track FROM entries ORDER BY seq")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var seq, playlist int64
		var key string
		var raw []byte
		if err := rows.Scan(&seq, &playlist, &key, &raw); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "e:%d:%d:%q:%x\n", seq, playlist, key, raw)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	return b.String()
}

func nilMapRecheckStateRaw(t *testing.T, db *sql.DB) string {
	t.Helper()
	var raw []byte
	if err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// nilMapRecheckSync calls syncLibrary and reports a panic as a test failure.
func nilMapRecheckSync(t *testing.T, db *sql.DB, d cloud.Device) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("syncLibrary panicked on a null playlist mapping: %v", r)
		}
	}()
	_, err = syncLibrary(db, d)
	return err
}

// nilMapRecheckPrepare calls prepareReplica and reports a panic as a test failure.
func nilMapRecheckPrepare(t *testing.T, db *sql.DB, library string) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("prepareReplica panicked on a null playlist mapping: %v", r)
		}
	}()
	_, _, err = prepareReplica(db, library)
	return err
}

// A current-version replica whose ordinary playlist mapping became JSON null
// must be rejected with a diagnosable error instead of panicking in capture.
// Every replica state (0, 1 and 2) takes the shared validation path. The
// original library, cursor and pending operations and the server history
// must all stay untouched.
func TestRound2FinalNilMapRejected(t *testing.T) {
	for _, state := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("state%d", state), func(t *testing.T) {
			a, _ := round2DB(t)
			_, da := round2Cloud(t)
			made, err := transactLibrary(a, libraryCommand{kind: "create", name: "普通歌单", tracks: []model.Track{round2bTrack("keep")}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := syncLibrary(a, da); err != nil {
				t.Fatal(err)
			}
			st := round2State(t, a)
			target := ""
			for id, l := range st.Lists {
				if l != nil && l.Local == made[0].ID {
					target = id
					break
				}
			}
			if target == "" {
				t.Fatal("no normal playlist mapping after valid sync")
			}
			st.Lists[target] = nil
			st.State = state
			st.Pending = append(st.Pending, cloud.Change{ID: cloud.ID(), Kind: "add", List: "likes", Song: shareSong(round2bTrack("queued"))})
			round2StateWrite(t, a, st)

			beforeState := nilMapRecheckStateRaw(t, a)
			beforeDB := nilMapRecheckFingerprint(t, a)
			beforeChanges, err := json.Marshal(round2Changes(t, da))
			if err != nil {
				t.Fatal(err)
			}
			if len(round2Changes(t, da)) == 0 {
				t.Fatal("fixture has no service history")
			}

			err = nilMapRecheckSync(t, a, da)
			if err == nil {
				t.Fatal("syncLibrary returned nil for a null playlist mapping")
			}
			if !strings.Contains(err.Error(), "映射") {
				t.Fatalf("null playlist mapping error is not diagnosable: %v", err)
			}
			if after := nilMapRecheckStateRaw(t, a); after != beforeState {
				t.Fatalf("cloud_state changed after rejecting a null playlist mapping (%d -> %d bytes)", len(beforeState), len(after))
			}
			if after := nilMapRecheckFingerprint(t, a); after != beforeDB {
				t.Fatal("library database changed after rejecting a null playlist mapping")
			}
			afterChanges, err := json.Marshal(round2Changes(t, da))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(beforeChanges, afterChanges) {
				t.Fatal("service history changed after rejecting a null playlist mapping")
			}

			if perr := nilMapRecheckPrepare(t, a, da.Library); perr == nil {
				t.Fatal("prepareReplica accepted a null playlist mapping")
			}
			if after := nilMapRecheckStateRaw(t, a); after != beforeState {
				t.Fatal("prepareReplica changed cloud_state while rejecting a null playlist mapping")
			}
		})
	}
}
