package app

import (
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/player"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// Capture the selected song before a menu outlives the current row.
func (a *app) songActions(tr *model.Track, pid int64) [][]menuAction {
	song := *tr
	a.actingRow = a.rowAsked(tr, pid) + 1
	groups := a.songGroups(song, pid)
	a.actingRow = 0
	cur := a.pl.Current()
	sameCur := cur != nil && player.QueueIdentity(cur) == player.QueueIdentity(&song)
	if !sameCur && len(groups) > 0 && len(groups[0]) > 0 {
		// Keep groups[0][0] as "下一首播放", followed by unambiguous queue actions
		// so listeners can play immediately or append without replacing the queue.
		queueExtra := []menuAction{
			{label: "立即插播", icon: iconPlay, do: func() { a.playNowTrack(song) }},
			{label: "加入队尾", icon: iconQueue, do: func() { a.addToQueue([]model.Track{song}) }},
		}
		first := make([]menuAction, 0, len(groups[0])+len(queueExtra))
		first = append(first, groups[0][0])
		first = append(first, queueExtra...)
		first = append(first, groups[0][1:]...)
		groups[0] = first
	}
	return groups
}

// nextActions is 下一首播放 for song,
// or, for the song playing, 再听一遍: it plays once more as it ends, and a
// second press takes that back.
func (a *app) nextActions(song model.Track) []menuAction {
	cur := a.pl.Current()
	if cur == nil || player.QueueIdentity(cur) != player.QueueIdentity(&song) {
		return []menuAction{{label: "下一首播放", icon: iconNext, do: func() { a.playNext([]model.Track{song}) }}}
	}
	on := a.pl.Again()
	return []menuAction{{label: "再听一遍", icon: iconRepeat1, checked: on, do: a.toggleAgain}}
}

// withCoverAction adds saving the cover, in a group of its own, to the
// menus that have no download row to put it beside.
func (a *app) withCoverAction(groups [][]menuAction, tr *model.Track) [][]menuAction {
	if tr.Album.PicURL == "" {
		return groups
	}
	return append(groups, []menuAction{a.coverAction(tr)})
}

// playNowTrack plays song immediately after the current track without
// replacing the rest of the playing queue.
func (a *app) playNowTrack(song model.Track) {
	a.markCloudExtraDirty("queue")
	a.pl.PlayNow(song)
	a.say("queue", "正在插播："+song.Name)
	a.redraw()
}

// addToQueue appends tracks to the end of the playing queue without disturbing
// what is currently playing.
func (a *app) addToQueue(tracks []model.Track) {
	tracks, _ = queueEligible(tracks)
	if len(tracks) == 0 {
		a.say("queue", "所选歌曲暂时不可播")
		return
	}
	n := a.pl.AddToQueue(tracks)
	if n > 0 {
		a.markCloudExtraDirty("queue")
	}
	switch {
	case n == 0:
		a.say("queue", "已在播放队列中")
	case n == 1:
		a.say("queue", "已加入队尾："+tracks[0].Name)
	default:
		a.say("queue", fmt.Sprintf("已将 %d 首加入队尾", n))
	}
	a.redraw()
}

// playNext puts tracks right after the song playing, and says so.
func (a *app) playNext(tracks []model.Track) {
	tracks, skipped := queueEligible(tracks)
	if len(tracks) == 0 {
		a.say("queue", "所选歌曲暂时不可播")
		return
	}
	n := a.pl.PlayNext(tracks)
	if n > 0 {
		a.markCloudExtraDirty("queue")
	}
	switch {
	case n == 0:
		a.toast = "已经是下一首了"
	case n == 1:
		a.toast = "下一首播放：" + tracks[0].Name
	default:
		a.toast = fmt.Sprintf("已安排 %d 首在下一首播放", n)
	}
	if skipped > 0 {
		a.toast += fmt.Sprintf("，跳过 %d 首不可播", skipped)
	}
	a.redraw()
}

// songHead heads the menu of tr with what it is about.
func (a *app) songHead(tr *model.Track) func(c *ui.Context, ink paneInk) {
	return func(c *ui.Context, ink paneInk) {
		ui.Row(c).Height(58).Padding(0, 8, 0, 8).Gap(11).AlignItems(ui.Center).Children(func() {
			a.cover(c, tr.Album.PicURL, 96, 40, 8).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
				ui.Text(c, tr.ArtistNames()).FontSize(12).TextColor(ink.muted).SingleLine()
			})
		})
	}
}

