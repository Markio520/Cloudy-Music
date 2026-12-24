package app

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// bridgeTrustedKey is the Ed25519 publisher public key (base64) pinned at
// build time with
// -ldflags "-X github.com/Markio520/Cloudy-Music/internal/app.bridgeTrustedKey=<base64>".
// Empty means this build trusts no publisher and refuses every component.
var bridgeTrustedKey = ""

// bridgeDownloadTimeout bounds one component download, of up to 64 MiB: as
// long as the server goes on sending it. The listener can cancel it.
var bridgeDownloadTimeout = 2 * time.Minute

// bridgeComponentItem is one verified manifest and, when non-empty, the reason
// this build cannot install it (platform, protocol or minimum client).
type bridgeComponentItem struct {
	preview bridgecomponent.Preview
	reason  string
}

type bridgeComponentState struct {
	items       []bridgeComponentItem
	rejected    int
	listing     bool
	downloading bool
	confirm     bool
	target      bridgecomponent.Preview
	message     string
	lastListErr string
	cancel      context.CancelFunc
	gen         int
}

// bridgeTrustedPublicKey returns the pinned publisher key or explains why this
// build cannot trust any bridge component.
func bridgeTrustedPublicKey() (ed25519.PublicKey, error) {
	if strings.TrimSpace(bridgeTrustedKey) == "" {
		return nil, errors.New("此构建未内置组件发布者公钥，无法验证组件")
	}
	pub, err := bridgecomponent.KeyFromBase64(bridgeTrustedKey)
	if err != nil {
		return nil, err
	}
	return pub, nil
}

func bridgeComponentReason(m bridgecomponent.Manifest) string {
	if err := bridgecomponent.Compatible(m, runtime.GOOS, runtime.GOARCH); err != nil {
		return err.Error()
	}
	return ""
}

// verifyBridgeManifests keeps only manifests signed by the pinned publisher
// key and counts the untrusted or damaged ones it rejected. Newest first.
func verifyBridgeManifests(raws [][]byte, pub ed25519.PublicKey) ([]bridgeComponentItem, int) {
	items := make([]bridgeComponentItem, 0, len(raws))
	rejected := 0
	for _, raw := range raws {
		p, err := bridgecomponent.VerifyTrusted(raw, pub)
		if err != nil {
			rejected++
			continue
		}
		items = append(items, bridgeComponentItem{preview: p, reason: bridgeComponentReason(p.Manifest)})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if c := bridgecomponent.CompareVersion(items[i].preview.Version, items[j].preview.Version); c != 0 {
			return c > 0
		}
		return items[i].preview.SHA256 < items[j].preview.SHA256
	})
	return items, rejected
}

func shortHash(s string) string {
	if len(s) > 16 {
		return s[:16] + "…"
	}
	return s
}

func bridgeComponentFileName(p bridgecomponent.Preview) string {
	name := fmt.Sprintf("%s-%s-%s-%s", p.Component, p.Version, p.OS, p.Arch)
	if p.OS == "windows" {
		name += ".exe"
	}
	return name
}

// listBridgeComponents asks the paired private cloud for signed component
// manifests and keeps only those signed by the build's pinned key.
func (a *app) listBridgeComponents() {
	comp := &a.bridge.comp
	if comp.listing || comp.downloading {
		return
	}
	if a.privateCloud.device.Token == "" {
		comp.message = "请先配对私人云，再获取可信桥接组件列表"
		return
	}
	pub, err := bridgeTrustedPublicKey()
	if err != nil {
		comp.items = nil
		comp.rejected = 0
		comp.lastListErr = err.Error()
		comp.message = err.Error()
		return
	}
	device, cloudGen := a.privateCloud.device, a.privateCloud.gen
	comp.listing = true
	comp.lastListErr = ""
	comp.message = ""
	comp.gen++
	gen := comp.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		raws, err := device.BridgeManifests(ctx)
		var items []bridgeComponentItem
		rejected := 0
		if err == nil {
			items, rejected = verifyBridgeManifests(raws, pub)
		}
		a.postBridge(func() {
			if gen != a.bridge.comp.gen {
				return
			}
			comp.listing = false
			if !a.privateCloud.owns(device, cloudGen) {
				return
			}
			if err != nil {
				a.noteCloudError(err)
				comp.items = nil
				comp.rejected = 0
				if errors.Is(err, cloud.ErrUnsupported) {
					comp.lastListErr = "服务器版本过旧，不支持可信组件分发"
				} else {
					comp.lastListErr = "获取组件列表失败：" + friendlyCloudError(err)
				}
				comp.message = comp.lastListErr
				return
			}
			comp.items = items
			comp.rejected = rejected
			comp.lastListErr = ""
			if len(items) == 0 && rejected == 0 {
				comp.message = "服务器没有提供可信桥接组件"
			} else {
				comp.message = ""
			}
		})
	}()
}

