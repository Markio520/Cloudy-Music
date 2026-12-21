//go:build !android

package privatecloud

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request, hash string) {
	var id Identity
	var uname sql.NullString
	var hasPwd, allowSelfRem, allowPwd int
	cutoff := time.Now().Unix() - deviceOnlineWindowSec
	s.dbRW.RLock()
	err := s.db.QueryRow(`SELECT server_identity.id, users.id, users.name, users.library, COALESCE(device_names.name,''),
  COALESCE(NULLIF(up.nickname,''), users.name), up.username,
  EXISTS(SELECT 1 FROM accounts a WHERE a.owner=users.id),
  COALESCE(up.joined_at,0),
  COALESCE(up.device_limit, CASE WHEN users.id='admin' THEN 0 ELSE 2 END),
  (SELECT COUNT(*) FROM devices d WHERE d.owner=users.id),
  (SELECT COUNT(*) FROM devices d JOIN device_meta m ON m.hash=d.token_hash WHERE d.owner=users.id AND m.last_seen_at>=?),
  COALESCE(up.approval_mode, CASE WHEN users.id='admin' THEN 'self' ELSE 'device' END),
  COALESCE(up.allow_self_remove, 1),
  COALESCE(up.allow_password, 1)
FROM devices JOIN users ON users.id=devices.owner CROSS JOIN server_identity
LEFT JOIN device_names ON device_names.hash=devices.token_hash
LEFT JOIN user_policies up ON up.owner=users.id
WHERE token_hash=? AND disabled=0`, cutoff, hash).Scan(
		&id.ServerID, &id.UserID, &id.UserName, &id.Library, &id.DeviceName,
		&id.Nickname, &uname, &hasPwd, &id.JoinedAt, &id.DeviceLimit,
		&id.DeviceCount, &id.OnlineCount, &id.ApprovalMode, &allowSelfRem, &allowPwd)
	s.dbRW.RUnlock()
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(403)
		} else {
			w.WriteHeader(500)
		}
		return
	}
	s.touchDeviceSeen(hash)
	id.Username = uname.String
	id.HasPassword = hasPwd != 0
	id.Admin = id.UserID == "admin"
	id.AllowSelfRemove = allowSelfRem != 0
	id.AllowPassword = allowPwd != 0
	json.NewEncoder(w).Encode(map[string]any{"capabilities": []string{CapOrderV1, CapExtrasV1, CapProfileV1}, "identity": id})
}

func (s *Server) handleOrder(w http.ResponseWriter, r *http.Request, hash string) {
	var in OrderBatch
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.After < 0 || len(in.Updates) > 64 {
		w.WriteHeader(400)
		return
	}
	out, err := s.exchangeOrder(hash, in)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "cloudy_user_quota"):
			w.WriteHeader(http.StatusInsufficientStorage)
		case errors.Is(err, ErrUnauthorized):
			w.WriteHeader(401)
		case errors.Is(err, ErrInvalidChange):
			w.WriteHeader(400)
		default:
			w.WriteHeader(500)
		}
		return
	}
	json.NewEncoder(w).Encode(out)
}

const maxOrderResponseBytes = 2 << 20

