package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

var autoSyncPollInterval = 30 * time.Second

type privateCloudState struct {
	pendingDir                   string // keep new credentials in memory until a successful bind
	scopeDraft                   libraryScope
	profileCheck                 *boundProfileCheck
	profileNotice                string
	restore                      *firstRestore
	account                      accountForm
	own                          ownDeviceState
	profile                      *cloud.Profile
	mode                         int
	pairBase, pairCode, pairName string
	identity                     cloud.Identity
	gen                          int
	cancel                       context.CancelFunc
	extrasCancel                 context.CancelFunc
	server                       *cloud.Server
	device                       cloud.Device
	invite                       string
	code                         *qr.Code
	devices                      []string
	packages                     []string
	// packageInfos is the metadata list from newer servers; packagesLegacy
	// marks the fallback to bare IDs from an older server.
	packageInfos   []cloud.PackageInfo
	packagesLegacy bool
	summary        string
	busy           bool
	syncing        bool
	connectionOpen bool
	packsOpen      bool
	profileOpen    bool
	backupOpen     bool
	extrasOpen     bool
	devicesOpen    bool

	lastSuccess        time.Time
	lastError          string
	pendingOps         int
	conflictCopies     []conflictCopy
	libraryMismatch    bool
	pendingBind        bool
	backups            []localBackupInfo
	restorePreview     *localBackupInfo
	pendingResume      *cloud.ProgressExtra
	pendingRemoteQueue *cloud.QueueExtra
	extrasAfter        int64
	extraAfter         map[string]int64
	extraDirty         map[string]bool
	extraDirtyGen      map[string]uint64
	extraSyncedHash    map[string]string
	extrasReqSeq       uint64
	autoSyncTimer      *time.Timer
	autoPullTimer      *time.Timer
	autoSyncFailures   int
	autoSyncQueued     bool
	// revoked marks a device the server refused (ErrUnauthorized): automatic
	// upload, polling and queued work stop until a new pairing confirms.
	revoked         bool
	dataDirOverride string
	postOverride    func(func())
}

func (a *app) cloudPost(fn func()) {
	if a.privateCloud.postOverride != nil {
		a.privateCloud.postOverride(fn)
		return
	}
	a.post(fn)
}

func (s *privateCloudState) canUpload() bool {
	return s.device.Token != "" && s.device.Library != "" && !s.pendingBind && !s.libraryMismatch && !s.revoked
}

// The same library can be paired again with a different token. A disconnect
// also invalidates requests if the same credential is loaded again.
func (s *privateCloudState) owns(device cloud.Device, gen int) bool {
	return gen == s.gen && device == s.device
}

// stopAutoTimers cancels the debounce, poll and retry timers and drops any
// queued upload: nothing automatic is left to run for this device.
func (s *privateCloudState) stopAutoTimers() {
	if s.autoSyncTimer != nil {
		s.autoSyncTimer.Stop()
		s.autoSyncTimer = nil
	}
	if s.autoPullTimer != nil {
		s.autoPullTimer.Stop()
		s.autoPullTimer = nil
	}
	s.autoSyncQueued = false
}

// markCloudRevoked records that the server refused this device's
// authorization: automatic uploads, polling and queued tasks stop, local edits
// and the listener's auto sync switch stay as they are, and a restart does not
// restore a device known to be revoked. Pairing again clears it.
func (a *app) markCloudRevoked() {
	s := &a.privateCloud
	s.revoked = true
	s.stopAutoTimers()
	if s.cancel != nil {
		s.cancel()
	}
	if s.extrasCancel != nil {
		s.extrasCancel()
	}
	if lib := s.device.Library; lib != "" && !slices.Contains(a.settings.CloudRevokedLibraries, lib) {
		a.settings.CloudRevokedLibraries = append(a.settings.CloudRevokedLibraries, lib)
		a.settings.save()
	}
}

// clearCloudRevoked forgets a revocation after a new pairing confirmed the
// library: automatic sync then resumes according to the listener's choice.
func (a *app) clearCloudRevoked(library string) {
	a.privateCloud.revoked = false
	if library == "" || !slices.Contains(a.settings.CloudRevokedLibraries, library) {
		return
	}
	a.settings.CloudRevokedLibraries = slices.DeleteFunc(a.settings.CloudRevokedLibraries, func(v string) bool { return v == library })
	a.settings.save()
}

// noteCloudError records a refused authorization seen by any cloud call so no
// automatic upload, poll or queued task goes out for that device again.
func (a *app) noteCloudError(err error) {
	if a.privateCloud.device.Token != "" && errors.Is(err, cloud.ErrUnauthorized) {
		a.privateCloud.lastError = err.Error()
		a.markCloudRevoked()
	}
}

// afterCloudBusy resumes automatic sync once an operation that held busy has
// ended: an edit made meanwhile goes out now, and polling is scheduled again
// so another device's change still arrives with no user action.
func (a *app) afterCloudBusy() {
	s := &a.privateCloud
	if s.busy {
		return
	}
	if !a.settings.CloudAutoSync || !s.canUpload() {
		s.autoSyncQueued = false
		return
	}
	if s.autoSyncQueued {
		s.autoSyncQueued = false
		a.triggerAutoSyncDebounced()
		return
	}
	a.scheduleAutoSyncPoll()
}

// applyJob copies the fields a background cloud job may change, keeping the
// flags other code set meanwhile (queued upload, timers, last success). It
// reports whether the job switched to a different device authorization.
func (s *privateCloudState) applyJob(next privateCloudState) (switched bool) {
	switched = next.device != s.device
	s.server, s.device, s.invite, s.code = next.server, next.device, next.invite, next.code
	s.devices, s.packages, s.packageInfos, s.packagesLegacy = next.devices, next.packages, next.packageInfos, next.packagesLegacy
	s.summary, s.pendingBind, s.pendingDir = next.summary, next.pendingBind, next.pendingDir
	s.identity = next.identity
	if switched || next.pendingBind {
		s.libraryMismatch = next.libraryMismatch
	}
	s.own = next.own
	s.profile = next.profile
	s.restore = next.restore
	if !s.pendingBind || s.restore != nil && s.restore.library != s.device.Library {
		s.restore = nil
	}
	if switched {
		s.profile = nil
		s.account = accountForm{}
		s.own = ownDeviceState{}
		s.cancelPending()
		s.resetExtrasState()
		s.revoked = next.revoked
	}
	return switched
}

func (s *privateCloudState) cancelPending() {
	s.scopeDraft = 0
	s.profileCheck = nil
	s.profileNotice = ""
	s.gen++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.extrasCancel != nil {
		s.extrasCancel()
		s.extrasCancel = nil
	}
	if s.autoSyncTimer != nil {
		s.autoSyncTimer.Stop()
		s.autoSyncTimer = nil
	}
	if s.autoPullTimer != nil {
		s.autoPullTimer.Stop()
		s.autoPullTimer = nil
	}
	s.autoSyncQueued = false
	s.busy, s.syncing = false, false
}

func (s *privateCloudState) resetExtrasState() {
	s.extrasAfter = 0
	s.extraAfter = nil
	s.pendingResume = nil
	s.pendingRemoteQueue = nil
	s.extraDirty = nil
	s.extraDirtyGen = nil
	s.extraSyncedHash = nil
	s.extrasReqSeq++
}

func (a *app) markCloudExtraDirty(kind string) {
	if a.privateCloud.extraDirty == nil {
		a.privateCloud.extraDirty = make(map[string]bool)
	}
	if a.privateCloud.extraDirtyGen == nil {
		a.privateCloud.extraDirtyGen = make(map[string]uint64)
	}
	a.privateCloud.extraDirty[kind] = true
	a.privateCloud.extraDirtyGen[kind]++
	if kind == "queue" {
		a.privateCloud.pendingRemoteQueue = nil
	}
}

func (a *app) cloudExtraEnabled(kind string) bool {
	switch kind {
	case "history":
		return a.settings.CloudSyncHistory
	case "progress":
		return a.settings.CloudSyncProgress
	case "queue":
		return a.settings.CloudSyncQueue
	case "lyric_offset":
		return a.settings.CloudSyncLyricOffset
	default:
		return false
	}
}

