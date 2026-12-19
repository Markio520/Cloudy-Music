package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// automationCloudAction carries out the private-cloud and bridge component
// commands on the main thread, through the same functions the settings
// buttons call. Each one attaches its result to a.autoExtra.
func (a *app) automationCloudAction(req automationRequest) error {
	switch req.Action {
	case "cloud_state", "bridge_status":
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "cloud_pair":
		invite, _ := req.Args["invite"].(string)
		if strings.TrimSpace(invite) == "" {
			return errors.New("cloud_pair requires args.invite")
		}
		dir, err := a.cloudDataDir()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := a.privateCloud.pair(ctx, dir, invite); err != nil {
			return err
		}
		a.privateCloud.cancelPending()
		a.privateCloud.resetExtrasState()
		a.privateCloud.mode = 1
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "cloud_sync", "cloud_switch_library":
		dir, err := a.cloudDataDir()
		if err != nil {
			return err
		}
		if a.privateCloud.device.Token == "" {
			return errors.New("尚未配对私人云")
		}
		if a.privateCloud.busy {
			return errors.New("已有同步任务正在进行")
		}
		a.startLibrarySync(dir, req.Action == "cloud_switch_library")
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "cloud_set_auto_sync":
		if req.Enabled == nil {
			return errors.New("cloud_set_auto_sync requires enabled")
		}
		a.settings.setAutoSyncChoice(*req.Enabled)
		_ = a.settings.save()
		if !a.settings.CloudAutoSync {
			a.privateCloud.stopAutoTimers()
		} else {
			a.scheduleAutoSyncPoll()
		}
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "packages_list":
		return a.automationPackagesList()
	case "package_install":
		return a.automationPackageInstall(req)
	case "package_set_enabled":
		if req.Enabled == nil {
			return errors.New("package_set_enabled requires enabled")
		}
		id, _ := req.Args["id"].(string)
		if id == "" {
			return errors.New("package_set_enabled requires args.id")
		}
		on := *req.Enabled
		a.changePack(func(store sourcepack.Store) error { return store.SetEnabled(id, on) }, "已更新音源包状态")
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "package_set_child":
		if req.Enabled == nil {
			return errors.New("package_set_child requires enabled")
		}
		id, _ := req.Args["id"].(string)
		child, _ := req.Args["child"].(string)
		if id == "" || child == "" {
			return errors.New("package_set_child requires args.id and args.child")
		}
		on := *req.Enabled
		a.changePack(func(store sourcepack.Store) error { return store.SetChild(id, child, on) }, "已更新子源状态")
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "bridge_list":
		return a.automationBridgeList()
	case "bridge_install":
		return a.automationBridgeInstall(req)
	case "bridge_start":
		a.requestBridgeStart()
		if a.bridge.pendingPath == "" || a.bridge.pendingSHA == "" {
			detail := a.bridge.detail
			if detail == "" {
				detail = "没有可启动的已授权桥接组件"
			}
			return errors.New(detail)
		}
		a.startManagedBridgeConfirmed()
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "bridge_stop":
		a.stopManagedBridge()
		a.autoExtra = a.cloudAutomationState()
		return nil
	case "playlist_import_file":
		return a.automationPlaylistImport(req)
	case "bridge_disable":
		a.disableBridgeComponent()
		if a.bridge.comp.message != "" {
			return errors.New(a.bridge.comp.message)
		}
		a.autoExtra = a.cloudAutomationState()
		return nil
	}
	return unknownAutomationAction(req.Action)
}

// automationPlaylistImport runs the offline file import path of the import
// dialog: parse the file, preview, then confirm the new playlist. It needs no
// platform login or authorization, like the dialog.
func (a *app) automationPlaylistImport(req automationRequest) error {
	path, _ := req.Args["path"].(string)
	if path == "" || !filepath.IsAbs(path) {
		return errors.New("playlist_import_file requires an absolute args.path")
	}
	name, _ := req.Args["name"].(string)
	a.openPlaylistImport()
	s := &a.playlistImport
	s.path, s.name = path, name
	if auto, ok := req.Args["auto_match"].(bool); ok {
		s.auto = auto
	}
	if !a.playlistImportPrepare() {
		msg := s.previewErr
		if msg == "" {
			msg = "无法解析歌单文件"
		}
		a.playlistImportClose()
		return errors.New(msg)
	}
	name, count := s.preview.Name, s.preview.Count()
	a.playlistImportConfirm()
	a.autoExtra = map[string]any{"name": name, "count": count}
	return nil
}

