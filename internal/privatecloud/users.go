//go:build !android

package privatecloud

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const legacySchema = `CREATE TABLE IF NOT EXISTS devices(hash TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS invite(hash TEXT PRIMARY KEY,expires INTEGER);
 CREATE TABLE IF NOT EXISTS library(id TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS changes(seq INTEGER PRIMARY KEY,id TEXT UNIQUE,data BLOB);
 CREATE TABLE IF NOT EXISTS playlist_orders(list TEXT PRIMARY KEY,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,data BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS order_ops(id TEXT PRIMARY KEY,version INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS extras(kind TEXT PRIMARY KEY,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,device_hash TEXT NOT NULL,data BLOB NOT NULL);
 INSERT INTO library SELECT ? WHERE NOT EXISTS(SELECT 1 FROM library)`

const deviceOwnerSQL = "SELECT owner FROM devices JOIN users ON users.id=devices.owner WHERE token_hash=? AND disabled=0"

type User struct {
	ID, Name, Library string
	Admin, Disabled   bool
	DeviceCount       int `json:"deviceCount,omitempty"`
}

func initializeUsers(db *sql.DB, dir string) error {
	var ver, existing int
	if err := db.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		return err
	}
	if ver == 2 {
		return nil
	}
	if ver != 0 {
		return errors.New("无法识别此服务器数据库版本")
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		pre := filepath.Join(dir, "pre-users-"+ID()[:12]+".sqlite")
		if _, err := db.Exec("VACUUM INTO ?", pre); err != nil {
			return err
		}
		if _, err := VerifyBackup(pre); err != nil {
			return err
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(legacySchema, ID()); err != nil {
		return err
	}
	// Renaming hash also prevents a legacy binary from authenticating devices
	// against a database where it would read unscoped rows.
	_, err = tx.Exec(`
CREATE TABLE users(id TEXT PRIMARY KEY,name TEXT NOT NULL UNIQUE COLLATE NOCASE,library TEXT NOT NULL UNIQUE,disabled INTEGER NOT NULL DEFAULT 0);
INSERT INTO users SELECT 'admin','管理员',id,0 FROM library;
CREATE TABLE server_identity(id TEXT PRIMARY KEY);
INSERT INTO server_identity VALUES(?);
ALTER TABLE devices RENAME COLUMN hash TO token_hash;
ALTER TABLE devices ADD COLUMN owner TEXT NOT NULL DEFAULT 'admin';
ALTER TABLE invite ADD COLUMN owner TEXT NOT NULL DEFAULT 'admin';
ALTER TABLE invite ADD COLUMN code TEXT;
CREATE UNIQUE INDEX invite_code ON invite(code);
CREATE TABLE attempts(until_at INTEGER, failures INTEGER);
INSERT INTO attempts VALUES(0,0);
ALTER TABLE changes RENAME TO old_changes;
CREATE TABLE changes(owner TEXT NOT NULL,seq INTEGER NOT NULL,id TEXT NOT NULL,data BLOB, PRIMARY KEY(owner,seq), UNIQUE(owner,id));
INSERT INTO changes SELECT 'admin',seq,id,data FROM old_changes;
DROP TABLE old_changes;
ALTER TABLE playlist_orders RENAME TO old_orders;
CREATE TABLE playlist_orders(owner TEXT NOT NULL,list TEXT NOT NULL,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,data BLOB NOT NULL, PRIMARY KEY(owner,list));
INSERT INTO playlist_orders SELECT 'admin',list,version,updated_at,data FROM old_orders;
DROP TABLE old_orders;
ALTER TABLE order_ops RENAME TO old_ops;
CREATE TABLE order_ops(owner TEXT NOT NULL,id TEXT NOT NULL,version INTEGER NOT NULL, PRIMARY KEY(owner,id));
INSERT INTO order_ops SELECT 'admin',id,version FROM old_ops;
DROP TABLE old_ops;
ALTER TABLE extras RENAME TO old_extras;
CREATE TABLE extras(owner TEXT NOT NULL,kind TEXT NOT NULL,version INTEGER NOT NULL,updated_at INTEGER NOT NULL,device_hash TEXT NOT NULL,data BLOB NOT NULL, PRIMARY KEY(owner,kind));
INSERT INTO extras SELECT 'admin',kind,version,updated_at,device_hash,data FROM old_extras;
DROP TABLE old_extras;
PRAGMA user_version=2;`, ID())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Server) Users() ([]User, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	rows, err := s.db.Query("SELECT id,name,library,disabled,coalesce(d.n,0) FROM users LEFT JOIN (SELECT owner,count(*) n FROM devices GROUP BY owner) d ON d.owner=users.id ORDER BY users.rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Library, &u.Disabled, &u.DeviceCount); err != nil {
			return nil, err
		}
		u.Admin = u.ID == "admin"
		out = append(out, u)
	}
	return out, rows.Err()
}
func (s *Server) CreateUser(name string) (User, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 48 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return User{}, errors.New("请输入 1 到 48 字的用户名")
	}
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	u := User{ID: ID(), Name: name, Library: ID()}
	if _, err := s.db.Exec("INSERT INTO users(id,name,library) VALUES(?,?,?)", u.ID, name, u.Library); err != nil {
		return User{}, errors.New("创建用户失败，请检查用户名是否重复")
	}
	return u, nil
}
func (s *Server) SetUserDisabled(id string, disabled bool) error {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE users SET disabled=? WHERE id=? AND id!='admin'", disabled, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("无法更改该用户")
	}
	if disabled {
		if _, err = tx.Exec("DELETE FROM invite WHERE owner=?", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Server) UserRevision(id string) (int64, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	var v int64
	err := s.db.QueryRow("SELECT COALESCE(MAX(seq),0) FROM changes WHERE owner=?", id).Scan(&v)
	return v, err
}
func (s *Server) UserDevices(id string) ([]string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	rows, err := s.db.Query("SELECT token_hash FROM devices WHERE owner=? ORDER BY rowid", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
func (s *Server) InviteUser(id string) (Pairing, error) { return s.inviteUser(id, true) }
func (s *Server) inviteUser(id string, short bool) (Pairing, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return Pairing{}, err
	}
	defer tx.Rollback()
	return s.issueInvite(tx, id, short, "")
}
func (s *Server) issueInvite(tx *sql.Tx, id string, short bool, issuer string) (Pairing, error) {
	var err error
	now := time.Now()
	if _, err = tx.Exec("DELETE FROM invite WHERE owner=? OR expires<=?", id, now.Unix()); err != nil {
		return Pairing{}, err
	}
	secret := ID()
	p := Pairing{Link: s.Base + "#" + secret, Expires: now.Add(5 * time.Minute).Unix()}
	var code any
	if short {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return Pairing{}, err
		}
		p.Code = fmt.Sprintf("%06d", n.Int64())
		code = digest(p.Code)
	}
	res, err := tx.Exec("INSERT INTO invite(hash,expires,owner,code) SELECT ?,?,id,? FROM users WHERE id=? AND disabled=0", digest(secret), p.Expires, code, id)
	if err != nil {
		return Pairing{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Pairing{}, errors.New("用户不存在或已禁用")
	}
	if issuer != "" {
		if _, err = tx.Exec("INSERT INTO self_invites(hash,issuer) VALUES(?,?)", digest(secret), issuer); err != nil {
			return Pairing{}, err
		}
	}
	return p, tx.Commit()
}
func (s *Server) redeem(token, name string) (string, string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	tx, err := s.db.Begin()
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	field := "hash"
	if shortCode(token) {
		field = "code"
		// The tunnel can hide client addresses. Share the limit globally, persist
		// it across restarts and keep high-entropy links available during lockout.
		var until int64
		var failures int
		if err := tx.QueryRow("SELECT until_at,failures FROM attempts").Scan(&until, &failures); err != nil {
			return "", "", err
		}
		if until > now && failures >= 5 {
			return "", "", ErrUnauthorized
		}
		if until <= now {
			if _, err = tx.Exec("UPDATE attempts SET until_at=?,failures=0", now+300); err != nil {
				return "", "", err
			}
		}
	}
	var owner, lib string
	err = tx.QueryRow("SELECT owner,library FROM invite JOIN users ON users.id=owner WHERE "+field+"=? AND expires>? AND disabled=0", digest(token), now).Scan(&owner, &lib)
	if errors.Is(err, sql.ErrNoRows) {
		if field == "code" {
			if _, err = tx.Exec("UPDATE attempts SET failures=failures+1"); err != nil {
				return "", "", err
			}
			if err = tx.Commit(); err != nil {
				return "", "", err
			}
		}
		return "", "", ErrUnauthorized
	}
	if err != nil {
		return "", "", err
	}
	if _, err = tx.Exec("DELETE FROM invite WHERE owner=?", owner); err != nil {
		return "", "", err
	}
	key := ID()
	if _, err = tx.Exec("INSERT INTO devices(token_hash,owner) VALUES(?,?)", digest(key), owner); err != nil {
		return "", "", err
	}
	if name != "" {
		if _, err = tx.Exec("INSERT INTO device_names(hash,name) VALUES(?,?)", digest(key), name); err != nil {
			return "", "", err
		}
	}
	return key, lib, tx.Commit()
}

func (s *Server) DeviceName(hash string) (string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	var name string
	err := s.db.QueryRow("SELECT COALESCE((SELECT name FROM device_names WHERE hash=?),'')", hash).Scan(&name)
	return name, err
}

func (s *Server) deviceNames() (map[string]string, error) {
	s.dbRW.RLock()
	defer s.dbRW.RUnlock()
	rows, err := s.db.Query("SELECT hash,name FROM device_names")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var hash, name string
		if err := rows.Scan(&hash, &name); err != nil {
			return nil, err
		}
		out[hash] = name
	}
	return out, rows.Err()
}
