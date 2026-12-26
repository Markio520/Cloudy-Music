package serverui

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// The draft's source version belongs to the window, not to the latest
// status refresh. Include unknown JSON fields and distinguish a missing file.
type settingsVersion [sha256.Size]byte
type settingsFile struct {
	cfg     settings
	version settingsVersion
}

var errSettingsChanged = errors.New("未启动服务。请核对磁盘上的设置后重试。")

func readSettingsFile(dir string, background bool) (settingsFile, error) {
	var f settingsFile
	raw, err := os.ReadFile(filepath.Join(dir, "manager.json"))
	if !background && errors.Is(err, os.ErrNotExist) {
		f.cfg.Port = "19763"
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err = json.Unmarshal(raw, &f.cfg); err != nil || f.cfg.Port == "" {
		return settingsFile{}, errors.New("无法读取启动设置，请检查 manager.json 的格式和端口")
	}
	f.version = sha256.Sum256(raw)
	return f, nil
}

func (v settingsVersion) check(dir string) error {
	current, err := readSettingsFile(dir, false)
	if err != nil || current.version != v {
		return errSettingsChanged
	}
	return nil
}

// Serialize the launch and publication, including the interval before the
// daemon creates its own lock. Windows releases this handle on process exit.
func lockManager(dir string) (windows.Handle, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return 0, errors.New("无法创建数据目录，请检查写入权限")
	}
	name, err := windows.UTF16PtrFromString(filepath.Join(dir, ".manager.lock"))
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, errors.New("无法锁定启动设置，请检查目录权限或等待其他管理窗口完成操作")
	}
	return handle, nil
}

func (cfg settings) encoded() []byte {
	data, _ := json.Marshal(cfg)
	return data
}

func (cfg settings) version() settingsVersion { return sha256.Sum256(cfg.encoded()) }

// The caller holds lockManager throughout. Recheck after a potentially slow
// startup too, so even settings edited outside this manager are detected.
func (v settingsVersion) save(dir string, cfg settings) error {
	return v.saveBytes(dir, cfg.encoded())
}
func (v settingsVersion) saveBytes(dir string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".manager-*")
	if err != nil {
		return err
	}
	path := tmp.Name()
	defer os.Remove(path)
	_, writeErr := tmp.Write(data)
	if err = errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	if err = v.check(dir); err != nil {
		return err
	}
	dst := filepath.Join(dir, "manager.json")
	if v == (settingsVersion{}) {
		// Move without replacement if a different process created the first file.
		from, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		to, err := windows.UTF16PtrFromString(dst)
		if err != nil {
			return err
		}
		return windows.MoveFile(from, to)
	}
	// A status refresh can briefly hold the old file without FILE_SHARE_DELETE.
	// Retry the atomic replacement, checking for external edits each time.
	for retry := 0; ; retry++ {
		err = os.Rename(path, dst)
		if retry == 5 || (!errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION)) {
			return err
		}
		time.Sleep(10 * time.Millisecond << retry)
		if err = v.check(dir); err != nil {
			return err
		}
	}
}

func (w *window) settingsConflict() bool {
	return w.diskErr != nil || w.saved != w.disk.version
}

func (w *window) settingsConflictView(k *kit) {
	if w.diskErr != nil {
		k.group("无法读取启动设置", func() {
			k.warnRow("配置文件异常", "请检查 manager.json 的格式与权限，修复后点击「刷新」。原文件已保留。", nil)
			w.directory(k)
		})
		return
	}
	k.group("启动设置已变化", func() {
		k.warnRow("检测到外部修改", "其他窗口可能已保存或移除了启动设置。为避免覆盖，已暂停启动。", nil)
		k.detailRow("重新载入", "重新载入会放弃本窗口未保存的连接、备份设置和网页管理密码。", func() {
			if k.action("reloadSettings", "重新载入设置", nil, w.busy, false).Clicked() {
				w.resetSelection()
				w.settings, w.saved = w.disk.cfg, w.disk.version
				w.password = ""
				w.setNotice("已载入设置，请核对后再启动。")
			}
		})
	})
}

