package app

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func (a *app) settingsSourcesPage(k *settingsKit) {
	s := &a.sources
	if s.invalid || s.loading {
		k.group("音源配置", func() {
			if s.loading {
				k.stateRow("配置文件", "正在读取…", func() {})
				return
			}
			k.rowOf(settingRow{label: "无法读取配置文件", desc: "请检查 custom-sources.json 的格式和权限，原文件已保留", warn: true}, func() {
				if k.button("source-dir", "打开文件夹", nil, s.path == "", false).Clicked() {
					mygo.Shell.OpenPath(filepath.Dir(s.path))
				}
			})
			k.row("重新载入", "从磁盘重新读取音源列表", func() {
				if k.button("source-reload", "重新读取", nil, s.path == "", false).Clicked() {
					a.reloadSources()
				}
			})
		})
		return
	}

	cfg := s.copyConfig()
	enabled := 0
	for _, source := range cfg.Sources {
		if source.Enabled {
			enabled++
		}
	}
	// Source settings live in their own document. Use a private copy until
	// the write succeeds instead of asking changed() to save settings.json.
	toggle := func(key, name, tip string, value *bool, disabled bool) {
		k.row(name, tip, func() {
			if settingSwitch(k.context().Key(key), value).Label(name + "开关").Disabled(disabled || s.saving).Changed() {
				a.saveSources(cfg)
			}
		})
	}

	k.group("我的音源", func() {
		k.rowOf(settingRow{
			label:    "添加音源",
			desc:     "可直接拖入音源文件",
			keywords: "导入音源、导入音源包、订阅音源包、连接私人曲库、脚本、手动接口或 JSON 链接、订阅链接、连接音乐服务器、手动添加接口",
		}, func() {
			if k.button("sources-add-menu", "添加", iconPlus, s.saving, false).Clicked() {
				a.openImportChoice()
			}
		})
		a.packListRows(k)
		for i, source := range cfg.Sources {
			a.sourceRow(k, i, source)
		}
		if len(cfg.Sources) > 0 {
			status := ""
			if !cfg.Enabled {
				status = "已全部暂停"
			}
			if s.saving {
				status = "正在保存…"
			}
			label := "检测已启用的音源"
			if s.cancel != nil && !s.open {
				label = "测试中…"
			}
			k.stateRow("连接检测", status, func() {
				if !cfg.Enabled {
					if k.button("resume-sources", "恢复启用", nil, s.saving, false).Clicked() {
						cfg.Enabled = true
						a.saveSources(cfg)
					}
					return
				}
				if k.button("sources-check", label, nil, enabled == 0 || s.saving || s.cancel != nil, false).Clicked() {
					s.check(-1)
				}
			})
		}
	})

	// Simplified quality & failover: 3 common rows only.
	k.group("音质与切换", func() {
		strategy := 1 // 无损优先
		if cfg.StrictLossless || cfg.MinKbps == 0 {
			strategy = 0 // 仅无损
		} else if cfg.PreferLossy {
			strategy = 2 // 流畅优先
		}
		k.infoRow("音质偏好", "仅无损：仅接受经检查的 FLAC 和 WAV；流畅优先会先尝试有损音频", func() {
			if k.pick("source-quality", "音质偏好", &strategy, "仅无损", "无损优先", "流畅优先") {
				switch strategy {
				case 0:
					cfg.StrictLossless = true
					cfg.PreferLossy = false
					if cfg.MinKbps == 0 {
						cfg.MinKbps = 1
					}
				case 1:
					cfg.StrictLossless = false
					cfg.PreferLossy = false
					if cfg.MinKbps == 0 {
						cfg.MinKbps = 1
					}
				case 2:
					cfg.StrictLossless = false
					cfg.PreferLossy = true
					if cfg.MinKbps == 0 {
						cfg.MinKbps = 1
					}
				}
				a.saveSources(cfg)
			}
		})
		toggle("source-hires", "优先 Hi-Res", "优先向服务请求高解析度音频", &cfg.PreferHiRes, false)
		k.infoRow("无法播放时自动换源", "原音源连接失败或音质不达标时，按音质偏好尝试匹配的来源，共最多八次。指定来源时不切换", func() {
			on := !cfg.DisableFailover
			if settingSwitch(k.context().Key("source-failover"), &on).Label("无法播放时自动换源开关").Disabled(s.saving).Changed() {
				cfg.DisableFailover = !on
				a.saveSources(cfg)
			}
		})
	})

	// Advanced card: 2 native collapsible k.opens rows.
	k.group("高级", func() {
		k.cloudSection("adv-quality", "高级播放设置", &s.qualityAdvOpen, func() {
			floor := func(key, label string, value *int) {
				k.row(label, "不限时保留兼容性。设定下限后跳过低于该档或无法确定码率的音频", func() {
					rates := []int{1, 64, 128, 192, 256, 320}
					labels := []string{"不限", "64 kbps", "128 kbps", "192 kbps", "256 kbps", "320 kbps"}
					cur := labels[0]
					for i, v := range rates {
						if *value == v {
							cur = labels[i]
						}
					}
					k.choose(key, label, cur, labels, func(i int) { *value = rates[i]; a.saveSources(cfg) })
				})
			}
			floor("source-kbps", "MP3 最低码率", &cfg.MinKbps)
			floor("source-aac", "AAC 最低码率", &cfg.MinAACKbps)
			toggle("source-unknown", "跳过未知码率", "即使未设下限也跳过无法确定码率的有损音频", &cfg.RejectUnknown, false)
			timeout := func(key, label, tip string, v *int, fallback int, seconds []int) {
				k.row(label, tip, func() {
					values := make([]string, len(seconds))
					for i, n := range seconds {
						values[i] = fmt.Sprintf("%d 秒", n)
					}
					ms := *v
					if ms == 0 {
						ms = fallback
					}
					k.choose(key, label, fmt.Sprintf("%g 秒", float64(ms)/1000), values, func(i int) {
						*v = seconds[i] * 1000
						if cfg.TotalTimeoutMS > 0 && cfg.TotalTimeoutMS < cfg.TimeoutMS {
							if v == &cfg.TimeoutMS {
								cfg.TotalTimeoutMS = cfg.TimeoutMS
							} else {
								cfg.TimeoutMS = cfg.TotalTimeoutMS
							}
						}
						a.saveSources(cfg)
					})
				})
			}
			defaults := customsource.DefaultConfig()
			timeout("source-timeout", "单个音源超时", "等待单个音源解析和打开音频的最长时间", &cfg.TimeoutMS, defaults.TimeoutMS, []int{3, 5, 8, 10, 15, 20, 30})
			timeout("sources-timeout", "总等待时间", "尝试所有音源的最长时间，包含每次切换前的等待", &cfg.TotalTimeoutMS, defaults.TotalTimeoutMS, []int{5, 8, 10, 15, 20, 30, 45})
		})
		k.cloudSection("adv-maint", "配置与维护", &s.maintAdvOpen, func() {
			if len(cfg.Sources) > 0 {
				toggle("sources-enabled", "启用单独添加的音源", "控制手动音源、JSON 配置和脚本。音源包单独启停", &cfg.Enabled, false)
				k.row("导出音源", "不导出脚本和音源包，文件可能包含私人访问密钥", func() {
					if k.button("sources-export", "导出 JSON…", nil, s.saving, false).Clicked() {
						a.exportSources()
					}
				})
			}
			toggle("source-log", "记录诊断日志", "记录连接结果，不记录音频链接和请求内容", &cfg.LogEnabled, false)
			k.row("配置目录", s.path, func() {
				if k.button("source-config", "打开目录", nil, s.path == "", false).Clicked() {
					mygo.Shell.OpenPath(filepath.Dir(s.path))
				}
			})
		})
		if a.hasLoopbackBridgeSource() || a.settings.BridgePath != "" || a.bridge.status != bridgeUnknown || len(a.bridge.comp.items) > 0 || k.searching {
			k.cloudSection("bridge", "本机辅助程序", &s.bridgeOpen, func() {
				a.bridgeInnerRows(k)
			})
		}
	})
}

