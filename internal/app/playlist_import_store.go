package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// 导入条目的四种状态。
const (
	playlistImportMatched     = "matched"
	playlistImportPending     = "pending"
	playlistImportUnmatched   = "unmatched"
	playlistImportQueryFailed = "query_failed"
)

// playlistImportSourceID 是还没匹配到音源时，导入条目在 entries 表里的占位来源。
const playlistImportSourceID = "playlist-import"

// playlistImportRow 是一条导入条目（原序位置 pos，从 1 开始）。原始输入
// （title/artists/album/duration/source_id/source_key）与候选分开保存：
// 候选永远覆盖不了这里的导入身份。
type playlistImportRow struct {
	Pos             int
	EntrySeq        int64
	Title           string
	Artists         []string
	Album           string
	DurationMS      int64
	SourceID        string
	SourceKey       string
	Status          string
	Locked          bool
	ChosenSourceID  string
	ChosenSourceKey string
	Playable        bool
	Manual          bool
	// Verified 表示这条的候选经过实际解析与音频验证（不是仅凭目录字段）。
	// 目前只由目录字段得到的 Playable 只算“目录可播（未验证）”。
	Verified bool
}

// playlistImportCandidate 是匹配到的一个候选。
type playlistImportCandidate struct {
	Idx        int
	SourceID   string
	SourceKey  string
	Title      string
	Artists    []string
	Album      string
	DurationMS int64
	Playable   bool
	Score      int
}

// playlistImportCommand 是走 libraryCommand 单写者队列的导入操作。
type playlistImportCommand struct {
	Op       string // create | match | choose | lock | reimport | read
	Token    int    // 回调绑定：写回只接受与本次操作相同的 Token
	Playlist int64
	Name     string
	Kind     string // 导入形式：share/link/csv/m3u8
	Platform string
	OriginID string
	Entries  []playlistimport.Entry

	Matches []playlistImportMatchUpdate

	Pos       int
	SourceID  string
	SourceKey string
	Locked    bool

	// Out 是事务读回的结果（指针，跨 libraryCommand 的拷贝共享）。
	Out *playlistImportReadback
}

type playlistImportMatchUpdate struct {
	Pos             int
	Status          string
	Candidates      []playlistImportCandidate
	ChosenSourceID  string
	ChosenSourceKey string
	Playable        bool
}

type playlistImportReadback struct {
	Token      int
	Playlist   int64
	Rows       []playlistImportRow
	Removed    []playlistImportRow // 用户已从歌单移除的导入条目
	Candidates map[int][]playlistImportCandidate
	Kind       string
	Platform   string
	OriginID   string
}

