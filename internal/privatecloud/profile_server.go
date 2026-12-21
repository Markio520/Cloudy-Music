//go:build !android

package privatecloud

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
)

const profileSchema = `CREATE TABLE IF NOT EXISTS profiles(owner TEXT PRIMARY KEY,data BLOB NOT NULL)`

// A restored individual backup may contain a profile before its first
// startup. Account for it once, before installing incremental counters.
func initializeProfiles(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(profileSchema); err != nil {
		return err
	}
	_, err = tx.Exec(`
UPDATE user_storage SET used=used+(SELECT length(data) FROM profiles WHERE profiles.owner=user_storage.owner)
 WHERE owner IN (SELECT owner FROM profiles)
 AND NOT EXISTS(SELECT 1 FROM sqlite_master WHERE type='trigger' AND name='storage_profile');
CREATE TRIGGER IF NOT EXISTS storage_profile AFTER INSERT ON profiles BEGIN
 UPDATE user_storage SET used=used+length(new.data) WHERE owner=new.owner;
END;
CREATE TRIGGER IF NOT EXISTS storage_profile_update AFTER UPDATE ON profiles BEGIN
 UPDATE user_storage SET used=used+length(new.data)-length(old.data) WHERE owner=new.owner;
END;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request, hash string) {
	var req profileRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || req.Save != nil && req.Save.Validate() != nil {
		w.WriteHeader(400)
		return
	}
	out, err := s.accessProfile(hash, req.Save)
	if err != nil {
		switch {
		case errors.Is(err, ErrUnauthorized):
			w.WriteHeader(401)
		case errors.Is(err, ErrProfileConflict):
			w.WriteHeader(409)
		case strings.Contains(err.Error(), "cloudy_user_quota"):
			w.WriteHeader(http.StatusInsufficientStorage)
		default:
			w.WriteHeader(500)
		}
		return
	}
	json.NewEncoder(w).Encode(out)
}

func (s *Server) accessProfile(hash string, save *Profile) (Profile, error) {
	out, saved, err := func() (Profile, bool, error) {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		tx, err := s.db.Begin()
		if err != nil {
			return Profile{}, false, err
		}
		defer tx.Rollback()
		var owner string
		err = tx.QueryRow(deviceOwnerSQL, hash).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) {
			return Profile{}, false, ErrUnauthorized
		}
		if err != nil {
			return Profile{}, false, err
		}
		var current Profile
		var raw []byte
		err = tx.QueryRow("SELECT data FROM profiles WHERE owner=?", owner).Scan(&raw)
		if err == nil {
			if json.Unmarshal(raw, &current) != nil || current.Validate() != nil {
				return Profile{}, false, errProfileInvalid
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return Profile{}, false, err
		}
		if save == nil {
			return current, false, nil
		}
		next := *save
		next.Version = current.Version
		// A retry after losing the response must not overwrite a different profile.
		if reflect.DeepEqual(current, next) {
			return current, false, nil
		}
		if save.Version != current.Version {
			return Profile{}, false, ErrProfileConflict
		}
		next.Version++
		data, err := json.Marshal(next)
		if err != nil {
			return Profile{}, false, err
		}
		if _, err = tx.Exec("INSERT INTO profiles(owner,data) VALUES(?,?) ON CONFLICT(owner) DO UPDATE SET data=excluded.data", owner, data); err != nil {
			return Profile{}, false, err
		}
		if err = tx.Commit(); err != nil {
			return Profile{}, false, err
		}
		return next, true, nil
	}()
	if err != nil {
		return Profile{}, err
	}
	if saved {
		s.markSyncNow()
	}
	s.touchDeviceSeen(hash)
	return out, nil
}