func (a *app) resetCloudExtraKind(kind string) {
	s := &a.privateCloud
	delete(s.extraAfter, kind)
	delete(s.extraDirty, kind)
	delete(s.extraSyncedHash, kind)
	if kind == "queue" {
		s.pendingRemoteQueue = nil
	}
	if kind == "progress" {
		s.pendingResume = nil
	}
}

func (a *app) onCloudExtraToggle(kind string, enabled bool) {
	a.resetCloudExtraKind(kind)
	if enabled && a.privateCloud.canUpload() {
		a.syncCloudExtras(false)
	}
}

func extraPayloadHash(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// SQLite takes a consistent snapshot even when playback history is being written.
func backupLibrary(dir string) (string, error) {
	target := filepath.Join(dir, "backups")
	if err := os.MkdirAll(target, 0700); err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "library.sqlite"))
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// The library worker may be committing a gesture on the same file; wait
	// briefly for its lock instead of failing the backup (and the sync).
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		return "", err
	}
	path := filepath.Join(target, "library-"+time.Now().Format("20060102-150405.000000000")+".sqlite")
	// Stage outside the ordinary backup directory. A failed migration
	// leaves the active database intact, possibly with private cover URLs.
	if _, err := libraryVersion(db); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return "", err
	}
	defer os.Remove(stage)
	tmp := filepath.Join(stage, "library.sqlite")
	defer os.Remove(tmp)
	if _, err = db.Exec("VACUUM INTO ?", tmp); err != nil {
		return "", err
	}
	snapshot, err := sql.Open("sqlite", tmp)
	if err != nil {
		return "", err
	}
	dirty, err := hasTemporaryCovers(snapshot)
	closeErr := snapshot.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if dirty {
		return "", fmt.Errorf("曲库封面尚未完成清理，已取消备份")
	}
	if _, err := inspectLocalBackup(tmp); err != nil {
		return "", err
	}
	if err = os.Rename(tmp, path); err != nil {
		return "", err
	}
	pruneLocalBackups(dir, 10)
	return path, nil
}

func isLoopbackBase(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func validateCloudPublicBase(raw string) (string, error) {
	clean := strings.TrimRight(strings.TrimSpace(raw), "/")
	if clean == "" {
		return "", nil
	}
	u, err := url.Parse(clean)
	if err != nil || u.Host == "" {
		return "", errors.New("请输入有效的 HTTPS 根地址，例如 https://music.example.com")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		if strings.EqualFold(u.Scheme, "http") && isLoopbackBase(clean) {
			return clean, nil
		}
		return "", errors.New("跨设备入口仅允许使用可信 HTTPS 根地址 (https://...)")
	}
	return clean, nil
}

func (a *app) effectiveCloudPublicBase() (string, error) {
	raw := strings.TrimSpace(a.settings.CloudPublicBase)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("CLOUDY_MUSIC_PUBLIC_BASE"))
	}
	return validateCloudPublicBase(raw)
}

// cloudJob runs one private cloud operation in the background and writes its
// result back on the main thread. Every exit (success, failure, a generation
// that no longer matches) leaves busy false, and the ones that still belong to
// this device resume automatic sync so an edit made meanwhile is not stranded.
func (a *app) cloudJob(job func(context.Context, *privateCloudState) error) {
	s := &a.privateCloud
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	s.cancel = cancel
	device, gen := s.device, s.gen
	next := *s
	s.busy = true
	go func() {
		err := job(ctx, &next)
		cancel()
		a.cloudPost(func() {
			if !s.owns(device, gen) {
				return
			}
			s.busy = false
			s.cancel = nil
			if err != nil {
				if s.device.Token == "" || s.pendingBind {
					s.lastError = err.Error()
					if errors.Is(err, cloud.ErrUnauthorized) {
						s.lastError = "配对码或邀请已失效，请在原设备上重新生成。"
					}
				}
				if errors.Is(err, cloud.ErrProfileConflict) {
					s.profile = nil
				}
				a.noteCloudError(err)
				switch {
				case s.device.Token == "" && s.mode == 1:
					a.say("cloud", s.lastError)
				case errors.Is(err, cloud.ErrAccountBusy), errors.Is(err, cloud.ErrNameTaken), errors.Is(err, cloud.ErrAccountDenied), errors.Is(err, cloud.ErrAccountUnsupported), errors.Is(err, cloud.ErrProfileConflict), errors.Is(err, cloud.ErrProfileUnsupported):
					a.say("cloud", err.Error())
				default:
					a.say("cloud", "操作失败，请检查地址、授权或目录权限")
				}
				a.afterCloudBusy()
				return
			}
			if s.device.Token == "" || s.pendingBind {
				s.lastError = ""
			}
			if s.applyJob(next) && s.revoked {
				s.lastError = cloud.ErrUnauthorized.Error()
				a.markCloudRevoked()
			}
			a.afterCloudBusy()
		})
	}()
}

// Reading a protected file is not a new pairing. Keep known denials even
// offline, and record a first explicit refusal during preview.
func (a *app) loadCloudDevice(dir string) {
	active, pending := a.library.scopeLibrary, a.library.scopePending
	bound := slices.Clone(a.settings.CloudBoundLibraries)
	revoked := slices.Clone(a.settings.CloudRevokedLibraries)
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		d, ok, err := loadProtectedDevice(dir)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("未找到已保存的设备凭据")
		}
		n.device = d
		n.revoked = slices.Contains(revoked, d.Library)
		n.pendingDir = ""
		n.pendingBind = pending || !slices.Contains(bound, d.Library) || active != d.Library
		n.libraryMismatch = active != "" && active != d.Library
		n.restore = nil
		if !n.revoked {
			n.summary, err = previewCloudCtx(ctx, d)
			if n.pendingBind && err == nil {
				n.restore, err = firstRestorePreview(ctx, d)
			}
			n.revoked = errors.Is(err, cloud.ErrUnauthorized)
			if err == nil {
				n.identity, _ = d.Identity(ctx)
			}
		}
		return nil
	})
}

// Keep less common actions searchable even when their disclosure is closed.
func (k *settingsKit) cloudSection(key, title string, open *bool, rows func()) {
	if k.searching {
		q := k.query
		if k.match(title) {
			k.query = ""
		}
		rows()
		k.query = q
		return
	}
	k.opens("cloud-"+key, title, title, "", *open, func() { *open = !*open })
	if *open {
		rows()
	}
}

