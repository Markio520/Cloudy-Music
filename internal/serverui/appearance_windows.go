package serverui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Manager preferences stay separate from server data, network settings and backups.
type appearance struct {
	Theme          int
	Motion         int
	Glass          bool
	MinimizeToTray bool `json:"MinimizeToTray,omitempty"`
	NavCollapsed   bool `json:"NavCollapsed,omitempty"`
}

func readAppearance(path string) appearance {
	var a appearance
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &a) != nil || a.Theme < 0 || a.Theme > 2 || a.Motion < 0 || a.Motion > 2 {
		return appearance{Motion: 1}
	}
	return a
}

func (a appearance) save(path string) error {
	data, e := json.Marshal(a)
	if e != nil {
		return e
	}
	root := filepath.Dir(path)
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(root, "appearance-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if e = errors.Join(writeErr, tmp.Close()); e != nil {
		return e
	}
	return os.Rename(tmp.Name(), path)
}

func (w *window) persistAppearance(before appearance) {
	if before == w.appearance {
		return
	}
	if w.win != nil && before.Theme != w.Theme {
		w.nativeTheme()
	}
	if before.MinimizeToTray != w.MinimizeToTray {
		w.syncTray()
	}
	if w.appearancePath != "" && w.appearance.save(w.appearancePath) != nil {
		w.setNotice("无法保存外观设置，本次窗口仍可使用")
	}
}

func (w *window) nativeTheme() {
	switch w.Theme {
	case 1:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case 2:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (w *window) useGlass(c *ui.Context) bool {
	return w.Glass && !w.opaque && !c.Preferences().HighContrast
}

func (w *window) transition(c *ui.Context, body ui.Element) {
	if w.Motion == 0 || c.Preferences().ReduceMotion {
		return
	}
	enter := ui.Motion{}
	duration := 200 * time.Millisecond
	if w.Motion == 2 {
		enter.Y = 8
		duration = 300 * time.Millisecond
	}
	body.Transition(ui.ElementTransition{Duration: duration, Enter: &enter, Colors: true})
}

func (w *window) activePage() int {
	if w.help {
		return pageHelp
	}
	return w.page
}

func (w *window) selectPage(i int) {
	w.help = false
	w.hasReturn = false
	w.returnMember, w.returnQuery, w.returnInviting = "", "", false
	w.page = i
	w.resetSelection()
	w.autoOpened, w.memberQuery = false, ""
	if i != pageLogs {
		w.clearLogs()
	} else if !w.logLoaded && !w.logLoading {
		w.loadLogs()
	}
	w.pollNow()
}

func (w *window) openHelpShortcut() {
	from := w.activePage()
	member, query, inviting := w.selected, w.memberQuery, w.inviting
	w.selectPage(pageHelp)
	if from == pagePeople {
		w.returnMember, w.returnQuery, w.returnInviting = member, query, inviting
	}
	if from != pageHelp {
		w.help = true
		w.hasReturn = true
		w.returnPage = from
	}
}

func (w *window) returnFromHelp() {
	target := w.returnPage
	if !w.hasReturn {
		target = pageOverview
	}
	member, query, inviting := w.returnMember, w.returnQuery, w.returnInviting
	w.selectPage(target)
	if target == pagePeople && w.online {
		w.memberQuery = query
		if u, ok := w.memberByID(member); ok && !w.busy {
			w.openMember(u)
		}
		if inviting {
			w.openInviteForm()
		}
	}
}

// Between the compact top navigation and this width, labels give way to icons.
const railWidth = 60

func sidebarWidth(winWidth float32) float32 {
	if winWidth < 600 {
		return 0
	}
	if winWidth < 960 {
		return railWidth
	}
	return 224
}

// navWidth is sidebarWidth with the user's choice to fold the labelled
// sidebar away; narrower windows fold it on their own.
func (w *window) navWidth(winWidth float32) float32 {
	width := sidebarWidth(winWidth)
	if w.NavCollapsed && width > railWidth {
		return railWidth
	}
	return width
}

func (w *window) setNavCollapsed(collapsed bool) {
	before := w.appearance
	w.NavCollapsed = collapsed
	w.persistAppearance(before)
}

// sidebar renders the native left navigation rail matching internal/app/ui_settings.go.
func (w *window) sidebar(c *ui.Context, p palette) {
	line := p.hairline
	active := w.activePage()
	winW, _ := c.Size()
	k := w.newKit(c, p)
	defer k.release()
	if w.navWidth(winW) == railWidth {
		w.rail(k, p)
		return
	}
	ui.Column(c.Key("server-nav")).Width(sidebarWidth(winW)).Shrink(0).MinHeight(0).Padding(20, 12, 16, 14).Gap(2).
		Label("管理导航").
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
		}).
		Children(func() {
			ui.Row(c).Height(38).Shrink(0).Padding(0, 0, 0, 8).Gap(10).AlignItems(ui.Center).Margin(0, 0, 10, 0).Children(func() {
				ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).Background(p.hover).Children(func() {
					ui.Icon(c, iconCloud).Size(15, 15).TextColor(p.muted)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, "Cloudy Server").Tooltip("v" + cloud.ServerVersion + " · 协议 v1").FontSize(15).FontWeight(700).TextColor(p.text).SingleLine()
					statusText, statusCol := "已停止", p.muted
					if w.online {
						statusText, statusCol = "运行中", p.ok
					}
					if w.busy {
						statusText, statusCol = "处理中…", p.muted
					}
					ui.Text(c, statusText).Tooltip("关闭窗口后服务继续运行").FontSize(12).TextColor(statusCol).SingleLine()
				})
				fold := k.iconButton("nav-collapse", "收起导航", iconBack, false)
				fold.Size(28, 28)
				if fold.Clicked() {
					w.setNavCollapsed(true)
				}
			})
			ui.Scroll(c.Key("server-nav-list")).Grow(1).MinHeight(0).Gap(2).Margin(0, -6, 0, -6).Padding(0, 6).Children(func() {
				for _, i := range navigationOrder {
					item := navItems[i]
					locked := w.firstRun && !w.online && w.migration == nil && i != pageOverview
					selected := active == i
					b := k.button(c.Key(item.label)).Gap(10).AlignItems(ui.Center).Justify(ui.Start).
						Label(item.label).Selected(selected).Disabled(locked)
					b.Height(36).PaddingX(8).Radius(8)
					if item.gap {
						b.Margin(12, 0, 0, 0)
					}
					bg, weight := ui.Transparent, 400
					if selected {
						bg, weight = p.press, 600
					} else if b.Hovered() && !locked {
						bg = p.hover.Alpha(0.75)
					}
					b.Background(k.tint(b, "nav", bg)).TextColor(p.text)
					b.Children(func() {
						tile, glyph := p.hover, p.muted
						if selected {
							tile, glyph = p.accentFill, white
						}
						ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).Background(k.tint(b, "tile", tile)).Children(func() {
							ui.Icon(c, item.icon).Size(15, 15).TextColor(k.tint(b, "glyph", glyph))
						})
						ui.Text(c, item.label).FontSize(14).FontWeight(weight).SingleLine().Grow(1).MinWidth(0)
						if i == pageApprovals {
							if n := w.pendingApprovalCount(); n > 0 {
								ui.Box(c).MinWidth(18).Height(18).PaddingX(5).Radius(999).Center().Shrink(0).Background(p.dangerFill).Children(func() {
									ui.Text(c, fmt.Sprint(n)).FontSize(11).FontWeight(700).TextColor(white).SingleLine()
								})
							}
						}
					})
					if locked {
						b.Opacity(.48).Tooltip("请先在概览中完成首次配置")
					}
					if b.Clicked() && !locked {
						w.selectPage(i)
					}
				}
			})
		})
}