func sourceTip(source customsource.SourceConfig) string {
	host := ""
	if u, err := url.Parse(source.Endpoint); err == nil {
		host = u.Host
	}
	if source.Type == "lx" {
		return strings.TrimSpace(source.Name + "\n脚本 · " + host + "\n可查看脚本权限、测试连接和调整顺序")
	}
	caps := customsource.Describe(source).Capabilities
	var names []string
	for _, item := range []struct {
		cap  customsource.Capability
		name string
	}{{customsource.CapSearch, "搜索"}, {customsource.CapResolve, "解析"}, {customsource.CapCover, "封面"}, {customsource.CapLyrics, "歌词"}, {customsource.CapDownload, "下载"}} {
		if caps&item.cap != 0 {
			names = append(names, item.name)
		}
	}
	return strings.TrimSpace(source.Name + "\n" + host + "\n" + strings.Join(names, " · "))
}

func (a *app) sourceRow(k *settingsKit, i int, source customsource.SourceConfig) {
	s := &a.sources
	state, action := "已启用", "停用"
	if !source.Enabled {
		state, action = "已停用", "启用"
	} else if !s.config.Enabled {
		state = "已暂停 · 总开关关闭"
	}
	if result := s.status[i]; result != "" {
		state = result + " · " + state
	}
	actions := []string{"编辑音源…", "测试连接", action}
	if source.Type == "lx" {
		actions[0] = "查看脚本权限…"
		if c := s.lx.checks[source.Endpoint]; c != nil {
			switch {
			case c.cancel != nil:
				state = "检查中 · " + state
			case c.available:
				state = "有更新 · " + state
			case c.failures > 0:
				state = "检查失败 · " + state
			}
		}
		if source.ScriptURL != "" {
			actions = append(actions, "检查脚本更新…")
			if source.ScriptAuto {
				actions = append(actions, "暂停脚本订阅")
			} else {
				actions = append(actions, "恢复脚本订阅")
			}
		} else {
			actions = append(actions, "从文件更新…")
		}
		if source.PreviousScript != "" {
			actions = append(actions, "回退脚本…")
		}
	}
	fullRunning := s.fullCancel != nil && s.fullTarget == i
	if source.Enabled && s.config.Enabled {
		if fullRunning {
			actions = append(actions, "取消完整解码")
		} else {
			actions = append(actions, "测试完整解码")
		}
	}
	if i > 0 {
		actions = append(actions, "上移")
	}
	if i+1 < len(s.config.Sources) {
		actions = append(actions, "下移")
	}
	actions = append(actions, "删除音源…")
	name := source.Name
	kind := "自定义"
	if source.Type == "lx" {
		kind = "脚本"
	} else if libName := customsource.LibraryName(source.Type); libName != "" {
		kind = libName
	}
	label := fmt.Sprintf("%d. %s · %s", i+1, name, kind)
	tip := sourceTip(source) + "\n点击名称或右键可编辑、测试、排序或删除"
	desc := ""
	if state != "已启用" && state != "已停用" {
		desc = state
	}
	srcMenu := func() [][]menuAction {
		var mainActions []menuAction
		for _, act := range actions {
			act := act
			if act == "删除音源…" {
				continue
			}
			mainActions = append(mainActions, menuAction{
				label: act, icon: sourceActionIcon(act),
				do: func() {
					if s.saving {
						return
					}
					cfg := s.copyConfig()
					switch act {
					case "检查脚本更新…", "从文件更新…":
						a.reviewLXChange(i, false)
						return
					case "回退脚本…":
						a.reviewLXChange(i, true)
						return
					case "暂停脚本订阅", "恢复脚本订阅":
						cfg.Sources[i].ScriptAuto = !source.ScriptAuto
					case "查看脚本权限…":
						s.openPack("lx-details", sourcepack.Preview{})
						s.packs.dialog.lx = lxReview(source)
						return
					case "编辑音源…":
						s.edit(i, false)
						return
					case "测试完整解码":
						a.checkFull(i)
						return
					case "取消完整解码":
						s.cancelFullTest()
						return
					case "测试连接":
						s.check(i)
						return
					case "上移":
						cfg.Sources[i-1], cfg.Sources[i] = cfg.Sources[i], cfg.Sources[i-1]
					case "下移":
						cfg.Sources[i+1], cfg.Sources[i] = cfg.Sources[i], cfg.Sources[i+1]
					default:
						a.setSourceEnabled(i, !source.Enabled)
						return
					}
					a.saveSources(cfg)
				},
			})
		}
		deleteAction := menuAction{
			label: "删除音源…", icon: iconTrash,
			danger: true,
			do: func() {
				if !s.saving {
					s.edit(i, true)
				}
			},
		}
		return [][]menuAction{mainActions, {deleteAction}}
	}
	k.rowOf(settingRow{label: label, title: name, meta: kind, desc: desc, keep: desc != "", tip: tip, menu: srcMenu}, func() {
		if fullRunning {
			if k.button(fmt.Sprintf("source-full-cancel-%d", i), "取消测试", nil, false, false).Clicked() {
				s.cancelFullTest()
			}
		}
		on := source.Enabled
		if settingSwitch(k.context().Key(fmt.Sprintf("source-on-%d", i)), &on).Label(fmt.Sprintf("音源开关 %d. %s", i+1, source.Name)).Disabled(s.saving).Changed() {
			a.setSourceEnabled(i, on)
		}
	})
}