func readPlaylistImportRows(tx *sql.Tx, playlist int64) ([]playlistImportRow, error) {
	rows, err := tx.Query(`SELECT pos,entry_seq,title,artists,album,duration_ms,source_id,source_key,status,locked,
		chosen_source_id,chosen_source_key,playable,manual FROM playlist_import_entries WHERE playlist=? ORDER BY pos`, playlist)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []playlistImportRow
	for rows.Next() {
		var r playlistImportRow
		var artists string
		var locked, playable, manual int
		if err := rows.Scan(&r.Pos, &r.EntrySeq, &r.Title, &artists, &r.Album, &r.DurationMS, &r.SourceID, &r.SourceKey,
			&r.Status, &locked, &r.ChosenSourceID, &r.ChosenSourceKey, &playable, &manual); err != nil {
			return nil, err
		}
		r.Locked = locked != 0
		r.Manual = manual != 0
		r.Playable = playable != 0
		if artists != "" {
			_ = json.Unmarshal([]byte(artists), &r.Artists)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func readPlaylistImportCandidates(tx *sql.Tx, playlist int64) (map[int][]playlistImportCandidate, error) {
	rows, err := tx.Query(`SELECT pos,idx,source_id,source_key,title,artists,album,duration_ms,playable,score
		FROM playlist_import_candidates WHERE playlist=? ORDER BY pos, idx`, playlist)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]playlistImportCandidate{}
	for rows.Next() {
		var c playlistImportCandidate
		var pos int
		var artists string
		var playable int
		if err := rows.Scan(&pos, &c.Idx, &c.SourceID, &c.SourceKey, &c.Title, &artists, &c.Album, &c.DurationMS, &playable, &c.Score); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(artists), &c.Artists)
		c.Playable = playable != 0
		out[pos] = append(out[pos], c)
	}
	return out, rows.Err()
}

func playlistImportIsImported(tx *sql.Tx, playlist int64) (bool, error) {
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM playlist_import WHERE playlist=?", playlist).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func playlistImportReadbackOf(tx *sql.Tx, playlist int64) (*playlistImportReadback, error) {
	rows, err := readPlaylistImportRows(tx, playlist)
	if err != nil {
		return nil, err
	}
	cands, err := readPlaylistImportCandidates(tx, playlist)
	if err != nil {
		return nil, err
	}
	stored, err := readPlaylistImportStoredTx(tx, playlist)
	if err != nil {
		return nil, err
	}
	out := &playlistImportReadback{Playlist: playlist, Candidates: cands}
	for i, at := range newPlaylistImportPool(stored).linkRows(rows) {
		if at < 0 {
			out.Removed = append(out.Removed, rows[i])
			continue
		}
		rows[i].EntrySeq = stored[at].seq
		out.Rows = append(out.Rows, rows[i])
	}
	return out, nil
}

// playlistImportValidKey 只接受能安全进入稳定标识的「来源 + 键」对：不含
// 路径/URL 记号，长度有限。
func playlistImportValidKey(source, key string) bool {
	if source == "" || key == "" || len(source) > 128 || len(key) > 512 {
		return false
	}
	if strings.ContainsAny(source+key, "\\?#") || strings.Contains(source+key, "://") {
		return false
	}
	return true
}

// playlistImportIdentity 给占位曲目一个不含路径/令牌的稳定标识。
func playlistImportIdentity(e playlistimport.Entry) (source, key string) {
	if playlistImportValidKey(e.SourceID, e.SourceKey) {
		return e.SourceID, e.SourceKey
	}
	sum := sha256.Sum256([]byte(playlistimport.Fold(e.Title) + "\x00" + strings.Join(e.Artists, "\x00") +
		"\x00" + playlistimport.Fold(e.Album) + "\x00" + strconv.FormatInt(e.DurationMS, 10)))
	return playlistImportSourceID, hex.EncodeToString(sum[:16])
}

// playlistImportPlaceholder 是导入确认时写进 entries 的占位曲目：它保留
// 标题/歌手/专辑/时长与（若有）原始来源对。没有候选之前它不可播放。
func playlistImportPlaceholder(e playlistimport.Entry) model.Track {
	source, key := playlistImportIdentity(e)
	t := model.Track{
		ID:        customsource.GlobalID(source, key),
		SourceID:  source,
		SourceKey: key,
		Name:      e.Title,
		Album:     model.Album{Name: e.Album},
		Duration:  e.DurationMS,
		Privilege: &model.Privilege{St: 0, Pl: 0},
	}
	for _, a := range e.Artists {
		t.Artists = append(t.Artists, model.Artist{Name: a})
	}
	return t
}

// playlistImportCandidateTrack 把候选变成可播的 model.Track。它只用于更新
// entries.track，不写回 playlist_import_entries 的原始身份列。
func playlistImportCandidateTrack(c playlistImportCandidate) model.Track {
	t := model.Track{
		ID:        customsource.GlobalID(c.SourceID, c.SourceKey),
		SourceID:  c.SourceID,
		SourceKey: c.SourceKey,
		Name:      c.Title,
		Album:     model.Album{Name: c.Album},
		Duration:  c.DurationMS,
		Candidates: []customsource.Candidate{
			{SourceID: c.SourceID, Key: c.SourceKey},
		},
	}
	for _, a := range c.Artists {
		t.Artists = append(t.Artists, model.Artist{Name: a})
	}
	return t
}

func transactPlaylistImport(tx *sql.Tx, cmd *playlistImportCommand) ([]model.Playlist, error) {
	if cmd == nil {
		return nil, errors.New("missing playlist import command")
	}
	switch cmd.Op {
	case "create":
		return playlistImportCreateTx(tx, cmd)
	case "match":
		if err := playlistImportApplyMatchesTx(tx, cmd.Playlist, cmd.Matches); err != nil {
			return nil, err
		}
		return playlistImportReloadTx(tx, cmd)
	case "choose":
		if err := playlistImportChooseTx(tx, cmd); err != nil {
			return nil, err
		}
		return playlistImportReloadTx(tx, cmd)
	case "lock":
		if _, err := tx.Exec("UPDATE playlist_import_entries SET locked=? WHERE playlist=? AND pos=?",
			playlistImportBoolInt(cmd.Locked), cmd.Playlist, cmd.Pos); err != nil {
			return nil, err
		}
		return playlistImportReloadTx(tx, cmd)
	case "reimport":
		return playlistImportReimportTx(tx, cmd)
	case "read":
		out, err := playlistImportReadbackOf(tx, cmd.Playlist)
		if err != nil {
			return nil, err
		}
		out.Token = cmd.Token
		cmd.Out = out
		return nil, nil
	}
	return nil, errors.New("unknown playlist import operation")
}

func playlistImportBoolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func playlistImportReloadTx(tx *sql.Tx, cmd *playlistImportCommand) ([]model.Playlist, error) {
	out, err := playlistImportReadbackOf(tx, cmd.Playlist)
	if err != nil {
		return nil, err
	}
	out.Token = cmd.Token
	cmd.Out = out
	return libraryRows(tx, cmd.Playlist)
}

func playlistImportCreateTx(tx *sql.Tx, cmd *playlistImportCommand) ([]model.Playlist, error) {
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		name = "导入的歌单"
	}
	r, err := tx.Exec("INSERT INTO playlists(name) VALUES(?)", name)
	if err != nil {
		return nil, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO playlist_import(playlist,kind,platform,origin_id,imported_at) VALUES(?,?,?,?,?)`,
		id, cmd.Kind, cmd.Platform, cmd.OriginID, time.Now().Unix()); err != nil {
		return nil, err
	}
	for i, e := range cmd.Entries {
		pos := i + 1
		tr := playlistImportPlaceholder(e)
		raw, err := json.Marshal(persistentTrack(tr))
		if err != nil {
			return nil, err
		}
		res, err := tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,1)", id, historyKey(&tr), raw)
		if err != nil {
			return nil, err
		}
		seq, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		artists, _ := json.Marshal(e.Artists)
		if _, err := tx.Exec(`INSERT INTO playlist_import_entries
			(playlist,pos,entry_seq,title,artists,album,duration_ms,source_id,source_key,status,locked,playable)
			VALUES(?,?,?,?,?,?,?,?,?,?,0,0)`,
			id, pos, seq, e.Title, string(artists), e.Album, e.DurationMS, e.SourceID, e.SourceKey, playlistImportUnmatched); err != nil {
			return nil, err
		}
	}
	// 新建导入歌单：修订号 1 + 当前内容哈希。
	if err := playlistImportBumpSyncRevTx(tx, id); err != nil {
		return nil, err
	}
	out, err := playlistImportReadbackOf(tx, id)
	if err != nil {
		return nil, err
	}
	out.Kind, out.Platform, out.OriginID = cmd.Kind, cmd.Platform, cmd.OriginID
	out.Token = cmd.Token
	cmd.Playlist = id
	cmd.Out = out
	return libraryRows(tx, id)
}

func playlistImportApplyMatchesTx(tx *sql.Tx, playlist int64, updates []playlistImportMatchUpdate) error {
	if err := playlistImportRelinkTx(tx, playlist, false); err != nil {
		return err
	}
	for _, u := range updates {
		var locked, manual int
		var seq int64
		if err := tx.QueryRow("SELECT locked, manual, entry_seq FROM playlist_import_entries WHERE playlist=? AND pos=?",
			playlist, u.Pos).Scan(&locked, &manual, &seq); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return err
		}
		if locked != 0 || manual != 0 || seq == 0 {
			continue // 锁定、人工改选过或已移出歌单的条目不被自动匹配结果覆盖
		}
		if _, err := tx.Exec(`UPDATE playlist_import_entries SET status=?, chosen_source_id=?, chosen_source_key=?, playable=?
			WHERE playlist=? AND pos=?`, u.Status, u.ChosenSourceID, u.ChosenSourceKey, playlistImportBoolInt(u.Playable), playlist, u.Pos); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM playlist_import_candidates WHERE playlist=? AND pos=?", playlist, u.Pos); err != nil {
			return err
		}
		for i, c := range u.Candidates {
			artists, _ := json.Marshal(c.Artists)
			if _, err := tx.Exec(`INSERT INTO playlist_import_candidates
				(playlist,pos,idx,source_id,source_key,title,artists,album,duration_ms,playable,score)
				VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
				playlist, u.Pos, i, c.SourceID, c.SourceKey, c.Title, string(artists), c.Album, c.DurationMS, playlistImportBoolInt(c.Playable), c.Score); err != nil {
				return err
			}
		}
		if u.Status == playlistImportMatched && u.ChosenSourceKey != "" {
			t := playlistImportCandidateTrack(playlistImportCandidate{
				SourceID: u.ChosenSourceID, SourceKey: u.ChosenSourceKey,
				Title: candidateTitle(u), Artists: candidateArtists(u),
				Album: candidateAlbum(u), DurationMS: candidateDuration(u),
			})
			if err := playlistImportSetTrackTx(tx, playlist, u.Pos, t); err != nil {
				return err
			}
		} else {
			// 从命中变成未匹配/待确认/查询失败：实际播放记录必须回到导入
			// 时的原始身份（占位曲），不能把上一次选中的曲目留在歌单里。
			if err := playlistImportResetTrackTx(tx, playlist, u.Pos); err != nil {
				return err
			}
		}
	}
	return nil
}