// bridgeInstallKind reports whether installing p is 安装, 更新 or 重新安装.
// Downgrades and a same version with another digest are refused.
func (a *app) bridgeInstallKind(p bridgecomponent.Preview) (string, error) {
	if p.Component == "" || p.Version == "" || p.SHA256 == "" {
		return "", errors.New("组件清单无效")
	}
	s := &a.settings
	installed := strings.TrimSpace(s.BridgeComponentVersion)
	if installed == "" || s.BridgePath == "" {
		return "安装", nil
	}
	switch cmp := bridgecomponent.CompareVersion(p.Version, installed); {
	case cmp < 0:
		return "", fmt.Errorf("已安装更高版本 %s，不允许降级到 %s", installed, p.Version)
	case cmp == 0:
		if s.BridgeSHA256 != p.SHA256 {
			return "", fmt.Errorf("版本 %s 已安装但摘要不同，已拒绝替换", installed)
		}
		return "重新安装", nil
	default:
		return "更新", nil
	}
}

// requestBridgeComponentInstall opens the explicit confirmation dialog. Only
// confirmBridgeComponentInstall downloads anything.
func (a *app) requestBridgeComponentInstall(p bridgecomponent.Preview) {
	comp := &a.bridge.comp
	comp.confirm = false
	if comp.downloading {
		return
	}
	pub, err := bridgeTrustedPublicKey()
	if err != nil {
		comp.message = err.Error()
		return
	}
	verified, err := bridgecomponent.VerifyTrusted(p.Raw(), pub)
	if err != nil {
		comp.message = "组件清单校验失败：" + err.Error()
		return
	}
	if err := bridgecomponent.Compatible(verified.Manifest, runtime.GOOS, runtime.GOARCH); err != nil {
		comp.message = err.Error()
		return
	}
	if _, err := a.bridgeInstallKind(verified); err != nil {
		comp.message = err.Error()
		return
	}
	comp.target = verified
	comp.confirm = true
	comp.message = ""
}

// confirmBridgeComponentInstall downloads the confirmed component off the UI
// thread and only swaps settings after size, SHA-256 and write all succeed.
func (a *app) confirmBridgeComponentInstall() {
	comp := &a.bridge.comp
	comp.confirm = false
	if comp.downloading {
		return
	}
	p := comp.target
	pub, err := bridgeTrustedPublicKey()
	if err != nil {
		comp.message = err.Error()
		return
	}
	verified, err := bridgecomponent.VerifyTrusted(p.Raw(), pub)
	if err != nil {
		comp.message = "组件清单校验失败：" + err.Error()
		return
	}
	if err := bridgecomponent.Compatible(verified.Manifest, runtime.GOOS, runtime.GOARCH); err != nil {
		comp.message = err.Error()
		return
	}
	if _, err := a.bridgeInstallKind(verified); err != nil {
		comp.message = err.Error()
		return
	}
	if a.privateCloud.device.Token == "" {
		comp.message = "请先配对私人云"
		return
	}
	dir, err := a.cloudDataDir()
	if err != nil {
		comp.message = "无法定位用户数据目录"
		return
	}
	components := filepath.Join(dir, "bridge", "components")
	finalPath := filepath.Join(components, bridgeComponentFileName(verified))
	device, cloudGen := a.privateCloud.device, a.privateCloud.gen
	comp.downloading = true
	comp.message = ""
	comp.gen++
	gen := comp.gen
	ctx, cancel := context.WithTimeout(context.Background(), bridgeDownloadTimeout)
	comp.cancel = cancel
	go func() {
		defer cancel()
		tmp, err := a.downloadBridgeComponent(ctx, device, verified, components)
		a.postBridge(func() {
			current := gen == comp.gen
			if current {
				comp.downloading = false
				comp.cancel = nil
			}
			if !current || !a.privateCloud.owns(device, cloudGen) {
				if tmp != "" {
					_ = os.Remove(tmp)
				}
				return
			}
			if err != nil {
				a.noteCloudError(err)
				comp.message = "组件安装失败：" + friendlyCloudError(err)
				a.say("bridge", comp.message)
				return
			}
			if err := a.installBridgeComponent(verified, tmp, finalPath); err != nil {
				_ = os.Remove(tmp)
				comp.message = "组件安装失败：" + friendlyCloudError(err)
				a.say("bridge", comp.message)
				return
			}
			comp.message = ""
			a.say("bridge", "已安装桥接组件 "+verified.Version+"，请点击「启动…」核对完整指纹后启动")
		})
	}()
}

