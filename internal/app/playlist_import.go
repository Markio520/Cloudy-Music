package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
)

// playlistImportPageSize 是预览/状态页每页显示的条目数；其余用翻页到达。
const playlistImportPageSize = 20

// playlistImportState 是“导入歌单…”对话框的状态机：0 输入 → 1 预览 → 2 状态。
// 也保存确认后的条目状态（四类计数、候选、锁定/人工选择）。
type playlistImportState struct {
	open    bool
	wasOpen bool
	step    int // 0 输入，1 预览，2 已确认（状态页）
	text    string
	path    string
	name    string
	auto    bool

	preview     playlistimport.Preview
	previewErr  string
	notice      string
	syncNotice  string
	platform    string
	originID    string
	previewPage int

	playlistID int64
	rows       []playlistImportRow
	removed    []playlistImportRow // 已从歌单移除的导入条目，重导时不恢复
	candidates map[int][]playlistImportCandidate
	page       int
	// reimport 非 0 时，这次预览是在重导这张已导入的歌单：确认前先显示差异。
	reimport int64

	gen        int
	cloudGen   int
	cancel     context.CancelFunc
	matching   bool
	matchDone  int
	matchTotal int

	// 写库防重与回调绑定：confirming 期间再次点确认无效；writeToken 把写回
	// 绑定到这一次确认（旧回调不会改新状态）。loadToken 同理用于读回。
	confirming     bool
	writeToken     int
	writeOp        string
	autoAfterWrite bool
	loadToken      int

	// 预览准备（读文件 / 桥接读取）可以取消、在后台跑。
	preparing  bool
	prepCancel context.CancelFunc
	prepGen    int

	// search 是测试注入的搜索；默认走 a.pl.CustomSources（只含启用的来源）。
	search      func(context.Context, string) ([]customsource.Track, error)
	searchCalls int
	// deliver 把后台结果送回主线程；nil 时真实窗口走 a.post，无窗口的
	// 测试环境直接同步执行（便于确定性断言）。
	deliver func(func())

	diff *playlistImportDiff
}

