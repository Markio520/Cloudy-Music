package serverui

import (
	"errors"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/serverbundle"
	"github.com/egoist/mygo/ui"
)

func verifyDeployment(dir string) error { return serverbundle.Verify(dir) }

// Remote configuration is checked locally. Do not contact a user-entered
// address, forward a token or silently expose a listener.
func remoteBase(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#%\\ \t\r\n") || strings.HasSuffix(u.Host, ":") || u.Path != "" && u.Path != "/" {
		return "", errors.New("请填写 HTTPS 根地址，不包含账号、路径、参数或邀请链接")
	}
	if port := u.Port(); port != "" {
		if n, e := strconv.ParseUint(port, 10, 16); e != nil || n == 0 {
			return "", errors.New("外部端口应为 1 到 65535")
		}
	}
	host := u.Hostname()
	if ip, e := netip.ParseAddr(host); e == nil {
		if !ip.IsGlobalUnicast() || ip.IsLoopback() {
			return "", errors.New("此地址无法供其他设备连接。本机使用请留空")
		}
	} else {
		if len(host) > 253 || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") || strings.Trim(host, "0123456789.") == "" {
			return "", errors.New("请填写其他设备可访问的域名")
		}
		for _, label := range strings.Split(host, ".") {
			if len(label) == 0 || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") || strings.IndexFunc(label, func(r rune) bool {
				return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-')
			}) >= 0 {
				return "", errors.New("域名格式无效，国际化域名请使用 Punycode")
			}
		}
	}
	return "https://" + u.Host, nil
}