// downloadBridgeComponent fetches, verifies and stages the executable in a
// temporary file inside dir. It never touches the installed version.
func (a *app) downloadBridgeComponent(ctx context.Context, device cloud.Device, p bridgecomponent.Preview, dir string) (string, error) {
	data, err := device.BridgeBinary(ctx, p.SHA256)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", errors.New("下载超时")
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", errors.New("已取消下载")
		}
		return "", err
	}
	if int64(len(data)) != p.Size {
		return "", errors.New("下载的组件大小与清单不一致")
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != p.SHA256 {
		return "", errors.New("下载的组件摘要与清单不一致")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", errors.New("无法创建组件目录")
	}
	f, err := os.CreateTemp(dir, ".download-*.tmp")
	if err != nil {
		return "", errors.New("无法写入组件目录")
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", errors.New("写入组件文件失败")
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", errors.New("写入组件文件失败")
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", errors.New("写入组件文件失败")
	}
	_ = os.Chmod(tmp, 0700)
	return tmp, nil
}

// installBridgeComponent swaps the verified component in on the UI thread:
// stops the managed process started by this app, renames the staged file into
// place, keeps the current version as previous and never starts anything.
func (a *app) installBridgeComponent(p bridgecomponent.Preview, tmp, finalPath string) error {
	s := &a.settings
	if _, err := a.bridgeInstallKind(p); err != nil {
		return err
	}
	a.stopManagedBridge()
	if err := os.Rename(tmp, finalPath); err != nil {
		return errors.New("写入组件文件失败，请检查文件占用与目录权限")
	}
	if cur := strings.TrimSpace(s.BridgePath); cur != "" && (cur != finalPath || s.BridgeSHA256 != p.SHA256 || s.BridgeComponentVersion != p.Version) {
		s.BridgePrevPath, s.BridgePrevVersion, s.BridgePrevSHA256 = s.BridgePath, s.BridgeComponentVersion, s.BridgeSHA256
	}
	a.bridge.pendingPath, a.bridge.pendingSHA, a.bridge.confirm = "", "", false
	s.BridgePath = finalPath
	s.BridgeSHA256 = p.SHA256
	s.BridgeComponentVersion = p.Version
	s.BridgeAutoStart = false
	_ = s.save()
	return nil
}

