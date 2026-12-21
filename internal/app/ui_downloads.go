package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// downloadsPage lists the songs saved to disk, and what is on its way.
func (a *app) downloadsPage(c *ui.Context) {
	if !a.dl.loaded {
		a.loadDownloads(false)
	}
	tracks := a.downloadTracks()
	if a.dl.err != "" && len(tracks) == 0 && a.downloadQueueCount()+len(a.dl.queue.failed) == 0 {
		a.centered(c, a.dl.err, func() { a.loadDownloads(true) })
		return
	}
	if scanning, _, _ := a.scanningDownloads(); scanning && len(tracks) == 0 {
		a.centered(c, a.scanText(c), nil)
		return
	}
	if len(tracks) == 0 && a.downloadQueueCount()+len(a.dl.queue.failed) == 0 {
		a.downloadsEmpty(c)
		return
	}
	a.toolRows(c, tracks, true, a.downloadsHeader)
}

// scanText says how far the folder's reading has come, and asks for the
// frame that says the next.
func (a *app) scanText(c *ui.Context) string {
	_, done, all := a.scanningDownloads()
	c.After(300 * time.Millisecond)
	if all == 0 {
		return "正在读取文件夹…"
	}
	return fmt.Sprintf("正在读取文件夹 %d/%d", done, all)
}

// downloadArtURL is the cover of the newest song saved, or of the one
// arriving while there is no other.
func (a *app) downloadArtURL() string {
	if len(a.dl.items) > 0 {
		return a.dl.items[0].Track.Album.PicURL
	}
	if tr, ok := a.dl.queue.current(); ok {
		return tr.Album.PicURL
	}
	return ""
}

// downloadCovers are the cached covers the page can stack beside its title.
func (a *app) downloadCovers() []string {
	a.ensureDownloadStats()
	return a.dl.covers
}

// downloadsHeader is the page as a playlist is (listHeader): its newest
// cover, what it says, and what plays, shows or reads it.
func (a *app) downloadsHeader(c *ui.Context) {
	tracks := a.downloadTracks()
	meta := "保存在本机 · 无损原文件"
	if len(a.dl.items) > 0 {
		meta = fmt.Sprintf("保存在本机 · %d 首 · %s · %s", len(a.dl.items), longTime(a.downloadDuration()), sizeText(a.downloadBytes()))
	}
	if scanning, _, _ := a.scanningDownloads(); scanning {
		meta += " · " + a.scanText(c)
	}
	h := listHead{
		kind: "下载", title: "已下载", meta: meta,
		cover: a.downloadArtURL(), covers: a.downloadCovers(), tracks: tracks,
		buttons: func(c *ui.Context, words bool) {
			count := a.downloadQueueCount() + len(a.dl.queue.failed)
			if a.countPill(c.Key("queue"), iconQueue, "下载队列", count, words).Clicked() {
				a.openDownloadQueue()
			}
		},
		more: func() [][]menuAction {
			var groups [][]menuAction
			if len(a.dl.items) > 0 {
				groups = append(groups, []menuAction{{label: "批量删除", icon: iconTrash, do: a.startDownloadBatch}})
			}
			return append(groups, []menuAction{
				{label: "打开文件夹", icon: iconFolder, do: a.openDownloadFolder},
				{label: "更换文件夹…", icon: iconFolderSwap, do: a.pickDownloadFolder},
				{label: "重新扫描", icon: iconReload, do: a.rescanDownloads},
			})
		},
		below: a.downloadProgress,
	}
	if len(a.dl.items) == 0 {
		h.tracks = nil
	}
	if a.downloadBatchActive() {
		h.hint = "选择歌曲，完成后在下方删除"
	}
	a.listHeader(c, h)
}

