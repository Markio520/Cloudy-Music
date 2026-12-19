package app

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

func importTestTester(t *testing.T, a *app, w int) *ui.Tester {
	t.Helper()
	a.settings = defaultSettings()
	a.restored = true
	tt := ui.NewTester(a.view, w, 800)
	tt.Frame()
	return tt
}

func importClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	settle(tt)
}

// 确认时勾选“自动匹配” → 写回后自动启动一次匹配；关闭开关则不查询。
func TestPlaylistImportFixAutoMatchStartsOnConfirm(t *testing.T) {
	for _, auto := range []bool{true, false} {
		name := "off"
		if auto {
			name = "auto"
		}
		t.Run(name, func(t *testing.T) {
			a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
			next()
			a.openPlaylistImport()
			s := &a.playlistImport
			var hits int
			s.search = func(context.Context, string) ([]customsource.Track, error) {
				hits++
				return []customsource.Track{playlistImportTestHit("demo", "55", "Moon", []string{"Lee"}, "Album", 180000)}, nil
			}
			s.auto = auto
			s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\nMoon,Lee,Album,180000\n"
			tt := importTestTester(t, a, 1200)
			importClick(t, tt, "预览")
			importClick(t, tt, "确认导入 2 首")
			next()
			settle(tt)
			if len(s.rows) != 2 {
				t.Fatalf("rows %d step %d", len(s.rows), s.step)
			}
			if auto {
				if hits == 0 || s.rows[0].Status != playlistImportMatched || s.rows[0].ChosenSourceKey != "55" {
					t.Fatalf("auto match did not start: hits=%d rows=%+v", hits, s.rows[0])
				}
			} else if hits != 0 || s.rows[0].Status == playlistImportMatched {
				t.Fatalf("auto off still matched: hits=%d rows=%+v", hits, s.rows[0])
			}
		})
	}
}

// 连续点两次确认只创建一个歌单（写入中防重）。
func TestPlaylistImportFixDoubleConfirmCreatesOnePlaylist(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	tt := importTestTester(t, a, 1200)
	importClick(t, tt, "预览")
	if err := tt.Click("确认导入 1 首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !s.confirming || s.writeToken != 1 {
		t.Fatalf("first confirm did not start a write: confirming=%v token=%d", s.confirming, s.writeToken)
	}
	if err := tt.Click("确认导入 1 首"); err != nil {
		t.Fatalf("confirm button vanished while writing: %v", err)
	}
	tt.Frame()
	if s.writeToken != 1 {
		t.Fatalf("second confirm queued another write (token %d)", s.writeToken)
	}
	next() // write barrier: one write, one reply
	settle(tt)
	if n := len(a.localPlaylists()); n != 1 {
		t.Fatalf("created %d playlists", n)
	}
	if s.confirming || s.step != 2 {
		t.Fatalf("state after write: confirming=%v step=%d", s.confirming, s.step)
	}
}

// 写库失败后可重试（解除写入中并提示）。
func TestPlaylistImportFixWriteFailureAllowsRetry(t *testing.T) {
	a := newTestApp()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.confirming = true
	s.writeToken = 3
	s.writeOp = "create"
	s.autoAfterWrite = true
	a.playlistImportWriteFailed(&playlistImportCommand{Op: "create", Token: 3})
	if s.confirming || s.autoAfterWrite || s.writeOp != "" {
		t.Fatalf("not reset after failure: %+v", s)
	}
	if !strings.Contains(s.notice, "失败") {
		t.Fatalf("notice %q", s.notice)
	}
}