func (a *app) cloudSettings(k *settingsKit) {
	s := &a.privateCloud
	dir, err := a.cloudDataDir()
	if err != nil {
		k.group("", func() {
			k.rowOf(settingRow{label: "无法打开音乐库", desc: "请检查本机数据目录的访问权限。", warn: true}, func() {})
		})
		return
	}
	if s.mode == 2 {
		a.serverSettings(k)
		a.legacyCloudSettings(k, dir)
	}
	if s.mode != 2 || s.server != nil {
		switch {
		case s.device.Token == "":
			a.cloudConnectRows(k, dir)
		case s.revoked:
			k.group("", func() {
				a.cloudAction(k, "授权已失效", "本机音乐库已保留。请用新的邀请或账号重新连接。", "重新连接", func() {
					s.cancelPending()
					*s = privateCloudState{mode: s.mode, gen: s.gen, server: s.server}
				})
			})
		case s.pendingBind:
			k.group("确认要同步的内容", func() {
				a.cloudIdentityRows(k)
				a.firstRestoreRows(k, dir)
			})
		default:
			a.cloudSyncRows(k, dir)
		}
	}
	if len(s.conflictCopies) > 0 {
		k.group("删除冲突恢复副本", func() {
			for _, cp := range s.conflictCopies {
				copyItem := cp
				desc := fmt.Sprintf("%d 首歌曲 · %s", len(copyItem.Tracks), copyItem.Reason)
				k.row(copyItem.Name, desc, func() {
					k.menu("conflict-"+copyItem.ID, "处理冲突副本", "保留中", []string{"恢复为新歌单", "忽略副本"}, func(i int) {
						if i == 0 {
							a.changeLibrary(libraryCommand{kind: "restore_conflict", conflictID: copyItem.ID})
						} else {
							a.changeLibrary(libraryCommand{kind: "dismiss_conflict", conflictID: copyItem.ID})
						}
					})
				})
			}
		})
	}
	k.group("更多", func() {
		if s.device.Token != "" {
			a.ownDevices(k, dir)
			k.cloudSection("connection", "连接详情", &s.connectionOpen, func() {
				if !s.pendingBind {
					a.cloudIdentityRows(k)
				}
				if !s.pendingBind && !s.revoked {
					a.cloudButton(k, "preview", "刷新云端内容", "只读取服务器上的曲目数量，不发送本地曲库", "预览", func() {
						a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
							summary, err := previewCloudCtx(ctx, n.device)
							n.summary = summary
							if err == nil {
								n.identity, _ = n.device.Identity(ctx)
							}
							return err
						})
					})
				}
				a.cloudModeRow(k)
				k.helpRow("断开本机连接", "移除本机保存的登录信息，保留音乐库。", func() {
					k.confirm("cloud-disconnect", "断开", s.busy, func() {
						s.cancelPending()
						clearProtectedDevice(dir)
						mode, srv := s.mode, s.server
						*s = privateCloudState{mode: mode, gen: s.gen, server: srv}
						a.say("cloud", "已断开当前设备授权")
					})
				})
			})
		}
		if s.canUpload() {
			k.cloudSection("sources", "私人音源包", &s.packsOpen, func() {
				a.cloudButton(k, "packages", "服务器上的音源包", "仅下载你选择的包。搜索和播放由本机直连音源", "获取列表", func() {
					a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
						err := a.listCloudPackages(ctx, n)
						if err == nil && len(n.packageInfos) == 0 && len(n.packages) == 0 {
							a.post(func() { a.say("cloud", "服务器没有可用音源包") })
						}
						return err
					})
				})
				if len(s.packageInfos) > 0 {
					for _, info := range s.packageInfos {
						info := info
						k.row(info.ID+" · v"+info.Version, packageInfoDesc(info), func() {
							if k.button("download-"+info.ID, "查看并安装…", nil, s.busy, false).Clicked() {
								a.downloadCloudPackage(info.ID)
							}
						})
					}
				} else {
					for _, id := range s.packages {
						id := id
						a.cloudButton(k, "download-"+id, id, "下载并预览来源、权限和指纹", "查看音源包…", func() {
							a.downloadCloudPackage(id)
						})
					}
				}
			})
			k.cloudSection("profile", "换机恢复", &s.profileOpen, func() { a.profileSettings(k, dir) })
		}
		k.cloudSection("backup", "本地备份与恢复", &s.backupOpen, func() { a.cloudBackupRows(k, dir) })
		if s.device.Token == "" {
			a.cloudModeRow(k)
		}
	})
}

func (a *app) cloudModeRow(k *settingsKit) {
	s := &a.privateCloud
	k.row("使用方式", "选择本地模式、连接服务器或创建服务器", func() {
		modes := []string{"本地模式", "连接服务器", "创建服务器"}
		if s.busy {
			ui.Text(k.context(), modes[s.mode]).TextColor(k.ink.muted)
			return
		}
		k.choose("cloud-mode", "选择使用方式", modes[s.mode], modes, func(i int) {
			if i != s.mode && !s.busy {
				s.cancelPending()
				if s.server != nil {
					srv := s.server
					s.server = nil
					go srv.Close()
				}
				*s = privateCloudState{mode: i, gen: s.gen}
			}
		})
	})
}

func (a *app) cloudButton(k *settingsKit, key, label, desc, action string, fn func()) {
	k.helpRow(label, desc, func() {
		if k.button("cloud-"+key, action, nil, a.privateCloud.busy, false).Clicked() {
			fn()
		}
	})
}

func (a *app) cloudIdentityRows(k *settingsKit) {
	s := &a.privateCloud
	k.stateRow("服务器", s.device.Base, func() {})
	if s.identity.UserName != "" {
		k.stateRow("当前用户", s.identity.UserName, func() {})
	}
	if s.identity.DeviceName != "" {
		k.stateRow("此设备", s.identity.DeviceName, func() {})
	}
	k.stateRow("本地内容", fmt.Sprintf("%d 首收藏 · %d 张歌单", len(a.library.likes.Tracks), len(a.library.lists)), func() {})
	if s.summary != "" {
		k.stateRow("云端预览", s.summary, func() {})
	}
}

func (a *app) cloudBackupRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	k.helpRow("备份音乐库", "在这台电脑上保存收藏、歌单和最近播放，不含音频文件", func() {
		if k.button("backup-library", "立即备份", nil, s.busy, false).Clicked() {
			s.busy = true
			gen := s.gen
			go func() {
				file, err := backupLibrary(dir)
				list, _ := listLocalBackups(dir)
				a.cloudPost(func() {
					if gen != a.privateCloud.gen {
						return
					}
					s.busy = false
					s.backups = list
					a.afterCloudBusy()
					if err != nil {
						a.say("cloud", "备份失败")
						return
					}
					mygo.Shell.ShowItemInFolder(file)
				})
			}()
		}
	})
	k.helpRow("恢复备份", "先查看最近一次备份，确认后再替换本机音乐库。", func() {
		if k.button("preview-restore", "检查并预览", nil, s.busy, false).Clicked() {
			s.busy = true
			gen := s.gen
			go func() {
				list, err := listLocalBackups(dir)
				var preview *localBackupInfo
				if err == nil && len(list) > 0 {
					if info, iErr := restoreLocalBackup(dir, list[0].Path, false); iErr == nil {
						preview = &info
					} else {
						err = iErr
					}
				} else if err == nil {
					err = errors.New("没有找到可恢复的本地备份")
				}
				a.cloudPost(func() {
					if gen != a.privateCloud.gen {
						return
					}
					s.busy = false
					s.backups = list
					s.restorePreview = preview
					if err != nil {
						a.say("cloud", err.Error())
					}
					a.afterCloudBusy()
				})
			}()
		}
	})
	if p := s.restorePreview; p != nil {
		desc := fmt.Sprintf("%s · %d 首收藏 · %d 张歌单 · 完整性正常", filepath.Base(p.Path), p.Likes, p.Playlists)
		k.helpRow("待恢复的备份", desc, func() {
			k.confirm("confirm-restore", "先备份并恢复", s.busy, func() {
				target := p.Path
				targetSHA := p.SHA256
				s.busy = true
				s.restorePreview = nil
				a.changeLibrary(libraryCommand{
					kind:        "restore_backup",
					restoreDir:  dir,
					restorePath: target,
					restoreSHA:  targetSHA,
					cloudGen:    s.gen,
				})
			})
		})
	}
}