// rail is the sidebar reduced to its icons.
func (w *window) rail(k *kit, p palette) {
	c := k.ctx()
	active := w.activePage()
	ui.Column(c.Key("server-rail")).Width(railWidth).Shrink(0).MinHeight(0).Padding(14, 0).Gap(6).AlignItems(ui.Center).
		Label("管理导航").
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 16, W: 1, H: r.H - 32}, p.hairline, 0)
		}).
		Children(func() {
			// A window too narrow for labels has nothing to expand into.
			if winW, _ := c.Size(); sidebarWidth(winW) > railWidth {
				if k.iconButton("nav-expand", "展开导航", iconNext, false).Clicked() {
					w.setNavCollapsed(false)
				}
			}
			for _, i := range navigationOrder {
				item := navItems[i]
				locked := w.firstRun && !w.online && w.migration == nil && i != pageOverview
				selected := active == i
				b := k.button(c.Key(item.label)).Size(36, 36).Shrink(0).Radius(10).Center().
					Label(item.label).Selected(selected).Disabled(locked).Tooltip(item.label)
				bg, fg := ui.Transparent, p.muted
				if selected {
					bg, fg = p.accentFill, white
				} else if b.Hovered() && !locked {
					bg, fg = p.hover, p.text
				}
				b.Background(k.tint(b, "nav", bg)).Children(func() {
					ui.Icon(c, item.icon).Size(18, 18).TextColor(fg)
					if i == pageApprovals && w.pendingApprovalCount() > 0 {
						// The ring keeps the dot apart from the selected page's red tile.
						ui.Box(c).Absolute().Right(1).Top(1).Size(11, 11).Radius(999).Background(p.dangerFill).Border(1.5, white).
							Label(fmt.Sprintf("%d 项待审批", w.pendingApprovalCount()))
					}
				})
				if locked {
					b.Opacity(.48).Tooltip("请先在概览中完成首次配置")
				}
				if b.Clicked() && !locked {
					w.selectPage(i)
				}
			}
			ui.Box(c).Grow(1)
			status, col := "已停止", p.faint
			if w.online {
				status, col = "运行中", p.ok
			}
			if w.busy {
				status, col = "处理中…", p.warn
			}
			ui.Box(c).Size(36, 24).Shrink(0).Center().Tooltip("Cloudy Server " + status).Label(status).Children(func() {
				ui.Box(c).Size(8, 8).Radius(999).Background(col)
			})
		})
}

