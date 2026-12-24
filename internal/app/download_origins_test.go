package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// originApp has a source that serves one recording, and an online song of it.
func originApp(t *testing.T) (*app, model.Track, *atomic.Int32) {
	t.Helper()
	a := testDownloadApp(t)
	a.dl.artDir = t.TempDir()
	hits := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/resolve" {
			json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/audio", Downloadable: true, Format: "wav"})
			return
		}
		hits.Add(1)
		w.Write(offlineWAV(44100))
	}))
	t.Cleanup(srv.Close)
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Type: "http", Name: "test", Endpoint: srv.URL + "/resolve", Enabled: true}}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.pl.CustomSources.Store(m)
	return a, onlineTrack(customsource.Describe(cfg.Sources[0]).ID, "17"), hits
}

func onlineTrack(source, key string) model.Track {
	return model.Track{ID: customsource.GlobalID(source, key), Name: "歌曲", Artists: []model.Artist{{Name: "作者"}}, Duration: 1000,
		SourceID: source, SourceKey: key, Downloadable: true}
}

// downloadNow downloads t to its end, as the queue does, and returns its file.
func downloadNow(t *testing.T, a *app, tr model.Track) string {
	t.Helper()
	a.downloadIndependent(tr)
	key := offlineKey(tr)
	j := a.offline[key]
	if j == nil {
		t.Fatalf("not queued: %q", a.toast)
	}
	<-j.stopped
	if !j.published {
		t.Fatal("download failed")
	}
	a.offlineDone(key, j, nil)
	path := a.downloadedFile(tr)
	if path == "" {
		t.Fatalf("not known as downloaded: %q", a.toast)
	}
	return path
}

