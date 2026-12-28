package app

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type settingsCategory int

const (
	settingsAccount settingsCategory = iota
	settingsPlayback
	settingsNowPlaying
	settingsLyrics
	settingsAppearance
	settingsHome
	settingsStorage
	settingsSystem
	settingsAbout
	settingsMyAccount
	settingsCategoryCount
)

// A settingsTab is a destination of the settings sidebar. A gap sets
// a category apart from those above it.
type settingsTab struct {
	label string
	gap   bool
	icon  *ui.SVG
}

var settingsCategories = [...]settingsTab{
	{"音源管理", true, iconWave},
	{"播放", false, iconHeadset},
	{"播放页", false, iconSparkles},
	{"歌词", false, iconLyrics},
	{"外观", true, iconSun},
	{"私人云与同步", false, iconCloud},
	{"本地与存储", false, iconLibrary},
	{"快捷键与窗口", false, iconKeyboard},
	{"关于", true, iconInfo},
	{"我的账号", false, iconUser},
}

var (
	iconSparkles = strokeIcon(`<path d="M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>`)
	iconKeyboard = strokeIcon(`<rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M14 10h.01M17.5 10h.01M8 14h8"/>`)
	iconExternal = strokeIcon(`<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>`)
	iconWarn     = strokeIcon(`<path d="M12 4 2.5 20h19z"/><path d="M12 10v4.5M12 17.5h.01"/>`)
)

// warnColor is the color of a word of caution under a setting.
var warnColor = ui.Hex("#e0a84e")

// dangerColor is the color of a button that deletes what it names.
var dangerColor = ui.Hex("#e5484d")

// openSettings shows the settings over the main window, where its glass has
// the app to show through: a window of its own would have nothing under it.
func (a *app) openSettings() {
	a.cancelProfileCheckOnLeave()
	if settingsCategories[a.settingsView.tab].label == "" {
		a.settingsView.tab = settingsAccount
	}
	if a.settingsView.tab == settingsMyAccount {
		a.refreshAccountInfo(false)
	}
	a.measureCache()
	a.measureOtherCache()
	a.dl.pathDraft = a.downloadFolder()
	a.settingsView.query = ""
	a.settingsView.open = true
	a.settingsView.fromNp = false
	a.openMain()
	a.redraw()
}

// openSettingsAt shows the settings at a category.
func (a *app) openSettingsAt(category settingsCategory) {
	a.settingsView.tab = category
	a.openSettings()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	if err := a.settings.save(); err != nil {
		a.say("settings", "保存设置失败，请检查目录写入权限")
	}
	// Every window, the floating ones too, from their next frame.
	ui.SetIgnoreReduceMotion(a.settings.IgnoreSystemMotion)
	if a.win != nil {
		// The theme source reaches the app's loop, which a view built in a
		// test has none of.
		a.settings.applyAppearance()
		if material := a.settings.mainWindowMaterial(); material != a.windowMaterial {
			a.windowMaterial = material
			a.win.SetVibrancy(material)
		}
		a.fitZoom()
	}
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.invalidateWindows(redrawPlayback)
}

func (a *app) flushDirtySlider() {
	if a.settingsView.dirtySlider != "" {
		a.settingsView.dirtySlider = ""
		if err := a.settings.save(); err != nil {
			a.say("settings", "保存设置失败，请检查目录写入权限")
		}
	}
}

// settingsPanel is the settings, a pane over the window while they are open.
func (a *app) settingsPanel(c *ui.Context) {
	defer a.cancelProfileCheckOnLeave()
	wasOpen := a.settingsView.open
	w, h := c.Size()
	ink := a.inkOn(false)
	a.settingsView.drawn = a.dialogProgress(c, "settings", 0.3, &a.settingsView.open, func(panel ui.Element, _ float32, _ bool) {
		// It grows from the corner of who listens, whose row opens it.
		// At 200% zoom the minimum window is only 290 DIP tall.
		height := min(h-24, max(h-72, 320))
		panel.Width(min(940, w-48)).Height(height).MaxHeight(height).TextColor(ink.text).Label("设置")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			a.scalingBody(c, func() {
				ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
					a.settingsSidebar(c)
					a.settingsBody(c)
				})
				ui.Box(c).Absolute().Top(16).Right(16).Children(func() {
					// Over Now Playing in small, pinned under it, it is as
					// Now Playing's own buttons are: light on a shade.
					fg, bg := ink.muted, ink.hover
					if a.previewPinned() {
						fg, bg = a.inkOn(true).text, ui.RGBA(0, 0, 0, 0.28)
					}
					close := iconButton(c.Key("close"), iconX, 14, fg, "关闭")
					close.Background(a.animColor(close, "pinned", bg)).TextColor(a.animColor(close, "pinned-ink", fg))
					if close.Clicked() {
						a.settingsView.open = false
					}
				})
			})
		})
	})
	if wasOpen && !a.settingsView.open {
		a.flushDirtySlider()
		a.privateCloud.stopAccountPolling()
	} else if !a.settingsView.open || a.settingsView.tab != settingsMyAccount {
		a.privateCloud.stopAccountPolling()
	}
}

func (a *app) globalGlassDialog(c *ui.Context) {
	sv := &a.settingsView
	if !sv.open {
		sv.confirmGlass = false
	}
	a.dialog(c, "confirm-global-glass", 0.25, &sv.confirmGlass, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(410).TextColor(ink.text).Label("通透玻璃确认")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "开启通透玻璃？", "", func() { sv.confirmGlass = false })
			ui.Row(c).PaddingX(28).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, iconWarn).Size(16, 16).Shrink(0).TextColor(a.warnInk())
				ui.Text(c, "实时折射会增加性能开销，部分背景下文字可能略难读。").
					FontSize(13).LineHeight(1.4).TextColor(ink.muted).Shrink(1).MinWidth(0)
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					sv.confirmGlass = false
				}
				if primaryButton(c.Key("confirm"), "确认开启", nil, a.pal, false).Clicked() {
					sv.confirmGlass = false
					a.settings.GlobalGlass = true
					a.settings.BarFrost, a.settings.AnalysisFrost = false, false
					a.settings.MenuLiquid, a.settings.DialogLiquid = nil, nil
					a.leavePowerSaver()
					a.changed()
				}
			})
		})
	})
}

// settingsSidebar keeps the destinations, and the search over all of them,
// visible while their contents scroll.
func (a *app) settingsSidebar(c *ui.Context) {
	ink := a.inkOn(false)
	searching := strings.TrimSpace(a.settingsView.query) != ""
	line := ink.line
	top, bottom, gap := float32(22), float32(16), float32(12)
	if settingsShort(c) {
		top, bottom, gap = 12, 10, 6
	}
	ui.Column(c.Key("settings-nav")).Width(a.settingsNavWidth(c)).Shrink(0).Padding(top, 12, bottom, 14).Gap(2).Label("设置分类").Draw(func(p *ui.Painter, r ui.Rect) {
		// A hairline between it and what it lists.
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		field := ui.Row(c.Key("settings-search")).Height(34).PaddingX(10).Gap(8).Radius(17).AlignItems(ui.Center).
			Background(ink.hover).Margin(0, 0, gap, 0)
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(15, 15).Shrink(0).TextColor(ink.muted)
			in := a.editor(ui.TextInputBase(c.Key("settings-query"), &a.settingsView.query)).Bind(&a.settingsView.searchBox).Grow(1).MinWidth(0).
				FontSize(13).Label("搜索设置").Placeholder("搜索")
			if in.Changed() {
				a.settingsView.searchScroll = ui.ScrollState{}
			}
			if a.settingsView.query != "" && in.Shortcut(0, ui.KeyEscape) {
				a.settingsView.query = ""
				a.settingsView.searchScroll = ui.ScrollState{}
			}
			if a.settingsView.query != "" {
				if iconButton(c.Key("settings-clear"), iconX, 11, ink.muted, "清除搜索").Size(22, 22).Clicked() {
					a.settingsView.query = ""
				}
			}
		})
		ui.Scroll(c.Key("settings-nav-list")).Grow(1).MinHeight(0).Gap(2).Margin(0, -6, 0, -6).Padding(0, 6).Children(func() { a.settingsNavItems(c, ink, searching) })
	})
}