func (a *app) setSourceEnabled(i int, on bool) {
	s := &a.sources
	if s.saving || i < 0 || i >= len(s.config.Sources) || s.config.Sources[i].Enabled == on {
		return
	}
	cfg := s.copyConfig()
	cfg.Sources[i].Enabled = on
	// Never wake other sources the user paused with the group switch.
	if on && !hasEnabledSource(s.config) {
		cfg.Enabled = true
	}
	if on && cfg.Sources[i].Type == "lx" {
		a.saveSourceChange(cfg, "", i)
		return
	}
	a.saveSources(cfg)
}

func (a *app) sourceDialog(c *ui.Context) {
	s := &a.sources
	if s.importing && !a.sourceImportActive() {
		if s.packs.cancelPreview != nil {
			s.packs.cancelPreview()
		}
		s.open = false
	}
	if !a.settingsView.open {
		s.open = false
	}
	ink := a.inkOn(false)
	w, h := c.Size()
	a.dialog(c, "source-edit", 0.3, &s.open, func(panel ui.Element) {
		if s.packs.dialog.mode == importChoice {
			a.sourceImportPanel(c, panel, ink, w, h)
			return
		}
		if strings.HasPrefix(s.packs.dialog.mode, "lx-") {
			a.lxPanel(c, panel, ink, w, h)
			return
		}
		if s.packs.dialog.mode != "" {
			a.packPanel(c, panel, ink, w, h)
			return
		}
		closeDialog := func() { s.open = false }
		library := customsource.LibraryName(s.draft.Type)
		title := "编辑音源"
		if s.index < 0 {
			title = "添加音源"
		}
		if library != "" {
			title += " · " + library
		}
		if s.removing {
			title = "删除音源？"
		}
		panel.Width(min(528, w-40)).TextColor(ink.text).Label(title)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			if s.removing {
				dialogHeader(c, ink, title, "仅移除本机配置，已下载的歌曲会保留。", closeDialog)
				ui.Text(c, s.draft.Name).Margin(0, 28).FontSize(14).FontWeight(600).SingleLine()
			} else {
				sub := "填写曲库服务的接口地址。支持 HTTPS 和本机 HTTP。"
				if s.index < 0 {
					if library != "" {
						sub = "填写音乐服务器地址。支持 HTTPS 和本机 HTTP。仅在测试连接或启用后才会联系该服务。"
					} else {
						sub = "填写曲库服务的接口地址。支持 HTTPS 和本机 HTTP。仅在测试连接或启用后才会联系该服务。"
					}
				}
				dialogHeader(c, ink, title, sub, closeDialog)
				height := float32(198)
				if library != "" {
					height = 248
				}
				ui.Scroll(c.Key("source-fields")).Height(min(height, max(h-226, 96))).Padding(4, 28).Gap(10).Children(func() {
					if library != "" && s.index < 0 {
						protocols := customsource.LibraryProtocols()
						chosen := ""
						if len(protocols) > 0 {
							chosen = protocols[0]
						}
						for _, p := range protocols {
							if strings.EqualFold(p, s.draft.Type) {
								chosen = p
							}
						}
						ui.Row(c.Key("lib-proto")).Height(34).AlignItems(ui.Center).Gap(12).Children(func() {
							ui.Text(c, "协议").Width(62).FontSize(14).Shrink(0)
							if a.valueSelect(c.Key("lib-proto-sel"), "协议", &chosen, protocols) {
								s.draft.Type = strings.ToLower(chosen)
								s.username, s.secret = "", ""
							}
						})
					}
					a.sourceField(c, ink, 0, "名称", "音源名称", "我的曲库", &s.draft.Name)
					if library != "" {
						a.sourceField(c, ink, 1, "服务地址", "曲库地址", "https://music.example/", &s.draft.Endpoint)
						if s.draft.Type == "jellyfin" || s.draft.Type == "openlist" {
							a.sourceField(c, ink, 3, "令牌", "访问令牌", "API Token", &s.secret)
						} else {
							a.sourceField(c, ink, 2, "用户名", "曲库用户名", "登录账号", &s.username)
							a.sourceField(c, ink, 3, "密码", "曲库密码", "留空沿用本机凭据", &s.secret)
						}
						return
					}
					a.sourceField(c, ink, 1, "解析接口", "解析地址", "https://music.example/resolve", &s.draft.Endpoint)
					a.sourceField(c, ink, 2, "搜索接口", "搜索地址", "选填，默认使用同一服务的 /search", &s.draft.SearchEndpoint)
					a.sourceField(c, ink, 3, "健康检查", "检测地址", "选填，默认直接测试解析地址", &s.draft.HealthEndpoint)
				})
			}
			if !s.removing || s.message != "" {
				text, color := s.message, ink.muted
				if text == "" {
					if library != "" {
						text = "凭据仅保存在本机，按协议和地址匹配。请勿在地址中填写密码。"
					} else if s.index < 0 {
						text = "新音源默认停用；点击「仅保存」不会发出网络请求，点击「保存并启用」后才会连接该服务。"
					} else {
						text = "播放按音质偏好筛选，下载仅保存无损原文件。"
					}
				}
				if s.failed {
					color = dangerColor
				}
				ui.Text(c, text).FontSize(12.5).TextColor(color).Margin(4, 28, 0, 28).LineHeight(1.4)
			}
			dialogFooter(c, func() {
				if !s.removing {
					test := "测试连接"
					if s.cancel != nil {
						test = "测试中…"
					}
					if settingButton(c.Key("source-test"), ink, test, nil, s.saving || s.cancel != nil, false).Clicked() {
						s.check(s.index)
					}
					ui.Box(c).Grow(1)
				}
				if settingButton(c.Key("source-cancel"), ink, "取消", nil, s.saving, false).Clicked() {
					closeDialog()
				}
				if s.removing {
					if dangerButton(c.Key("source-remove"), "确认删除", nil, s.saving).Clicked() {
						a.saveSourceDraft()
					}
				} else if s.index < 0 && library == "" {
					if settingButton(c.Key("source-save-only"), ink, "仅保存", nil, s.saving, false).Clicked() {
						enabled := false
						a.saveSourceDraftAs(&enabled)
					}
					if primaryButton(c.Key("source-save-enable"), "保存并启用", nil, a.pal, s.saving).Clicked() {
						enabled := true
						a.saveSourceDraftAs(&enabled)
					}
				} else if primaryButton(c.Key("source-save"), "保存", nil, a.pal, s.saving).Clicked() {
					a.saveSourceDraft()
				}
			})
		})
	})
	if !s.open {
		s.secret, s.username = "", ""
	}
	if !s.open && s.checkingDraft {
		s.stopTest()
	}
}

