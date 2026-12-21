package app

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const localFormatNotice = "支持 FLAC、WAV 无损音频（自动扫描子文件夹）"

// localPage lists the listener's own music, in the folders they chose, as
// a playlist is listed: searched, sorted, and by album or artist under
// titles of their own.
func (a *app) localPage(c *ui.Context) {
	a.loadLibrary(false)
	if len(a.settings.LocalFolders) == 0 {
		a.localEmpty(c, "还没有添加本地音乐文件夹",
			localFormatNotice+"。添加文件夹后，Cloudy 会按歌手、专辑整理，文件夹有变化时自动更新。")
		return
	}
	tracks := a.lib.tracks
	if scanning, _, _ := a.scanningLibrary(); scanning && len(tracks) == 0 {
		a.centered(c, a.libraryScanText(c), nil)
		return
	}
	if len(tracks) == 0 {
		a.localEmpty(c, "没有找到音乐", a.localEmptyMessage())
		return
	}
	a.toolRows(c, tracks, true, a.localHeader)
}

// localEmptyMessage explains why no playable tracks were found in configured
// folders without exposing raw filesystem paths.
func (a *app) localEmptyMessage() string {
	diag := a.lib.stats.summary(len(a.lib.offline) > 0)
	switch {
	case a.lib.err != "" && diag != "" && a.lib.stats.skippedFormat+a.lib.stats.skippedCorrupt > 0:
		return a.lib.err + " " + diag + "。"
	case a.lib.err != "":
		return a.lib.err
	case diag != "":
		return diag + "。" + localFormatNotice + "。"
	default:
		return "所选文件夹为空，未找到音频文件。" + localFormatNotice + "。"
	}
}

// libraryScanText says how far the reading of the folders has come.
func (a *app) libraryScanText(c *ui.Context) string {
	_, done, all := a.scanningLibrary()
	c.After(300 * time.Millisecond)
	if all == 0 {
		return "正在读取文件夹…"
	}
	return fmt.Sprintf("正在读取文件夹 %d/%d", done, all)
}

// localEmpty says why the page lists nothing, and what to do.
func (a *app) localEmpty(c *ui.Context, title, body string) {
	if len(a.lib.offline) > 0 && a.lib.err != "" {
		title = "本地音乐暂时不可用"
	}
	p := a.pal
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(14).Children(func() {
		ui.Icon(c, iconFolder).Size(56, 56).TextColor(p.faint)
		ui.Text(c, title).FontSize(15).FontWeight(600)
		if body != "" {
			ui.Text(c, body).FontSize(13).TextColor(p.muted).MaxWidth(560).TextAlign(ui.Center)
		}
		ui.Row(c).Wrap().GapX(10).GapY(8).Children(func() {
			if pillButton(c.Key("add"), iconPlus, "添加文件夹", p.accent, p.onAccent).Clicked() {
				a.pickLibraryFolder()
			}
			if len(a.settings.LocalFolders) > 0 {
				a.localFoldersButton(c, true)
				if pillButton(c.Key("rescan"), iconReload, "重新扫描", p.hover.Over(p.bg), p.text).Clicked() {
					a.lib.manualScan = true
					a.scanLibraryLater()
				}
			}
		})
	})
}

// localHeader is the page as a playlist is (listHeader): a cover of its
// songs, what it says, and what plays it or changes its folders.
func (a *app) localHeader(c *ui.Context) {
	tracks := a.lib.tracks
	var total time.Duration
	var size int64
	for i := range tracks {
		total += tracks[i].Length()
	}
	for _, it := range a.lib.items {
		size += it.Size
	}
	meta := fmt.Sprintf("%d 首 · %s · %s · %d 个文件夹 · FLAC / WAV", len(tracks), longTime(total), sizeText(size), len(a.settings.LocalFolders))
	if scanning, _, _ := a.scanningLibrary(); scanning {
		meta += " · " + a.libraryScanText(c)
	}
	warn := a.lib.err
	if warn == "" {
		warn = a.lib.stats.summary(len(a.lib.offline) > 0)
	}
	covers := listCovers(tracks)
	cover := ""
	if len(covers) > 0 {
		cover = covers[0]
	}
	a.listHeader(c, listHead{
		kind: "本地", title: "本地音乐", meta: meta, warn: warn,
		cover: cover, covers: covers, tracks: tracks,
		buttons: func(c *ui.Context, words bool) { a.localFoldersButton(c, words) },
		more: func() [][]menuAction {
			return [][]menuAction{{
				{label: "添加文件夹…", icon: iconPlus, do: a.pickLibraryFolder},
				{label: "重新扫描", icon: iconReload, do: func() {
					a.lib.manualScan = true
					a.scanLibraryLater()
					if scanning, _, _ := a.scanningLibrary(); scanning {
						a.say("local-scan", "正在重新读取本地音乐…")
					}
				}},
			}}
		},
	})
}

// localFoldersButton lists the library's folders, each to open or take out.
// words leaves it its words, as the buttons beside it.
func (a *app) localFoldersButton(c *ui.Context, words bool) {
	b := a.wordPill(c.Key("folders"), iconFolder, fmt.Sprintf("文件夹 %d", len(a.settings.LocalFolders)), words).
		Tooltip("管理本地音乐文件夹 · " + localFormatNotice)
	if !b.Clicked() {
		return
	}
	var acts []menuAction
	for _, dir := range a.settings.LocalFolders {
		acts = append(acts, menuAction{label: dir, title: filepath.Base(dir), note: filepath.Dir(dir), icon: iconFolder,
			sub: [][]menuAction{{
				{label: "打开文件夹", icon: iconExternal, do: func() { mygo.Shell.OpenPath(dir) }},
				{label: "从本地音乐移除", icon: iconTrash, do: func() { a.removeLibraryFolder(dir) }},
			}}})
	}
	a.menuBelow(b, false, [][]menuAction{acts, {{label: "添加文件夹…", icon: iconPlus, do: a.pickLibraryFolder}}}, nil)
}