func (s *Server) exchangeOrder(hash string, in OrderBatch) (OrderBatch, error) {
	out, err := func() (OrderBatch, error) {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		tx, err := s.db.Begin()
		if err != nil {
			return OrderBatch{}, err
		}
		defer tx.Rollback()
		var owner string
		if err = tx.QueryRow(deviceOwnerSQL, hash).Scan(&owner); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return OrderBatch{}, ErrUnauthorized
			}
			return OrderBatch{}, err
		}
		var head int64
		if err := tx.QueryRow("SELECT COALESCE(MAX(version),0) FROM playlist_orders WHERE owner=?", owner).Scan(&head); err != nil {
			return OrderBatch{}, err
		}
		if head < in.After {
			return OrderBatch{}, errors.New("服务器排序记录早于本地版本")
		}
		now := time.Now().Unix()
		for _, u := range in.Updates {
			if err := u.Validate(); err != nil {
				return OrderBatch{}, errors.Join(ErrInvalidChange, err)
			}
			var seenVer int64
			if err := tx.QueryRow("SELECT version FROM order_ops WHERE owner=? AND id=?", owner, u.ID).Scan(&seenVer); err == nil {
				continue
			} else if !errors.Is(err, sql.ErrNoRows) {
				return OrderBatch{}, err
			}
			head++
			raw, err := json.Marshal(u.Songs)
			if err != nil {
				return OrderBatch{}, err
			}
			if _, err := tx.Exec(`INSERT INTO playlist_orders(owner,list,version,updated_at,data) VALUES(?,?,?,?,?)
			ON CONFLICT(owner,list) DO UPDATE SET version=excluded.version, updated_at=excluded.updated_at, data=excluded.data`,
				owner, u.List, head, now, raw); err != nil {
				return OrderBatch{}, err
			}
			if _, err := tx.Exec("INSERT INTO order_ops(owner,id,version) VALUES(?,?,?)", owner, u.ID, head); err != nil {
				return OrderBatch{}, err
			}
		}
		rows, err := tx.Query("SELECT list,version,updated_at,data FROM playlist_orders WHERE owner=? AND version>? ORDER BY version LIMIT 100", owner, in.After)
		if err != nil {
			return OrderBatch{}, err
		}
		defer rows.Close()
		out := OrderBatch{After: in.After}
		var totalBytes int
		for rows.Next() {
			var rec OrderRecord
			var raw []byte
			if err := rows.Scan(&rec.List, &rec.Version, &rec.UpdatedAt, &raw); err != nil {
				return OrderBatch{}, err
			}
			recSize := len(raw) + 128
			if len(out.Records) > 0 && totalBytes+recSize > maxOrderResponseBytes {
				break
			}
			if err := json.Unmarshal(raw, &rec.Songs); err != nil {
				return OrderBatch{}, err
			}
			totalBytes += recSize
			if rec.Version > out.After {
				out.After = rec.Version
			}
			out.Records = append(out.Records, rec)
		}
		if err := rows.Err(); err != nil {
			return OrderBatch{}, err
		}
		if err := tx.Commit(); err != nil {
			return OrderBatch{}, err
		}
		return out, nil
	}()
	if err != nil {
		return OrderBatch{}, err
	}
	s.markSyncNow()
	s.touchDeviceSeen(hash)
	return out, nil
}

func (s *Server) handleExtras(w http.ResponseWriter, r *http.Request, hash string) {
	var in ExtrasBatch
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.After < 0 || len(in.Items) > 8 {
		w.WriteHeader(400)
		return
	}
	out, err := s.exchangeExtras(hash, in)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "cloudy_user_quota"):
			w.WriteHeader(http.StatusInsufficientStorage)
		case errors.Is(err, ErrUnauthorized):
			w.WriteHeader(401)
		case errors.Is(err, ErrInvalidChange):
			w.WriteHeader(400)
		default:
			w.WriteHeader(500)
		}
		return
	}
	json.NewEncoder(w).Encode(out)
}

