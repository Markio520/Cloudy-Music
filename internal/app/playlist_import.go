package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// playlistImportState 是“导入歌单…”对话框的状态机：0 输入 → 1 预览 → 2 状态。
// 也保存确认后的条目状态（四类计数、候选、锁定/人工选择）。
type playlistImportState struct {
	open bool
	step int // 0 输入，1 预览，2 已确认（状态页）
	text string
	path string
	name string
	auto bool

	preview    playlistimport.Preview
	previewErr string
	notice     string
	platform   string
	originID   string

	playlistID int64
	rows       []playlistImportRow
	candidates map[int][]playlistImportCandidate
	// reimport 非 0 时，这次预览是在重导这张已导入的歌单：确认前先显示差异。
	reimport int64

	gen      int
	cloudGen int
	cancel   context.CancelFunc
	matching bool

	// search 是测试注入的搜索；默认走 a.pl.CustomSources（只含启用的来源）。
	search      func(context.Context, string) ([]customsource.Track, error)
	searchCalls int

	diff *playlistImportDiff
}

// playlistImportStats 是状态页的计数：四类状态分列，候选命中与实际可播
// （model.Track.Playable()）也分列。
type playlistImportStats struct {
	Matched, Pending, Unmatched, QueryFailed int
	CandidateHits, Playable                  int
}

func playlistImportStatsOf(rows []playlistImportRow, candidates map[int][]playlistImportCandidate) playlistImportStats {
	var s playlistImportStats
	for _, r := range rows {
		switch r.Status {
		case playlistImportMatched:
			s.Matched++
		case playlistImportPending:
			s.Pending++
		case playlistImportQueryFailed:
			s.QueryFailed++
		default:
			s.Unmatched++
		}
		if len(candidates[r.Pos]) > 0 {
			s.CandidateHits++
		}
		if r.Playable && r.Status == playlistImportMatched {
			s.Playable++
		}
	}
	return s
}

// playlistImportUnresolved 返回“未解决”的位置：待确认、未匹配、查询失败，
// 且没有锁定（锁定后重试不覆盖）。
func playlistImportUnresolved(rows []playlistImportRow) []int {
	var out []int
	for _, r := range rows {
		if r.Locked || r.Manual {
			continue
		}
		if r.Status != playlistImportMatched {
			out = append(out, r.Pos)
		}
	}
	return out
}

// playlistImportRematchable 返回重新匹配可以动的位置：没有被锁定、没有人工
// 选择的全部条目（重新匹配把匹配过的也重新算）。
func playlistImportRematchable(rows []playlistImportRow) []int {
	var out []int
	for _, r := range rows {
		if r.Locked || r.Manual {
			continue
		}
		out = append(out, r.Pos)
	}
	return out
}

func (a *app) playlistImportInvalidate() {
	s := &a.playlistImport
	s.gen++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.matching = false
}

// openPlaylistImport 打开导入对话框（输入步）。
func (a *app) openPlaylistImport() {
	s := &a.playlistImport
	gen := s.gen + 1
	search := s.search
	*s = playlistImportState{open: true, step: 0, auto: true, gen: gen, search: search}
}

