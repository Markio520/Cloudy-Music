package serverui

import (
	"path/filepath"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// R3-SRV-03: the window says which devices stop, and offers the copy that
// undoes the restore.
func TestRestoreNamesStoppedDevicesAndUndo(t *testing.T) {
	w, srv := liveWindow(t, cloud.Options{})
	link, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	device, err := cloud.Pair(t.Context(), link)
	if err != nil {
		t.Fatal(err)
	}
	path, err := srv.Backup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = device.Exchange(t.Context(), cloud.Batch{Changes: []cloud.Change{{ID: cloud.ID(), Kind: "create", List: cloud.ID(), Name: "歌单"}}}); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	info, err := cloud.RestoreServerBackup(w.dir, path, true)
	if err != nil {
		t.Fatal(err)
	}
	if text := restoredNotice(info); !strings.Contains(text, "停止同步") || !strings.Contains(text, "恢复前副本") {
		t.Fatal(text)
	}
	if text := restoredNotice(cloud.BackupInfo{}); strings.Contains(text, "停止同步") {
		t.Fatal(text)
	}
	w.page = pageBackup
	w.reload(t)
	if len(w.undo) != 1 || !strings.HasPrefix(filepath.Base(w.undo[0].Path), "pre-restore-") {
		t.Fatal(w.undo)
	}
	w.preview, err = cloud.VerifyBackup(w.undo[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	w.preview.MissingRecord = "restore-guard-1.json"
	w.reload(t)
	if w.preview.Path == "" {
		t.Fatal("the copy lost its check after a refresh")
	}
	// The consequences are asked about in a dialog once the copy is verified.
	w.confirm = "restore" + w.preview.Path
	tt := testerFor(w, 1000, 1200)
	for _, want := range []string{"恢复前副本", "在该备份之后同步过的设备会停止同步", "缺少恢复保护记录 restore-guard-1.json"} {
		if !strings.Contains(strings.Join(tt.Texts(), "\n"), want) {
			t.Error("missing", want, tt.Texts())
		}
	}
}

// R3-SRV-09: the upgrade notice belongs to the upgrade alone.
func TestUpgradeNoticeEndsWithTheUpgrade(t *testing.T) {
	w := &window{dir: t.TempDir(), settings: settings{Port: "19763"}, upgrading: true, closed: true}
	hold := make(chan struct{})
	defer close(hold)
	w.perform(func() (func(), error) { <-hold; return nil, nil })
	if tt := testerFor(w, 880, 620); !w.busy || tt.HasText("正在升级数据库") {
		t.Fatal(tt.Texts())
	}
}