// settingsWideMin is the least width the settings show at in full: at a large
// zoom on a small screen, wide rows (主页渐变, four keycaps) ran off the pane.
const settingsWideMin = 840

// settingsNarrow reports whether the settings have too little room, zoomed
// in on a small screen, for their rows as they are: the categories go
// without icons, and a control too wide for its line goes under its name.
func (a *app) settingsNarrow(c *ui.Context) bool {
	w, _ := c.Size()
	return w < settingsWideMin
}

// Below the normal 320 DIP panel plus two 12 DIP margins, reclaim
// vertical spacing without shrinking the controls or the user's text.
func settingsShort(c *ui.Context) bool {
	_, h := c.Size()
	return h < 320+2*12
}

func (a *app) settingsNavWidth(c *ui.Context) float32 {
	if a.settingsNarrow(c) {
		return 128
	}
	return 224
}

func (a *app) settingsCategoryOrder() []settingsCategory {
	order := make([]settingsCategory, 0, settingsCategoryCount)
	connected := a.privateCloud.device.Token != "" && !a.privateCloud.revoked
	if connected {
		order = append(order, settingsMyAccount)
	}
	for cat := settingsCategory(0); cat < settingsCategoryCount; cat++ {
		if cat != settingsMyAccount || !connected {
			order = append(order, cat)
		}
	}
	return order
}

// settingsNavItems highlights the selected category with the accent.
func (a *app) settingsNavItems(c *ui.Context, ink paneInk, searching bool) {
	for i, cat := range a.settingsCategoryOrder() {
		category := settingsCategories[cat]
		if category.label == "" {
			continue
		}
		selected := a.settingsView.tab == cat && !searching
		button := actionBase(c.Key(category.label)).Gap(10).AlignItems(ui.Center).Justify(ui.Start).
			Label("设置分类：" + category.label).Selected(selected)
		button.Height(36).PaddingX(8).Radius(8)
		// Reveal the chosen category on entry and after a height change.
		// Repeating this on every frame would prevent scrolling away.
		if selected {
			_, h := c.Size()
			last := ui.Local(button, "selected-height", func() float32 { return 0 })
			if *last != h {
				button.ScrollIntoView()
				*last = h
			}
		}
		if i > 0 && category.gap {
			button.Margin(12, 0, 0, 0)
		}
		bg, weight := ui.Transparent, 400
		if selected {
			bg, weight = ink.press, 600
		} else if button.Hovered() {
			bg = ink.hover.Alpha(0.6)
		}
		button.Background(a.animColor(button, "nav", bg)).TextColor(ink.text)
		button.Children(func() {
			// One color in the whole list: the accent, on the one chosen.
			tile, glyph := ink.hover, ink.muted
			if selected {
				tile, glyph = a.pal.accent, white
			}
			if !a.settingsNarrow(c) {
				ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).Background(a.animColor(button, "tile", tile)).Children(func() {
					ui.Icon(c, category.icon).Size(15, 15).TextColor(a.animColor(button, "glyph", glyph))
				})
			}
			ui.Text(c, category.label).FontSize(14).FontWeight(weight)
		})
		if button.Clicked() {
			a.settingsView.tab = cat
			if cat == settingsMyAccount {
				a.privateCloud.myDevicesSubpage = false
				a.refreshAccountInfo(false)
			}
			a.keepNpGear(a.settingsView.tab)
			a.settingsView.query = ""
		}
	}
}

// A settingsKit builds the rows of the settings: in groups, on cards, with
// hairlines between. While the listener searches, it builds only the rows
// whose words match, and the groups and categories that have one; to know
// which, a category is first run as a probe, which counts rows and builds
// nothing.
type settingsKit struct {
	a       *app
	context func() *ui.Context
	ink     paneInk
	query   string // what is searched, lowered; empty while not searching
	// searching is whether the listener searches, while a group whose
	// title matched shows all its rows, query emptied.
	searching bool
	probe     bool // counting the rows that match, building nothing
	// plain is the settings' own way with rows: a row is its name and
	// its control, on one line; what more there is to say of it is said
	// as the pointer rests on it, unless it
	// is a caution, or says how things stand (settingRow.keep).
	plain bool
	hits  int // rows that matched in a probe
	rows  int // rows on the card being built
}

// A settingRow is a row of a setting, as it says it.
type settingRow struct {
	label, desc string
	keywords    string // search aliases that need no visible description
	tip         string // said in full as the pointer is over the ⓘ
	info        bool   // explicitly show the ⓘ icon beside the label for important settings
	detail      bool   // always show instructions below the label
	warn        bool   // its desc is a word of caution
	badge       string // a word on a capsule beside its label, as 未开放
	sub         bool   // it belongs to the row above it
	keep        bool   // its desc says how things stand: shown whatever the kit
	opens       *rowOpens
	menu        func() [][]menuAction // right-click and overflow menu
	title, meta string                // visible name and secondary information, independent of the full accessible label
	expanded    bool
	activate    func() // override primary click for expandable packs
}

// rowOpens is a row that opens what is under it, all of it a button, as
// a disclosure's row in System Settings: its chevron turns as it opens.
type rowOpens struct {
	key, name string // name is what it is called, as 管理台历内容
	open      bool
	toggle    func()
	hovered   bool     // whether the pointer is over it
	lit       ui.Color // its light under the pointer
	at        ui.Rect  // where it is in the window, for what it opens to grow out of
}

func (k *settingsKit) match(texts ...string) bool {
	if k.query == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), k.query) {
			return true
		}
	}
	return false
}

// count runs rows as a probe, saying how many match.
func (k *settingsKit) count(rows func()) int {
	probe, hits := k.probe, k.hits
	k.probe, k.hits = true, 0
	rows()
	n := k.hits
	k.probe, k.hits = probe, hits
	return n
}

// group is a titled card of rows. A search matching its title shows all of
// them.
func (k *settingsKit) group(title string, rows func()) {
	q := k.query
	defer func() { k.query = q }()
	if q != "" && k.match(title) {
		k.query = ""
	}
	if k.probe {
		if q != "" && k.query == "" {
			k.hits++
			return
		}
		rows()
		return
	}
	if k.query != "" && k.count(rows) == 0 {
		return
	}
	top := float32(18)
	if k.plain {
		top = 24
		if settingsShort(k.context()) {
			top = 12
		}
	}
	if title == "" {
		ui.Box(k.context()).Height(top - 10) // the about card heads its page, untitled
	} else {
		ui.Text(k.context(), title).FontSize(14).FontWeight(600).TextColor(k.ink.text).Margin(top, 0, 9, 4)
	}
	k.card(rows)
}

// cardColors are the fill and edge of a card on the settings' pane.
func (a *app) cardColors() (fill, edge ui.Color) {
	if a.pal.dark {
		return white.Alpha(0.05), white.Alpha(0.09)
	}
	return white.Alpha(0.6), ui.RGBA(0, 0, 0, 0.07)
}

func (k *settingsKit) card(rows func()) {
	n := k.rows
	k.rows = 0
	fill, edge := k.a.cardColors()
	card := ui.Column(k.context()).Background(fill)
	if k.plain {
		card.Radius(14)
	} else {
		card.Radius(20).Border(0.5, edge)
	}
	card.Children(rows)
	k.rows = n
}

// stateRow is a row whose desc says how things stand, not what it is.
func (k *settingsKit) stateRow(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc, keep: true}, control)
}

