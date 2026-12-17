package app

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// Only the window thread touches the set of songs in progress.
type independentDownloadState map[int64]context.CancelFunc

func (d independentDownloadState) cancelAll() {
	for _, cancel := range d {
		cancel()
	}
}

// Catalog and resolver permissions are separate. A pin narrows the eligible candidates.
func canDownloadTrack(t model.Track) bool {
	if t.LocalPath != "" || t.ID <= 0 || !t.Downloadable {
		return false
	}
	if len(t.Candidates) == 0 {
		return t.PinnedSource == "" || t.PinnedSource == t.SourceID
	}
	for _, c := range t.Candidates {
		if c.Downloadable && (t.PinnedSource == "" || t.PinnedSource == c.SourceID) {
			return true
		}
	}
	return false
}

func (a *app) downloadIndependent(t model.Track) {
	const key = "download"
	if !canDownloadTrack(t) {
		a.say(key, "这首歌不可下载")
		return
	}
	m := a.pl.CustomSources.Load()
	if m == nil {
		a.say(key, "请先启用音源")
		return
	}
	if a.offline[t.ID] != nil {
		a.say(key, "这首歌正在下载")
		return
	}
	if a.offline == nil {
		a.offline = make(independentDownloadState)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	a.offline[t.ID] = cancel
	a.say(key, "正在下载："+t.Name)
	dir := a.downloadFolder()
	go func() {
		defer cancel()
		err := saveIndependent(ctx, m, t, dir)
		a.post(func() { a.finishIndependentDownload(t, dir, err) })
	}()
}

func (a *app) finishIndependentDownload(t model.Track, dir string, err error) {
	const key = "download"
	delete(a.offline, t.ID)
	if err != nil {
		a.say(key, "下载失败："+err.Error())
		return
	}
	if downloadPathKey(dir) == downloadPathKey(a.downloadFolder()) {
		a.loadDownloads(true)
		a.say(key, "已下载："+t.Name)
	} else {
		a.say(key, "已下载到之前的文件夹："+t.Name)
	}
	for _, folder := range a.settings.LocalFolders {
		if pathWithin(folder, dir) {
			a.scanLibraryLater()
			break
		}
	}
}

var errOfflineAudio = errors.New("未取得可下载的无损音频")

type independentAudio struct {
	body          io.ReadCloser
	reader        *bufio.Reader
	ext           string
	size, minSize int64
	duration      int64
	cancel        context.CancelFunc
}

// Resolve, connect and check the signature within this attempt. Once accepted,
// the body has the download's own, longer deadline.
func openIndependentAudio(ctx, attempt context.Context, r customsource.Result) (*independentAudio, error) {
	if !r.Downloadable {
		return nil, errOfflineAudio
	}
	stream, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(attempt, cancel)
	a := &independentAudio{size: r.Size, duration: r.DurationMS}
	defer func() {
		if a.cancel == nil {
			stop()
			cancel()
			if a.body != nil {
				a.body.Close()
			}
		}
	}()
	req, err := http.NewRequestWithContext(stream, http.MethodGet, r.URL, nil)
	if err != nil {
		return nil, errOfflineAudio
	}
	req.Header.Set("Accept-Encoding", "identity")
	client := r.Client
	if client == nil {
		client = customsource.AudioClient()
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errOfflineAudio
	}
	a.body = res.Body
	if res.StatusCode != http.StatusOK || (r.Size > 0 && res.ContentLength >= 0 && r.Size != res.ContentLength) {
		return nil, errOfflineAudio
	}
	a.reader = bufio.NewReader(res.Body)
	head, err := a.reader.Peek(12)
	if err != nil {
		return nil, errOfflineAudio
	}
	switch string(head[:4]) {
	case "fLaC":
		a.ext = "flac"
	case "RIFF", "RF64", "BW64":
		if string(head[8:12]) != "WAVE" {
			return nil, errOfflineAudio
		}
		a.ext = "wav"
		// The playback decoder tolerates short WAV files. For a download,
		// check the declared length even if the service omitted its size.
		if n := binary.LittleEndian.Uint32(head[4:8]); n != 0xffffffff {
			a.minSize = int64(n) + 8
		}
	default:
		return nil, errOfflineAudio
	}
	if (r.Format != "" && r.Format != a.ext) || !stop() || attempt.Err() != nil {
		return nil, errOfflineAudio
	}
	a.cancel = cancel
	return a, nil
}

func saveIndependent(ctx context.Context, m *customsource.Manager, t model.Track, dir string) error {
	q := customsource.Track{ID: t.ID, Title: t.Name, Album: t.Album.Name, DurationMS: t.Duration, Downloadable: t.Downloadable, SourceID: t.SourceID, Key: t.SourceKey, Candidates: t.Candidates, PinnedSource: t.PinnedSource}
	for _, artist := range t.Artists {
		q.Artists = append(q.Artists, artist.Name)
	}
	var audio *independentAudio
	err := m.TryDownload(ctx, q, func(attempt context.Context, r customsource.Result) error {
		var err error
		audio, err = openIndependentAudio(ctx, attempt, r)
		return err
	})
	if err != nil || audio == nil {
		return errOfflineAudio
	}
	defer audio.cancel()
	defer audio.body.Close()
	size := audio.size
	duration := t.Duration
	if duration <= 0 {
		duration = audio.duration
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return errors.New("无法创建下载文件夹")
	}
	f, err := os.CreateTemp(dir, ".cloudy-*.part")
	if err != nil {
		return errors.New("无法创建下载文件")
	}
	defer os.Remove(f.Name())
	var src io.Reader = audio.reader
	if size > 0 && size < 1<<63-1 {
		src = io.LimitReader(audio.reader, size+1)
	}
	n, err := io.Copy(f, src)
	if closeErr := f.Close(); err != nil || closeErr != nil || n < audio.minSize || (size > 0 && n != size) {
		return errors.New("下载不完整")
	}
	if player.CheckLosslessFile(f.Name(), duration) != nil {
		return errors.New("文件不是完整的无损音频")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := publishIndependent(f.Name(), filepath.Join(dir, download.FileName(t, audio.ext))); err != nil {
		return errors.New("无法保存下载文件")
	}
	return nil
}

// Reserve the name exclusively even when two different recordings have the
// same artist and title. Rename replaces only the empty file we just made.
func publishIndependent(tmp, path string) error {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; ; i++ {
		if i > 1 {
			path = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		// A hard link publishes the complete file in one step. FAT volumes
		// do not support links, so reserve a name there before renaming.
		if err := os.Link(tmp, path); err == nil {
			return nil
		} else if errors.Is(err, os.ErrExist) {
			continue
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err = f.Close(); err == nil {
			err = os.Rename(tmp, path)
		}
		if err != nil {
			os.Remove(path)
		}
		return err
	}
}
