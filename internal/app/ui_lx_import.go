package app

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/lxwire"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func (a *app) addSourceRow(k *settingsKit) {
	s := &a.sources
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		k.addRow("source-add", "添加音源…", func() { s.edit(-1, false) })
		return
	}
	k.row("接口与脚本", "添加音源时手动填写接口，或导入 LX 脚本。可拖入单个 .js 文件，默认停用", func() {
		if k.button("source-add", "添加音源…", iconPlus, s.saving, false).Clicked() {
			s.edit(-1, false)
		}
		k.menu("lx-add", "LX 脚本", "LX 脚本", []string{"导入脚本…", "脚本链接…"}, func(i int) {
			if s.saving {
				return
			}
			if s.packs.invalid {
				a.say("sources", "请先修复无法读取的音源包配置")
				return
			}
			if i == 0 {
				a.previewLX("")
			} else {
				s.openPack("lx-link", sourcepack.Preview{})
			}
		})
	})
}

func (a *app) lxPanel(c *ui.Context, panel ui.Element, ink paneInk, w, h float32) {
	s := &a.sources
	d := &s.packs.dialog
	link, details := d.mode == "lx-link", d.mode == "lx-details"
	title, sub, action := "导入 LX 脚本", "仅导入可信脚本。确认后保存在本机，默认停用。", "确认导入"
	if link {
		title, sub, action = "从链接导入脚本", "仅限公网 HTTPS 直链。下载地址不会自动获得脚本访问权限。", "预览"
	}
	updating := d.mode == "lx-update"
	if updating {
		title, sub, action = "更新 LX 脚本", "确认后在隔离进程检查，失败保留原配置。", "确认更新"
		if d.lx.update.rollback {
			title, sub, action = "回退 LX 脚本", "恢复上个版本并暂停订阅，保留启停状态。", "确认回退"
		}
	}
	if details {
		title, sub = "脚本权限", "修改许可地址须删除并重新导入。"
	}
	panel.Width(min(528, w-40)).TextColor(ink.text).Label(title)
	a.dialogPane(panel, 26, false)
	closeDialog := func() {
		if s.saving && !link {
			return
		}
		if s.packs.cancelPreview != nil {
			s.packs.cancelPreview()
		}
		s.open = false
	}
	panel.Children(func() {
		dialogHeader(c, ink, title, sub, closeDialog)
		if link {
			ui.Column(c).Padding(4, 28).Children(func() { a.sourceField(c, ink, 0, "脚本直链", "脚本下载地址", "https://…", &d.address) })
		} else {
			r := d.lx
			ui.Scroll(c.Key("lx-details")).Height(min(300, max(120, h-238))).Padding(4, 28).Gap(8).Children(func() {
				if details || updating {
					ui.Text(c, r.spec.Name).FontSize(15).FontWeight(600)
				} else {
					a.sourceField(c, ink, 0, "名称", "脚本名称", "我的音源", &r.spec.Name)
				}
				if r.fixedOrigin {
					ui.Text(c, "唯一许可地址").TextColor(ink.muted).FontSize(12.5)
					ui.Text(c, r.spec.Endpoint).FontSize(14).FontWeight(600)
				} else {
					a.sourceField(c, ink, 1, "许可地址", "脚本许可地址", "https://music.example", &r.spec.Endpoint)
					if len(r.spec.Endpoint) > 32 && len(r.spec.Endpoint) <= 256 {
						ui.Text(c, r.spec.Endpoint).FontSize(13).LineHeight(1.4)
					}
				}
				if updating {
					ui.Text(c, "许可地址不变。脚本身份将变更，旧歌单可能需要重新匹配。").FontSize(13).LineHeight(1.4)
				}
				if r.address != "" {
					ui.Text(c, "下载地址").FontSize(12.5).TextColor(ink.muted)
					ui.Text(c, r.address).FontSize(13).LineHeight(1.4)
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, "订阅更新提醒").FontSize(13)
						settingSwitch(c.Key("lx-subscribe"), &r.subscribe).Label("订阅更新提醒开关")
					})
					ui.Text(c, "仅启用后每天检查一次。更新前需重新确认。").FontSize(12.5).TextColor(ink.muted)
				} else if r.spec.ScriptURL != "" {
					ui.Text(c, "订阅地址").FontSize(12.5).TextColor(ink.muted)
					ui.Text(c, r.spec.ScriptURL).FontSize(13).LineHeight(1.4)
				}
				if settingButton(c.Key("tech"), ink, "查看技术详情", nil, false, false).Clicked() {
					d.technical = !d.technical
				}
				if d.technical {
					digest := func(title, sum string) {
						ui.Text(c, title+" · SHA-256").FontSize(12.5).TextColor(ink.muted)
						if len(sum) > 32 {
							sum = sum[:32] + "\n" + sum[32:]
						}
						ui.Text(c, sum).Font("Cascadia Mono, Consolas, monospace").FontSize(13).LineHeight(1.45)
					}
					if updating {
						digest("当前摘要", r.update.digest)
					}
					digest("脚本摘要", r.digest)
				}
				ui.Text(c, "仅支持部分 LX 接口，使用第一个可搜索来源。脚本可向许可地址发送搜索词和曲目信息。").FontSize(13).LineHeight(1.4)
				ui.Text(c, fmt.Sprintf("每次最多 8 秒、%d 次同源 GET 请求。每次响应上限 %d MiB，运行内存上限 96 MiB。", lxwire.MaxRequests, lxwire.MaxResponse>>20)).FontSize(12.5).LineHeight(1.4).TextColor(ink.muted)
			})
		}
		if s.saving {
			ui.Text(c, "正在处理…").FontSize(12.5).Margin(4, 28)
		} else if s.message != "" {
			ui.Text(c, s.message).TextColor(dangerColor).FontSize(12.5).Margin(4, 28)
		}
		dialogFooter(c, func() {
			label := "取消"
			if details {
				label = "关闭详情"
			}
			if settingButton(c.Key("lx-cancel"), ink, label, nil, s.saving && !link, false).Clicked() {
				closeDialog()
			}
			if !details && primaryButton(c.Key("lx-confirm"), action, nil, a.pal, s.saving).Clicked() {
				if link {
					a.previewLX("")
				} else if updating {
					a.commitLXChange(d.lx)
				} else {
					a.confirmLX(d.lx)
				}
			}
		})
	})
}