func (k *settingsKit) helpRow(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc, detail: true}, control)
}

// row is a setting and its control.
func (k *settingsKit) row(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc}, control)
}

// infoRow is an important setting whose explanation deserves an explicit ⓘ badge.
func (k *settingsKit) infoRow(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc, info: true}, control)
}

// sub is a setting of the one above it, shown while that one is on.
func (k *settingsKit) sub(label, desc string, on bool, control func()) {
	if !on && !k.searching {
		return
	}
	k.rowOf(settingRow{label: label, desc: desc, sub: true}, control)
}

func (k *settingsKit) rowOf(r settingRow, control func()) {
	if !k.match(r.label, r.desc, r.tip, r.keywords) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.context(), k.ink
	first := k.rows == 0
	k.rows++
	left := float32(20)
	if r.sub {
		left = 48
	}
	line := ink.line.Alpha(0.75)
	sub := r.sub
	if k.plain {
		k.plainRow(r, first, control)
		return
	}
	row := k.rowOpening(r.opens)
	row.Padding(11, 20, 11, left).Gap(20).AlignItems(ui.Center).MinHeight(62).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + 20, Y: b.Y, W: b.W - 40, H: 1}, line, 0)
			}
			if sub {
				p.Fill(ui.Rect{X: b.X + 30, Y: b.Y + 16, W: 2, H: b.H - 32}, line, 1)
			}
		}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.label).FontSize(14).FontWeight(500).Shrink(1).MinWidth(0)
					if r.badge != "" {
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Border(0.5, ink.line).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
					if r.tip != "" {
						infoTip(c, r.tip, ink)
					}
				})
				if r.desc != "" {
					if r.warn {
						wc := k.a.warnInk()
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconWarn).Size(13, 13).Shrink(0).TextColor(wc)
							ui.Text(c, r.desc).FontSize(12.5).TextColor(wc).LineHeight(1.4).Shrink(1).MinWidth(0)
						})
					} else {
						ui.Text(c, r.desc).FontSize(12.5).TextColor(ink.muted).LineHeight(1.4)
					}
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(control)
		})
}

// plainRow is a row as the settings have them: its name, and its
// control at the end of the line; under its name what it has to say
// only if that is a caution or how things stand, or while searching,
// where it may be what was found.
func (k *settingsKit) plainRow(r settingRow, first bool, control func()) {
	c, ink := k.context(), k.ink
	line := ink.line.Alpha(0.75)
	// Under its name show instructions, cautions, or a search result that
	// may have matched. How things stand is its value, at its end
	// (keep); what it is, said as the pointer rests on its name.
	said := r.desc != "" && (r.warn || r.detail || k.searching)
	state := r.keep && r.desc != "" && !said
	row := k.rowOpening(r.opens)
	menuSplit := r.opens == nil && r.menu != nil
	if r.menu != nil {
		bg := ui.Transparent
		if row.Hovered() {
			bg = ink.hover
		}
		row.Radius(8).Background(row.AnimateColor("hover", bg, motionHover))

		if !menuSplit {
			k.a.contextMenu(row, false, r.menu, nil)
			if row.Clicked() {
				if r.activate != nil {
					r.activate()
				} else {
					k.a.menuBelow(row, false, r.menu(), nil)
				}
			}
		}
	}
	inset, height := float32(16), float32(48)
	if r.sub {
		inset, height = 36, 44
	}
	tip := r.tip
	if r.desc != "" && !said && !state {
		tip = strings.TrimSpace(r.desc + "\n" + r.tip)
	}
	if tip != "" && !menuSplit && r.menu != nil {
		row.Tooltip(tip)
	}
	narrow := k.a.settingsNarrow(c)
	if narrow {
		row.Wrap()
	}
	gap := float32(16)
	if narrow && settingsShort(c) {
		gap = 8
	}
	row.Padding(4, 12, 4, inset).Gap(gap).AlignItems(ui.Center).MinHeight(height).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + inset, Y: b.Y, W: b.W - inset - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			var lead ui.Element
			leadContent := func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					title := r.label
					if r.title != "" {
						title = r.title
					}
					if r.activate != nil {
						arrow := ui.Box(c.Key("disclosure-"+r.label)).Size(14, 14).Center().Shrink(0)
						arrow.Children(func() {
							ui.Icon(c, iconDown).Size(14, 14).TextColor(ink.muted).Rotate(arrow.AnimateTo("turn", -90*(1-b2f(r.expanded)), motionFast))
						})
					}
					label := ui.Text(c, title).FontSize(14).Shrink(1).MinWidth(0)
					if r.opens != nil && r.opens.open || r.activate != nil && r.expanded {
						label.FontWeight(600)
					}
					if r.menu != nil {
						label.SingleLine()
					}
					if r.sub {
						label.TextColor(ink.muted)
						if r.menu != nil {
							label.FontSize(13)
						}
					}
					if tip != "" && r.info && r.menu == nil {
						ui.Box(c.Key("row-info")).Size(16, 16).Center().Cursor(ui.CursorPointer).Tooltip(tip).Label("说明").Children(func() { ui.Icon(c, iconInfo).Size(14, 14).TextColor(ink.muted) })
					}
					if r.meta != "" {
						ui.Text(c, r.meta).FontSize(12).TextColor(ink.muted).SingleLine().Shrink(0).Margin(0, 0, 0, 3)
					}
					if r.badge != "" {
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
				})
				if said {
					color := ink.muted
					if r.warn {
						color = k.a.warnInk()
					}
					ui.Text(c, r.desc).FontSize(12).TextColor(color).LineHeight(1.4)
				}
			}
			if menuSplit {
				lead = actionBase(c.Key("ctx-" + r.label)).Background(ui.Transparent).Label(r.label).Grow(1).Shrink(1).MinWidth(88).MinHeight(height - 8).AlignItems(ui.Center)
				if tip != "" {
					lead.Tooltip(tip)
				}
				k.a.contextMenu(lead, false, r.menu, nil)
				if lead.Clicked() {
					if r.activate != nil {
						r.activate()
					} else {
						k.a.menuBelow(row, false, r.menu(), nil)
					}
				}
				lead.Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(leadContent)
				})
			} else {
				leadCol := ui.Column(c).Grow(1).Shrink(1).MinWidth(88).Gap(3)
				if tip != "" && r.menu == nil {
					leadCol.Tooltip(tip)
				}
				leadCol.Children(leadContent)
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				if state {
					value := ui.Text(c, r.desc).FontSize(14).TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0).Margin(0, 6, 0, 0).Tooltip(r.desc)
					if r.menu != nil {
						value.FontSize(12.5)
					}
				}
				if r.menu != nil {
					more := iconButton(c.Key("more-"+r.label), iconMore, 16, ink.muted, "更多操作 "+r.label).Size(28, 28)
					if !row.Hovered() && !more.Hovered() && !more.Focused() && !k.a.menuHeld(more) {
						more.Opacity(.65)
					}
					if more.Clicked() {
						k.a.menuBelow(more, false, r.menu(), nil)
					}
				}
				control()
			})
		})
}

// infoTip is an ⓘ that says tip as the pointer is over it.
func infoTip(c *ui.Context, tip string, ink paneInk) {
	ui.Box(c.Key("tip")).Size(16, 16).Center().Shrink(0).Cursor(ui.CursorPointer).Tooltip(tip).Label(tip).Children(func() {
		ui.Icon(c, iconInfo).Size(14, 14).TextColor(ink.faint)
	})
}

// block is a part of a card that is not a row, found by words.
func (k *settingsKit) block(words string, fn func()) {
	if !k.match(words) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	k.rows++
	fn()
}

type settingActionKind int

const (
	settingActionNeutral settingActionKind = iota
	settingActionAccent
	settingActionDanger
)