// compactNav keeps the window responsive below 600px wide with a fixed 2x4 grid.
func (w *window) compactNav(c *ui.Context, p palette) {
	active := w.activePage()
	k := w.newKit(c, p)
	defer k.release()
	ui.Column(c.Key("compact-nav")).Gap(8).Padding(10, 12, 10, 12).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X + 12, Y: r.Y + r.H - 1, W: r.W - 24, H: 1}, p.hairline, 0)
		}).
		Children(func() {
			ui.Row(c.Key("compact-header")).Height(28).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).Background(p.hover).Children(func() {
					ui.Icon(c, iconCloud).Size(15, 15).TextColor(p.muted)
				})
				ui.Text(c, "Cloudy Server").Tooltip("v" + cloud.ServerVersion + " · 协议 v1").FontSize(14).FontWeight(700).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
				statusText, statusCol := "已停止", p.muted
				if w.online {
					statusText, statusCol = "运行中", p.ok
				}
				if w.busy {
					statusText, statusCol = "处理中…", p.muted
				}
				ui.Row(c.Key("compact-status")).Height(24).PaddingX(9).Gap(5).Radius(999).Shrink(0).
					AlignItems(ui.Center).Background(p.hover).Tooltip("关闭窗口后服务继续运行").Children(func() {
					ui.Box(c).Size(6, 6).Radius(999).Background(statusCol)
					ui.Text(c, statusText).FontSize(12).FontWeight(600).TextColor(statusCol).SingleLine()
				})
			})
			ui.Grid(c.Key("compact-grid")).Columns(4).Gap(4).Children(func() {
				for _, i := range navigationOrder {
					item := navItems[i]
					locked := w.firstRun && !w.online && w.migration == nil && i != pageOverview
					selected := active == i
					b := k.button(c.Key("c-" + item.label)).Height(30).PaddingX(6).Gap(4).Radius(8).
						AlignItems(ui.Center).Justify(ui.Center).MinWidth(0).
						Label(item.label).Selected(selected).Disabled(locked)
					bg, fg, weight := ui.Transparent, p.muted, 400
					if selected {
						bg, fg, weight = p.accent.Alpha(0.12), p.accentInk, 600
					} else if b.Hovered() && !locked {
						bg, fg = p.hover, p.text
					}
					b.Background(k.tint(b, "nav", bg)).TextColor(fg).Children(func() {
						ui.Icon(c, item.icon).Size(13, 13).Shrink(0)
						ui.Text(c, item.label).FontSize(12).FontWeight(weight).SingleLine().Shrink(1).MinWidth(0)
						if i == pageApprovals {
							if n := w.pendingApprovalCount(); n > 0 {
								ui.Box(c).MinWidth(16).Height(16).PaddingX(4).Radius(999).Center().Shrink(0).Background(p.dangerFill).Children(func() {
									ui.Text(c, fmt.Sprint(n)).FontSize(10.5).FontWeight(700).TextColor(white).SingleLine()
								})
							}
						}
					})
					if locked {
						b.Opacity(.48)
					}
					if b.Clicked() && !locked {
						w.selectPage(i)
					}
				}
			})
		})
}

func (w *window) appearanceView(k *kit) {
	before := w.appearance
	k.group("外观与窗口", func() {
		k.row("主题", "浅色、深色，或跟着系统切换", func() {
			k.pick("appearance-theme", "主题", &w.Theme, false, "跟随系统", "浅色", "深色")
		})
		k.row("动效", "页面切换与控件过渡动画", func() {
			k.pick("appearance-motion", "动效", &w.Motion, false, "关闭", "精简", "完整")
		})
		k.row("界面玻璃效果", "在支持透明度的系统上显示轻微背景过渡", func() {
			k.toggle("glass", "玻璃效果", &w.Glass, false)
		})
		k.row("关闭窗口时最小化到托盘", "关闭后窗口隐藏到通知区域；无论开启与否，关闭窗口或退出托盘都不会停止后台服务", func() {
			k.toggle("minimize-to-tray", "关闭窗口时最小化到系统托盘", &w.MinimizeToTray, false)
		})
	})
	if w.Glass && !w.useGlass(k.ctx()) {
		k.foot("系统要求降低透明度或提高对比度，已使用纯色背景。")
	} else if w.Motion > 0 && k.ctx().Preferences().ReduceMotion {
		k.foot("系统已关闭动画，页面将直接切换。")
	}
	w.persistAppearance(before)
}
