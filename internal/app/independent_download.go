package app

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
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

func (a *app) finishIndependentDownload(t model.Track, dir string, err error) {
	const key = "download"
	delete(a.offline, offlineKey(t))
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
	resource, validator string
	offset              int64
	body                io.ReadCloser
	reader              *bufio.Reader
	ext                 string
	size, minSize       int64
	duration            int64
	cancel              context.CancelFunc
}

// Resolve, connect and check the signature within this attempt. Once accepted,
// the body has the download's own, longer deadline.
func openIndependentAudio(ctx, attempt context.Context, r customsource.Result, cp offlineCheckpoint) (*independentAudio, error) {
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
	a.resource = digest(r.URL)
	resume := cp.Resource == a.resource && cp.Offset >= 12 && cp.Offset < cp.Size && (r.Size == 0 || r.Size == cp.Size)
	if resume {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", cp.Offset))
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errOfflineAudio
	}
	a.body = res.Body
	if encoding := res.Header.Get("Content-Encoding"); encoding != "" && encoding != "identity" {
		return nil, errOfflineAudio
	}
	if tag := res.Header.Get("ETag"); len(tag) > 2 && tag[0] == '"' && tag[len(tag)-1] == '"' && !strings.ContainsAny(tag[1:len(tag)-1], "\" \t") {
		a.validator = digest(tag)
	}
	if resume && res.StatusCode != http.StatusOK {
		header := fmt.Sprintf("bytes %d-%d/%d", cp.Offset, cp.Size-1, cp.Size)
		if res.StatusCode != http.StatusPartialContent || res.Header.Get("Content-Range") != header || res.ContentLength != cp.Size-cp.Offset || a.validator == "" || a.validator != cp.Validator {
			res.Body.Close()
			return openIndependentAudio(ctx, attempt, r, offlineCheckpoint{})
		}
		a.offset, a.size = cp.Offset, cp.Size
	} else if res.StatusCode != http.StatusOK || (r.Size > 0 && res.ContentLength >= 0 && r.Size != res.ContentLength) {
		return nil, errOfflineAudio
	}
	a.reader = bufio.NewReader(res.Body)
	if a.size == 0 && res.ContentLength > 0 {
		a.size = res.ContentLength
	}
	head := cp.Head
	if a.offset == 0 {
		head, err = a.reader.Peek(12)
	}
	if err != nil || len(head) != 12 {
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
	return (&offlineJob{track: t, dir: dir}).run(ctx, m, func(int64, int64) {})
}

func (j *offlineJob) run(ctx context.Context, m *customsource.Manager, progress func(int64, int64)) error {
	t := j.track
	q := customsource.Track{ID: t.ID, Title: t.Name, Album: t.Album.Name, DurationMS: t.Duration, Downloadable: t.Downloadable, SourceID: t.SourceID, Key: t.SourceKey, Candidates: t.Candidates, PinnedSource: t.PinnedSource}
	for _, v := range t.Artists {
		q.Artists = append(q.Artists, v.Name)
	}
	if j.recheck {
		var err error
		q, err = m.RecheckDownload(ctx, q)
		if err != nil {
			return errors.New("无法重新确认目录下载权限")
		}
	}
	return j.transfer(ctx, m, q, progress)
}

// Reserve the name exclusively even when two different recordings have the
// same artist and title. Rename replaces only the empty file we just made.
func publishIndependent(tmp, path string) (string, error) {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; ; i++ {
		if i > 1 {
			path = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		// A hard link publishes the complete file in one step. FAT volumes
		// do not support links, so reserve a name there before renaming.
		if err := os.Link(tmp, path); err == nil {
			return path, nil
		} else if errors.Is(err, os.ErrExist) {
			continue
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err = f.Close(); err == nil {
			err = os.Rename(tmp, path)
		}
		if err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
}

// Only digests of the URL and strong validator go to disk. The prefix is
// hashed again before reuse, even after a clean shutdown.
type offlineCheckpoint struct {
	Resource, Validator, Hash string
	Offset, Size              int64
	Head                      []byte `json:"-"`
}

func (j *offlineJob) partial() string { return filepath.Join(j.dir, ".cloudy-"+j.token+".part") }
func (j *offlineJob) clean() {
	if j.token != "" {
		os.Remove(j.partial())
		os.Remove(j.partial() + ".json")
	}
}
func (j *offlineJob) checkpoint(ctx context.Context) (cp offlineCheckpoint) {
	if j.token == "" {
		return
	}
	path := j.partial()
	fi, err := os.Lstat(path + ".json")
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 2048 {
		return
	}
	data, err := os.ReadFile(path + ".json")
	if err != nil || json.Unmarshal(data, &cp) != nil || cp.Offset < 12 || cp.Offset >= cp.Size || cp.Validator == "" {
		return offlineCheckpoint{}
	}
	fi, err = os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() < cp.Offset {
		return offlineCheckpoint{}
	}
	f, err := os.Open(path)
	if err != nil {
		return offlineCheckpoint{}
	}
	defer f.Close()
	cp.Head = make([]byte, 12)
	if _, err = f.ReadAt(cp.Head, 0); err != nil {
		return offlineCheckpoint{}
	}
	h := sha256.New()
	for n := cp.Offset; n > 0; {
		if ctx.Err() != nil {
			return offlineCheckpoint{}
		}
		k, err := io.CopyN(h, f, min(n, 256<<10))
		if err != nil {
			return offlineCheckpoint{}
		}
		n -= k
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != cp.Hash {
		return offlineCheckpoint{}
	}
	return cp
}

// offlineStall is how long a download may go without a byte before it gives
// its place in the queue up. What arrived is kept for the retry.
var offlineStall = time.Minute

func (j *offlineJob) transfer(ctx context.Context, m *customsource.Manager, q customsource.Track, progress func(int64, int64)) error {
	cp := j.checkpoint(ctx)
	var audio *independentAudio
	err := m.TryDownload(ctx, q, func(attempt context.Context, r customsource.Result) error {
		var e error
		audio, e = openIndependentAudio(ctx, attempt, r, cp)
		j.from = r.SourceID
		return e
	})
	if audio != nil {
		defer audio.cancel()
		defer audio.body.Close()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || audio == nil {
		return errOfflineAudio
	}
	if os.MkdirAll(j.dir, 0755) != nil {
		return errors.New("无法创建下载文件夹")
	}
	var f *os.File
	if j.token == "" {
		f, err = os.CreateTemp(j.dir, ".cloudy-*.part")
	} else {
		// A distinct work name keeps the old prefix intact until it has been
		// rehashed and copied. Reclaim this job's scratch name after a crash.
		work := j.partial() + ".work"
		os.Remove(work)
		f, err = os.OpenFile(work, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	if err != nil {
		return errors.New("无法创建下载文件")
	}
	path := f.Name()
	defer os.Remove(path)
	defer f.Close()
	h := sha256.New()
	dest := io.MultiWriter(f, h)
	if audio.offset > 0 {
		prev, err := os.Open(j.partial())
		if err != nil {
			return errors.New("续传文件不可用")
		}
		for n := audio.offset; n > 0 && ctx.Err() == nil; {
			k, e := io.CopyN(dest, prev, min(n, 256<<10))
			if e != nil {
				err = e
				break
			}
			n -= k
		}
		prev.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || fmt.Sprintf("%x", h.Sum(nil)) != cp.Hash {
			return errors.New("续传文件已变更")
		}
	}
	j.clean()
	n := audio.offset
	var marked int64
	linked, keep := false, false
	defer func() {
		if linked && !keep {
			j.clean()
		}
	}()
	checkpoint := func(final bool) {
		if j.token == "" || audio.validator == "" || n < 12 || n >= audio.size || f.Sync() != nil {
			return
		}
		if !linked {
			linked = os.Link(path, j.partial()) == nil
			// Volumes without hard links can still checkpoint on a clean interruption.
			if !linked && final && f.Close() == nil {
				linked = os.Rename(path, j.partial()) == nil
			}
		}
		if !linked {
			return
		}
		mark := offlineCheckpoint{Resource: audio.resource, Validator: audio.validator, Hash: fmt.Sprintf("%x", h.Sum(nil)), Offset: n, Size: audio.size}
		data, _ := json.Marshal(mark)
		if writeFileAtomic(j.partial()+".json", data, 0600) != nil && marked == 0 {
			j.clean()
			linked = false
		}
	}
	progress(n, audio.size)
	last := time.Now()
	buf := make([]byte, 128<<10)
	stall := time.AfterFunc(offlineStall, audio.cancel)
	defer stall.Stop()
	for {
		stall.Reset(offlineStall)
		k, readErr := audio.reader.Read(buf)
		stall.Stop() // a slow disk is not a stalled server
		if k > 0 {
			if _, err := dest.Write(buf[:k]); err != nil {
				return errors.New("下载写入失败")
			}
			n += int64(k)
			if audio.size > 0 && n > audio.size {
				return errors.New("文件长度不符")
			}
			if n-marked >= 4<<20 && audio.validator != "" && j.token != "" {
				checkpoint(false)
				marked = n // Space attempts even on volumes without hard links.
			}
			if time.Since(last) > 100*time.Millisecond {
				progress(n, audio.size)
				last = time.Now()
			}
		}
		if readErr != nil || ctx.Err() != nil {
			if readErr == io.EOF && ctx.Err() == nil && (audio.size == 0 || n == audio.size) {
				break
			}
			checkpoint(true)
			j.gate.Lock()
			keep = linked && !j.discard
			j.gate.Unlock()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("下载中断，请重试")
		}
	}
	if f.Sync() != nil || f.Close() != nil || n < audio.minSize {
		return errors.New("下载不完整")
	}
	progress(n, audio.size)
	duration := j.track.Duration
	if duration <= 0 {
		duration = audio.duration
	}
	if err := player.CheckLosslessFileContext(ctx, path, duration); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("文件不是完整的无损音频")
	}
	j.gate.Lock()
	defer j.gate.Unlock()
	if ctx.Err() != nil || j.discard {
		return context.Canceled
	}
	saved, err := publishIndependent(path, filepath.Join(j.dir, download.FileName(j.track, audio.ext)))
	if err != nil {
		return errors.New("无法保存下载文件")
	}
	j.path, j.published = saved, true
	return nil
}