// Persist only backup preferences. Unapplied address and port drafts stay local.
func (w *window) saveBackupTask() task {
	cfg := w.disk.cfg
	cfg.Daily, cfg.BackupKeep = w.Daily, w.backupKeep()
	return w.saveSettingsTask(cfg, "已保存备份策略，下次启动服务时生效")
}

// unsavedSettings reports a draft that a later start on its own would miss.
func (w *window) unsavedSettings() bool {
	if w.saved == (settingsVersion{}) || w.settingsConflict() {
		return false
	}
	draft, disk := w.settings, w.disk.cfg
	return strings.TrimSpace(draft.Port) != disk.Port || strings.TrimSpace(draft.Base) != disk.Base ||
		strings.TrimSpace(draft.TrustedProxies) != strings.TrimSpace(disk.TrustedProxies) ||
		draft.LAN != disk.LAN || draft.LANInterface != disk.LANInterface ||
		draft.Daily != disk.Daily || draft.backupKeep() != disk.backupKeep()
}

// saveSettings writes the settings the next start uses, however it comes about.
func (w *window) saveSettings(cfg settings, message string) {
	cfg.Port = strings.TrimSpace(cfg.Port)
	cfg.Base = strings.TrimSpace(cfg.Base)
	cfg.TrustedProxies = strings.TrimSpace(cfg.TrustedProxies)
	if _, err := cfg.arguments(w.dir, ""); err != nil {
		w.setNotice(err.Error())
		return
	}
	save := w.saveSettingsTask(cfg, message)
	w.perform(func() (func(), error) {
		apply, err := save()
		if err != nil {
			return nil, err
		}
		return func() {
			apply()
			w.settings = cfg
			w.editingBase, w.baseDraft = false, ""
			w.editingProxies, w.proxiesDraft = false, ""
		}, nil
	})
}

// backupPending reports that the running service still uses an older policy.
func (w *window) backupPending() bool {
	if !w.online || w.status.BackupInterval == "" || w.settingsConflict() {
		return false
	}
	every, err := time.ParseDuration(w.status.BackupInterval)
	return err == nil && ((every > 0) != w.disk.cfg.Daily || w.status.BackupKeep != w.disk.cfg.backupKeep())
}

func (w *window) saveSettingsTask(cfg settings, message string) task {
	dir, version := w.dir, w.saved
	return func() (func(), error) {
		guard, err := lockManager(dir)
		if err != nil {
			return nil, err
		}
		defer windows.CloseHandle(guard)
		raw, err := os.ReadFile(filepath.Join(dir, "manager.json"))
		if err != nil || sha256.Sum256(raw) != version {
			return nil, errSettingsChanged
		}
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(raw, &fields); err != nil || fields == nil {
			return nil, errSettingsChanged
		}
		known := map[string]any{"Port": cfg.Port, "Base": cfg.Base, "Daily": cfg.Daily, "BackupKeep": cfg.BackupKeep}
		if cfg.BackupKeep == 0 {
			delete(known, "BackupKeep")
		}
		trimmedProxies := strings.TrimSpace(cfg.TrustedProxies)
		if trimmedProxies != "" {
			known["TrustedProxies"] = trimmedProxies
		}
		if cfg.LAN {
			known["LAN"] = true
		}
		if cfg.LANInterface != "" {
			known["LANInterface"] = cfg.LANInterface
		}
		managedKeys := []string{"Port", "Base", "Daily", "BackupKeep", "TrustedProxies", "LAN", "LANInterface"}
		for key := range fields {
			for _, name := range managedKeys {
				if strings.EqualFold(key, name) {
					delete(fields, key)
				}
			}
		}
		for name, value := range known {
			fields[name], _ = json.Marshal(value)
		}
		raw, err = json.Marshal(fields)
		if err != nil {
			return nil, err
		}
		if err := version.saveBytes(dir, raw); err != nil {
			return nil, err
		}
		return func() {
			w.saved = sha256.Sum256(raw)
			w.setNotice(message)
		}, nil
	}
}