func (a *app) legacyCloudSettings(k *settingsKit, dir string) {
	s := &a.privateCloud
	run := a.cloudJob
	k.group("旧版内置服务 · 随播放器关闭", func() {
		status := "未启动"
		srv := s.server
		if srv != nil {
			status = srv.Base
		}
		k.stateRow("监听地址", status, func() {})
		if srv == nil {
			k.row("外部 HTTPS 根地址", "跨设备配对时填写反向代理的可信 https:// 根地址；留空则仅限本机回环使用", func() {
				box := ui.Row(k.context().Key("cloud-public-base")).Width(260).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(a.inkOn(false).hover)
				box.Children(func() {
					in := ui.TextInputBase(k.context().Key("input"), &a.settings.CloudPublicBase).Grow(1).MinWidth(0).FontSize(12.5).
						Font("Cascadia Mono, Consolas, monospace").Label("外部 HTTPS 根地址").Placeholder("https://music.example.com")
					if in.Changed() {
						a.changed()
					}
				})
			})
			if strings.TrimSpace(a.settings.CloudPublicBase) == "" && strings.TrimSpace(os.Getenv("CLOUDY_MUSIC_PUBLIC_BASE")) == "" {
				k.rowOf(settingRow{label: "回环提示", desc: "当前未配置外部 HTTPS 地址，生成的邀请链接仅限本机回环使用", warn: true, keep: true}, func() {})
			}
			a.cloudButton(k, "start", "本机服务", "仅监听本机。跨设备需另行配置 HTTPS 反向代理", "创建并启动", func() {
				pubBase, baseErr := a.effectiveCloudPublicBase()
				if baseErr != nil {
					a.say("cloud", baseErr.Error())
					return
				}
				run(func(_ context.Context, n *privateCloudState) error {
					host, err := cloud.StartWithOptions(cloud.Options{
						Dir:        filepath.Join(dir, "private-cloud"),
						Addr:       "127.0.0.1:19763",
						Base:       pubBase,
						BackupKeep: 7,
						EnableLogs: true,
					})
					if err != nil {
						return err
					}
					n.server = host
					return nil
				})
			})
			return
		}
		a.cloudButton(k, "stop", "本机服务", "停止后保留已授权设备和音乐库", "停止", func() {
			s.cancelPending()
			srv.Close()
			*s = privateCloudState{mode: 2, gen: s.gen}
		})
		a.cloudButton(k, "pair", "授权新设备", "二维码和邀请链接仅可用一次，五分钟内有效。重新生成将使上次邀请失效", "生成配对码", func() {
			run(func(_ context.Context, n *privateCloudState) error {
				link, err := srv.Invite()
				if err != nil {
					return err
				}
				n.invite = link
				n.code, err = qr.Encode(link, qr.M)
				return err
			})
		})
		if code := s.code; code != nil {
			if isLoopbackBase(s.invite) {
				k.rowOf(settingRow{label: "回环邀请仅限同机", desc: "当前地址为本机回环，其他设备无法直连；跨设备请配置 HTTPS 反向代理后重设入口地址", warn: true, keep: true}, func() {})
			}
			k.block("配对二维码", func() {
				ui.Row(k.context()).Center().Padding(10).Children(func() {
					ui.Box(k.context()).Size(200, 200).Radius(14).Background(white).Draw(func(p *ui.Painter, r ui.Rect) { drawQR(p, r, code, 14) })
				})
			})
			a.cloudButton(k, "copy", "一次性邀请", "五分钟内使用，请勿分享给其他人", "复制链接", func() {
				if copyText(s.invite) == nil {
					a.say("cloud", "已复制配对链接")
				}
			})
		}
		a.cloudButton(k, "devices", "授权设备", "刷新设备列表，可按设备指纹撤销授权", "刷新列表", func() {
			run(func(_ context.Context, n *privateCloudState) error {
				list, err := srv.Devices()
				n.devices = list
				return err
			})
		})
		for _, hash := range s.devices {
			k.row("设备 "+hash[:min(12, len(hash))], "撤销后该设备需重新配对", func() {
				k.confirm("revoke"+hash, "撤销授权", s.busy, func() {
					run(func(_ context.Context, n *privateCloudState) error {
						if err := srv.Revoke(hash); err != nil {
							return err
						}
						list, err := srv.Devices()
						n.devices = list
						return err
					})
				})
			})
		}
		a.cloudButton(k, "package-dir", "分发音源包", "放入以包标识命名的签名文件，仅授权设备能下载", "打开目录", func() { go mygo.Shell.OpenPath(srv.PackageDir()) })
		a.cloudButton(k, "server-backup", "云端数据", "生成包含授权记录与变更历史的服务器快照", "备份", func() {
			run(func(_ context.Context, n *privateCloudState) error {
				path, err := srv.Backup()
				if err == nil {
					a.post(func() { mygo.Shell.ShowItemInFolder(path) })
				}
				return err
			})
		})
	})
}

func (a *app) cloudConnectRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	k.group("", func() {
		if s.server != nil {
			srv := s.server
			a.cloudButton(k, "self", "在这台电脑上同步", "授权后先预览，确认后再合并收藏和歌单。", "授权本机", func() {
				a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
					link, err := srv.Invite()
					if err != nil {
						return err
					}
					n.invite = ""
					n.code = nil
					return n.pair(ctx, dir, link)
				})
			})
		} else {
			a.cloudConnectionForm(k, dir)
		}
		if s.account.mode == devicePairing && (s.mode != 0 || a.library.scopeLibrary != "" || len(a.settings.CloudBoundLibraries) > 0) {
			a.cloudButton(k, "load", "在这台电脑上连接过？", "", "恢复上次连接", func() {
				if s.mode == 0 {
					s.mode = 1
				}
				a.loadCloudDevice(dir)
			})
		}
		if s.lastError != "" {
			k.rowOf(settingRow{label: "连接提示", desc: s.lastError, warn: true}, func() {})
		}
	})
}

func (a *app) cloudPairFields(k *settingsKit, dir string) {
	s := &a.privateCloud
	a.accountField(k, "服务器地址", "https://music.example.com", &s.pairBase, false)
	a.accountField(k, "六位配对码", "五分钟内有效", &s.pairCode, false)
	a.accountField(k, "设备名称", "可选，最多 48 个字符", &s.pairName, false)
	a.cloudButton(k, "short", "预览音乐库", "确认前不会上传本机内容。", "使用配对码", func() {
		link, err := shortInvitation(s.pairBase, s.pairCode)
		if err != nil {
			a.say("cloud", err.Error())
			return
		}
		s.pairCode, s.lastError = "", ""
		a.cloudJob(func(ctx context.Context, n *privateCloudState) error { return n.pair(ctx, dir, link) })
	})
}

func (k *settingsKit) cloudPrimary(key, label string, disabled bool) bool {
	p := k.a.pal
	b := pillButton(k.context().Key(key), nil, label, p.accent, p.onAccent).Label(label).Shrink(0).Disabled(disabled)
	if disabled {
		b.Opacity(0.5)
	}
	return !disabled && b.Clicked()
}

// One prominent next step, with its explanation visible without hovering.
func (a *app) cloudAction(k *settingsKit, title, detail, action string, click func()) {
	k.block(title+" "+detail+" "+action, func() {
		c, p := k.context(), a.pal
		ui.Row(c).Padding(18, 16).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(38, 38).Radius(14).Center().Shrink(0).Background(p.accent.Alpha(0.12)).Children(func() {
				ui.Icon(c, iconCloud).Size(22, 22).TextColor(p.accent)
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(16).FontWeight(600)
				ui.Text(c, detail).FontSize(12.5).TextColor(k.ink.muted).LineHeight(1.45)
			})
			if k.cloudPrimary("cloud-primary", action, a.privateCloud.busy) {
				click()
			}
		})
	})
}

func (a *app) cloudSyncPaused() bool {
	return a.currentScope() == scopeNeither && !a.settings.CloudSyncHistory && !a.settings.CloudSyncProgress && !a.settings.CloudSyncQueue && !a.settings.CloudSyncLyricOffset
}

func (a *app) cloudSyncStatus() (title, detail, action string) {
	s := &a.privateCloud
	if s.syncing {
		return "正在同步", "正在备份并合并所选内容，请稍候。", "同步中"
	}
	if s.lastError != "" {
		return "同步遇到问题", s.lastError, "重试"
	}
	if a.cloudSyncPaused() {
		return "收藏和歌单已暂停", "选择要同步的内容，保存后即可恢复同步。", "选择内容"
	}
	if s.pendingOps > 0 {
		hint := "点击「立即同步」更新其他设备。"
		if a.settings.CloudAutoSync {
			hint = "已开启自动同步，稍后会自动更新。"
		}
		return fmt.Sprintf("有 %d 项更改待同步", s.pendingOps), hint, "立即同步"
	}
	title = "已开启自动同步"
	if !a.settings.CloudAutoSync {
		title = "自动同步已关闭"
	}
	if !s.lastSuccess.IsZero() {
		stamp := s.lastSuccess.Local().Format("2006-01-02 15:04:05")
		if a.settings.CloudAutoSync {
			title = "已同步"
			detail = stamp + " · 已开启自动同步，无需手动操作。"
		} else {
			detail = "上次同步成功 · " + stamp
		}
	} else if a.settings.CloudAutoSync {
		detail = "稍后会自动检查更新，也可以立即同步。"
	} else {
		detail = "点击「立即同步」，合并本机与云端的更改。"
	}
	return title, detail, "立即同步"
}