// playlistImportReadFile 读用户选择的 CSV/M3U8 文件；超过 8MiB 不读。
func playlistImportReadFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("这是一个文件夹")
	}
	if info.Size() > 8<<20 {
		return "", errors.New("文件太大（最多 8MB）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// playlistImportPrepare 从文本框或所选文件解析预览；成功进入第 1 步。
// 确认之前没有任何写库。
func (a *app) playlistImportPrepare() bool {
	s := &a.playlistImport
	s.previewErr = ""
	input := s.text
	if strings.TrimSpace(input) == "" && strings.TrimSpace(s.path) != "" {
		data, err := playlistImportReadFile(s.path)
		if err != nil {
			s.previewErr = "无法读取所选文件：" + err.Error()
			return false
		}
		input = data
	}
	if strings.TrimSpace(input) == "" {
		s.previewErr = "请粘贴分享文本或链接，或选择一个 CSV / M3U8 文件"
		return false
	}
	p, err := playlistimport.Parse(input)
	if err != nil {
		s.previewErr = "无法解析：" + err.Error()
		return false
	}
	if p.Count() == 0 && len(p.Links) > 0 {
		return a.playlistImportPrepareLink(input, p)
	}
	if p.Name == "" && s.name != "" {
		p.Name = s.name
	}
	if p.Name == "" && s.path != "" {
		p.Name = strings.TrimSuffix(filepath.Base(s.path), filepath.Ext(s.path))
	}
	if p.Name == "" {
		p.Name = "导入的歌单"
	}
	s.preview = p
	s.step = 1
	return true
}

// playlistImportPrepareLink 用本机桥接的 /playlist/detect + /playlist/read
// 把链接读成预览。桥接不可用时给出可读提示。
func (a *app) playlistImportPrepareLink(text string, base playlistimport.Preview) bool {
	s := &a.playlistImport
	ctx := context.Background()
	d, err := a.playlistImportBridgeDetect(ctx, text)
	if err != nil {
		s.previewErr = err.Error()
		return false
	}
	links := d.Links
	if len(links) == 0 && d.URL != "" {
		links = []bridgePlaylistLink{{Platform: d.Platform, ID: d.PlaylistID, URL: d.URL}}
	}
	if len(links) == 0 {
		s.previewErr = "没有识别到可读取的歌单链接；可用 CSV/M3U8 文件导入。"
		return false
	}
	bl := links[0]
	link := playlistimport.Link{URL: bl.URL, Platform: bl.Platform, ID: bl.ID, Kind: bl.Kind}
	p, err := a.playlistImportBridgeRead(ctx, link)
	if err != nil {
		s.previewErr = err.Error()
		return false
	}
	if p.Name == "" {
		p.Name = s.name
	}
	if p.Name == "" {
		p.Name = "导入的歌单"
	}
	if p.Platform == "" {
		p.Platform = bl.Platform
	}
	s.platform = p.Platform
	s.originID = bl.ID
	s.preview = p
	s.step = 1
	return true
}

// playlistImportConfirm 把预览的条目写成一个新歌单（单写者事务）。
// 确认前调用只是离开对话框，什么也不写。
func (a *app) playlistImportConfirm() {
	s := &a.playlistImport
	if s.step != 1 || s.playlistID != 0 {
		return
	}
	kind := string(s.preview.Format)
	cmd := &playlistImportCommand{Op: "create", Name: s.preview.Name, Kind: kind,
		Platform: s.platform, OriginID: s.originID, Entries: s.preview.Entries}
	a.changeLibrary(libraryCommand{kind: "playlist_import", importCmd: cmd})
}

// playlistImportAfterConfirm 把确认写回的状态装进状态机（在 applyLibraryWrite 里调）。
func (a *app) playlistImportAfterConfirm(out *playlistImportReadback) {
	s := &a.playlistImport
	s.playlistID = out.Playlist
	s.rows = out.Rows
	s.candidates = out.Candidates
	s.step = 2
	s.notice = ""
}

// playlistImportApplyOutcomes 接收匹配结果：generation 过期就丢弃（切库/切换
// 账号后的迟到响应）。通过单写者事务写库。
func (a *app) playlistImportApplyOutcomes(gen, cloudGen int, outcomes []playlistImportOutcome) bool {
	s := &a.playlistImport
	if gen != s.gen || cloudGen != s.cloudGen || cloudGen != a.privateCloud.gen || s.playlistID == 0 {
		return false
	}
	var updates []playlistImportMatchUpdate
	for _, o := range outcomes {
		if !playlistImportOutcomeApplies(s.rows, o.Pos) {
			continue
		}
		updates = append(updates, playlistImportMatchUpdate{
			Pos: o.Pos, Status: o.Status, Candidates: o.Candidates,
			ChosenSourceID: o.ChosenSourceID, ChosenSourceKey: o.ChosenSourceKey, Playable: o.Playable,
		})
	}
	if len(updates) == 0 {
		return true
	}
	a.changeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "match", Playlist: s.playlistID, Matches: updates,
	}})
	// 内存中的状态也立刻更新，界面不用等事务回来。
	for i := range s.rows {
		for _, u := range updates {
			if s.rows[i].Pos == u.Pos && !s.rows[i].Locked && !s.rows[i].Manual {
				s.rows[i].Status = u.Status
				s.rows[i].ChosenSourceID, s.rows[i].ChosenSourceKey = u.ChosenSourceID, u.ChosenSourceKey
				s.rows[i].Playable = u.Playable
				s.candidates[u.Pos] = u.Candidates
			}
		}
	}
	return true
}