// button is an action of the settings: its words, with no capsule round
// them, in the accent; grey, red under the pointer, for one that takes
// something away (danger). A row has one control: a switch, a value with
// its ⌄ (choose, menu) or this.
func (k *settingsKit) button(key any, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := settingAction(k.context().Key(key), k.ink, k.a.pal.accent, label, icon, disabled, danger)
	if b.Clicked() {
		k.a.pressedFrom(b, 14) // what it opens flies out of it
	}
	return b
}

// secondary is a neutral secondary settings action (less prominent than accent).
func (k *settingsKit) secondary(key any, label string, icon *ui.SVG, disabled bool) ui.Element {
	b := settingActionTone(k.context().Key(key), k.ink, k.a.pal.accent, label, icon, disabled, settingActionNeutral, false)
	if b.Clicked() {
		k.a.pressedFrom(b, 14)
	}
	return b
}

// settingAction is an action of the settings' rows (settingsKit.button).
func settingAction(c *ui.Context, ink paneInk, accent ui.Color, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	kind := settingActionAccent
	if danger {
		kind = settingActionDanger
	}
	return settingActionTone(c, ink, accent, label, icon, disabled, kind, false)
}

// settingActionTone renders a settings row action across 3 semantic tiers
// (neutral secondary, accent primary, danger) with an optional highlighted
// confirmation state for two-step confirmations.
func settingActionTone(c *ui.Context, ink paneInk, accent ui.Color, label string, icon *ui.SVG, disabled bool, kind settingActionKind, confirmed bool) ui.Element {
	b := actionBase(c).Height(32).PaddingX(10).Gap(5).Radius(8).AlignItems(ui.Center).Shrink(0).
		Label(label).Disabled(disabled)
	hot := b.Hovered() && !disabled
	var bg, fg ui.Color
	switch kind {
	case settingActionNeutral:
		bg, fg = ui.Transparent, ink.text.Alpha(0.78)
		if hot {
			bg, fg = ink.hover, ink.text
		}
	case settingActionDanger:
		if confirmed {
			bg, fg = dangerColor, white
			if hot {
				bg = dangerColor.Mix(white, 0.12)
			}
		} else {
			bg, fg = ui.Transparent, dangerColor.Mix(ink.text, 0.14)
			if hot {
				bg, fg = dangerColor.Alpha(0.12), dangerColor
			}
		}
	default: // settingActionAccent
		if confirmed {
			bg, fg = accent.Alpha(0.16), accent
			if hot {
				bg = accent.Alpha(0.24)
			}
		} else {
			bg, fg = ui.Transparent, accent
			if hot {
				bg = accent.Alpha(0.12)
			}
		}
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).TextColor(b.AnimateColor("fg", fg, motionHover))
	if disabled {
		b.Opacity(0.4)
	}
	b.Children(func() {
		if icon == iconPlus {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(14).FontWeight(500).SingleLine()
	})
	return b
}

// pick is a segmented control, for a choice of two or three short words
// (four characters at most, no membership tag): the rest are a value and
// its ⌄ (choose). It reports a change.
func (k *settingsKit) pick(key, label string, i *int, labels ...string) bool {
	return k.a.segmentedControl(k.context().Key(key), i, labels, true, nil)
}

// pickTips is pick with each of labels explained, as the pointer rests on
// it, by its tip.
func (k *settingsKit) pickTips(key string, i *int, tips []string, labels ...string) bool {
	return k.a.segmentedTips(k.context().Key(key), i, labels, tips)
}

// pickIcons is pick of icons, named by labels, as 外观's sun, moon and
// screen.
func (k *settingsKit) pickIcons(key string, i *int, icons []*ui.SVG, labels ...string) bool {
	return k.a.segmentedIcons(k.context().Key(key), i, icons, labels, nil)
}

// menu is a value with what can be done with it, as a folder's path: its
// ⌄ opens the actions, run with the one chosen.
func (k *settingsKit) menu(key, label, value string, actions []string, run func(i int)) {
	k.actionMenu(key, label, value, actions, false, run)
}

func (k *settingsKit) actionMenu(key, label, value string, actions []string, separateLast bool, run func(i int)) {
	shown := value
	changed := k.a.selectList(k.context().Key(key), label, &shown, actions, selectStyle{plain: true, separateLast: separateLast})
	if !changed {
		return
	}
	for i, act := range actions {
		if act == shown {
			run(i)
		}
	}
}

// confirmGuard is how long a two-step action takes no second click once it
// asks, for a double click not to answer it.
const confirmGuard = 500 * time.Millisecond

// confirm is a destructive two-step action: first click arms a red confirmation
// pill for 4 seconds; second click executes run.
func (k *settingsKit) confirm(key, label string, disabled bool, run func()) {
	k.confirmKind(key, label, disabled, settingActionDanger, run)
}

// confirmSafe is a non-destructive two-step action (e.g. save to cloud, backup &
// restore/merge): uses accent styling rather than red danger styling.
func (k *settingsKit) confirmSafe(key, label string, disabled bool, run func()) {
	k.confirmKind(key, label, disabled, settingActionAccent, run)
}

func (k *settingsKit) confirmKind(key, label string, disabled bool, kind settingActionKind, run func()) {
	v, now := &k.a.settingsView, k.context().Now()
	asking := v.confirming == key && now.Sub(v.confirmAt) < 4*time.Second
	words := label
	if asking {
		words = "确认" + label
	}
	b := settingActionTone(k.context().Key(key), k.ink, k.a.pal.accent, words, nil, disabled, kind, asking)
	if !b.Clicked() {
		return
	}
	if asking {
		if now.Sub(v.confirmAt) < confirmGuard {
			return
		}
		v.confirming = ""
		run()
		return
	}
	v.confirming, v.confirmAt = key, now
	a := k.a
	time.AfterFunc(4*time.Second+50*time.Millisecond, func() { a.post(a.redraw) })
}

// addRow is a row that adds to the list over it, all of it a button: a +
// and its words in the accent, at the start of the line.
func (k *settingsKit) addRow(key, label string, run func()) {
	if !k.match(label) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink, accent := k.context(), k.ink, k.a.pal.accent
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	b := actionBase(c.Key(key)).Padding(4, 12, 4, 16).Gap(8).MinHeight(48).AlignItems(ui.Center).Justify(ui.Start).Label(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ink.hover
	}
	bg = b.AnimateColor("hover", bg, motionHover)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if bg.A > 0 {
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 2, W: r.W - 8, H: r.H - 4}, bg, 8)
		}
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 32, H: 1}, line, 0)
		}
	}).TextColor(accent).Children(func() {
		ui.Icon(c, iconPlus).Size(14, 14).Shrink(0)
		ui.Text(c, label).FontSize(14).FontWeight(500)
	})
	if b.Clicked() {
		k.a.pressedFrom(b, 14)
		run()
	}
}

func settingButton(c *ui.Context, ink paneInk, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := actionBase(c).Height(32).PaddingX(16).Gap(6).Radius(999).AlignItems(ui.Center).Shrink(0).
		Label(label).Disabled(disabled)
	bg, fg := ink.hover, ink.text
	if danger {
		fg = dangerColor
	}
	if b.Hovered() && !disabled {
		bg = ink.press
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).Border(0.5, ink.line).TextColor(fg)
	if disabled {
		b.Opacity(0.45)
	}
	pose := ui.Pose{}
	if b.Pressed() && !disabled {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).SingleLine()
	})
	return b
}

// choose is a select of a setting among labels, calling pick with the one
// chosen.
func (k *settingsKit) choose(key, label, chosen string, labels []string, pick func(i int)) {
	changed := k.a.valueSelect(k.context().Key(key), label, &chosen, labels)
	if changed {
		for i, l := range labels {
			if l == chosen {
				pick(i)
			}
		}
	}
}

