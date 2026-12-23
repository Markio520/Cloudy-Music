package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// downloadLevels are the levels the listener may download at, in the
// settings: the first follows the level songs play at.
var downloadLevels = []struct {
	level string
	label string
}{
	{"", "跟随播放音质"},
	{"standard", "标准"},
	{"higher", "较高"},
	{"exhigh", "极高"},
	{"lossless", "无损"},
	{"hires", "Hi-Res"},
	{"jymaster", "超清母带"},
}

// downloadLevel is the level songs download at.
func (a *app) downloadLevel() string {
	level := a.settings.DownloadQuality
	if level == "" {
		level = a.settings.Quality
	}
	if level == "" {
		level = "exhigh"
	}
	return level
}

// tagDownload writes into a song just downloaded its title, artists,
// album, cover and lyrics, and its lyrics beside it as a .lrc, for other
// players, and for this one to know it again if its index is lost. It runs
// off the main thread; what it cannot fetch it leaves out. Tests replace it.
var tagDownload = writeDownloadTags

func writeDownloadTags(item download.Item) bool {
	tr := item.Track
	tags := download.Tags{Title: tr.Name, Artist: tr.ArtistNames(), Album: tr.Album.Name, Track: int(tr.No), Disc: int(tr.Cd)}
	if pic := tr.Album.PicURL; pic != "" && strings.HasPrefix(pic, "http") {
		if b, err := cover.Fetch(cover.Sized(pic, 800)); err == nil {
			tags.Cover = b
		}
	}
	if lrc := tr.CustomLyrics; lrc != "" {
		tags.Lyrics = lrc
		// Never replace a sidecar the listener already put there.
		if f, err := os.OpenFile(download.LyricsPath(item.Path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644); err == nil {
			_, err := f.WriteString(lrc)
			if closeErr := f.Close(); err != nil || closeErr != nil {
				os.Remove(f.Name())
			}
		}
	}
	return download.WriteTags(item.Path, tags) == nil
}

// failedDownload is a song whose download failed, and why, as the queue's
// file keeps it.
type failedDownload struct {
	Track  model.Track `json:"track"`
	Reason string      `json:"reason"`
}

// downloadQueuePath is where the queue is kept, beside the settings: none
// for settings that were never loaded, as in tests.
func (a *app) downloadQueuePath() string {
	if a.settings.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings.path), "download-queue.json")
}

// saveDownloadQueue keeps the queue, so that a song waiting, or the one
// downloading as the app quit, is downloaded once it opens again.
func (a *app) saveDownloadQueue() error {
	var failed []failedDownload
	for _, f := range a.dl.queue.Failed {
		failed = append(failed, failedDownload{persistentTrack(f.Item), f.Reason})
	}
	return saveQueueFile(a.downloadQueuePath(), persistentTracks(a.dl.queue.kept()), failed)
}

// restoreDownloadQueue picks the queue up where the app left it, once the
// listener's session is back: the songs they may download depend on it.
func (a *app) restoreDownloadQueue() {
	q := &a.dl.queue
	if q.Restored {
		return
	}
	q.Restored = true
	kept, ok := readQueueFile[model.Track, failedDownload](a.downloadQueuePath())
	if !ok {
		return
	}
	var failed []failedJob[model.Track]
	for _, f := range kept.Failed {
		failed = append(failed, failedJob[model.Track]{Item: f.Track, Reason: f.Reason})
	}
	q.restore(kept.Queue, failed)
	if len(kept.Queue) > 0 {
		a.toast = "继续下载上次没完成的歌曲"
	}
	a.pumpDownload()
	a.redraw()
}

// retryDownloads queues again the failed songs of ids, or all of them for
// none.
func (a *app) retryDownloads(ids ...int64) {
	if n := a.dl.queue.retry(songKeys(ids)...); n > 0 {
		a.toast = fmt.Sprintf("重新下载 %d 首", n)
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

func songKeys(ids []int64) []string {
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = songKey{}.key(model.Track{ID: id})
	}
	return keys
}

// removeDownload deletes a downloaded song, and once it is gone what was
// written beside it: its lyrics. A song in use by another program stays, and
// its lyrics with it.
func removeDownload(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	os.Remove(download.LyricsPath(path))
	return nil
}

// dropEmptyDownloadDirs takes away the folders a deleted song left empty,
// up to the download folder: laid out in folders of its artist or album
// (#83), they would stay behind. A folder with anything in it stays.
func (a *app) dropEmptyDownloadDirs(path string) {
	root := a.downloadFolder()
	for dir := filepath.Dir(path); pathWithin(root, dir) && downloadPathKey(dir) != downloadPathKey(root); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			return
		}
	}
}