func folderFiles(t *testing.T, dir string) int {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

func menuHas(groups [][]menuAction, label string) bool {
	for _, g := range groups {
		for _, act := range g {
			if act.label == label {
				return true
			}
		}
	}
	return false
}

// A song downloaded is known by its source identity, and neither a click nor
// a batch saves it twice. One of the same name is another song.
func TestDownloadedOnlineSongKnown(t *testing.T) {
	a, tr, hits := originApp(t)
	downloadNow(t, a, tr)
	if tr.LocalPath != "" {
		t.Fatal("track rewritten")
	}
	a.downloadIndependent(tr)
	if len(a.offline) != 0 || a.toast != "这首歌已经下载过了" {
		t.Fatalf("queued again: %d, %q", len(a.offline), a.toast)
	}
	a.downloadAll([]model.Track{tr})
	if len(a.offline) != 0 || a.toast != "这些歌都已经下载过了" {
		t.Fatalf("batch queued again: %d, %q", len(a.offline), a.toast)
	}
	a.confirmBatchDownload([]model.Track{tr})
	if d := a.dl.confirm; d.have != 1 || len(d.fresh) != 0 {
		t.Fatalf("confirm %+v", d)
	}
	if menu := a.songActions(&tr, 0); menuHas(menu, "下载到本机") || !menuHas(menu, "在文件夹中显示") {
		t.Fatal("menu offers the download again")
	}
	if n := folderFiles(t, a.downloadFolder()); n != 1 || hits.Load() != 1 {
		t.Fatalf("%d files, %d transfers", n, hits.Load())
	}
	// The same recording found through another source's candidate.
	found := onlineTrack("other", "x")
	found.Candidates = []customsource.Candidate{{SourceID: "other", Key: "x"}, {SourceID: tr.SourceID, Key: tr.SourceKey}}
	if !a.downloadedSong(&found) {
		t.Fatal("matched candidate not known")
	}
	same := onlineTrack(tr.SourceID, "18")
	if a.downloadedSong(&same) || a.hasDownload(same, true) {
		t.Fatal("known by its name")
	}
}

// The row of an online song shows it is downloaded, and its button finds the
// file; once that is gone the row offers the download again.
func TestDownloadedOnlineSongRow(t *testing.T) {
	a, tr, _ := originApp(t)
	path := downloadNow(t, a, tr)
	shown := ""
	old := showInFolder
	showInFolder = func(p string) { shown = p }
	t.Cleanup(func() { showInFolder = old })
	a.library.lists = []model.Playlist{{ID: 42, Name: "测试歌单", Tracks: []model.Track{tr}}}
	a.route = route{page: pagePlaylist, id: 42}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	r, ok := tt.Find("歌曲")
	if !ok {
		t.Fatalf("no row: %q", tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Frame()
	// The sidebar has a 已下载 too: the row's is left of 添加到歌单.
	add := barElement(t, tt, "添加到歌单")
	tt.ClickAt(add.X-2-add.W/2, add.Y+add.H/2)
	if shown != path {
		t.Fatalf("showed %q, want %q", shown, path)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	shown = ""
	a.showDownloaded(path)
	if shown != "" || a.downloadedSong(&tr) || !strings.Contains(a.toast, "重新下载") {
		t.Fatalf("showed %q, toast %q", shown, a.toast)
	}
}

// A file deleted outside the app is noticed, and the song can be downloaded
// again, without a number after its name.
func TestDownloadAgainAfterFileDeleted(t *testing.T) {
	a, tr, hits := originApp(t)
	path := downloadNow(t, a, tr)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if a.playbackFile(tr) != "" {
		t.Fatal("the player is given a file that is gone")
	}
	a.checkOrigins() // the window gets the focus back
	if a.downloadedSong(&tr) {
		t.Fatal("still shown as downloaded")
	}
	if again := downloadNow(t, a, tr); again != path || hits.Load() != 2 {
		t.Fatalf("saved to %q, %d transfers", again, hits.Load())
	}
	if n := len(a.dl.origins.list); n != 1 {
		t.Fatalf("%d records", n)
	}
	// Deleted in the app, the record goes with the file.
	a.confirmDeleteDownload(model.Track{Name: "歌曲", LocalPath: path})
	a.deleteDownload()
	if _, err := os.Stat(path); !os.IsNotExist(err) || len(a.dl.origins.list) != 0 || a.downloadedSong(&tr) {
		t.Fatalf("after deletion: %v, %d records", err, len(a.dl.origins.list))
	}
}

// A drive unplugged and back brings the state back with it.
func TestDownloadedFileComesBack(t *testing.T) {
	a, tr, _ := originApp(t)
	path := downloadNow(t, a, tr)
	if err := os.Rename(path, path+".away"); err != nil {
		t.Fatal(err)
	}
	a.checkOrigins()
	if a.downloadedSong(&tr) {
		t.Fatal("shown as downloaded without its file")
	}
	if err := os.Rename(path+".away", path); err != nil {
		t.Fatal(err)
	}
	a.downloadIndependent(tr)
	if len(a.offline) != 0 || !a.downloadedSong(&tr) || a.playbackFile(tr) != path {
		t.Fatal("not known again")
	}
}

// The state outlives a restart, and a job that ended as the app quit.
func TestDownloadedOnlineSongRestart(t *testing.T) {
	a, tr, _ := originApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.downloadIndependent(tr)
	<-a.offline[offlineKey(tr)].stopped
	queue, err := os.ReadFile(a.offlinePath())
	if err != nil {
		t.Fatal(err)
	}
	a.quitting = true
	a.shutdownOffline()

	b := newTestApp()
	b.settings, b.dl.index = a.settings, a.dl.index
	b.pl.CustomSources.Store(a.pl.CustomSources.Load())
	if !b.hasDownload(tr, true) || !b.downloadedSong(&tr) || b.playbackFile(tr) == "" {
		t.Fatal("forgotten after a restart")
	}
	// Killed before the queue was saved, it is not downloaded once more.
	if err := os.WriteFile(b.offlinePath(), queue, 0o600); err != nil {
		t.Fatal(err)
	}
	b.restoreOffline()
	if len(b.offline) != 0 {
		t.Fatal("restored a finished download")
	}
}

// Another download folder does not make a song forgotten, whether its file
// stays behind or is moved along.
func TestDownloadedAcrossFolders(t *testing.T) {
	a, tr, _ := originApp(t)
	path := downloadNow(t, a, tr)
	dir := filepath.Join(t.TempDir(), "new")
	a.setDownloadFolder(dir)
	if a.downloadedFile(tr) != path {
		t.Fatal("forgotten with the folder changed")
	}
	a.downloadIndependent(tr)
	if len(a.offline) != 0 {
		t.Fatal("queued again")
	}
	moved := filepath.Join(dir, filepath.Base(path))
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	a.loadDownloads(true)
	if a.downloadedFile(tr) != moved || a.playbackFile(tr) != moved {
		t.Fatalf("moved file not found: %q", a.downloadedFile(tr))
	}
	if list := readOrigins(a.originsPath()); len(list) != 1 || list[0].Path != moved {
		t.Fatalf("records %+v", list)
	}
}

// A song pinned to a source plays only audio that came from that source.
func TestPlaybackFileKeepsPin(t *testing.T) {
	a, tr, _ := originApp(t)
	path := downloadNow(t, a, tr)
	pinned := tr
	pinned.PinnedSource = tr.SourceID
	if got := a.playbackFile(pinned); got != path {
		t.Fatalf("its own source: %q", got)
	}
	pinned.PinnedSource = "other"
	if got := a.playbackFile(pinned); got != "" {
		t.Fatalf("another source: %q", got)
	}
}

// Liked, listed, played or synced from the file, the song stays the online
// one: no path and no device-file identity gets out.
func TestDownloadedSongKeepsOnlineIdentity(t *testing.T) {
	a, next := openTestLibrary(t, filepath.Join(t.TempDir(), "library.sqlite"))
	next()
	src, tr, _ := originApp(t)
	path := downloadNow(t, src, tr)
	a.settings, a.dl.index = src.settings, src.dl.index
	a.ensureOrigins()

	file := model.Track{ID: downloadFileID(path), Name: "歌曲", LocalPath: path}
	a.toggleLike(&file)
	next()
	a.recordLocalPlay(file)
	next()
	a.changeLibrary(libraryCommand{kind: "create", name: "歌单", tracks: []model.Track{file}})
	next()
	for name, list := range map[string][]model.Track{"likes": a.localLikes(), "recent": a.localRecent(), "playlist": a.localPlaylists()[0].Tracks} {
		if len(list) != 1 || list[0].LocalPath != "" || list[0].SourceID != tr.SourceID || list[0].SourceKey != tr.SourceKey {
			t.Fatalf("%s: %+v", name, list)
		}
		if s := shareSong(list[0]); s.Source != tr.SourceID || s.Key != tr.SourceKey {
			t.Fatalf("%s synced as %+v", name, s)
		}
	}
	if !a.isLiked(&tr) || !a.isLiked(&file) {
		t.Fatal("the song and its file are liked apart")
	}
	a.pl.Cue([]model.Track{file})
	item, _ := a.pendingCloudProgress(1)
	if raw := string(item.Payload); !strings.Contains(raw, tr.SourceKey) || strings.Contains(raw, "device-file") || strings.Contains(raw, filepath.Base(path)) {
		t.Fatalf("progress payload %s", raw)
	}
	a.unlikeAll([]model.Track{file})
	next()
	if len(a.localLikes()) != 0 {
		t.Fatal("not unliked from the file")
	}
	// A file of the listener's own stays what it is.
	own := model.Track{ID: -5, LocalPath: filepath.Join(t.TempDir(), "own.wav")}
	if a.onlineSong(own).LocalPath != own.LocalPath {
		t.Fatal("own file changed")
	}
}

// Lists ask for the state each frame: it comes from memory.
func TestDownloadedStateReadsNoDisk(t *testing.T) {
	a, tr, _ := originApp(t)
	path := downloadNow(t, a, tr)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if !a.downloadedSong(&tr) {
		t.Fatal("the row looked at the disk")
	}
}

// Another device gets the queue played from downloaded files as online songs.
func TestDownloadedQueueSyncsOnline(t *testing.T) {
	srv, devA := round2Cloud(t)
	devB := round2bPair(t, srv)
	src, tr, _ := originApp(t)
	path := downloadNow(t, src, tr)

	a := syncTestApp(t)
	a.dl.index = src.dl.index
	a.ensureOrigins()
	a.privateCloud.device = devA
	a.settings.CloudSyncQueue = true
	a.playList([]model.Track{{ID: downloadFileID(path), Name: "歌曲", LocalPath: path}}, false)
	runSyncExtras(t, a)

	b := syncTestApp(t)
	b.privateCloud.device = devB
	b.settings.CloudSyncQueue = true
	runSyncExtras(t, b)
	q := b.pl.Queue()
	if len(q) != 1 || q[0].SourceID != tr.SourceID || q[0].SourceKey != tr.SourceKey || q[0].LocalPath != "" {
		t.Fatalf("the other device got %+v", q)
	}
}

// The file an online song plays from is not deleted under it.
func TestDeleteKeepsPlayingDownload(t *testing.T) {
	a, tr, _ := originApp(t)
	path := downloadNow(t, a, tr)
	a.pl.Cue([]model.Track{tr})
	a.pl.SetStream(&model.Stream{Path: path})
	a.confirmDeleteDownload(model.Track{Name: "歌曲", LocalPath: path})
	if a.dl.deletion.open || !strings.Contains(a.toast, "正在播放") {
		t.Fatalf("offered to delete it: %q", a.toast)
	}
	a.deleteDownloadItems(a.dl.items)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("deleted while playing")
	}
}
