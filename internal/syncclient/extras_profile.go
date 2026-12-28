package syncclient

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// PlaybackQueue takes the same 500-song window as Android, in playback order.
// A failed lookup at the selected position must never move its seek time to
// another song or turn an unshareable queue into a remote clear.
func PlaybackQueue(count, at int, songAt func(int) (cloud.Song, bool)) (cloud.QueueExtra, bool) {
	if count == 0 {
		return cloud.QueueExtra{Index: -1}, true
	}
	if at < 0 || at >= count {
		return cloud.QueueExtra{}, false
	}
	current, ok := songAt(at)
	if !ok {
		return cloud.QueueExtra{}, false
	}
	const limit = 500
	songs := make([]cloud.Song, 0, min(count, limit))
	// Look right first, then fill any unused slots from the left. Work on
	// long queues is bounded by the nearest shareable neighbours.
	right := at + 1
	for ; right < count && len(songs) < limit/2; right++ {
		if s, ok := songAt(right); ok {
			songs = append(songs, s)
		}
	}
	slices.Reverse(songs)
	songs = append(songs, current)
	throughCurrent := len(songs)
	for left := at - 1; left >= 0 && len(songs) < limit; left-- {
		if s, ok := songAt(left); ok {
			songs = append(songs, s)
		}
	}
	slices.Reverse(songs)
	index := len(songs) - throughCurrent
	for ; right < count && len(songs) < limit; right++ {
		if s, ok := songAt(right); ok {
			songs = append(songs, s)
		}
	}
	return cloud.QueueExtra{Songs: songs, Index: index}, true
}

// ExtrasSyncResult holds decoded opt-in playback extras returned by the server.
type ExtrasSyncResult struct {
	After       int64
	History     *cloud.HistoryExtra
	Progress    *cloud.ProgressExtra
	Queue       *cloud.QueueExtra
	LyricOffset *cloud.LyricOffsetExtra
	Supported   bool
	// Origin says by kind where an item comes from.
	Origin map[string]ExtraOrigin
}

// ExtraOrigin is how many seconds ago the server took an item and whether
// this device had sent it.
type ExtraOrigin struct {
	Age int64 `json:"age"`
	Own bool  `json:"own"`
}

// ExchangeExtras exchanges opt-in playback extras with the server without
// per-kind cursor filtering.
func ExchangeExtras(ctx context.Context, d cloud.Device, after int64, items []cloud.ExtraItem) (ExtrasSyncResult, error) {
	return ExchangeExtrasSince(ctx, d, after, items, nil)
}

// ExchangeExtrasSince exchanges opt-in playback extras and ignores already
// applied item versions when a per-kind cursor map is provided.
func ExchangeExtrasSince(ctx context.Context, d cloud.Device, after int64, items []cloud.ExtraItem, cursors map[string]int64) (ExtrasSyncResult, error) {
	out, ok, err := d.ExchangeExtras(ctx, cloud.ExtrasBatch{After: after, Items: items})
	if err != nil || !ok {
		return ExtrasSyncResult{After: after, Supported: ok}, err
	}
	res := ExtrasSyncResult{After: out.After, Supported: true, Origin: make(map[string]ExtraOrigin, len(out.Items))}
	for _, it := range out.Items {
		if cursor, active := cursors[it.Kind]; active && it.Version <= cursor {
			continue
		}
		res.Origin[it.Kind] = ExtraOrigin{Age: it.Age, Own: it.Own}
		switch it.Kind {
		case "history":
			var h cloud.HistoryExtra
			if json.Unmarshal(it.Payload, &h) == nil {
				res.History = &h
			}
		case "progress":
			var p cloud.ProgressExtra
			if json.Unmarshal(it.Payload, &p) == nil {
				res.Progress = &p
			}
		case "queue":
			var q cloud.QueueExtra
			if json.Unmarshal(it.Payload, &q) == nil {
				res.Queue = &q
			}
		case "lyric_offset":
			var l cloud.LyricOffsetExtra
			if json.Unmarshal(it.Payload, &l) == nil {
				res.LyricOffset = &l
			}
		}
	}
	return res, nil
}

// ErrRestoreChanging is returned when cloud playback data changes across two
// consecutive restore-recheck attempts.
var ErrRestoreChanging = errors.New("播放数据仍在更新，请稍后再次确认")

// RestoreSelection specifies which optional categories a user chose to restore.
type RestoreSelection struct {
	History     bool
	Progress    bool
	Queue       bool
	Offset      bool
	Preferences bool
	Packs       bool
}

// RestoreSnapshot captures a consistent read-only preview of cloud extras and
// profile data for first-time device binding.
type RestoreSnapshot struct {
	Library       string
	Extra         ExtrasSyncResult
	Profile       *cloud.Profile
	ExtraFailed   bool
	ProfileFailed bool
}

