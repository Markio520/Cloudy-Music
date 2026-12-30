package serverui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestBackupPolicySaveAndConflict(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manager.json")
	original := settings{Port: "19763", Base: "https://original.invalid", BackupKeep: 3}
	raw := bytes.Replace(original.encoded(), []byte("}"), []byte(`,"future":{"a":1}}`), 1)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	disk, err := readSettingsFile(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	w := &window{dir: dir, settings: disk.cfg, saved: disk.version, state: state{disk: disk}}
	w.Port, w.Base = "29763", "https://draft.invalid"
	w.Daily, w.BackupKeep = true, 14
	draft := w.settings
	apply, err := w.saveBackupTask()()
	if err != nil {
		t.Fatal(err)
	}
	// perform refreshes the disk snapshot before invoking the completion.
	w.disk, err = readSettingsFile(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	apply()
	if raw, err := os.ReadFile(path); err != nil || !bytes.Contains(raw, []byte("\"future\":{\"a\":1}")) {
		t.Fatal("unknown manager fields lost")
	}
	want := original
	want.Daily, want.BackupKeep = true, 14
	if w.disk.cfg != want || w.settings != draft || w.settingsConflict() {
		t.Fatalf("disk=%+v, draft=%+v, conflict=%t", w.disk.cfg, w.settings, w.settingsConflict())
	}

	// A different manager saves between clicking Save and acquiring the lock.
	w.Daily = false
	save := w.saveBackupTask()
	other := want
	other.Port = "39763"
	if err := os.WriteFile(path, other.encoded(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := save(); !errors.Is(err, errSettingsChanged) {
		t.Fatalf("stale policy change returned %v", err)
	}
	if got, err := load(dir); err != nil || got != other {
		t.Fatalf("external settings lost: %+v, %v", got, err)
	}
}

func TestBackupRestoreAvailability(t *testing.T) {
	snapshot := cloud.BackupInfo{Path: "snapshot.sqlite"}
	for _, tc := range []struct {
		name             string
		online, verified bool
	}{
		{"online", true, true},
		{"unverified", false, false},
		{"ready", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &window{page: pageBackup, state: state{online: tc.online, backups: []cloud.BackupInfo{snapshot}}}
			if tc.verified {
				w.preview = snapshot
			}
			tt := ui.NewTester(w.view, 1000, 840)
			tt.Frame()
			ready := !tc.online && tc.verified
			if !ready && !tt.HasText("停止服务并验证备份后可恢复") {
				t.Fatal("missing restore instructions", tt.Texts())
			}
			// Nothing can be restored while the service runs, so no button is offered.
			if err := tt.Click("恢复"); (err == nil) == tc.online {
				t.Fatalf("restore button offered=%t: %v", err == nil, err)
			}
			tt.Frame()
			if w.busy || tt.HasText("确认恢复") != ready {
				t.Fatalf("unexpected restore state: busy=%t, %v", w.busy, tt.Texts())
			}
		})
	}
}

func TestFormatBytesUnits(t *testing.T) {
	for n, want := range map[int64]string{
		999:       "999 字节",
		1_000:     "1.0 KB",
		25_500:    "25.5 KB",
		1_000_000: "1.00 MB",
	} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestBackupPolicyDisabledOnFirstRunAndSmallSnapshotSize(t *testing.T) {
	w := &window{
		page:     pageBackup,
		settings: settings{Port: "19763", Daily: true, BackupKeep: 14},
		state: state{
			firstRun: true,
			backups:  []cloud.BackupInfo{{Path: "small.sqlite", SizeBytes: 4200}},
		},
	}
	tt := ui.NewTester(w.view, 880, 620)
	tt.Frame()
	if !tt.HasText("4.2 KB") || tt.HasText("0.0 MB") {
		t.Fatalf("small backup snapshot should use formatBytes, got %v", tt.Texts())
	}
	if !tt.HasText("尚未生成启动配置文件") {
		t.Fatalf("missing first-run backup policy guidance: %v", tt.Texts())
	}
	// Switches apply at once, but there is no settings file to write yet.
	if err := tt.Click("自动备份开关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.busy || w.Daily || tt.HasText("保存策略") {
		t.Fatal("first run must keep the backup choice as a draft")
	}
}