// toggle is the switch of a setting, calling then as it changes.
func (k *settingsKit) toggle(key, label string, on *bool, disabled bool, then func()) {
	if settingSwitch(k.context().Key(key), on).Label(label).Disabled(disabled).Changed() {
		if then != nil {
			then()
		}
		k.a.changed()
	}
}

// settingsBody shows one category, keeping its scroll position between
// visits, or while the listener searches, what matches in all of them.
func (a *app) settingsBody(c *ui.Context) {
	tabs := settingsCategories
	k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false), plain: true, query: strings.ToLower(strings.TrimSpace(a.settingsView.query))}
	// Row callbacks may outlive this pass. Release the build context on return.
	defer func() { k.context = nil }()
	k.searching = k.query != ""
	key, scroll, label := any(a.settingsView.tab), &a.settingsView.scroll[a.settingsView.tab], tabs[a.settingsView.tab].label
	if k.query != "" {
		key, scroll, label = "search", &a.settingsView.searchScroll, "搜索"
	}
	// Clear of the pane's round corners, above and below, where its
	// scroll bar would stand out past them.
	margin := float32(22)
	if settingsShort(c) {
		margin = 10
	}
	viewport := ui.Box(c.Key("settings-viewport")).Grow(1).Shrink(1).MinWidth(0).Margin(margin, 0, margin, 0)
	viewport.Draw(func(p *ui.Painter, r ui.Rect) { a.settingsView.viewTop = r.Y })
	// Keep settings text on the final target. An edge Effect resamples the
	// entire viewport, softening even the text well outside its fade band.
	viewport.Children(func() {
		right := float32(30)
		if a.settingsView.tab == settingsAccount && !k.searching {
			right = 40
		}
		page := ui.Scroll(c.Key(key)).Label(label+"设置项").TrackScroll(scroll).Fill().Padding(4, right, 12, 26)
		if a.motion != motionOff {
			// The category before goes at once, nearly: the next comes in
			// over where it was.
			page.Transition(ui.ElementTransition{Animation: &settingsLeave, Exit: &ui.Motion{}})
		}
		// Not as the settings open: they come in whole.
		swap := a.motion != motionOff && !a.dialogScaling
		if swap {
			// The scroll only fades, its clip where it is: moved, a clip
			// is drawn on the CPU, and the whole page with it.
			a.enterAfterPaint(page, ui.Pose{Fade: 1}, motionSwap)
		}
		body := func() {
			if k.query == "" {
				cat := tabs[a.settingsView.tab]
				col := ui.Column(c.Key(a.settingsView.tab))
				if swap {
					// What it holds rises, only moved: a move the renderer
					// folds into where it draws.
					a.enterAfterPaint(col, ui.Pose{Y: 8}, motionSwap)
				}
				col.Children(func() {
					if !(a.settingsView.tab == settingsMyAccount && a.privateCloud.myDevicesSubpage) {
						ui.Text(c, cat.label).FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
					}
					a.settingsPage(k, a.settingsView.tab)
				})
				return
			}
			ui.Text(c, "搜索结果").FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
			found := false
			for _, cat := range a.settingsCategoryOrder() {
				if tabs[cat].label == "" || k.count(func() { a.settingsPage(k, cat) }) == 0 {
					continue
				}
				found = true
				ui.Column(c.Key(cat)).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(22, 0, -10, 4).Children(func() {
						ui.Box(c).Size(22, 22).Radius(8).Center().Shrink(0).Background(k.ink.hover).Children(func() {
							ui.Icon(c, tabs[cat].icon).Size(14, 14).TextColor(k.ink.muted)
						})
						ui.Text(c, tabs[cat].label).FontSize(16).FontWeight(700)
					})
					a.settingsPage(k, cat)
				})
			}
			if !found {
				ui.Column(c).Padding(80, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSearch).Size(28, 28).TextColor(k.ink.faint)
					ui.Text(c, "没有找到「"+strings.TrimSpace(a.settingsView.query)+"」相关的设置").FontSize(14).TextColor(k.ink.muted)
				})
			}
		}
		page.Children(func() {
			body()
			if a.previewPinned() {
				// Scrolled past, Now Playing in small stays at the top of
				// the view, where it stood as it reached it, over the
				// settings passing under it: a scroll's absolute child
				// stays where it is in it. In the scroll, not over it, so
				// that the wheel over it scrolls the page.
				ui.Column(c.Key("np-preview-pin")).Absolute().Top(0).Left(26).Right(30).Children(func() { a.nowPlayingPreview(c, true) })
			}
		})
	})
}

// settingsPage is the groups of a category.
func (a *app) settingsPage(k *settingsKit, category settingsCategory) {
	switch category {
	case settingsAccount:
		a.settingsSourcesPage(k)
	case settingsPlayback:
		a.settingsPlaybackPage(k)
	case settingsNowPlaying:
		a.settingsNowPlayingPage(k)
	case settingsLyrics:
		a.settingsLyricsPage(k)
	case settingsAppearance:
		a.settingsAppearancePage(k)
	case settingsHome:
		a.cloudSettings(k)
	case settingsStorage:
		a.settingsStoragePage(k)
	case settingsSystem:
		a.settingsSystemPage(k)
	case settingsAbout:
		a.settingsAboutPage(k)
	case settingsMyAccount:
		a.settingsMyAccountPage(k)
	}
}

func (a *app) settingsPlaybackPage(k *settingsKit) {
	c, s := k.context(), &a.settings
	k.group("音质与声音", func() {
		k.row("音量均衡", "根据歌曲响度调整音量，让每首歌听起来一样响", func() {
			k.toggle("normalize", "音量均衡", &s.Normalize, false, func() { a.pl.SetVolume(a.volume) })
		})
		// Smart, how far it goes is the row's value; otherwise what it is,
		// its tooltip.
		transitionRow, desc := k.row, "一首歌放完、接上下一首的方式，只对歌曲生效；开启后手动切歌也会短暂淡入淡出"
		if s.transition() == transitionSmart && a.smartLevel() != "" {
			transitionRow, desc = k.stateRow, a.smartLevel()
		}
		transitionRow("歌曲过渡", desc, func() {
			i := s.transition()
			if k.pickTips("transition", &i, []string{
				"一首放完再放下一首",
				"每首歌快结束时渐渐变轻，下一首渐渐响起",
				"像 DJ 一样接歌：先听两首歌的节奏和结尾，再自动决定是在鼓点上直接切过去，还是慢慢叠过去；两首速度接近时会对齐鼓点。不会盖住最后一句歌词，专辑里连着的歌照原样播放",
			}, "关闭", "淡入淡出", "智能混音") {
				s.setTransition(i)
				a.changed()
				a.useAutomix()
			}
		})

		if !independent {
			a.automixRow(k, s.transition() == transitionSmart)
			k.sub("使用完全体", "打开后，换歌前后约两分钟，后台会额外占用 400 MB～1 GB 内存", s.transition() == transitionSmart && a.automixReady(), func() {
				k.toggle("automix-use", "使用完全体", &s.AutomixUse, false, a.useAutomix)
			})
			k.sub("鼓点加花", "换歌前，上一首的鼓越敲越密、越来越快，在下一首进来的那一刻落下", a.automixInUse(), func() {
				k.toggle("build-up", "鼓点加花", &s.BuildUp, false, nil)
			})
		}
		k.sub("淡入淡出时长", "两首歌最多重叠的时间；歌很短时会缩短，不超过一首的四分之一", s.transition() == transitionFade, func() {
			labels := make([]string, len(crossfadeChoices))
			chosen := ""
			for i, n := range crossfadeChoices {
				labels[i] = fmt.Sprintf("%d 秒", n)
				if n == a.crossfadeSec() {
					chosen = labels[i]
				}
			}
			k.choose("crossfade-sec", "淡入淡出时长", chosen, labels, func(i int) {
				s.CrossfadeSec = crossfadeChoices[i]
				a.changed()
			})
		})
		// On, the preset is the row's value; off, what it is, its tooltip.
		effectsRow, desc := k.row, "均衡器与预设音效，对所有歌曲生效"
		if s.Effects.On {
			effectsRow, desc = k.stateRow, a.presetLabel()
		}
		effectsRow("音效", desc, func() {
			if settingSwitch(c.Key("effects-on"), &s.Effects.On).Label("开启音效").Changed() {
				a.effectsChanged()
			}
		})
		k.sub("均衡器与预设", "", true, func() {
			if b := k.button("effects-open", "调节…", nil, false, false); b.Clicked() {
				a.growFrom("effects", b, 14)
				a.openEffects()
			}
		})
		a.outputRow(c, k.row)
		a.exclusiveRow(k)
	})
	k.group("播放方式", func() {
		k.row("单击歌曲时", "替换列表：播放这首歌所在的整个列表；插播：这首歌插到正在播放的歌后面马上播放，原来的列表不变。搜索结果里的歌总是插播，页头的「播放全部」总是替换列表", func() {
			i := int(b2f(s.ClickAdds))
			if k.pick("click-adds", "单击歌曲时", &i, "替换列表", "插播") {
				s.ClickAdds = i == 1
				a.changed()
			}
		})
		// How long is left is the row's value; set none, what it does is
		// its description.
		sleepRow := k.row
		if a.sleep.minutes != 0 || !a.sleep.at.IsZero() {
			sleepRow = k.stateRow
		}
		a.sleepRow(c, sleepRow)
		if !independent {
			a.podcastSpeedRow(c, k.row)
		}
		k.row("标出副歌", "根据歌词重复的段落推测副歌，在进度条上用浅色标出，鼠标停在上面显示时间", func() {
			k.toggle("chorus-marks", "在进度条上标出副歌", &s.ChorusMarks, false, nil)
		})
	})
	if !independent && a.captionsShown() {
		k.group("播客字幕", func() { a.captionSettings(k) })
	}
}