func (a *app) cloudSyncRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	k.group("", func() {
		if s.libraryMismatch {
			k.helpRow("需要切换音乐库", "本机之前同步的是另一个音乐库。切换前会先备份本机内容。", func() {
				k.confirm("switch-cloud-lib", "备份并切换库", s.busy, func() { a.startLibrarySync(dir, true) })
			})
			return
		}
		title, detail, action := a.cloudSyncStatus()
		a.cloudAction(k, title, detail, action, func() {
			if s.lastError == "" && a.cloudSyncPaused() {
				s.scopeDraft = a.currentScope()
				return
			}
			a.startLibrarySync(dir, false)
		})
		k.helpRow("自动同步", "自动更新所选内容，不上传音频文件。", func() {
			k.toggle("cloud-auto-sync", "自动同步", &a.settings.CloudAutoSync, s.busy, func() {
				a.settings.setAutoSyncChoice(a.settings.CloudAutoSync)
				if !a.settings.CloudAutoSync {
					s.stopAutoTimers()
				} else {
					a.scheduleAutoSyncPoll()
				}
			})
		})

		a.boundScopeRows(k, dir)
		if r := s.pendingResume; r != nil {
			desc := fmt.Sprintf("%s · %s", r.Song.Title, clock(time.Duration(r.PositionMS)*time.Millisecond))
			a.cloudButton(k, "confirm-resume", "另一台设备的播放进度", desc, "确认续播", func() {
				a.confirmRemoteResume(*r)
				s.pendingResume = nil
			})
		}
		k.cloudSection("extras", "播放历史、进度、队列和歌词偏移", &s.extrasOpen, func() {
			k.helpRow("同步播放历史", "合并各设备的最近播放记录。", func() {
				k.toggle("cloud-sync-history", "同步播放历史", &a.settings.CloudSyncHistory, s.busy, func() {
					a.onCloudExtraToggle("history", a.settings.CloudSyncHistory)
				})
			})
			k.helpRow("同步播放进度", "暂停或切歌后，可在另一台设备上确认续播。", func() {
				k.toggle("cloud-sync-progress", "同步播放进度", &a.settings.CloudSyncProgress, s.busy, func() {
					a.onCloudExtraToggle("progress", a.settings.CloudSyncProgress)
				})
			})
			k.helpRow("同步播放队列", "在其他设备上接着听当前队列。", func() {
				k.toggle("cloud-sync-queue", "同步播放队列", &a.settings.CloudSyncQueue, s.busy, func() {
					a.onCloudExtraToggle("queue", a.settings.CloudSyncQueue)
				})
			})
			k.helpRow("同步歌词偏移", "让其他设备使用你调整过的歌词时间。", func() {
				k.toggle("cloud-sync-lyric-offset", "同步歌词偏移", &a.settings.CloudSyncLyricOffset, s.busy, func() {
					a.onCloudExtraToggle("lyric_offset", a.settings.CloudSyncLyricOffset)
				})
			})
		})
	})
}

func (a *app) startVerifiedLibrarySync(dir string, switchLib bool) {
	var choice *libraryScope
	if s := &a.privateCloud; s.pendingBind && s.restore != nil && s.restore.dir != "" && s.restore.library == s.device.Library && s.restore.scope != 0 {
		value := s.restore.scope
		choice = &value
	}
	a.startSyncChoice(dir, switchLib, choice)
}
func (a *app) startSyncChoice(dir string, switchLib bool, choice *libraryScope) {
	s := &a.privateCloud
	if a.library.commands == nil || s.device.Token == "" || s.busy {
		return
	}
	data, err := a.beforeFirstRestore()
	if err != nil {
		a.say("cloud", "无法备份播放设置，已取消绑定")
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	s.cancel = cancel
	s.busy, s.syncing = true, true
	gen := s.gen
	dev := s.device
	kind := "sync"
	if switchLib {
		kind = "switch_library"
	}
	go func() {
		_, err := backupLibrary(dir)
		if err == nil {
			err = backupFirstRestore(dir, data)
		}
		a.cloudPost(func() {
			if !s.owns(dev, gen) {
				cancel()
				return
			}
			if ctx.Err() != nil {
				s.cancel = nil
				s.busy, s.syncing = false, false
				a.afterCloudBusy()
				return
			}
			if err != nil {
				cancel()
				s.cancel = nil
				s.busy, s.syncing = false, false
				a.say("cloud", "无法备份，已取消同步")
				a.afterCloudBusy()
				return
			}
			select {
			case <-a.library.done:
				cancel()
				s.cancel = nil
				s.busy, s.syncing = false, false
			case a.library.commands <- libraryCommand{kind: kind, device: dev, ctx: ctx, cloudGen: gen, scopeChoice: choice}:
			default:
				cancel()
				s.cancel = nil
				s.busy, s.syncing = false, false
				a.say("cloud", "音乐库正忙")
				a.afterCloudBusy()
			}
		})
	}()
}

func (a *app) rememberBoundLibrary(libID string) {
	if libID == "" {
		return
	}
	if !slices.Contains(a.settings.CloudBoundLibraries, libID) {
		a.settings.CloudBoundLibraries = append(a.settings.CloudBoundLibraries, libID)
		a.settings.save()
	}
}

// completeCloudBind runs after a successful first bind (or library switch)
// has been committed. Favorites and playlist auto sync turns on by default
// only when the listener never made a choice; an explicit off is kept. The
// four optional extras need an explicit selection in the restore preview.
func (a *app) completeCloudBind() {
	s := &a.privateCloud
	if s.restore == nil || s.restore.dir == "" || s.restore.library != s.device.Library {
		// Never carry another account's optional uploads into this binding.
		a.settings.CloudSyncHistory, a.settings.CloudSyncProgress = false, false
		a.settings.CloudSyncQueue, a.settings.CloudSyncLyricOffset = false, false
	}
	a.applyFirstRestore()
	a.settings.normalizeAutoSync()
	if a.settings.autoSyncChoice() == "" {
		a.settings.setAutoSyncChoice(true)
		a.settings.save()
		a.say("cloud", "已开启所选内容的自动同步，可在设置中关闭")
	}
	if s.pendingDir != "" {
		if err := a.settings.save(); err != nil || saveProtectedDevice(s.pendingDir, s.device) != nil {
			s.lastError = "曲库已合并，未能保存设备授权。请检查目录权限后重新配对"
			a.say("cloud", s.lastError)
		}
		s.pendingDir = ""
	}
	// The bind is confirmed: a revocation recorded for this library is over,
	// and automatic sync resumes per the listener's choice.
	a.clearCloudRevoked(a.privateCloud.device.Library)
	if a.settings.CloudAutoSync {
		a.scheduleAutoSyncPoll()
	}
}

// autoRestoreCloudDevice reloads the protected device credential saved by an
// earlier pairing so automatic sync resumes after a restart with no user
// action (pull, merge, then poll). It only runs when auto sync is on and the
// library binding was already confirmed; an unconfirmed or revoked device is
// never uploaded from. Restored devices with auto sync off keep the old
// manual "恢复上次连接" path.
func (a *app) autoRestoreCloudDevice() {
	a.settings.normalizeAutoSync()
	if a.privateCloud.device.Token != "" || !a.settings.CloudAutoSync {
		return
	}
	dir, err := a.cloudDataDir()
	if err != nil {
		return
	}
	d, ok, err := loadProtectedDevice(dir)
	if err != nil || !ok || d.Token == "" || d.Library == "" || d.Base == "" {
		return
	}
	if a.library.scopePending || a.library.scopeLibrary != "" && a.library.scopeLibrary != d.Library || !slices.Contains(a.settings.CloudBoundLibraries, d.Library) {
		return
	}
	if slices.Contains(a.settings.CloudRevokedLibraries, d.Library) {
		// Known-refused authorization: a restart never restores it. Pairing
		// again clears the mark and resumes per the listener's choice.
		a.privateCloud.lastError = "授权已失效或配对已过期: 请重新配对或检查设备授权"
		return
	}
	a.privateCloud.device = d
	a.privateCloud.mode = 1
	a.privateCloud.pendingBind = false
	a.privateCloud.libraryMismatch = false
	a.privateCloud.revoked = false
	gen := a.privateCloud.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if id, err := d.Identity(ctx); err == nil && id.UserName != "" {
			a.cloudPost(func() {
				if a.privateCloud.owns(d, gen) {
					a.privateCloud.identity = id
				}
			})
		}
	}()
	a.scheduleAutoSyncPoll()
}

