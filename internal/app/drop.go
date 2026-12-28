package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// mostDropped is the most songs a drop plays: a whole disk dropped by
// mistake is not read to the end.
const mostDropped = 2000

// listenForDrops plays supported audio files and folders dropped on the window.
func (a *app) listenForDrops() {
	ctx := a.opened.ctx
	a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if ctx.Err() != nil {
			return
		}
		paths := slices.Clone(e.Paths)
		if len(paths) == 1 {
			ext := strings.ToLower(filepath.Ext(paths[0]))
			if ext == ".cloudysource" || ext == ".json" || ext == ".js" {
				a.post(func() { a.dropSource(paths[0]) })
				return
			}
		}
		art := a.dl.artDir
		if art == "" {
			if cache, err := mygo.App.Path(mygo.PathCache); err == nil {
				art = filepath.Join(cache, "download-covers")
			}
		}
		go func() {
			tracks, other := droppedTracksContext(ctx, paths, art)
			if ctx.Err() == nil {
				a.post(func() { a.playDropped(tracks, other) })
			}
		}()
	})
}

// Route a single explicitly dropped source through the normal preview.
// Folders and mixed music drops never trigger an import.
func (a *app) dropSource(path string) {
	if a.quitting {
		return
	}
	s := &a.sources
	if s.open || s.saving || s.loading || s.invalid || s.packs.invalid || a.library.edit.open || a.playlistImport.open {
		a.say("sources", "请先完成当前操作或检查音源配置")
		return
	}
	if !a.settingsView.open {
		a.openSettingsAt(settingsAccount)
	} else {
		a.settingsView.tab = settingsAccount
		a.settingsView.query = ""
	}
	if strings.EqualFold(filepath.Ext(path), ".js") {
		a.previewLX(path)
		return
	}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		a.previewJSON(path, "")
		return
	}
	a.previewPack(true, path, "")
}

// droppedTracks reads the songs at paths, files or folders, in the order
// they were dropped, and counts the files that are no songs it plays.
func droppedTracks(paths []string, artDir string) (tracks []model.Track, other int) {
	return droppedTracksContext(context.Background(), paths, artDir)
}

func droppedTracksContext(ctx context.Context, paths []string, artDir string) (tracks []model.Track, other int) {
	add := func(path string) {
		if independent && !losslessPath(path) {
			other++
			return
		}
		if len(tracks) >= mostDropped {
			return
		}
		s, err := local.ReadContext(ctx, path)
		if err != nil {
			other++
			return
		}
		tracks = append(tracks, downloadFileTrack(*s, artDir))
	}
	for _, path := range paths {
		if ctx.Err() != nil {
			return nil, 0
		}
		if len(tracks) >= mostDropped {
			break
		}
		info, err := os.Stat(path)
		if err != nil {
			other++
			continue
		}
		if !info.IsDir() {
			if local.Playable(filepath.Ext(path)) {
				add(path)
			} else {
				other++
			}
			continue
		}
		inside, err := local.PathsContext(ctx, path, nil)
		if err != nil {
			other++
			continue
		}
		for _, p := range inside {
			if ctx.Err() != nil {
				return nil, 0
			}
			if len(tracks) >= mostDropped {
				break
			}
			add(p)
		}
	}
	if ctx.Err() != nil {
		return nil, 0
	}
	return tracks, other
}

// playDropped plays the songs dropped at once, after the song playing,
// and keeps what was queued after them: in place of the queue, a song
// dropped alone was all there was to skip to, and played again.
func (a *app) playDropped(tracks []model.Track, other int) {
	// Reading a dropped folder can finish after cleanupOnQuit has closed the player.
	if a.quitting {
		return
	}
	if len(tracks) == 0 {
		a.toast = "请选择 FLAC 或 WAV 无损音乐"
		a.redraw()
		return
	}
	if a.pl.Current() != nil && a.pl.Radio() == "" && len(a.pl.Queue()) > 0 {

		if a.pl.PlayNext(tracks) > 0 {
			a.markCloudExtraDirty("queue")
			a.pl.Next()
		}
	} else {
		a.playList(tracks, false)
	}
	msg := fmt.Sprintf("正在播放拖入的 %d 首歌", len(tracks))
	if len(tracks) == 1 {
		msg = "正在播放：" + tracks[0].Name
	}
	if other > 0 {
		msg += fmt.Sprintf("（已跳过 %d 个不支持的文件）", other)
	}
	a.toast = msg
	a.redraw()
}