// scaleChoices are sizes of lyrics, from small to large, in tenths.
func scaleChoices(from, to int) (labels []string, values []float64) {
	for v := from; v <= to; v += 10 {
		labels = append(labels, fmt.Sprintf("%d%%", v))
		values = append(values, float64(v)/100)
	}
	return labels, values
}

// scaleLabel names a size of scaleChoices, 0 being 1.
func scaleLabel(v float64) string {
	if v <= 0 {
		v = 1
	}
	return fmt.Sprintf("%d%%", int(math.Round(v*10))*10)
}

// settingsThemeGroup chooses the theme and its colors.
func (a *app) settingsThemeGroup(k *settingsKit) {
	c, ink, s := k.context(), k.ink, &a.settings
	k.group("主题", func() {
		k.row("外观", "浅色、深色，或跟着系统切换", func() {
			modes := []string{"light", "dark", "system"}
			i := 0
			for k, m := range modes {
				if m == s.Appearance {
					i = k
				}
			}
			if k.pickIcons("appearance", &i, []*ui.SVG{iconSun, iconMoon, iconMonitor}, "浅色", "深色", "跟随系统") {
				// The new theme grows out of the segment chosen: the choice
				// is the setting's at once, the theme the window's once the
				// window as it was is kept (applyAppearance, in changed).
				s.Appearance = modes[i]
				a.revealTheme(a.mk.segAt, a.changed)
			}
		})
		// One row for where the accent comes from: a color of ours, the
		// desktop's, the cover's or one of the listener's own, a swatch
		// each, the one chosen ringed.
		k.row("主题色", "窗口和侧栏的底色、按钮与高亮都跟着它；也可以"+onSystem("跟随", "主题色")+"、当前歌曲的封面，或自己调一个颜色", func() {
			dark := c.Theme().Dark
			base := paletteFor(c.Theme())
			cover := s.AccentCover
			accents := ui.Row(c.Key("accents")).Gap(2).AlignItems(ui.Center)
			if a.settingsNarrow(c) {
				accents.Wrap()
			}
			accents.Children(func() {
				for _, ac := range accentColors {
					fill := base.accent
					if ac.hex != "" {
						fill = accentFor(ui.Hex(ac.hex), dark)
					}
					if a.accentSwatch(c.Key("accent-"+ac.id), ink, "主题色："+ac.label, !cover && s.Accent == ac.hex, func(b ui.Element) { b.Background(fill) }) {
						s.Accent, s.AccentCover = ac.hex, false
						a.changed()
					}
				}
				ui.Box(c.Key("accent-rule")).Size(1, 16).Margin(0, 6).Background(ink.line)
				if a.sysAccent != "" || s.Accent == accentSystem {
					sys := base.accent
					if a.sysAccent != "" {
						sys = accentFor(ui.Hex(a.sysAccent), dark)
					}
					if a.accentSwatch(c.Key("accent-system"), ink, onSystem("跟随", "主题色"), !cover && s.Accent == accentSystem, func(b ui.Element) {
						b.Background(sys).Center().Children(func() { ui.Icon(c, iconMonitor).Size(11, 11).TextColor(white) })
					}) {
						s.Accent, s.AccentCover = accentSystem, false
						a.changed()
					}
				}
				art := ""
				if tr := a.pl.Current(); tr != nil {
					art = tr.Album.PicURL
				}
				if a.accentSwatch(c.Key("accent-cover"), ink, "跟随当前歌曲的封面", cover, func(b ui.Element) {
					if art == "" {
						b.Background(ink.hover).Center().Children(func() { ui.Icon(c, iconDisc).Size(12, 12).TextColor(ink.muted) })
						return
					}
					b.Children(func() { a.coverFill(c, art, 60, 11) })
				}) {
					s.AccentCover = !cover
					a.changed()
				}
				own := s.Accent != "" && s.Accent != accentSystem
				for _, ac := range accentColors {
					if ac.hex == s.Accent {
						own = false
					}
				}
				var at ui.Rect
				if a.accentSwatch(c.Key("accent-custom"), ink, "自定义主题色", !cover && own, func(b ui.Element) {
					at = b.Bounds()
					b.Draw(func(pt *ui.Painter, r ui.Rect) { colorWheel(pt, r) })
				}) {
					a.growFromRect("accent", at, at.H/2) // the picker flies out of the wheel
					draft := base.accent
					if hex := a.chosenAccent(); hex != "" {
						draft = ui.Hex(hex)
					}
					a.settingsView.accentDraft = accentPick{open: true, color: draft}
					a.redraw()
				}
			})
		})
		// The app's icon as it runs: a preview of each, the one chosen
		// ringed. The listener's own asks for a picture, and for another
		// once it is the one chosen.
		where := "任务栏"
		if runtime.GOOS == "darwin" {
			where = "程序坞"
		}
		k.row("应用图标", "Cloudy 开着时"+where+"里的图标，跟着浅色、深色换配色；桌面和开始菜单里的快捷方式不变", func() {
			dark := c.Theme().Dark
			ui.Row(c.Key("icons")).Gap(4).AlignItems(ui.Center).Children(func() {
				for _, l := range iconLooks {
					on := s.IconLook == l.id
					var bmp *ui.Bitmap
					label := "应用图标：" + l.label
					tip := label
					if l.id == "custom" {
						_, bmp = readCustomIcon(a.customIconAt)
						switch {
						case bmp == nil:
							label = "选一张图片做应用图标"
						case on:
							label = "换一张图片做应用图标"
						}
						tip = label + "\n" + customIconTip
					} else {
						bmp = brandBitmap(l.id, dark)
					}
					if a.iconSwatch(c.Key("icon-"+l.id), ink, label, tip, on, bmp) {
						if l.id == "custom" && (bmp == nil || on) {
							a.pickCustomIcon()
							continue
						}
						s.IconLook = l.id
						a.changed()
					}
				}
			})
		})
		a.gradientRows(k)
	})
}