func (w *window) deployment(k *kit) {
	port := w.effectivePort()
	k.group("访问入口", func() {
		local := "http://127.0.0.1:" + port
		k.stateRow("本机同步地址", local, func() {
			if k.action("copy-local-addr", "复制", iconCopy, false, false).Clicked() {
				w.copyWithNotice(local, "已复制本机同步地址")
			}
		})
		trimmedBase := strings.TrimSpace(w.Base)
		base, action := trimmedBase, "修改"
		if base == "" {
			base, action = "未配置", "配置"
		}
		w.lanRows(k)
		k.stateRow("外部 HTTPS 地址", base, func() {
			if trimmedBase != "" && k.action("copy-remote-addr", "复制", iconCopy, w.busy, false).Clicked() {
				w.copyWithNotice(trimmedBase, "已复制外部同步地址")
			}
			if k.action("edit-remote", action, nil, w.busy || w.editingBase, false).Clicked() {
				w.editingBase = true
				w.baseDraft = trimmedBase
				w.editingProxies = false
				w.proxiesDraft = ""
				w.confirm = ""
			}
		})
		if w.editingBase {
			k.row("服务器根地址", "仅在跨网络访问时填写", func() {
				k.input("remote-base", "服务器根地址", "https://music.example.com", &w.baseDraft, 230, false)
			})
			base, err := remoteBase(strings.TrimSpace(w.baseDraft))
			help := "下次启动服务时生效。"
			if w.online {
				help = "保存会暂时中断同步并关闭本次网页管理。"
			}
			if err != nil {
				help = err.Error()
			}
			k.detailRow("确认修改", help, func() {
				if w.confirm != "restart-base" && k.action("cancel-base", "取消", nil, w.busy, false).Clicked() {
					w.editingBase = false
					w.baseDraft = ""
					w.confirm = ""
					return
				}
				if w.online {
					k.confirm("restart-base", "保存并重启", w.busy || err != nil || w.settingsConflict(), func() { cfg := w.settings; cfg.Base = base; w.restartWith(cfg) })
				} else if k.primaryAction("apply-base", "应用", nil, w.busy || err != nil || w.settingsConflict()).Clicked() {
					if w.saved != (settingsVersion{}) {
						cfg := w.disk.cfg
						cfg.Base = base
						w.applyBase(cfg)
						return
					}
					// Nothing is on disk before the first start.
					w.Base = base
					w.editingBase = false
					w.baseDraft = ""
					w.diag.remote = ""
					w.diag.remoteErr = false
					w.setNotice("已应用，首次启动服务时保存")
				}
			})
		}
		trimmedProxies := strings.TrimSpace(w.TrustedProxies)
		proxiesLabel, proxiesAction := trimmedProxies, "修改"
		if proxiesLabel == "" {
			proxiesLabel, proxiesAction = "未配置", "配置"
		}
		k.stateRow("可信代理", proxiesLabel, func() {
			if k.action("edit-proxies", proxiesAction, nil, w.busy || w.editingProxies, false).Clicked() {
				w.editingProxies = true
				w.proxiesDraft = trimmedProxies
				w.editingBase = false
				w.baseDraft = ""
				w.confirm = ""
			}
		})
		if w.editingProxies {
			k.row("代理来源地址", "仅填写本机反向代理 IP 或 CIDR（如 127.0.0.1），多个用逗号分隔，留空关闭", func() {
				k.input("trusted-proxies", "可信代理", "127.0.0.1/32, ::1/128", &w.proxiesDraft, 230, false)
			})
			cleanProxies := strings.TrimSpace(w.proxiesDraft)
			err := cloud.ValidateTrustedProxies(cleanProxies)
			help := "下次启动服务时生效。仅在前端有反向代理时填写，用于按真实来访地址限流。"
			if w.online {
				help = "保存会暂时中断同步并关闭本次网页管理。"
			}
			if err != nil {
				help = err.Error()
			}
			k.detailRow("确认修改", help, func() {
				if w.confirm != "restart-proxies" && k.action("cancel-proxies", "取消", nil, w.busy, false).Clicked() {
					w.editingProxies = false
					w.proxiesDraft = ""
					w.confirm = ""
					return
				}
				if w.online {
					k.confirm("restart-proxies", "保存并重启", w.busy || err != nil || w.settingsConflict(), func() {
						cfg := w.settings
						cfg.TrustedProxies = cleanProxies
						w.restartWith(cfg)
					})
				} else if k.primaryAction("apply-proxies", "应用", nil, w.busy || err != nil || w.settingsConflict()).Clicked() {
					if w.saved != (settingsVersion{}) {
						cfg := w.disk.cfg
						cfg.TrustedProxies = cleanProxies
						w.applyTrustedProxies(cfg)
						return
					}
					w.TrustedProxies = cleanProxies
					w.editingProxies = false
					w.proxiesDraft = ""
					w.setNotice("已应用，首次启动服务时保存")
				}
			})
		}
	})
	w.remoteCheck(k)

	k.group("离线部署 Cloudy Server", func() {
		k.row("安装包完整性", "仅校验文件，请另行确认安装包来源可信", func() {
			if k.action("verifyDeployment", "校验部署文件", nil, w.busy, false).Clicked() {
				w.do("五个文件均与随包 SHA-256 清单一致", func() error { return verifyDeployment(filepath.Dir(w.exe)) })
			}
		})
	})

	k.group("反向代理", func() {
		k.disclosure("proxy", "配置模板", &w.proxyOpen, func() {
			k.row("代理程序", "仅转发同步端口 127.0.0.1:"+port, func() {
				k.pick("proxy-kind", "反向代理模板", &w.proxyTab, false, "Caddy", "Nginx")
				if k.action("copy-proxy", "复制配置", iconCopy, false, false).Clicked() {
					w.copyWithNotice(w.proxyTemplate(), "已复制反向代理配置模板")
				}
			})
			ui.Box(k.ctx()).Padding(0, 12, 12, 12).Children(func() {
				k.codeBlock("proxy-template", w.proxyTemplate())
			})
			ui.Text(k.ctx(), "此代理只转发同步端口。本窗口启动的网页管理仅监听本机 19764；需公网访问时按部署文档用命令行启动，建议开启二次验证并使用强密码。").
				FontSize(13).TextColor(k.p.text).Margin(0, 16, 14, 16)
		})
		k.disclosure("guide", "使用与升级说明", &w.guideOpen, func() {
			k.detailRow("本机使用", "在概览选择数据目录，外部地址留空。关闭窗口后服务继续运行。", nil)
			k.detailRow("跨设备访问", "同一网络开启局域网访问后扫码；跨网络配置 HTTPS 反向代理并填写外部地址。", nil)
			k.detailRow("邀请与配对", "自己的设备用设备邀请，其他成员用注册邀请。凭证限 5 分钟内使用一次。", nil)
			k.detailRow("备份与升级", "备份并验证后停止服务，另存数据目录。备份含账号验证数据，请限制访问。", nil)
		})
	})
}

// applyBase saves the address alone; other drafts in the window stay drafts.
func (w *window) applyBase(cfg settings) {
	save := w.saveSettingsTask(cfg, "外部地址已保存，下次启动服务时生效")
	w.perform(func() (func(), error) {
		apply, err := save()
		if err != nil {
			return nil, err
		}
		return func() {
			apply()
			w.Base = cfg.Base
			w.editingBase, w.baseDraft = false, ""
			w.diag.remote, w.diag.remoteErr = "", false
		}, nil
	})
}

// applyTrustedProxies saves TrustedProxies alone; other drafts in the window stay drafts.
func (w *window) applyTrustedProxies(cfg settings) {
	save := w.saveSettingsTask(cfg, "可信代理已保存，下次启动服务时生效")
	w.perform(func() (func(), error) {
		apply, err := save()
		if err != nil {
			return nil, err
		}
		return func() {
			apply()
			w.TrustedProxies = cfg.TrustedProxies
			w.editingProxies, w.proxiesDraft = false, ""
		}, nil
	})
}

func (w *window) proxyTemplate() string {
	port := w.effectivePort()
	if w.proxyTab == 1 {
		return reverseProxyNginx(port, w.Base)
	}
	return reverseProxyCaddy(port, w.Base)
}