// playlistImportResetTrackTx 把一条导入条目在 entries 里的曲目还原成它的
// 原始身份（未匹配的占位曲）：标题/歌手/专辑/时长/原平台键都来自导入行。
func playlistImportResetTrackTx(tx *sql.Tx, playlist int64, pos int) error {
	var title, artistsJSON, album, sourceID, sourceKey string
	var dur int64
	err := tx.QueryRow(`SELECT title,artists,album,duration_ms,source_id,source_key
		FROM playlist_import_entries WHERE playlist=? AND pos=?`, playlist, pos).
		Scan(&title, &artistsJSON, &album, &dur, &sourceID, &sourceKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var artists []string
	if artistsJSON != "" {
		_ = json.Unmarshal([]byte(artistsJSON), &artists)
	}
	tr := playlistImportPlaceholder(playlistimport.Entry{
		Pos: pos, Title: title, Artists: artists, Album: album, DurationMS: dur,
		SourceID: sourceID, SourceKey: sourceKey,
	})
	return playlistImportSetTrackTx(tx, playlist, pos, tr)
}

func candidateTitle(u playlistImportMatchUpdate) string {
	for _, c := range u.Candidates {
		if c.SourceID == u.ChosenSourceID && c.SourceKey == u.ChosenSourceKey {
			return c.Title
		}
	}
	return ""
}
func candidateArtists(u playlistImportMatchUpdate) []string {
	for _, c := range u.Candidates {
		if c.SourceID == u.ChosenSourceID && c.SourceKey == u.ChosenSourceKey {
			return c.Artists
		}
	}
	return nil
}
func candidateAlbum(u playlistImportMatchUpdate) string {
	for _, c := range u.Candidates {
		if c.SourceID == u.ChosenSourceID && c.SourceKey == u.ChosenSourceKey {
			return c.Album
		}
	}
	return ""
}
func candidateDuration(u playlistImportMatchUpdate) int64 {
	for _, c := range u.Candidates {
		if c.SourceID == u.ChosenSourceID && c.SourceKey == u.ChosenSourceKey {
			return c.DurationMS
		}
	}
	return 0
}

// playlistImportSetTrackTx 改写一条导入条目在歌单里的曲目。调用前必须先用
// playlistImportRelinkTx 核对过关联；条目不在歌单里时返回错误，不写任何行。
func playlistImportSetTrackTx(tx *sql.Tx, playlist int64, pos int, t model.Track) error {
	var seq int64
	if err := tx.QueryRow("SELECT entry_seq FROM playlist_import_entries WHERE playlist=? AND pos=?", playlist, pos).Scan(&seq); err != nil {
		return err
	}
	raw, err := json.Marshal(persistentTrack(t))
	if err != nil {
		return err
	}
	res, err := tx.Exec("UPDATE entries SET track_key=?, track=? WHERE seq=? AND playlist=? AND imported=1", historyKey(&t), raw, seq, playlist)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errPlaylistImportRowGone
	}
	return nil
}