// rollbackBridgeComponent swaps the installed component with the previous one
// after checking the previous file still matches its confirmed digest.
func (a *app) rollbackBridgeComponent() {
	comp := &a.bridge.comp
	s := &a.settings
	if s.BridgePrevPath == "" {
		comp.message = "没有可回滚的上一版本组件"
		return
	}
	if s.BridgePrevSHA256 == "" {
		comp.message = "上一版本组件缺少已确认指纹，无法回滚"
		return
	}
	sum, err := verifyBridgeBinary(s.BridgePrevPath)
	if err != nil || sum != s.BridgePrevSHA256 {
		comp.message = "上一版本组件文件缺失或指纹不符，已拒绝回滚"
		return
	}
	a.stopManagedBridge()
	a.bridge.pendingPath, a.bridge.pendingSHA, a.bridge.confirm = "", "", false
	curPath, curVer, curSHA := s.BridgePath, s.BridgeComponentVersion, s.BridgeSHA256
	s.BridgePath, s.BridgeComponentVersion, s.BridgeSHA256 = s.BridgePrevPath, s.BridgePrevVersion, s.BridgePrevSHA256
	if curPath != "" && curPath != s.BridgePath {
		s.BridgePrevPath, s.BridgePrevVersion, s.BridgePrevSHA256 = curPath, curVer, curSHA
	} else {
		s.BridgePrevPath, s.BridgePrevVersion, s.BridgePrevSHA256 = "", "", ""
	}
	s.BridgeAutoStart = false
	_ = s.save()
	comp.message = ""
	a.say("bridge", "已回滚桥接组件到上一版本，请重新点击「启动…」核对指纹")
}

// disableBridgeComponent forgets the installed component without deleting
// files; a managed process started by this app must be stopped first.
func (a *app) disableBridgeComponent() {
	comp := &a.bridge.comp
	s := &a.settings
	if a.bridge.status == bridgeRunningManaged || a.hasManagedBridge() {
		comp.message = "请先停止正在运行的桥接组件"
		return
	}
	a.stopManagedBridge()
	a.bridge.pendingPath, a.bridge.pendingSHA, a.bridge.confirm = "", "", false
	s.BridgePath, s.BridgeSHA256, s.BridgeComponentVersion = "", "", ""
	s.BridgePrevPath, s.BridgePrevVersion, s.BridgePrevSHA256 = "", "", ""
	s.BridgeAutoStart = false
	_ = s.save()
	comp.message = "已停用桥接组件"
}

// bridgeComponentRows is the trusted component distribution group of the
// settings: signed manifests from the paired private cloud, verified here
// against the build's pinned publisher key.
func (a *app) bridgeComponentInnerRows(k *settingsKit) {
	comp := &a.bridge.comp
	pub, err := bridgeTrustedPublicKey()
	if err != nil || !a.privateCloud.canUpload() {
		return
	}
	k.block("发布者公钥 SHA-256", func() {
		c := k.context()
		ui.Column(c).Padding(10, 16).Gap(7).Children(func() {
			ui.Text(c, "发布者公钥 · SHA-256").FontSize(12.5).TextColor(k.ink.muted)
			fingerprintBlock(c, k.ink, bridgecomponent.FingerprintOf(pub))
		})
	})
	k.row("组件列表", "只接受由内置公钥签发、且与本机平台、架构和协议兼容的组件；安装后不会自动运行", func() {
		if k.button("bridge-list", "获取组件列表", nil, comp.listing || comp.downloading, false).Clicked() {
			a.listBridgeComponents()
		}
	})
	if comp.listing {
		k.stateRow("组件列表", "正在获取并校验…", func() {})
	}
	if comp.downloading {
		k.stateRow("组件下载", "正在下载并校验…", func() {
			if k.button("bridge-download-cancel", "取消", nil, comp.cancel == nil, false).Clicked() {
				if comp.cancel != nil {
					comp.cancel()
					comp.cancel = nil
				}
				comp.gen++
				comp.downloading = false
				comp.message = "已取消下载"
			}
		})
	}
	if comp.rejected > 0 {
		k.rowOf(settingRow{label: "已拒绝清单", desc: fmt.Sprintf("已拒绝 %d 个未受信或损坏的清单", comp.rejected), warn: true, keep: true}, func() {})
	}
	if comp.message != "" {
		k.rowOf(settingRow{label: "组件提示", desc: comp.message, warn: true, keep: true}, func() {})
	}
	for _, item := range comp.items {
		p := item.preview
		label := fmt.Sprintf("%s %s · %s/%s · %s", p.Component, p.Version, p.OS, p.Arch, p.Protocol)
		desc := fmt.Sprintf("%s · SHA-256 %s", sizeText(p.Size), shortHash(p.SHA256))
		if p.Notes != "" {
			desc += " · " + p.Notes
		}
		if item.reason != "" {
			k.rowOf(settingRow{label: label, desc: desc + " · " + item.reason + "，不可安装", warn: true, keep: true}, func() {})
			continue
		}
		kind, err := a.bridgeInstallKind(p)
		if err != nil {
			k.rowOf(settingRow{label: label, desc: desc + " · " + err.Error(), warn: true, keep: true}, func() {})
			continue
		}
		state := "可安装"
		switch kind {
		case "更新":
			state = "可更新"
		case "重新安装":
			state = "已安装"
		}
		item := item
		k.row(label, desc+" · "+state, func() {
			if k.button("bridge-install-"+p.Version+"-"+p.SHA256[:8], kind+"…", nil, comp.downloading, false).Clicked() {
				a.requestBridgeComponentInstall(item.preview)
			}
		})
	}
}
func (a *app) bridgeLocalMaintenance(k *settingsKit) {
	s, comp := &a.settings, &a.bridge.comp
	if s.BridgeComponentVersion != "" && s.BridgePrevPath != "" {
		prev := "上一版本"
		if s.BridgePrevVersion != "" {
			prev = "上一版本 " + s.BridgePrevVersion
		}
		prev += " · SHA-256 " + shortHash(s.BridgePrevSHA256)
		k.row("回滚桥接组件", prev+"；仅当上一版本文件仍存在且指纹一致时可回滚", func() {
			k.confirmSafe("bridge-rollback", "回滚到上一版", a.bridge.starting || comp.downloading, func() {
				a.rollbackBridgeComponent()
			})
		})
	}
	if s.BridgeComponentVersion != "" && s.BridgePath != "" {
		k.row("停用桥接组件", "清除当前组件路径与授权摘要并停止托管实例；不删除已下载的文件", func() {
			k.confirm("bridge-disable", "停用组件", a.bridge.status == bridgeRunningManaged || a.bridge.starting, func() {
				a.disableBridgeComponent()
			})
		})
	}
}

