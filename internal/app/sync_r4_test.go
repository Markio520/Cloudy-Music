package app

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

// proxyManifests puts a relay before dev's server. before runs ahead of each
// /v1/extras request and may answer it with a status; 0 passes it on.
func proxyManifests(t *testing.T, dev *cloud.Device, before func() int) {
	t.Helper()
	base := dev.Base
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/v1/extras" {
			if status := before(); status != 0 {
				w.WriteHeader(status)
				return
			}
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, base+r.URL.Path, bytes.NewReader(body))
		req.Header = r.Header
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		w.WriteHeader(res.StatusCode)
		_, _ = io.Copy(w, res.Body)
	}))
	t.Cleanup(h.Close)
	dev.Base = h.URL
}

func cloudManifests(t *testing.T, dev cloud.Device) map[string]cloud.PlaylistImportList {
	t.Helper()
	out, _, err := dev.ExchangeExtras(t.Context(), cloud.ExtrasBatch{})
	if err != nil {
		t.Fatal(err)
	}
	if v := playlistImportExtraFromItems(out.Items); v != nil {
		return v.Lists
	}
	return nil
}

func importCount(t *testing.T, db *sql.DB) (n int) {
	t.Helper()
	if err := db.QueryRow("SELECT COUNT(*) FROM playlist_import").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// R4-SYN-02：导入清单一直传不上去时只提示一次，间隔拉长，不挤掉旧的自动备份；
// 恢复后不用操作就补传。
func TestRefusedManifestRetriesQuietly(t *testing.T) {
	oldPoll, oldDelays, oldLong := autoSyncPollInterval, autoSyncRetryDelays, autoSyncLongRetryInterval
	autoSyncPollInterval = 100 * time.Millisecond
	autoSyncRetryDelays, autoSyncLongRetryInterval = []time.Duration{600 * time.Millisecond}, 600*time.Millisecond
	defer func() {
		autoSyncPollInterval, autoSyncRetryDelays, autoSyncLongRetryInterval = oldPoll, oldDelays, oldLong
	}()
	for _, imported := range []bool{true, false} {
		t.Run(fmt.Sprintf("imported=%v", imported), func(t *testing.T) {
			_, dev := round2Cloud(t)
			direct := dev
			var refuse atomic.Bool
			var tries atomic.Int32
			refuse.Store(true)
			proxyManifests(t, &dev, func() int {
				tries.Add(1)
				if refuse.Load() {
					return http.StatusNotFound
				}
				return 0
			})
			db, path := safetyDB(t)
			dir := filepath.Dir(path)
			if imported {
				safetyImport(t, db, playlistImportRevMoonSun)
			}
			db.Close()
			h := newAutoSyncHarness(t, dir, loadSettingsFrom(filepath.Join(dir, "settings.json")), dev, true)
			h.read(func(a *app) bool { a.startLibrarySync(dir, false); return true })
			h.wait("first bind", func(a *app) bool { return !a.privateCloud.pendingBind && !a.privateCloud.busy })
			if err := os.MkdirAll(filepath.Join(dir, "backups"), 0o700); err != nil {
				t.Fatal(err)
			}
			for i := range 5 {
				name := filepath.Join(dir, "backups", fmt.Sprintf("autosync-20200101-00000%d.sqlite", i))
				if err := os.WriteFile(name, []byte("useful"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			before, start := heldBackups(t, dir), tries.Load()
			toasts, began := 0, time.Now()
			for tries.Load() < start+4 && time.Since(began) < 15*time.Second {
				h.read(func(a *app) bool {
					a.toasts = slices.DeleteFunc(a.toasts, func(m ui.Toast) bool {
						if strings.Contains(m.Title, "旧版服务端") {
							toasts++
							return true
						}
						return false
					})
					return true
				})
				time.Sleep(5 * time.Millisecond)
			}
			if tries.Load() < start+4 {
				t.Fatal("the manifest was not tried again")
			}
			if took := time.Since(began); took < 1500*time.Millisecond {
				t.Errorf("four tries within %v", took)
			}
			if want := map[bool]int{true: 1}[imported]; toasts != want {
				t.Errorf("%d notices, want %d", toasts, want)
			}
			if now := heldBackups(t, dir); now != before {
				t.Errorf("retries changed the automatic backups:\n%s", now)
			}
			if !imported {
				return
			}
			refuse.Store(false)
			waitUntil(t, "the manifest on the server", 8*time.Second, func() bool { return len(cloudManifests(t, direct)) == 1 })
			h.wait("a clean state", func(a *app) bool {
				return a.privateCloud.heldReason == "" && a.playlistImport.syncNotice == ""
			})
		})
	}
}

// R4-SYN-03：只有云端真的有了本机的清单，才能记成已同步。
func TestManifestCursorCoversOnlyWhatTheCloudHas(t *testing.T) {
	t.Run("edited during the exchange", func(t *testing.T) {
		_, dev := round2Cloud(t)
		direct := dev
		db, _ := safetyDB(t)
		id := safetyImport(t, db, playlistImportRevMoonSun)
		repairSync(t, db, dev)
		safetyReimport(t, db, id, playlistImportRevMoonSun+"Mid,Lee,Album,1000\n")
		calls := 0
		proxyManifests(t, &dev, func() int {
			if calls++; calls == 1 {
				safetyReimport(t, db, id, playlistImportRevStars)
			}
			return 0
		})
		repairSync(t, db, dev)
		repairSync(t, db, dev)
		for _, li := range cloudManifests(t, direct) {
			if li.Rev != 3 || len(li.Entries) != 4 {
				t.Errorf("the cloud has revision %d with %d entries, want 3 with 4", li.Rev, len(li.Entries))
			}
		}
		calls = 0
		repairSync(t, db, dev)
		if calls != 1 {
			t.Errorf("%d requests with nothing new, want 1", calls)
		}
	})
	t.Run("two devices at once", func(t *testing.T) {
		srv, dev := round2Cloud(t)
		direct, peer := dev, round2bPair(t, srv)
		a, _ := safetyDB(t)
		b, _ := safetyDB(t)
		safetyImport(t, a, playlistImportRevMoonSun)
		safetyImport(t, b, playlistImportRevStars)
		calls := 0
		proxyManifests(t, &dev, func() int {
			if calls++; calls == 2 {
				repairSync(t, b, peer)
			}
			return 0
		})
		for range 3 {
			repairSync(t, a, dev)
			repairSync(t, b, peer)
		}
		if n := len(cloudManifests(t, direct)); n != 2 {
			t.Errorf("%d manifests on the server, want 2", n)
		}
		if x, y := importCount(t, a), importCount(t, b); x != 2 || y != 2 {
			t.Errorf("the devices know %d and %d imports, want 2 and 2", x, y)
		}
	})
	t.Run("before its playlist", func(t *testing.T) {
		srv, dev := round2Cloud(t)
		peer := round2bPair(t, srv)
		a, _ := safetyDB(t)
		b, _ := safetyDB(t)
		calls := 0
		proxyManifests(t, &dev, func() int {
			if calls++; calls == 1 {
				safetyImport(t, b, playlistImportRevStars)
				repairSync(t, b, peer)
			}
			return 0
		})
		repairSync(t, a, dev)
		repairSync(t, a, dev)
		if n := importCount(t, a); n != 1 {
			t.Errorf("%d imports, want 1", n)
		}
		calls = 0
		repairSync(t, a, dev)
		if calls != 1 {
			t.Errorf("%d requests with nothing new, want 1", calls)
		}
	})
	t.Run("a chosen song kept", func(t *testing.T) {
		srv, dev := round2Cloud(t)
		peer := round2bPair(t, srv)
		a, _ := safetyDB(t)
		b, _ := safetyDB(t)
		id := safetyImport(t, a, playlistImportRevMoonSun)
		repairSync(t, a, dev)
		there := round2bFindList(repairSync(t, b, peer), "Imported").ID
		for _, cmd := range []*playlistImportCommand{
			{Op: "match", Playlist: there, Matches: []playlistImportMatchUpdate{safetyMatch(2, "sunkey", "Sun")}},
			{Op: "choose", Playlist: there, Pos: 2, SourceID: "demo", SourceKey: "sunkey"},
		} {
			if err := safetyImportCmd(t, b, cmd); err != nil {
				t.Fatal(err)
			}
		}
		safetyReimport(t, a, id, "Moon,Lee,Album,180000\nStar,Lee,Album,170000\n")
		repairSync(t, a, dev)
		repairSync(t, b, peer)
		repairSync(t, b, peer)
		repairSync(t, a, dev)
		safetyReimport(t, a, id, "Moon,Lee,Album,180000\nStar,Lee,Album,170000\nMars,Lee,Album,1000\n")
		repairSync(t, a, dev)
		repairSync(t, b, peer)
		if n := playlistImportSyncNotice(b); n != "" {
			t.Errorf("a false conflict: %s", n)
		}
	})
}

// R4-SYN-06：重新导入去掉重复的歌后，另一台设备也只剩一份。
func TestPeerDropsRepeatedSongAfterReimport(t *testing.T) {
	srv, dev := round2Cloud(t)
	peer := round2bPair(t, srv)
	a, _ := safetyDB(t)
	b, _ := safetyDB(t)
	id := safetyImport(t, a, playlistImportRevMoonSun+"Moon,Lee,Album,180000\n")
	repairSync(t, a, dev)
	there := round2bFindList(repairSync(t, b, peer), "Imported").ID
	if got := safetyNames(t, b, there); got != "Moon,Sun,Moon" {
		t.Fatalf("the peer has %s", got)
	}
	extra := safetySong("Extra")
	safetyDo(t, b, libraryCommand{kind: "add", id: there, tracks: []model.Track{extra}})
	safetyReimport(t, a, id, playlistImportRevMoonSun)
	for range 2 {
		repairSync(t, a, dev)
		repairSync(t, b, peer)
	}
	if got := safetyNames(t, b, there); got != "Moon,Sun,Extra" {
		t.Errorf("the peer has %s, want Moon,Sun,Extra", got)
	}
}

// R4-SYN-04：本机没传过的歌词偏移不能被云端内容整份替换。
func TestLyricOffsetsOnlyHereSurvive(t *testing.T) {
	const x, y, z = "demo\x00x", "demo\x00y", "demo\x00z"
	set := func(a *app, key string, v int) {
		if a.settings.CloudLyricOffsets == nil {
			a.settings.CloudLyricOffsets = map[string]int{}
		}
		a.settings.CloudLyricOffsets[key] = v
		a.privateCloud.offsetEdits = map[string]bool{key: true}
		a.markCloudExtraDirty("lyric_offset")
	}
	want := func(what string, a *app, m map[string]int) {
		t.Helper()
		if got := a.settings.CloudLyricOffsets; fmt.Sprint(got) != fmt.Sprint(m) {
			t.Errorf("%s: %v, want %v", what, got, m)
		}
	}
	srv, dev := round2Cloud(t)
	a, b := syncTestApp(t), syncTestApp(t)
	a.privateCloud.device, b.privateCloud.device = dev, round2bPair(t, srv)
	a.settings.CloudSyncLyricOffset = true
	set(a, x, 100)
	runSyncExtras(t, a)

	// Set before the listener turned syncing on.
	b.settings.CloudLyricOffsets = map[string]int{x: 900, y: 200}
	b.settings.CloudSyncLyricOffset = true
	runSyncExtras(t, b)
	want("just turned on", b, map[string]int{x: 100, y: 200})
	runSyncExtras(t, b)
	runSyncExtras(t, a)
	want("the peer", a, map[string]int{x: 100, y: 200})

	// Both change something before either has heard of the other.
	set(a, x, 300)
	set(b, z, 400)
	runSyncExtras(t, a)
	runSyncExtras(t, b)
	want("changed meanwhile", b, map[string]int{x: 300, y: 200, z: 400})
	runSyncExtras(t, b)
	runSyncExtras(t, a)
	want("the peer", a, map[string]int{x: 300, y: 200, z: 400})

	// Both change the same song: the later upload stays.
	set(a, x, 500)
	set(b, x, 600)
	runSyncExtras(t, a)
	runSyncExtras(t, b)
	runSyncExtras(t, b)
	runSyncExtras(t, a)
	want("same song", a, map[string]int{x: 600, y: 200, z: 400})

	// A reset still reaches the peer.
	delete(a.settings.CloudLyricOffsets, y)
	a.markCloudExtraDirty("lyric_offset")
	runSyncExtras(t, a)
	runSyncExtras(t, b)
	want("after a reset", b, map[string]int{x: 600, z: 400})
}

// R4-SYN-07：强制退出留下的整库副本会清理，正在用的和其他文件不动。
func TestStaleStagesAreRemoved(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	make := func(name string, stale bool) {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "library.sqlite"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if stale {
			if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	make(".snapshot-1", true)
	make(".autosnapshot-1", true)
	make(".restore-1", true)
	make(".snapshot-2", false)
	make("backups", true)
	commands, done := newLibraryRun(t, filepath.Join(dir, "library.sqlite"))
	close(commands)
	<-done
	for name, kept := range map[string]bool{".snapshot-1": false, ".autosnapshot-1": false, ".restore-1": false, ".snapshot-2": true, "backups": true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != kept {
			t.Errorf("%s kept: %v, want %v", name, err == nil, kept)
		}
	}
}

func newLibraryRun(t *testing.T, path string) (chan libraryCommand, chan struct{}) {
	t.Helper()
	commands, done := make(chan libraryCommand), make(chan struct{})
	go runLibrary(path, commands, done, func(_ libraryCommand, _ []model.Playlist, err error) {
		if err != nil {
			t.Error(err)
		}
	})
	return commands, done
}