func playlistImportChooseTx(tx *sql.Tx, cmd *playlistImportCommand) error {
	if err := playlistImportRelinkTx(tx, cmd.Playlist, false); err != nil {
		return err
	}
	// 从候选表读该 pos 的候选，验证后才写。
	var title, artists, album string
	var dur, playable, score int64
	err := tx.QueryRow(`SELECT title,artists,album,duration_ms,playable,score FROM playlist_import_candidates
		WHERE playlist=? AND pos=? AND source_id=? AND source_key=?`, cmd.Playlist, cmd.Pos, cmd.SourceID, cmd.SourceKey).
		Scan(&title, &artists, &album, &dur, &playable, &score)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("候选不存在")
	}
	if err != nil {
		return err
	}
	var arts []string
	_ = json.Unmarshal([]byte(artists), &arts)
	c := playlistImportCandidate{SourceID: cmd.SourceID, SourceKey: cmd.SourceKey, Title: title, Artists: arts,
		Album: album, DurationMS: dur, Playable: playable != 0, Score: int(score)}
	if _, err := tx.Exec(`UPDATE playlist_import_entries SET status=?, chosen_source_id=?, chosen_source_key=?, playable=?, manual=1
		WHERE playlist=? AND pos=?`, playlistImportMatched, cmd.SourceID, cmd.SourceKey, playlistImportBoolInt(c.Playable), cmd.Playlist, cmd.Pos); err != nil {
		return err
	}
	return playlistImportSetTrackTx(tx, cmd.Playlist, cmd.Pos, playlistImportCandidateTrack(c))
}