// ReadRestoreSnapshot brackets profile reads with playback extra reads so that
// independent server clocks do not yield an inconsistent preview or recheck.
// When selected is nil, it performs a full read-only preview.
func ReadRestoreSnapshot(ctx context.Context, d cloud.Device, selected *RestoreSelection) (*RestoreSnapshot, error) {
	preview := selected == nil
	playback := preview || selected.History || selected.Progress || selected.Queue || selected.Offset
	profile := preview || selected.Preferences || selected.Packs
	for attempt := 0; ; attempt++ {
		r := &RestoreSnapshot{Library: d.Library}
		if playback {
			extra, err := ExchangeExtras(ctx, d, 0, nil)
			if err != nil && (!preview || errors.Is(err, cloud.ErrUnauthorized)) {
				return nil, err
			}
			if !preview && !extra.Supported {
				return nil, cloud.ErrUnsupported
			}
			r.Extra, r.ExtraFailed = extra, err != nil
		}
		if !profile {
			return r, nil
		}
		p, err := d.LoadProfile(ctx)
		if err != nil {
			if !preview || errors.Is(err, cloud.ErrUnauthorized) {
				return nil, err
			}
			r.ProfileFailed = !errors.Is(err, cloud.ErrProfileUnsupported)
			return r, nil
		}
		r.Profile = &p
		if !r.Extra.Supported || r.ExtraFailed {
			return r, nil
		}
		delta, err := ExchangeExtras(ctx, d, r.Extra.After, nil)
		if err == nil && !delta.Supported {
			err = cloud.ErrUnsupported
		}
		if err == nil {
			changed := delta.History != nil && (preview || selected.History) ||
				delta.Progress != nil && (preview || selected.Progress) ||
				delta.Queue != nil && (preview || selected.Queue) ||
				delta.LyricOffset != nil && (preview || selected.Offset)
			if !changed {
				return r, nil
			}
			if attempt == 0 {
				continue
			}
			err = ErrRestoreChanging
		}
		if !preview || errors.Is(err, cloud.ErrUnauthorized) {
			return nil, err
		}
		// Keep independent preferences available in a partial preview.
		r.Extra, r.ExtraFailed = ExtrasSyncResult{}, true
		return r, nil
	}
}

// RecheckRestoreSnapshot re-reads only the selected categories and returns the
// updated snapshot, adjusted selection (with changed categories deselected),
// and a user-facing notice if any selected category changed on the server.
func RecheckRestoreSnapshot(ctx context.Context, dev cloud.Device, snap RestoreSnapshot, sel RestoreSelection) (RestoreSnapshot, RestoreSelection, string, error) {
	if snap.Library != dev.Library {
		return snap, sel, "", cloud.ErrProfileConflict
	}
	if (sel.Preferences || sel.Packs) && snap.Profile == nil {
		return snap, sel, "", cloud.ErrProfileUnsupported
	}
	current, err := ReadRestoreSnapshot(ctx, dev, &sel)
	if err != nil {
		return snap, sel, "", err
	}
	var changed []string
	compare := func(name string, selected *bool, old, next any) {
		if *selected && !reflect.DeepEqual(old, next) {
			changed = append(changed, name)
			*selected = false
		}
	}
	if sel.History || sel.Progress || sel.Offset || sel.Queue {
		extra := current.Extra
		compare("历史", &sel.History, snap.Extra.History, extra.History)
		compare("进度", &sel.Progress, snap.Extra.Progress, extra.Progress)
		compare("队列", &sel.Queue, snap.Extra.Queue, extra.Queue)
		compare("歌词偏移", &sel.Offset, snap.Extra.LyricOffset, extra.LyricOffset)
		snap.Extra = extra
	}
	if sel.Preferences || sel.Packs {
		p := current.Profile
		compare("外观和歌词", &sel.Preferences, snap.Profile.Preferences, p.Preferences)
		compare("签名包配置", &sel.Packs, snap.Profile.Sources, p.Sources)
		snap.Profile = p
	}
	notice := ""
	if len(changed) > 0 {
		notice = strings.Join(changed, "、") + "已在云端更新。如需恢复这些项目，请重新勾选。"
	}
	return snap, sel, notice, nil
}

// PortablePacks projects installed signed sourcepacks into portable cloud
// profile descriptors (ID, publisher fingerprint, enabled flags only).
func PortablePacks(entries []sourcepack.Entry) []cloud.ProfileSource {
	out := make([]cloud.ProfileSource, 0, len(entries))
	for _, e := range entries {
		item := cloud.ProfileSource{ID: e.ID, Fingerprint: e.Fingerprint, Enabled: e.Enabled}
		for _, c := range e.Sources {
			item.Children = append(item.Children, cloud.ProfileChild{ID: c.ID, Enabled: c.Source.Enabled})
		}
		out = append(out, item)
	}
	return out
}

// MatchingProfilePacks counts how many profile source entries match an
// installed local sourcepack by both ID and publisher fingerprint.
func MatchingProfilePacks(p *cloud.Profile, entries []sourcepack.Entry) int {
	if p == nil {
		return 0
	}
	count := 0
	for _, src := range p.Sources {
		for _, e := range entries {
			if e.ID == src.ID && e.Fingerprint == src.Fingerprint {
				count++
				break
			}
		}
	}
	return count
}

// ValidatePreferences checks that p is non-nil and satisfies cloud.Profile
// validation rules.
func ValidatePreferences(p *cloud.Preferences) error {
	if p == nil {
		return errors.New("未找到个人偏好")
	}
	return (cloud.Profile{Preferences: p}).Validate()
}

// BackupFirstRestore writes a pre-restore device-local backup snapshot under
// dir/backups/ with 0600 permissions.
func BackupFirstRestore(dir string, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	return WriteFileAtomic(filepath.Join(dir, "backups", "before-device-"+cloud.ID()+".json"), data, 0600)
}