// accentSwatch is a swatch of the accent row: a round of 22, filled by
// fill, ringed 3 out while it is chosen and lifting a little under the
// pointer. It reports a click.
func (a *app) accentSwatch(c *ui.Context, ink paneInk, label string, on bool, fill func(dot ui.Element)) bool {
	// The ring is the swatch's outline, 2 wide, leaving 2 between it and
	// the round: both laid out in the swatch and moved by its pose, so
	// they stay on one center at any scale.
	const box, dot = 30, 22
	b := actionBase(c).Size(box, box).Radius(999).Center().Label(label).Tooltip(label)
	ring := b.AnimateTo("ring", b2f(on), motionHover)
	pose := ui.Pose{}
	if b.Hovered() && !on {
		pose.Scale = 1.08
	}
	b.AnimatePose(a.pressedLift(b, pose), motionHover)
	b.Children(func() {
		if ring > 0.01 {
			ui.Box(c.Key("ring")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(999).Border(2, ink.text.Alpha(ring)).PassThrough()
		}
		d := ui.Box(c.Key("dot")).Size(dot, dot).Radius(999).Border(0.5, ink.line)
		fill(d)
	})
	return b.Clicked()
}

// iconSwatch is a preview of an app icon: the icon at 26, ringed while it
// is chosen and lifting a little under the pointer, or a plus where there
// is no picture yet. It reports a click.
func (a *app) iconSwatch(c *ui.Context, ink paneInk, label, tip string, on bool, bmp *ui.Bitmap) bool {
	const box, icon = 34, 26
	b := actionBase(c).Size(box, box).Radius(8).Center().Label(label).Tooltip(tip)
	ring := b.AnimateTo("ring", b2f(on), motionHover)
	pose := ui.Pose{}
	if b.Hovered() && !on {
		pose.Scale = 1.08
	}
	b.AnimatePose(a.pressedLift(b, pose), motionHover)
	b.Children(func() {
		if ring > 0.01 {
			ui.Box(c.Key("ring")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(8).Border(2, ink.text.Alpha(ring)).PassThrough()
		}
		if bmp == nil {
			ui.Box(c.Key("none")).Size(icon-2, icon-2).Radius(8).Background(ink.hover).Center().Children(func() {
				ui.Icon(c, iconPlus).Size(12, 12).TextColor(ink.muted)
			})
			return
		}
		ui.Image(c.Key("icon"), bmp).Size(icon, icon).Fit(ui.Contain)
	})
	return b.Clicked()
}

func openInFileManagerLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return "在访达中打开"
	case "windows":
		return "在资源管理器中打开"
	default:
		return "在文件管理器中打开"
	}
}

func cmdKeyName() string {
	if runtime.GOOS == "darwin" {
		return "⌘"
	}
	return "Ctrl"
}

func (a *app) settingsStoragePage(k *settingsKit) {
	s := &a.settings
	openLabel := openInFileManagerLabel()
	k.group("下载", func() {

		folder := a.downloadFolder()
		tip := "下载文件夹：" + folder

		k.row("存放位置", tip, func() {
			k.menu("download-folder", "下载文件夹", shortPath(folder), []string{openLabel, "更改位置…"}, func(i int) {
				if i == 0 {
					a.openDownloadFolder()
				} else {
					a.pickDownloadFolder()
				}
			})
		})

	})
	k.group("本地音乐", func() {
		for _, dir := range s.LocalFolders {
			dir := dir
			k.row(filepath.Base(dir), dir, func() {
				k.actionMenu("local-"+dir, "本地文件夹："+dir, shortPath(dir), []string{openLabel, "从本地音乐移除"}, true, func(i int) {
					if i == 0 {
						mygo.Shell.OpenPath(dir)
					} else {
						a.removeLibraryFolder(dir)
					}
				})
			})
		}
		k.addRow("local-add", "添加文件夹", a.pickLibraryFolder)

	})
	k.group("缓存", func() {
		k.cacheMeter("song-cache", "在线播放", a.cacheUsed, s.CacheMB, k.a.pal.accent, a.clearCache)
		if a.art.disk != nil {
			k.cacheMeter("other-cache", "图片", a.otherUsed, s.OtherCacheMB, k.ink.muted, a.clearOtherCache)
		}

	})
}

// shortPath is a folder as a row's value says it: its last two names, the
// whole of it in the row's tooltip and its menu.
func shortPath(dir string) string {
	var parts []string
	for _, p := range strings.FieldsFunc(filepath.Clean(dir), func(r rune) bool { return r == '\\' || r == '/' }) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if n := len(parts); n > 2 {
		parts = parts[n-2:]
	}
	return strings.Join(parts, " › ")
}