// playlistImportReimportTx 按新预览重写一张导入歌单的条目。旧行与新条目
// 用 playlistImportAlign 一一对齐（原标识/录音身份 + 出现顺序，重复项不
// 折叠）；对齐上的旧行保留状态、锁定、人工选择与候选；没出现在新列表里
// 但被锁定/人工选过的旧行保留在末尾；其余旧行删除。用户手动加的歌不在
// 导入条目里，原样保留在最后；用户移除过的条目不会被加回来。重导是本地
// 内容修改：写完把该歌单的 sync_rev +1 并更新内容哈希。
func playlistImportReimportTx(tx *sql.Tx, cmd *playlistImportCommand) ([]model.Playlist, error) {
	old, err := readPlaylistImportRows(tx, cmd.Playlist)
	if err != nil {
		return nil, err
	}
	oldCands, err := readPlaylistImportCandidates(tx, cmd.Playlist)
	if err != nil {
		return nil, err
	}
	stored, err := readPlaylistImportStoredTx(tx, cmd.Playlist)
	if err != nil {
		return nil, err
	}
	pool := newPlaylistImportPool(stored)
	at := pool.linkRows(old)
	align := playlistImportAlignLive(old, func(i int) bool { return at[i] >= 0 }, cmd.Entries)
	var rows []playlistImportRow
	var cands [][]playlistImportCandidate
	var items []playlistImportItem
	keep := func(r playlistImportRow, from int, j int) {
		rows = append(rows, r)
		var cs []playlistImportCandidate
		if from >= 0 {
			cs = oldCands[old[from].Pos]
		}
		cands = append(cands, cs)
		if j >= 0 {
			items = append(items, playlistImportItem{key: stored[j].key, raw: stored[j].raw, row: len(rows) - 1})
		}
	}
	usedOld := make([]bool, len(old))
	for i, e := range cmd.Entries {
		if from := align[i]; from >= 0 {
			usedOld[from] = true
			r := playlistImportRowFor(e, &old[from])
			j := at[from]
			if j < 0 || r.trackKey() == stored[j].key {
				keep(r, from, j)
				continue
			}
			keep(r, from, -1) // 原始身份变了的占位曲，下面换成新占位曲
		} else {
			r := playlistImportRowFor(e, nil)
			j := pool.takeKey(r.trackKey())
			if j < 0 {
				if j = pool.takeSong(e); j >= 0 {
					// 用户先手动加过的同一首：认领它，并按人工选择保护。
					r.adopt(stored[j].track())
					r.Manual = true
				}
			}
			keep(r, -1, j)
			if j >= 0 {
				continue
			}
		}
		it, err := playlistImportTrackItem(playlistImportPlaceholder(e), len(rows)-1)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	// 旧行没在新列表里：锁过或人工选过的保留在末尾，其余删除。
	for i, r := range old {
		if !usedOld[i] && (r.Locked || r.Manual) && at[i] >= 0 {
			keep(r, i, at[i])
		}
	}
	// 占位曲来自导入：新列表里有同名同歌手的条目时，旧占位曲（例如时长变了，
	// 或另一台设备冲突的清单带来的）由它代替，不当作手动加的歌。
	listed := make(map[string]bool, len(cmd.Entries))
	songName := func(title string, artists []string) string {
		return playlistimport.Fold(title) + "\x00" + strings.Join(foldStrings(artists), "\x00")
	}
	for _, e := range cmd.Entries {
		listed[songName(e.Title, e.Artists)] = true
	}
	for j := range stored {
		if pool.used[j] {
			continue
		}
		if t := stored[j].track(); t.SourceID == playlistImportSourceID {
			var artists []string
			for _, a := range t.Artists {
				// 云端只传合并后的歌手文本。
				artists = append(artists, strings.Split(a.Name, ", ")...)
			}
			if listed[songName(t.Name, artists)] {
				continue
			}
		}
		items = append(items, playlistImportItem{key: stored[j].key, raw: stored[j].raw, row: -1})
	}
	if err := playlistImportWriteTx(tx, cmd.Playlist, items, rows, cands); err != nil {
		return nil, err
	}
	if err := playlistImportBumpSyncRevTx(tx, cmd.Playlist); err != nil {
		return nil, err
	}
	return playlistImportReloadTx(tx, cmd)
}

func playlistImportFindCandidate(cands []playlistImportCandidate, sourceID, sourceKey string) (playlistImportCandidate, bool) {
	for _, c := range cands {
		if c.SourceID == sourceID && c.SourceKey == sourceKey {
			return c, true
		}
	}
	return playlistImportCandidate{}, false
}

func foldStrings(ns []string) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = playlistimport.Fold(n)
	}
	return out
}