// 重导同一份含重复条目的文件：重复项保留、锁定保留、写回后进入状态页。
func TestPlaylistImportFixReimportKeepsDuplicatesAndLock(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\nMoon,Lee,Album,180000\n"
	tt := importTestTester(t, a, 1200)
	importClick(t, tt, "预览")
	importClick(t, tt, "确认导入 2 首")
	next()
	settle(tt)
	id := s.playlistID
	importClick(t, tt, "锁定 1")
	next()
	settle(tt)
	if !s.rows[0].Locked {
		t.Fatalf("lock not applied: %+v", s.rows[0])
	}
	importClick(t, tt, "重新导入…")
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\nMoon,Lee,Album,180000\n"
	importClick(t, tt, "预览")
	importClick(t, tt, "确认重导 2 首")
	next()
	settle(tt)
	if s.step != 2 {
		t.Fatalf("reimport left step %d (should return to status page)", s.step)
	}
	if len(s.rows) != 2 || !s.rows[0].Locked {
		t.Fatalf("reimport rows %d firstLock %v", len(s.rows), s.rows[0].Locked)
	}
	if pl := a.localPlaylist(id); pl == nil || len(pl.Tracks) != 2 {
		t.Fatalf("tracks after reimport: %+v", pl)
	}
}

// 原样重导不清空已有候选（候选与原始条目分开保存）。
func TestPlaylistImportFixReimportKeepsCandidates(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	id := s.playlistID
	s.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("demo", "55", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	a.playlistImportBeginMatch([]int{1})
	next()
	if s.rows[0].Status != playlistImportMatched || len(s.candidates[1]) == 0 {
		t.Fatalf("control: %+v %+v", s.rows[0], s.candidates)
	}
	a.playlistImportReimport(id, s.preview.Entries)
	next()
	if len(s.candidates[1]) == 0 {
		t.Fatal("identical reimport lost candidates")
	}
	if s.rows[0].Status != playlistImportMatched || s.rows[0].ChosenSourceKey != "55" {
		t.Fatalf("identical reimport lost choice: %+v", s.rows[0])
	}
}

// 未匹配的占位曲（来源 playlist-import）不能当本地命中/可播来源。
func TestPlaylistImportFixPlaceholderNotLocalHit(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	create := func() {
		a.openPlaylistImport()
		a.playlistImport.auto = false
		a.playlistImport.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
		if !a.playlistImportPrepare() {
			t.Fatal(a.playlistImport.previewErr)
		}
		a.playlistImportConfirm()
		next()
	}
	create()
	create()
	s := &a.playlistImport
	id := s.playlistID
	var calls int
	s.search = func(context.Context, string) ([]customsource.Track, error) {
		calls++
		return nil, nil
	}
	a.playlistImportBeginMatch([]int{1})
	next()
	r := s.rows[0]
	if r.Status == playlistImportMatched || r.ChosenSourceID == playlistImportSourceID || r.Playable {
		t.Fatalf("placeholder matched from local library: %+v", r)
	}
	if calls != 1 {
		t.Fatalf("expected one network query after excluding placeholder, got %d", calls)
	}
	if pl := a.localPlaylist(id); pl == nil || pl.Tracks[0].SourceID != playlistImportSourceID {
		t.Fatalf("second import track changed: %+v", pl)
	}
}

// 重新匹配从命中变为无结果：状态清空，实际歌单里的曲目也回到原始占位身份。
func TestPlaylistImportFixRematchClearsStaleTrack(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	id := s.playlistID
	s.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("demo", "55", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	a.playlistImportBeginMatch([]int{1})
	next()
	if s.rows[0].Status != playlistImportMatched || a.localPlaylist(id).Tracks[0].SourceID != "demo" {
		t.Fatalf("control: %+v", s.rows[0])
	}
	s.search = func(context.Context, string) ([]customsource.Track, error) { return nil, nil }
	a.playlistImportBeginMatch([]int{1})
	next()
	r := s.rows[0]
	tr := a.localPlaylist(id).Tracks[0]
	if r.Status != playlistImportUnmatched || r.ChosenSourceKey != "" || r.ChosenSourceID != "" {
		t.Fatalf("status not cleared: %+v", r)
	}
	if tr.SourceID == "demo" || tr.SourceKey == "55" {
		t.Fatalf("stale selected track retained: %+v", tr)
	}
	if tr.SourceID != playlistImportSourceID || tr.Name != "Moon" {
		t.Fatalf("track not restored to original identity: %+v", tr)
	}
}

// 取消、关闭、重开、重导、人工改选都作废旧回调（代次变化）。
func TestPlaylistImportFixStaleCallbacksIsolated(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	late := []playlistImportOutcome{{Pos: 1, Status: playlistImportQueryFailed}}

	// 取消匹配：旧代次结果被丢弃。
	gen := s.gen
	s.cloudGen = a.privateCloud.gen
	s.matching = true
	_, s.cancel = context.WithCancel(context.Background())
	a.playlistImportCancelMatch()
	if a.playlistImportApplyOutcomes(gen, s.cloudGen, late) {
		t.Fatal("late result accepted after cancel")
	}

	// 关闭对话框：旧代次结果被丢弃。
	a.openPlaylistImport()
	s = &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	gen = s.gen
	a.playlistImportClose()
	if a.playlistImportApplyOutcomes(gen, s.cloudGen, late) {
		t.Fatal("late result accepted after close")
	}

	// 人工改选：代次变化。
	a.openPlaylistImport()
	s = &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	s.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("demo", "55", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	a.playlistImportBeginMatch([]int{1})
	next()
	gen = s.gen
	a.playlistImportChoose(1, "demo", "55")
	next()
	if s.gen == gen {
		t.Fatal("manual choose did not invalidate in-flight match generation")
	}
	if a.playlistImportApplyOutcomes(gen, s.cloudGen, late) {
		t.Fatal("late result accepted after manual choose")
	}
}

// 预览准备异步（可取消），慢响应时状态机不阻塞；关闭后结果丢弃。
func TestPlaylistImportFixAsyncPrepareAndCancel(t *testing.T) {
	var mu sync.Mutex
	var queue []func()
	deliver := func(fn func()) {
		mu.Lock()
		queue = append(queue, fn)
		mu.Unlock()
	}
	waitDeliver := func(t *testing.T) func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			if len(queue) > 0 {
				fn := queue[0]
				queue = queue[1:]
				mu.Unlock()
				return fn
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("background result was not delivered")
		return nil
	}
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.deliver = deliver
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	a.playlistImportStartPrepare()
	if !s.preparing {
		t.Fatal("prepare did not run in background")
	}
	waitDeliver(t)()

	// 慢响应期间关闭：取消后迟到回调不得改状态。
	a.playlistImportClose()
	a.openPlaylistImport()
	s = &a.playlistImport
	s.deliver = deliver
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	a.playlistImportStartPrepare()
	a.playlistImportClose()
	if s.preparing {
		t.Fatal("close did not cancel prepare")
	}
	fn := waitDeliver(t)
	fn()
	if s.step != 0 || s.previewErr != "" {
		t.Fatalf("cancelled prepare applied: step=%d err=%q", s.step, s.previewErr)
	}
}

// 后台匹配：主线程快照 + 结果回主线程；取消后迟到结果被丢弃。
func TestPlaylistImportFixAsyncMatchSnapshotAndCancel(t *testing.T) {
	var mu sync.Mutex
	var queue []func()
	deliver := func(fn func()) {
		mu.Lock()
		queue = append(queue, fn)
		mu.Unlock()
	}
	waitDeliver := func(t *testing.T) func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			if len(queue) > 0 {
				fn := queue[0]
				queue = queue[1:]
				mu.Unlock()
				return fn
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("background match result was not delivered")
		return nil
	}
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	s.deliver = deliver
	block := make(chan struct{})
	s.search = func(ctx context.Context, q string) ([]customsource.Track, error) {
		<-block
		return []customsource.Track{playlistImportTestHit("demo", "55", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	a.playlistImportStartMatch([]int{1})
	if !s.matching {
		t.Fatal("match did not run in background")
	}
	// 后台运行中：先取消，迟到结果必须被丢弃。
	a.playlistImportCancelMatch()
	close(block)
	fn := waitDeliver(t)
	fn()
	if s.rows[0].Status == playlistImportMatched {
		t.Fatalf("late match applied after cancel: %+v", s.rows[0])
	}

	// 正常路径：结果回主线程后落地。
	a.playlistImportStartMatch([]int{1})
	fn = waitDeliver(t)
	fn()
	if s.rows[0].Status != playlistImportMatched || s.rows[0].ChosenSourceKey != "55" {
		t.Fatalf("background match not applied: %+v", s.rows[0])
	}
	next()
}

// 重启后从歌单菜单进入“管理导入…”，读回状态并在装源后补匹配。
func TestPlaylistImportFixManageAfterRestartRematch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	a, next := openTestLibrary(t, path)
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	s.text = "title,artist,album,duration\nMoon,Lee,Album,180000\n"
	if !a.playlistImportPrepare() {
		t.Fatal(s.previewErr)
	}
	a.playlistImportConfirm()
	next()
	id := s.playlistID
	a.flushLibrary()

	b, load := openTestLibrary(t, path)
	load()
	var manage func()
	for _, g := range b.listMenu(id) {
		for _, act := range g {
			if act.label == "管理导入…" {
				manage = act.do
			}
		}
	}
	if manage == nil {
		t.Fatal("no 管理导入… action on the playlist menu")
	}
	manage()
	load()
	if b.playlistImport.step != 2 || len(b.playlistImport.rows) != 1 || b.playlistImport.rows[0].Status != playlistImportUnmatched {
		t.Fatalf("manage load: step=%d rows=%+v", b.playlistImport.step, b.playlistImport.rows)
	}
	// 装好音源后补匹配。
	b.playlistImport.search = func(context.Context, string) ([]customsource.Track, error) {
		return []customsource.Track{playlistImportTestHit("pack-x", "9", "Moon", []string{"Lee"}, "Album", 180000)}, nil
	}
	b.playlistImportRematch()
	load()
	if r := b.playlistImport.rows[0]; r.Status != playlistImportMatched || r.ChosenSourceKey != "9" {
		t.Fatalf("rematch after restart: %+v", r)
	}
}

// 状态页翻页：第 21 项可锁定；1000 首可到末页并锁定第 1000 项。
func TestPlaylistImportFixPaginationAllRows(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	a.openPlaylistImport()
	s := &a.playlistImport
	s.auto = false
	var b strings.Builder
	b.WriteString("title,artist,album,duration\n")
	for i := 1; i <= 25; i++ {
		b.WriteString("song-" + itoaTest(i) + ",artist,album,200000\n")
	}
	s.text = b.String()
	tt := importTestTester(t, a, 880)
	importClick(t, tt, "预览")
	importClick(t, tt, "确认导入 25 首")
	next()
	settle(tt)
	if tt.HasText("21. ") {
		t.Fatal("page 1 shows row 21 before paging")
	}
	importClick(t, tt, "下一页")
	if !tt.HasText("21. ") || !tt.HasText("25. ") {
		t.Fatalf("page 2 missing rows: %v", tt.Texts())
	}
	importClick(t, tt, "锁定 21")
	next()
	settle(tt)
	if !s.rows[20].Locked {
		t.Fatalf("row 21 not locked from page 2: %+v", s.rows[20])
	}

	// 1000 首：末页能到第 1000 项并锁定。
	a2, next2 := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next2()
	a2.openPlaylistImport()
	s2 := &a2.playlistImport
	s2.auto = false
	var big strings.Builder
	big.WriteString("title,artist,album,duration\n")
	for i := 1; i <= 1000; i++ {
		big.WriteString("big-" + itoaTest(i) + ",artist,album,200000\n")
	}
	s2.text = big.String()
	tt2 := importTestTester(t, a2, 1180)
	importClick(t, tt2, "预览")
	importClick(t, tt2, "确认导入 1000 首")
	next2()
	settle(tt2)
	importClick(t, tt2, "末页")
	if !tt2.HasText("1000. ") {
		t.Fatalf("last page missing row 1000: %v", tt2.Texts())
	}
	// 末页的列表可能还需要在列表内滚动才露出最后一行（滚动视图内可达）。
	if r, ok := tt2.Find("锁定 1000"); !ok || r.Y+r.H > 800 {
		for _, tx := range tt2.Texts() {
			if strings.HasPrefix(tx, "981. ") {
				if first, ok := tt2.Find(tx); ok {
					tt2.Scroll(first.X+40, first.Y+first.H/2, 0, 2000)
					settle(tt2)
				}
				break
			}
		}
	}
	importClick(t, tt2, "锁定 1000")
	next2()
	settle(tt2)
	if !s2.rows[999].Locked {
		t.Fatalf("row 1000 not locked from last page: %+v", s2.rows[999])
	}
}

func itoaTest(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
