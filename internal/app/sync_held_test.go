package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// heldProxy stands between a device and its server. full refuses library
// uploads for lack of space; gate, when set, holds every library request.
type heldProxy struct {
	base    string
	full    atomic.Bool
	refused atomic.Int32
	lose    atomic.Bool // the next upload arrives, its reply does not
	delay   time.Duration
	gate    chan struct{}
	entered chan struct{}
}

func heldCloud(t *testing.T, dev *cloud.Device) *heldProxy {
	t.Helper()
	p := &heldProxy{base: dev.Base, entered: make(chan struct{}, 100)}
	h := httptest.NewServer(p)
	t.Cleanup(h.Close)
	dev.Base = h.URL
	return p
}

func (p *heldProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	time.Sleep(p.delay)
	if p.gate != nil && r.URL.Path == "/v1/sync" {
		p.entered <- struct{}{}
		select {
		case <-p.gate:
		case <-r.Context().Done():
			return
		}
	}
	if p.full.Load() && (r.URL.Path == "/v1/sync" || r.URL.Path == "/v1/order") &&
		(bytes.Contains(body, []byte(`"Changes":[{`)) || bytes.Contains(body, []byte(`"updates":[{`))) {
		p.refused.Add(1)
		w.WriteHeader(http.StatusInsufficientStorage)
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), r.Method, p.base+r.URL.Path, bytes.NewReader(body))
	req.Header = r.Header
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if bytes.Contains(body, []byte(`"Changes":[{`)) && p.lose.CompareAndSwap(true, false) {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
}

func heldBackups(t *testing.T, dir string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "backups", "autosync-*"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(files, "\n")
}