// playlistImportSyncOrder is the imported playlist after a sync: local without
// the rows gone on another device, where a song matched there takes the place
// of the row it was matched for.
func playlistImportSyncOrder(local []model.Track, gone []bool, merged []model.Track, ordered func(model.Track) bool) ([]model.Track, []int) {
	known := make(map[string]bool, len(local))
	for i := range local {
		known[historyKey(&local[i])] = true
	}
	byName := map[string][]model.Track{}
	for _, t := range merged {
		if t.SourceID != playlistImportSourceID && !known[historyKey(&t)] {
			name := playlistimport.Fold(t.Name)
			byName[name] = append(byName[name], t)
		}
	}
	kept := make([]model.Track, 0, len(local))
	from := make([]int, 0, len(local)) // the local row each kept one is
	for i, t := range local {
		if !gone[i] {
			kept, from = append(kept, t), append(from, i)
			continue
		}
		if name := playlistimport.Fold(t.Name); len(byName[name]) > 0 {
			kept, from = append(kept, byName[name][0]), append(from, -1)
			byName[name] = byName[name][1:]
		}
	}
	rows := playlistImportSyncRows(kept, merged, ordered)
	at := make([]int, len(rows))
	for i, r := range rows {
		at[i] = -1
		if r >= 0 {
			at[i] = from[r]
		}
	}
	return playlistImportSyncPick(rows, kept, merged), at
}

