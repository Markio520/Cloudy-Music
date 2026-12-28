package app

import (
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
)

// The icons of a row's buttons.
var (
	iconRowDownload   = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 7.5v8"/><path d="m8.5 12.5 3.5 3.5 3.5-3.5"/>`)
	iconRowDownloaded = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="m8 12.4 2.8 2.8 5.2-5.6"/>`)
	iconRowAdd        = strokeIcon(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/><path d="M12 8.5v7"/><path d="M8.5 12h7"/>`)
	// iconBarAdd is iconRowAdd for the player bar, its lines on whole units
	// so that crisp draws them on whole pixels at 150 % (TestBarToolsCrisp).
	iconBarAdd = strokeIcon(`<rect x="4" y="4" width="16" height="16" rx="4.5"/><path d="M12 8v8"/><path d="M8 12h8"/>`)
)

// rowActsSize is how large a row's icons are, and rowActsW how wide its
// three buttons are together: each the icon and 12 round it, 2 apart.
const (
	rowActsSize = 16
	rowActsW    = 3*(rowActsSize+12) + 2*2
)

// rowActsFit reports whether a page w wide has room for a row's buttons.
func rowActsFit(w float32) bool { return w >= 640 }

// rowActsHeld reports whether a menu one of tr's row's buttons opened is
// open: the row keeps them, and its hover.
func (a *app) rowActsHeld(tr *model.Track) bool {
	return a.menu.open && a.more.rowActs == tr.ID && tr.ID != 0
}

// Build controls only while a row or its menu is active.
func (a *app) rowActs(c *ui.Context, tr *model.Track, pid int64) {
	p := a.pal
	width := float32(rowActsW)
	acts := ui.Row(c.Key("acts")).Width(width).Shrink(0).Margin(0, 10, 0, 0).Gap(2).AlignItems(ui.Center).Justify(ui.End)
	ink := p.muted
	song := *tr
	// A right click on one of them is on the row: its menu.
	menu := func(b ui.Element) ui.Element {
		a.songContext(b, tr, pid) // the row itself, which tells copies apart
		return b
	}
	acts.Children(func() {
		canDownload := canDownloadTrack(*tr)
		if path := a.downloadedSongPath(tr); path != "" {
			if menu(iconButton(c.Key("downloaded"), iconRowDownloaded, rowActsSize, p.accent, "已下载")).Tooltip("已下载 · 在文件夹中显示").Clicked() {
				a.showDownloaded(path)
			}
		} else if canDownload {
			b := menu(iconButton(c.Key("download"), iconRowDownload, rowActsSize, ink, "下载")).Tooltip("下载")
			if b.Clicked() {
				a.downloadIndependent(song)
			}
		}
		add := menu(iconButton(c.Key("add"), iconRowAdd, rowActsSize, ink, "添加到歌单")).Tooltip("添加到歌单")
		if add.Clicked() {
			a.rowAddTo(add, song, pid)
		}

		more := menu(iconButton(c.Key("more"), iconMore, rowActsSize, ink, "更多")).Tooltip("更多")
		if more.Clicked() {
			a.more.rowActs = song.ID
			a.menuBelow(more, false, a.songActions(tr, pid), a.songHead(&song))
		}
	})
}

// downloadedSong reports whether tr is downloaded, its file in the
// downloads, using the lock-free O(1) index instead of per-frame os.Stat.
func (a *app) downloadedSong(tr *model.Track) bool {
	return a.downloadedSongPath(tr) != ""
}

func (a *app) downloadedSongPath(tr *model.Track) string {
	if tr.LocalPath != "" {
		if a.inDownloads(tr.LocalPath) {
			return tr.LocalPath
		}
		return ""
	}
	return a.downloadedFile(*tr)
}

// rowAddTo opens, under b, the playlists to add tr to, as 添加到歌单 of its
// menu lists them.
func (a *app) rowAddTo(b ui.Element, tr model.Track, pid int64) {

	for _, act := range a.playlistActions(&tr, pid) {
		if act.sub != nil {
			a.more.rowActs = tr.ID
			a.menuBelow(b, false, act.sub, a.songHead(&tr))
			return
		}
	}
}