func playlistImportOutcomeApplies(rows []playlistImportRow, pos int) bool {
	for _, r := range rows {
		if r.Pos == pos {
			return !r.Locked && !r.Manual
		}
	}
	return false
}

// playlistImportBeginMatch 对给定位置跑一次匹配。同步（测试直接调用）。
func (a *app) playlistImportBeginMatch(positions []int) []playlistImportOutcome {
	s := &a.playlistImport
	if s.playlistID == 0 || len(positions) == 0 {
		return nil
	}
	if !a.playlistImportHasSources() {
		s.notice = "没有已启用的可搜索音源，歌单已保存，可稍后重新匹配"
		return nil
	}
	s.cloudGen = a.privateCloud.gen
	s.matching = true
	defer func() { s.matching = false }()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	defer cancel()
	gen, cloudGen := s.gen, s.cloudGen
	out := a.playlistImportMatchOutcomes(ctx, s.playlistID, s.rows, positions)
	a.playlistImportApplyOutcomes(gen, cloudGen, out)
	return out
}

// playlistImportLoad 载入一张已导入歌单的持久化状态（重启后也能看到四类
// 计数与候选）。
func (a *app) playlistImportLoad(playlist int64) {
	s := &a.playlistImport
	s.playlistID = playlist
	a.changeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "read", Playlist: playlist,
	}})
}

// playlistImportStartMatch 把一次匹配放到后台（界面不卡在几千条搜索上）。
// 先取当时的 rows 快照与 generation；结果经 a.post 回主线程，generation 变
// 了（切库、切换账号、重新打开）就丢弃。取消走同一份 s.cancel。
func (a *app) playlistImportStartMatch(positions []int) {
	s := &a.playlistImport
	if s.playlistID == 0 || len(positions) == 0 || s.matching {
		return
	}
	if !a.playlistImportHasSources() {
		s.notice = "没有已启用的可搜索音源，歌单已保存，可稍后重新匹配"
		return
	}
	gen := s.gen
	cloudGen := a.privateCloud.gen
	s.cloudGen = cloudGen
	s.matching = true
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	playlist := s.playlistID
	rows := append([]playlistImportRow(nil), s.rows...)
	go func() {
		out := a.playlistImportMatchOutcomes(ctx, playlist, rows, positions)
		a.post(func() {
			if gen != s.gen {
				return
			}
			s.matching = false
			a.playlistImportApplyOutcomes(gen, cloudGen, out)
		})
	}()
}

// playlistImportStartRetryUnresolved / playlistImportStartRematch 是界面按钮
// 用的后台版本：只算该算的那一部分。
func (a *app) playlistImportStartRetryUnresolved() {
	s := &a.playlistImport
	pos := playlistImportUnresolved(s.rows)
	if len(pos) == 0 {
		s.notice = "没有未解决的条目"
		return
	}
	a.playlistImportStartMatch(pos)
}

func (a *app) playlistImportStartRematch() {
	a.playlistImportStartMatch(playlistImportRematchable(a.playlistImport.rows))
}

// playlistImportChoose 人工改选一条候选作为该位置的结果。
func (a *app) playlistImportChoose(pos int, sourceID, sourceKey string) {
	s := &a.playlistImport
	if s.playlistID == 0 {
		return
	}
	a.changeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "choose", Playlist: s.playlistID, Pos: pos, SourceID: sourceID, SourceKey: sourceKey,
	}})
}

// playlistImportSetLocked 锁定/解锁一条：锁定后重试、重新匹配都不覆盖。
func (a *app) playlistImportSetLocked(pos int, locked bool) {
	s := &a.playlistImport
	if s.playlistID == 0 {
		return
	}
	for i := range s.rows {
		if s.rows[i].Pos == pos {
			s.rows[i].Locked = locked
		}
	}
	a.changeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "lock", Playlist: s.playlistID, Pos: pos, Locked: locked,
	}})
}

// playlistImportCancelMatch 取消在途匹配；已导入的条目原样保留。
func (a *app) playlistImportCancelMatch() {
	s := &a.playlistImport
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.matching = false
	s.notice = "已取消匹配，已导入的条目保留"
}