// R3-SYN-01、02：空间已满后反复重试，只提示一次、不写备份；其他设备的歌单、
// 导入清单和播放数据照常收发；扩容后不用操作就补传。
func TestFullCloudRetriesQuietlyAndKeepsTheRestInSync(t *testing.T) {
	oldPoll, oldDelays, oldLong := autoSyncPollInterval, autoSyncRetryDelays, autoSyncLongRetryInterval
	autoSyncPollInterval = 100 * time.Millisecond
	autoSyncRetryDelays, autoSyncLongRetryInterval = []time.Duration{300 * time.Millisecond}, 300*time.Millisecond
	defer func() {
		autoSyncPollInterval, autoSyncRetryDelays, autoSyncLongRetryInterval = oldPoll, oldDelays, oldLong
	}()
	srv, dev := round2Cloud(t)
	direct := dev
	proxy := heldCloud(t, &dev)
	other, _ := safetyDB(t)
	otherDev := round2bPair(t, srv)

	dir := t.TempDir()
	h := newAutoSyncHarness(t, dir, loadSettingsFrom(filepath.Join(dir, "settings.json")), dev, true)
	h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
	h.wait("first bind", func(a *app) bool { return !a.privateCloud.pendingBind && !a.privateCloud.busy })
	for i := range 5 {
		name := filepath.Join(dir, "backups", fmt.Sprintf("autosync-20200101-00000%d.sqlite", i))
		if err := os.WriteFile(name, []byte("useful"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	proxy.full.Store(true)
	h.read(func(a *app) bool {
		a.toast = ""
		s := safetySong("Mine")
		a.toggleLike(&s)
		return true
	})
	h.wait("full", func(a *app) bool { return strings.Contains(a.privateCloud.lastError, "容量已满") })
	before := heldBackups(t, dir)
	if !strings.Contains(before, "20200101-000000") {
		t.Errorf("the refused upload itself pushed a backup out:\n%s", before)
	}
	toasts := 0
	for proxy.refused.Load() < 5 {
		h.read(func(a *app) bool {
			if strings.Contains(a.toast, "容量") {
				toasts++
				a.toast = ""
			}
			return true
		})
		time.Sleep(10 * time.Millisecond)
	}
	if toasts != 1 {
		t.Errorf("%d notices for one unchanged state", toasts)
	}
	if now := heldBackups(t, dir); now != before {
		t.Errorf("retries changed the automatic backups:\n%s\nwant\n%s", now, before)
	}
	if !h.read(func(a *app) bool {
		return strings.Contains(a.privateCloud.lastError, "容量已满") && a.privateCloud.pendingOps == 1
	}) {
		t.Error("the state on screen no longer says what is waiting")
	}

	safetyImport(t, other, playlistImportRevMoonSun)
	repairSync(t, other, otherDev)
	history, _ := json.Marshal(cloud.HistoryExtra{Songs: []cloud.Song{shareSong(safetySong("Heard"))}, UpdatedAt: time.Now().Unix()})
	cur, _, err := otherDev.ExchangeExtras(t.Context(), cloud.ExtrasBatch{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := otherDev.ExchangeExtras(t.Context(), cloud.ExtrasBatch{After: cur.After, Items: []cloud.ExtraItem{{Kind: "history", UpdatedAt: time.Now().Unix(), Payload: history}}}); err != nil {
		t.Fatal(err)
	}
	h.read(func(a *app) bool { a.settings.CloudSyncHistory = true; return true })
	h.wait("the imported playlist", func(a *app) bool { return round2bFindList(a.library.lists, "Imported") != nil })
	db, err := sql.Open("sqlite", filepath.Join(dir, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	manifests, heard := 0, false
	for deadline := time.Now().Add(5 * time.Second); (manifests == 0 || !heard) && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		_ = db.QueryRow("SELECT COUNT(*) FROM playlist_import").Scan(&manifests)
		heard = h.read(func(a *app) bool { return a.privateCloud.extraAfter["history"] > 0 })
	}
	if manifests != 1 || !heard {
		t.Errorf("while the cloud is full: %d import manifests, history exchanged: %v", manifests, heard)
	}

	if serverHasLiked(t, direct, "manual-Mine") {
		t.Fatal("the test server was never full")
	}
	proxy.full.Store(false)
	h.wait("the upload once there is space", func(a *app) bool { return a.privateCloud.lastError == "" && a.privateCloud.pendingOps == 0 })
	if !serverHasLiked(t, direct, "manual-Mine") {
		t.Error("the waiting song was not uploaded")
	}
}

// 重试时间没到时只查其他设备的更新，不重传，也不把状态说成已同步。
func TestHeldChangesDoNotStopPolling(t *testing.T) {
	oldPoll := autoSyncPollInterval
	autoSyncPollInterval = 50 * time.Millisecond
	defer func() { autoSyncPollInterval = oldPoll }()
	srv, dev := round2Cloud(t)
	proxy := heldCloud(t, &dev)
	otherDev := round2bPair(t, srv)
	dir := t.TempDir()
	h := newAutoSyncHarness(t, dir, loadSettingsFrom(filepath.Join(dir, "settings.json")), dev, true)
	h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
	h.wait("first bind", func(a *app) bool { return !a.privateCloud.pendingBind && !a.privateCloud.busy })
	proxy.full.Store(true)
	h.read(func(a *app) bool { s := safetySong("Mine"); a.toggleLike(&s); return true })
	h.wait("full", func(a *app) bool { return strings.Contains(a.privateCloud.lastError, "容量已满") })
	sent := proxy.refused.Load()
	time.Sleep(600 * time.Millisecond)
	if n := proxy.refused.Load(); n != sent {
		t.Errorf("%d more uploads before the retry was due", n-sent)
	}
	if !h.read(func(a *app) bool {
		return strings.Contains(a.privateCloud.lastError, "容量已满") && a.privateCloud.pendingOps == 1
	}) {
		t.Error("an idle poll hid that a change is still waiting")
	}
	other, _ := safetyDB(t)
	safetyDo(t, other, libraryCommand{kind: "create", name: "Theirs"})
	repairSync(t, other, otherDev)
	h.wait("the other device's playlist", func(a *app) bool { return round2bFindList(a.library.lists, "Theirs") != nil })
}

// R3-SYN-03：云端记录多、网络慢时，数不完也要能确认绑定。
func TestLongHistoryDoesNotBlockPairing(t *testing.T) {
	old := cloudPreviewTimeout
	cloudPreviewTimeout = 500 * time.Millisecond
	defer func() { cloudPreviewTimeout = old }()
	_, dev := round2Cloud(t)
	after := int64(0)
	for p := range 8 {
		b := cloud.Batch{After: after}
		for i := range 100 {
			b.Changes = append(b.Changes, cloud.Change{ID: cloud.ID(), Kind: "add", List: "likes", Song: shareSong(safetySong(fmt.Sprintf("s%d-%d", p, i)))})
		}
		out, err := dev.Exchange(t.Context(), b)
		if err != nil {
			t.Fatal(err)
		}
		after = out.After
	}
	heldCloud(t, &dev).delay = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	var st privateCloudState
	if err := st.acceptDevice(ctx, t.TempDir(), dev); err != nil {
		t.Fatal(err)
	}
	if st.summary == "" || st.restore == nil || !st.pendingBind {
		t.Fatalf("binding cannot be confirmed: summary=%q restore=%v", st.summary, st.restore != nil)
	}
	// A server that never answers is still not offered.
	dead := dev
	dead.Base = "http://127.0.0.1:1"
	if s, err := previewCloudCtx(t.Context(), dead); err == nil || s != "" {
		t.Fatalf("unreachable server previewed as %q, %v", s, err)
	}
}

// R3-SYN-04：切换失败后在本机删掉的歌单和歌，重试切换时不能从目标库删除。
// 切换完成之后的删除照常同步。
func TestRetriedSwitchNeverDeletesInTheTarget(t *testing.T) {
	for _, failures := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(failures), func(t *testing.T) {
			db, _ := safetyDB(t)
			_, one := round2Cloud(t)
			_, two := round2Cloud(t)
			run, liked := safetySong("Run"), safetySong("Liked")
			safetyDo(t, db, libraryCommand{kind: "create", name: "跑步", tracks: []model.Track{run}})
			safetyDo(t, db, libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{liked}})
			repairSync(t, db, one)
			if _, err := switchLibraryCtx(t.Context(), db, two); err != nil {
				t.Fatal(err)
			}
			bad := one
			bad.Base = "http://127.0.0.1:1"
			fail := func() {
				if _, err := switchLibraryCtx(t.Context(), db, bad); err == nil {
					t.Fatal("the broken switch succeeded")
				}
			}
			if failures > 0 {
				fail()
			}
			safetyDo(t, db, libraryCommand{kind: "delete", id: round2bFindList(mustRows(t, db), "跑步").ID})
			safetyDo(t, db, libraryCommand{kind: "remove", id: likedCollection, tracks: []model.Track{liked}})
			if failures > 1 {
				fail()
			}
			repairSync(t, db, two)
			if _, err := switchLibraryCtx(t.Context(), db, one); err != nil {
				t.Fatal(err)
			}
			log := round2Changes(t, one)
			if d, r := round2bCountKind(log, "delete"), round2bCountKind(log, "remove"); d != 0 || r != 0 {
				t.Fatalf("the switch sent %d playlist and %d song deletions", d, r)
			}
			lists := mustRows(t, db)
			back := round2bFindList(lists, "跑步")
			if back == nil || len(back.Tracks) != 1 || safetyNames(t, db, likedCollection) != "Liked" {
				t.Fatalf("the target library did not come back whole: %v", lists)
			}
			safetyDo(t, db, libraryCommand{kind: "delete", id: back.ID})
			safetyDo(t, db, libraryCommand{kind: "remove", id: likedCollection, tracks: safetyTracks(t, db, likedCollection)})
			repairSync(t, db, one)
			log = round2Changes(t, one)
			if round2bCountKind(log, "delete") != 1 || round2bCountKind(log, "remove") != 1 {
				t.Fatal("an ordinary deletion no longer syncs")
			}
		})
	}
}

// 切换时上传已送达、回应丢了：重试沿用同一批编号，不能多出一张歌单。
func TestRetriedSwitchDoesNotCreateTwice(t *testing.T) {
	db, _ := safetyDB(t)
	_, one := round2Cloud(t)
	_, two := round2Cloud(t)
	safetyDo(t, db, libraryCommand{kind: "create", name: "跑步", tracks: []model.Track{safetySong("Run")}})
	repairSync(t, db, two)
	heldCloud(t, &one).lose.Store(true)
	if _, err := switchLibraryCtx(t.Context(), db, one); err == nil {
		t.Fatal("the reply was not lost")
	}
	if _, err := switchLibraryCtx(t.Context(), db, one); err != nil {
		t.Fatal(err)
	}
	if n, c := round2bPlaylistCount(t, db), round2bCountKind(round2Changes(t, one), "create"); n != 1 || c != 1 {
		t.Fatalf("%d local playlists and %d creates, want 1 and 1", n, c)
	}
}

// R3-SYN-05：切到第三个库失败后，切回用过的库仍接着用原来的歌单。
func TestFailedSwitchElsewhereKeepsPlaylistLinks(t *testing.T) {
	db, _ := safetyDB(t)
	_, one := round2Cloud(t)
	_, two := round2Cloud(t)
	_, three := round2Cloud(t)
	safetyDo(t, db, libraryCommand{kind: "create", name: "跑步", tracks: []model.Track{safetySong("Run")}})
	repairSync(t, db, one)
	if _, err := switchLibraryCtx(t.Context(), db, two); err != nil {
		t.Fatal(err)
	}
	three.Base = "http://127.0.0.1:1"
	if _, err := switchLibraryCtx(t.Context(), db, three); err == nil {
		t.Fatal("the broken switch succeeded")
	}
	if _, err := switchLibraryCtx(t.Context(), db, one); err != nil {
		t.Fatal(err)
	}
	if n := round2bPlaylistCount(t, db); n != 1 {
		t.Fatalf("%d playlists after returning, want 1", n)
	}
}

// R3-SYN-06：旧格式升级要读完整个历史，这段时间本地写入不能等它。
func TestAuditDoesNotBlockLocalEdits(t *testing.T) {
	_, dev := round2Cloud(t)
	db, path := safetyDB(t)
	dir := filepath.Dir(path)
	safetyDo(t, db, libraryCommand{kind: "like", id: likedCollection, tracks: []model.Track{safetySong("Old")}})
	repairSync(t, db, dev)
	var raw []byte
	if err := db.QueryRow("SELECT data FROM cloud_state WHERE id=1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var r syncclient.Replica
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	r.State = 1
	raw, _ = json.Marshal(&r)
	if _, err := db.Exec("UPDATE cloud_state SET data=? WHERE id=1", raw); err != nil {
		t.Fatal(err)
	}
	if !r.NeedsAudit() {
		t.Fatal("the test state needs no audit")
	}
	db.Close()
	direct := dev
	proxy := heldCloud(t, &dev)
	proxy.gate = make(chan struct{})
	h := newAutoSyncHarness(t, dir, loadSettingsFrom(filepath.Join(dir, "settings.json")), dev, true)
	h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
	select {
	case <-proxy.entered:
	case <-time.After(8 * time.Second):
		t.Fatal("the audit never reached the server")
	}
	h.read(func(a *app) bool { s := safetySong("New"); a.toggleLike(&s); return true })
	deadline := time.Now().Add(5 * time.Second)
	saved := false
	for !saved && time.Now().Before(deadline) {
		saved = h.read(func(a *app) bool { return len(a.library.likes.Tracks) == 2 })
		time.Sleep(10 * time.Millisecond)
	}
	close(proxy.gate)
	if !saved {
		t.Error("a like waited for the history to be read")
	}
	h.wait("the upgraded sync", func(a *app) bool { return !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero() })
	waitUntil(t, "both songs on the server", 8*time.Second, func() bool {
		return serverHasLiked(t, direct, "manual-Old") && serverHasLiked(t, direct, "manual-New")
	})
}