// songMenu is three dots that open the menu of tr, over Now Playing. Its
// menu takes the theme, as the player bar's does: a dark glass in a light
// theme stood out (the user, 1.3.7-test.6).
func (a *app) songMenu(c *ui.Context, tr *model.Track, size float32, color ui.Color) ui.Element {
	return a.songMenuLabeled(c, tr, false, size, color, "更多")
}

// songMenuLabeled is songMenu with the name its button is known by: the
// player bar calls it details. onDark makes its menu dark whatever the
// theme; both take the theme now.
func (a *app) songMenuLabeled(c *ui.Context, tr *model.Track, onDark bool, size float32, color ui.Color, label string, extra ...[]menuAction) ui.Element {
	b := iconButton(c, iconMore, size, color, label)
	if b.Clicked() {
		// The details of what plays, which the sound effects shape too.
		playback := []menuAction{{label: "音效", icon: iconWave, note: a.effectsNote(), do: a.openEffects}}
		if cfg := a.sources.runtimeConfig(); cfg.Enabled && hasEnabledSource(cfg) {
			playback = append(playback, a.independentQualityAction())
		}
		groups := append([][]menuAction{playback}, extra...)
		a.menuBelow(b, onDark, append(groups, a.songActions(tr, 0)...), a.songHead(tr))
		return b

	}
	return b
}

// Only move controls into the menu when the bar has no room for them.
func (a *app) compactPlayerActions(noMode bool) []menuAction {
	desk := menuAction{label: "桌面歌词", icon: iconSubtitles, checked: a.settings.DeskLyrics, do: a.toggleDeskLyrics}
	if !noMode {
		return []menuAction{desk}
	}
	var modes []menuAction
	for _, mode := range []player.PlayMode{player.ModeOrder, player.ModeLoop, player.ModeOne, player.ModeShuffle} {
		modes = append(modes, menuAction{label: mode.Name(), icon: modeIcon(mode), checked: a.pl.Mode() == mode, do: func() {
			a.pl.SetMode(mode)
			a.say("mode", mode.Name())
		}})
	}
	return []menuAction{
		{label: "播放模式", icon: modeIcon(a.pl.Mode()), note: a.pl.Mode().Name(), sub: [][]menuAction{modes}},
		desk,
	}
}

// songContext opens the menu of tr, listed in pid if set, on a right click
// on el, what shows it.
func (a *app) songContext(el ui.Element, tr *model.Track, pid int64) {
	a.contextMenu(el, false, func() [][]menuAction { return a.songActions(tr, pid) }, a.songHead(tr))
}

// independentQualityAction changes the global source quality preference.
func (a *app) independentQualityAction() menuAction {
	cfg := a.sources.config
	type tier struct {
		label       string
		short       string
		minKbps     int
		preferLossy bool
		preferHiRes bool
	}
	tiers := []tier{
		{"不限（自动兼容）", "不限", 1, false, true},
		{"仅无损 / Hi-Res", "无损", 0, false, true},
		{"无损优先（320k+）", "无损优先", 320, false, true},
		{"极高（320k）", "320k", 320, true, false},
		{"较高（192k）", "192k", 192, true, false},
		{"标准（128k）", "128k", 128, true, false},
		{"流畅（64k）", "64k", 64, true, false},
	}
	note := "自定义"
	levels := make([]menuAction, 0, len(tiers))
	for _, t := range tiers {
		on := cfg.MinKbps == t.minKbps && !cfg.StrictLossless && cfg.PreferLossy == t.preferLossy && max(1, cfg.MinAACKbps) == t.minKbps && !cfg.RejectUnknown
		if t.minKbps == 0 {
			on = cfg.MinKbps == 0 || cfg.StrictLossless
		}
		if on {
			note = t.short
		}
		levels = append(levels, menuAction{
			label:   t.label,
			checked: on,
			do: func() {
				next := a.sources.config
				next.StrictLossless = t.minKbps == 0
				if !next.StrictLossless {
					next.MinKbps, next.MinAACKbps = t.minKbps, t.minKbps
					next.RejectUnknown = false
				}
				next.PreferLossy = t.preferLossy
				next.PreferHiRes = t.preferHiRes
				a.saveSources(next)
				a.toast = "已切换为 " + t.short + " 音质"
				a.pl.Requality()
			},
		})
	}
	return menuAction{label: "音质", icon: iconHeadset, note: "全局 · " + note, sub: [][]menuAction{levels}}
}
