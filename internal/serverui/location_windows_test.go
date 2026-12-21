package serverui

import (
	"database/sql"
	"encoding/json"
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func legacyDirectory(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "旧版 数据")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", filepath.Join(dir, "server.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`CREATE TABLE devices(hash TEXT PRIMARY KEY);
 CREATE TABLE changes(seq INTEGER PRIMARY KEY,id TEXT UNIQUE,data BLOB);
 CREATE TABLE library(id TEXT PRIMARY KEY);
 INSERT INTO library VALUES(?);
 INSERT INTO devices VALUES(?);`, cloud.ID(), cloud.ID()); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	return dir
}
func TestDataLocationAndConfirmation(t *testing.T) {
	root := t.TempDir()
	dir, file, e := resolveLocation("", root)
	if e != nil || dir != filepath.Join(root, "data") {
		t.Fatal(e)
	}
	w := &window{dir: dir, location: file, exe: filepath.Join(root, "Cloudy Server.exe"), password: "not-persisted"}
	legacy := legacyDirectory(t)
	apply, e := w.selectDirectory(legacy)
	if e != nil {
		t.Fatal(e)
	}
	apply()
	if e = w.checkLocation(); e != nil {
		t.Fatal(e)
	}
	if w.dir != legacy || w.password != "" || w.migration == nil || w.migration.Devices != 1 {
		t.Fatal("incorrect preview")
	}
	if path, _, e := resolveLocation("", root); e != nil || path != legacy {
		t.Fatal(path, e)
	}
	if path, conf, e := resolveLocation(dir, root); e != nil || path != dir || conf != "" {
		t.Fatal("explicit directory did not take priority")
	}
	if e = start(legacy, w.daemon(), w.settings, ""); e == nil || !strings.Contains(e.Error(), "预览") {
		t.Fatal("silent migration", e)
	}
	db, e := sql.Open("sqlite", filepath.Join(legacy, "server.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO devices VALUES(?)", cloud.ID()); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	if e = startApproved(legacy, w.daemon(), w.settings, "", w.migration); e == nil || !strings.Contains(e.Error(), "已变化") {
		t.Fatal("stale confirmation", e)
	}
	old, e := cloud.PreviewMigration(legacy)
	if e != nil || old == nil || old.Devices != 2 {
		t.Fatal("unexpected migration", e)
	}
	if files, _ := filepath.Glob(filepath.Join(legacy, "pre-users-*")); len(files) > 0 {
		t.Fatal("preview wrote backup")
	}
	w.dir = dir
	if e = w.checkLocation(); e == nil {
		t.Fatal("stale manager started an untracked instance")
	}
}

func TestConfirmedDaemonMigration(t *testing.T) {
	exe := os.Getenv("CLOUDY_SERVER_TEST_DAEMON")
	if exe == "" {
		t.Skip("set CLOUDY_SERVER_TEST_DAEMON")
	}
	dir := legacyDirectory(t)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	cfg := settings{Port: fmt.Sprint(l.Addr().(*net.TCPAddr).Port)}
	l.Close()
	p, e := cloud.PreviewMigration(dir)
	if e != nil || p == nil {
		t.Fatal(e)
	}
	if e = startApproved(dir, exe, cfg, "", p); e != nil {
		t.Fatal(e)
	}
	defer cloud.CallLocalShutdown(dir)
	s, e := snapshot(dir, exe)
	if e != nil || !s.online || s.status.Library != p.Library || s.status.Devices != p.Devices || len(s.users) != 1 || !s.users[0].Admin {
		t.Fatal("incorrect migrated identity", e)
	}
	w := &window{dir: dir, exe: exe, location: filepath.Join(t.TempDir(), "location.json")}
	if _, e = w.selectDirectory(t.TempDir()); e == nil {
		t.Fatal("lost running service")
	}
	invite, ok, e := cloud.LocalInviteRegistration(dir)
	if e != nil || !ok || invite.Code != "" || !strings.Contains(invite.Link, "#register-") {
		t.Fatal("registration invite", e)
	}
	if _, e = cloud.Register(t.Context(), invite.Link, "新用户", cloud.ID(), "隔离设备"); e != nil {
		t.Fatal(e)
	}
	if _, e = cloud.Register(t.Context(), invite.Link, "重复用户", cloud.ID(), "隔离设备"); e == nil {
		t.Fatal("replayed invite")
	}
	if e = stop(dir); e != nil {
		t.Fatal(e)
	}
	if p, e = cloud.PreviewMigration(dir); e != nil || p != nil {
		t.Fatal("migration repeated", e)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "pre-users-*.sqlite"))
	if len(files) != 1 {
		t.Fatal("expected automatic backup")
	}
	b, e := cloud.VerifyBackup(files[0])
	if e != nil || b.SchemaVersion != 0 || b.Devices != 1 {
		t.Fatal("invalid backup", e)
	}
}