// playlistImportSyncFinal keeps an imported playlist's local order whole when
// a cloud sync rewrites its entries: the cloud song list has no way to carry
// the same key twice (OrderUpdate rejects a duplicate), so the local list,
// duplicates included, stays the base and only cloud-only songs are appended.
// When another device reordered the list, the cloud order wins for the songs
// that order names; every other local row, duplicates included, follows the
// song it stood behind.
func playlistImportSyncFinal(local, merged []model.Track, ordered func(model.Track) bool) []model.Track {
	return playlistImportSyncPick(playlistImportSyncRows(local, merged, ordered), local, merged)
}

// playlistImportSyncPick lists the rows playlistImportSyncRows names.
func playlistImportSyncPick(rows []int, local, merged []model.Track) []model.Track {
	out := make([]model.Track, len(rows))
	for i, r := range rows {
		if r >= 0 {
			out[i] = local[r]
		} else {
			out[i] = merged[-1-r]
		}
	}
	return out
}

// playlistImportSyncRows is the order of playlistImportSyncFinal: row i of
// local as i, and row i of merged, for a song local does not have, as -1-i.
// merged has each song once, from whichever local copy: a song local does
// have is its own row there, with that copy's lyrics and source.
func playlistImportSyncRows(local, merged []model.Track, ordered func(model.Track) bool) []int {
	seen := make(map[string]bool, len(local)+len(merged))
	out := make([]int, 0, len(local)+len(merged))
	if ordered != nil {
		inCloud := make(map[string]bool, len(merged))
		for i := range merged {
			inCloud[historyKey(&merged[i])] = true
		}
		anchor := ""
		first := map[string]int{}
		behind := map[string][]int{}
		for i, t := range local {
			k := historyKey(&t)
			if inCloud[k] && !seen[k] && ordered(t) {
				seen[k] = true
				anchor, first[k] = k, i
				continue
			}
			behind[anchor] = append(behind[anchor], i)
		}
		placed := map[string]bool{}
		for _, rows := range behind {
			for _, i := range rows {
				if k := historyKey(&local[i]); !seen[k] {
					placed[k] = true
				}
			}
		}
		out = append(out, behind[""]...)
		for i := range merged {
			k := historyKey(&merged[i])
			if placed[k] {
				continue
			}
			row, ok := first[k]
			if !ok {
				row = -1 - i
			}
			out = append(append(out, row), behind[k]...)
		}
		return out
	}
	for i, t := range local {
		out = append(out, i)
		seen[historyKey(&t)] = true
	}
	for i, t := range merged {
		if k := historyKey(&t); !seen[k] {
			seen[k] = true
			out = append(out, -1-i)
		}
	}
	return out
}