func (a *app) cloudDataDir() (string, error) {
	if a.privateCloud.dataDirOverride != "" {
		return a.privateCloud.dataDirOverride, nil
	}
	return mygo.App.Path(mygo.PathUserData)
}

// listCloudPackages reads package metadata when the server supports it and
// falls back to the bare ID list of an older server.
func (a *app) listCloudPackages(ctx context.Context, n *privateCloudState) error {
	infos, err := n.device.PackageInfos(ctx)
	if errors.Is(err, cloud.ErrUnsupported) {
		ids, legacyErr := n.device.Packages(ctx)
		n.packageInfos = nil
		n.packages = ids
		n.packagesLegacy = true
		return legacyErr
	}
	if err != nil {
		return err
	}
	n.packageInfos = infos
	n.packages = nil
	n.packagesLegacy = false
	return nil
}

// downloadCloudPackage fetches one signed package and opens the existing
// preview/install dialog; permissions are still confirmed there.
func (a *app) downloadCloudPackage(id string) {
	s := &a.privateCloud
	if a.sources.loading || a.sources.saving || a.sources.invalid || a.sources.packs.invalid {
		a.say("cloud", "请先检查音源管理")
		return
	}
	if s.busy {
		return
	}
	device := s.device
	s.busy = true
	gen := s.gen
	go func() {
		p, err := device.Package(context.Background(), id)
		a.cloudPost(func() {
			if !s.owns(device, gen) {
				return
			}
			s.busy = false
			a.noteCloudError(err)
			if err != nil || manualConflict(a.sources.config, p.Source) || a.sources.packs.conflict(p.Source, p.ID) {
				a.say("cloud", "包校验失败或音源冲突")
				a.afterCloudBusy()
				return
			}
			if a.settingsView.open && a.settingsView.tab == settingsHome && !a.sources.open && !a.sources.saving {
				a.sources.openPack("install", p)
			}
			a.afterCloudBusy()
		})
	}()
}

// packageInfoDesc summarizes a package's declared sources, permissions,
// codecs and signer fingerprint for the list row.
func packageInfoDesc(info cloud.PackageInfo) string {
	var parts []string
	for _, src := range info.Sources {
		line := src.Origin
		var perms []string
		for _, op := range src.Permissions {
			name := sourcepack.PermissionName(op)
			if name == "" {
				name = op
			}
			perms = append(perms, name)
		}
		if len(perms) > 0 {
			line += " · " + strings.Join(perms, "、")
		}
		if len(src.Codecs) > 0 {
			line += " · " + strings.Join(src.Codecs, "/")
		}
		parts = append(parts, line)
	}
	parts = append(parts, "指纹 "+shortHash(info.Fingerprint))
	return strings.Join(parts, "；")
}

// autoSyncDebounce batches quick successive edits into one automatic sync.
var autoSyncDebounce = 1500 * time.Millisecond

func (a *app) triggerAutoSyncDebounced() {
	s := &a.privateCloud
	if !a.settings.CloudAutoSync || !s.canUpload() {
		return
	}
	if s.busy {
		s.autoSyncQueued = true
		return
	}
	if s.autoSyncTimer != nil {
		s.autoSyncTimer.Stop()
	}
	gen := s.gen
	s.autoSyncTimer = time.AfterFunc(autoSyncDebounce, func() {
		a.cloudPost(func() {
			if gen != a.privateCloud.gen || !a.settings.CloudAutoSync || !a.privateCloud.canUpload() {
				return
			}
			if a.privateCloud.busy {
				// Another cloud operation holds busy; afterCloudBusy runs
				// this upload as soon as it ends.
				a.privateCloud.autoSyncQueued = true
				return
			}
			if dir, err := a.cloudDataDir(); err == nil {
				a.startLibrarySync(dir, false)
			}
		})
	})
}

func (a *app) scheduleAutoSyncPoll() {
	s := &a.privateCloud
	if !a.settings.CloudAutoSync || !s.canUpload() {
		return
	}
	if s.autoPullTimer != nil {
		s.autoPullTimer.Stop()
	}
	gen := s.gen
	interval := autoSyncPollInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	s.autoPullTimer = time.AfterFunc(interval, func() {
		a.cloudPost(func() {
			if gen != a.privateCloud.gen || !a.settings.CloudAutoSync || !a.privateCloud.canUpload() {
				return
			}
			if a.privateCloud.busy {
				a.privateCloud.autoSyncQueued = true
				return
			}
			if dir, err := a.cloudDataDir(); err == nil {
				a.startLibrarySync(dir, false)
			}
		})
	})
}

// autoSyncRetryDelays are the quick retries after a failed automatic sync;
// once they are spent, autoSyncLongRetryInterval keeps trying slowly so a
// long offline period recovers on its own when the network returns. A
// revoked device (ErrUnauthorized) stops instead of retrying.
var (
	autoSyncRetryDelays       = []time.Duration{15 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute}
	autoSyncLongRetryInterval = 15 * time.Minute
)

func (a *app) scheduleAutoSyncRetry() {
	s := &a.privateCloud
	if !a.settings.CloudAutoSync || !s.canUpload() {
		return
	}
	delay := autoSyncLongRetryInterval
	if s.autoSyncFailures < len(autoSyncRetryDelays) {
		delay = autoSyncRetryDelays[s.autoSyncFailures]
	}
	if delay <= 0 {
		delay = 15 * time.Second
	}
	if s.autoSyncFailures < len(autoSyncRetryDelays)+1 {
		s.autoSyncFailures++
	}
	gen := s.gen
	if s.autoSyncTimer != nil {
		s.autoSyncTimer.Stop()
	}
	s.autoSyncTimer = time.AfterFunc(delay, func() {
		a.cloudPost(func() {
			if gen != a.privateCloud.gen || !a.settings.CloudAutoSync || !a.privateCloud.canUpload() {
				return
			}
			if a.privateCloud.busy {
				a.privateCloud.autoSyncQueued = true
				return
			}
			if dir, err := a.cloudDataDir(); err == nil {
				a.startLibrarySync(dir, false)
			}
		})
	})
}