// downloadProgress shows the song arriving, how far it has come, what waits
// behind it, and a direct retry bar when downloads failed.
func (a *app) downloadProgress(c *ui.Context) {
	p := a.pal
	q := &a.dl.queue
	tr, ok := q.current()
	done, size, waiting, cancel := q.done, q.size, len(q.waiting), a.cancelDownload
	failedCount := len(q.failed)
	firstFailReason := ""
	if len(q.failed) > 0 {
		firstFailReason = q.failed[0].reason
	}
	offlineActive := false
	for _, job := range a.offline.ordered() {
		if job.failed != "" {
			failedCount++
			if firstFailReason == "" {
				firstFailReason = job.failed
			}
			continue
		}
		if job.cancel == nil {
			waiting++
			continue
		}
		if ok {
			waiting++
			continue
		}
		tr, done, size, ok, offlineActive = job.track, job.done.Load(), job.size.Load(), true, true
		key := offlineKey(tr)
		cancel = func() {
			if a.removeOffline(key) {
				a.saveOffline()
				a.pumpOffline()
			}
		}
	}
	if !ok {
		if failedCount == 0 {
			return
		}
		msg := fmt.Sprintf("有 %d 首歌曲下载失败", failedCount)
		if failedCount == 1 && firstFailReason != "" {
			msg = "下载失败 · " + firstFailReason
		}
		ui.Row(c).Gap(8).Margin(6, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconDownload).Size(13, 13).TextColor(dangerColor)
			ui.Text(c, msg).FontSize(12).FontWeight(600).TextColor(dangerColor).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(msg)
			if pillButton(c.Key("download-retry-all"), iconReload, "全部重试", p.hover.Over(p.bg), p.text).Clicked() {
				if len(a.offline) > 0 {
					a.retryOffline("")
				}
				if len(a.dl.queue.failed) > 0 {
					a.retryDownloads()
				}
			}
			if pillButton(c.Key("download-open-queue"), nil, "查看队列", p.hover.Over(p.bg), p.text).Clicked() {
				a.openDownloadQueue()
			}
		})
		return
	}
	if offlineActive {
		c.After(150 * time.Millisecond)
	}
	share := float32(0)
	if size > 0 {
		share = min(float32(done)/float32(size), 1)
	}
	ui.Column(c).Gap(5).Margin(6, 0, 0, 0).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconDownload).Size(13, 13).TextColor(p.accent)
			ui.Text(c, "正在下载 · "+tr.Name).FontSize(12).FontWeight(600).TextColor(p.text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if pillButton(c.Key("download-cancel"), nil, "取消", p.hover.Over(p.bg), p.text).Clicked() {
				cancel()
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			bar := ui.Box(c).Grow(1).MinWidth(40).Height(5).Radius(3).Background(p.press)
			bar.Draw(func(pt *ui.Painter, r ui.Rect) {
				if share > 0 {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, p.accent, 3)
				}
			})
			if size > 0 {
				ui.Text(c, fmt.Sprintf("%d%% · %s / %s", int(share*100+0.5), sizeText(done), sizeText(size))).FontSize(10.5).FontFeatures("tnum").TextColor(p.muted)
			} else {
				ui.Text(c, sizeText(done)).FontSize(10.5).FontFeatures("tnum").TextColor(p.muted)
			}
			if waiting > 0 {
				ui.Text(c, fmt.Sprintf("还有 %d 首", waiting)).FontSize(10.5).TextColor(p.faint)
			}
			if failedCount > 0 {
				ui.Text(c, fmt.Sprintf("%d 首失败", failedCount)).FontSize(10.5).TextColor(dangerColor)
			}
		})
	})
}

// downloadsEmpty is the page with nothing saved: where downloads go, and
// how to start one.
func (a *app) downloadsEmpty(c *ui.Context) {
	p := a.pal
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(14).Children(func() {
		ui.Icon(c, iconDownload).Size(56, 56).TextColor(p.faint)
		ui.Text(c, "还没有下载歌曲").FontSize(15).FontWeight(600)
		ui.Text(c, "在支持下载的歌曲上打开「更多」或右键选择「下载到本机」。仅保存获准的无损原文件（FLAC / WAV）。").FontSize(12.5).TextColor(p.muted).MaxWidth(560).TextAlign(ui.Center)
		ui.Row(c).Wrap().GapX(10).GapY(8).Children(func() {
			if pillButton(c.Key("go-home"), iconHome, "去音乐库", p.accent, p.onAccent).Clicked() {
				a.open(route{page: pageHome})
			}
			folderBtn := pillButton(c.Key("dl-folder"), iconFolder, "下载文件夹", p.hover.Over(p.bg), p.text)
			if folderBtn.Clicked() {
				a.menuBelow(folderBtn, false, [][]menuAction{{
					{label: "打开文件夹", icon: iconFolder, do: a.openDownloadFolder},
					{label: "更换文件夹…", icon: iconFolderSwap, do: a.pickDownloadFolder},
					{label: "重新扫描", icon: iconReload, do: a.rescanDownloads},
				}}, nil)
			}
		})
	})
}

// sizeText says bytes in the unit that keeps them short.
func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