// playlistImportDiff 是重导同一歌单时的差异。
type playlistImportDiff struct {
	Added   []playlistimport.Entry
	Removed []playlistImportRow
	Changed []playlistImportChange
	Kept    int
}

type playlistImportChange struct {
	Pos    int
	Before playlistImportRow
	After  playlistimport.Entry
	Fields []string
}

func playlistImportEntryKey(title string, artists []string) string {
	return playlistimport.Fold(title) + "\x00" + strings.Join(foldStrings(artists), "\x00")
}

// playlistImportDiffOf 比较旧导入条目与新预览：新增 / 删除 / 变化。
func playlistImportDiffOf(rows []playlistImportRow, next []playlistimport.Entry) playlistImportDiff {
	oldByKey := map[string]playlistImportRow{}
	for _, r := range rows {
		oldByKey[playlistImportEntryKey(r.Title, r.Artists)] = r
	}
	used := map[string]bool{}
	var d playlistImportDiff
	for _, e := range next {
		k := playlistImportEntryKey(e.Title, e.Artists)
		r, ok := oldByKey[k]
		if !ok {
			d.Added = append(d.Added, e)
			continue
		}
		used[k] = true
		var fields []string
		if r.Title != e.Title {
			fields = append(fields, "title")
		}
		if strings.Join(r.Artists, "\x00") != strings.Join(e.Artists, "\x00") {
			fields = append(fields, "artists")
		}
		if r.Album != e.Album {
			fields = append(fields, "album")
		}
		if r.DurationMS != e.DurationMS {
			fields = append(fields, "duration")
		}
		if len(fields) > 0 {
			d.Changed = append(d.Changed, playlistImportChange{Pos: r.Pos, Before: r, After: e, Fields: fields})
		} else {
			d.Kept++
		}
	}
	for _, r := range rows {
		if !used[playlistImportEntryKey(r.Title, r.Artists)] {
			d.Removed = append(d.Removed, r)
		}
	}
	return d
}

// playlistImportReimport 按新预览重写一张导入歌单（保护锁定与人工选择）。
func (a *app) playlistImportReimport(playlist int64, entries []playlistimport.Entry) {
	a.changeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "reimport", Playlist: playlist, Entries: entries,
	}})
}

// playlistImportStartReimport 从状态页进入重导：回到输入步，但记住要重导的
// 歌单（s.reimport），预览时给它看差异，确认时走 reimport 事务。
func (a *app) playlistImportStartReimport() {
	s := &a.playlistImport
	if s.playlistID == 0 {
		return
	}
	s.reimport = s.playlistID
	s.step = 0
	s.previewErr = ""
	s.text = ""
	s.path = ""
	s.preview = playlistimport.Preview{}
}

// playlistImportReimportConfirm 用预览的条目重导当前歌单（差异已在预览里）。
func (a *app) playlistImportReimportConfirm() {
	s := &a.playlistImport
	if s.reimport == 0 || s.step != 1 || len(s.preview.Entries) == 0 {
		return
	}
	d := playlistImportDiffOf(s.rows, s.preview.Entries)
	s.notice = "已重新导入：新增 " + strconv.Itoa(len(d.Added)) + "，删除 " +
		strconv.Itoa(len(d.Removed)) + "，变化 " + strconv.Itoa(len(d.Changed)) +
		"，保留 " + strconv.Itoa(d.Kept)
	a.playlistImportReimport(s.reimport, s.preview.Entries)
}

// playlistImportRetryUnresolved 只重试未解决项（待确认/未匹配/查询失败），
// 锁定与人工改选过的条目不动。
func (a *app) playlistImportRetryUnresolved() []playlistImportOutcome {
	s := &a.playlistImport
	pos := playlistImportUnresolved(s.rows)
	if len(pos) == 0 {
		s.notice = "没有未解决的条目"
		return nil
	}
	return a.playlistImportBeginMatch(pos)
}

// playlistImportRematch 重新匹配全部未锁定、未人工改选的条目（安装音源包后
// 的补匹配走这里）。
func (a *app) playlistImportRematch() []playlistImportOutcome {
	s := &a.playlistImport
	pos := playlistImportRematchable(s.rows)
	if len(pos) == 0 {
		return nil
	}
	return a.playlistImportBeginMatch(pos)
}