// playlistImportStats 是状态页的计数：四类状态分列；候选命中、目录可播
// （仅目录权限字段，未验证）与实际经过解析/音频验证的可播分开。
type playlistImportStats struct {
	Matched, Pending, Unmatched, QueryFailed int
	CandidateHits, Playable, Verified        int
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
		if r.Verified && r.Status == playlistImportMatched {
			s.Verified++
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

// playlistImportInvalidateMatch 作废在途匹配：代次 +1 并取消 context。
// 之后任何旧回调的 playlistImportApplyOutcomes 都会因代次不符被丢弃。
func (a *app) playlistImportInvalidateMatch() {
	s := &a.playlistImport
	s.gen++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.matching = false
	s.matchDone = 0
	s.matchTotal = 0
}

// playlistImportInvalidate 是切库/切换账号时对整个导入状态的作废。
func (a *app) playlistImportInvalidate() {
	a.playlistImportInvalidateMatch()
	a.playlistImportCancelPrepare()
	s := &a.playlistImport
	s.open = false
	s.confirming = false
}

func (a *app) playlistImportCancelPrepare() {
	s := &a.playlistImport
	s.prepGen++
	if s.prepCancel != nil {
		s.prepCancel()
		s.prepCancel = nil
	}
	s.preparing = false
}

// playlistImportDeliver 把后台完成的结果送回主线程。
func (a *app) playlistImportDeliver(fn func()) {
	s := &a.playlistImport
	if s.deliver != nil {
		s.deliver(fn)
		return
	}
	if a.win == nil {
		fn()
		return
	}
	a.post(fn)
}

// playlistImportClose 关闭对话框：取消在途的预览准备与匹配，旧回调作废。
func (a *app) playlistImportClose() {
	s := &a.playlistImport
	s.open = false
	a.playlistImportCancelPrepare()
	a.playlistImportInvalidateMatch()
}

// playlistImportOnClosed 处理对话框被外部方式（点外面、Esc）关掉的情况：
// 只清理在途任务，不改变 open。
func (a *app) playlistImportOnClosed() {
	a.playlistImportCancelPrepare()
	a.playlistImportInvalidateMatch()
}

// openPlaylistImport 打开导入对话框（输入步）。
func (a *app) openPlaylistImport() {
	s := &a.playlistImport
	a.playlistImportInvalidate()
	gen := s.gen + 1
	search := s.search
	*s = playlistImportState{open: true, wasOpen: true, step: 0, auto: true, gen: gen, search: search}
}

// openPlaylistImportManage 从一张已导入的歌单进入管理（状态页），重启后也能
// 重新查看状态、改选、锁定与补匹配。
func (a *app) openPlaylistImportManage(playlist int64) {
	s := &a.playlistImport
	a.playlistImportInvalidate()
	gen := s.gen + 1
	search := s.search
	*s = playlistImportState{open: true, wasOpen: true, step: 2, auto: true, gen: gen, search: search, playlistID: playlist}
	a.playlistImportLoad(playlist)
}

// playlistImportReadFileBytes 读用户选择的歌单文件；超过 16MiB 不读。
func playlistImportReadFileBytes(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errors.New("这是一个文件夹")
	}
	if info.Size() > 16<<20 {
		return nil, errors.New("文件太大（最多 16MB）")
	}
	return os.ReadFile(path)
}

// playlistImportReadFile 保留旧的字符串读取入口（测试/兼容用）。
func playlistImportReadFile(path string) (string, error) {
	data, err := playlistImportReadFileBytes(path)
	return string(data), err
}

// playlistImportBuildPreview 解析文本或文件；若是链接则经本机桥接读取。
// 可在后台 goroutine 调用：addr/addrErr 是主线程先取的快照。
func playlistImportBuildPreview(ctx context.Context, addr string, addrErr error, text, path, name string) (p playlistimport.Preview, platform, originID, filename string, err error) {
	var data []byte
	if strings.TrimSpace(text) != "" {
		data = []byte(text)
	} else if strings.TrimSpace(path) != "" {
		b, rerr := playlistImportReadFileBytes(path)
		if rerr != nil {
			return p, "", "", "", errors.New("无法读取所选文件：" + rerr.Error())
		}
		data = b
		filename = path
	} else {
		return p, "", "", "", errors.New("请粘贴分享文本或链接，或选择一个歌单文件")
	}
	p, err = playlistimport.ParseBytes(data, filename)
	if err != nil {
		return p, "", "", filename, errors.New("无法解析：" + err.Error())
	}
	if p.Count() == 0 && len(p.Links) > 0 {
		if addrErr != nil {
			return p, "", "", filename, addrErr
		}
		lp, pl, oid, lerr := playlistImportLinkPreview(ctx, addr, string(data), name)
		return lp, pl, oid, filename, lerr
	}
	return p, "", "", filename, nil
}

// playlistImportLinkPreview 用本机桥接的 /playlist/detect + /playlist/read
// 把链接读成预览。桥接不可用时给出可读提示。
func playlistImportLinkPreview(ctx context.Context, addr, text, name string) (playlistimport.Preview, string, string, error) {
	d, err := playlistImportBridgeDetectAddr(ctx, addr, text)
	if err != nil {
		return playlistimport.Preview{}, "", "", err
	}
	links := d.Links
	if len(links) == 0 && d.URL != "" {
		links = []bridgePlaylistLink{{Platform: d.Platform, ID: d.PlaylistID, URL: d.URL}}
	}
	if len(links) == 0 {
		return playlistimport.Preview{}, "", "", errors.New("没有识别到可读取的歌单链接；可用 CSV/M3U8 文件导入。")
	}
	bl := links[0]
	link := playlistimport.Link{URL: bl.URL, Platform: bl.Platform, ID: bl.ID, Kind: bl.Kind}
	p, err := playlistImportBridgeReadAddr(ctx, addr, link)
	if err != nil {
		return p, "", "", err
	}
	if p.Name == "" {
		p.Name = name
	}
	if p.Name == "" {
		p.Name = "导入的歌单"
	}
	if p.Platform == "" {
		p.Platform = bl.Platform
	}
	return p, p.Platform, bl.ID, nil
}

// playlistImportApplyPreview 把解析好的预览放进状态机（进入第 1 步）。
func (a *app) playlistImportApplyPreview(p playlistimport.Preview, platform, originID, filename string) bool {
	s := &a.playlistImport
	if p.Name == "" && s.name != "" {
		p.Name = s.name
	}
	if p.Name == "" && filename != "" {
		p.Name = strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	}
	if p.Name == "" && s.path != "" {
		p.Name = strings.TrimSuffix(filepath.Base(s.path), filepath.Ext(s.path))
	}
	if p.Name == "" {
		p.Name = "导入的歌单"
	}
	s.platform = platform
	s.originID = originID
	s.preview = p
	s.previewPage = 0
	s.previewErr = ""
	s.step = 1
	return true
}

// playlistImportPrepare 同步解析（测试与无窗口路径直接调用）；成功进入第 1 步。
// 确认之前没有任何写库。
func (a *app) playlistImportPrepare() bool {
	s := &a.playlistImport
	s.previewErr = ""
	addr, addrErr := a.playlistImportBridgeAddr()
	p, platform, originID, filename, err := playlistImportBuildPreview(context.Background(), addr, addrErr, s.text, s.path, s.name)
	if err != nil {
		s.previewErr = err.Error()
		return false
	}
	return a.playlistImportApplyPreview(p, platform, originID, filename)
}

// playlistImportStartPrepare 是界面“预览”按钮用的入口：真实窗口下在后台读
// 文件/请求桥接（可取消，窗口仍可操作）；无窗口的测试环境同步执行。
func (a *app) playlistImportStartPrepare() {
	s := &a.playlistImport
	if s.preparing {
		return
	}
	s.previewErr = ""
	if strings.TrimSpace(s.text) == "" && strings.TrimSpace(s.path) == "" {
		s.previewErr = "请粘贴分享文本或链接，或选择一个歌单文件"
		return
	}
	if a.win == nil && s.deliver == nil {
		a.playlistImportPrepare()
		return
	}
	addr, addrErr := a.playlistImportBridgeAddr()
	s.preparing = true
	s.prepGen++
	gen, openGen := s.prepGen, s.gen
	ctx, cancel := context.WithCancel(context.Background())
	s.prepCancel = cancel
	text, path, name := s.text, s.path, s.name
	go func() {
		defer cancel()
		p, platform, originID, filename, err := playlistImportBuildPreview(ctx, addr, addrErr, text, path, name)
		a.playlistImportDeliver(func() {
			if gen != s.prepGen || openGen != s.gen || !s.open {
				return
			}
			s.preparing = false
			s.prepCancel = nil
			if err != nil {
				s.previewErr = err.Error()
				return
			}
			a.playlistImportApplyPreview(p, platform, originID, filename)
		})
	}()
}

// playlistImportConfirm 把预览的条目写成一个新歌单（单写者事务）。
// 确认前调用只是离开对话框，什么也不写。写入中再次点击无效。
func (a *app) playlistImportConfirm() {
	s := &a.playlistImport
	if s.step != 1 || s.playlistID != 0 || s.confirming || s.reimport != 0 {
		return
	}
	s.confirming = true
	s.writeToken++
	s.writeOp = "create"
	s.autoAfterWrite = s.auto
	s.notice = ""
	kind := string(s.preview.Format)
	cmd := &playlistImportCommand{Op: "create", Token: s.writeToken, Name: s.preview.Name, Kind: kind,
		Platform: s.platform, OriginID: s.originID, Entries: s.preview.Entries}
	if !a.tryChangeLibrary(libraryCommand{kind: "playlist_import", importCmd: cmd}) {
		s.confirming = false
		s.writeOp = ""
		s.autoAfterWrite = false
		s.notice = "本地音乐库正忙，请稍后重试"
	}
}

// playlistImportAfterConfirm 把确认写回的状态装进状态机（在 applyLibraryWrite 里调）。
// 只接受本次写入（Token）的回调；按确认时的“自动匹配”选项启动一次匹配。
func (a *app) playlistImportAfterConfirm(out *playlistImportReadback) {
	s := &a.playlistImport
	if out.Token != s.writeToken {
		return
	}
	s.confirming = false
	s.writeOp = ""
	s.playlistID = out.Playlist
	s.rows, s.removed = out.Rows, out.Removed
	s.candidates = out.Candidates
	s.step = 2
	s.page = 0
	s.notice = ""
	if s.autoAfterWrite {
		s.autoAfterWrite = false
		a.playlistImportAutoMatch()
	}
}

// playlistImportAfterReimport 把重导写回的状态装进状态机：进入状态页。
func (a *app) playlistImportAfterReimport(out *playlistImportReadback) {
	s := &a.playlistImport
	if out.Token != s.writeToken {
		return
	}
	s.confirming = false
	s.writeOp = ""
	s.playlistID = out.Playlist
	s.rows, s.removed = out.Rows, out.Removed
	s.candidates = out.Candidates
	s.step = 2
	s.page = 0
	s.reimport = 0
	if s.autoAfterWrite {
		s.autoAfterWrite = false
		a.playlistImportAutoMatch()
	}
}

// playlistImportAfterLoad 读回一张已有导入歌单的状态（管理入口/重启后）。
func (a *app) playlistImportAfterLoad(out *playlistImportReadback) {
	s := &a.playlistImport
	if out.Token != s.loadToken {
		return
	}
	s.playlistID = out.Playlist
	s.rows, s.removed = out.Rows, out.Removed
	s.candidates = out.Candidates
	s.step = 2
	s.page = 0
	if len(out.Rows) == 0 && len(out.Removed) == 0 {
		s.notice = "此歌单没有导入记录（不是通过导入创建的歌单）"
	} else {
		s.notice = ""
	}
}

// playlistImportWriteFailed 是写库失败时的恢复：解除写入中，允许重试。
func (a *app) playlistImportWriteFailed(cmd *playlistImportCommand) {
	if cmd == nil {
		return
	}
	s := &a.playlistImport
	if (cmd.Op == "create" || cmd.Op == "reimport") && cmd.Token == s.writeToken {
		s.confirming = false
		s.writeOp = ""
		s.autoAfterWrite = false
		s.notice = "写入本地音乐库失败，请重试"
	}
}

// playlistImportAutoMatch 是确认/重导写回后按选项启动的那一次匹配：先本地，
// 再查已启用的授权来源；无来源时仍保存歌单并提示。
func (a *app) playlistImportAutoMatch() {
	s := &a.playlistImport
	pos := playlistImportRematchable(s.rows)
	if len(pos) == 0 {
		return
	}
	if !a.playlistImportHasSources() {
		s.notice = "没有已启用的可搜索音源，歌单已保存，可稍后重新匹配"
		return
	}
	a.playlistImportStartMatch(pos)
}

// playlistImportApplyOutcomes 接收匹配结果：generation 过期、对话框已关闭或
// 代次变了都丢弃（关闭/重开/重导/取消/切库/人工改选后的旧回调不得落地）。
func (a *app) playlistImportApplyOutcomes(gen, cloudGen int, outcomes []playlistImportOutcome) bool {
	s := &a.playlistImport
	if gen != s.gen || cloudGen != s.cloudGen || cloudGen != a.privateCloud.gen || s.playlistID == 0 || !s.open {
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
				s.rows[i].Verified = false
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
// 先在主线程采集快照（曲库、来源顺序、搜索函数），再交给后台用的纯快照执行。
func (a *app) playlistImportBeginMatch(positions []int) []playlistImportOutcome {
	s := &a.playlistImport
	if s.playlistID == 0 || len(positions) == 0 {
		return nil
	}
	if !a.playlistImportHasSources() {
		s.notice = "没有已启用的可搜索音源，歌单已保存，可稍后重新匹配"
		return nil
	}
	plan := a.playlistImportBuildPlan(positions)
	if plan == nil {
		return nil
	}
	s.cloudGen = plan.cloudGen
	s.matching = true
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	out := a.playlistImportMatchOutcomes(ctx, plan)
	cancel()
	s.cancel = nil
	s.matching = false
	s.searchCalls += int(plan.calls.Load())
	a.playlistImportApplyOutcomes(plan.gen, plan.cloudGen, out)
	return out
}

// playlistImportLoad 载入一张已导入歌单的持久化状态（重启后也能看到四类
// 计数与候选）。
func (a *app) playlistImportLoad(playlist int64) {
	s := &a.playlistImport
	s.playlistID = playlist
	s.step = 2
	s.loadToken++
	a.changeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "read", Playlist: playlist, Token: s.loadToken,
	}})
}