func (a *app) sourceField(c *ui.Context, ink paneInk, i int, title, label, hint string, value *string) {
	s := &a.sources
	ui.Row(c.Key(i)).Height(38).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, title).Width(62).FontSize(14).Shrink(0)
		box := ui.Row(c.Key("field")).Height(36).Grow(1).MinWidth(0).AlignItems(ui.Center).PaddingX(12).Radius(8)
		if c.Focused(s.fields[i]) {
			box.Background(a.pal.bg).Border(1, a.pal.accent.Alpha(0.6)).Shadow(0, 0, 0, 3, a.pal.accent.Alpha(0.2))
		} else {
			box.Background(ink.hover).Border(1, ink.line)
		}
		box.Children(func() {
			in := a.editor(ui.TextInputBase(c.Key("source-input"), value)).Bind(&s.fields[i]).Grow(1).MinWidth(0).FontSize(13).Label(label).Placeholder(hint).Disabled(s.saving)
			if value == &s.secret {
				in.Password()
			}
			if i == 0 {
				in.AutoFocus()
			}
			if in.Changed() {
				s.stopTest()
				s.message, s.failed = "", false
			}
		})
	})
}

func hasEnabledSource(cfg customsource.Config) bool {
	for _, s := range cfg.Sources {
		if s.Enabled {
			return true
		}
	}
	return false
}

func sourceActionIcon(label string) *ui.SVG {
	switch label {
	case "编辑音源…":
		return iconRename
	case "查看脚本权限…", "查看权限…":
		return iconInfo
	case "测试连接":
		return iconLink
	case "测试完整解码":
		return iconHeadset
	case "上移":
		return iconUp
	case "下移":
		return iconDown
	case "停用", "停用子源", "暂停脚本订阅":
		return iconPause
	case "启用", "启用子源", "恢复脚本订阅":
		return iconPlay
	case "取消检查", "取消完整解码":
		return iconX
	case "回滚到上一版", "回退脚本…":
		return iconBack
	case "从文件更新…":
		return iconFolder
	default:
		return iconRefresh
	}
}