func TestMigrationRenderer(t *testing.T) {
	for i := range 2 {
		w := &window{dir: "D:\\私人云 测试\\旧版数据", location: "location.json", settings: settings{Port: "19763"}}
		w.migration = &cloud.MigrationPreview{BackupInfo: cloud.BackupInfo{Library: strings.Repeat("0123", 12), Devices: 3, Revision: 106, Changes: 106, SizeBytes: 3456900}}
		tt := ui.NewTester(w.view, 680, 648)
		tt.SetDark(i == 1)
		capture := func(name string) {
			t.Helper()
			if d := os.Getenv("CLOUDY_SERVER_SHOTS"); d != "" {
				f, e := os.Create(filepath.Join(d, fmt.Sprintf("server-%d-%s.png", i, name)))
				if e != nil {
					t.Fatal(e)
				}
				if e = png.Encode(f, tt.Image()); e != nil {
					t.Fatal(e)
				}
				f.Close()
			}
		}
		if !tt.HasText("选择数据目录") || tt.HasText("启动服务") {
			t.Fatal(tt.Texts())
		}
		capture("location")
		if e := tt.Click("预览旧库升级"); e != nil || !tt.HasText("确认升级并启动") {
			t.Fatal(e, tt.Texts())
		}
		capture("migration")
		if e := tt.Click("取消"); e != nil || w.confirm != "" || w.busy {
			t.Fatal("cancel did not exit preview")
		}
		w.online = true
		w.page = 1
		w.invite = cloud.Pairing{Link: "https://cloud.example.invalid#register-example", Expires: 1800000000}
		code, e := inviteBitmap(w.invite.Link)
		if e != nil {
			t.Fatal(e)
		}
		w.code = code
		tt.Frame()
		if !tt.HasText("生成注册邀请") || !tt.HasText("复制邀请链接") {
			t.Fatal(tt.Texts())
		}
		capture("registration")
	}
}

func TestRefuseInstallTreeAsData(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "安装 Cloudy")
	server := filepath.Join(root, "Server")
	if err := os.MkdirAll(server, 0700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(server, "Cloudy Server.exe")
	if err := os.WriteFile(filepath.Join(root, "Cloudy Music.exe"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, server, filepath.Join(server, "数据"), filepath.Join(root, "future", "data")} {
		if outsideInstall(dir, exe) == nil {
			t.Fatal("accepted unsafe data location", dir)
		}
	}
	if err := outsideInstall(filepath.Join(parent, "安装 Cloudy 数据"), exe); err != nil {
		t.Fatal(err)
	}
}

func TestSelectDirectoryClearsLogsAndEscapesBrokenControl(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "broken-old")
	nextDir := filepath.Join(root, "fresh-next")
	if err := os.MkdirAll(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nextDir, 0700); err != nil {
		t.Fatal(err)
	}
	// Simulate a stale control.json pointing to an unrelated/broken HTTP listener.
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not cloudy", http.StatusNotFound)
	}))
	defer badSrv.Close()
	raw, _ := json.Marshal(map[string]string{"addr": badSrv.Listener.Addr().String(), "token": "stale"})
	if err := os.WriteFile(filepath.Join(oldDir, "control.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	loc := filepath.Join(root, "location.json")
	exe := filepath.Join(t.TempDir(), "Cloudy Server.exe")
	w := &window{
		dir:          oldDir,
		location:     loc,
		exe:          exe,
		logLoaded:    true,
		logTail:      "stale log line",
		logErr:       "old read error",
		logTruncated: true,
	}
	apply, err := w.selectDirectory(nextDir)
	if err != nil {
		t.Fatalf("expected to escape broken control channel, got: %v", err)
	}
	if err := w.checkLocationFor(nextDir); err != nil {
		t.Fatalf("checkLocationFor(nextDir) failed: %v", err)
	}
	apply()
	if w.dir != nextDir || w.logLoaded || w.logTail != "" || w.logErr != "" || w.logTruncated {
		t.Fatalf("directory switch did not clear log state: dir=%q loaded=%v tail=%q err=%q trunc=%v",
			w.dir, w.logLoaded, w.logTail, w.logErr, w.logTruncated)
	}

	// Now verify an authenticated healthy status still blocks switching.
	liveSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(cloud.LocalStatus{Library: "live-lib"})
	}))
	defer liveSrv.Close()
	liveRaw, _ := json.Marshal(map[string]string{"addr": liveSrv.Listener.Addr().String(), "token": "live"})
	if err := os.WriteFile(filepath.Join(nextDir, "control.json"), liveRaw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.selectDirectory(t.TempDir()); err == nil {
		t.Fatal("expected running service to block directory switch")
	}
}