func (s *Server) exchangeExtras(hash string, in ExtrasBatch) (ExtrasBatch, error) {
	out, err := func() (ExtrasBatch, error) {
		s.dbRW.RLock()
		defer s.dbRW.RUnlock()
		tx, err := s.db.Begin()
		if err != nil {
			return ExtrasBatch{}, err
		}
		defer tx.Rollback()
		var owner string
		if err = tx.QueryRow(deviceOwnerSQL, hash).Scan(&owner); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ExtrasBatch{}, ErrUnauthorized
			}
			return ExtrasBatch{}, err
		}
		var head int64
		if err := tx.QueryRow("SELECT COALESCE(MAX(version),0) FROM extras WHERE owner=?", owner).Scan(&head); err != nil {
			return ExtrasBatch{}, err
		}
		if head < in.After {
			return ExtrasBatch{}, errors.New("服务器附加状态版本早于本地版本")
		}
		now := time.Now().Unix()
		for _, item := range in.Items {
			decodedImport, err := validateExtraDecoded(item)
			if err != nil {
				return ExtrasBatch{}, errors.Join(ErrInvalidChange, err)
			}
			var existVer int64
			var existRaw []byte
			existErr := tx.QueryRow("SELECT version,data FROM extras WHERE owner=? AND kind=?", owner, item.Kind).Scan(&existVer, &existRaw)
			if existErr != nil && !errors.Is(existErr, sql.ErrNoRows) {
				return ExtrasBatch{}, existErr
			}
			if existErr == nil {
				// Optimistic concurrency control per kind: a client whose cursor
				// is behind this kind's server version must pull the newer state
				// first instead of silently overwriting it with stale data.
				if in.After < existVer {
					continue
				}
				if item.Kind == "playlist_import" && decodedImport != nil {
					oldImport, oldErr := DecodePlaylistImportExtra(existRaw)
					oldEmpty := oldErr == nil && len(oldImport.Lists) == 0
					newEmpty := len(decodedImport.Lists) == 0
					if !oldEmpty && newEmpty && !item.Clear {
						continue
					}
					if oldErr == nil && playlistImportEqual(oldImport, *decodedImport) {
						continue
					}
				} else {
					// Even when up-to-date, an implicit empty payload without Clear=true
					// must not wipe existing non-empty state (protects older/uninitialized clients).
					if !isEmptyExtraPayload(item.Kind, existRaw) && isEmptyExtraPayload(item.Kind, item.Payload) && !item.Clear {
						continue
					}
					// Skip redundant no-op writes when payload content is unchanged.
					if bytesEqualExtra(item.Kind, existRaw, item.Payload) {
						continue
					}
				}
			}
			head++
			updatedAt := item.UpdatedAt
			if updatedAt <= 0 {
				updatedAt = now
			}
			if _, err := tx.Exec(`INSERT INTO extras(owner,kind,version,updated_at,device_hash,data) VALUES(?,?,?,?,?,?)
			ON CONFLICT(owner,kind) DO UPDATE SET version=excluded.version, updated_at=excluded.updated_at, device_hash=excluded.device_hash, data=excluded.data`,
				owner, item.Kind, head, updatedAt, hash, []byte(item.Payload)); err != nil {
				return ExtrasBatch{}, err
			}
		}
		rows, err := tx.Query("SELECT kind,version,updated_at,data FROM extras WHERE owner=? AND version>? ORDER BY version", owner, in.After)
		if err != nil {
			return ExtrasBatch{}, err
		}
		defer rows.Close()
		out := ExtrasBatch{After: in.After}
		for rows.Next() {
			var item ExtraItem
			var raw []byte
			if err := rows.Scan(&item.Kind, &item.Version, &item.UpdatedAt, &raw); err != nil {
				return ExtrasBatch{}, err
			}
			item.Payload = json.RawMessage(raw)
			if item.Version > out.After {
				out.After = item.Version
			}
			out.Items = append(out.Items, item)
		}
		if err := rows.Err(); err != nil {
			return ExtrasBatch{}, err
		}
		if err := tx.Commit(); err != nil {
			return ExtrasBatch{}, err
		}
		return out, nil
	}()
	if err != nil {
		return ExtrasBatch{}, err
	}
	s.markSyncNow()
	s.touchDeviceSeen(hash)
	return out, nil
}

func isEmptyExtraPayload(kind string, payload []byte) bool {
	if len(payload) == 0 {
		return true
	}
	switch kind {
	case "history":
		var h HistoryExtra
		return json.Unmarshal(payload, &h) == nil && len(h.Songs) == 0
	case "queue":
		var q QueueExtra
		return json.Unmarshal(payload, &q) == nil && len(q.Songs) == 0
	case "lyric_offset":
		var l LyricOffsetExtra
		return json.Unmarshal(payload, &l) == nil && len(l.Offsets) == 0
	case "playlist_import":
		x, err := DecodePlaylistImportExtra(payload)
		return err == nil && len(x.Lists) == 0
	default:
		return false
	}
}

// bytesEqualExtra compares two extra payloads ignoring volatile UpdatedAt timestamps
// so identical re-submissions never create spurious version bumps.
func bytesEqualExtra(kind string, a, b []byte) bool {
	switch kind {
	case "history":
		var x, y HistoryExtra
		if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
			return false
		}
		x.UpdatedAt, y.UpdatedAt = 0, 0
		xb, _ := json.Marshal(x)
		yb, _ := json.Marshal(y)
		return string(xb) == string(yb)
	case "queue":
		var x, y QueueExtra
		if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
			return false
		}
		x.UpdatedAt, y.UpdatedAt = 0, 0
		xb, _ := json.Marshal(x)
		yb, _ := json.Marshal(y)
		return string(xb) == string(yb)
	case "lyric_offset":
		var x, y LyricOffsetExtra
		if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
			return false
		}
		x.UpdatedAt, y.UpdatedAt = 0, 0
		xb, _ := json.Marshal(x)
		yb, _ := json.Marshal(y)
		return string(xb) == string(yb)
	case "progress":
		var x, y ProgressExtra
		if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
			return false
		}
		x.UpdatedAt, y.UpdatedAt = 0, 0
		xb, _ := json.Marshal(x)
		yb, _ := json.Marshal(y)
		return string(xb) == string(yb)
	case "playlist_import":
		x, errA := DecodePlaylistImportExtra(a)
		y, errB := DecodePlaylistImportExtra(b)
		if errA != nil || errB != nil {
			return false
		}
		return playlistImportEqual(x, y)
	default:
		return false
	}
}
