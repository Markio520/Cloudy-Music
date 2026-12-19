package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// automationPlaylistAction 驱动已导入歌单的“管理导入…”状态页与歌单条目播放，
// 供 C3 换机验收核对补匹配与播放证据：
//   - playlist_import_manage  按歌单名打开管理导入（读取持久化条目状态）
//   - playlist_import_state   读当前条目、候选、状态与提示
//   - playlist_import_rematch 对未锁定且非人工选择的条目重新匹配
//   - playlist_import_choose  人工改选某一条的候选（args.pos/source/key）
//   - playlist_import_lock    锁定/解锁某一条（args.pos/locked）
//   - playlist_play           从歌单条目播放（与点击行相同路径）
//   - check_full              对当前曲目做完整解码校验（player.CheckFullSource）
func (a *app) automationPlaylistAction(req automationRequest) error {
	switch req.Action {
	case "playlist_import_manage":
		name, _ := req.Args["name"].(string)
		id := a.localPlaylistIDByName(name)
		if id == 0 {
			return fmt.Errorf("unknown local playlist %q", name)
		}
		a.openPlaylistImportManage(id)
		a.autoExtra = a.playlistImportExtra()
		return nil
	case "playlist_import_state":
		a.autoExtra = a.playlistImportExtra()
		return nil
	case "playlist_import_rematch":
		a.playlistImportStartRematch()
		a.autoExtra = a.playlistImportExtra()
		return nil
	case "playlist_import_choose":
		pos, ok := req.Args["pos"].(float64)
		source, _ := req.Args["source"].(string)
		key, _ := req.Args["key"].(string)
		if !ok || pos < 1 || source == "" || key == "" {
			return errors.New("playlist_import_choose requires args.pos, args.source and args.key")
		}
		if a.playlistImport.playlistID == 0 {
			return errors.New("open a playlist import first")
		}
		a.playlistImportChoose(int(pos), source, key)
		a.autoExtra = a.playlistImportExtra()
		return nil
	case "playlist_import_lock":
		pos, ok := req.Args["pos"].(float64)
		locked, ok2 := req.Args["locked"].(bool)
		if !ok || !ok2 || pos < 1 {
			return errors.New("playlist_import_lock requires args.pos and args.locked")
		}
		if a.playlistImport.playlistID == 0 {
			return errors.New("open a playlist import first")
		}
		a.playlistImportSetLocked(int(pos), locked)
		a.autoExtra = a.playlistImportExtra()
		return nil
	case "playlist_play":
		name, _ := req.Args["name"].(string)
		idx, ok := req.Args["index"].(float64)
		pl := a.localPlaylist(a.localPlaylistIDByName(name))
		if pl == nil {
			return fmt.Errorf("unknown local playlist %q", name)
		}
		i := int(idx)
		if !ok || i < 0 || i >= len(pl.Tracks) {
			return fmt.Errorf("playlist %q has no entry %d", name, i)
		}
		tr := pl.Tracks[i]
		var artists []string
		for _, v := range tr.Artists {
			artists = append(artists, v.Name)
		}
		extra := map[string]any{
			"index": i, "id": tr.ID, "name": tr.Name, "artists": artists,
			"source": tr.SourceID, "key": tr.SourceKey, "duration_ms": tr.Duration,
			"playable": tr.Playable(), "played": tr.Playable(),
		}
		if tr.Playable() {
			a.playPicked(a.queueShown(pl.Tracks, i))
		} else {
			// The same path a click on an unavailable row takes.
			a.playGrey(pl.Tracks, i, func() { a.playPicked(a.queueShown(pl.Tracks, i)) })
			extra["played"] = false
			extra["failure"] = "unplayable"
		}
		a.autoExtra = extra
		return nil
	case "check_full":
		m := a.pl.CustomSources.Load()
		if m == nil {
			return errors.New("no enabled sources")
		}
		var q customsource.Track
		if src, _ := req.Args["source"].(string); src != "" {
			// Explicit candidate: check it without depending on what plays.
			key, _ := req.Args["key"].(string)
			title, _ := req.Args["title"].(string)
			dur, _ := req.Args["duration_ms"].(float64)
			if key == "" {
				return errors.New("check_full requires args.key with args.source")
			}
			q = customsource.Track{SourceID: src, Key: key, Title: title, DurationMS: int64(dur),
				ID: customsource.GlobalID(src, key)}
			if arts, ok := req.Args["artists"].([]any); ok {
				for _, v := range arts {
					if s, ok := v.(string); ok && s != "" {
						q.Artists = append(q.Artists, s)
					}
				}
			}
		} else {
			tr := a.pl.Current()
			if tr == nil {
				return errors.New("there is no current track")
			}
			q = customsource.Track{ID: tr.ID, Title: tr.Name, Album: tr.Album.Name, DurationMS: tr.Duration,
				Downloadable: tr.Downloadable, SourceID: tr.SourceID, Key: tr.SourceKey,
				Candidates: tr.Candidates, PinnedSource: tr.PinnedSource}
			for _, v := range tr.Artists {
				q.Artists = append(q.Artists, v.Name)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		info, err := player.CheckFullSource(ctx, m, q)
		if err != nil {
			return err
		}
		a.autoExtra = map[string]any{"info": info, "source": q.SourceID, "key": q.Key}
		return nil
	}
	return unknownAutomationAction(req.Action)
}

// localPlaylistIDByName 找本地歌单（不含收藏/最近）的 id。
func (a *app) localPlaylistIDByName(name string) int64 {
	if name == "" {
		return 0
	}
	for i := range a.library.lists {
		if a.library.lists[i].Name == name {
			return a.library.lists[i].ID
		}
	}
	return 0
}

// playlistImportExtra 是管理导入状态页的可读快照：原始身份、顺序、重复、
// 四类状态、锁定/人工选择与候选。
func (a *app) playlistImportExtra() map[string]any {
	s := &a.playlistImport
	rows := make([]map[string]any, 0, len(s.rows))
	for _, r := range s.rows {
		cands := make([]map[string]any, 0, len(s.candidates[r.Pos]))
		for _, c := range s.candidates[r.Pos] {
			cands = append(cands, map[string]any{
				"idx": c.Idx, "source": c.SourceID, "key": c.SourceKey,
				"title": c.Title, "artists": c.Artists, "album": c.Album,
				"duration_ms": c.DurationMS, "playable": c.Playable, "score": c.Score,
			})
		}
		rows = append(rows, map[string]any{
			"pos": r.Pos, "title": r.Title, "artists": r.Artists, "album": r.Album,
			"duration_ms": r.DurationMS, "source_id": r.SourceID, "source_key": r.SourceKey,
			"status": r.Status, "locked": r.Locked, "manual": r.Manual, "playable": r.Playable,
			"chosen_source": r.ChosenSourceID, "chosen_key": r.ChosenSourceKey,
			"candidates": cands,
		})
	}
	name := ""
	if pl := a.localPlaylist(s.playlistID); pl != nil {
		name = pl.Name
	}
	return map[string]any{
		"playlist": s.playlistID, "name": name, "open": s.open, "step": s.step,
		"notice": s.notice, "matching": s.matching, "rows": rows,
	}
}
