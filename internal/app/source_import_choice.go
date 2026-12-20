package app

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const importChoice = "import-choice"
const desktopLX = runtime.GOOS == "windows" && runtime.GOARCH == "amd64"

// Settings search can show source controls over any selected category.
// A reply belongs to the exact view that requested it, including its query.
func (a *app) rememberSourceImport() {
	p, v := &a.sources.packs, &a.settingsView
	p.previewTab, p.previewQuery = v.tab, v.query
}

func (a *app) sourceImportActive() bool {
	p, v := &a.sources.packs, &a.settingsView
	return v.open && (v.tab == settingsAccount || v.searching()) &&
		v.tab == p.previewTab && v.query == p.previewQuery
}

func (a *app) openImportChoice() {
	s := &a.sources
	if !a.settingsView.open || s.open || s.loading || s.saving || s.invalid || s.packs.invalid {
		a.say("sources", "请先完成当前操作或检查音源配置")
		return
	}
	a.rememberSourceImport()
	s.openPack(importChoice, sourcepack.Preview{})
}

func (a *app) sourceImportPanel(c *ui.Context, panel ui.Element, ink paneInk, w, h float32) {
	s := &a.sources
	panel.Width(min(480, w-40)).TextColor(ink.text).Label("导入音源")
	a.dialogPane(panel, 26, false)
	closeDialog := func() { s.open = false }
	panel.Children(func() {
		dialogHeader(c, ink, "导入音源", "仅导入你信任的来源。预览并确认后保存，新音源默认停用。", closeDialog)
		height := float32(245)
		formats := "JSON 配置或 .cloudysource 音源包"
		if desktopLX {
			height = 305
			formats = "JSON 配置、LX 脚本或 .cloudysource 音源包"
		}
		ui.Row(c).PaddingX(24).Gap(6).Wrap().Children(func() {
			if settingButton(c.Key("library"), ink, "连接音乐服务器…", iconCloud, s.saving, false).Clicked() {
				if protocols := customsource.LibraryProtocols(); len(protocols) > 0 {
					s.edit(-1, false)
					s.draft.Type = strings.ToLower(protocols[0])
					s.draft.Enabled = false
				}
			}
			if settingButton(c.Key("manual"), ink, "手动添加接口…", nil, s.saving, false).Clicked() {
				s.edit(-1, false)
			}
		})
		ui.Scroll(c.Key("import-choices")).Height(min(height, max(95, h-210))).Padding(0, 18).Gap(4).Children(func() {
			option := func(key, title, detail string, icon *ui.SVG) {
				b := actionBase(c.Key(key)).Label(title).Height(66).PaddingX(12).Radius(14).Gap(12).AlignItems(ui.Center).Disabled(s.saving)
				if b.Hovered() {
					b.Background(ink.hover)
				}
				b.Children(func() {
					ui.Icon(c, icon).Size(20, 20).TextColor(a.pal.accent)
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, title).FontWeight(600).FontSize(14)
						ui.Text(c, detail).FontSize(12.5).TextColor(ink.muted)
					})
				})
				if b.Clicked() && s.open && !s.saving {
					if key == "file" {
						a.pickSourceFile()
					} else {
						s.openPack(key, sourcepack.Preview{})
					}
				}
			}
			ui.Text(c, "导入文件或订阅链接…").FontSize(12).TextColor(ink.muted).Margin(4, 12)
			option("file", "选择本地文件", formats, iconFolder)
			option("json-url", "JSON 配置链接", "从配置地址预览音源名称和服务地址", iconLink)
			if desktopLX {
				option("lx-link", "LX 脚本链接", "核对访问权限，可订阅更新提醒", iconHeadset)
			}
			option("subscribe", "订阅音源包", "从签名包链接核对发布者和权限", iconCloud)
		})
		if s.message != "" {
			ui.Text(c, s.message).TextColor(dangerColor).FontSize(12.5).Margin(4, 28)
		}
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel-import"), ink, "取消", nil, false, false).Clicked() {
				closeDialog()
			}
		})
	})
}

func (a *app) pickSourceFile() {
	s := &a.sources
	if s.saving {
		return
	}
	ext := []string{"json", "cloudysource"}
	if desktopLX {
		ext = append(ext, "js")
	}
	win, post := a.win, s.post
	s.saving, s.importing = true, true
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入音源", Filters: []mygo.FileFilter{{Name: "兼容音源文件", Extensions: ext}}})
		post(func() { a.finishSourcePicker(paths, err) })
	}()
}

func (a *app) finishSourcePicker(paths []string, err error) {
	s := &a.sources
	s.saving, s.importing = false, false
	if !a.sourceImportActive() || !s.open || s.packs.dialog.mode != importChoice {
		return
	}
	if err != nil {
		s.message = "无法打开文件，请检查读取权限后重试。"
		return
	}
	if len(paths) == 0 {
		return
	}
	ext := strings.ToLower(filepath.Ext(paths[0]))
	if len(paths) != 1 || !(ext == ".json" || ext == ".cloudysource" || desktopLX && ext == ".js") {
		s.message = "请选择一个兼容的音源文件。"
		return
	}
	// Use the existing file-drop route for review, validation and consent.
	s.open = false
	a.dropSource(paths[0])
}