func bridgeStatusText(kind bridgeStatusKind) string {
	switch kind {
	case bridgeRunningManaged:
		return "running_managed"
	case bridgeRunningExternal:
		return "running_external"
	case bridgeWrongService:
		return "wrong_service"
	case bridgeStopped:
		return "stopped"
	case bridgeError:
		return "error"
	default:
		return "unknown"
	}
}

func (a *app) cloudAutomationState() map[string]any {
	s := &a.privateCloud
	last := ""
	if !s.lastSuccess.IsZero() {
		last = s.lastSuccess.Format(time.RFC3339Nano)
	}
	packs := make([]map[string]any, 0, len(a.sources.packs.entries))
	for _, e := range a.sources.packs.entries {
		children := make([]map[string]any, 0, len(e.Sources))
		for _, ch := range e.Sources {
			children = append(children, map[string]any{
				"id": ch.ID, "enabled": ch.Source.Enabled, "origin": ch.Origin,
				"permissions": ch.Permissions, "codecs": ch.Codecs,
			})
		}
		packs = append(packs, map[string]any{
			"id": e.ID, "version": e.Version, "format": e.Format, "enabled": e.Enabled,
			"fingerprint": e.Fingerprint, "children": children, "can_rollback": e.CanRollback,
		})
	}
	likes := make([]string, 0, len(a.library.likes.Tracks))
	for i := range a.library.likes.Tracks {
		likes = append(likes, a.library.likes.Tracks[i].Name)
	}
	playlists := make([]string, 0, len(a.library.lists))
	for i := range a.library.lists {
		playlists = append(playlists, a.library.lists[i].Name)
	}
	return map[string]any{
		"likes":             likes,
		"playlists":         playlists,
		"paired":             s.device.Token != "",
		"pending_bind":       s.pendingBind,
		"library_mismatch":   s.libraryMismatch,
		"revoked":            s.revoked,
		"auto_queued":        s.autoSyncQueued,
		"auto_sync":          a.settings.CloudAutoSync,
		"auto_sync_choice":   a.settings.autoSyncChoice(),
		"last_success":       last,
		"last_error":         s.lastError,
		"pending_ops":        s.pendingOps,
		"summary":            s.summary,
		"busy":               s.busy,
		"extra_sync": map[string]bool{
			"history": a.settings.CloudSyncHistory, "progress": a.settings.CloudSyncProgress,
			"queue": a.settings.CloudSyncQueue, "lyric_offset": a.settings.CloudSyncLyricOffset,
		},
		"packages":        len(s.packageInfos),
		"legacy_packages": s.packagesLegacy,
		"packs":           packs,
		"bridge_installed": a.settings.BridgeComponentVersion,
		"bridge_prev":      a.settings.BridgePrevVersion,
		"bridge_path":      a.settings.BridgePath,
		"bridge_sha256":    a.settings.BridgeSHA256,
		"bridge_status":    bridgeStatusText(a.bridge.status),
		"bridge_detail":    a.bridge.detail,
		"bridge_version":   a.bridge.version,
		"bridge_protocol":  a.bridge.protocol,
		"bridge_managed":   a.bridge.status == bridgeRunningManaged,
	}
}