// cacheMeter is a cache's row: how much of its room it takes, lit as the
// segments of a level meter, what that comes to, and 清除, which asks again.
func (k *settingsKit) cacheMeter(key, label string, used int64, limitMB int, lit ui.Color, clear func()) {
	if !k.match(label+"缓存", "已用", "清除") {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.context(), k.ink
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	words := cacheAmount(used) + " / " + cacheAmount(int64(limitMB)<<20)
	switch {
	case used < 0:
		words = "正在计算…"
	case limitMB == 0:
		words = cacheAmount(used) + "，已关闭"
	}
	ui.Row(c.Key(key)).Padding(4, 12, 4, 16).Gap(16).MinHeight(48).AlignItems(ui.Center).
		Draw(func(p *ui.Painter, b ui.Rect) {
			if !first {
				p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 32, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Text(c, label).FontSize(14).Width(64).SingleLine().Shrink(0)
			ui.Box(c.Key("meter")).Grow(1).Shrink(1).MinWidth(96).Height(14).Label(label + "缓存 " + words).
				Draw(func(p *ui.Painter, r ui.Rect) {
					const n, gap = 48, 2
					w := (r.W - gap*(n-1)) / n
					on := 0
					if used > 0 && limitMB > 0 {
						on = int(math.Ceil(float64(used) / float64(int64(limitMB)<<20) * n))
						on = max(1, min(on, n))
					}
					for i := range n {
						col := ink.press
						if i < on {
							col = lit
						}
						p.Fill(ui.Rect{X: r.X + float32(i)*(w+gap), Y: r.Y, W: w, H: r.H}, col, w/2)
					}
				})
			// As wide in each row, for the meters to be as long.
			ui.Row(c).Width(128).Shrink(0).Justify(ui.End).Children(func() {
				ui.Text(c, words).FontSize(13).FontFeatures("tnum").TextColor(ink.muted).SingleLine()
			})
			k.confirm(key+"-clear", "清除", used <= 0, clear)
		})
}

// cacheAmount says n bytes as the cache rows do: 76 MB, 1.2 GB, 2 GB.
func cacheAmount(n int64) string {
	if n >= 1<<30 {
		if g := float64(n) / (1 << 30); g == math.Trunc(g) {
			return fmt.Sprintf("%d GB", int(g))
		} else {
			return fmt.Sprintf("%.1f GB", g)
		}
	}
	return fmt.Sprintf("%d MB", max(n, 0)>>20)
}

func (a *app) settingsSystemPage(k *settingsKit) {
	s := &a.settings
	hideLabel, loginDesc, closeDesc := traySettingsText(runtime.GOOS, a.tray != nil)
	a.shortcutsGroup(k)
	k.group("启动", func() {
		login := a.openAtLogin()
		k.row("开机时启动", onSystem("登录", "后自动打开 Cloudy"), func() {
			on := login
			if settingSwitch(k.context().Key("open-at-login"), &on).Label("开机时启动").Changed() {
				a.setOpenAtLogin(on)
			}
		})
		if login || k.searching {
			k.rowOf(settingRow{label: hideLabel, desc: loginDesc, sub: true, detail: a.tray == nil}, func() {
				k.toggle("start-hidden", "开机启动时"+hideLabel, &s.StartHidden, false, nil)
			})
		}
	})
	k.group("窗口", func() {
		if runtime.GOOS == "darwin" {
			dockDesc := "关掉后只留顶部菜单栏图标：窗口开着也不在程序坞和 Command-Tab 里，也没有 Cloudy 的菜单栏（⌘Q 不可用），从菜单栏图标打开窗口或退出"
			missing := a.tray == nil && showsTray(*s)
			if missing {
				dockDesc = "菜单栏图标不可用，当前保留程序坞图标。重新打开 Cloudy 后再试"
			}
			k.rowOf(settingRow{label: "在程序坞（Dock）中显示", desc: dockDesc, detail: missing}, func() {
				showInDock := s.AppIcon != "menubar"
				k.toggle("show-in-dock", "在程序坞（Dock）中显示", &showInDock, false, func() {
					s.AppIcon = "menubar"
					if showInDock {
						s.AppIcon = "dock-and-menubar"
					}
					a.applyTray()
					a.syncDock()
				})
			})
		}
		k.rowOf(settingRow{label: "点击关闭按钮时", desc: closeDesc, detail: a.tray == nil}, func() {
			i := int(b2f(s.CloseQuits))
			if k.pick("close-action", "点击关闭按钮时", &i, hideLabel, "退出") {
				s.CloseQuits = i == 1
				a.changed()
			}
		})
		k.row("重置窗口位置", "桌面歌词和迷你窗口回到主屏幕的默认位置，找不到它们时用", func() {
			if k.button("reset-spots", "重置", nil, false, false).Clicked() {
				a.resetFloatSpots()
				a.say("reset-spots", "桌面歌词和迷你窗口已回到默认位置")
			}
		})
	})
	// Only on macOS, the one with a notch player (#375): its greeting turns
	// it on, and here it is turned off.
	if a.notch != nil {
		k.group("刘海播放器", func() {
			k.row("显示刘海播放器", "像灵动岛一样，指针在屏幕顶部的刘海处停一下，展开迷你播放器", func() {
				k.toggle("notch", "显示刘海播放器", &s.Notch, false, nil)
			})
			k.sub("播放时显示封面和波形", "显示在刘海两侧，可能遮挡刘海旁的菜单栏图标", s.Notch, func() {
				k.toggle("notch-activity", "播放时显示封面和波形", &s.NotchActivity, false, nil)
			})
			k.sub("在没有刘海的屏幕上常驻", "关闭时，把指针推到屏幕顶部中央才会出现，不遮挡菜单栏", s.Notch, func() {
				k.toggle("notch-virtual", "在没有刘海的屏幕上常驻", &s.NotchVirtual, false, nil)
			})
		})
	}
	surface, progressDesc := desktopProgressText(runtime.GOOS)
	k.group(surface+"与系统媒体", func() {
		label := surface + "播放进度"
		k.rowOf(settingRow{label: label, desc: progressDesc, keywords: "任务栏播放进度", detail: runtime.GOOS != "windows"}, func() {
			k.toggle("taskbar-progress", label, &s.TaskbarProgress, false, a.syncProgress)
		})
		choices := []string{"标准", "高清", "原图"}
		sizes := []int{600, 1080, -1}
		chosen := choices[0]
		for i, n := range sizes {
			if s.MediaCover == n {
				chosen = choices[i]
			}
		}
		k.row("系统媒体封面", "系统媒体控件、壁纸和小组件使用的封面。标准最长边 600 像素，高清 1080 像素，原图保留原始分辨率", func() {
			k.choose("media-cover", "系统媒体封面清晰度", chosen, choices, func(i int) {
				s.MediaCover = sizes[i]
				a.changed()
				a.useMediaCover(true)
			})
		})
	})
}

func (a *app) settingsAboutPage(k *settingsKit) {
	s := &a.settings
	meta := appBuildMeta()
	k.group("", func() {
		k.block("软件信息 版本 当前版本 检查更新 源码 原项目 开源 构建 提交 架构 平台 复制版本信息 "+meta.searchText(), func() { a.aboutCard(k) })
	})
	if a.updates {
		k.group("更新", func() {
			last := "尚未检查"
			if s.UpdateChecked > 0 {
				last = relativeTime(time.Unix(s.UpdateChecked, 0), time.Now())
			}
			k.stateRow("上次检查", last, func() {})
			k.row("自动检查更新", "启动后及运行期间每天检查一次新版本", func() {
				k.toggle("update-checks", "自动检查更新", &s.UpdateChecks, false, nil)
			})
			// Installing in the background goes with the checks,
			// which find what it installs.
			k.sub("自动安装更新", "后台发现新版本时直接装好，下次打开软件时生效；手动检查仍会先问你", s.UpdateChecks, func() {
				k.toggle("update-downloads", "自动安装更新", &s.UpdateInstall, false, nil)
			})

		})
	}
	k.group("版本与兼容范围", func() {
		k.stateRow("桌面客户端", meta.desktopLabel(), func() {
			if k.button("copy-version", "复制版本信息", iconCopy, false, false).Clicked() {
				if err := copyText(a.aboutCopyText(meta)); err == nil {
					a.say("about", "已复制版本信息")
				} else {
					a.say("about", "无法复制到剪贴板")
				}
			}
		})
		k.stateRow("构建与平台", meta.buildLabel(), func() {})
		k.stateRow("私人云服务", "cloudyd 1.1.0 · 兼容客户端 ≥ 1.0.0", func() {})
		k.stateRow("音源扩展包", "sourcepack v1 / v2 · minClient ≤ 1.0.0", func() {})
		bridgeVer := "按需本机管理 (http-v1)"
		if a.bridge.version != "" {
			bridgeVer = "cloudy-sources-bridge " + a.bridge.version + " (http-v1)"
		}
		k.stateRow("本机桥接组件", bridgeVer, func() {})
	})
}

// settingSlider is a slider of a setting, from 0 to 1, with how far it is
// said beside it. It keeps the settings as the pointer lets go, rather than
// at each step of a drag, and reports whether the value changed on this frame.
func (a *app) settingSlider(c *ui.Context, label string, v *float64, on bool, ink paneInk) bool {
	opacity := float32(1)
	if !on {
		opacity = 0.4
	}
	changed := false
	ui.Row(c).Gap(10).AlignItems(ui.Center).Opacity(opacity).Children(func() {
		s := ui.SliderBase(c.Key("slider"), v, 0, 1).Width(200).Height(22).Step(0.01).Label(label).Disabled(!on).Cursor(ui.CursorPointer)
		if s.Changed() {
			changed = true
			a.settingsView.dirtySlider = label
			a.redraw()
		}
		held := s.Pressed()
		if a.settingsView.dirtySlider == label && !held {
			a.settingsView.dirtySlider = ""
			if err := a.settings.save(); err != nil {
				a.say("settings", "保存设置失败，请检查目录写入权限")
			}
		}
		thick := float32(4)
		if s.Hovered() || held {
			thick = 5
		}
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		at, accent := float32(*v), a.pal.accent
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, ink.press, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*at), H: thick}, accent, thick/2)
			const knob = 18
			k := ui.Rect{X: r.X + (r.W-knob)*at, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
			p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(k, white, knob/2)
		})
		ui.Text(c, fmt.Sprintf("%d%%", int(*v*100+0.5))).FontSize(12).FontFeatures("tnum").TextColor(ink.muted).Width(36).TextAlign(ui.End)
	})
	return changed
}

// searching reports whether the settings show what a search found.
func (v *settingsView) searching() bool { return strings.TrimSpace(v.query) != "" }
