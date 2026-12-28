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
		a.localEmpty(c, "还没有添加本地音乐文件夹", "")
		return
	}
	tracks := a.lib.tracks
	if scanning, _, _ := a.scanningLibrary(); scanning && len(tracks) == 0 {
		a.libraryLoading(c)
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
		return diag + "。"
	default:
		return ""
	}
}

// libraryScanText says how far the reading of the folders has come.
func (a *app) libraryScanText(c *ui.Context) string {
	_, done, all := a.scanningLibrary()
	c.After(300 * time.Millisecond)
	if all == 0 {
		return "正在读取本地音乐…"
	}
	return fmt.Sprintf("正在扫描 %d / %d 首", done, all)
}

func (a *app) libraryLoading(c *ui.Context) {
	a.emptyPage(c, func() {
		a.emptyState(c, iconFolder, a.libraryScanText(c), "", func() {
			if a.lib.scanning != 0 {
				a.libraryScanButton(c, true)
			}
		})
	})
}

func (a *app) libraryScanButton(c *ui.Context, words bool) {
	if a.lib.scanning != 0 {
		if a.wordPill(c.Key("stop-scan"), iconX, "停止扫描", words).Clicked() {
			a.stopLibraryScan()
		}
		return
	}
	if a.wordPill(c.Key("rescan"), iconReload, "重新扫描", words).Clicked() {
		a.rescanLibrary()
	}
}

func (a *app) stopLibraryScan() {
	a.cancelLibraryScan()
	a.lib.manualScan = false
	if len(a.lib.tracks) == 0 {
		a.lib.err = "扫描已停止，可重新扫描。"
	}
	a.say("local-scan", "已停止扫描，原有记录已保留")
	a.redraw()
}

func (a *app) rescanLibrary() {
	a.lib.manualScan = true
	a.scanLibraryLater()
}

// localEmpty says why the page lists nothing, and what to do.
func (a *app) localEmpty(c *ui.Context, title, body string) {
	if len(a.lib.offline) > 0 && a.lib.err != "" {
		title = "本地音乐暂时不可用"
	}
	p := a.pal
	a.emptyPage(c, func() {
		a.emptyState(c, iconFolder, title, body, func() {
			if pillButton(c.Key("add"), iconPlus, "添加文件夹", p.accent, p.onAccent).Clicked() {
				a.pickLibraryFolder()
			}
			if len(a.settings.LocalFolders) > 0 {
				a.localFoldersButton(c, true)
				a.libraryScanButton(c, true)
			}
		})
	})
}

// localHeader is the page as a playlist is (listHeader): a cover of its
// songs, what it says, and what plays it or changes its folders.
func (a *app) localHeader(c *ui.Context) {
	tracks := a.lib.tracks
	meta := fmt.Sprintf("%s · %d 个文件夹 · FLAC / WAV", sizeText(a.lib.totalBytes), len(a.settings.LocalFolders))
	if scanning, _, _ := a.scanningLibrary(); scanning {
		meta += " · " + a.libraryScanText(c)
	}
	warn := a.lib.err
	if warn == "" {
		warn = a.lib.stats.summary(len(a.lib.offline) > 0)
	}
	a.listHeader(c, listHead{
		title: "本地音乐", meta: meta, warn: warn,
		cover: a.lib.firstCover, tracks: tracks,
		buttons: func(c *ui.Context, words bool) {
			a.localFoldersButton(c, words)
			a.libraryScanButton(c, words)
		},
		rest: func() [][]menuAction {
			scan := menuAction{label: "重新扫描", icon: iconReload, do: a.rescanLibrary}
			if a.lib.scanning != 0 {
				scan = menuAction{label: "停止扫描", icon: iconX, do: a.stopLibraryScan}
			}
			return [][]menuAction{{{label: fmt.Sprintf("文件夹 %d", len(a.settings.LocalFolders)), icon: iconFolder, sub: a.localFolderMenu()}, scan}}
		},
	})
}

// localFoldersButton lists the library's folders, each to open or take out.
// words leaves it its words, as the buttons beside it.
func (a *app) localFoldersButton(c *ui.Context, words bool) {
	b := a.wordPill(c.Key("folders"), iconFolder, fmt.Sprintf("文件夹 %d", len(a.settings.LocalFolders)), words).
		Tooltip("管理本地音乐文件夹 · " + localFormatNotice)
	if b.Clicked() {
		a.menuBelow(b, false, a.localFolderMenu(), nil)
	}
}

func (a *app) localFolderMenu() [][]menuAction {
	var acts []menuAction
	for _, dir := range a.settings.LocalFolders {
		acts = append(acts, menuAction{label: dir, title: filepath.Base(dir), note: filepath.Dir(dir), icon: iconFolder,
			sub: [][]menuAction{{
				{label: "打开文件夹", icon: iconExternal, do: func() { mygo.Shell.OpenPath(dir) }},
				{label: "从本地音乐移除", icon: iconTrash, do: func() { a.removeLibraryFolder(dir) }},
			}}})
	}
	groups := [][]menuAction{acts}
	if len(a.lib.tracks) > 0 {
		groups = append(groups, []menuAction{{label: "添加文件夹…", icon: iconPlus, do: a.pickLibraryFolder}})
	}
	return groups
}
