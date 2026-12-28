package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// 导入条目（playlist_import_entries）与歌单曲目（entries）靠 entry_seq 关联。
// entries.seq 会被复用，所以行号本身不可信：关联成立必须同时满足“同一歌单、
// 是导入歌单的行、歌曲标识就是这个条目应有的那首”。entry_seq=0 表示这个条目
// 当前不在歌单里（用户移除过），重导和同步都不会把它加回来。

var errPlaylistImportRowGone = errors.New("这首歌已不在歌单中，请刷新后重试")

// playlistImportStored 是歌单里实际存着的一行曲目。
type playlistImportStored struct {
	seq int64
	key string
	raw []byte
}

func (e playlistImportStored) track() (t model.Track) {
	_ = json.Unmarshal(e.raw, &t)
	return t
}

func readPlaylistImportStoredTx(tx *sql.Tx, playlist int64) ([]playlistImportStored, error) {
	rows, err := tx.Query("SELECT seq,track_key,track FROM entries WHERE playlist=? ORDER BY seq", playlist)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []playlistImportStored
	for rows.Next() {
		var e playlistImportStored
		var raw sql.RawBytes
		if err := rows.Scan(&e.seq, &e.key, &raw); err != nil {
			return nil, err
		}
		e.raw = append([]byte(nil), raw...)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r playlistImportRow) entry() playlistimport.Entry {
	return playlistimport.Entry{Pos: r.Pos, Title: r.Title, Artists: r.Artists, Album: r.Album,
		DurationMS: r.DurationMS, SourceID: r.SourceID, SourceKey: r.SourceKey}
}

func playlistImportPlaceholderKey(e playlistimport.Entry) string {
	source, key := playlistImportIdentity(e)
	return (&model.Track{SourceID: source, SourceKey: key}).IdentityKey()
}

// trackKey 是这个条目在歌单里应有的歌曲标识：选中的候选，否则是占位曲。
func (r playlistImportRow) trackKey() string {
	if r.ChosenSourceKey != "" {
		return (&model.Track{SourceID: r.ChosenSourceID, SourceKey: r.ChosenSourceKey}).IdentityKey()
	}
	return playlistImportPlaceholderKey(r.entry())
}

// playlistImportSameSong 判断一首真实曲目是不是某个导入条目对应的歌，用于
// 另一台设备匹配过、来源标识已经不同的情况。占位曲只认标识，不走这里。
func playlistImportSameSong(e playlistimport.Entry, t model.Track) (int, bool) {
	if t.SourceID == playlistImportSourceID || t.SourceID == "" || t.SourceKey == "" {
		return 0, false
	}
	c := playlistImportCandidate{SourceID: t.SourceID, SourceKey: t.SourceKey, Title: t.Name, Album: t.Album.Name, DurationMS: t.Duration}
	for _, a := range t.Artists {
		// 云端只传合并后的歌手文本（见 Track.ArtistNames）。
		c.Artists = append(c.Artists, strings.Split(a.Name, ", ")...)
	}
	return playlistImportScore(e, c)
}

// playlistImportPool 按标识或歌名从歌单曲目里认领，每行只认领一次。
type playlistImportPool struct {
	stored []playlistImportStored
	used   []bool
	byKey  map[string][]int
	byName map[string][]int // 首次按歌名找时才解码
}

func newPlaylistImportPool(stored []playlistImportStored) *playlistImportPool {
	p := &playlistImportPool{stored: stored, used: make([]bool, len(stored)), byKey: map[string][]int{}}
	for i := range stored {
		p.byKey[stored[i].key] = append(p.byKey[stored[i].key], i)
	}
	return p
}

func (p *playlistImportPool) takeKey(key string) int {
	for _, i := range p.byKey[key] {
		if !p.used[i] {
			p.used[i] = true
			return i
		}
	}
	return -1
}

func (p *playlistImportPool) takeSong(e playlistimport.Entry) int {
	if p.byName == nil {
		p.byName = map[string][]int{}
		for i := range p.stored {
			if !p.used[i] {
				name := playlistimport.Fold(p.stored[i].track().Name)
				p.byName[name] = append(p.byName[name], i)
			}
		}
	}
	best, bestScore := -1, 0
	for _, i := range p.byName[playlistimport.Fold(e.Title)] {
		if p.used[i] {
			continue
		}
		if score, ok := playlistImportSameSong(e, p.stored[i].track()); ok && score > bestScore {
			best, bestScore = i, score
		}
	}
	if best >= 0 {
		p.used[best] = true
	}
	return best
}

// linkRows 给每个条目找到它在歌单里的那一行，找不到是 -1。行号只在歌曲标识
// 也对得上时才采用，否则按标识重新找。同一首歌有多份时，撤销和同步整张重写
// 会换掉行号但不改先后，所以按原来行号的先后认领，不按导入时的先后。
func (p *playlistImportPool) linkRows(rows []playlistImportRow) []int {
	at := make([]int, len(rows))
	bySeq := make(map[int64]int, len(p.stored))
	for i := range p.stored {
		bySeq[p.stored[i].seq] = i
	}
	order := make([]int, len(rows))
	inList := map[string]int{}
	for i, r := range rows {
		at[i], order[i] = -1, i
		if r.EntrySeq > 0 {
			inList[r.trackKey()]++
		}
	}
	slices.SortStableFunc(order, func(x, y int) int {
		x64, y64 := rows[x].EntrySeq, rows[y].EntrySeq
		if (x64 == 0) != (y64 == 0) {
			return cmp.Compare(y64, x64) // 不在歌单里的最后认领
		}
		return cmp.Compare(x64, y64)
	})
	for _, i := range order {
		// 份数没变就整组按先后对应：换过的行号可能碰巧等于另一份的旧行号。
		key := rows[i].trackKey()
		if n := len(p.byKey[key]); rows[i].EntrySeq > 0 && n > 1 && n == inList[key] {
			at[i] = p.takeKey(key)
		}
	}
	for i, r := range rows {
		if at[i] >= 0 {
			continue
		}
		if j, ok := bySeq[r.EntrySeq]; ok && !p.used[j] && p.stored[j].key == r.trackKey() {
			p.used[j] = true
			at[i] = j
		}
	}
	for _, i := range order {
		if at[i] < 0 {
			at[i] = p.takeKey(rows[i].trackKey())
		}
	}
	return at
}

// adopt 让条目的匹配信息跟随歌单里实际的曲目（由另一台设备匹配，或用户换源）。
func (r *playlistImportRow) adopt(t model.Track) {
	r.Status = playlistImportMatched
	r.ChosenSourceID, r.ChosenSourceKey = t.SourceID, t.SourceKey
	r.Playable = t.Playable()
}

// playlistImportRelinkTx 在歌单曲目变动后重新关联导入条目。find 为 true 时
// （同步后），原先在歌单里的条目若标识已变，再按歌名歌手等信息找一次。
func playlistImportRelinkTx(tx *sql.Tx, playlist int64, find bool) error {
	rows, err := readPlaylistImportRows(tx, playlist)
	if err != nil || len(rows) == 0 {
		return err
	}
	stored, err := readPlaylistImportStoredTx(tx, playlist)
	if err != nil {
		return err
	}
	pool := newPlaylistImportPool(stored)
	at := pool.linkRows(rows)
	for i := range rows {
		r := &rows[i]
		found := false
		if at[i] < 0 && find && r.EntrySeq != 0 {
			at[i] = pool.takeSong(r.entry())
			found = at[i] >= 0
		}
		var seq int64
		if at[i] >= 0 {
			seq = stored[at[i]].seq
		}
		if found {
			r.adopt(stored[at[i]].track())
		} else if seq == r.EntrySeq {
			continue
		}
		if _, err := tx.Exec(`UPDATE playlist_import_entries SET entry_seq=?, status=?, chosen_source_id=?, chosen_source_key=?, playable=?
			WHERE playlist=? AND pos=?`, seq, r.Status, r.ChosenSourceID, r.ChosenSourceKey, playlistImportBoolInt(r.Playable), playlist, r.Pos); err != nil {
			return err
		}
	}
	return nil
}

// playlistImportFollowSyncTx 在同步重写歌单后更新关联。moved 是每行的旧行号到
// 新行号：另一台设备改过顺序时，同一首歌各份的先后会变，只能逐行对应。
func playlistImportFollowSyncTx(tx *sql.Tx, playlist int64, moved map[int64]int64) error {
	rows, err := readPlaylistImportRows(tx, playlist)
	if err != nil {
		return err
	}
	link, err := tx.Prepare("UPDATE playlist_import_entries SET entry_seq=? WHERE playlist=? AND pos=?")
	if err != nil {
		return err
	}
	defer link.Close()
	for _, r := range rows {
		if len(moved) == 0 || r.EntrySeq == 0 {
			continue
		}
		seq, ok := moved[r.EntrySeq]
		if !ok {
			// 原来那行没有了。负数不会碰上别的新行号，下面再按歌名找一次。
			seq = -r.EntrySeq
		}
		if seq == r.EntrySeq {
			continue
		}
		if _, err := link.Exec(seq, playlist, r.Pos); err != nil {
			return err
		}
	}
	return playlistImportRelinkTx(tx, playlist, true)
}

// playlistImportFollowRelinkTx 执行一次全库换源，并让受影响的导入条目跟着
// 指向新来源；换成没有来源标识的本地文件时，条目与那一行解除关联。
func playlistImportFollowRelinkTx(tx *sql.Tx, relink func() error) error {
	type link struct {
		playlist, seq int64
		pos           int
		key           string
	}
	rows, err := tx.Query(`SELECT i.playlist,i.pos,e.seq,e.track_key FROM playlist_import_entries i
		JOIN entries e ON e.seq=i.entry_seq AND e.playlist=i.playlist`)
	if err != nil {
		return err
	}
	var links []link
	for rows.Next() {
		var l link
		if err := rows.Scan(&l.playlist, &l.pos, &l.seq, &l.key); err != nil {
			rows.Close()
			return err
		}
		links = append(links, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if err := relink(); err != nil {
		return err
	}
	touched := map[int64]bool{}
	for _, l := range links {
		var key string
		var raw []byte
		err := tx.QueryRow("SELECT track_key,track FROM entries WHERE seq=?", l.seq).Scan(&key, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			touched[l.playlist] = true
			continue
		}
		if err != nil {
			return err
		}
		if key == l.key {
			continue
		}
		touched[l.playlist] = true
		t := playlistImportStored{raw: raw}.track()
		if t.SourceID == "" || t.SourceKey == "" {
			continue
		}
		var r playlistImportRow
		r.adopt(t)
		if _, err := tx.Exec(`UPDATE playlist_import_entries SET status=?, chosen_source_id=?, chosen_source_key=?, playable=?, manual=1
			WHERE playlist=? AND pos=?`, r.Status, r.ChosenSourceID, r.ChosenSourceKey, playlistImportBoolInt(r.Playable), l.playlist, l.pos); err != nil {
			return err
		}
	}
	for id := range touched {
		if err := playlistImportRelinkTx(tx, id, false); err != nil {
			return err
		}
	}
	return nil
}

// playlistImportItem 是重写歌单时的一行曲目；row 是它对应的导入条目下标，
// -1 表示用户手动加的歌。
type playlistImportItem struct {
	key string
	raw []byte
	row int
}

func playlistImportTrackItem(t model.Track, row int) (playlistImportItem, error) {
	raw, err := json.Marshal(persistentTrack(t))
	return playlistImportItem{key: historyKey(&t), raw: raw, row: row}, err
}

// playlistImportWriteTx 按 items 的顺序重写歌单曲目，并写回条目与候选。
// 没有出现在 items 里的条目记为“不在歌单里”。cands 与 rows 同下标。
func playlistImportWriteTx(tx *sql.Tx, playlist int64, items []playlistImportItem, rows []playlistImportRow, cands [][]playlistImportCandidate) error {
	for _, q := range []string{
		"DELETE FROM entries WHERE playlist=?",
		"DELETE FROM playlist_import_entries WHERE playlist=?",
		"DELETE FROM playlist_import_candidates WHERE playlist=?",
	} {
		if _, err := tx.Exec(q, playlist); err != nil {
			return err
		}
	}
	for i := range rows {
		rows[i].Pos, rows[i].EntrySeq = i+1, 0
	}
	for _, it := range items {
		res, err := tx.Exec("INSERT INTO entries(playlist,track_key,track,imported) VALUES(?,?,?,1)", playlist, it.key, it.raw)
		if err != nil {
			return err
		}
		if it.row >= 0 {
			if rows[it.row].EntrySeq, err = res.LastInsertId(); err != nil {
				return err
			}
		}
	}
	for i, r := range rows {
		artists, _ := json.Marshal(r.Artists)
		if _, err := tx.Exec(`INSERT INTO playlist_import_entries
			(playlist,pos,entry_seq,title,artists,album,duration_ms,source_id,source_key,status,locked,chosen_source_id,chosen_source_key,playable,manual)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, playlist, r.Pos, r.EntrySeq, r.Title, string(artists), r.Album, r.DurationMS,
			r.SourceID, r.SourceKey, r.Status, playlistImportBoolInt(r.Locked), r.ChosenSourceID, r.ChosenSourceKey,
			playlistImportBoolInt(r.Playable), playlistImportBoolInt(r.Manual)); err != nil {
			return err
		}
		for j, c := range cands[i] {
			cArtists, _ := json.Marshal(c.Artists)
			if _, err := tx.Exec(`INSERT INTO playlist_import_candidates
				(playlist,pos,idx,source_id,source_key,title,artists,album,duration_ms,playable,score)
				VALUES(?,?,?,?,?,?,?,?,?,?,?)`, playlist, r.Pos, j, c.SourceID, c.SourceKey, c.Title, string(cArtists),
				c.Album, c.DurationMS, playlistImportBoolInt(c.Playable), c.Score); err != nil {
				return err
			}
		}
	}
	return nil
}

// playlistImportRowFor 用新条目的原始身份，带上对齐旧行的状态、锁定与人工选择。
func playlistImportRowFor(e playlistimport.Entry, old *playlistImportRow) playlistImportRow {
	r := playlistImportRow{Status: playlistImportUnmatched}
	if old != nil {
		r = *old
	}
	r.Title, r.Artists, r.Album, r.DurationMS = e.Title, e.Artists, e.Album, e.DurationMS
	r.SourceID, r.SourceKey = e.SourceID, e.SourceKey
	return r
}

// playlistImportAlignLive 与 playlistImportAlign 相同，但优先对齐还在歌单里的
// 旧行：重复条目中移除过一份时，剩下的那份不会被当成已移除。
func playlistImportAlignLive(rows []playlistImportRow, live func(int) bool, entries []playlistimport.Entry) []int {
	order := make([]int, 0, len(rows))
	for _, want := range []bool{true, false} {
		for i := range rows {
			if live(i) == want {
				order = append(order, i)
			}
		}
	}
	sorted := make([]playlistImportRow, len(rows))
	for i, j := range order {
		sorted[i] = rows[j]
	}
	at := playlistImportAlign(sorted, entries)
	for i, j := range at {
		if j >= 0 {
			at[i] = order[j]
		}
	}
	return at
}