// bridgeInstallDialog confirms one verified component before download.
func (a *app) bridgeInstallDialog(c *ui.Context) {
	comp := &a.bridge.comp
	if !a.settingsView.open {
		comp.confirm = false
	}
	a.dialog(c, "bridge-install", 0.3, &comp.confirm, func(panel ui.Element) {
		p := comp.target
		ink := a.inkOn(false)
		kind := "安装"
		if k, err := a.bridgeInstallKind(p); err == nil {
			kind = k
		}
		title := kind + "桥接组件"
		w, _ := c.Size()
		panel.Width(min(540, w-40)).TextColor(ink.text).Label(title)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, title+"？", "组件由内置公钥对应的发布者签名；确认后只下载并校验，不会自动运行。", func() { comp.confirm = false })
			dialogBody(c).Padding(4, 28).Gap(6).Children(func() {
				ui.Text(c, "组件："+p.Component).FontSize(12.5).LineHeight(1.4)
				ui.Text(c, "版本："+p.Version+" · 平台："+p.OS+"/"+p.Arch+" · 协议："+p.Protocol).FontSize(12.5).LineHeight(1.4)
				ui.Text(c, "大小："+sizeText(p.Size)+fmt.Sprintf("（%d 字节）", p.Size)).FontSize(12.5).TextColor(ink.muted)
				ui.Text(c, "完整 SHA-256：").FontSize(12).TextColor(ink.muted)
				fingerprintBlock(c, ink, p.SHA256)
				ui.Text(c, "签名者指纹：").FontSize(12).TextColor(ink.muted)
				fingerprintBlock(c, ink, p.Fingerprint)
				if p.Notes != "" {
					ui.Text(c, "说明："+p.Notes).FontSize(12.5).LineHeight(1.4)
				}
				ui.Text(c, "安装后不会自动启动；需在设置中点击「启动…」核对完整指纹并确认。").FontSize(12.5).TextColor(ink.muted)
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					comp.confirm = false
				}
				if primaryButton(c.Key("confirm"), "确认下载并安装", nil, a.pal, comp.downloading).Clicked() {
					a.confirmBridgeComponentInstall()
				}
			})
		})
	})
}