func (a *app) syncCloudExtras(pushProgressOnly bool) {
	s := &a.privateCloud
	if !s.canUpload() {
		return
	}
	allKinds := []string{"history", "progress", "queue", "lyric_offset"}
	for _, kind := range allKinds {
		if !a.cloudExtraEnabled(kind) {
			a.resetCloudExtraKind(kind)
		}
	}
	var activeKinds []string
	if pushProgressOnly {
		if !a.settings.CloudSyncProgress {
			return
		}
		activeKinds = []string{"progress"}
	} else {
		for _, kind := range allKinds {
			if a.cloudExtraEnabled(kind) {
				activeKinds = append(activeKinds, kind)
			}
		}
		if len(activeKinds) == 0 {
			return
		}
	}
	if s.extraAfter == nil {
		s.extraAfter = make(map[string]int64)
	}
	after := s.extraAfter[activeKinds[0]]
	for _, kind := range activeKinds[1:] {
		if v := s.extraAfter[kind]; v < after {
			after = v
		}
	}

	var items []cloud.ExtraItem
	sentHashes := make(map[string]string)
	cursors := make(map[string]int64, len(activeKinds))
	sentDirtyGen := make(map[string]uint64, len(activeKinds))
	for _, kind := range activeKinds {
		cursors[kind] = s.extraAfter[kind]
		sentDirtyGen[kind] = s.extraDirtyGen[kind]
	}
	now := time.Now().Unix()

	shouldSend := func(kind, hash string, nonEmpty bool) (send bool, clear bool) {
		kindAfter := s.extraAfter[kind]
		// If another newly-enabled kind forced after < kindAfter, defer uploading
		// this kind until the catch-up pull finishes so server OCC won't drop it.
		if after < kindAfter {
			return false, false
		}
		dirty := s.extraDirty[kind]
		if dirty {
			if !nonEmpty {
				if kindAfter > 0 && s.extraSyncedHash[kind] != "" {
					return true, true
				}
				return false, false
			}
			if hash != "" && hash == s.extraSyncedHash[kind] {
				return false, false
			}
			return true, false
		}
		// Never upload unchanged state once this kind has a server cursor.
		if kindAfter > 0 {
			return false, false
		}
		// If this device already synced other kinds (extrasAfter > 0) and just enabled
		// this kind later, pull remote state first instead of pushing stale local data.
		if s.extrasAfter > 0 {
			return false, false
		}
		// First sync with non-empty local data (server OCC still protects newer remote state).
		if nonEmpty && hash != "" && hash != s.extraSyncedHash[kind] {
			return true, false
		}
		return false, false
	}

	if a.settings.CloudSyncProgress && (pushProgressOnly || s.extraDirty["progress"]) && after >= s.extraAfter["progress"] {
		if cur := a.pl.Current(); cur != nil {
			if song, ok := buildSafeExtraSong(*cur); ok {
				p := cloud.ProgressExtra{
					Song:       song,
					PositionMS: a.pl.Position().Milliseconds(),
					UpdatedAt:  now,
				}
				h := extraPayloadHash(cloud.ProgressExtra{Song: song, PositionMS: p.PositionMS})
				if h != s.extraSyncedHash["progress"] {
					if raw, err := json.Marshal(p); err == nil {
						items = append(items, cloud.ExtraItem{Kind: "progress", UpdatedAt: now, Payload: raw})
						sentHashes["progress"] = h
					}
				}
			}
		}
	}
	if !pushProgressOnly {
		if a.settings.CloudSyncHistory {
			var songs []cloud.Song
			for _, tr := range a.localRecent() {
				if sg, ok := buildSafeExtraSong(tr); ok {
					songs = append(songs, sg)
					if len(songs) >= 100 {
						break
					}
				}
			}
			h := extraPayloadHash(cloud.HistoryExtra{Songs: songs})
			if send, clr := shouldSend("history", h, len(songs) > 0); send {
				if raw, err := json.Marshal(cloud.HistoryExtra{Songs: songs, UpdatedAt: now}); err == nil {
					items = append(items, cloud.ExtraItem{Kind: "history", UpdatedAt: now, Clear: clr, Payload: raw})
					sentHashes["history"] = h
				}
			}
		}
		if a.settings.CloudSyncQueue {
			var songs []cloud.Song
			for _, tr := range a.pl.Queue() {
				if sg, ok := buildSafeExtraSong(tr); ok {
					songs = append(songs, sg)
					if len(songs) >= 500 {
						break
					}
				}
			}
			queueAt := -1
			if sess, ok := a.pl.Session(); ok {
				queueAt = sess.At
			}
			h := extraPayloadHash(cloud.QueueExtra{Songs: songs, Index: queueAt})
			if send, clr := shouldSend("queue", h, len(songs) > 0); send {
				if raw, err := json.Marshal(cloud.QueueExtra{Songs: songs, Index: queueAt, PositionMS: a.pl.Position().Milliseconds(), UpdatedAt: now}); err == nil {
					items = append(items, cloud.ExtraItem{Kind: "queue", UpdatedAt: now, Clear: clr, Payload: raw})
					sentHashes["queue"] = h
				}
			}
		}
		if a.settings.CloudSyncLyricOffset {
			offsets := make(map[string]int)
			for k, v := range a.settings.CloudLyricOffsets {
				if v != 0 {
					offsets[k] = v
				}
			}
			for _, tr := range a.allLocalTracksForExtras() {
				if off, ok := a.settings.LyricShift[tr.ID]; ok && off != 0 {
					if sg, ok := buildSafeExtraSong(tr); ok {
						offsets[sg.Source+"\x00"+sg.Key] = off
					}
				}
			}
			h := extraPayloadHash(cloud.LyricOffsetExtra{Offsets: offsets})
			if send, clr := shouldSend("lyric_offset", h, len(offsets) > 0); send {
				if raw, err := json.Marshal(cloud.LyricOffsetExtra{Offsets: offsets, UpdatedAt: now}); err == nil {
					items = append(items, cloud.ExtraItem{Kind: "lyric_offset", UpdatedAt: now, Clear: clr, Payload: raw})
					sentHashes["lyric_offset"] = h
				}
			}
		}
	}
	if s.extrasCancel != nil {
		s.extrasCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.extrasCancel = cancel
	s.extrasReqSeq++
	dev, gen, reqSeq := s.device, s.gen, s.extrasReqSeq
	go func() {
		defer cancel()
		res, err := exchangeCloudExtrasSince(ctx, dev, after, items, cursors)
		a.cloudPost(func() {
			if !s.owns(dev, gen) || reqSeq != s.extrasReqSeq || !s.canUpload() {
				return
			}
			if err != nil || !res.Supported {
				a.noteCloudError(err)
				return
			}
			if a.privateCloud.extraSyncedHash == nil {
				a.privateCloud.extraSyncedHash = make(map[string]string)
			}
			if a.privateCloud.extraAfter == nil {
				a.privateCloud.extraAfter = make(map[string]int64)
			}
			for k, h := range sentHashes {
				if !a.cloudExtraEnabled(k) {
					continue
				}
				if a.privateCloud.extraDirtyGen[k] == sentDirtyGen[k] {
					a.privateCloud.extraSyncedHash[k] = h
					delete(a.privateCloud.extraDirty, k)
				}
			}
			if res.After > a.privateCloud.extrasAfter {
				a.privateCloud.extrasAfter = res.After
			}
			for _, k := range activeKinds {
				if a.cloudExtraEnabled(k) && res.After > a.privateCloud.extraAfter[k] {
					a.privateCloud.extraAfter[k] = res.After
				}
			}
			a.applyCloudExtrasResultWithGen(res, sentDirtyGen, pushProgressOnly)
		})
	}()
}

func (a *app) allLocalTracksForExtras() []model.Track {
	out := append(slices.Clone(a.localLikes()), a.localRecent()...)
	for _, pl := range a.localPlaylists() {
		out = append(out, pl.Tracks...)
	}
	return out
}

func (a *app) trackFromCloudSong(s cloud.Song) model.Track {
	for _, list := range append([][]model.Track{a.localLikes(), a.localRecent(), a.lib.tracks, a.downloadTracks()}, a.catalog.tracks) {
		for _, cand := range list {
			if cand.SourceID == s.Source && cand.SourceKey == s.Key {
				return cand
			}
		}
	}
	for _, pl := range a.localPlaylists() {
		for _, cand := range pl.Tracks {
			if cand.SourceID == s.Source && cand.SourceKey == s.Key {
				return cand
			}
		}
	}
	return model.Track{
		ID:           customsource.GlobalID(s.Source, s.Key),
		Name:         s.Title,
		Duration:     s.Duration,
		SourceID:     s.Source,
		SourceKey:    s.Key,
		Album:        model.Album{Name: s.Album},
		Artists:      []model.Artist{{Name: s.Artist}},
		Candidates:   []customsource.Candidate{{SourceID: s.Source, Key: s.Key}},
		PinnedSource: s.Source,
	}
}

func (a *app) applyRemoteQueue(q cloud.QueueExtra) {
	if a.privateCloud.extraSyncedHash == nil {
		a.privateCloud.extraSyncedHash = make(map[string]string)
	}
	if len(q.Songs) == 0 {
		a.pl.Clear()
		a.saveSession()
		a.privateCloud.extraSyncedHash["queue"] = extraPayloadHash(cloud.QueueExtra{Songs: nil, Index: -1})
		delete(a.privateCloud.extraDirty, "queue")
		return
	}
	tracks := make([]model.Track, 0, len(q.Songs))
	order := make([]int, 0, len(q.Songs))
	for i, sg := range q.Songs {
		tracks = append(tracks, a.trackFromCloudSong(sg))
		order = append(order, i)
	}
	at := q.Index
	if at < 0 || at >= len(tracks) {
		at = 0
	}
	if a.pl.Restore(player.Session{Queue: tracks, Order: order, At: at}) {
		a.saveSession()
		a.privateCloud.extraSyncedHash["queue"] = extraPayloadHash(cloud.QueueExtra{Songs: q.Songs, Index: at})
		delete(a.privateCloud.extraDirty, "queue")
	}
}

func (a *app) applyPendingRemoteQueueIfIdle() {
	if a.privateCloud.pendingRemoteQueue == nil || a.pl.Playing() {
		return
	}
	q := *a.privateCloud.pendingRemoteQueue
	a.privateCloud.pendingRemoteQueue = nil
	a.applyRemoteQueue(q)
}

func (a *app) applyCloudExtrasResult(res extrasSyncResult) {
	a.applyCloudExtrasResultWithGen(res, nil, false)
}

func (a *app) applyCloudExtrasResultWithGen(res extrasSyncResult, sentDirtyGen map[string]uint64, progressOnly bool) {
	if a.privateCloud.extraSyncedHash == nil {
		a.privateCloud.extraSyncedHash = make(map[string]string)
	}
	if a.privateCloud.extraAfter == nil {
		a.privateCloud.extraAfter = make(map[string]int64)
	}
	markKindAfter := func(kind string) {
		if res.After > a.privateCloud.extraAfter[kind] {
			a.privateCloud.extraAfter[kind] = res.After
		}
	}
	unchangedDuringSync := func(kind string) bool {
		if sentDirtyGen == nil {
			return true
		}
		return a.privateCloud.extraDirtyGen[kind] == sentDirtyGen[kind]
	}
	if a.settings.CloudSyncProgress && res.Progress != nil && unchangedDuringSync("progress") {
		markKindAfter("progress")
		a.privateCloud.extraSyncedHash["progress"] = extraPayloadHash(cloud.ProgressExtra{Song: res.Progress.Song, PositionMS: res.Progress.PositionMS})
		cur := a.pl.Current()
		if cur == nil || cur.SourceID != res.Progress.Song.Source || cur.SourceKey != res.Progress.Song.Key {
			a.privateCloud.pendingResume = res.Progress
		}
	}
	if progressOnly {
		return
	}
	if a.settings.CloudSyncHistory && res.History != nil && unchangedDuringSync("history") {
		markKindAfter("history")
		a.privateCloud.extraSyncedHash["history"] = extraPayloadHash(cloud.HistoryExtra{Songs: res.History.Songs})
		delete(a.privateCloud.extraDirty, "history")
		if len(res.History.Songs) == 0 {
			if a.library.commands != nil {
				a.changeLibrary(libraryCommand{kind: "clear_recent", id: recentCollection})
			} else {
				a.library.recent.Tracks = nil
				a.library.recent.TrackCount = 0
			}
		} else {
			tracks := make([]model.Track, 0, len(res.History.Songs))
			for _, sg := range res.History.Songs {
				tracks = append(tracks, a.trackFromCloudSong(sg))
			}
			if a.library.commands != nil {
				a.changeLibrary(libraryCommand{kind: "merge_recent", id: recentCollection, tracks: tracks})
			} else {
				a.library.recent.Tracks = tracks
				a.library.recent.TrackCount = len(tracks)
			}
		}
	}
	if a.settings.CloudSyncQueue && res.Queue != nil && unchangedDuringSync("queue") {
		markKindAfter("queue")
		if a.pl.Playing() {
			qCopy := *res.Queue
			a.privateCloud.pendingRemoteQueue = &qCopy
		} else {
			a.applyRemoteQueue(*res.Queue)
		}
	}
	if a.settings.CloudSyncLyricOffset && res.LyricOffset != nil && unchangedDuringSync("lyric_offset") {
		markKindAfter("lyric_offset")
		a.privateCloud.extraSyncedHash["lyric_offset"] = extraPayloadHash(cloud.LyricOffsetExtra{Offsets: res.LyricOffset.Offsets})
		delete(a.privateCloud.extraDirty, "lyric_offset")
		if len(res.LyricOffset.Offsets) == 0 {
			if len(a.settings.CloudLyricOffsets) > 0 {
				for _, tr := range a.allLocalTracksForExtras() {
					if sg, ok := buildSafeExtraSong(tr); ok {
						if _, had := a.settings.CloudLyricOffsets[sg.Source+"\x00"+sg.Key]; had {
							delete(a.settings.LyricShift, tr.ID)
						}
					}
				}
				a.settings.CloudLyricOffsets = nil
				a.settings.save()
			}
		} else {
			if a.settings.CloudLyricOffsets == nil {
				a.settings.CloudLyricOffsets = make(map[string]int, len(res.LyricOffset.Offsets))
			}
			if a.settings.LyricShift == nil {
				a.settings.LyricShift = make(map[int64]int)
			}
			changed := false
			for k, v := range res.LyricOffset.Offsets {
				if a.settings.CloudLyricOffsets[k] != v {
					a.settings.CloudLyricOffsets[k] = v
					changed = true
				}
			}
			for _, tr := range a.allLocalTracksForExtras() {
				if sg, ok := buildSafeExtraSong(tr); ok {
					if off, ok := a.settings.CloudLyricOffsets[sg.Source+"\x00"+sg.Key]; ok && a.settings.LyricShift[tr.ID] != off {
						a.settings.LyricShift[tr.ID] = off
						changed = true
					}
				}
			}
			if changed {
				a.settings.save()
			}
		}
	}
}

func (a *app) confirmRemoteResume(p cloud.ProgressExtra) {
	tr := model.Track{
		ID:        int64(len(p.Song.Key)) + 1,
		Name:      p.Song.Title,
		Duration:  p.Song.Duration,
		SourceID:  p.Song.Source,
		SourceKey: p.Song.Key,
		Album:     model.Album{Name: p.Song.Album},
		Artists:   []model.Artist{{Name: p.Song.Artist}},
	}
	for _, list := range append([][]model.Track{a.localLikes(), a.localRecent(), a.lib.tracks, a.downloadTracks()}, a.catalog.tracks) {
		for _, cand := range list {
			if cand.SourceID == p.Song.Source && cand.SourceKey == p.Song.Key {
				tr = cand
				break
			}
		}
	}
	a.markCloudExtraDirty("queue")
	a.pl.PlayNow(tr)
	if p.PositionMS > 0 {
		a.pl.Seek(time.Duration(p.PositionMS) * time.Millisecond)
	}
	a.say("cloud", "已按确认位置续播")
}

func previewCloud(device cloud.Device) (string, error) {
	return previewCloudCtx(context.Background(), device)
}

func previewCloudCtx(parent context.Context, device cloud.Device) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	r := replica{Lists: map[string]*sharedList{"likes": {}}}
	for {
		out, err := device.Exchange(ctx, cloud.Batch{After: r.Revision})
		if err != nil {
			return "", err
		}
		for _, op := range out.Changes {
			r.apply(op)
		}
		r.Revision = out.After
		if len(out.Changes) < 100 {
			break
		}
	}
	count := 0
	for id, l := range r.Lists {
		if id != "likes" && !l.Deleted {
			count++
		}
	}
	return fmt.Sprintf("%d 首收藏 · %d 张歌单", len(r.Lists["likes"].Songs), count), nil
}

func (s *privateCloudState) pair(ctx context.Context, dir, link string) error {
	d, err := cloud.PairNamed(ctx, link, s.pairName)
	if err != nil {
		return err
	}
	return s.acceptDevice(ctx, dir, d)
}
func (s *privateCloudState) acceptDevice(ctx context.Context, dir string, d cloud.Device) error {
	summary, err := previewCloudCtx(ctx, d)
	if errors.Is(err, cloud.ErrUnauthorized) {
		return err
	}
	var restore *firstRestore
	if err == nil {
		restore, err = firstRestorePreview(ctx, d)
		if errors.Is(err, cloud.ErrUnauthorized) {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.pendingDir = dir
	s.libraryMismatch = false
	s.restore = restore
	s.device = d
	s.identity, _ = d.Identity(ctx)
	s.pendingBind = true
	// A new pairing is a new authorization: the old device's revocation no
	// longer applies once the bind is confirmed.
	s.revoked = false
	s.summary = summary
	return nil
}
