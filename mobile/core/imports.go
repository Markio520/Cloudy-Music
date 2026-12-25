package core

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

type importManifest struct {
	Rev  int64  `json:"rev"`
	Hash string `json:"hash"`
}

type importCursor struct {
	After     int64    `json:"after"`
	Library   string   `json:"library"`
	LocalHash string   `json:"localHash"`
	Early     []string `json:"early"`
}

// handleCloudSyncImports exchanges the original rows of imported playlists by
// the same rules as the desktop. Lists holds those of this device with the
// revision and hash they last had; a changed one gets the next revision here.
func handleCloudSyncImports(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device    deviceDTO                                  `json:"device"`
		Playlists []string                                   `json:"playlists"`
		Lists     map[string]privatecloud.PlaylistImportList `json:"lists"`
		Cursor    *importCursor                              `json:"cursor"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("导入清单参数解析失败")
	}
	device := req.Device.toDevice()
	r := &syncclient.Replica{Library: device.Library, Lists: make(map[string]*syncclient.SharedList, len(req.Playlists))}
	for _, id := range req.Playlists {
		r.Lists[id] = &syncclient.SharedList{Local: 1}
	}
	local := privatecloud.PlaylistImportExtra{Lists: make(map[string]privatecloud.PlaylistImportList, len(req.Lists))}
	revisions := make(map[string]importManifest, len(req.Lists))
	unfit := false
	for id, li := range req.Lists {
		if hash := syncclient.PlaylistImportListHash(li); hash != li.Hash {
			li.Rev, li.Hash = li.Rev+1, hash
		}
		// One playlist the server would refuse must not hold back the others.
		one, err := privatecloud.EncodePlaylistImportExtra(privatecloud.PlaylistImportExtra{Lists: map[string]privatecloud.PlaylistImportList{id: li}})
		if err != nil {
			return nil, err
		}
		if _, err := privatecloud.DecodePlaylistImportExtra(one); err != nil {
			unfit = true
			continue
		}
		local.Lists[id] = li
		revisions[id] = importManifest{Rev: li.Rev, Hash: li.Hash}
	}
	snap := syncclient.PlaylistImportSnapshot{Local: local, LocalHash: syncclient.PlaylistImportExtraHash(local)}
	if c := req.Cursor; c != nil {
		snap.Cursor = syncclient.PlaylistImportCursor{Init: true, Library: c.Library, After: c.After, LocalHash: c.LocalHash, Early: c.Early}
	}
	out := syncclient.PlaylistImportSyncNetwork(ctx, device, r, snap)
	if out.AuthErr != nil {
		return nil, out.AuthErr
	}
	newer := map[string]privatecloud.PlaylistImportList{}
	for id, li := range out.Remote.Lists {
		if mine, ok := local.Lists[id]; !ok || li.Rev > mine.Rev {
			newer[id] = li
		}
	}
	if unfit && out.Notice == "" {
		out.Notice = syncclient.PlaylistImportNoticeEncodeFailed
	}
	res := map[string]any{"lists": newer, "revisions": revisions, "notice": out.Notice}
	if out.UpdateCursor {
		next := importCursor{After: out.NextAfter, Library: device.Library, LocalHash: snap.LocalHash, Early: out.Early}
		if out.NoChange {
			next.Early = snap.Cursor.Early
		}
		res["cursor"] = next
	}
	return res, nil
}
