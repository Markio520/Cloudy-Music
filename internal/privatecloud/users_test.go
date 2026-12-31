//go:build !android

package privatecloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestUserIsolation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if other, err := Start(dir, "127.0.0.1:0", ""); err == nil {
		other.Close()
		t.Fatal("duplicate server")
	}
	user, ok, err := LocalCreateUser(dir, "测试")
	if !ok || err != nil {
		t.Fatal(err)
	}
	us, ok, err := LocalUsers(dir)
	if !ok || err != nil || len(us) != 2 || !us[0].Admin || us[1] != user || user.Library == s.Library {
		t.Fatal(err)
	}
	var devices [2][2]Device
	for i, u := range us {
		for j := range 2 {
			p, ok, err := LocalInviteUser(dir, u.ID)
			if !ok || err != nil || len(p.Code) != 6 || p.Expires < time.Now().Unix()+298 {
				t.Fatal(err)
			}
			link := p.Link
			if j == 1 {
				link = s.Base + "#" + p.Code
			}
			d, err := Pair(t.Context(), link)
			if err != nil || d.Library != u.Library {
				t.Fatal(err)
			}
			devices[i][j] = d
		}
		ids, ok, err := LocalUserDevices(dir, u.ID)
		if !ok || err != nil || len(ids) != 2 || ids[0] != digest(devices[i][0].Token) {
			t.Fatal(err)
		}
	}
	counts, ok, err := LocalUsers(dir)
	if err != nil || !ok || len(counts) != 2 || counts[0].DeviceCount != 2 || counts[1].DeviceCount != 2 {
		t.Fatal("member device counts", counts, err)
	}
	op, list := ID(), ID()
	var wg sync.WaitGroup
	for i, pair := range devices {
		wg.Go(func() {
			d, other := pair[0], pair[1]
			d.Library = us[1-i].Library
			key := us[i].ID
			change := Change{ID: op, List: list, Kind: "create", Name: "同名"}
			for range 2 {
				out, err := d.Exchange(t.Context(), Batch{Changes: []Change{change}})
				if err != nil || out.After != 1 || len(out.Changes) != 1 {
					t.Errorf("exchange %v", err)
					return
				}
			}
			_, err := d.Exchange(t.Context(), Batch{Changes: []Change{{ID: ID(), List: ID(), Kind: "create", Name: key}}})
			if err != nil {
				t.Error(err)
				return
			}
			_, _, err = d.ExchangeOrder(t.Context(), OrderBatch{Updates: []OrderUpdate{{ID: op, List: list, Songs: []OrderSong{{Source: "demo", Key: key}}}}})
			if err != nil {
				t.Error(err)
				return
			}
			raw, _ := json.Marshal(ProgressExtra{Song: Song{Source: "demo", Key: key, Title: key}, PositionMS: 1000, UpdatedAt: time.Now().Unix()})
			_, _, err = d.ExchangeExtras(t.Context(), ExtrasBatch{Items: []ExtraItem{{Kind: "progress", UpdatedAt: time.Now().Unix(), Payload: raw}}})
			if err != nil {
				t.Error(err)
				return
			}
			out, err := other.Exchange(t.Context(), Batch{})
			if err != nil || len(out.Changes) != 2 || out.Changes[1].Name != key {
				t.Errorf("isolation %v", err)
			}
			order, _, err := other.ExchangeOrder(t.Context(), OrderBatch{})
			if err != nil || len(order.Records) != 1 || order.Records[0].Songs[0].Key != key {
				t.Errorf("order %v", err)
			}
			extras, _, err := other.ExchangeExtras(t.Context(), ExtrasBatch{})
			if err != nil || len(extras.Items) != 1 || !bytes.Equal(raw, extras.Items[0].Payload) {
				t.Errorf("extras %v", err)
			}
		})
	}
	wg.Wait()
	p, _ := s.InviteUser(user.ID)
	if _, err := LocalSetUserDisabled(dir, user.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, d := range devices[1] {
		if _, err := d.Exchange(t.Context(), Batch{}); !errors.Is(err, ErrUnauthorized) {
			t.Fatal("disabled user synced")
		}
		if _, err := d.Packages(t.Context()); err == nil {
			t.Fatal("disabled user saw shared catalogue")
		}
	}
	if err = s.SetUserDisabled(user.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err = Pair(t.Context(), p.Link); err == nil {
		t.Fatal("pending link revived")
	}
	d := devices[1][0]
	if _, err = d.Exchange(t.Context(), Batch{}); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = RestoreServerBackup(dir, snap, true); err == nil {
		t.Fatal("live restore")
	}
	if err = s.Revoke(digest(d.Token)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err = RestoreServerBackup(dir, snap, true); err != nil {
		t.Fatal(err)
	}
	restored, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	d.Base = restored.Base
	if _, err = d.Exchange(t.Context(), Batch{}); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revoked token revived")
	}
}
func TestPairingLimits(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, _ := s.InviteUser("admin")
	var wg sync.WaitGroup
	success := make(chan bool, 2)
	for _, link := range []string{p.Link, s.Base + "#" + p.Code} {
		wg.Go(func() {
			_, err := Pair(t.Context(), link)
			if err == nil {
				success <- true
			}
		})
	}
	wg.Wait()
	if len(success) != 1 {
		t.Fatal("pairing race")
	}
	p, _ = s.InviteUser("admin")
	bad := "999999"
	if bad == p.Code {
		bad = "000000"
	}
	for range 5 {
		if _, err := Pair(t.Context(), s.Base+"#"+bad); err == nil {
			t.Fatal("wrong code")
		}
	}
	if _, err := Pair(t.Context(), s.Base+"#"+p.Code); err == nil {
		t.Fatal("failure throttle")
	}
	if _, err := Pair(t.Context(), p.Link); err != nil {
		t.Fatal(err)
	}
	p, _ = s.InviteUser("admin")
	if _, err = s.db.Exec("UPDATE invite SET expires=0; UPDATE attempts SET until_at=0"); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{p.Link, s.Base + "#" + p.Code} {
		if _, err := Pair(t.Context(), link); err == nil {
			t.Fatal("expiry")
		}
	}
}

func TestUserMigration(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	lib, tok, invite := ID(), ID(), ID()
	db, err := openServerDB(filepath.Join(dir, "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(legacySchema, lib); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO devices VALUES(?)", digest(tok)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO invite VALUES(?,?); CREATE TABLE old_ops(block INTEGER)", digest(invite), time.Now().Unix()+300); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if s, err := Start(dir, "127.0.0.1:0", ""); err == nil {
		s.Close()
		t.Fatal("injected migration failure")
	}
	db, err = openServerDB(filepath.Join(dir, "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	var h string
	if err = db.QueryRow("SELECT hash FROM devices").Scan(&h); err != nil || h != digest(tok) {
		t.Fatal("transaction rollback")
	}
	if _, err = db.Exec("DROP TABLE old_ops"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for i := range 2 {
		s, err := Start(dir, "127.0.0.1:0", "")
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if s.Library != lib {
			t.Fatal("library changed")
		}
		d := Device{Token: tok, Library: lib, Base: s.Base}
		if _, err = d.Exchange(t.Context(), Batch{}); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err = Pair(t.Context(), s.Base+"#"+invite); err != nil {
				t.Fatal(err)
			}
		}
		s.Close()
	}
	files, _ := filepath.Glob(filepath.Join(dir, "pre-users-*.sqlite"))
	if len(files) != 2 {
		t.Fatal("unexpected migration backups")
	}
	for _, file := range files {
		info, err := VerifyBackup(file)
		if err != nil || info.SchemaVersion != 0 || info.Devices != 1 {
			t.Fatal(err)
		}
	}
}

func TestDeviceIdentity(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, err := s.CreateUser("测试用户")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.InviteUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"坏\n名", string(bytes.Repeat([]byte("云"), 49))} {
		if _, err := PairNamed(t.Context(), p.Link, name); err == nil {
			t.Fatal("name accepted")
		}
	}
	d, err := PairNamed(t.Context(), p.Link, "  音乐电脑  ")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := d.Identity(t.Context())
	if err != nil || identity.UserID != u.ID || identity.UserName != u.Name || identity.DeviceName != "音乐电脑" || identity.Library != u.Library || identity.ServerID == u.Library {
		t.Fatal("identity", err)
	}
	names, ok, err := LocalDeviceNames(dir)
	if err != nil || !ok || names[digest(d.Token)] != "音乐电脑" {
		t.Fatal("control", err)
	}
	inv, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := d2.Identity(t.Context())
	if err != nil || admin.UserID != "admin" || admin.DeviceName != "" || admin.ServerID != identity.ServerID {
		t.Fatal("server mismatch", err)
	}
	if err = s.Revoke(digest(d.Token)); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Identity(t.Context()); err == nil {
		t.Fatal("revoked")
	}
	if name, err := s.DeviceName(digest(d.Token)); err != nil || name != "" {
		t.Fatal("stale name")
	}
}

func TestDeleteMemberScopedAndAtomic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	user, err := s.CreateUser("小满")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateUser("小明")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.InviteUser(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PairDetailed(t.Context(), p.Link, "手机", "Android"); err != nil {
		t.Fatal(err)
	}
	next, err := s.InviteUser(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{user.ID, other.ID, "admin"} {
		if _, err := s.db.Exec("INSERT INTO changes(owner,seq,id,data) VALUES(?,1,'list','{}')", id); err != nil {
			t.Fatal(err)
		}
	}
	if s.DeleteUser("admin", "管理员") == nil || s.DeleteUser(user.ID, "小明") == nil {
		t.Fatal("unconfirmed deletion")
	}
	if _, err := s.db.Exec("CREATE TRIGGER abort_delete BEFORE DELETE ON users BEGIN SELECT RAISE(ABORT,'stop'); END"); err != nil {
		t.Fatal(err)
	}
	if s.DeleteUser(user.ID, user.Name) == nil {
		t.Fatal("expected transaction failure")
	}
	if ids, err := s.UserDevices(user.ID); err != nil || len(ids) != 1 {
		t.Fatal("device not rolled back", err)
	}
	if _, err := s.db.Exec("DROP TRIGGER abort_delete"); err != nil {
		t.Fatal(err)
	}
	if ok, err := LocalDeleteUser(dir, user.ID, user.Name); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := Pair(t.Context(), next.Link); err == nil {
		t.Fatal("stale invitation worked")
	}
	for _, table := range []string{"devices", "invite", "changes", "user_policies", "user_storage", "profiles", "accounts", "approval_requests", "extras", "order_ops", "playlist_orders"} {
		var n int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE owner=?", user.ID).Scan(&n); err != nil || n != 0 {
			t.Fatal(table, n, err)
		}
	}
	for _, id := range []string{other.ID, "admin"} {
		if n, err := s.UserRevision(id); err != nil || n != 1 {
			t.Fatal("lost other member", id, n, err)
		}
	}
	if _, err := s.CreateUser(user.Name); err != nil {
		t.Fatal(err)
	}
	if s.DeleteUser(user.ID, user.Name) == nil {
		t.Fatal("stale ID accepted")
	}
}