func (a *app) automationPackagesList() error {
	device := a.privateCloud.device
	if device.Token == "" {
		return errors.New("尚未配对私人云")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	infos, err := device.PackageInfos(ctx)
	if errors.Is(err, cloud.ErrUnsupported) {
		ids, legacyErr := device.Packages(ctx)
		if legacyErr != nil {
			a.noteCloudError(legacyErr)
			return legacyErr
		}
		a.privateCloud.packageInfos = nil
		a.privateCloud.packages = ids
		a.privateCloud.packagesLegacy = true
		a.autoExtra = map[string]any{"legacy": true, "ids": ids}
		return nil
	}
	if err != nil {
		a.noteCloudError(err)
		return err
	}
	a.privateCloud.packageInfos = infos
	a.privateCloud.packages = nil
	a.privateCloud.packagesLegacy = false
	list := make([]map[string]any, 0, len(infos))
	for _, info := range infos {
		sources := make([]map[string]any, 0, len(info.Sources))
		for _, src := range info.Sources {
			sources = append(sources, map[string]any{
				"id": src.ID, "name": src.Name, "origin": src.Origin,
				"permissions": src.Permissions, "codecs": src.Codecs,
			})
		}
		list = append(list, map[string]any{
			"id": info.ID, "format": info.Format, "version": info.Version, "min_client": info.MinClient,
			"size": info.Size, "sha256": info.SHA256, "fingerprint": info.Fingerprint, "sources": sources,
		})
	}
	a.autoExtra = map[string]any{"legacy": false, "packages": list}
	return nil
}

func (a *app) automationPackageInstall(req automationRequest) error {
	id, _ := req.Args["id"].(string)
	if id == "" {
		return errors.New("package_install requires args.id")
	}
	device := a.privateCloud.device
	if device.Token == "" {
		return errors.New("尚未配对私人云")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := device.Package(ctx, id)
	if err != nil {
		a.noteCloudError(err)
		return err
	}
	if msg := a.sources.packProblem(p); msg != "" {
		return errors.New(msg)
	}
	// Same confirmation path as the install dialog: the verified preview's
	// own fingerprint is the one the listener confirmed.
	a.confirmPack(p)
	a.autoExtra = map[string]any{"requested": id, "version": p.Version, "fingerprint": p.Fingerprint, "format": p.Format}
	return nil
}

func (a *app) automationBridgeList() error {
	pub, err := bridgeTrustedPublicKey()
	if err != nil {
		return err
	}
	device := a.privateCloud.device
	if device.Token == "" {
		return errors.New("尚未配对私人云")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raws, err := device.BridgeManifests(ctx)
	a.noteCloudError(err)
	if errors.Is(err, cloud.ErrUnsupported) {
		return errors.New("服务器版本过旧，不支持可信组件分发")
	}
	if err != nil {
		return err
	}
	items, rejected := verifyBridgeManifests(raws, pub)
	a.bridge.comp.items = items
	a.bridge.comp.rejected = rejected
	a.bridge.comp.message = ""
	list := make([]map[string]any, 0, len(items))
	for _, it := range items {
		p := it.preview
		kind, kerr := a.bridgeInstallKind(p)
		entry := map[string]any{
			"component": p.Component, "version": p.Version, "os": p.OS, "arch": p.Arch,
			"protocol": p.Protocol, "size": p.Size, "sha256": p.SHA256, "fingerprint": p.Fingerprint,
			"notes": p.Notes, "compatible": it.reason == "", "reason": it.reason,
		}
		if kerr != nil {
			entry["install"] = ""
			entry["install_error"] = kerr.Error()
		} else {
			entry["install"] = kind
		}
		list = append(list, entry)
	}
	a.autoExtra = map[string]any{"rejected": rejected, "items": list, "trusted_fingerprint": bridgecomponent.FingerprintOf(pub)}
	return nil
}

func (a *app) automationBridgeInstall(req automationRequest) error {
	sha, _ := req.Args["sha256"].(string)
	if len(sha) != 64 {
		return errors.New("bridge_install requires args.sha256")
	}
	pub, err := bridgeTrustedPublicKey()
	if err != nil {
		return err
	}
	var target *bridgecomponent.Preview
	for i := range a.bridge.comp.items {
		if a.bridge.comp.items[i].preview.SHA256 == sha {
			target = &a.bridge.comp.items[i].preview
			break
		}
	}
	if target == nil {
		return errors.New("组件不在已验签的列表中，请先 bridge_list")
	}
	verified, err := bridgecomponent.VerifyTrusted(target.Raw(), pub)
	if err != nil {
		return err
	}
	if err := bridgecomponent.Compatible(verified.Manifest, runtime.GOOS, runtime.GOARCH); err != nil {
		return err
	}
	if _, err := a.bridgeInstallKind(verified); err != nil {
		return err
	}
	if a.privateCloud.device.Token == "" {
		return errors.New("尚未配对私人云")
	}
	dir, err := a.cloudDataDir()
	if err != nil {
		return errors.New("无法定位用户数据目录")
	}
	components := filepath.Join(dir, "bridge", "components")
	finalPath := filepath.Join(components, bridgeComponentFileName(verified))
	ctx, cancel := context.WithTimeout(context.Background(), bridgeDownloadTimeout)
	defer cancel()
	tmp, err := a.downloadBridgeComponent(ctx, a.privateCloud.device, verified, components)
	if err != nil {
		a.noteCloudError(err)
		return err
	}
	if err := a.installBridgeComponent(verified, tmp, finalPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	a.say("bridge", "已安装桥接组件 "+verified.Version+"，请点击「启动…」核对完整指纹后启动")
	a.autoExtra = map[string]any{"installed": verified.Version, "path": finalPath, "sha256": verified.SHA256}
	return nil
}
