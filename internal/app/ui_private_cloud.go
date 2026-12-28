package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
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
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// librarySyncTimeout bounds a whole library sync. A first sync may need
// hundreds of requests; each of those has its own short timeout.
const librarySyncTimeout = 10 * time.Minute

var autoSyncPollInterval = 30 * time.Second

type privateCloudState struct {
	deviceRead                   uint64
	backupPath                   string
	extraDraft                   *syncOptions
	requestLocalPreview          bool
	pendingDir                   string // keep new credentials in memory until a successful bind
	scopeDraft                   libraryScope
	profileCheck                 *boundProfileCheck
	profileNotice                string
	restore                      *firstRestore
	account                      accountForm
	own                          ownDeviceState
	accountInfo                  *cloud.AccountInfo
	accountInfoRead              uint64
	myDevicesSubpage             bool
	editingNickname              bool
	nicknameDraft                string
	renamingHash                 string
	renameDraft                  string
	confirmRemoveHash            string
	firstJoinPrompt              *firstJoinPrompt
	passwordModal                *accountPasswordModal
	resetModal                   *passwordResetModal
	limitModal                   *deviceLimitModal
	pendingApproval              *pendingApprovalModal
	approveModal                 *deviceApproveModal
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
	serverOpen     bool
	extrasOpen     bool

	lastSuccess        time.Time
	lastError          string
	pendingOps         int
	conflictCopies     []conflictCopy
	libraryMismatch    bool
	rolledBack         bool // the cloud went back to an older backup; sync waits for a restart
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
	extraLibrary       string            // the library extraAfter and the rest belong to
	extrasLoaded       bool              // settings.CloudExtras was read back
	extraErrors        map[string]string // optional items not synced last time, and why
	autoSyncTimer      *time.Timer
	autoPullTimer      *time.Timer
	accountPollTimer   *time.Timer
	autoSyncFailures   int
	offsetEdits        map[string]bool // lyric offsets changed here and not yet accepted by the cloud
	heldReason         string          // why local changes cannot be uploaded; "" when they can
	heldRetries        int
	heldRetryAt        time.Time
	autoSyncQueued     bool
	savedCredDir       string
	savedCredAt        time.Time
	savedCredExists    bool
	// revoked marks a device the server refused (ErrUnauthorized): automatic
	// upload, polling and queued work stop until a new pairing confirms.
	revoked         bool
	localServer     localCloudServer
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
	s.pendingResume = nil
	s.pendingRemoteQueue = nil
	s.stopAutoTimers()
	s.stopAccountPolling()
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

// noteHeldChanges records that some local changes cannot be uploaded. Polling
// goes on, uploads are tried again at growing intervals. It reports whether
// the reason is new.
func (s *privateCloudState) noteHeldChanges(reason string) bool {
	fresh := reason != s.heldReason
	if fresh {
		s.heldReason, s.heldRetries = reason, 0
	}
	delay := autoSyncLongRetryInterval
	if s.heldRetries < len(autoSyncRetryDelays) {
		delay = autoSyncRetryDelays[s.heldRetries]
		s.heldRetries++
	}
	s.heldRetryAt = time.Now().Add(delay)
	return fresh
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
	if s.autoSyncFailures > 0 {
		// Preserve exponential retry backoff instead of overriding it with a 30s poll.
		return
	}
	a.scheduleAutoSyncPoll()
}

func (a *app) invalidateSavedCredCache() {
	a.privateCloud.savedCredAt = time.Time{}
}

func (a *app) hasSavedCloudCredential(dir string) bool {
	if dir == "" {
		return false
	}
	s := &a.privateCloud
	if s.savedCredDir == dir && !s.savedCredAt.IsZero() && time.Since(s.savedCredAt) < time.Second {
		return s.savedCredExists
	}
	exists := false
	for _, name := range []string{syncclient.ProtectedDeviceFile, syncclient.LegacyDeviceFile} {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && !st.IsDir() && st.Size() > 0 {
			exists = true
			break
		}
	}
	s.savedCredDir = dir
	s.savedCredAt = time.Now()
	s.savedCredExists = exists
	return exists
}

// applyJob copies the fields a background cloud job may change, keeping the
// flags other code set meanwhile (queued upload, timers, last success). It
// reports whether the job switched to a different device authorization.
func (s *privateCloudState) applyJob(next privateCloudState) (switched bool) {
	switched = next.device != s.device
	reconnected := s.device.Token == ""
	s.server, s.device, s.invite, s.code = next.server, next.device, next.invite, next.code
	s.devices, s.packages, s.packageInfos, s.packagesLegacy = next.devices, next.packages, next.packageInfos, next.packagesLegacy
	s.summary, s.pendingBind, s.pendingDir = next.summary, next.pendingBind, next.pendingDir
	s.identity = next.identity
	if switched || next.pendingBind {
		s.libraryMismatch = next.libraryMismatch
	}
	s.own = next.own
	s.accountInfo = next.accountInfo
	if next.accountInfo != nil && next.accountInfo.Nickname != "" {
		s.identity.Nickname = next.accountInfo.Nickname
		s.identity.UserName = next.accountInfo.Nickname
	}
	if next.firstJoinPrompt != nil {
		s.firstJoinPrompt = next.firstJoinPrompt
	} else if switched {
		s.closeFirstJoinPrompt()
	}
	s.profile = next.profile
	s.restore = next.restore
	if !s.pendingBind || s.restore != nil && s.restore.library != s.device.Library {
		s.restore = nil
	}
	if switched {
		s.profile = nil
		s.account = accountForm{}
		s.own = ownDeviceState{}
		s.myDevicesSubpage = false
		s.editingNickname = false
		s.nicknameDraft = ""
		s.renamingHash = ""
		s.renameDraft = ""
		s.confirmRemoveHash = ""
		s.closePasswordModal()
		s.closeApproveModal()
		s.cancelPending()
		s.resetExtrasState()
		s.extrasLoaded = !reconnected // continue where the last connection was
		s.revoked = next.revoked
		s.rolledBack = false
	}
	return switched
}

func (s *privateCloudState) cancelPending() {
	s.scopeDraft = 0
	s.extraDraft = nil
	s.profileCheck = nil
	s.profileNotice = ""
	s.closePendingApproval()
	s.stopAccountPolling()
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

// resetDisconnected clears connection, sync, and credential state while
// preserving host-level fields (generation, server handles, local conflict
// copies, and test overrides).
func (s *privateCloudState) resetDisconnected(mode int) {
	s.cancelPending()
	*s = privateCloudState{
		mode:            mode,
		gen:             s.gen,
		server:          s.server,
		localServer:     s.localServer,
		conflictCopies:  s.conflictCopies,
		dataDirOverride: s.dataDirOverride,
		postOverride:    s.postOverride,
	}
}

// cloudExtraState is the part of the optional sync state kept in settings. The
// play position is left out: it is uploaded at quit and only ever offered.
type cloudExtraState struct {
	Library string            `json:"library"`
	Seen    int64             `json:"seen,omitempty"`
	After   map[string]int64  `json:"after,omitempty"`
	Dirty   map[string]bool   `json:"dirty,omitempty"`
	Synced  map[string]string `json:"synced,omitempty"`
}

var keptExtraKinds = []string{"history", "queue", "lyric_offset"}

// loadCloudExtras reads back, once, how far the last run got.
func (a *app) loadCloudExtras() {
	s, st := &a.privateCloud, a.settings.CloudExtras
	if s.extrasLoaded && (s.device.Token != "" || s.extraLibrary != "") {
		return
	}
	s.extrasLoaded = true
	if st == nil || s.device.Library != "" && s.device.Library != st.Library {
		return
	}
	s.extraLibrary, s.extrasAfter = st.Library, max(s.extrasAfter, st.Seen)
	if s.extraAfter == nil {
		s.extraAfter = map[string]int64{}
	}
	if s.extraDirty == nil {
		s.extraDirty = map[string]bool{}
	}
	if s.extraSyncedHash == nil {
		s.extraSyncedHash = map[string]string{}
	}
	for _, k := range keptExtraKinds {
		s.extraAfter[k] = max(s.extraAfter[k], st.After[k])
		if st.Dirty[k] {
			s.extraDirty[k] = true
		}
		if h := st.Synced[k]; h != "" && s.extraSyncedHash[k] == "" {
			s.extraSyncedHash[k] = h
		}
	}
}

// keepCloudExtras saves what loadCloudExtras reads, when it changed.
func (a *app) keepCloudExtras() {
	s := &a.privateCloud
	var st *cloudExtraState
	if s.extraLibrary != "" {
		st = &cloudExtraState{Library: s.extraLibrary, Seen: s.extrasAfter,
			After: map[string]int64{}, Dirty: map[string]bool{}, Synced: map[string]string{}}
		for _, k := range keptExtraKinds {
			// A remote queue still waiting for playback to stop was not applied:
			// ask for it again after a restart.
			if v := s.extraAfter[k]; v > 0 && (k != "queue" || s.pendingRemoteQueue == nil) {
				st.After[k] = v
			}
			if s.extraDirty[k] {
				st.Dirty[k] = true
			}
			if h := s.extraSyncedHash[k]; h != "" {
				st.Synced[k] = h
			}
		}
	}
	if old := a.settings.CloudExtras; old == nil && st == nil || old != nil && st != nil && old.Library == st.Library && old.Seen == st.Seen &&
		maps.Equal(old.After, st.After) && maps.Equal(old.Dirty, st.Dirty) && maps.Equal(old.Synced, st.Synced) {
		return
	}
	a.settings.CloudExtras = st
	a.settings.save()
}

func (s *privateCloudState) resetExtrasState() {
	s.extraLibrary = ""
	s.extrasLoaded = true
	s.extraErrors = nil
	s.extrasAfter = 0
	s.extraAfter = nil
	s.pendingResume = nil
	s.pendingRemoteQueue = nil
	s.extraDirty = nil
	s.extraDirtyGen = nil
	s.extraSyncedHash = nil
	s.offsetEdits = nil
	s.extrasReqSeq++
}

func (a *app) markCloudExtraDirty(kind string) {
	a.loadCloudExtras()
	defer a.keepCloudExtras()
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
	delete(s.extraErrors, kind)
	if kind == "lyric_offset" {
		s.offsetEdits = nil
	}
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
func (a *app) cloudJob(job func(context.Context, *privateCloudState) error, onFailure ...func()) {
	s := &a.privateCloud
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	s.cancel = cancel
	s.deviceRead++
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
				if len(onFailure) > 0 {
					onFailure[0]()
				}
				if s.device.Token == "" || s.pendingBind {
					s.lastError = friendlyCloudError(err)
					var locked *cloud.PairLockedError
					if errors.Is(err, cloud.ErrUnauthorized) && !errors.As(err, &locked) {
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
				case errors.Is(err, cloud.ErrAccountBusy),
					errors.Is(err, cloud.ErrNameTaken),
					errors.Is(err, cloud.ErrAccountDenied),
					errors.Is(err, cloud.ErrAccountUnsupported),
					errors.Is(err, cloud.ErrDeviceLimitReached),
					errors.Is(err, cloud.ErrApprovalPending),
					errors.Is(err, cloud.ErrApprovalRejected),
					errors.Is(err, cloud.ErrSelfRemoveDisabled),
					errors.Is(err, cloud.ErrPasswordAlreadySet),
					errors.Is(err, cloud.ErrPasswordNotAllowed),
					errors.Is(err, cloud.ErrResetInvalid),
					errors.Is(err, cloud.ErrProfileConflict),
					errors.Is(err, cloud.ErrProfileUnsupported):
					a.say("cloud", err.Error())
				default:
					a.say("cloud", "云端操作未完成，本地数据已保留，请检查服务器地址、授权状态或目录权限后重试")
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
				if info, iErr := d.AccountInfo(ctx); iErr == nil && info.UserID != "" {
					n.accountInfo = &info
				}
			}
		}
		return nil
	})
}

// Keep less common actions searchable even when their disclosure is closed.
func (k *settingsKit) cloudSection(key, title string, open *bool, rows func(), load ...func()) {
	if k.searching {
		q := k.query
		if k.match(title) {
			k.query = ""
		}
		rows()
		k.query = q
		return
	}
	k.opens("cloud-"+key, title, title, "", *open, func() {
		*open = !*open
		if *open && len(load) > 0 && !k.a.privateCloud.busy {
			load[0]()
		}
	})
	if *open {
		// Keep each level together, including custom controls and nested sections.
		outer := k.rows
		k.rows = 0
		section := ui.Column(k.context().Key("section-"+key)).Margin(0, 0, 12, 20)
		if k.a.motion != motionOff {
			section.Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Enter: &ui.Motion{Y: -5}})
		}
		section.Children(rows)
		k.rows = outer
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
	if s.device.Token == "" {
		a.ensureLocalServerChecked()
	}
	switch {
	case s.device.Token == "":
		a.cloudConnectRows(k, dir)
	case s.revoked:
		k.group("", func() {
			a.cloudAction(k, "授权已失效", "本机音乐库已保留。请用新的邀请或账号重新连接。", "重新连接", func() {
				s.resetDisconnected(1)
			})
		})
	case s.pendingBind:
		k.group("核对连接信息", func() {
			a.cloudIdentityRows(k)
		})
		k.group("选择同步内容", func() {
			a.firstRestoreRows(k, dir)
		})
	default:
		a.cloudSyncRows(k, dir)
	}
	if len(s.conflictCopies) > 0 {
		k.group("删除冲突恢复副本", func() {
			for _, cp := range s.conflictCopies {
				copyItem := cp
				desc := fmt.Sprintf("%d 首歌曲 · %s", len(copyItem.Tracks), copyItem.Reason)
				k.row(copyItem.Name, desc, func() {
					k.actionMenu("conflict-"+copyItem.ID, "处理冲突副本", "保留中", []string{"恢复为新歌单", "忽略副本"}, true, func(i int) {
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
	if s.pendingBind && !s.revoked {
		return
	}
	k.group("连接与数据", func() {
		if s.device.Token != "" && !s.pendingBind && !s.revoked {
			k.cloudSection("connection", "连接详情", &s.connectionOpen, func() {
				a.cloudIdentityRows(k)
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
				k.helpRow("退出并释放本机名额", "需要连接服务器，保留本地音乐。", func() { k.confirm("cloud-logout", "退出登录", s.busy, func() { a.logoutAccount(dir) }) })
				k.helpRow("仅断开本机，保留名额", "清除本机凭据，仍可在其他授权设备管理名额。", func() {
					k.confirm("cloud-disconnect", "断开", s.busy, func() {
						a.disconnectLocalDevice(dir)
					})
				})
			})
		}
		if s.canUpload() {
			k.cloudSection("sources", "共享音源", &s.packsOpen, func() {
				a.cloudButton(k, "packages", "服务器上的音源包", "仅下载你选择的包。搜索和播放由本机直连音源", "获取列表", func() {
					a.loadSharedSources()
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
			}, a.loadSharedSources)
			k.cloudSection("profile", "外观与设置备份", &s.profileOpen, func() { a.profileSettings(k, dir) }, a.loadProfilePreview)
		}
		k.cloudSection("backup", "本机备份与恢复", &s.backupOpen, func() { a.cloudBackupRows(k, dir) }, func() {
			gen := s.gen
			go func() {
				list, err := listLocalBackups(dir)
				a.cloudPost(func() {
					if err == nil && gen == s.gen {
						s.backups = list
						a.redraw()
					}
				})
			}()
		})
		a.serverSettings(k)
	})
}

func (a *app) disconnectLocalDevice(dir string) {
	s := &a.privateCloud
	if err := clearProtectedDevice(dir); err != nil {
		s.lastError = "未能移除本机凭据，连接已保留。请检查目录权限后重试"
		a.say("cloud", s.lastError)
		return
	}
	s.resetDisconnected(s.mode)
	a.say("cloud", "已断开本机连接，服务器仍保留设备授权")
}

func (a *app) cloudButton(k *settingsKit, key, label, desc, action string, fn func()) {
	k.row(label, desc, func() {
		if k.button("cloud-"+key, action, nil, a.privateCloud.busy, false).Clicked() {
			fn()
		}
	})
}

func (a *app) cloudIdentityRows(k *settingsKit) {
	s := &a.privateCloud
	k.stateRow("服务器", cloud.DisplayBase(s.device.Base), func() {})
	if s.identity.UserName != "" {
		k.stateRow("当前用户", s.identity.UserName, func() {})
	}
	if s.identity.DeviceName != "" {
		k.stateRow("此设备", s.identity.DeviceName, func() {})
	}
	k.stateRow("本机曲库", fmt.Sprintf("%d 首收藏 · %d 张歌单", len(a.library.likes.Tracks), len(a.library.lists)), func() {})
	if s.summary != "" {
		k.stateRow("云端曲库", s.summary, func() {})
	}
}

func (a *app) cloudBackupRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	k.stateRow("本机曲库", fmt.Sprintf("%d 首收藏 · %d 张歌单", len(a.library.likes.Tracks), len(a.library.lists)), func() {})
	k.row("备份到这台电脑", "在这台电脑上保存收藏、歌单和最近播放，不含音频文件", func() {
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
						a.say("cloud", "本地备份未完成，现有曲库未受影响，请检查磁盘空间和目录写入权限后重试")
						return
					}
					mygo.Shell.ShowItemInFolder(file)
				})
			}()
		}
	})
	if len(s.backups) > 1 {
		names := make([]string, len(s.backups))
		for i, b := range s.backups {
			names[i] = filepath.Base(b.Path)
		}
		label := "选择备份"
		if s.backupPath != "" {
			label = filepath.Base(s.backupPath)
		}
		k.row("本地备份", "选择其他日期后请重新检查", func() {
			if s.busy {
				ui.Text(k.context(), label).FontSize(13.5).TextColor(k.ink.muted).SingleLine()
			} else {
				k.actionMenu("backup-list", "本地备份", label, names, false, func(i int) { s.backupPath = s.backups[i].Path; s.restorePreview = nil })
			}
		})
	}
	k.row("从备份恢复", "选择备份并检查完整性，确认后再替换本机音乐库。", func() {
		if k.button("preview-restore", "检查并预览", nil, s.busy, false).Clicked() {
			s.busy = true
			gen := s.gen
			selected := s.backupPath
			go func() {
				list, err := listLocalBackups(dir)
				var preview *localBackupInfo
				if err == nil && len(list) > 0 {
					if selected == "" {
						selected = list[0].Path
					}
					if info, iErr := restoreLocalBackup(dir, selected, false); iErr == nil {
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
					if preview != nil {
						s.backupPath = preview.Path
					} else {
						s.backupPath = ""
					}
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
			k.confirmSafe("confirm-restore", "先备份并恢复", s.busy, func() {
				prev := p
				target := p.Path
				targetSHA := p.SHA256
				s.busy = true
				s.restorePreview = nil
				if !a.tryChangeLibrary(libraryCommand{
					kind:        "restore_backup",
					restoreDir:  dir,
					restorePath: target,
					restoreSHA:  targetSHA,
					cloudGen:    s.gen,
				}) {
					s.busy = false
					s.restorePreview = prev
					a.afterCloudBusy()
				}
			})
		})
	}
}

func (a *app) cloudConnectRows(k *settingsKit, dir string) {
	s := &a.privateCloud
	if (s.localServer.online || s.server != nil) && s.account.mode != accountRegistration {
		srv := s.server
		k.group("", func() {
			k.rowOf(settingRow{
				label: "Cloudy Server",
				desc:  "本机运行中",
				tip:   "先预览，确认后再合并收藏和歌单",
				keep:  true,
			}, func() {
				if k.cloudPrimary("connect-local-server", "一键连接", s.busy) {
					if s.localServer.online {
						a.connectLocalCloudServer(dir)
						return
					}
					a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
						link, err := srv.Invite()
						if err != nil {
							return err
						}
						n.invite = ""
						n.code = nil
						return n.pair(ctx, dir, link)
					})
				}
			})
		})
	}
	title := "连接已有私人云"
	if s.localServer.online || s.server != nil {
		title = "连接其他私人云"
	}
	if s.account.mode == accountRegistration {
		title = "注册邀请"
	}
	k.group(title, func() {
		a.cloudConnectionForm(k, dir)
		if s.account.mode != accountRegistration && a.hasSavedCloudCredential(dir) {
			a.cloudButton(k, "load", "上次连接", "", "恢复上次连接", func() {
				s.mode = 1
				a.loadCloudDevice(dir)
			})
		}
		if s.lastError != "" {
			k.rowOf(settingRow{label: "连接提示", desc: s.lastError, warn: true}, func() {})
		}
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

// extraProblem names the optional items the last sync left out, and why.
func (s *privateCloudState) extraProblem() (names, reason string) {
	for _, k := range []struct{ kind, name string }{{"history", "播放历史"}, {"progress", "播放进度"}, {"queue", "播放队列"}, {"lyric_offset", "歌词偏移"}} {
		if r := s.extraErrors[k.kind]; r != "" {
			if names != "" {
				names += "、"
			}
			names += k.name
			if reason == "" {
				reason = r
			}
		}
	}
	return names, reason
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
	if name, reason := s.extraProblem(); name != "" {
		return name + "没有同步", reason, "重试"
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
	k.group("当前连接", func() {
		if s.libraryMismatch {
			k.helpRow("需要切换音乐库", "本机之前同步的是另一个音乐库。切换前会先备份本机内容。", func() {
				k.confirmSafe("switch-cloud-lib", "备份并切换库", s.busy, func() { a.startLibrarySync(dir, true) })
			})
			return
		}
		title, detail, action := a.cloudSyncStatus()
		statusText := title
		if s.identity.UserName != "" {
			statusText = s.identity.UserName + " · " + title
		}
		if s.lastError != "" {
			statusText = s.lastError
		}
		k.rowOf(settingRow{label: cloud.DisplayBase(s.device.Base), desc: statusText, keep: true, tip: detail, warn: s.lastError != ""}, func() {
			if s.rolledBack {
				a.restartSyncButton(k, dir)
				return
			}
			if k.button("cloud-primary", action, nil, s.busy, false).Clicked() {
				if s.lastError == "" && a.cloudSyncPaused() {
					a.say("cloud", "请在下方开启要同步的项目")
					return
				}
				a.startLibrarySync(dir, false)
			}
		})
		if r := s.pendingResume; r != nil {
			desc := fmt.Sprintf("%s · %s", r.Song.Title, clock(time.Duration(r.PositionMS)*time.Millisecond))
			k.stateRow("另一台设备的播放进度", desc, func() {
				if k.button("cloud-confirm-resume", "确认续播", nil, s.busy, false).Clicked() && a.confirmRemoteResume(*r) {
					s.pendingResume = nil
				}
			})
		}
	})
	if s.libraryMismatch {
		return
	}
	k.group("同步范围", func() { a.boundScopeRows(k, dir) })
}

// restartSyncButton backs up first, like every sync the listener starts.
func (a *app) restartSyncButton(k *settingsKit, dir string) {
	k.confirmSafe("cloud-restart-sync", "重新开始同步", a.privateCloud.busy, func() { a.restartLibrarySync(dir) })
}

func (a *app) restartLibrarySync(dir string) {
	a.startSync(dir, libraryCommand{kind: "sync", restart: true, scopeChoice: a.restoreScopeChoice()})
}

func (a *app) startVerifiedLibrarySync(dir string, switchLib bool) {
	a.startSyncChoice(dir, switchLib, a.restoreScopeChoice())
}

// restoreScopeChoice is what a first bind was told to sync, if this is one.
func (a *app) restoreScopeChoice() *libraryScope {
	var choice *libraryScope
	if s := &a.privateCloud; s.pendingBind && s.restore != nil && s.restore.dir != "" && s.restore.library == s.device.Library && s.restore.scope != 0 {
		value := s.restore.scope
		choice = &value
	}
	return choice
}

func (a *app) startSyncChoice(dir string, switchLib bool, choice *libraryScope) {
	kind := "sync"
	if switchLib {
		kind = "switch_library"
	}
	a.startSync(dir, libraryCommand{kind: kind, scopeChoice: choice})
}

func (a *app) startSync(dir string, c libraryCommand) {
	s := &a.privateCloud
	if a.library.commands == nil || s.device.Token == "" || s.busy {
		return
	}
	data, err := a.beforeFirstRestore()
	if err != nil {
		a.say("cloud", "无法备份播放设置，已取消绑定")
		return
	}
	s.stopAutoTimers()
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), librarySyncTimeout)
	s.cancel = cancel
	s.busy, s.syncing = true, true
	gen := s.gen
	dev := s.device
	c.device, c.ctx, c.cloudGen = dev, ctx, gen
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
			case a.library.commands <- c:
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

// startAutoSync starts a background automatic sync (debounced upload, retry, or
// periodic poll) without taking an eager manual library-*.sqlite backup. When
// autoPoll is true and local pendingOps == 0, the library worker probes the
// server read-only first and skips disk writes, backups, toasts and UI rewrites
// when nothing changed.
func (a *app) startAutoSync(dir string, autoPoll bool) {
	s := &a.privateCloud
	if a.library.commands == nil || s.device.Token == "" || s.busy {
		return
	}
	s.stopAutoTimers()
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), librarySyncTimeout)
	s.cancel = cancel
	s.busy, s.syncing = true, true
	gen := s.gen
	dev := s.device
	select {
	case <-a.library.done:
		cancel()
		s.cancel = nil
		s.busy, s.syncing = false, false
	case a.library.commands <- libraryCommand{
		kind:      "sync",
		device:    dev,
		ctx:       ctx,
		cloudGen:  gen,
		silent:    true,
		autoPoll:  autoPoll,
		held:      autoPoll && s.heldReason != "" && time.Now().Before(s.heldRetryAt),
		retrying:  s.heldReason != "",
		backupDir: dir,
	}:
	default:
		cancel()
		s.cancel = nil
		s.busy, s.syncing = false, false
		a.afterCloudBusy()
	}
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
		a.say("cloud", "已开启自动同步")
	}
	if s.pendingDir != "" {
		dir := s.pendingDir
		s.pendingDir = ""
		a.persistCloudBinding(dir)
	}
	// The bind is confirmed: a revocation recorded for this library is over,
	// and automatic sync resumes per the listener's choice.
	a.clearCloudRevoked(a.privateCloud.device.Library)
	if a.settings.CloudAutoSync {
		a.scheduleAutoSyncPoll()
	}
}

// Desktop keyrings can block on an unlock prompt. The cloud controls stay
// busy until the save finishes so a disconnect cannot race the new file.
func (a *app) persistCloudBinding(dir string) {
	s := &a.privateCloud
	d, gen := s.device, s.gen
	finish := func(err error) {
		a.invalidateSavedCredCache()
		if err == nil {
			return
		}
		s.lastError = "曲库已合并，未能保存设备授权。请检查目录权限后重新配对"
		if errors.Is(err, syncclient.ErrLegacyDevice) {
			s.lastError = err.Error()
		} else if errors.Is(err, syncclient.ErrKeyringUnavailable) {
			s.lastError = "曲库已合并，未能保存设备授权。" + syncclient.ErrKeyringUnavailable.Error()
		}
		a.say("cloud", s.lastError)
	}
	if err := a.settings.saveNow(); err != nil {
		finish(err)
		return
	}
	if runtime.GOOS == "windows" || a.win == nil {
		finish(saveProtectedDevice(dir, d))
		return
	}
	s.busy = true
	go func() {
		err := saveProtectedDevice(dir, d)
		a.cloudPost(func() {
			if !s.owns(d, gen) {
				return
			}
			s.busy = false
			finish(err)
			a.afterCloudBusy()
		})
	}()
}

// autoRestoreCloudDevice reloads the protected device credential saved by an
// earlier pairing so automatic sync resumes after a restart with no user
// action (pull, merge, then poll). It only runs when auto sync is on and the
// library binding was already confirmed; an unconfirmed or revoked device is
// never uploaded from. Restored devices with auto sync off keep the old
// manual "恢复上次连接" path.
func (a *app) autoRestoreCloudDevice() {
	a.settings.normalizeAutoSync()
	s := &a.privateCloud
	if s.busy || s.device.Token != "" || !a.settings.CloudAutoSync {
		return
	}
	dir, err := a.cloudDataDir()
	if err != nil {
		return
	}
	if runtime.GOOS == "windows" || a.win == nil {
		a.resumeCloudDevice(loadProtectedDevice(dir))
		return
	}
	gen := s.gen
	s.busy = true
	go func() {
		d, ok, err := loadProtectedDevice(dir)
		a.cloudPost(func() {
			if gen != s.gen {
				return
			}
			s.busy = false
			a.resumeCloudDevice(d, ok, err)
		})
	}()
}

func (a *app) resumeCloudDevice(d cloud.Device, ok bool, err error) {
	if a.quitting || a.privateCloud.device.Token != "" || !a.settings.CloudAutoSync {
		return
	}
	if err != nil {
		log.Println("cloud credential:", err)
		a.privateCloud.lastError = "读不到这台设备的连接凭据，自动同步已停止。本机歌曲仍在，请重新连接"
		if errors.Is(err, syncclient.ErrKeyringUnavailable) || errors.Is(err, syncclient.ErrLegacyDevice) {
			a.privateCloud.lastError = err.Error()
		}
		a.say("cloud", a.privateCloud.lastError)
		return
	}
	if !ok || d.Token == "" || d.Library == "" || d.Base == "" {
		return
	}
	if a.library.scopePending || a.library.scopeLibrary != "" && a.library.scopeLibrary != d.Library || !slices.Contains(a.settings.CloudBoundLibraries, d.Library) {
		return
	}
	if slices.Contains(a.settings.CloudRevokedLibraries, d.Library) {
		// Known-refused authorization: a restart never restores it. Pairing
		// again clears the mark and resumes per the listener's choice.
		a.privateCloud.lastError = "设备授权已失效，本机音乐库已保留，请使用新的邀请或账号重新连接"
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
		id, idErr := d.Identity(ctx)
		info, infoErr := d.AccountInfo(ctx)
		a.cloudPost(func() {
			if !a.privateCloud.owns(d, gen) {
				return
			}
			changed := false
			if idErr == nil && id.UserName != "" {
				a.privateCloud.identity = id
				changed = true
			}
			if infoErr == nil && info.UserID != "" {
				cp := info
				a.privateCloud.accountInfo = &cp
				changed = true
			}
			if changed {
				a.redraw()
			}
		})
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
				a.say("cloud", "音源包校验失败或与现有音源冲突，现有音源未更改，请检查音源管理后再试")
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
				a.startAutoSync(dir, false)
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
				a.startAutoSync(dir, true)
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
				a.startAutoSync(dir, false)
			}
		})
	})
}

// pendingCloudProgress snapshots the player on the UI thread. The update time
// is excluded from the hash so an unchanged position need not be uploaded.
func (a *app) pendingCloudProgress(now int64) (cloud.ExtraItem, string) {
	cur := a.pl.Current()
	if cur == nil {
		return cloud.ExtraItem{}, ""
	}
	song, ok := buildSafeExtraSong(a.onlineSong(*cur))
	if !ok {
		return cloud.ExtraItem{}, ""
	}
	p := cloud.ProgressExtra{Song: song, PositionMS: a.pl.Position().Milliseconds()}
	hash := extraPayloadHash(p)
	if hash == a.privateCloud.extraSyncedHash["progress"] {
		return cloud.ExtraItem{}, ""
	}
	p.UpdatedAt = now
	raw, err := json.Marshal(p)
	if err != nil {
		return cloud.ExtraItem{}, ""
	}
	return cloud.ExtraItem{Kind: "progress", UpdatedAt: now, Payload: raw}, hash
}

// The normal sync posts its reply to the UI. At quit the event loop may have
// stopped, so give the last upload its own deadline and discard its reply.
func (a *app) flushCloudProgressOnQuit(timeout time.Duration) {
	s := &a.privateCloud
	s.cancelPending()
	if timeout <= 0 || !a.settings.CloudSyncProgress || !s.canUpload() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	item, hash := a.pendingCloudProgress(time.Now().Unix())
	if hash == "" || ctx.Err() != nil {
		return
	}
	dev := s.device
	batch := cloud.ExtrasBatch{After: s.extraAfter["progress"], Items: []cloud.ExtraItem{item}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = dev.ExchangeExtras(ctx, batch)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (a *app) syncCloudExtras(pushProgressOnly bool) {
	s := &a.privateCloud
	if !s.canUpload() {
		return
	}
	a.loadCloudExtras()
	if s.extraLibrary != "" && s.extraLibrary != s.device.Library {
		s.resetExtrasState()
	}
	s.extraLibrary = s.device.Library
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
	extraErrors := make(map[string]string)
	// One item the server would refuse must not hold back the others.
	add := func(item cloud.ExtraItem, hash string) {
		if err := cloud.ValidateExtra(item); err != nil {
			extraErrors[item.Kind] = err.Error()
			return
		}
		items = append(items, item)
		sentHashes[item.Kind] = hash
	}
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
		if item, hash := a.pendingCloudProgress(now); hash != "" {
			add(item, hash)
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
					add(cloud.ExtraItem{Kind: "history", UpdatedAt: now, Clear: clr, Payload: raw}, h)
				}
			}
		}
		if a.settings.CloudSyncQueue {
			queue := a.pl.Queue()
			order, at := a.pl.PlayOrder()
			q, ok := syncclient.PlaybackQueue(len(queue), at, func(i int) (cloud.Song, bool) {
				return buildSafeExtraSong(a.onlineSong(queue[order[i]]))
			})
			h := extraPayloadHash(q)
			if !ok {
				extraErrors["queue"] = "当前歌曲无法同步，已保留本机队列"
			} else if send, clr := shouldSend("queue", h, len(q.Songs) > 0); send {
				q.PositionMS, q.UpdatedAt = a.pl.Position().Milliseconds(), now
				if raw, err := json.Marshal(q); err == nil {
					add(cloud.ExtraItem{Kind: "queue", UpdatedAt: now, Clear: clr, Payload: raw}, h)
				}
			}
		}
		if a.settings.CloudSyncLyricOffset {
			offsets := a.localLyricOffsets()
			h := extraPayloadHash(cloud.LyricOffsetExtra{Offsets: offsets})
			if send, clr := shouldSend("lyric_offset", h, len(offsets) > 0); send {
				if raw, err := json.Marshal(cloud.LyricOffsetExtra{Offsets: offsets, UpdatedAt: now}); err == nil {
					add(cloud.ExtraItem{Kind: "lyric_offset", UpdatedAt: now, Clear: clr, Payload: raw}, h)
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
		// A server put back from a backup is behind the versions kept here and
		// refuses them. Go on from where it is: what is here stays, and edits
		// still waiting are uploaded next time.
		rewound := int64(-1)
		if err != nil && after > 0 && ctx.Err() == nil && !errors.Is(err, cloud.ErrUnauthorized) {
			if now, headErr := exchangeCloudExtras(ctx, dev, 0, nil); headErr == nil && now.Supported && now.After < after {
				rewound = now.After
			}
		}
		a.cloudPost(func() {
			if !s.owns(dev, gen) || reqSeq != s.extrasReqSeq || !s.canUpload() {
				return
			}
			if rewound >= 0 {
				s.extrasAfter = min(s.extrasAfter, rewound)
				for k, v := range s.extraAfter {
					s.extraAfter[k] = min(v, rewound)
				}
				a.keepCloudExtras()
				return
			}
			if s.extraErrors == nil {
				s.extraErrors = make(map[string]string)
			}
			for _, k := range activeKinds {
				reason := extraErrors[k]
				if err != nil {
					reason = friendlyCloudError(err)
				} else if !res.Supported {
					reason = "服务器版本较旧，不支持此项"
				}
				if delete(s.extraErrors, k); reason != "" && a.cloudExtraEnabled(k) {
					s.extraErrors[k] = reason
				}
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
			// The cloud put its own offsets before ours, or ours were never there:
			// those only this device has are kept and go up next.
			keepOffsets := res.LyricOffset != nil && (s.extraSyncedHash["lyric_offset"] == "" ||
				sentHashes["lyric_offset"] != "" && sentHashes["lyric_offset"] != extraPayloadHash(cloud.LyricOffsetExtra{Offsets: res.LyricOffset.Offsets}))
			// A lost reply can leave the server one write ahead. It will
			// return our previous value instead of accepting a new edit.
			// Keep that edit pending until the next exchange with a fresh
			// cursor. Never restore a portable projection over local files.
			ownReply := func(kind, hash string) {
				if !a.cloudExtraEnabled(kind) {
					return
				}
				s.extraSyncedHash[kind] = hash
				if h := sentHashes[kind]; h != "" && h != hash {
					delete(sentHashes, kind)
					if s.extraDirty == nil {
						s.extraDirty = make(map[string]bool)
					}
					s.extraDirty[kind] = true
				}
			}
			if q := res.Queue; q != nil && !pushProgressOnly {
				hash := extraPayloadHash(cloud.QueueExtra{Songs: q.Songs, Index: q.Index})
				if res.Origin["queue"].Own || hash == sentHashes["queue"] {
					ownReply("queue", hash)
					res.Queue = nil
				}
			}
			if h := res.History; h != nil && !pushProgressOnly && res.Origin["history"].Own {
				ownReply("history", extraPayloadHash(cloud.HistoryExtra{Songs: h.Songs}))
				res.History = nil
			}
			if p := res.Progress; p != nil {
				hash := extraPayloadHash(cloud.ProgressExtra{Song: p.Song, PositionMS: p.PositionMS})
				if res.Origin["progress"].Own || hash == sentHashes["progress"] {
					ownReply("progress", hash)
					res.Progress = nil
				}
			}
			for k, h := range sentHashes {
				if !a.cloudExtraEnabled(k) {
					continue
				}
				if a.privateCloud.extraDirtyGen[k] == sentDirtyGen[k] {
					a.privateCloud.extraSyncedHash[k] = h
					delete(a.privateCloud.extraDirty, k)
					if k == "lyric_offset" && !keepOffsets {
						s.offsetEdits = nil
					}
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
			if keepOffsets && len(a.localLyricOffsets()) > 0 {
				if s.extraDirty == nil {
					s.extraDirty = make(map[string]bool)
				}
				s.extraDirty["lyric_offset"] = true
			}
			if extraErrors["queue"] != "" && s.extraDirty["queue"] {
				res.Queue = nil
			}
			a.applyCloudExtrasResultWithGen(res, sentDirtyGen, pushProgressOnly)
		})
	}()
}

// localLyricOffsets is every offset set here, by the song's portable key.
func (a *app) localLyricOffsets() map[string]int {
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
	return offsets
}

// mergeLyricOffsets adds to the cloud's offsets those that wait here. For one
// song the cloud's value wins, unless it was just changed here.
func (a *app) mergeLyricOffsets(remote map[string]int) map[string]int {
	merged := a.localLyricOffsets()
	for k, v := range remote {
		if !a.privateCloud.offsetEdits[k] {
			merged[k] = v
		}
	}
	return merged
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

// A device-file key is the opaque identity ShareSong sent, never a source
// candidate or a path supplied by the other device. Scan once per queue.
func (a *app) cloudPlaybackTracks(songs []cloud.Song, selected int) ([]model.Track, bool) {
	tracks := make([]model.Track, len(songs))
	missing := make(map[string][]int)
	for i, song := range songs {
		if song.Source == "device-file" {
			missing[song.Key] = append(missing[song.Key], i)
		} else {
			tracks[i] = a.trackFromCloudSong(song)
			// A phone's local ID or a legacy row is not an online source.
			// The file may also have moved since the last library scan.
			if song.Source == "local" || song.Source == "legacy-id" {
				path := tracks[i].LocalPath
				if path == "" {
					path = a.fileOfOtherDevice(tracks[i])
				}
				if _, ok := regularFile(path); !ok {
					a.say("cloud", "本机找不到对应的音频文件，已保留当前队列和播放进度")
					return nil, false
				}
			} else if i == selected && (a.sources.rev > 0 || a.sources.invalid || a.sources.loading) &&
				a.trackSourceMissing(tracks[i]) {
				if _, ok := regularFile(a.downloadedFile(tracks[i])); !ok {
					a.say("cloud", "本机音源暂不可用，已保留当前队列和播放进度")
					return nil, false
				}
			}
		}
	}
	if len(missing) == 0 {
		return tracks, true
	}
	lists := [][]model.Track{a.pl.Queue(), a.localLikes(), a.localRecent(), a.lib.tracks, a.downloadTracks(), a.catalog.tracks}
	for _, pl := range a.localPlaylists() {
		lists = append(lists, pl.Tracks)
	}
	for _, list := range lists {
		for i := range list {
			tr := &list[i]
			if tr.LocalPath == "" {
				continue
			}
			key := syncclient.ShareSong(*tr).Key
			if positions := missing[key]; len(positions) != 0 {
				info, err := os.Stat(tr.LocalPath)
				if err != nil || !info.Mode().IsRegular() {
					continue
				}
				for _, pos := range positions {
					tracks[pos] = *tr
				}
				delete(missing, key)
				if len(missing) == 0 {
					return tracks, true
				}
			}
		}
	}
	a.say("cloud", "本机找不到对应的音频文件，已保留当前队列和播放进度")
	return nil, false
}

// Compare the portable identity, never a title or a numeric ID. A device-file
// placeholder has no recording of its own and cannot supply a pause position.
func (a *app) currentCloudSongIs(song cloud.Song) bool {
	cur := a.pl.Current()
	if cur == nil || song.Source == "" || song.Key == "" {
		return false
	}
	if song.Source == "device-file" {
		return cur.LocalPath != "" && syncclient.SameSharedSong(syncclient.ShareSong(*cur), song)
	}
	if song.Source == "local" || song.Source == "legacy-id" {
		return false
	}
	tr := a.onlineSong(*cur)
	return tr.LocalPath == "" && tr.SourceID == song.Source && tr.SourceKey == song.Key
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
		a.keepCloudExtras()
		return
	}
	if q.Index < 0 || q.Index >= len(q.Songs) {
		a.say("cloud", "云端曲目位置无效，已保留当前队列和播放进度")
		return
	}
	tracks, ok := a.cloudPlaybackTracks(q.Songs, q.Index)
	if !ok {
		return
	}
	order := make([]int, len(tracks))
	for i := range order {
		order[i] = i
	}
	defer a.keepCloudExtras()
	at := q.Index
	session := player.Session{Queue: tracks, Order: order, At: at}
	if a.currentCloudSongIs(q.Songs[at]) {
		// The remote position only applies after the listener confirms.
		session.Position = a.pl.Position().Milliseconds()
		tracks[at] = *a.pl.Current()
	}
	if a.pl.Restore(session) {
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
	defer a.keepCloudExtras()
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
	if a.settings.CloudSyncProgress && res.Progress != nil && !res.Origin["progress"].Own && unchangedDuringSync("progress") {
		markKindAfter("progress")
		a.privateCloud.extraSyncedHash["progress"] = extraPayloadHash(cloud.ProgressExtra{Song: res.Progress.Song, PositionMS: res.Progress.PositionMS})
		// A newer progress event supersedes the old offer even when there
		// is nothing left to confirm on the current recording.
		a.privateCloud.pendingResume = nil
		if !a.currentCloudSongIs(res.Progress.Song) || a.pl.Position().Milliseconds() != res.Progress.PositionMS {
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
		remote := res.LyricOffset.Offsets
		if a.privateCloud.extraDirty["lyric_offset"] {
			remote = a.mergeLyricOffsets(remote)
		}
		if maps.Equal(remote, res.LyricOffset.Offsets) {
			delete(a.privateCloud.extraDirty, "lyric_offset")
			a.privateCloud.offsetEdits = nil
		}
		if len(remote) == 0 {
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
			prevOffsets := make(map[string]int, len(a.settings.CloudLyricOffsets))
			for k, v := range a.settings.CloudLyricOffsets {
				prevOffsets[k] = v
			}
			if a.settings.CloudLyricOffsets == nil {
				a.settings.CloudLyricOffsets = make(map[string]int, len(remote))
			}
			if a.settings.LyricShift == nil {
				a.settings.LyricShift = make(map[int64]int)
			}
			changed := false
			// Remote offsets map is authoritative: remove keys reset to 0 or dropped on peer.
			for k := range prevOffsets {
				if v, ok := remote[k]; !ok || v == 0 {
					delete(a.settings.CloudLyricOffsets, k)
					changed = true
				}
			}
			for k, v := range remote {
				if v == 0 {
					continue
				}
				if a.settings.CloudLyricOffsets[k] != v {
					a.settings.CloudLyricOffsets[k] = v
					changed = true
				}
			}
			for _, tr := range a.allLocalTracksForExtras() {
				if sg, ok := buildSafeExtraSong(tr); ok {
					key := sg.Source + "\x00" + sg.Key
					if off, ok := a.settings.CloudLyricOffsets[key]; ok && off != 0 {
						if a.settings.LyricShift[tr.ID] != off {
							a.settings.LyricShift[tr.ID] = off
							changed = true
						}
					} else if _, wasSynced := prevOffsets[key]; wasSynced {
						if _, hadShift := a.settings.LyricShift[tr.ID]; hadShift {
							delete(a.settings.LyricShift, tr.ID)
							changed = true
						}
					}
				}
			}
			if changed {
				a.settings.save()
			}
		}
	}
}

func (a *app) confirmRemoteResume(p cloud.ProgressExtra) bool {
	tracks, ok := a.cloudPlaybackTracks([]cloud.Song{p.Song}, 0)
	if !ok {
		return false
	}
	a.markCloudExtraDirty("queue")
	a.pl.PlayNowAt(tracks[0], time.Duration(p.PositionMS)*time.Millisecond)
	a.say("cloud", "已按确认位置续播")
	return true
}

func previewCloud(device cloud.Device) (string, error) {
	return previewCloudCtx(context.Background(), device)
}

// cloudPreviewTimeout leaves time, within one cloudJob, for what follows the
// preview when a device pairs.
var cloudPreviewTimeout = 12 * time.Second

func previewCloudCtx(parent context.Context, device cloud.Device) (string, error) {
	ctx, cancel := context.WithTimeout(parent, cloudPreviewTimeout)
	defer cancel()
	r := syncclient.NewHistory()
	for {
		out, err := device.Exchange(ctx, cloud.Batch{After: r.Revision})
		if err != nil {
			// The counts are only informative: a long history must not keep a
			// new device from binding, the sync itself has much more time.
			if r.Revision > 0 && parent.Err() == nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "内容较多，暂未统计数量", nil
			}
			return "", err
		}
		for _, op := range out.Changes {
			r.Apply(op)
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
	res, err := cloud.PairDetailed(ctx, link, s.pairName, runtime.GOOS)
	if err != nil {
		return err
	}
	if err := s.acceptDevice(ctx, dir, res.Device); err != nil {
		return err
	}
	if res.FirstJoin && res.CanSetPassword && !res.HasPassword {
		s.firstJoinPrompt = &firstJoinPrompt{
			open:     true,
			nickname: res.Nickname,
		}
	} else {
		s.firstJoinPrompt = nil
	}
	return nil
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
	if info, iErr := d.AccountInfo(ctx); iErr == nil && info.UserID != "" {
		s.accountInfo = &info
	} else {
		s.accountInfo = nil
	}
	s.pendingBind = true
	// A new pairing is a new authorization: the old device's revocation no
	// longer applies once the bind is confirmed.
	s.revoked = false
	s.summary = summary
	return nil
}

func (a *app) loadSharedSources() {
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		err := a.listCloudPackages(ctx, n)
		if err == nil && len(n.packageInfos) == 0 && len(n.packages) == 0 {
			a.post(func() { a.say("cloud", "服务器没有可用音源包") })
		}
		return err
	})
}