const playlistImportBatchSize = 20

// playlistImportStartMatch 把一次匹配分批放到后台（界面不卡在几千条搜索上）。
// 先在主线程取快照（rows、来源顺序、本地命中、搜索函数、generation）；
// 后台按批推进进度并在每批完成时回主线程落地，取消时已完成的批次保留，
// 在途未完成批次及旧代次回调一概丢弃。
func (a *app) playlistImportStartMatch(positions []int) {
	s := &a.playlistImport
	if s.playlistID == 0 || len(positions) == 0 || s.matching {
		return
	}
	if !a.playlistImportHasSources() {
		s.notice = "没有已启用的可搜索音源，歌单已保存，可稍后重新匹配"
		return
	}
	if a.win == nil && s.deliver == nil {
		// 无窗口的测试环境：同步跑，结果立即可见。
		a.playlistImportBeginMatch(positions)
		return
	}
	plan := a.playlistImportBuildPlan(positions)
	if plan == nil {
		return
	}
	s.cloudGen = plan.cloudGen
	s.matching = true
	s.matchDone = 0
	s.matchTotal = len(plan.positions)
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go func() {
		defer cancel()
		total := len(plan.positions)
		for start := 0; start < total; start += playlistImportBatchSize {
			end := min(start+playlistImportBatchSize, total)
			subPlan := &playlistImportMatchPlan{
				gen:       plan.gen,
				cloudGen:  plan.cloudGen,
				playlist:  plan.playlist,
				positions: plan.positions[start:end],
				entries:   plan.entries,
				order:     plan.order,
				local:     plan.local,
				search:    plan.search,
				calls:     plan.calls,
			}
			prevCalls := plan.calls.Load()
			out := a.playlistImportMatchOutcomes(ctx, subPlan)
			deltaCalls := int(plan.calls.Load() - prevCalls)
			isLast := end >= total
			cancelled := ctx.Err() != nil
			doneCount := end
			if cancelled {
				a.playlistImportDeliver(func() {
					if plan.gen != s.gen || !s.open {
						return
					}
					s.matching = false
					s.cancel = nil
					s.searchCalls += deltaCalls
				})
				return
			}
			a.playlistImportDeliver(func() {
				if plan.gen != s.gen || !s.open {
					return
				}
				s.searchCalls += deltaCalls
				s.matchDone = doneCount
				a.playlistImportApplyOutcomes(plan.gen, plan.cloudGen, out)
				if isLast {
					s.matching = false
					s.cancel = nil
				}
			})
		}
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

// playlistImportChoose 人工改选一条候选作为该位置的结果。改选会作废在途
// 匹配（旧回调不得再覆盖）。
func (a *app) playlistImportChoose(pos int, sourceID, sourceKey string) {
	s := &a.playlistImport
	if s.playlistID == 0 {
		return
	}
	a.playlistImportInvalidateMatch()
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

// playlistImportCancelMatch 取消在途匹配：作废代次并取消 context，旧回调
// 之后到达也不会被接受；已导入的条目原样保留。
func (a *app) playlistImportCancelMatch() {
	s := &a.playlistImport
	a.playlistImportInvalidateMatch()
	s.notice = "已取消匹配，已导入的条目保留"
}

// playlistImportDiff 是重导同一歌单时的差异。
type playlistImportDiff struct {
	Added     []playlistimport.Entry
	Removed   []playlistImportRow
	Protected []playlistImportRow
	Changed   []playlistImportChange
	Kept      int
	Skipped   int // 用户移除过、这次也不恢复的条目
}

type playlistImportChange struct {
	Pos    int
	Before playlistImportRow
	After  playlistimport.Entry
	Fields []string
}

func playlistImportEntryKey(title string, artists []string) string {
	return playlistimport.Fold(title) + "\x00" + strings.Join(foldSet(artists), "\x00")
}

func playlistImportOrigKey(source, key string) string {
	return source + "\x00" + key
}

func playlistImportRecordKey(title string, artists []string) string {
	return playlistImportEntryKey(title, artists) + "\x00" + versionKey(title)
}

// playlistImportAlign 把新条目与旧行一一对应（每个旧行至多用一次）：
// 先按原标识（来源 + 稳定键，成对）FIFO；再按录音身份（规范化标题 +
// 全部歌手集合 + 版本标记）按出现顺序 FIFO。这样重复条目不会被折叠，
// 顺序也能对上。返回每个新条目对应的旧行下标，-1 表示新增。
func playlistImportAlign(rows []playlistImportRow, entries []playlistimport.Entry) []int {
	out := make([]int, len(entries))
	for i := range out {
		out[i] = -1
	}
	used := make([]bool, len(rows))
	origQ := map[string][]int{}
	recQ := map[string][]int{}
	for i, r := range rows {
		if r.SourceID != "" && r.SourceKey != "" {
			k := playlistImportOrigKey(r.SourceID, r.SourceKey)
			origQ[k] = append(origQ[k], i)
		}
		k := playlistImportRecordKey(r.Title, r.Artists)
		recQ[k] = append(recQ[k], i)
	}
	take := func(q map[string][]int, k string) int {
		for len(q[k]) > 0 {
			idx := q[k][0]
			q[k] = q[k][1:]
			if !used[idx] {
				used[idx] = true
				return idx
			}
		}
		return -1
	}
	for i, e := range entries {
		idx := -1
		if e.SourceID != "" && e.SourceKey != "" {
			idx = take(origQ, playlistImportOrigKey(e.SourceID, e.SourceKey))
		}
		if idx < 0 {
			idx = take(recQ, playlistImportRecordKey(e.Title, e.Artists))
		}
		out[i] = idx
	}
	return out
}

// playlistImportDiffOf 比较旧导入条目与新预览：新增 / 删除 / 变化。
// 与重导事务用同一套对齐（playlistImportAlign），预览差异与事务结果一致。
func playlistImportDiffOf(rows []playlistImportRow, next []playlistimport.Entry) playlistImportDiff {
	return playlistImportDiffFor(rows, nil, next)
}

// playlistImportDiffFor 另外区分用户已移除的条目：它们不算新增，也不恢复。
func playlistImportDiffFor(rows, removed []playlistImportRow, next []playlistimport.Entry) playlistImportDiff {
	align := playlistImportAlign(append(slices.Clone(rows), removed...), next)
	used := make([]bool, len(rows))
	var d playlistImportDiff
	for i, e := range next {
		idx := align[i]
		if idx < 0 {
			d.Added = append(d.Added, e)
			continue
		}
		if idx >= len(rows) {
			d.Skipped++
			continue
		}
		used[idx] = true
		r := rows[idx]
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
	for i, r := range rows {
		if !used[i] {
			d.Removed = append(d.Removed, r)
			if r.Locked || r.Manual {
				d.Protected = append(d.Protected, r)
			}
		}
	}
	return d
}

// playlistImportReimport 按新预览重写一张导入歌单（保护锁定与人工选择）。
func (a *app) playlistImportReimport(playlist int64, entries []playlistimport.Entry) {
	s := &a.playlistImport
	s.writeToken++
	s.writeOp = "reimport"
	s.confirming = true
	s.autoAfterWrite = false
	if !a.tryChangeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "reimport", Playlist: playlist, Token: s.writeToken, Entries: entries,
	}}) {
		s.confirming = false
		s.writeOp = ""
		s.notice = "本地音乐库正忙，请稍后重试"
	}
}

// playlistImportStartReimport 从状态页进入重导：回到输入步，但记住要重导的
// 歌单（s.reimport），预览时给它看差异，确认时走 reimport 事务。
func (a *app) playlistImportStartReimport() {
	s := &a.playlistImport
	if s.playlistID == 0 {
		return
	}
	a.playlistImportInvalidateMatch()
	s.reimport = s.playlistID
	s.step = 0
	s.previewErr = ""
	s.text = ""
	s.path = ""
	s.preview = playlistimport.Preview{}
	s.previewPage = 0
}

// playlistImportReimportConfirm 用预览的条目重导当前歌单（差异已在预览里）。
// 写入中再次点击无效；写回后进入状态页（见 playlistImportAfterReimport）。
func (a *app) playlistImportReimportConfirm() {
	s := &a.playlistImport
	if s.reimport == 0 || s.step != 1 || len(s.preview.Entries) == 0 || s.confirming {
		return
	}
	d := playlistImportDiffFor(s.rows, s.removed, s.preview.Entries)
	actualRemoved := len(d.Removed) - len(d.Protected)
	notice := "已重新导入：新增 " + strconv.Itoa(len(d.Added)) + "，删除 " +
		strconv.Itoa(actualRemoved) + "，变化 " + strconv.Itoa(len(d.Changed)) +
		"，保留 " + strconv.Itoa(d.Kept+len(d.Protected))
	if len(d.Protected) > 0 {
		notice += "（含 " + strconv.Itoa(len(d.Protected)) + " 条锁定/人工保护项）"
	}
	if d.Skipped > 0 {
		notice += "，已移除的 " + strconv.Itoa(d.Skipped) + " 首不恢复"
	}
	s.notice = notice
	a.playlistImportInvalidateMatch()
	s.confirming = true
	s.writeToken++
	s.writeOp = "reimport"
	s.autoAfterWrite = s.auto
	if !a.tryChangeLibrary(libraryCommand{kind: "playlist_import", importCmd: &playlistImportCommand{
		Op: "reimport", Playlist: s.reimport, Token: s.writeToken, Entries: s.preview.Entries,
	}}) {
		s.confirming = false
		s.writeOp = ""
		s.autoAfterWrite = false
		s.notice = "本地音乐库正忙，请稍后重试"
	}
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
